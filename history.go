package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxBlameLines = 5000

// BlameLine represents one line in `git blame --porcelain`.
type BlameLine struct {
	Hash          string `json:"hash"`
	ShortHash     string `json:"shortHash"`
	Author        string `json:"author"`
	AuthorTime    int64  `json:"authorTime"`
	RelativeTime  string `json:"relativeTime"`
	Summary       string `json:"summary"`
	OrigLine      int    `json:"origLine"`
	FinalLine     int    `json:"finalLine"`
	Content       string `json:"content"`
	IsUncommitted bool   `json:"isUncommitted"`
}

// BlameResult holds the parsed blame output for a file.
type BlameResult struct {
	Path       string      `json:"path"`
	IsBinary   bool        `json:"isBinary"`
	Truncated  bool        `json:"truncated"`
	TotalLines int         `json:"totalLines"`
	Lines      []BlameLine `json:"lines"`
	Command    string      `json:"command"`
}

// GraphCommitInfo extends CommitInfo with parent hashes and branch/HEAD refs.
type GraphCommitInfo struct {
	Hash         string   `json:"hash"`
	ShortHash    string   `json:"shortHash"`
	Parents      []string `json:"parents"`
	Refs         []string `json:"refs"`
	IsHead       bool     `json:"isHead"`
	Summary      string   `json:"summary"`
	Author       string   `json:"author"`
	Email        string   `json:"email"`
	RelativeTime string   `json:"relativeTime"`
	Timestamp    int64    `json:"timestamp"`
}

// GraphLogResult holds a page of commits for the Log graph view.
type GraphLogResult struct {
	Commits []GraphCommitInfo `json:"commits"`
	HasMore bool              `json:"hasMore"`
	Command string            `json:"command"`
}

// FileHistoryEntry represents one commit that touched a file (following renames).
type FileHistoryEntry struct {
	Hash         string `json:"hash"`
	ShortHash    string `json:"shortHash"`
	Summary      string `json:"summary"`
	Author       string `json:"author"`
	RelativeTime string `json:"relativeTime"`
	Timestamp    int64  `json:"timestamp"`
	PathAtCommit string `json:"pathAtCommit"`
	RenamedFrom  string `json:"renamedFrom,omitempty"`
	Added        int    `json:"added"`
	Deleted      int    `json:"deleted"`
	IsBinary     bool   `json:"isBinary"`
}

// FileHistoryResult holds the commit history of a single file.
type FileHistoryResult struct {
	Path    string             `json:"path"`
	Entries []FileHistoryEntry `json:"entries"`
	Command string             `json:"command"`
}

// FileContentResult holds read-only file content at a specific commit.
type FileContentResult struct {
	Hash     string   `json:"hash"`
	Path     string   `json:"path"`
	IsBinary bool     `json:"isBinary"`
	Lines    []string `json:"lines"`
	Command  string   `json:"command"`
}

// TrackedFilesResult holds the list of tracked files from `git ls-files`.
type TrackedFilesResult struct {
	Files   []string `json:"files"`
	Command string   `json:"command"`
}

type blameCommitMeta struct {
	Author     string
	AuthorTime int64
	Summary    string
}

// ListTrackedFiles returns all tracked files in the repository via `git ls-files`.
func ListTrackedFiles(repoPath string) (TrackedFilesResult, error) {
	res := RunGit(repoPath, "ls-files")
	if res.ExitCode != 0 {
		return TrackedFilesResult{Command: res.Command}, FormatGitError("Listing tracked files", res)
	}
	files := make([]string, 0)
	for _, line := range strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(line); t != "" {
			files = append(files, unquoteGitPath(t))
		}
	}
	return TrackedFilesResult{
		Files:   files,
		Command: res.Command,
	}, nil
}

