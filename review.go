package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ReviewFile represents one changed file in Review mode.
type ReviewFile struct {
	Path      string `json:"path"`
	Status    string `json:"status"` // M, A, D, R
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	IsBinary  bool   `json:"isBinary"`
	Reviewed  bool   `json:"reviewed"`
	DiffHash  string `json:"diffHash"`
	KeptHunks int    `json:"keptHunks"`
	Source    string `json:"source"` // tracked, untracked_new, untracked_mod, untracked_del
}

// ReviewSummary holds the full Review mode state for a baseline.
type ReviewSummary struct {
	BaselineKey   string       `json:"baselineKey"`
	BaselineLabel string       `json:"baselineLabel"`
	BaselineTime  string       `json:"baselineTime"`
	IsSavepoint   bool         `json:"isSavepoint"`
	SavepointID   string       `json:"savepointId,omitempty"`
	FilesChanged  int          `json:"filesChanged"`
	FilesAdded    int          `json:"filesAdded"`
	FilesDeleted  int          `json:"filesDeleted"`
	TotalAdded    int          `json:"totalAdded"`
	TotalDeleted  int          `json:"totalDeleted"`
	KeptHunks     int          `json:"keptHunks"`
	ReviewedCount int          `json:"reviewedCount"`
	TotalFiles    int          `json:"totalFiles"`
	Files         []ReviewFile `json:"files"`
	Commands      []string     `json:"commands"`
}

// RepoReviewState persists reviewed file diff-hashes and selected baseline per repo.
type RepoReviewState struct {
	BaselineKey string            `json:"baselineKey"`
	Reviewed    map[string]string `json:"reviewed"` // path -> diffHash
}

type ReviewStore map[string]RepoReviewState

func loadReviewStore() (ReviewStore, string, error) {
	dir, err := getAppDataDir()
	if err != nil {
		return nil, "", err
	}
	filePath := filepath.Join(dir, "review.json")
	store := make(ReviewStore)
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return store, filePath, nil
		}
		return nil, filePath, fmt.Errorf("could not read review.json: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return store, filePath, nil
	}
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, filePath, fmt.Errorf("could not parse review.json: %w", err)
	}
	return store, filePath, nil
}

func writeReviewStore(filePath string, store ReviewStore) error {
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode review.json: %w", err)
	}
	return os.WriteFile(filePath, data, 0o644)
}

// KeepHunkPreview describes how KeepReviewHunk will stage the hunk and whether it overlaps HEAD<->baseline.
type KeepHunkPreview struct {
	Overlapped bool     `json:"overlapped"`
	Warning    string   `json:"warning,omitempty"`
	Commands   []string `json:"commands"`
}

func resolveBaseline(repoPath, baselineKey string) (string, *Savepoint, error) {
	list, err := ListRepoSavepoints(repoPath)
	if err != nil {
		return "", nil, err
	}

	if baselineKey == "" {
		store, _, sErr := loadReviewStore()
		if sErr == nil {
			if rs, ok := store[filepath.Clean(repoPath)]; ok && rs.BaselineKey != "" {
				baselineKey = rs.BaselineKey
			}
		}
	}

	if baselineKey == "" || baselineKey == "last" {
		if len(list) > 0 {
			sp := list[0]
			return "sp:" + sp.ID, &sp, nil
		}
		return "head", nil, nil
	}

	if baselineKey == "head" {
		return "head", nil, nil
	}

	if strings.HasPrefix(baselineKey, "sp:") {
		id := strings.TrimPrefix(baselineKey, "sp:")
		for _, sp := range list {
			if sp.ID == id {
				copySp := sp
				return baselineKey, &copySp, nil
			}
		}
		if len(list) > 0 {
			sp := list[0]
			return "sp:" + sp.ID, &sp, nil
		}
		return "head", nil, nil
	}

	return "head", nil, nil
}

