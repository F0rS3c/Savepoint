package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxRetainedAutoSavepoints = 20

// ConflictIndexEntry stores one stage entry (1/2/3) from `git ls-files -u -s`.
type ConflictIndexEntry struct {
	Mode  string `json:"mode"`
	Hash  string `json:"hash"`
	Stage int    `json:"stage"`
	Path  string `json:"path"`
}

// Savepoint represents a snapshot of HEAD, tracked working/index state, and untracked files.
type Savepoint struct {
	ID              string               `json:"id"`
	Label           string               `json:"label"`
	Kind            string               `json:"kind,omitempty"` // "" or "conflict-snapshot"
	IsAuto          bool                 `json:"isAuto"`
	Expired         bool                 `json:"expired"`
	Timestamp       string               `json:"timestamp"`
	DisplayTime     string               `json:"displayTime"`
	HeadHash        string               `json:"headHash"`
	ShortHead       string               `json:"shortHead"`
	Branch          string               `json:"branch"`
	StashHash       string               `json:"stashHash"`
	UntrackedFiles  []string             `json:"untrackedFiles"`
	ConflictFiles   []string             `json:"conflictFiles,omitempty"`
	ConflictEntries []ConflictIndexEntry `json:"conflictEntries,omitempty"`
	SnapshotDir     string               `json:"snapshotDir,omitempty"`
}

// SavepointListResult bundles savepoints with retention and snapshot storage summary.
type SavepointListResult struct {
	Savepoints    []Savepoint `json:"savepoints"`
	TotalCount    int         `json:"totalCount"`
	ExpiredCount  int         `json:"expiredCount"`
	TotalBytes    int64       `json:"totalBytes"`
	TotalSizeText string      `json:"totalSizeText"`
}

// DeletePreview describes what deleting a savepoint will remove.
type DeletePreview struct {
	Savepoint Savepoint `json:"savepoint"`
	Commands  []string  `json:"commands"`
	Summary   string    `json:"summary"`
}

// RestorePreview describes what restoring a savepoint will change.
type RestorePreview struct {
	Savepoint         Savepoint        `json:"savepoint"`
	Files             []CommitFileStat `json:"files"`
	UntrackedFiles    []string         `json:"untrackedFiles"`
	Commands          []string         `json:"commands"`
	Summary           string           `json:"summary"`
	BranchMoveWarning string           `json:"branchMoveWarning,omitempty"`
}

// SavepointStore maps normalized repo paths to their savepoints (newest first).
type SavepointStore map[string][]Savepoint

func getAppDataDir() (string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("could not locate %%APPDATA%% directory: %w", err)
	}
	dir := filepath.Join(cfg, "Savepoint")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create Savepoint data directory: %w", err)
	}
	return dir, nil
}

func loadSavepoints() (SavepointStore, string, error) {
	dir, err := getAppDataDir()
	if err != nil {
		return nil, "", err
	}
	filePath := filepath.Join(dir, "savepoints.json")
	store := make(SavepointStore)
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return store, filePath, nil
		}
		return nil, filePath, fmt.Errorf("could not read savepoints.json: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return store, filePath, nil
	}
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, filePath, fmt.Errorf("could not parse savepoints.json: %w", err)
	}
	return store, filePath, nil
}

func writeSavepoints(filePath string, store SavepointStore) error {
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode savepoints: %w", err)
	}
	if err := os.WriteFile(filePath, data, 0o644); err != nil {
		return fmt.Errorf("could not write savepoints.json: %w", err)
	}
	return nil
}