// GetFileBlame runs `git blame --porcelain [<commitHash>] -- <path>` and parses it into BlameResult.
func GetFileBlame(repoPath, relPath, commitHash string) (BlameResult, error) {
	commitHash = strings.TrimSpace(commitHash)
	var args []string
	if commitHash != "" {
		args = []string{"blame", "--porcelain", commitHash, "--", relPath}
	} else {
		args = []string{"blame", "--porcelain", "--", relPath}
	}
	cmdPreview := FormatGitCommand(args...)

	if commitHash == "" {
		fullPath := filepath.Join(repoPath, filepath.FromSlash(relPath))
		if data, err := os.ReadFile(fullPath); err == nil {
			sample := data
			if len(sample) > 8192 {
				sample = sample[:8192]
			}
			if bytes.IndexByte(sample, 0) >= 0 || !utf8.Valid(sample) {
				return BlameResult{
					Path:     relPath,
					IsBinary: true,
					Lines:    []BlameLine{},
					Command:  cmdPreview,
				}, nil
			}
		}
	} else {
		fc, fcErr := GetFileAtCommit(repoPath, commitHash, relPath)
		if fcErr == nil && fc.IsBinary {
			return BlameResult{
				Path:     relPath,
				IsBinary: true,
				Lines:    []BlameLine{},
				Command:  cmdPreview,
			}, nil
		}
	}

	res := RunGit(repoPath, args...)
	if res.ExitCode != 0 {
		return BlameResult{Command: res.Command}, FormatGitError("Running git blame on "+relPath, res)
	}

	parsed := ParseBlamePorcelain(relPath, res.Stdout)
	parsed.Command = res.Command
	return parsed, nil
}

// ParseBlamePorcelain parses `git blame --porcelain` output, capping rendered lines at maxBlameLines.
func ParseBlamePorcelain(relPath, output string) BlameResult {
	lines := strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n")
	metaCache := make(map[string]blameCommitMeta)
	resultLines := make([]BlameLine, 0)

	var curHash string
	var curOrig, curFinal int
	totalLines := 0
	truncated := false

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "\t") {
			totalLines++
			if len(resultLines) < maxBlameLines {
				meta := metaCache[curHash]
				isUncommitted := curHash == "0000000000000000000000000000000000000000"
				shortHash := curHash
				if len(shortHash) > 7 {
					shortHash = shortHash[:7]
				}
				author := meta.Author
				relTime := formatRelativeUnixTime(meta.AuthorTime)
				summary := meta.Summary
				if isUncommitted {
					author = "Not committed yet"
					relTime = ""
					summary = "Working tree changes"
				}
				resultLines = append(resultLines, BlameLine{
					Hash:          curHash,
					ShortHash:     shortHash,
					Author:        author,
					AuthorTime:    meta.AuthorTime,
					RelativeTime:  relTime,
					Summary:       summary,
					OrigLine:      curOrig,
					FinalLine:     curFinal,
					Content:       line[1:],
					IsUncommitted: isUncommitted,
				})
			} else {
				truncated = true
			}
			continue
		}

		fields := strings.Fields(line)
		if len(fields) >= 3 && len(fields[0]) == 40 && isHexString(fields[0]) {
			curHash = fields[0]
			curOrig, _ = strconv.Atoi(fields[1])
			curFinal, _ = strconv.Atoi(fields[2])
			continue
		}

		if curHash != "" {
			meta := metaCache[curHash]
			switch {
			case strings.HasPrefix(line, "author "):
				meta.Author = strings.TrimPrefix(line, "author ")
			case strings.HasPrefix(line, "author-time "):
				ts, _ := strconv.ParseInt(strings.TrimPrefix(line, "author-time "), 10, 64)
				meta.AuthorTime = ts
			case strings.HasPrefix(line, "summary "):
				meta.Summary = strings.TrimPrefix(line, "summary ")
			}
			metaCache[curHash] = meta
		}
	}

	return BlameResult{
		Path:       relPath,
		Truncated:  truncated,
		TotalLines: totalLines,
		Lines:      resultLines,
	}
}