// GetReviewSummary computes all changes between the chosen baseline and current working tree.
func GetReviewSummary(repoPath, baselineKey string) (ReviewSummary, error) {
	cleanRepo := filepath.Clean(repoPath)
	resolvedKey, sp, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return ReviewSummary{}, err
	}

	store, storePath, err := loadReviewStore()
	if err != nil {
		return ReviewSummary{}, err
	}
	repoState := store[cleanRepo]
	if repoState.Reviewed == nil {
		repoState.Reviewed = make(map[string]string)
	}
	repoState.BaselineKey = resolvedKey

	var commands []string
	files := make([]ReviewFile, 0)

	statusRes := RunGit(cleanRepo, "status", "--porcelain=v2", "--branch")
	if statusRes.ExitCode != 0 {
		return ReviewSummary{}, FormatGitError("Reading working tree status for review", statusRes)
	}
	commands = append(commands, statusRes.Command)
	status := ParsePorcelainV2(statusRes.Stdout)

	untrackedNow := make(map[string]struct{}, len(status.Untracked))
	for _, u := range status.Untracked {
		untrackedNow[u.Path] = struct{}{}
	}

	if sp != nil {
		baseRef := sp.HeadHash
		if sp.StashHash != "" {
			baseRef = sp.StashHash
		}

		if baseRef != "" {
			numRes := RunGit(cleanRepo, "diff", "--numstat", baseRef, "--")
			if numRes.ExitCode == 0 {
				commands = append(commands, numRes.Command)
				numMap := ParseNumstat(numRes.Stdout)

				nameStRes := RunGit(cleanRepo, "diff", "--name-status", "-M", baseRef, "--")
				statusMap := parseNameStatusMap(nameStRes.Stdout)

				diffRes := RunGit(cleanRepo, "diff", baseRef, "--")
				diffMap := indexDiffsByPath(ParseUnifiedDiff(diffRes.Stdout))

				for p, st := range numMap {
					fileSt := statusMap[p]
					if fileSt == "" {
						fileSt = "M"
					}
					df := diffMap[p]
					markKeptHunks(cleanRepo, baseRef, p, &df)
					keptCnt := countKeptHunks(df)
					hash := computeDiffHash(df, p, fileSt)
					files = append(files, ReviewFile{
						Path:      p,
						Status:    fileSt,
						Added:     st.Added,
						Deleted:   st.Deleted,
						IsBinary:  st.IsBinary,
						DiffHash:  hash,
						KeptHunks: keptCnt,
						Source:    "tracked",
					})
				}
			}
		}

		snapUntracked := make(map[string]struct{}, len(sp.UntrackedFiles))
		for _, up := range sp.UntrackedFiles {
			snapUntracked[up] = struct{}{}
		}

		// Current untracked files: new vs modified since snapshot.
		for up := range untrackedNow {
			if _, inSnap := snapUntracked[up]; !inSnap {
				df, _ := BuildUntrackedDiff(cleanRepo, up)
				added := countDiffAdded(df)
				files = append(files, ReviewFile{
					Path:     up,
					Status:   "A",
					Added:    added,
					IsBinary: df.IsBinary,
					DiffHash: computeDiffHash(df, up, "A"),
					Source:   "untracked_new",
				})
			} else if sp.SnapshotDir != "" {
				snapFile := filepath.Join(sp.SnapshotDir, filepath.FromSlash(up))
				workFile := filepath.Join(cleanRepo, filepath.FromSlash(up))
				noIdx := RunGit(cleanRepo, "diff", "--no-index", "--", snapFile, workFile)
				if noIdx.ExitCode == 1 {
					parsed := ParseUnifiedDiff(noIdx.Stdout)
					var df DiffFile
					if len(parsed) > 0 {
						df = parsed[0]
					}
					files = append(files, ReviewFile{
						Path:     up,
						Status:   "M",
						Added:    countDiffAdded(df),
						Deleted:  countDiffDeleted(df),
						IsBinary: df.IsBinary,
						DiffHash: computeDiffHash(df, up, "M"),
						Source:   "untracked_mod",
					})
				}
			}
		}

		// Snapshot untracked files that are now absent (and not tracked in baseline).
		for up := range snapUntracked {
			if _, stillHere := untrackedNow[up]; stillHere {
				continue
			}
			fullWork := filepath.Join(cleanRepo, filepath.FromSlash(up))
			if _, statErr := os.Stat(fullWork); statErr == nil {
				continue
			}
			snapFile := filepath.Join(sp.SnapshotDir, filepath.FromSlash(up))
			deletedLines := countFileLines(snapFile)
			files = append(files, ReviewFile{
				Path:     up,
				Status:   "D",
				Deleted:  deletedLines,
				DiffHash: hashString("deleted:" + up + ":" + fmt.Sprint(deletedLines)),
				Source:   "untracked_del",
			})
		}
	} else {
		// HEAD baseline
		hasHead := RunGit(cleanRepo, "rev-parse", "--verify", "HEAD").ExitCode == 0
		if hasHead {
			numRes := RunGit(cleanRepo, "diff", "--numstat", "HEAD", "--")
			if numRes.ExitCode == 0 {
				commands = append(commands, numRes.Command)
				numMap := ParseNumstat(numRes.Stdout)
				nameStRes := RunGit(cleanRepo, "diff", "--name-status", "-M", "HEAD", "--")
				statusMap := parseNameStatusMap(nameStRes.Stdout)
				diffRes := RunGit(cleanRepo, "diff", "HEAD", "--")
				diffMap := indexDiffsByPath(ParseUnifiedDiff(diffRes.Stdout))

				for p, st := range numMap {
					fileSt := statusMap[p]
					if fileSt == "" {
						fileSt = "M"
					}
					df := diffMap[p]
					markKeptHunks(cleanRepo, "HEAD", p, &df)
					keptCnt := countKeptHunks(df)
					files = append(files, ReviewFile{
						Path:      p,
						Status:    fileSt,
						Added:     st.Added,
						Deleted:   st.Deleted,
						IsBinary:  st.IsBinary,
						DiffHash:  computeDiffHash(df, p, fileSt),
						KeptHunks: keptCnt,
						Source:    "tracked",
					})
				}
			}
		}
		for up := range untrackedNow {
			df, _ := BuildUntrackedDiff(cleanRepo, up)
			files = append(files, ReviewFile{
				Path:     up,
				Status:   "A",
				Added:    countDiffAdded(df),
				IsBinary: df.IsBinary,
				DiffHash: computeDiffHash(df, up, "A"),
				Source:   "untracked_new",
			})
		}
	}

	// Sync reviewed marks & auto-clear when diffHash changed.
	reviewedChanged := false
	reviewedCount := 0
	var filesChanged, filesAdded, filesDeleted, totalAdded, totalDeleted, totalKeptHunks int

	for i := range files {
		f := &files[i]
		totalAdded += f.Added
		totalDeleted += f.Deleted
		totalKeptHunks += f.KeptHunks
		switch f.Status {
		case "A":
			filesAdded++
		case "D":
			filesDeleted++
		default:
			filesChanged++
		}

		if savedHash, ok := repoState.Reviewed[f.Path]; ok {
			if savedHash == f.DiffHash {
				f.Reviewed = true
				reviewedCount++
			} else {
				delete(repoState.Reviewed, f.Path)
				reviewedChanged = true
			}
		}
	}

	store[cleanRepo] = repoState
	if reviewedChanged || baselineKey != "" {
		_ = writeReviewStore(storePath, store)
	}

	label := "HEAD (working tree)"
	bTime := ""
	isSp := false
	spID := ""
	if sp != nil {
		label = sp.Label
		bTime = sp.DisplayTime
		isSp = true
		spID = sp.ID
	}

	return ReviewSummary{
		BaselineKey:   resolvedKey,
		BaselineLabel: label,
		BaselineTime:  bTime,
		IsSavepoint:   isSp,
		SavepointID:   spID,
		FilesChanged:  filesChanged,
		FilesAdded:    filesAdded,
		FilesDeleted:  filesDeleted,
		TotalAdded:    totalAdded,
		TotalDeleted:  totalDeleted,
		KeptHunks:     totalKeptHunks,
		ReviewedCount: reviewedCount,
		TotalFiles:    len(files),
		Files:         files,
		Commands:      commands,
	}, nil
}

