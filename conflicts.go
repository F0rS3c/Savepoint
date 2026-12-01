package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ConflictFile represents one unmerged/conflicted file in the working tree.
type ConflictFile struct {
	Path       string `json:"path"`
	IndexCode  string `json:"indexCode"`
	WorkCode   string `json:"workCode"`
	HasMarkers bool   `json:"hasMarkers"`
}

// ConflictStatusResult summarizes all active conflicts and current branch.
type ConflictStatusResult struct {
	Branch        string         `json:"branch"`
	Files         []ConflictFile `json:"files"`
	HasConflicts  bool           `json:"hasConflicts"`
	RetainedStash string         `json:"retainedStash,omitempty"`
	Command       string         `json:"command"`
}

// ConflictMarkerLine represents one line of a conflicted working file.
type ConflictMarkerLine struct {
	LineNum int    `json:"lineNum"`
	Section string `json:"section"` // normal, marker_ours, ours, marker_sep, theirs, marker_theirs
	Content string `json:"content"`
}

// ConflictFileView holds the working file content with conflict blocks tagged.
type ConflictFileView struct {
	Path  string               `json:"path"`
	Lines []ConflictMarkerLine `json:"lines"`
}

// GetConflictStatus detects unmerged files from `git status --porcelain=v2 --branch`.
func GetConflictStatus(repoPath string) (ConflictStatusResult, error) {
	res := RunGit(repoPath, "status", "--porcelain=v2", "--branch")
	if res.ExitCode != 0 {
		return ConflictStatusResult{Command: res.Command}, FormatGitError("Checking conflict status", res)
	}
	st := ParsePorcelainV2(res.Stdout)

	conflicts := make([]ConflictFile, 0)
	for _, f := range st.Changed {
		if f.Status == "U" {
			conflicts = append(conflicts, ConflictFile{
				Path:       f.Path,
				IndexCode:  f.IndexCode,
				WorkCode:   f.WorkCode,
				HasMarkers: fileHasConflictMarkers(repoPath, f.Path),
			})
		}
	}

	stashRef := ""
	stashRes := RunGit(repoPath, "stash", "list", "-n", "1", "--format=%gd")
	if stashRes.ExitCode == 0 {
		stashRef = strings.TrimSpace(stashRes.Stdout)
	}

	return ConflictStatusResult{
		Branch:        st.Branch,
		Files:         conflicts,
		HasConflicts:  len(conflicts) > 0,
		RetainedStash: stashRef,
		Command:       res.Command,
	}, nil
}

// ReadConflictFile reads a working file and tags `<<<<<<<`, `=======`, `>>>>>>>` blocks.
func ReadConflictFile(repoPath, relPath string) (ConflictFileView, error) {
	fullPath := filepath.Join(repoPath, filepath.FromSlash(relPath))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return ConflictFileView{}, fmt.Errorf("could not read conflicted file %s: %w", relPath, err)
	}

	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rawLines := strings.Split(text, "\n")
	if len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	lines := make([]ConflictMarkerLine, 0, len(rawLines))
	section := "normal"

	for i, raw := range rawLines {
		lineSection := section
		switch {
		case strings.HasPrefix(raw, "<<<<<<<"):
			lineSection = "marker_ours"
			section = "ours"
		case strings.HasPrefix(raw, "=======") && section == "ours":
			lineSection = "marker_sep"
			section = "theirs"
		case strings.HasPrefix(raw, ">>>>>>>") && (section == "theirs" || section == "ours"):
			lineSection = "marker_theirs"
			section = "normal"
		}
		lines = append(lines, ConflictMarkerLine{
			LineNum: i + 1,
			Section: lineSection,
			Content: raw,
		})
	}

	return ConflictFileView{
		Path:  relPath,
		Lines: lines,
	}, nil
}

// ResolveConflictFile resolves one conflicted file using ours, theirs, or manual mark-resolved.
func ResolveConflictFile(repoPath, relPath, mode, existingSavepointID string) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	sp, cmds, err := getOrCreateReviewSavepoint(cleanRepo, "pre-conflict-resolve/"+time.Now().Format("20060102-150405"), existingSavepointID)
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("conflict resolution aborted because safety savepoint failed: %w", err)
	}

	switch mode {
	case "ours", "theirs":
		flag := "--" + mode
		coRes := RunGit(cleanRepo, "checkout", flag, "--", relPath)
		cmds = append(cmds, coRes.Command)
		if coRes.ExitCode != 0 {
			return ActionResult{Command: coRes.Command, Commands: cmds, Savepoint: &sp}, FormatGitError("Checking out "+mode+" version of "+relPath, coRes)
		}
	case "manual":
		// User edited externally; stage resolved file.
	default:
		return ActionResult{}, fmt.Errorf("unsupported conflict resolution mode %q", mode)
	}

	addRes := RunGit(cleanRepo, "add", "--", relPath)
	cmds = append(cmds, addRes.Command)
	if addRes.ExitCode != 0 {
		return ActionResult{Command: addRes.Command, Commands: cmds, Savepoint: &sp}, FormatGitError("Staging resolved file "+relPath, addRes)
	}

	labelMode := mode
	if mode == "ours" {
		labelMode = "current branch version"
	} else if mode == "theirs" {
		labelMode = "incoming version"
	} else {
		labelMode = "manual edit"
	}

	return ActionResult{
		Success:    true,
		Command:    strings.Join(cmds, " && "),
		Commands:   cmds,
		Message:    fmt.Sprintf("Resolved conflict in %s (%s)", relPath, labelMode),
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore from pre-conflict savepoint (conflict markers may need manual re-resolution)",
		Savepoint:  &sp,
	}, nil
}

// DropRetainedStash drops a retained stash entry after conflicts are resolved.
func DropRetainedStash(repoPath, stashRef string) (ActionResult, error) {
	if strings.TrimSpace(stashRef) == "" {
		stashRef = "stash@{0}"
	}
	res := RunGit(repoPath, "stash", "drop", stashRef)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Dropping retained stash "+stashRef, res)
	}
	return ActionResult{
		Success: true,
		Command: res.Command,
		Message: "Dropped retained stash " + stashRef,
	}, nil
}

func fileHasConflictMarkers(repoPath, relPath string) bool {
	fullPath := filepath.Join(repoPath, filepath.FromSlash(relPath))
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return false
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "<<<<<<<") || strings.HasPrefix(line, "=======") || strings.HasPrefix(line, ">>>>>>>") {
			return true
		}
	}
	return false
}