// GetGraphLog fetches commits across all branches with parent hashes and ref decorations.
func GetGraphLog(repoPath string, limit, skip int) (GraphLogResult, error) {
	if limit <= 0 {
		limit = 100
	}
	if skip < 0 {
		skip = 0
	}
	// Fetch limit+1 to detect whether more commits exist; exclude refs/stash internals.
	args := []string{
		"log", "--branches", "--tags", "--remotes", "HEAD",
		fmt.Sprintf("-n%d", limit+1),
		fmt.Sprintf("--skip=%d", skip),
		"--pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e",
	}
	res := RunGit(repoPath, args...)
	if res.ExitCode != 0 {
		if strings.Contains(strings.ToLower(res.Stderr), "does not have any commits yet") {
			return GraphLogResult{Commits: []GraphCommitInfo{}, Command: res.Command}, nil
		}
		return GraphLogResult{Command: res.Command}, FormatGitError("Reading commit graph log", res)
	}

	commits := ParseGraphLog(res.Stdout)
	hasMore := false
	if len(commits) > limit {
		hasMore = true
		commits = commits[:limit]
	}

	// Report exact command for the requested limit in preview.
	exactCmd := FormatGitCommand(
		"log", "--branches", "--tags", "--remotes", "HEAD",
		fmt.Sprintf("-n%d", limit),
		fmt.Sprintf("--skip=%d", skip),
		"--pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e",
	)
	return GraphLogResult{
		Commits: commits,
		HasMore: hasMore,
		Command: exactCmd,
	}, nil
}

// SearchAllHistory searches all branch/tag/remote/HEAD commits (excluding stash) by grep/author.
func SearchAllHistory(repoPath, query, author string) (GraphLogResult, error) {
	args := []string{"log", "--branches", "--tags", "--remotes", "HEAD", "-n200", "-i"}
	if strings.TrimSpace(query) != "" {
		args = append(args, "--grep="+strings.TrimSpace(query))
	}
	if strings.TrimSpace(author) != "" {
		args = append(args, "--author="+strings.TrimSpace(author))
	}
	args = append(args, "--pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e")

	res := RunGit(repoPath, args...)
	if res.ExitCode != 0 {
		if strings.Contains(strings.ToLower(res.Stderr), "does not have any commits yet") {
			return GraphLogResult{Commits: []GraphCommitInfo{}, Command: res.Command}, nil
		}
		return GraphLogResult{Command: res.Command}, FormatGitError("Searching all commit history", res)
	}

	return GraphLogResult{
		Commits: ParseGraphLog(res.Stdout),
		HasMore: false,
		Command: res.Command,
	}, nil
}

// ParseGraphLog parses unit/record-separated git log output with parents and refs.
func ParseGraphLog(output string) []GraphCommitInfo {
	commits := make([]GraphCommitInfo, 0)
	records := strings.Split(output, "\x1e")
	for _, rec := range records {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		fields := strings.Split(rec, "\x1f")
		if len(fields) < 9 {
			continue
		}
		var parents []string
		if pStr := strings.TrimSpace(fields[2]); pStr != "" {
			parents = strings.Fields(pStr)
		} else {
			parents = []string{}
		}

		refs, isHead := parseRefDecorations(fields[3])
		ts, _ := strconv.ParseInt(strings.TrimSpace(fields[8]), 10, 64)

		commits = append(commits, GraphCommitInfo{
			Hash:         strings.TrimSpace(fields[0]),
			ShortHash:    strings.TrimSpace(fields[1]),
			Parents:      parents,
			Refs:         refs,
			IsHead:       isHead,
			Summary:      fields[4],
			Author:       fields[5],
			Email:        fields[6],
			RelativeTime: fields[7],
			Timestamp:    ts,
		})
	}
	return commits
}