// GetReviewFileDiff returns the baseline-vs-current diff for a file in Review mode.
func GetReviewFileDiff(repoPath, baselineKey, relPath, source string) (DiffFile, string, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, sp, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return DiffFile{}, "", err
	}

	if source == "untracked_new" {
		df, bErr := BuildUntrackedDiff(cleanRepo, relPath)
		return df, fmt.Sprintf("Preview: read untracked file %s", relPath), bErr
	}
	if source == "untracked_mod" && sp != nil && sp.SnapshotDir != "" {
		snapFile := filepath.Join(sp.SnapshotDir, filepath.FromSlash(relPath))
		workFile := filepath.Join(cleanRepo, filepath.FromSlash(relPath))
		res := RunGit(cleanRepo, "diff", "--no-index", "--", snapFile, workFile)
		diffs := ParseUnifiedDiff(res.Stdout)
		if len(diffs) > 0 {
			diffs[0].OldPath = relPath
			diffs[0].NewPath = relPath
			return diffs[0], res.Command, nil
		}
		return DiffFile{OldPath: relPath, NewPath: relPath}, res.Command, nil
	}
	if source == "untracked_del" && sp != nil && sp.SnapshotDir != "" {
		snapFile := filepath.Join(sp.SnapshotDir, filepath.FromSlash(relPath))
		data, rErr := os.ReadFile(snapFile)
		if rErr != nil {
			return DiffFile{}, "", rErr
		}
		lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
		hunk := DiffHunk{
			Index:    0,
			Header:   fmt.Sprintf("@@ -1,%d +0,0 @@ (deleted since savepoint)", len(lines)),
			OldStart: 1,
			OldCount: len(lines),
		}
		for i, l := range lines {
			hunk.Lines = append(hunk.Lines, DiffLine{Type: "del", OldLine: i + 1, Content: l})
		}
		return DiffFile{OldPath: relPath, NewPath: relPath, Hunks: []DiffHunk{hunk}}, "Preview: compare deleted file against savepoint snapshot", nil
	}

	baseRef := "HEAD"
	if sp != nil {
		if sp.StashHash != "" {
			baseRef = sp.StashHash
		} else if sp.HeadHash != "" {
			baseRef = sp.HeadHash
		}
	}
	res := RunGit(cleanRepo, "diff", baseRef, "--", relPath)
	if res.ExitCode != 0 {
		return DiffFile{Command: res.Command}, res.Command, FormatGitError("Reading review diff for "+relPath, res)
	}
	diffs := ParseUnifiedDiff(res.Stdout)
	if len(diffs) == 0 {
		return DiffFile{OldPath: relPath, NewPath: relPath, Hunks: []DiffHunk{}}, res.Command, nil
	}
	df := diffs[0]
	markKeptHunks(cleanRepo, baseRef, relPath, &df)
	return df, res.Command, nil
}

// ToggleReviewMark persists or clears the reviewed mark for a file using its diffHash.
func ToggleReviewMark(repoPath, relPath, diffHash string, reviewed bool) error {
	cleanRepo := filepath.Clean(repoPath)
	store, filePath, err := loadReviewStore()
	if err != nil {
		return err
	}
	rs := store[cleanRepo]
	if rs.Reviewed == nil {
		rs.Reviewed = make(map[string]string)
	}
	if reviewed {
		rs.Reviewed[relPath] = diffHash
	} else {
		delete(rs.Reviewed, relPath)
	}
	store[cleanRepo] = rs
	return writeReviewStore(filePath, store)
}

// RevertReviewHunk reverts a single hunk against the working tree (`git apply --reverse -`),
// creating or reusing a `pre-review-revert/<file>` savepoint first.
func RevertReviewHunk(repoPath, baselineKey, relPath string, hunkIndex int, existingSavepointID string) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	df, _, err := GetReviewFileDiff(cleanRepo, baselineKey, relPath, "tracked")
	if err != nil {
		return ActionResult{}, err
	}
	patch, err := BuildHunkPatch(df, hunkIndex)
	if err != nil {
		return ActionResult{}, err
	}

	sp, cmds, err := getOrCreateReviewSavepoint(cleanRepo, "pre-review-revert/"+filepath.Base(relPath), existingSavepointID)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}

	res := RunGitWithStdin(cleanRepo, patch, "apply", "--reverse", "-")
	cmds = append(cmds, res.Command)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command, Commands: cmds, Savepoint: &sp}, FormatGitError("Reverting hunk in working tree", res)
	}

	hunkHeader := df.Hunks[hunkIndex].Header
	return ActionResult{
		Success:    true,
		Command:    res.Command,
		Commands:   cmds,
		Message:    fmt.Sprintf("Reverted hunk %s of %s", hunkHeader, relPath),
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore pre-review-revert savepoint (" + sp.Label + ")",
		Savepoint:  &sp,
	}, nil
}

// PreviewKeepReviewHunk checks whether keeping hunkIndex overlaps HEAD<->baseline changes.
func PreviewKeepReviewHunk(repoPath, baselineKey, relPath string, hunkIndex int) (KeepHunkPreview, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, sp, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return KeepHunkPreview{}, err
	}
	df, _, err := GetReviewFileDiff(cleanRepo, baselineKey, relPath, "tracked")
	if err != nil {
		return KeepHunkPreview{}, err
	}
	if df.IsBinary {
		return KeepHunkPreview{Commands: []string{FormatGitCommand("add", "--", relPath)}}, nil
	}
	baseRef := baselineRefForSavepoint(sp)
	if !fileExistsInRef(cleanRepo, "HEAD", relPath) && !fileExistsInRef(cleanRepo, baseRef, relPath) {
		return KeepHunkPreview{Commands: []string{FormatGitCommand("add", "--", relPath)}}, nil
	}
	if _, statErr := os.Stat(filepath.Join(cleanRepo, filepath.FromSlash(relPath))); os.IsNotExist(statErr) {
		return KeepHunkPreview{Commands: []string{FormatGitCommand("add", "-u", "--", relPath)}}, nil
	}

	_, overlapped, _, err := computeStagedContentForHunk(cleanRepo, baseRef, relPath, df, hunkIndex)
	if err != nil {
		return KeepHunkPreview{}, err
	}
	mode := getIndexFileMode(cleanRepo, relPath)
	cmds := []string{
		FormatGitCommand("hash-object", "-w", "--stdin"),
		FormatGitCommand("update-index", "--add", "--cacheinfo", mode+",<hash>,"+relPath),
	}
	warn := ""
	if overlapped {
		warn = "These lines also changed before the baseline savepoint, so staging includes those earlier changes too."
	}
	return KeepHunkPreview{
		Overlapped: overlapped,
		Warning:    warn,
		Commands:   cmds,
	}, nil
}