// CreateRepoSavepoint captures HEAD, branch, tracked changes via git stash create/store,
// and untracked files copied into %APPDATA%\Savepoint\snapshots\<id>\.
func CreateRepoSavepoint(repoPath, label string) (Savepoint, []string, error) {
	cleanRepo := filepath.Clean(repoPath)
	now := time.Now()
	id := fmt.Sprintf("sp_%d", now.UnixNano())
	tsLabel := now.Format("20060102-150405")
	label = strings.TrimSpace(label)
	if label == "" {
		label = "savepoint/" + tsLabel
	}
	isAuto := isAutoSavepointLabel(label)

	var commands []string

	headRes := RunGit(cleanRepo, "rev-parse", "HEAD")
	headHash := ""
	shortHead := "(unborn)"
	if headRes.ExitCode == 0 {
		headHash = strings.TrimSpace(headRes.Stdout)
		if len(headHash) >= 7 {
			shortHead = headHash[:7]
		} else {
			shortHead = headHash
		}
	}

	branchRes := RunGit(cleanRepo, "branch", "--show-current")
	branch := strings.TrimSpace(branchRes.Stdout)
	if branch == "" {
		branch = "HEAD (detached)"
	}

	// Capture untracked files explicitly since `git stash create` does not include them.
	statusRes := RunGit(cleanRepo, "status", "--porcelain=v2", "--branch")
	if statusRes.ExitCode != 0 {
		return Savepoint{}, commands, FormatGitError("Checking repository status for savepoint", statusRes)
	}
	status := ParsePorcelainV2(statusRes.Stdout)

	appDir, err := getAppDataDir()
	if err != nil {
		return Savepoint{}, commands, err
	}
	snapDir := filepath.Join(appDir, "snapshots", id)
	untrackedList := make([]string, 0, len(status.Untracked))

	if len(status.Untracked) > 0 {
		if err := os.MkdirAll(snapDir, 0o755); err != nil {
			return Savepoint{}, commands, fmt.Errorf("could not create snapshot directory: %w", err)
		}
		for _, uf := range status.Untracked {
			src := filepath.Join(cleanRepo, filepath.FromSlash(uf.Path))
			dst := filepath.Join(snapDir, filepath.FromSlash(uf.Path))
			info, statErr := os.Stat(src)
			if statErr != nil || info.IsDir() {
				continue
			}
			if err := copyFile(src, dst); err != nil {
				return Savepoint{}, commands, fmt.Errorf("could not snapshot untracked file %s: %w", uf.Path, err)
			}
			untrackedList = append(untrackedList, uf.Path)
		}
	}

	// If index has unmerged entries, create a conflict-safe snapshot instead of git stash.
	if hasUnmergedEntries(cleanRepo) {
		return createConflictSnapshot(cleanRepo, appDir, id, label, isAuto, now, headHash, shortHead, branch, status.Untracked, commands)
	}

	// Capture tracked staged + unstaged changes without modifying the working tree.
	stashCreateRes := RunGit(cleanRepo, "stash", "create")
	commands = append(commands, stashCreateRes.Command)
	if stashCreateRes.ExitCode != 0 {
		return Savepoint{}, commands, FormatGitError("Creating git stash snapshot", stashCreateRes)
	}
	stashHash := strings.TrimSpace(stashCreateRes.Stdout)
	if stashHash != "" {
		storeRes := RunGit(cleanRepo, "stash", "store", "-m", label, stashHash)
		commands = append(commands, storeRes.Command)
		if storeRes.ExitCode != 0 {
			return Savepoint{}, commands, FormatGitError("Storing git stash snapshot", storeRes)
		}
	}

	sp := Savepoint{
		ID:             id,
		Label:          label,
		Kind:           "stash",
		IsAuto:         isAuto,
		Timestamp:      now.Format(time.RFC3339),
		DisplayTime:    now.Format("2006-01-02 15:04:05"),
		HeadHash:       headHash,
		ShortHead:      shortHead,
		Branch:         branch,
		StashHash:      stashHash,
		UntrackedFiles: untrackedList,
		SnapshotDir:    snapDir,
	}

	store, filePath, err := loadSavepoints()
	if err != nil {
		return Savepoint{}, commands, err
	}
	existing := store[cleanRepo]
	store[cleanRepo] = append([]Savepoint{sp}, existing...)
	if err := writeSavepoints(filePath, store); err != nil {
		return Savepoint{}, commands, err
	}

	return sp, commands, nil
}