func parseRefDecorations(raw string) ([]string, bool) {
	refs := make([]string, 0)
	isHead := false
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return refs, false
	}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		if strings.HasPrefix(p, "HEAD -> ") {
			isHead = true
			refs = append(refs, strings.TrimPrefix(p, "HEAD -> "))
			continue
		}
		if p == "HEAD" {
			isHead = true
			continue
		}
		// Keep local branches and tags; skip remote tracking refs for clarity if desired, or keep clean short names.
		if strings.Contains(p, "/") && !strings.HasPrefix(p, "tag: ") {
			continue
		}
		refs = append(refs, p)
	}
	return refs, isHead
}

// GetFileHistory returns up to 50 commits touching relPath, following renames.
func GetFileHistory(repoPath, relPath string) (FileHistoryResult, error) {
	const marker = "__SP_FH__"
	res := RunGit(repoPath,
		"log", "--follow", "--numstat",
		"--pretty=format:"+marker+"%H%x1f%h%x1f%s%x1f%an%x1f%ar%x1f%at",
		"-n", "50",
		"--", relPath,
	)
	if res.ExitCode != 0 {
		return FileHistoryResult{Command: res.Command}, FormatGitError("Reading file history for "+relPath, res)
	}

	entries := make([]FileHistoryEntry, 0)
	lines := strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n")
	var current *FileHistoryEntry

	for _, line := range lines {
		if strings.HasPrefix(line, marker) {
			if current != nil {
				entries = append(entries, *current)
			}
			fields := strings.Split(strings.TrimPrefix(line, marker), "\x1f")
			if len(fields) < 6 {
				current = nil
				continue
			}
			ts, _ := strconv.ParseInt(strings.TrimSpace(fields[5]), 10, 64)
			current = &FileHistoryEntry{
				Hash:         strings.TrimSpace(fields[0]),
				ShortHash:    strings.TrimSpace(fields[1]),
				Summary:      fields[2],
				Author:       fields[3],
				RelativeTime: fields[4],
				Timestamp:    ts,
				PathAtCommit: relPath,
			}
			continue
		}

		if current == nil || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) == 3 {
			if parts[0] == "-" || parts[1] == "-" {
				current.IsBinary = true
			} else {
				current.Added, _ = strconv.Atoi(parts[0])
				current.Deleted, _ = strconv.Atoi(parts[1])
			}
			rawPath := unquoteGitPath(parts[2])
			newP, oldP := parseRenameFromNumstat(rawPath)
			current.PathAtCommit = newP
			if oldP != "" && oldP != newP {
				current.RenamedFrom = oldP
			}
		}
	}
	if current != nil {
		entries = append(entries, *current)
	}

	return FileHistoryResult{
		Path:    relPath,
		Entries: entries,
		Command: res.Command,
	}, nil
}

// GetCommitFileDiff runs `git show` (or `git diff <hash>^1 <hash>` for merge commits) for a single file.
func GetCommitFileDiff(repoPath, hash, pathAtCommit string) (CommitDetail, error) {
	parents := getCommitParents(repoPath, hash)
	oldPath, newPath, renameInfo := detectRenamePairInCommit(repoPath, hash, pathAtCommit)

	var res GitResult
	if renameInfo != "" && oldPath != "" && newPath != "" {
		if len(parents) > 1 {
			res = RunGit(repoPath, "diff", "-M", hash+"^1", hash, "--", oldPath, newPath)
		} else {
			res = RunGit(repoPath, "show", "-M", "--format=", hash, "--", oldPath, newPath)
		}
	} else if len(parents) > 1 {
		res = RunGit(repoPath, "diff", hash+"^1", hash, "--", pathAtCommit)
	} else {
		res = RunGit(repoPath, "show", "--pretty=format:", hash, "--", pathAtCommit)
	}
	if res.ExitCode != 0 {
		return CommitDetail{Command: res.Command}, FormatGitError("Reading file diff at commit", res)
	}
	return CommitDetail{
		Parents:    parents,
		RenameInfo: renameInfo,
		Diffs:      ParseUnifiedDiff(res.Stdout),
		Command:    res.Command,
	}, nil
}