// KeepReviewHunk stages a review hunk by computing the exact staged file content and writing it
// to the index via `git hash-object -w --stdin` + `git update-index --add --cacheinfo`.
func KeepReviewHunk(repoPath, baselineKey, relPath string, hunkIndex int) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, sp, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return ActionResult{}, err
	}
	df, _, err := GetReviewFileDiff(cleanRepo, baselineKey, relPath, "tracked")
	if err != nil {
		return ActionResult{}, err
	}
	if hunkIndex < 0 || hunkIndex >= len(df.Hunks) {
		return ActionResult{}, fmt.Errorf("hunk index %d is out of range", hunkIndex)
	}
	hunkHeader := df.Hunks[hunkIndex].Header

	// Special cases: binary, added file, deleted file.
	baseRef := baselineRefForSavepoint(sp)
	inHead := fileExistsInRef(cleanRepo, "HEAD", relPath)
	inBase := fileExistsInRef(cleanRepo, baseRef, relPath)
	_, workStatErr := os.Stat(filepath.Join(cleanRepo, filepath.FromSlash(relPath)))

	if df.IsBinary || (!inHead && !inBase) {
		addRes := RunGit(cleanRepo, "add", "--", relPath)
		if addRes.ExitCode != 0 {
			return ActionResult{Command: addRes.Command}, FormatGitError("Staging "+relPath, addRes)
		}
		return ActionResult{
			Success:    true,
			Command:    addRes.Command,
			Message:    fmt.Sprintf("Kept (staged) %s", relPath),
			UndoType:   "unstage",
			UndoTarget: relPath,
			UndoLabel:  "Unstage " + relPath,
		}, nil
	}
	if os.IsNotExist(workStatErr) {
		addRes := RunGit(cleanRepo, "add", "-u", "--", relPath)
		if addRes.ExitCode != 0 {
			return ActionResult{Command: addRes.Command}, FormatGitError("Staging deletion of "+relPath, addRes)
		}
		return ActionResult{
			Success:    true,
			Command:    addRes.Command,
			Message:    fmt.Sprintf("Kept (staged) deletion of %s", relPath),
			UndoType:   "unstage",
			UndoTarget: relPath,
			UndoLabel:  "Unstage " + relPath,
		}, nil
	}

	stagedContent, overlapped, prevIndexHash, err := computeStagedContentForHunk(cleanRepo, baseRef, relPath, df, hunkIndex)
	if err != nil {
		return ActionResult{}, err
	}

	hashRes := RunGitWithStdin(cleanRepo, stagedContent, "hash-object", "-w", "--stdin")
	if hashRes.ExitCode != 0 {
		return ActionResult{Command: hashRes.Command}, FormatGitError("Hashing staged content for "+relPath, hashRes)
	}
	blobHash := strings.TrimSpace(hashRes.Stdout)

	mode := getIndexFileMode(cleanRepo, relPath)
	cacheInfo := fmt.Sprintf("%s,%s,%s", mode, blobHash, relPath)
	updRes := RunGit(cleanRepo, "update-index", "--add", "--cacheinfo", cacheInfo)
	cmds := []string{hashRes.Command, updRes.Command}
	if updRes.ExitCode != 0 {
		return ActionResult{Command: strings.Join(cmds, " && "), Commands: cmds}, FormatGitError("Updating index for "+relPath, updRes)
	}

	msg := fmt.Sprintf("Kept (staged) hunk %s of %s", hunkHeader, relPath)
	if overlapped {
		msg += " (included pre-baseline changes on overlapping lines)"
	}
	undoType := "unstage"
	undoTarget := relPath
	if prevIndexHash != "" {
		undoType = "restore_index_blob"
		undoTarget = mode + "\x1f" + prevIndexHash + "\x1f" + relPath
	}
	return ActionResult{
		Success:    true,
		Command:    strings.Join(cmds, " && "),
		Commands:   cmds,
		Message:    msg,
		UndoType:   undoType,
		UndoTarget: undoTarget,
		UndoLabel:  fmt.Sprintf("Unkeep hunk %s of %s", hunkHeader, relPath),
	}, nil
}

// KeepAllReview stages only the specified review-scope files via `git add -A -- <paths...>`.
func KeepAllReview(repoPath string, paths []string) (ActionResult, error) {
	if len(paths) == 0 {
		return ActionResult{}, fmt.Errorf("no review files to stage")
	}
	args := append([]string{"add", "-A", "--"}, paths...)
	res := RunGit(repoPath, args...)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Keeping all review files", res)
	}
	return ActionResult{
		Success:    true,
		Command:    res.Command,
		Message:    fmt.Sprintf("Kept (staged) %d review file(s)", len(paths)),
		UndoType:   "unstage_paths",
		UndoTarget: strings.Join(paths, "\x1f"),
		UndoLabel:  "Unstage kept review files",
	}, nil
}

