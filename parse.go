package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// StatusFile represents a single file in Staged, Changed, or Untracked groups.
type StatusFile struct {
	Path      string `json:"path"`
	OrigPath  string `json:"origPath,omitempty"`
	Status    string `json:"status"`    // M, A, D, R, C, U, ?
	Group     string `json:"group"`     // staged, changed, untracked
	Added     int    `json:"added"`     // -1 if binary/unknown
	Deleted   int    `json:"deleted"`   // -1 if binary/unknown
	IsBinary  bool   `json:"isBinary"`
	IndexCode string `json:"indexCode"`
	WorkCode  string `json:"workCode"`
}

// StatusResult holds parsed git status --porcelain=v2 --branch data.
type StatusResult struct {
	Branch     string       `json:"branch"`
	HeadOID    string       `json:"headOid"`
	Upstream   string       `json:"upstream"`
	Ahead      int          `json:"ahead"`
	Behind     int          `json:"behind"`
	Detached   bool         `json:"detached"`
	Staged     []StatusFile `json:"staged"`
	Changed    []StatusFile `json:"changed"`
	Untracked  []StatusFile `json:"untracked"`
	DirtyCount int          `json:"dirtyCount"`
}

// LineStats holds added/deleted line counts from git diff --numstat.
type LineStats struct {
	Added    int
	Deleted  int
	IsBinary bool
}

// DiffLine represents one line in a unified diff hunk.
type DiffLine struct {
	Type    string `json:"type"` // context, add, del, meta
	OldLine int    `json:"oldLine"`
	NewLine int    `json:"newLine"`
	Content string `json:"content"`
	RawLine string `json:"-"`
}

// DiffHunk represents one @@ ... @@ hunk in a unified diff.
type DiffHunk struct {
	Index    int        `json:"index"`
	Header   string     `json:"header"`
	OldStart int        `json:"oldStart"`
	OldCount int        `json:"oldCount"`
	NewStart int        `json:"newStart"`
	NewCount int        `json:"newCount"`
	Kept     bool       `json:"kept,omitempty"`
	Lines    []DiffLine `json:"lines"`
}

// DiffFile represents the parsed diff for a single file.
type DiffFile struct {
	OldPath     string     `json:"oldPath"`
	NewPath     string     `json:"newPath"`
	IsBinary    bool       `json:"isBinary"`
	IsUntracked bool       `json:"isUntracked"`
	Hunks       []DiffHunk `json:"hunks"`
	Command     string     `json:"command,omitempty"`
	HeaderLines []string   `json:"-"`
}

// BranchInfo represents a local git branch.
type BranchInfo struct {
	Name      string `json:"name"`
	IsCurrent bool   `json:"isCurrent"`
	Upstream  string `json:"upstream"`
	Track     string `json:"track"`
	Hash      string `json:"hash"`
}

// CommitInfo represents one entry from git log.
type CommitInfo struct {
	Hash         string `json:"hash"`
	ShortHash    string `json:"shortHash"`
	Summary      string `json:"summary"`
	Author       string `json:"author"`
	Email        string `json:"email"`
	RelativeTime string `json:"relativeTime"`
	Timestamp    int64  `json:"timestamp"`
}

// CommitFileStat represents one changed file in a commit.
type CommitFileStat struct {
	Path     string `json:"path"`
	Added    int    `json:"added"`
	Deleted  int    `json:"deleted"`
	IsBinary bool   `json:"isBinary"`
}

// CommitDetail holds changed files and parsed diffs for a commit.
type CommitDetail struct {
	Commit     CommitInfo       `json:"commit"`
	Parents    []string         `json:"parents,omitempty"`
	RenameInfo string           `json:"renameInfo,omitempty"`
	Files      []CommitFileStat `json:"files"`
	Diffs      []DiffFile       `json:"diffs"`
	Command    string           `json:"command"`
}