// ListRepoSavepoints returns all saved savepoints for repoPath with auto/expired flags computed.
func ListRepoSavepoints(repoPath string) ([]Savepoint, error) {
	res, err := ListRepoSavepointsWithMeta(repoPath)
	if err != nil {
		return nil, err
	}
	return res.Savepoints, nil
}

// ListRepoSavepointsWithMeta returns savepoints plus retention and snapshot storage stats.
func ListRepoSavepointsWithMeta(repoPath string) (SavepointListResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	store, _, err := loadSavepoints()
	if err != nil {
		return SavepointListResult{}, err
	}
	raw := store[cleanRepo]
	if raw == nil {
		raw = []Savepoint{}
	}

	autoSeen := 0
	expiredCount := 0
	var totalBytes int64
	out := make([]Savepoint, len(raw))

	for i, sp := range raw {
		if !sp.IsAuto && isAutoSavepointLabel(sp.Label) {
			sp.IsAuto = true
		}
		if sp.IsAuto {
			autoSeen++
			sp.Expired = autoSeen > maxRetainedAutoSavepoints
			if sp.Expired {
				expiredCount++
			}
		} else {
			sp.Expired = false
		}
		if sp.SnapshotDir != "" {
			totalBytes += dirSizeBytes(sp.SnapshotDir)
		}
		out[i] = sp
	}

	return SavepointListResult{
		Savepoints:    out,
		TotalCount:    len(out),
		ExpiredCount:  expiredCount,
		TotalBytes:    totalBytes,
		TotalSizeText: formatByteSize(totalBytes),
	}, nil
}

// RenameRepoSavepoint updates a savepoint's label and its git stash message if a stash exists.
func RenameRepoSavepoint(repoPath, id, newLabel string) (Savepoint, []string, error) {
	cleanRepo := filepath.Clean(repoPath)
	newLabel = strings.TrimSpace(newLabel)
	if newLabel == "" {
		return Savepoint{}, nil, fmt.Errorf("savepoint label cannot be empty")
	}

	store, filePath, err := loadSavepoints()
	if err != nil {
		return Savepoint{}, nil, err
	}
	list := store[cleanRepo]
	idx := -1
	for i, sp := range list {
		if sp.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Savepoint{}, nil, fmt.Errorf("savepoint %s was not found for this repository", id)
	}

	sp := list[idx]
	var cmds []string
	if sp.StashHash != "" {
		if ref, ok := findStashRefByHash(cleanRepo, sp.StashHash); ok {
			dropRes := RunGit(cleanRepo, "stash", "drop", ref)
			cmds = append(cmds, dropRes.Command)
			if dropRes.ExitCode != 0 {
				return Savepoint{}, cmds, FormatGitError("Updating stash message (drop)", dropRes)
			}
		}
		storeRes := RunGit(cleanRepo, "stash", "store", "-m", newLabel, sp.StashHash)
		cmds = append(cmds, storeRes.Command)
		if storeRes.ExitCode != 0 {
			return Savepoint{}, cmds, FormatGitError("Updating stash message (store)", storeRes)
		}
	}

	sp.Label = newLabel
	list[idx] = sp
	store[cleanRepo] = list
	if err := writeSavepoints(filePath, store); err != nil {
		return Savepoint{}, cmds, err
	}
	return sp, cmds, nil
}

// PreviewDeleteRepoSavepoint computes exact cleanup commands before deleting a savepoint.
func PreviewDeleteRepoSavepoint(repoPath, id string) (DeletePreview, error) {
	cleanRepo := filepath.Clean(repoPath)
	sp, err := findSavepoint(cleanRepo, id)
	if err != nil {
		return DeletePreview{}, err
	}
	var cmds []string
	if sp.StashHash != "" {
		if ref, ok := findStashRefByHash(cleanRepo, sp.StashHash); ok {
			cmds = append(cmds, FormatGitCommand("stash", "drop", ref))
		}
	}
	if sp.SnapshotDir != "" && len(sp.UntrackedFiles) > 0 {
		cmds = append(cmds, fmt.Sprintf("remove snapshot folder %s", sp.SnapshotDir))
	}
	cmds = append(cmds, fmt.Sprintf("remove savepoint %s from savepoints.json", sp.ID))

	summary := fmt.Sprintf("Deletes savepoint %q (%s).", sp.Label, sp.ShortHead)
	if len(sp.UntrackedFiles) > 0 {
		summary += fmt.Sprintf(" Removes %d snapshotted untracked file(s).", len(sp.UntrackedFiles))
	}
	return DeletePreview{
		Savepoint: sp,
		Commands:  cmds,
		Summary:   summary,
	}, nil
}