// PreviewRevertAllReview returns literal commands for reverting all changes to the baseline.
func PreviewRevertAllReview(repoPath, baselineKey string) (RestorePreview, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, spBase, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return RestorePreview{}, err
	}
	if spBase != nil {
		return PreviewRestoreRepoSavepoint(cleanRepo, spBase.ID)
	}

	statusRes := RunGit(cleanRepo, "status", "--porcelain=v2", "--branch")
	status := ParsePorcelainV2(statusRes.Stdout)
	cmds := []string{
		"git stash create (+ store pre-review-revert/all savepoint)",
		FormatGitCommand("reset", "--hard", "HEAD"),
	}
	var files []CommitFileStat
	for _, f := range status.Staged {
		files = append(files, CommitFileStat{Path: f.Path, Added: f.Added, Deleted: f.Deleted, IsBinary: f.IsBinary})
	}
	for _, f := range status.Changed {
		files = append(files, CommitFileStat{Path: f.Path, Added: f.Added, Deleted: f.Deleted, IsBinary: f.IsBinary})
	}
	var untracked []string
	for _, u := range status.Untracked {
		untracked = append(untracked, u.Path)
		cmds = append(cmds, fmt.Sprintf("remove untracked file %s", u.Path))
	}
	return RestorePreview{
		Files:          files,
		UntrackedFiles: untracked,
		Commands:       cmds,
		Summary:        "Creates a safety savepoint first, then resets tracked files to HEAD and removes untracked files.",
	}, nil
}

// RevertReviewFile restores a single file to its baseline version after creating/reusing a savepoint.
func RevertReviewFile(repoPath, baselineKey, relPath, source, existingSavepointID string) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, spBase, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return ActionResult{}, err
	}

	sp, cmds, err := getOrCreateReviewSavepoint(cleanRepo, "pre-review-revert/"+filepath.Base(relPath), existingSavepointID)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}

	var cmdStr string
	if source == "untracked_new" {
		fullPath := filepath.Join(cleanRepo, filepath.FromSlash(relPath))
		if rmErr := os.Remove(fullPath); rmErr != nil {
			return ActionResult{Commands: cmds, Savepoint: &sp}, fmt.Errorf("could not remove added file %s: %w", relPath, rmErr)
		}
		cmdStr = fmt.Sprintf("rm %s (after savepoint)", relPath)
	} else if (source == "untracked_mod" || source == "untracked_del") && spBase != nil && spBase.SnapshotDir != "" {
		src := filepath.Join(spBase.SnapshotDir, filepath.FromSlash(relPath))
		dst := filepath.Join(cleanRepo, filepath.FromSlash(relPath))
		if cpErr := copyFile(src, dst); cpErr != nil {
			return ActionResult{Commands: cmds, Savepoint: &sp}, fmt.Errorf("could not restore snapshot file %s: %w", relPath, cpErr)
		}
		cmdStr = fmt.Sprintf("restore snapshot %s (after savepoint)", relPath)
	} else {
		baseRef := "HEAD"
		if spBase != nil {
			if spBase.StashHash != "" {
				baseRef = spBase.StashHash
			} else if spBase.HeadHash != "" {
				baseRef = spBase.HeadHash
			}
		}
		res := RunGit(cleanRepo, "restore", "--source="+baseRef, "--worktree", "--", relPath)
		cmdStr = res.Command
		cmds = append(cmds, cmdStr)
		if res.ExitCode != 0 {
			return ActionResult{Command: cmdStr, Commands: cmds, Savepoint: &sp}, FormatGitError("Reverting file "+relPath, res)
		}
	}

	return ActionResult{
		Success:    true,
		Command:    cmdStr,
		Commands:   cmds,
		Message:    fmt.Sprintf("Reverted %s to baseline (savepoint %s)", relPath, sp.Label),
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore pre-review-revert savepoint (" + sp.Label + ")",
		Savepoint:  &sp,
	}, nil
}

// RevertAllReview restores the entire baseline state after creating a safety savepoint.
func RevertAllReview(repoPath, baselineKey string) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, spBase, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return ActionResult{}, err
	}

	if spBase != nil {
		preSp, cmds, rErr := RestoreRepoSavepoint(cleanRepo, spBase.ID)
		if rErr != nil {
			return ActionResult{Commands: cmds, Savepoint: &preSp}, rErr
		}
		return ActionResult{
			Success:    true,
			Command:    strings.Join(cmds, " && "),
			Commands:   cmds,
			Message:    fmt.Sprintf("Reverted all changes to savepoint %s (safety savepoint %s created)", spBase.Label, preSp.Label),
			UndoType:   "restore_savepoint",
			UndoTarget: preSp.ID,
			UndoLabel:  "Restore pre-revert-all savepoint",
			Savepoint:  &preSp,
		}, nil
	}

	// HEAD baseline: savepoint first, then reset --hard HEAD + remove untracked files.
	preSp, cmds, err := CreateRepoSavepoint(cleanRepo, "pre-review-revert/all-"+time.Now().Format("150405"))
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("revert-all aborted because safety savepoint failed: %w", err)
	}
	statusRes := RunGit(cleanRepo, "status", "--porcelain=v2", "--branch")
	status := ParsePorcelainV2(statusRes.Stdout)

	res := RunGit(cleanRepo, "reset", "--hard", "HEAD")
	cmds = append(cmds, res.Command)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command, Commands: cmds, Savepoint: &preSp}, FormatGitError("Reverting tracked changes to HEAD", res)
	}
	for _, u := range status.Untracked {
		_ = os.Remove(filepath.Join(cleanRepo, filepath.FromSlash(u.Path)))
	}

	return ActionResult{
		Success:    true,
		Command:    strings.Join(cmds, " && "),
		Commands:   cmds,
		Message:    fmt.Sprintf("Reverted all working changes to HEAD (savepoint %s created)", preSp.Label),
		UndoType:   "restore_savepoint",
		UndoTarget: preSp.ID,
		UndoLabel:  "Restore pre-revert-all savepoint",
		Savepoint:  &preSp,
	}, nil
}

func getOrCreateReviewSavepoint(cleanRepo, label, existingID string) (Savepoint, []string, error) {
	if existingID != "" {
		if found, err := findSavepoint(cleanRepo, existingID); err == nil {
			return found, nil, nil
		}
	}
	return CreateRepoSavepoint(cleanRepo, label)
}