func detectRenamePairInCommit(repoPath, hash, pathAtCommit string) (string, string, string) {
	nsRes := RunGit(repoPath, "show", "--name-status", "-M", "--pretty=format:", hash)
	if nsRes.ExitCode != 0 {
		return "", "", ""
	}
	for _, line := range strings.Split(strings.ReplaceAll(nsRes.Stdout, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 && strings.HasPrefix(strings.TrimSpace(parts[0]), "R") {
			oldP := unquoteGitPath(parts[1])
			newP := unquoteGitPath(parts[2])
			if newP == pathAtCommit {
				return oldP, newP, fmt.Sprintf("renamed from %s → %s", oldP, newP)
			}
		}
	}
	return "", "", ""
}

func getCommitParents(repoPath, hash string) []string {
	res := RunGit(repoPath, "rev-list", "--parents", "-n", "1", hash)
	if res.ExitCode != 0 {
		return nil
	}
	fields := strings.Fields(strings.TrimSpace(res.Stdout))
	if len(fields) <= 1 {
		return nil
	}
	return fields[1:]
}

// GetFileAtCommit reads the full file content at a commit via `git show <hash>:<path>`.
func GetFileAtCommit(repoPath, hash, pathAtCommit string) (FileContentResult, error) {
	spec := hash + ":" + pathAtCommit
	res := RunGit(repoPath, "show", spec)
	if res.ExitCode != 0 {
		return FileContentResult{Command: res.Command}, FormatGitError("Reading file content at "+hash, res)
	}

	data := []byte(res.Stdout)
	sample := data
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	if bytes.IndexByte(sample, 0) >= 0 || !utf8.Valid(sample) {
		return FileContentResult{
			Hash:     hash,
			Path:     pathAtCommit,
			IsBinary: true,
			Lines:    []string{},
			Command:  res.Command,
		}, nil
	}

	text := strings.ReplaceAll(res.Stdout, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return FileContentResult{
		Hash:    hash,
		Path:    pathAtCommit,
		Lines:   lines,
		Command: res.Command,
	}, nil
}

func parseRenameFromNumstat(p string) (string, string) {
	if !strings.Contains(p, " => ") {
		return p, ""
	}
	if lBrace := strings.IndexByte(p, '{'); lBrace >= 0 {
		if rBrace := strings.IndexByte(p[lBrace:], '}'); rBrace >= 0 {
			rBrace += lBrace
			inner := p[lBrace+1 : rBrace]
			if arrow := strings.Index(inner, " => "); arrow >= 0 {
				oldPart := inner[:arrow]
				newPart := inner[arrow+4:]
				oldFull := strings.ReplaceAll(p[:lBrace]+oldPart+p[rBrace+1:], "//", "/")
				newFull := strings.ReplaceAll(p[:lBrace]+newPart+p[rBrace+1:], "//", "/")
				return newFull, oldFull
			}
		}
	}
	if arrow := strings.Index(p, " => "); arrow >= 0 {
		return p[arrow+4:], p[:arrow]
	}
	return p, ""
}

func isHexString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func formatRelativeUnixTime(ts int64) string {
	if ts <= 0 {
		return ""
	}
	d := time.Since(time.Unix(ts, 0))
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		m := int(d.Minutes())
		if m == 1 {
			return "1 minute ago"
		}
		return fmt.Sprintf("%d minutes ago", m)
	}
	if d < 24*time.Hour {
		h := int(d.Hours())
		if h == 1 {
			return "1 hour ago"
		}
		return fmt.Sprintf("%d hours ago", h)
	}
	days := int(d.Hours() / 24)
	if days < 30 {
		if days == 1 {
			return "1 day ago"
		}
		return fmt.Sprintf("%d days ago", days)
	}
	months := days / 30
	if months < 12 {
		if months == 1 {
			return "1 month ago"
		}
		return fmt.Sprintf("%d months ago", months)
	}
	years := days / 365
	if years <= 1 {
		return "1 year ago"
	}
	return fmt.Sprintf("%d years ago", years)
}