// DeleteRepoSavepoint removes a savepoint record, its stash entry if present, and its snapshot folder.
func DeleteRepoSavepoint(repoPath, id string) ([]string, error) {
	cleanRepo := filepath.Clean(repoPath)
	store, filePath, err := loadSavepoints()
	if err != nil {
		return nil, err
	}
	list := store[cleanRepo]
	idx := -1
	for i, sp := range list {
		if sp.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, fmt.Errorf("savepoint %s was not found for this repository", id)
	}

	sp := list[idx]
	cmds, err := deleteSavepointArtifacts(cleanRepo, sp)
	if err != nil {
		return cmds, err
	}

	store[cleanRepo] = append(list[:idx], list[idx+1:]...)
	if err := writeSavepoints(filePath, store); err != nil {
		return cmds, err
	}
	return cmds, nil
}

// CleanupExpiredRepoSavepoints deletes all expired auto-savepoints for repoPath.
func CleanupExpiredRepoSavepoints(repoPath string) (int, []string, error) {
	cleanRepo := filepath.Clean(repoPath)
	meta, err := ListRepoSavepointsWithMeta(cleanRepo)
	if err != nil {
		return 0, nil, err
	}

	kept := make([]Savepoint, 0, len(meta.Savepoints))
	var allCmds []string
	deleted := 0

	for _, sp := range meta.Savepoints {
		if sp.Expired {
			cmds, delErr := deleteSavepointArtifacts(cleanRepo, sp)
			allCmds = append(allCmds, cmds...)
			if delErr != nil {
				return deleted, allCmds, delErr
			}
			deleted++
		} else {
			kept = append(kept, sp)
		}
	}

	store, filePath, err := loadSavepoints()
	if err != nil {
		return deleted, allCmds, err
	}
	store[cleanRepo] = kept
	if err := writeSavepoints(filePath, store); err != nil {
		return deleted, allCmds, err
	}
	return deleted, allCmds, nil
}

func deleteSavepointArtifacts(cleanRepo string, sp Savepoint) ([]string, error) {
	var cmds []string
	if sp.StashHash != "" {
		if ref, ok := findStashRefByHash(cleanRepo, sp.StashHash); ok {
			dropRes := RunGit(cleanRepo, "stash", "drop", ref)
			cmds = append(cmds, dropRes.Command)
			if dropRes.ExitCode != 0 {
				return cmds, FormatGitError("Dropping savepoint stash entry", dropRes)
			}
		}
	}
	if sp.SnapshotDir != "" {
		if err := os.RemoveAll(sp.SnapshotDir); err != nil {
			return cmds, fmt.Errorf("could not remove snapshot folder %s: %w", sp.SnapshotDir, err)
		}
	}
	return cmds, nil
}

func findStashRefByHash(repoPath, stashHash string) (string, bool) {
	if stashHash == "" {
		return "", false
	}
	res := RunGit(repoPath, "stash", "list", "--format=%gd%x1f%H")
	if res.ExitCode != 0 {
		return "", false
	}
	lines := strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, "\x1f", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[1]) == stashHash {
			return strings.TrimSpace(parts[0]), true
		}
	}
	return "", false
}

func isAutoSavepointLabel(label string) bool {
	prefixes := []string{
		"pre-discard/",
		"pre-restore/",
		"pre-switch/",
		"pre-reset/",
		"pre-amend/",
		"pre-branch-delete/",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(label, p) {
			return true
		}
	}
	return false
}