// ParsePorcelainV2 parses `git status --porcelain=v2 --branch` output.
func ParsePorcelainV2(output string) StatusResult {
	res := StatusResult{
		Staged:    make([]StatusFile, 0),
		Changed:   make([]StatusFile, 0),
		Untracked: make([]StatusFile, 0),
	}

	dirtyPaths := make(map[string]struct{})
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			res.HeadOID = strings.TrimPrefix(line, "# branch.oid ")
		case strings.HasPrefix(line, "# branch.head "):
			head := strings.TrimPrefix(line, "# branch.head ")
			if head == "(detached)" {
				res.Detached = true
				res.Branch = "HEAD (detached)"
			} else {
				res.Branch = head
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			res.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			ab := strings.TrimPrefix(line, "# branch.ab ")
			fields := strings.Fields(ab)
			for _, f := range fields {
				if strings.HasPrefix(f, "+") {
					if v, err := strconv.Atoi(strings.TrimPrefix(f, "+")); err == nil {
						res.Ahead = v
					}
				} else if strings.HasPrefix(f, "-") {
					if v, err := strconv.Atoi(strings.TrimPrefix(f, "-")); err == nil {
						res.Behind = v
					}
				}
			}
		case strings.HasPrefix(line, "1 "):
			// 1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>
			parts := strings.SplitN(line, " ", 9)
			if len(parts) < 9 {
				continue
			}
			xy := parts[1]
			if len(xy) < 2 {
				continue
			}
			x := string(xy[0])
			y := string(xy[1])
			path := unquoteGitPath(parts[8])
			dirtyPaths[path] = struct{}{}

			if x != "." {
				res.Staged = append(res.Staged, StatusFile{
					Path:      path,
					Status:    x,
					Group:     "staged",
					IndexCode: x,
					WorkCode:  y,
				})
			}
			if y != "." {
				res.Changed = append(res.Changed, StatusFile{
					Path:      path,
					Status:    y,
					Group:     "changed",
					IndexCode: x,
					WorkCode:  y,
				})
			}
		case strings.HasPrefix(line, "2 "):
			// 2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>\t<origPath>
			parts := strings.SplitN(line, " ", 10)
			if len(parts) < 10 {
				continue
			}
			xy := parts[1]
			if len(xy) < 2 {
				continue
			}
			x := string(xy[0])
			y := string(xy[1])
			pathPair := strings.SplitN(parts[9], "\t", 2)
			path := unquoteGitPath(pathPair[0])
			origPath := ""
			if len(pathPair) > 1 {
				origPath = unquoteGitPath(pathPair[1])
			}
			dirtyPaths[path] = struct{}{}

			if x != "." {
				res.Staged = append(res.Staged, StatusFile{
					Path:      path,
					OrigPath:  origPath,
					Status:    x,
					Group:     "staged",
					IndexCode: x,
					WorkCode:  y,
				})
			}
			if y != "." {
				res.Changed = append(res.Changed, StatusFile{
					Path:      path,
					OrigPath:  origPath,
					Status:    y,
					Group:     "changed",
					IndexCode: x,
					WorkCode:  y,
				})
			}
		case strings.HasPrefix(line, "u "):
			// Unmerged entry: u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
			parts := strings.SplitN(line, " ", 11)
			if len(parts) < 11 {
				continue
			}
			xy := parts[1]
			path := unquoteGitPath(parts[10])
			dirtyPaths[path] = struct{}{}
			res.Changed = append(res.Changed, StatusFile{
				Path:      path,
				Status:    "U",
				Group:     "changed",
				IndexCode: string(xy[0]),
				WorkCode:  string(xy[1]),
			})
		case strings.HasPrefix(line, "? "):
			path := unquoteGitPath(strings.TrimPrefix(line, "? "))
			dirtyPaths[path] = struct{}{}
			res.Untracked = append(res.Untracked, StatusFile{
				Path:   path,
				Status: "?",
				Group:  "untracked",
			})
		}
	}

	res.DirtyCount = len(dirtyPaths)
	return res
}

// ParseNumstat parses `git diff --numstat` output into a map keyed by file path.
func ParseNumstat(output string) map[string]LineStats {
	stats := make(map[string]LineStats)
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		path := normalizeNumstatPath(unquoteGitPath(parts[2]))
		if parts[0] == "-" || parts[1] == "-" {
			stats[path] = LineStats{Added: 0, Deleted: 0, IsBinary: true}
			continue
		}
		added, _ := strconv.Atoi(parts[0])
		deleted, _ := strconv.Atoi(parts[1])
		stats[path] = LineStats{Added: added, Deleted: deleted}
	}
	return stats
}

// ParseNumstatList parses `git show --numstat` output into an ordered slice.
func ParseNumstatList(output string) []CommitFileStat {
	items := make([]CommitFileStat, 0)
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	for _, line := range lines {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		path := normalizeNumstatPath(unquoteGitPath(parts[2]))
		if parts[0] == "-" || parts[1] == "-" {
			items = append(items, CommitFileStat{Path: path, IsBinary: true})
			continue
		}
		added, _ := strconv.Atoi(parts[0])
		deleted, _ := strconv.Atoi(parts[1])
		items = append(items, CommitFileStat{Path: path, Added: added, Deleted: deleted})
	}
	return items
}