func parseNameStatusMap(output string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		code := strings.TrimSpace(parts[0])
		if strings.HasPrefix(code, "R") && len(parts) >= 3 {
			m[unquoteGitPath(parts[2])] = "R"
		} else {
			m[unquoteGitPath(parts[1])] = code[:1]
		}
	}
	return m
}

func indexDiffsByPath(diffs []DiffFile) map[string]DiffFile {
	m := make(map[string]DiffFile, len(diffs))
	for _, d := range diffs {
		p := d.NewPath
		if p == "" {
			p = d.OldPath
		}
		m[p] = d
	}
	return m
}

func computeDiffHash(df DiffFile, path, status string) string {
	var b strings.Builder
	b.WriteString(status)
	b.WriteByte(':')
	b.WriteString(path)
	b.WriteByte('\n')
	for _, h := range df.Hunks {
		b.WriteString(h.Header)
		b.WriteByte('\n')
		for _, ln := range h.Lines {
			b.WriteString(ln.Type)
			b.WriteByte(':')
			b.WriteString(ln.Content)
			b.WriteByte('\n')
		}
	}
	return hashString(b.String())
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func countDiffAdded(df DiffFile) int {
	n := 0
	for _, h := range df.Hunks {
		for _, l := range h.Lines {
			if l.Type == "add" {
				n++
			}
		}
	}
	return n
}

func countDiffDeleted(df DiffFile) int {
	n := 0
	for _, h := range df.Hunks {
		for _, l := range h.Lines {
			if l.Type == "del" {
				n++
			}
		}
	}
	return n
}

func countFileLines(fullPath string) int {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return len(lines)
}

func baselineRefForSavepoint(sp *Savepoint) string {
	if sp == nil {
		return "HEAD"
	}
	if sp.StashHash != "" {
		return sp.StashHash
	}
	if sp.HeadHash != "" {
		return sp.HeadHash
	}
	return "HEAD"
}

func fileExistsInRef(repoPath, ref, relPath string) bool {
	if ref == "" {
		return false
	}
	res := RunGit(repoPath, "cat-file", "-e", ref+":"+relPath)
	return res.ExitCode == 0
}

func getIndexFileMode(repoPath, relPath string) string {
	res := RunGit(repoPath, "ls-files", "-s", "--", relPath)
	if res.ExitCode == 0 {
		fields := strings.Fields(strings.TrimSpace(res.Stdout))
		if len(fields) >= 1 && (fields[0] == "100644" || fields[0] == "100755") {
			return fields[0]
		}
	}
	return "100644"
}

func getIndexBlobHash(repoPath, relPath string) string {
	res := RunGit(repoPath, "ls-files", "-s", "--", relPath)
	if res.ExitCode == 0 {
		fields := strings.Fields(strings.TrimSpace(res.Stdout))
		if len(fields) >= 2 {
			return fields[1]
		}
	}
	return ""
}

func getRefBlobHash(repoPath, ref, relPath string) string {
	res := RunGit(repoPath, "rev-parse", ref+":"+relPath)
	if res.ExitCode == 0 {
		return strings.TrimSpace(res.Stdout)
	}
	return ""
}

func readLinesFromRef(repoPath, spec string) ([]string, bool) {
	lines, hasCRLF, _ := readLinesWithEOFFromRef(repoPath, spec)
	return lines, hasCRLF
}

func readLinesWithEOFFromRef(repoPath, spec string) ([]string, bool, bool) {
	res := RunGit(repoPath, "show", spec)
	if res.ExitCode != 0 {
		return nil, false, false
	}
	return splitLinesWithEOF(res.Stdout)
}

func readLinesWithEOFFromFile(fullPath string) ([]string, bool, bool) {
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, false, false
	}
	return splitLinesWithEOF(string(data))
}