func dirSizeBytes(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// PreviewRestoreRepoSavepoint computes affected files and exact commands for restoring a savepoint.
func PreviewRestoreRepoSavepoint(repoPath, id string) (RestorePreview, error) {
	cleanRepo := filepath.Clean(repoPath)
	sp, err := findSavepoint(cleanRepo, id)
	if err != nil {
		return RestorePreview{}, err
	}

	var files []CommitFileStat
	if sp.StashHash != "" {
		diffRes := RunGit(cleanRepo, "diff", "--numstat", "HEAD", sp.StashHash)
		if diffRes.ExitCode == 0 {
			files = ParseNumstatList(diffRes.Stdout)
		}
	} else if sp.HeadHash != "" {
		diffRes := RunGit(cleanRepo, "diff", "--numstat", "HEAD", sp.HeadHash)
		if diffRes.ExitCode == 0 {
			files = ParseNumstatList(diffRes.Stdout)
		}
	}

	var cmds []string
	if hasUnmergedEntries(cleanRepo) {
		cmds = append(cmds, "git ls-files -u -s (create conflict-snapshot preserving conflict state)")
	} else {
		cmds = append(cmds, "git stash create (+ store pre-restore savepoint)")
	}
	if sp.Kind == "conflict-snapshot" {
		cmds = append(cmds, "git update-index --index-info (restore unmerged stages + worktree conflict files)")
	} else {
		if sp.HeadHash != "" {
			cmds = append(cmds, FormatGitCommand("reset", "--hard", sp.HeadHash))
		}
		if sp.StashHash != "" {
			cmds = append(cmds, FormatGitCommand("stash", "apply", "--index", sp.StashHash))
		}
	}

	branchMoveWarning := ""
	curHeadRes := RunGit(cleanRepo, "rev-parse", "HEAD")
	curBranchRes := RunGit(cleanRepo, "branch", "--show-current")
	curHead := strings.TrimSpace(curHeadRes.Stdout)
	curBranch := strings.TrimSpace(curBranchRes.Stdout)
	if curBranch != "" && sp.HeadHash != "" && curHead != "" && curHead != sp.HeadHash {
		curShort := curHead
		if len(curShort) > 7 {
			curShort = curShort[:7]
		}
		branchMoveWarning = fmt.Sprintf("This will move branch %s from %s to %s. Undo restores it.", curBranch, curShort, sp.ShortHead)
	}

	summary := fmt.Sprintf("Restores HEAD to %s (%s)", sp.ShortHead, sp.Branch)
	if sp.Kind == "conflict-snapshot" {
		summary = fmt.Sprintf("Restores conflicted state (%d file(s)) on %s (%s)", len(sp.ConflictFiles), sp.Branch, sp.ShortHead)
	} else if sp.StashHash != "" {
		summary += " and reapplies tracked working/staged changes"
	}
	if len(sp.UntrackedFiles) > 0 {
		summary += fmt.Sprintf(" plus %d untracked file(s)", len(sp.UntrackedFiles))
	}
	summary += ". A fresh safety savepoint of your current state will be created first."
	if hasUnmergedEntries(cleanRepo) {
		summary += " (Uses a conflict-snapshot that preserves the current conflict state.)"
	}

	return RestorePreview{
		Savepoint:         sp,
		Files:             files,
		UntrackedFiles:    sp.UntrackedFiles,
		Commands:          cmds,
		Summary:           summary,
		BranchMoveWarning: branchMoveWarning,
	}, nil
}

// RestoreRepoSavepoint creates a pre-restore savepoint of current state, then restores the target savepoint.
func RestoreRepoSavepoint(repoPath, id string) (Savepoint, []string, error) {
	cleanRepo := filepath.Clean(repoPath)
	sp, err := findSavepoint(cleanRepo, id)
	if err != nil {
		return Savepoint{}, nil, err
	}

	preSp, cmds, err := CreateRepoSavepoint(cleanRepo, "pre-restore/"+sp.ShortHead)
	if err != nil {
		return Savepoint{}, cmds, fmt.Errorf("failed to create safety savepoint before restore: %w", err)
	}

	if sp.Kind == "conflict-snapshot" {
		restCmds, restErr := restoreConflictSnapshot(cleanRepo, sp)
		cmds = append(cmds, restCmds...)
		return preSp, cmds, restErr
	}

	if sp.HeadHash != "" {
		resetRes := RunGit(cleanRepo, "reset", "--hard", sp.HeadHash)
		cmds = append(cmds, resetRes.Command)
		if resetRes.ExitCode != 0 {
			return preSp, cmds, FormatGitError("Resetting HEAD to savepoint", resetRes)
		}
	}

	if sp.StashHash != "" {
		applyRes := RunGit(cleanRepo, "stash", "apply", "--index", sp.StashHash)
		cmds = append(cmds, applyRes.Command)
		if applyRes.ExitCode != 0 {
			// Fall back without --index if index state conflicts.
			fallbackRes := RunGit(cleanRepo, "stash", "apply", sp.StashHash)
			cmds = append(cmds, fallbackRes.Command)
			if fallbackRes.ExitCode != 0 {
				if cf, cfErr := GetConflictStatus(cleanRepo); cfErr == nil && cf.HasConflicts {
					// Conflicts detected; allow caller to surface Conflict Resolver.
				} else {
					return preSp, cmds, FormatGitError("Applying savepoint stash", fallbackRes)
				}
			}
		}
	}

	// Restore any snapshotted untracked files.
	if sp.SnapshotDir != "" && len(sp.UntrackedFiles) > 0 {
		for _, relPath := range sp.UntrackedFiles {
			src := filepath.Join(sp.SnapshotDir, filepath.FromSlash(relPath))
			dst := filepath.Join(cleanRepo, filepath.FromSlash(relPath))
			if _, statErr := os.Stat(src); statErr == nil {
				if copyErr := copyFile(src, dst); copyErr != nil {
					return preSp, cmds, fmt.Errorf("restored tracked state, but failed to restore untracked file %s: %w", relPath, copyErr)
				}
			}
		}
	}

	return preSp, cmds, nil
}

func findSavepoint(cleanRepo, id string) (Savepoint, error) {
	list, err := ListRepoSavepoints(cleanRepo)
	if err != nil {
		return Savepoint{}, err
	}
	for _, sp := range list {
		if sp.ID == id {
			return sp, nil
		}
	}
	return Savepoint{}, fmt.Errorf("savepoint %s was not found for this repository", id)
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func hasUnmergedEntries(repoPath string) bool {
	res := RunGit(repoPath, "ls-files", "-u")
	return res.ExitCode == 0 && strings.TrimSpace(res.Stdout) != ""
}

func createConflictSnapshot(
	cleanRepo, appDir, id, label string,
	isAuto bool,
	now time.Time,
	headHash, shortHead, branch string,
	untracked []StatusFile,
	commands []string,
) (Savepoint, []string, error) {
	lsRes := RunGit(cleanRepo, "ls-files", "-u", "-s")
	commands = append(commands, lsRes.Command)
	if lsRes.ExitCode != 0 {
		return Savepoint{}, commands, FormatGitError("Reading unmerged index entries for conflict snapshot", lsRes)
	}

	entries := make([]ConflictIndexEntry, 0)
	seenPaths := make(map[string]struct{})
	conflictFiles := make([]string, 0)

	for _, line := range strings.Split(strings.ReplaceAll(lsRes.Stdout, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		tabParts := strings.SplitN(line, "\t", 2)
		if len(tabParts) != 2 {
			continue
		}
		meta := strings.Fields(tabParts[0])
		if len(meta) < 3 {
			continue
		}
		stage := 0
		fmt.Sscanf(meta[2], "%d", &stage)
		p := unquoteGitPath(tabParts[1])
		entries = append(entries, ConflictIndexEntry{
			Mode:  meta[0],
			Hash:  meta[1],
			Stage: stage,
			Path:  p,
		})
		if _, ok := seenPaths[p]; !ok {
			seenPaths[p] = struct{}{}
			conflictFiles = append(conflictFiles, p)
		}
	}

	tsFolder := now.Format("20060102-150405.000000000")
	backupDir := filepath.Join(appDir, "conflict-backups", tsFolder)
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return Savepoint{}, commands, fmt.Errorf("could not create conflict backup directory: %w", err)
	}

	for _, p := range conflictFiles {
		src := filepath.Join(cleanRepo, filepath.FromSlash(p))
		dst := filepath.Join(backupDir, filepath.FromSlash(p))
		if _, statErr := os.Stat(src); statErr == nil {
			if err := copyFile(src, dst); err != nil {
				return Savepoint{}, commands, fmt.Errorf("could not backup conflicted file %s: %w", p, err)
			}
		}
	}

	untrackedList := make([]string, 0, len(untracked))
	for _, uf := range untracked {
		src := filepath.Join(cleanRepo, filepath.FromSlash(uf.Path))
		dst := filepath.Join(backupDir, filepath.FromSlash(uf.Path))
		if info, statErr := os.Stat(src); statErr == nil && !info.IsDir() {
			if err := copyFile(src, dst); err == nil {
				untrackedList = append(untrackedList, uf.Path)
			}
		}
	}

	sp := Savepoint{
		ID:              id,
		Label:           label,
		Kind:            "conflict-snapshot",
		IsAuto:          isAuto,
		Timestamp:       now.Format(time.RFC3339),
		DisplayTime:     now.Format("2006-01-02 15:04:05"),
		HeadHash:        headHash,
		ShortHead:       shortHead,
		Branch:          branch,
		UntrackedFiles:  untrackedList,
		ConflictFiles:   conflictFiles,
		ConflictEntries: entries,
		SnapshotDir:     backupDir,
	}

	store, filePath, err := loadSavepoints()
	if err != nil {
		return Savepoint{}, commands, err
	}
	store[cleanRepo] = append([]Savepoint{sp}, store[cleanRepo]...)
	if err := writeSavepoints(filePath, store); err != nil {
		return Savepoint{}, commands, err
	}
	return sp, commands, nil
}

func restoreConflictSnapshot(cleanRepo string, sp Savepoint) ([]string, error) {
	var cmds []string
	if len(sp.ConflictFiles) > 0 {
		rmArgs := append([]string{"update-index", "--force-remove", "--"}, sp.ConflictFiles...)
		rmRes := RunGit(cleanRepo, rmArgs...)
		cmds = append(cmds, rmRes.Command)
		if rmRes.ExitCode != 0 {
			return cmds, FormatGitError("Clearing resolved index entries before conflict restore", rmRes)
		}
	}

	if len(sp.ConflictEntries) > 0 {
		var indexInfo strings.Builder
		for _, e := range sp.ConflictEntries {
			indexInfo.WriteString(fmt.Sprintf("%s %s %d\t%s\n", e.Mode, e.Hash, e.Stage, e.Path))
		}
		idxRes := RunGitWithStdin(cleanRepo, indexInfo.String(), "update-index", "--index-info")
		cmds = append(cmds, idxRes.Command)
		if idxRes.ExitCode != 0 {
			return cmds, FormatGitError("Restoring unmerged index entries", idxRes)
		}
	}

	if sp.SnapshotDir != "" {
		for _, p := range sp.ConflictFiles {
			src := filepath.Join(sp.SnapshotDir, filepath.FromSlash(p))
			dst := filepath.Join(cleanRepo, filepath.FromSlash(p))
			if _, statErr := os.Stat(src); statErr == nil {
				if err := copyFile(src, dst); err != nil {
					return cmds, fmt.Errorf("could not restore conflicted worktree file %s: %w", p, err)
				}
			}
		}
		for _, u := range sp.UntrackedFiles {
			src := filepath.Join(sp.SnapshotDir, filepath.FromSlash(u))
			dst := filepath.Join(cleanRepo, filepath.FromSlash(u))
			if _, statErr := os.Stat(src); statErr == nil {
				_ = copyFile(src, dst)
			}
		}
	}
	return cmds, nil
}