// ParseUnifiedDiff parses unified diff output into structured DiffFile entries.
func ParseUnifiedDiff(output string) []DiffFile {
	files := make([]DiffFile, 0)
	if strings.TrimSpace(output) == "" {
		return files
	}

	rawLines := strings.Split(output, "\n")
	// Drop trailing empty element from final newline.
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	var currentFile *DiffFile
	var currentHunk *DiffHunk
	oldLine := 0
	newLine := 0

	flushHunk := func() {
		if currentFile != nil && currentHunk != nil {
			currentHunk.Index = len(currentFile.Hunks)
			currentFile.Hunks = append(currentFile.Hunks, *currentHunk)
			currentHunk = nil
		}
	}

	flushFile := func() {
		flushHunk()
		if currentFile != nil {
			files = append(files, *currentFile)
			currentFile = nil
		}
	}

	for _, raw := range rawLines {
		clean := strings.TrimSuffix(raw, "\r")

		if strings.HasPrefix(clean, "diff --git ") {
			flushFile()
			oldPath, newPath := parseDiffGitHeader(clean)
			currentFile = &DiffFile{
				OldPath:     oldPath,
				NewPath:     newPath,
				Hunks:       make([]DiffHunk, 0),
				HeaderLines: []string{raw},
			}
			continue
		}

		if currentFile == nil {
			continue
		}

		if strings.HasPrefix(clean, "@@ ") {
			flushHunk()
			os, oc, ns, nc := parseHunkHeader(clean)
			oldLine = os
			newLine = ns
			currentHunk = &DiffHunk{
				Header:   clean,
				OldStart: os,
				OldCount: oc,
				NewStart: ns,
				NewCount: nc,
				Lines:    make([]DiffLine, 0),
			}
			continue
		}

		if currentHunk == nil {
			currentFile.HeaderLines = append(currentFile.HeaderLines, raw)
			if strings.HasPrefix(clean, "--- ") {
				p := strings.TrimPrefix(clean, "--- ")
				p = strings.TrimPrefix(p, "a/")
				if p != "/dev/null" {
					currentFile.OldPath = unquoteGitPath(p)
				}
			} else if strings.HasPrefix(clean, "+++ ") {
				p := strings.TrimPrefix(clean, "+++ ")
				p = strings.TrimPrefix(p, "b/")
				if p != "/dev/null" {
					currentFile.NewPath = unquoteGitPath(p)
				}
			} else if strings.HasPrefix(clean, "Binary files ") || clean == "GIT binary patch" {
				currentFile.IsBinary = true
			}
			continue
		}

		switch {
		case strings.HasPrefix(clean, "+"):
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    "add",
				OldLine: 0,
				NewLine: newLine,
				Content: clean[1:],
				RawLine: raw,
			})
			newLine++
		case strings.HasPrefix(clean, "-"):
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    "del",
				OldLine: oldLine,
				NewLine: 0,
				Content: clean[1:],
				RawLine: raw,
			})
			oldLine++
		case strings.HasPrefix(clean, `\`):
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    "meta",
				Content: clean,
				RawLine: raw,
			})
		default:
			content := clean
			if strings.HasPrefix(clean, " ") {
				content = clean[1:]
			}
			currentHunk.Lines = append(currentHunk.Lines, DiffLine{
				Type:    "context",
				OldLine: oldLine,
				NewLine: newLine,
				Content: content,
				RawLine: raw,
			})
			oldLine++
			newLine++
		}
	}

	flushFile()
	return files
}

// BuildHunkPatch constructs a valid unified diff patch for a single hunk.
func BuildHunkPatch(file DiffFile, hunkIndex int) (string, error) {
	if hunkIndex < 0 || hunkIndex >= len(file.Hunks) {
		return "", fmt.Errorf("hunk index %d is out of range (file has %d hunks)", hunkIndex, len(file.Hunks))
	}
	hunk := file.Hunks[hunkIndex]

	var b strings.Builder
	for _, h := range file.HeaderLines {
		b.WriteString(h)
		b.WriteByte('\n')
	}
	b.WriteString(hunk.Header)
	b.WriteByte('\n')
	for _, line := range hunk.Lines {
		b.WriteString(line.RawLine)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// BuildUntrackedDiff reads an untracked file to produce a synthetic added-file diff.
func BuildUntrackedDiff(repoPath, relPath string) (DiffFile, error) {
	fullPath := filepath.Join(repoPath, filepath.FromSlash(relPath))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return DiffFile{}, fmt.Errorf("could not read untracked file %s: %w", relPath, err)
	}

	df := DiffFile{
		OldPath:     relPath,
		NewPath:     relPath,
		IsUntracked: true,
		Hunks:       make([]DiffHunk, 0),
	}

	// Detect binary content by null bytes or invalid UTF-8 in first 8KB.
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 || !utf8.Valid(sample) {
		df.IsBinary = true
		return df, nil
	}

	const maxPreviewBytes = 512 * 1024
	truncated := false
	if len(data) > maxPreviewBytes {
		data = data[:maxPreviewBytes]
		truncated = true
	}

	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	hunk := DiffHunk{
		Index:    0,
		Header:   fmt.Sprintf("@@ -0,0 +1,%d @@ (untracked file)", len(lines)),
		OldStart: 0,
		OldCount: 0,
		NewStart: 1,
		NewCount: len(lines),
		Lines:    make([]DiffLine, 0, len(lines)+1),
	}

	for i, line := range lines {
		hunk.Lines = append(hunk.Lines, DiffLine{
			Type:    "add",
			NewLine: i + 1,
			Content: line,
		})
	}
	if truncated {
		hunk.Lines = append(hunk.Lines, DiffLine{
			Type:    "meta",
			Content: "... preview truncated at 512 KB ...",
		})
	}
	df.Hunks = append(df.Hunks, hunk)
	return df, nil
}

// ParseLog parses `git log --pretty=format:%H%x1f%h%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e` output.
func ParseLog(output string) []CommitInfo {
	commits := make([]CommitInfo, 0)
	records := strings.Split(output, "\x1e")
	for _, rec := range records {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		fields := strings.Split(rec, "\x1f")
		if len(fields) < 7 {
			continue
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(fields[6]), 10, 64)
		commits = append(commits, CommitInfo{
			Hash:         strings.TrimSpace(fields[0]),
			ShortHash:    strings.TrimSpace(fields[1]),
			Summary:      fields[2],
			Author:       fields[3],
			Email:        fields[4],
			RelativeTime: fields[5],
			Timestamp:    ts,
		})
	}
	return commits
}

// ParseBranches parses `git branch --format=%(refname:short)%1f%(HEAD)%1f%(upstream:short)%1f%(upstream:track)%1f%(objectname:short)` output.
func ParseBranches(output string) []BranchInfo {
	branches := make([]BranchInfo, 0)
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Split(line, "\x1f")
		if len(fields) < 5 {
			continue
		}
		track := strings.TrimSpace(fields[3])
		track = strings.TrimPrefix(track, "[")
		track = strings.TrimSuffix(track, "]")
		branches = append(branches, BranchInfo{
			Name:      strings.TrimSpace(fields[0]),
			IsCurrent: strings.TrimSpace(fields[1]) == "*",
			Upstream:  strings.TrimSpace(fields[2]),
			Track:     track,
			Hash:      strings.TrimSpace(fields[4]),
		})
	}
	return branches
}

func parseDiffGitHeader(line string) (string, string) {
	rest := strings.TrimPrefix(line, "diff --git ")
	// Typical format: a/path b/path
	idx := strings.Index(rest, " b/")
	if idx > 0 {
		oldP := strings.TrimPrefix(rest[:idx], "a/")
		newP := rest[idx+3:]
		return unquoteGitPath(oldP), unquoteGitPath(newP)
	}
	return rest, rest
}

func parseHunkHeader(header string) (int, int, int, int) {
	// @@ -oldStart,oldCount +newStart,newCount @@ ...
	end := strings.Index(header[3:], " @@")
	if end < 0 {
		return 1, 0, 1, 0
	}
	rangePart := header[3 : 3+end]
	parts := strings.Fields(rangePart)
	oldStart, oldCount := 1, 1
	newStart, newCount := 1, 1
	for _, p := range parts {
		if strings.HasPrefix(p, "-") {
			oldStart, oldCount = parseRangePair(p[1:])
		} else if strings.HasPrefix(p, "+") {
			newStart, newCount = parseRangePair(p[1:])
		}
	}
	return oldStart, oldCount, newStart, newCount
}

func parseRangePair(s string) (int, int) {
	if idx := strings.IndexByte(s, ','); idx >= 0 {
		start, _ := strconv.Atoi(s[:idx])
		count, _ := strconv.Atoi(s[idx+1:])
		return start, count
	}
	start, _ := strconv.Atoi(s)
	return start, 1
}

func normalizeNumstatPath(p string) string {
	// Handle rename patterns like "dir/{old.go => new.go}" or "old.go => new.go"
	if strings.Contains(p, " => ") {
		if lBrace := strings.IndexByte(p, '{'); lBrace >= 0 {
			if rBrace := strings.IndexByte(p[lBrace:], '}'); rBrace >= 0 {
				rBrace += lBrace
				inner := p[lBrace+1 : rBrace]
				if arrow := strings.Index(inner, " => "); arrow >= 0 {
					newPart := inner[arrow+4:]
					joined := p[:lBrace] + newPart + p[rBrace+1:]
					return strings.ReplaceAll(joined, "//", "/")
				}
			}
		}
		if arrow := strings.Index(p, " => "); arrow >= 0 {
			return p[arrow+4:]
		}
	}
	return p
}

func unquoteGitPath(p string) string {
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		if unq, err := strconv.Unquote(p); err == nil {
			return unq
		}
	}
	return p
}