func splitLinesWithEOF(raw string) ([]string, bool, bool) {
	hasCRLF := strings.Contains(raw, "\r\n")
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	endsWithNL := strings.HasSuffix(text, "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, hasCRLF, endsWithNL
}

func hunkTouchesEOF(h DiffHunk, oldTotal, newTotal int) bool {
	for _, ln := range h.Lines {
		if ln.Type == "meta" && strings.Contains(ln.Content, "No newline at end of file") {
			return true
		}
	}
	a, b, _ := trimHunkContext(h)
	if oldTotal > 0 && b >= oldTotal {
		return true
	}
	if newTotal > 0 && h.NewStart+h.NewCount-1 >= newTotal {
		return true
	}
	_ = a
	return false
}

// trimHunkContext strips leading and trailing context lines from a DiffHunk,
// returning 0-based [a, b) in the Old file and the replacement lines W.
func trimHunkContext(h DiffHunk) (int, int, []string) {
	startIdx := 0
	for startIdx < len(h.Lines) && h.Lines[startIdx].Type == "context" {
		startIdx++
	}
	endIdx := len(h.Lines)
	for endIdx > startIdx && h.Lines[endIdx-1].Type == "context" {
		endIdx--
	}

	var a int
	if startIdx < len(h.Lines) && h.Lines[startIdx].OldLine > 0 {
		a = h.Lines[startIdx].OldLine - 1
	} else if h.OldCount == 0 {
		a = h.OldStart
	} else {
		a = h.OldStart - 1 + startIdx
	}

	oldSpan := 0
	w := make([]string, 0, endIdx-startIdx)
	for i := startIdx; i < endIdx; i++ {
		ln := h.Lines[i]
		switch ln.Type {
		case "del":
			oldSpan++
		case "add":
			w = append(w, ln.Content)
		case "context":
			oldSpan++
			w = append(w, ln.Content)
		}
	}
	if a < 0 {
		a = 0
	}
	return a, a + oldSpan, w
}

func rangesOverlap(a1, b1, a2, b2 int) bool {
	if a1 < b1 && a2 < b2 {
		return a1 < b2 && a2 < b1
	}
	if a1 == b1 && a2 == b2 {
		return a1 == a2
	}
	if a1 == b1 {
		return a1 >= a2 && a1 <= b2
	}
	return a2 >= a1 && a2 <= b1
}

func computeStagedContentForHunk(
	repoPath, baseRef, relPath string,
	df DiffFile,
	hunkIndex int,
) (string, bool, string, error) {
	if hunkIndex < 0 || hunkIndex >= len(df.Hunks) {
		return "", false, "", fmt.Errorf("hunk index %d is out of range", hunkIndex)
	}
	a, b, w := trimHunkContext(df.Hunks[hunkIndex])

	baseLines, baseCRLF, baseEndsNL := readLinesWithEOFFromRef(repoPath, baseRef+":"+relPath)
	headLines, headCRLF, headEndsNL := readLinesWithEOFFromRef(repoPath, "HEAD:"+relPath)
	workLines, _, workEndsNL := readLinesWithEOFFromFile(filepath.Join(repoPath, filepath.FromSlash(relPath)))
	indexHash := getIndexBlobHash(repoPath, relPath)
	headHash := getRefBlobHash(repoPath, "HEAD", relPath)

	// Choose target base lines: HEAD if nothing staged yet, else current index.
	targetLines := headLines
	targetCRLF := headCRLF
	targetEndsNL := headEndsNL
	prevIndexHash := ""
	useIndexMapping := indexHash != "" && indexHash != headHash
	if useIndexMapping {
		prevIndexHash = indexHash
		if idxLines, idxCRLF, idxEndsNL := readLinesWithEOFFromRef(repoPath, ":"+relPath); idxLines != nil {
			targetLines = idxLines
			targetCRLF = idxCRLF
			targetEndsNL = idxEndsNL
		}
	}

	// Diff between target (HEAD or index) and baseRef.
	var diffRes GitResult
	if useIndexMapping {
		diffRes = RunGit(repoPath, "diff", "--cached", baseRef, "--", relPath)
	} else {
		diffRes = RunGit(repoPath, "diff", "HEAD", baseRef, "--", relPath)
	}

	overlapped := false
	delta := 0
	if diffRes.ExitCode == 0 && strings.TrimSpace(diffRes.Stdout) != "" {
		hbFiles := ParseUnifiedDiff(diffRes.Stdout)
		if len(hbFiles) > 0 {
			for _, hb := range hbFiles[0].Hunks {
				var ba, bb, targetLen, baseLen int
				if useIndexMapping {
					// Old = baseRef, New = index
					ba, bb, _ = trimHunkContext(hb)
					baseLen = bb - ba
					targetLen = 0
					for _, l := range hb.Lines {
						if l.Type == "add" || l.Type == "context" {
							targetLen++
						}
					}
					// Recompute trimmed targetLen
					s := 0
					for s < len(hb.Lines) && hb.Lines[s].Type == "context" {
						s++
					}
					e := len(hb.Lines)
					for e > s && hb.Lines[e-1].Type == "context" {
						e--
					}
					targetLen = 0
					for i := s; i < e; i++ {
						if hb.Lines[i].Type == "add" || hb.Lines[i].Type == "context" {
							targetLen++
						}
					}
				} else {
					// Old = HEAD, New = baseRef
					s := 0
					for s < len(hb.Lines) && hb.Lines[s].Type == "context" {
						s++
					}
					e := len(hb.Lines)
					for e > s && hb.Lines[e-1].Type == "context" {
						e--
					}
					if s < len(hb.Lines) && hb.Lines[s].NewLine > 0 {
						ba = hb.Lines[s].NewLine - 1
					} else if hb.NewCount == 0 {
						ba = hb.NewStart
					} else {
						ba = hb.NewStart - 1 + s
					}
					baseLen = 0
					targetLen = 0
					for i := s; i < e; i++ {
						switch hb.Lines[i].Type {
						case "del":
							targetLen++
						case "add":
							baseLen++
						case "context":
							targetLen++
							baseLen++
						}
					}
					bb = ba + baseLen
				}

				if rangesOverlap(a, b, ba, bb) {
					overlapped = true
					break
				}
				if bb <= a {
					delta += (targetLen - baseLen)
				}
			}
		}
	}

	var outLines []string
	outEndsNL := targetEndsNL
	if overlapped {
		outLines = spliceLines(baseLines, a, b, w)
		targetCRLF = baseCRLF
		outEndsNL = baseEndsNL
	} else {
		outLines = spliceLines(targetLines, a+delta, b+delta, w)
	}
	if hunkTouchesEOF(df.Hunks[hunkIndex], len(baseLines), len(workLines)) {
		outEndsNL = workEndsNL
	}

	sep := "\n"
	if targetCRLF {
		sep = "\r\n"
	}
	if len(outLines) == 0 {
		return "", overlapped, prevIndexHash, nil
	}
	joined := strings.Join(outLines, sep)
	if outEndsNL {
		joined += sep
	}
	return joined, overlapped, prevIndexHash, nil
}

func spliceLines(src []string, a, b int, replacement []string) []string {
	if a < 0 {
		a = 0
	}
	if a > len(src) {
		a = len(src)
	}
	if b < a {
		b = a
	}
	if b > len(src) {
		b = len(src)
	}
	out := make([]string, 0, len(src)-(b-a)+len(replacement))
	out = append(out, src[:a]...)
	out = append(out, replacement...)
	out = append(out, src[b:]...)
	return out
}

// UnkeepReviewHunk unstages a previously kept hunk by splicing the baseline lines back into the index,
// or running `git restore --staged -- <path>` if nothing remains staged for the file.
func UnkeepReviewHunk(repoPath, baselineKey, relPath string, hunkIndex int) (ActionResult, error) {
	cleanRepo := filepath.Clean(repoPath)
	_, sp, err := resolveBaseline(cleanRepo, baselineKey)
	if err != nil {
		return ActionResult{}, err
	}
	df, _, err := GetReviewFileDiff(cleanRepo, baselineKey, relPath, "tracked")
	if err != nil {
		return ActionResult{}, err
	}
	if hunkIndex < 0 || hunkIndex >= len(df.Hunks) {
		return ActionResult{}, fmt.Errorf("hunk index %d is out of range", hunkIndex)
	}
	h := df.Hunks[hunkIndex]
	a, b, w := trimHunkContext(h)
	baseRef := baselineRefForSavepoint(sp)
	baseLines, _, baseEndsNL := readLinesWithEOFFromRef(cleanRepo, baseRef+":"+relPath)
	headLines, _, headEndsNL := readLinesWithEOFFromRef(cleanRepo, "HEAD:"+relPath)
	idxLines, idxCRLF, idxEndsNL := readLinesWithEOFFromRef(cleanRepo, ":"+relPath)
	workLines, _, _ := readLinesWithEOFFromFile(filepath.Join(cleanRepo, filepath.FromSlash(relPath)))
	if idxLines == nil {
		res := RunGit(cleanRepo, "restore", "--staged", "--", relPath)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Unstaging "+relPath, res)
		}
		return ActionResult{Success: true, Command: res.Command, Message: "Unkept (unstaged) " + relPath}, nil
	}

	var orig []string
	if a >= 0 && b <= len(baseLines) && a <= b {
		orig = baseLines[a:b]
	}

	// Find where this hunk sits in indexLines via `git diff --cached -U0 <baseRef> -- <relPath>`.
	biRes := RunGit(cleanRepo, "diff", "--cached", "-U0", baseRef, "--", relPath)
	idxA, idxB := -1, -1
	if biRes.ExitCode == 0 && strings.TrimSpace(biRes.Stdout) != "" {
		biFiles := ParseUnifiedDiff(biRes.Stdout)
		if len(biFiles) > 0 {
			for _, bih := range biFiles[0].Hunks {
				ba, bb, biW := trimHunkContext(bih)
				if ba == a && bb == b && slicesEqual(w, biW) {
					if len(biW) == 0 {
						// Pure deletion in index
						idxA = bih.NewStart
						idxB = bih.NewStart
					} else {
						idxA = bih.NewStart - 1
						idxB = idxA + len(biW)
					}
					break
				}
			}
		}
	}

	if idxA < 0 {
		// Fallback: run `git restore --staged -- <relPath>`
		res := RunGit(cleanRepo, "restore", "--staged", "--", relPath)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Unkeeping hunk in "+relPath, res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: fmt.Sprintf("Unkept (unstaged) %s", relPath),
		}, nil
	}

	newStagedLines := spliceLines(idxLines, idxA, idxB, orig)
	newEndsNL := idxEndsNL
	if hunkTouchesEOF(h, len(baseLines), len(workLines)) {
		newEndsNL = baseEndsNL
	}
	if headLines != nil && slicesEqual(newStagedLines, headLines) && newEndsNL == headEndsNL {
		res := RunGit(cleanRepo, "restore", "--staged", "--", relPath)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Unstaging "+relPath, res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: fmt.Sprintf("Unkept (unstaged) hunk %s of %s", h.Header, relPath),
		}, nil
	}

	sep := "\n"
	if idxCRLF {
		sep = "\r\n"
	}
	content := ""
	if len(newStagedLines) > 0 {
		content = strings.Join(newStagedLines, sep)
		if newEndsNL {
			content += sep
		}
	}
	hashRes := RunGitWithStdin(cleanRepo, content, "hash-object", "-w", "--stdin")
	if hashRes.ExitCode != 0 {
		return ActionResult{Command: hashRes.Command}, FormatGitError("Hashing unstaged content for "+relPath, hashRes)
	}
	blobHash := strings.TrimSpace(hashRes.Stdout)
	mode := getIndexFileMode(cleanRepo, relPath)
	cacheInfo := fmt.Sprintf("%s,%s,%s", mode, blobHash, relPath)
	updRes := RunGit(cleanRepo, "update-index", "--add", "--cacheinfo", cacheInfo)
	cmds := []string{hashRes.Command, updRes.Command}
	if updRes.ExitCode != 0 {
		return ActionResult{Command: strings.Join(cmds, " && "), Commands: cmds}, FormatGitError("Updating index for "+relPath, updRes)
	}
	return ActionResult{
		Success:  true,
		Command:  strings.Join(cmds, " && "),
		Commands: cmds,
		Message:  fmt.Sprintf("Unkept hunk %s of %s", h.Header, relPath),
	}, nil
}

func countKeptHunks(df DiffFile) int {
	n := 0
	for _, h := range df.Hunks {
		if h.Kept {
			n++
		}
	}
	return n
}

func markKeptHunks(repoPath, baseRef, relPath string, df *DiffFile) {
	if df == nil || df.IsBinary || len(df.Hunks) == 0 {
		return
	}
	idxLines, _, idxEndsNL := readLinesWithEOFFromRef(repoPath, ":"+relPath)
	if idxLines == nil {
		return
	}
	baseLines, _, _ := readLinesWithEOFFromRef(repoPath, baseRef+":"+relPath)
	workLines, _, workEndsNL := readLinesWithEOFFromFile(filepath.Join(repoPath, filepath.FromSlash(relPath)))

	// Use -U0 so nearby pre-baseline changes never merge with the kept hunk.
	biRes := RunGit(repoPath, "diff", "--cached", "-U0", baseRef, "--", relPath)
	if biRes.ExitCode != 0 || strings.TrimSpace(biRes.Stdout) == "" {
		return
	}
	biFiles := ParseUnifiedDiff(biRes.Stdout)
	if len(biFiles) == 0 {
		return
	}
	for i := range df.Hunks {
		h := df.Hunks[i]
		a, b, w := trimHunkContext(h)
		eofHunk := hunkTouchesEOF(h, len(baseLines), len(workLines))
		for _, bih := range biFiles[0].Hunks {
			ba, bb, biW := trimHunkContext(bih)
			if ba == a && bb == b && slicesEqual(w, biW) {
				if eofHunk && idxEndsNL != workEndsNL {
					continue
				}
				df.Hunks[i].Kept = true
				break
			}
		}
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
