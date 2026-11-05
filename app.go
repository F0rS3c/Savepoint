package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const Version = "1.0.0"

// AppInfo exposes build version, dev/prod mode, and project links.
type AppInfo struct {
	Version    string `json:"version"`
	IsDev      bool   `json:"isDev"`
	LiveMarker string `json:"liveMarker"`
	RepoURL    string `json:"repoUrl"`
	GitURL     string `json:"gitUrl"`
}

// App is the Wails-bound backend controller.
type App struct {
	ctx context.Context
}

// GetAppInfo returns version and build environment info.
func (a *App) GetAppInfo() AppInfo {
	isDev := false
	if a.ctx != nil {
		env := runtime.Environment(a.ctx)
		isDev = strings.EqualFold(env.BuildType, "dev")
	}
	return AppInfo{
		Version:    Version,
		IsDev:      isDev,
		LiveMarker: "SAVEPOINT_LIVE phase5",
		RepoURL:    "https://github.com/F0rS3c/Savepoint",
		GitURL:     "https://git-scm.com",
	}
}

// RepoInfo summarizes an opened Git repository.
type RepoInfo struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Branch string `json:"branch"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
}

// RecentRepo represents a recently opened repository in recents.json.
type RecentRepo struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	LastOpened string `json:"lastOpened"`
}

// ActionResult is returned by mutating git operations so the UI can log exact commands and undo info.
type ActionResult struct {
	Success       bool       `json:"success"`
	Command       string     `json:"command"`
	Commands      []string   `json:"commands,omitempty"`
	Message       string     `json:"message"`
	UndoType      string     `json:"undoType,omitempty"`    // unstage, reset_soft, switch_branch, restore_savepoint, stage, stage_hunk_patch, unstage_hunk_patch
	UndoTarget    string     `json:"undoTarget,omitempty"`  // path, branch name, savepoint ID, or hunk patch
	UndoLabel     string     `json:"undoLabel,omitempty"`
	UndoMessage   string     `json:"undoMessage,omitempty"` // original commit message restored on soft reset
	HasConflicts        bool       `json:"hasConflicts,omitempty"`
	ConflictFiles       []string   `json:"conflictFiles,omitempty"`
	ReapplyFailed       bool       `json:"reapplyFailed,omitempty"`
	AppliedWithoutIndex bool       `json:"appliedWithoutIndex,omitempty"`
	NeedsPull           bool       `json:"needsPull,omitempty"`
	Diverged            bool       `json:"diverged,omitempty"`
	OriginBranch        string     `json:"originBranch,omitempty"`
	SessionExpired      bool       `json:"sessionExpired,omitempty"`
	Savepoint           *Savepoint `json:"savepoint,omitempty"`
}

// RepoRemoteInfo summarizes origin remote, GitHub link, and ahead/behind counts.
type RepoRemoteInfo struct {
	HasOrigin    bool   `json:"hasOrigin"`
	OriginURL    string `json:"originUrl"`
	IsGitHub     bool   `json:"isGitHub"`
	GitHubWebURL string `json:"githubWebUrl"`
	IsHTTPS      bool   `json:"isHttps"`
	Branch       string `json:"branch"`
	HasCommits   bool   `json:"hasCommits"`
	IsDetached   bool   `json:"isDetached"`
	HasUpstream  bool   `json:"hasUpstream"`
	UpstreamName string `json:"upstreamName"`
	Ahead        int    `json:"ahead"`
	Behind       int    `json:"behind"`
}

// PublishResult reports the outcome of PublishToGitHub.
type PublishResult struct {
	Success        bool                `json:"success"`
	RemoteAdded    bool                `json:"remoteAdded"`
	Repo           *GitHubRepoResponse `json:"repo,omitempty"`
	Action         ActionResult        `json:"action"`
	SessionExpired bool                `json:"sessionExpired,omitempty"`
}

// NewApp creates a new App instance.
func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// CheckGit verifies that the system git CLI is installed.
func (a *App) CheckGit() GitCheckResult {
	return CheckGitAvailable()
}

// OpenExternalURL opens a URL in the user's default browser.
func (a *App) OpenExternalURL(url string) {
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, url)
	}
}

// OpenRepoDialog opens a native folder picker and opens the chosen Git repository.
func (a *App) OpenRepoDialog() (*RepoInfo, error) {
	if a.ctx == nil {
		return nil, fmt.Errorf("application context is not initialized")
	}
	selected, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Open Git Repository",
	})
	if err != nil {
		return nil, fmt.Errorf("could not open folder dialog: %w", err)
	}
	if selected == "" {
		return nil, nil
	}
	info, err := a.OpenRepo(selected)
	if err != nil {
		return nil, err
	}
	return &info, nil
}

// OpenRepo validates a directory as a Git repository and adds it to recents.json.
func (a *App) OpenRepo(path string) (RepoInfo, error) {
	cleanPath := filepath.Clean(path)
	res := RunGit(cleanPath, "rev-parse", "--show-toplevel")
	if res.ExitCode != 0 {
		return RepoInfo{}, FormatGitError("Opening repository (not a valid Git repository)", res)
	}
	topLevel := filepath.Clean(strings.TrimSpace(res.Stdout))
	if topLevel != "" {
		cleanPath = topLevel
	}

	status, err := a.GetStatus(cleanPath)
	if err != nil {
		return RepoInfo{}, err
	}

	name := filepath.Base(cleanPath)
	if err := saveRecentRepo(RecentRepo{
		Path:       cleanPath,
		Name:       name,
		LastOpened: time.Now().Format(time.RFC3339),
	}); err != nil {
		// Non-fatal: still open the repo even if recents persistence fails.
		_ = err
	}

	return RepoInfo{
		Path:   cleanPath,
		Name:   name,
		Branch: status.Branch,
		Ahead:  status.Ahead,
		Behind: status.Behind,
	}, nil
}

// GetRecentRepos returns recently opened repositories from %APPDATA%\Savepoint\recents.json.
func (a *App) GetRecentRepos() ([]RecentRepo, error) {
	dir, err := getAppDataDir()
	if err != nil {
		return []RecentRepo{}, err
	}
	filePath := filepath.Join(dir, "recents.json")
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return []RecentRepo{}, nil
		}
		return nil, fmt.Errorf("could not read recents.json: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return []RecentRepo{}, nil
	}
	var list []RecentRepo
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("could not parse recents.json: %w", err)
	}
	return list, nil
}

// RemoveRecentRepo removes a repository from recents.json.
func (a *App) RemoveRecentRepo(path string) error {
	clean := filepath.Clean(path)
	list, err := a.GetRecentRepos()
	if err != nil {
		return err
	}
	filtered := make([]RecentRepo, 0, len(list))
	for _, r := range list {
		if filepath.Clean(r.Path) != clean {
			filtered = append(filtered, r)
		}
	}
	return writeRecentRepos(filtered)
}

func saveRecentRepo(repo RecentRepo) error {
	dir, err := getAppDataDir()
	if err != nil {
		return err
	}
	filePath := filepath.Join(dir, "recents.json")
	var list []RecentRepo
	if data, err := os.ReadFile(filePath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		_ = json.Unmarshal(data, &list)
	}

	clean := filepath.Clean(repo.Path)
	updated := make([]RecentRepo, 0, len(list)+1)
	updated = append(updated, repo)
	for _, existing := range list {
		if filepath.Clean(existing.Path) != clean {
			updated = append(updated, existing)
		}
		if len(updated) >= 12 {
			break
		}
	}
	return writeRecentRepos(updated)
}

func writeRecentRepos(list []RecentRepo) error {
	dir, err := getAppDataDir()
	if err != nil {
		return err
	}
	filePath := filepath.Join(dir, "recents.json")
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode recents.json: %w", err)
	}
	return os.WriteFile(filePath, data, 0o644)
}

// GetStatus runs `git status --porcelain=v2 --branch` and merges `git diff --numstat` counts.
func (a *App) GetStatus(repoPath string) (StatusResult, error) {
	statusRes := RunGit(repoPath, "status", "--porcelain=v2", "--branch")
	if statusRes.ExitCode != 0 {
		return StatusResult{}, FormatGitError("Reading repository status", statusRes)
	}
	parsed := ParsePorcelainV2(statusRes.Stdout)

	unstagedStats := map[string]LineStats{}
	if res := RunGit(repoPath, "diff", "--numstat"); res.ExitCode == 0 {
		unstagedStats = ParseNumstat(res.Stdout)
	}

	stagedStats := map[string]LineStats{}
	if res := RunGit(repoPath, "diff", "--cached", "--numstat"); res.ExitCode == 0 {
		stagedStats = ParseNumstat(res.Stdout)
	}

	for i := range parsed.Staged {
		if st, ok := stagedStats[parsed.Staged[i].Path]; ok {
			parsed.Staged[i].Added = st.Added
			parsed.Staged[i].Deleted = st.Deleted
			parsed.Staged[i].IsBinary = st.IsBinary
		}
	}
	for i := range parsed.Changed {
		if st, ok := unstagedStats[parsed.Changed[i].Path]; ok {
			parsed.Changed[i].Added = st.Added
			parsed.Changed[i].Deleted = st.Deleted
			parsed.Changed[i].IsBinary = st.IsBinary
		}
	}

	return parsed, nil
}

// GetFileDiff returns the structured diff for a file (staged, unstaged, or untracked).
func (a *App) GetFileDiff(repoPath, path string, staged bool, untracked bool) (DiffFile, error) {
	if untracked {
		return BuildUntrackedDiff(repoPath, path)
	}

	var res GitResult
	if staged {
		res = RunGit(repoPath, "diff", "--cached", "--", path)
	} else {
		res = RunGit(repoPath, "diff", "--", path)
	}
	if res.ExitCode != 0 {
		return DiffFile{}, FormatGitError("Reading file diff", res)
	}

	files := ParseUnifiedDiff(res.Stdout)
	if len(files) == 0 {
		return DiffFile{
			OldPath: path,
			NewPath: path,
			Hunks:   []DiffHunk{},
		}, nil
	}
	return files[0], nil
}

// StageFile stages a single file (`git add -- <path>`).
func (a *App) StageFile(repoPath, path string) (ActionResult, error) {
	res := RunGit(repoPath, "add", "--", path)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Staging file "+path, res)
	}
	return ActionResult{
		Success:    true,
		Command:    res.Command,
		Message:    "Staged " + path,
		UndoType:   "unstage",
		UndoTarget: path,
		UndoLabel:  "Unstage " + path,
	}, nil
}

// UnstageFile unstages a single file (`git restore --staged -- <path>`).
func (a *App) UnstageFile(repoPath, path string) (ActionResult, error) {
	res := RunGit(repoPath, "restore", "--staged", "--", path)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Unstaging file "+path, res)
	}
	return ActionResult{
		Success:    true,
		Command:    res.Command,
		Message:    "Unstaged " + path,
		UndoType:   "stage",
		UndoTarget: path,
		UndoLabel:  "Stage " + path,
	}, nil
}

// StageAll stages all changes (`git add -A`).
func (a *App) StageAll(repoPath string) (ActionResult, error) {
	res := RunGit(repoPath, "add", "-A")
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Staging all changes", res)
	}
	return ActionResult{
		Success:   true,
		Command:   res.Command,
		Message:   "Staged all changes",
		UndoType:  "unstage_all",
		UndoLabel: "Unstage all",
	}, nil
}

// UnstageAll unstages all staged changes (`git restore --staged .`).
func (a *App) UnstageAll(repoPath string) (ActionResult, error) {
	res := RunGit(repoPath, "restore", "--staged", ".")
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Unstaging all changes", res)
	}
	return ActionResult{
		Success: true,
		Command: res.Command,
		Message: "Unstaged all changes",
	}, nil
}

// StageHunk applies a single unstaged hunk to the index (`git apply --cached`).
func (a *App) StageHunk(repoPath, path string, hunkIndex int) (ActionResult, error) {
	diffRes := RunGit(repoPath, "diff", "--", path)
	if diffRes.ExitCode != 0 {
		return ActionResult{Command: diffRes.Command}, FormatGitError("Reading diff for hunk", diffRes)
	}
	files := ParseUnifiedDiff(diffRes.Stdout)
	if len(files) == 0 {
		return ActionResult{}, fmt.Errorf("no unstaged diff found for %s", path)
	}
	patch, err := BuildHunkPatch(files[0], hunkIndex)
	if err != nil {
		return ActionResult{}, err
	}

	applyRes := RunGitWithStdin(repoPath, patch, "apply", "--cached", "--unidiff-zero", "-")
	if applyRes.ExitCode != 0 {
		// Retry without --unidiff-zero for standard hunks.
		applyRes = RunGitWithStdin(repoPath, patch, "apply", "--cached", "-")
		if applyRes.ExitCode != 0 {
			return ActionResult{Command: applyRes.Command}, FormatGitError("Staging hunk", applyRes)
		}
	}
	hunkHeader := files[0].Hunks[hunkIndex].Header
	return ActionResult{
		Success:    true,
		Command:    FormatGitCommand("apply", "--cached", "-"),
		Message:    fmt.Sprintf("Staged hunk %s of %s", hunkHeader, path),
		UndoType:   "unstage_hunk_patch",
		UndoTarget: patch,
		UndoLabel:  fmt.Sprintf("Unstage hunk %s of %s", hunkHeader, path),
	}, nil
}

// UnstageHunk removes a single staged hunk from the index (`git apply --cached --reverse`).
func (a *App) UnstageHunk(repoPath, path string, hunkIndex int) (ActionResult, error) {
	diffRes := RunGit(repoPath, "diff", "--cached", "--", path)
	if diffRes.ExitCode != 0 {
		return ActionResult{Command: diffRes.Command}, FormatGitError("Reading staged diff for hunk", diffRes)
	}
	files := ParseUnifiedDiff(diffRes.Stdout)
	if len(files) == 0 {
		return ActionResult{}, fmt.Errorf("no staged diff found for %s", path)
	}
	patch, err := BuildHunkPatch(files[0], hunkIndex)
	if err != nil {
		return ActionResult{}, err
	}

	applyRes := RunGitWithStdin(repoPath, patch, "apply", "--cached", "--reverse", "-")
	if applyRes.ExitCode != 0 {
		return ActionResult{Command: applyRes.Command}, FormatGitError("Unstaging hunk", applyRes)
	}
	hunkHeader := files[0].Hunks[hunkIndex].Header
	return ActionResult{
		Success:    true,
		Command:    FormatGitCommand("apply", "--cached", "--reverse", "-"),
		Message:    fmt.Sprintf("Unstaged hunk %s of %s", hunkHeader, path),
		UndoType:   "stage_hunk_patch",
		UndoTarget: patch,
		UndoLabel:  fmt.Sprintf("Stage hunk %s of %s", hunkHeader, path),
	}, nil
}

// DiscardFile creates a safety savepoint first, then discards working tree changes for path.
func (a *App) DiscardFile(repoPath, path string, untracked bool) (ActionResult, error) {
	sp, cmds, err := CreateRepoSavepoint(repoPath, "pre-discard/"+filepath.Base(path))
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("discard aborted because safety savepoint failed: %w", err)
	}

	var cmdStr string
	if untracked {
		fullPath := filepath.Join(repoPath, filepath.FromSlash(path))
		if rmErr := os.Remove(fullPath); rmErr != nil {
			return ActionResult{Commands: cmds, Savepoint: &sp}, fmt.Errorf("could not remove untracked file %s: %w", path, rmErr)
		}
		cmdStr = fmt.Sprintf("rm %s (after savepoint)", path)
	} else {
		res := RunGit(repoPath, "restore", "--", path)
		cmdStr = res.Command
		cmds = append(cmds, cmdStr)
		if res.ExitCode != 0 {
			return ActionResult{Command: cmdStr, Commands: cmds, Savepoint: &sp}, FormatGitError("Discarding changes to "+path, res)
		}
	}

	return ActionResult{
		Success:    true,
		Command:    cmdStr,
		Commands:   cmds,
		Message:    "Discarded changes to " + path + " (savepoint created first)",
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore pre-discard savepoint",
		Savepoint:  &sp,
	}, nil
}

// GetIdentity returns the repo's user.name, user.email, and GitHub noreply guard status.
func (a *App) GetIdentity(repoPath string) IdentityInfo {
	return GetRepoIdentity(repoPath)
}

// SetNoreplyIdentity configures the repo-local GitHub noreply email.
func (a *App) SetNoreplyIdentity(repoPath, username, githubID string) (ActionResult, error) {
	cmd, err := SetRepoNoreplyIdentity(repoPath, username, githubID)
	if err != nil {
		return ActionResult{Command: cmd}, err
	}
	return ActionResult{
		Success: true,
		Command: cmd,
		Message: "Updated repo-local user.email to GitHub noreply address",
	}, nil
}

// AmendInfo describes whether HEAD can be amended and whether it appears pushed.
type AmendInfo struct {
	HasHead       bool   `json:"hasHead"`
	HeadShort     string `json:"headShort"`
	IsPushed      bool   `json:"isPushed"`
	PushedUnknown bool   `json:"pushedUnknown"`
	PushedWarning string `json:"pushedWarning"`
}

// ResetPreview describes the impact and exact commands for resetting to a commit.
type ResetPreview struct {
	TargetHash   string `json:"targetHash"`
	ShortHash    string `json:"shortHash"`
	CommitCount  int    `json:"commitCount"`
	DirtyCount   int    `json:"dirtyCount"`
	SoftCommand  string `json:"softCommand"`
	MixedCommand string `json:"mixedCommand"`
	HardCommand  string `json:"hardCommand"`
}

// BranchDeleteResult reports the outcome of DeleteBranch, including unmerged force-delete prompt.
type BranchDeleteResult struct {
	Success        bool         `json:"success"`
	NeedsForce     bool         `json:"needsForce"`
	GitReason      string       `json:"gitReason,omitempty"`
	ForceCmd       string       `json:"forceCmd,omitempty"`
	SavepointID    string       `json:"savepointId,omitempty"`
	SavepointLabel string       `json:"savepointLabel,omitempty"`
	Action         ActionResult `json:"action"`
}

// ScanStaged runs the secret & large-file guard on staged changes.
func (a *App) ScanStaged(repoPath string) (GuardScanResult, error) {
	return ScanStagedForGuard(repoPath)
}

// GetAmendInfo checks if HEAD exists and whether HEAD appears pushed to an upstream branch.
func (a *App) GetAmendInfo(repoPath string) AmendInfo {
	headRes := RunGit(repoPath, "rev-parse", "--verify", "HEAD")
	if headRes.ExitCode != 0 {
		return AmendInfo{HasHead: false}
	}
	headHash := strings.TrimSpace(headRes.Stdout)
	shortHead := headHash
	if len(shortHead) > 7 {
		shortHead = shortHead[:7]
	}

	upRes := RunGit(repoPath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if upRes.ExitCode != 0 {
		return AmendInfo{
			HasHead:       true,
			HeadShort:     shortHead,
			PushedUnknown: true,
			PushedWarning: "No upstream tracking branch configured; cannot verify if HEAD is pushed.",
		}
	}

	ancRes := RunGit(repoPath, "merge-base", "--is-ancestor", "HEAD", "@{upstream}")
	if ancRes.ExitCode == 0 {
		return AmendInfo{
			HasHead:       true,
			HeadShort:     shortHead,
			IsPushed:      true,
			PushedWarning: "This commit appears pushed; amending will require a force-push.",
		}
	}
	if ancRes.ExitCode == 1 {
		return AmendInfo{
			HasHead:   true,
			HeadShort: shortHead,
			IsPushed:  false,
		}
	}
	return AmendInfo{
		HasHead:       true,
		HeadShort:     shortHead,
		PushedUnknown: true,
		PushedWarning: "Could not determine whether HEAD is already pushed to upstream.",
	}
}

// AmendCommit creates a pre-amend savepoint and amends the last commit.
func (a *App) AmendCommit(repoPath, message string, guardNote string) (ActionResult, error) {
	headRes := RunGit(repoPath, "rev-parse", "--short", "HEAD")
	if headRes.ExitCode != 0 {
		return ActionResult{}, FormatGitError("Checking HEAD before amend", headRes)
	}
	shortHead := strings.TrimSpace(headRes.Stdout)

	sp, cmds, err := CreateRepoSavepoint(repoPath, "pre-amend/"+shortHead)
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("amend aborted because safety savepoint failed: %w", err)
	}

	trimmed := strings.TrimSpace(message)
	var res GitResult
	if trimmed != "" {
		res = RunGit(repoPath, "commit", "--amend", "-m", trimmed)
	} else {
		res = RunGit(repoPath, "commit", "--amend", "--no-edit")
	}
	cmds = append(cmds, res.Command)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command, Commands: cmds, Savepoint: &sp}, FormatGitError("Amending last commit", res)
	}

	msg := "Amended last commit"
	if guardNote != "" {
		msg += " (" + guardNote + ")"
	}
	return ActionResult{
		Success:    true,
		Command:    res.Command,
		Commands:   cmds,
		Message:    msg,
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore pre-amend savepoint (" + sp.Label + ")",
		Savepoint:  &sp,
	}, nil
}

// Commit creates a git commit (`git commit -m <message>`).
func (a *App) Commit(repoPath, message string) (ActionResult, error) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return ActionResult{}, fmt.Errorf("commit message cannot be empty")
	}

	res := RunGit(repoPath, "commit", "-m", trimmed)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Creating commit", res)
	}

	return ActionResult{
		Success:   true,
		Command:   res.Command,
		Message:   "Committed changes",
		UndoType:  "reset_soft",
		UndoLabel: "Undo commit (git reset --soft HEAD~1)",
	}, nil
}

// GetBranches lists local branches using machine-readable `git branch --format=`.
func (a *App) GetBranches(repoPath string) ([]BranchInfo, error) {
	// Note: `git branch --format=` uses for-each-ref formatting where hex escapes are `%1f` (not `%x1f`).
	res := RunGit(repoPath, "branch", "--format=%(refname:short)%1f%(HEAD)%1f%(upstream:short)%1f%(upstream:track)%1f%(objectname:short)")
	if res.ExitCode != 0 {
		return nil, FormatGitError("Listing branches", res)
	}
	return ParseBranches(res.Stdout), nil
}

// SwitchBranch switches to an existing local branch (`git switch <name>`).
func (a *App) SwitchBranch(repoPath, name string) (ActionResult, error) {
	curRes := RunGit(repoPath, "branch", "--show-current")
	prevBranch := strings.TrimSpace(curRes.Stdout)

	res := RunGit(repoPath, "switch", name)
	if res.ExitCode != 0 {
		lower := strings.ToLower(res.Stderr)
		if strings.Contains(lower, "would be overwritten") || strings.Contains(lower, "uncommitted changes") || strings.Contains(lower, "local changes") {
			return ActionResult{Command: res.Command}, fmt.Errorf("DIRTY_SWITCH_BLOCKED:%s", res.Stderr)
		}
		return ActionResult{Command: res.Command}, FormatGitError("Switching branch to "+name, res)
	}

	action := ActionResult{
		Success: true,
		Command: res.Command,
		Message: "Switched to branch " + name,
	}
	if prevBranch != "" && prevBranch != name {
		action.UndoType = "switch_branch"
		action.UndoTarget = prevBranch
		action.UndoLabel = "Switch back to " + prevBranch
	}
	return action, nil
}

func (a *App) emitBusyStep(step string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "busy-step", step)
	}
}

// SavepointAndSwitchBranch creates a pre-switch savepoint, stashes dirty tracked+untracked changes,
// switches to targetBranch, and reapplies the stash with --index.
func (a *App) SavepointAndSwitchBranch(repoPath, targetBranch string) (ActionResult, error) {
	curRes := RunGit(repoPath, "branch", "--show-current")
	fromBranch := strings.TrimSpace(curRes.Stdout)
	if fromBranch == "" {
		fromBranch = "HEAD"
	}

	var preTotals map[string]LineStats
	var preUntracked map[string]struct{}
	if preSt, stErr := a.GetStatus(repoPath); stErr == nil {
		preTotals, preUntracked = buildDirtyTotals(preSt)
	}

	a.emitBusyStep("Creating savepoint…")
	sp, cmds, err := CreateRepoSavepoint(repoPath, "pre-switch/"+fromBranch)
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("switch aborted because savepoint failed: %w", err)
	}

	a.emitBusyStep("Stashing changes…")
	pushRes := RunGit(repoPath, "stash", "push", "--include-untracked", "-m", sp.Label)
	cmds = append(cmds, pushRes.Command)
	if pushRes.ExitCode != 0 {
		return ActionResult{Command: pushRes.Command, Commands: cmds, Savepoint: &sp}, FormatGitError("Stashing working tree before branch switch", pushRes)
	}
	pushedStash := !strings.Contains(strings.ToLower(pushRes.Stdout), "no local changes to save")

	a.emitBusyStep("Switching branch…")
	swRes := RunGit(repoPath, "switch", targetBranch)
	cmds = append(cmds, swRes.Command)
	if swRes.ExitCode != 0 {
		// Restore working tree back on the original branch; drop nothing.
		if pushedStash {
			a.emitBusyStep("Restoring working tree…")
			restoreRes := RunGit(repoPath, "stash", "apply", "--index", "stash@{0}")
			cmds = append(cmds, restoreRes.Command)
			if restoreRes.ExitCode != 0 {
				fbRes := RunGit(repoPath, "stash", "apply", "stash@{0}")
				cmds = append(cmds, fbRes.Command)
			}
		}
		return ActionResult{Command: strings.Join(cmds, " && "), Commands: cmds, Savepoint: &sp},
			fmt.Errorf("could not switch to %q (your working tree was restored on %s; savepoint %s and stash@{0} were kept): %s",
				targetBranch, fromBranch, sp.Label, swRes.Stderr)
	}

	if !pushedStash {
		action := ActionResult{
			Success:   true,
			Command:   strings.Join(cmds, " && "),
			Commands:  cmds,
			Message:   fmt.Sprintf("Switched to %s (savepoint %s retained)", targetBranch, sp.Label),
			Savepoint: &sp,
		}
		if fromBranch != "" && fromBranch != "HEAD" && fromBranch != targetBranch {
			action.UndoType = "switch_branch"
			action.UndoTarget = fromBranch
			action.UndoLabel = "Switch back to " + fromBranch
		}
		return action, nil
	}

	a.emitBusyStep("Reapplying changes…")
	applyRes := RunGit(repoPath, "stash", "apply", "--index", "stash@{0}")
	cmds = append(cmds, applyRes.Command)
	appliedWithoutIndex := false

	if applyRes.ExitCode != 0 {
		if hasUnmergedEntries(repoPath) {
			conflicts := listUnmergedPaths(repoPath)
			return ActionResult{
				Success:       true,
				Command:       strings.Join(cmds, " && "),
				Commands:      cmds,
				HasConflicts:  true,
				ConflictFiles: conflicts,
				Message: fmt.Sprintf(
					"Switched to %s, but reapplying your changes hit conflicts (%s). Recovery: savepoint %q and stash@{0} were both retained.",
					targetBranch, strings.Join(conflicts, ", "), sp.Label),
				Savepoint: &sp,
			}, nil
		}

		// `--index` aborted without applying; retry with plain `git stash apply stash@{0}`.
		a.emitBusyStep("Retrying reapply without index state…")
		plainRes := RunGit(repoPath, "stash", "apply", "stash@{0}")
		cmds = append(cmds, plainRes.Command)

		if hasUnmergedEntries(repoPath) {
			conflicts := listUnmergedPaths(repoPath)
			return ActionResult{
				Success:       true,
				Command:       strings.Join(cmds, " && "),
				Commands:      cmds,
				HasConflicts:  true,
				ConflictFiles: conflicts,
				Message: fmt.Sprintf(
					"Switched to %s, but reapplying your changes hit conflicts (%s). Recovery: savepoint %q and stash@{0} were both retained.",
					targetBranch, strings.Join(conflicts, ", "), sp.Label),
				Savepoint: &sp,
			}, nil
		}

		if plainRes.ExitCode != 0 {
			return ActionResult{
				Success:       true,
				Command:       strings.Join(cmds, " && "),
				Commands:      cmds,
				ReapplyFailed: true,
				Message: fmt.Sprintf(
					"Your changes could not be reapplied automatically. They are safe in savepoint %s and stash stash@{0} — restore the savepoint to get them back.",
					sp.Label),
				Savepoint: &sp,
			}, nil
		}

		appliedWithoutIndex = true
	}

	dropRes := RunGit(repoPath, "stash", "drop", "stash@{0}")
	cmds = append(cmds, dropRes.Command)
	if dropRes.ExitCode != 0 {
		return ActionResult{Command: strings.Join(cmds, " && "), Commands: cmds, Savepoint: &sp},
			FormatGitError("Switched and reapplied changes, but dropping temporary stash failed", dropRes)
	}

	msg := fmt.Sprintf("Switched to %s; your changes were reapplied (savepoint %s retained)", targetBranch, sp.Label)
	if appliedWithoutIndex {
		msg = fmt.Sprintf("Switched to %s; reapplied without index state — previously staged changes are now unstaged (savepoint %s retained)", targetBranch, sp.Label)
	}
	if len(preTotals) > 0 || len(preUntracked) > 0 {
		if postSt, stErr := a.GetStatus(repoPath); stErr == nil {
			postTotals, postUntracked := buildDirtyTotals(postSt)
			if didDirtyShrink(preTotals, preUntracked, postTotals, postUntracked) {
				msg += fmt.Sprintf(". Some changes matched %s's commits and no longer appear as working changes. Savepoint %s holds your pre-switch state.", targetBranch, sp.Label)
			}
		}
	}

	action := ActionResult{
		Success:             true,
		Command:             strings.Join(cmds, " && "),
		Commands:            cmds,
		AppliedWithoutIndex: appliedWithoutIndex,
		Message:             msg,
		Savepoint:           &sp,
	}
	if fromBranch != "" && fromBranch != "HEAD" && fromBranch != targetBranch {
		action.UndoType = "switch_branch"
		action.UndoTarget = fromBranch
		action.UndoLabel = "Switch back to " + fromBranch
	}
	return action, nil
}

// CreateBranch creates and switches to a new branch from HEAD (`git switch -c <name>`).
func (a *App) CreateBranch(repoPath, name string) (ActionResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return ActionResult{}, fmt.Errorf("branch name cannot be empty")
	}

	curRes := RunGit(repoPath, "branch", "--show-current")
	prevBranch := strings.TrimSpace(curRes.Stdout)

	isDirty := false
	if st, err := a.GetStatus(repoPath); err == nil && st.DirtyCount > 0 {
		isDirty = true
	}

	res := RunGit(repoPath, "switch", "-c", name)
	if res.ExitCode != 0 {
		return ActionResult{Command: res.Command}, FormatGitError("Creating branch "+name, res)
	}

	msg := "Created and switched to branch " + name
	if isDirty {
		msg += " (created at current commit; dirty changes carried)"
	}

	action := ActionResult{
		Success: true,
		Command: res.Command,
		Message: msg,
	}
	if prevBranch != "" {
		action.UndoType = "switch_branch"
		action.UndoTarget = prevBranch
		action.UndoLabel = "Switch back to " + prevBranch
	}
	return action, nil
}

// DeleteBranch deletes a non-current local branch after creating (or reusing) a pre-branch-delete savepoint.
func (a *App) DeleteBranch(repoPath, name string, force bool, existingSavepointID string) (BranchDeleteResult, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return BranchDeleteResult{}, fmt.Errorf("branch name cannot be empty")
	}
	curRes := RunGit(repoPath, "branch", "--show-current")
	if strings.TrimSpace(curRes.Stdout) == name {
		return BranchDeleteResult{}, fmt.Errorf("cannot delete the currently checked-out branch %q", name)
	}

	tipRes := RunGit(repoPath, "rev-parse", "--verify", "refs/heads/"+name)
	if tipRes.ExitCode != 0 {
		return BranchDeleteResult{}, FormatGitError("Resolving branch tip "+name, tipRes)
	}
	tipHash := strings.TrimSpace(tipRes.Stdout)

	var sp Savepoint
	var cmds []string
	if existingSavepointID != "" {
		found, findErr := findSavepoint(filepath.Clean(repoPath), existingSavepointID)
		if findErr == nil {
			sp = found
		}
	}
	if sp.ID == "" {
		created, spCmds, err := CreateRepoSavepoint(repoPath, "pre-branch-delete/"+name)
		if err != nil {
			return BranchDeleteResult{}, fmt.Errorf("branch delete aborted because safety savepoint failed: %w", err)
		}
		sp = created
		cmds = append(cmds, spCmds...)
	}

	flag := "-d"
	if force {
		flag = "-D"
	}
	delRes := RunGit(repoPath, "branch", flag, name)
	cmds = append(cmds, delRes.Command)
	if delRes.ExitCode != 0 {
		lower := strings.ToLower(delRes.Stderr)
		if !force && strings.Contains(lower, "not fully merged") {
			return BranchDeleteResult{
				Success:        false,
				NeedsForce:     true,
				GitReason:      delRes.Stderr,
				ForceCmd:       FormatGitCommand("branch", "-D", name),
				SavepointID:    sp.ID,
				SavepointLabel: sp.Label,
			}, nil
		}
		return BranchDeleteResult{}, FormatGitError("Deleting branch "+name, delRes)
	}

	return BranchDeleteResult{
		Success: true,
		Action: ActionResult{
			Success:    true,
			Command:    delRes.Command,
			Commands:   cmds,
			Message:    fmt.Sprintf("Deleted branch %s (savepoint %s created)", name, sp.Label),
			UndoType:   "recreate_branch",
			UndoTarget: name + "\x1f" + tipHash,
			UndoLabel:  FormatGitCommand("branch", name, tipHash),
			Savepoint:  &sp,
		},
	}, nil
}

// PreviewReset computes commit count, dirty count, and exact commands for resetting to targetHash.
func (a *App) PreviewReset(repoPath, targetHash string) (ResetPreview, error) {
	shortHash := targetHash
	if len(shortHash) > 7 {
		shortHash = shortHash[:7]
	}

	commitCount := 0
	cntRes := RunGit(repoPath, "rev-list", "--count", targetHash+"..HEAD")
	if cntRes.ExitCode == 0 {
		fmt.Sscanf(strings.TrimSpace(cntRes.Stdout), "%d", &commitCount)
	}

	status, err := a.GetStatus(repoPath)
	dirtyCount := 0
	if err == nil {
		dirtyCount = status.DirtyCount
	}

	return ResetPreview{
		TargetHash:   targetHash,
		ShortHash:    shortHash,
		CommitCount:  commitCount,
		DirtyCount:   dirtyCount,
		SoftCommand:  FormatGitCommand("reset", "--soft", targetHash),
		MixedCommand: FormatGitCommand("reset", "--mixed", targetHash),
		HardCommand:  FormatGitCommand("reset", "--hard", targetHash),
	}, nil
}

// ResetToCommit resets HEAD to targetHash using soft, mixed, or hard mode.
func (a *App) ResetToCommit(repoPath, targetHash, mode string) (ActionResult, error) {
	headRes := RunGit(repoPath, "rev-parse", "HEAD")
	if headRes.ExitCode != 0 {
		return ActionResult{}, FormatGitError("Reading current HEAD before reset", headRes)
	}
	prevHead := strings.TrimSpace(headRes.Stdout)

	shortTarget := targetHash
	if len(shortTarget) > 7 {
		shortTarget = shortTarget[:7]
	}

	var cmds []string
	var sp *Savepoint

	switch mode {
	case "soft":
		msgRes := RunGit(repoPath, "log", "-1", "--pretty=%B", "HEAD")
		origMsg := strings.TrimSpace(msgRes.Stdout)

		res := RunGit(repoPath, "reset", "--soft", targetHash)
		cmds = append(cmds, res.Command)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command, Commands: cmds}, FormatGitError("Soft resetting to "+shortTarget, res)
		}
		return ActionResult{
			Success:     true,
			Command:     res.Command,
			Commands:    cmds,
			Message:     fmt.Sprintf("Soft reset to %s (changes kept staged)", shortTarget),
			UndoType:    "reset_to_head",
			UndoTarget:  prevHead,
			UndoLabel:   FormatGitCommand("reset", "--soft", prevHead),
			UndoMessage: origMsg,
		}, nil
	case "mixed", "hard":
		createdSp, spCmds, err := CreateRepoSavepoint(repoPath, "pre-reset/"+shortTarget)
		cmds = append(cmds, spCmds...)
		if err != nil {
			return ActionResult{Commands: cmds}, fmt.Errorf("reset aborted because safety savepoint failed: %w", err)
		}
		sp = &createdSp

		flag := "--" + mode
		res := RunGit(repoPath, "reset", flag, targetHash)
		cmds = append(cmds, res.Command)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command, Commands: cmds, Savepoint: sp}, FormatGitError(strings.Title(mode)+" resetting to "+shortTarget, res)
		}
		return ActionResult{
			Success:    true,
			Command:    res.Command,
			Commands:   cmds,
			Message:    fmt.Sprintf("%s reset to %s (savepoint %s created)", strings.Title(mode), shortTarget, sp.Label),
			UndoType:   "restore_savepoint",
			UndoTarget: sp.ID,
			UndoLabel:  "Restore pre-reset savepoint (" + sp.Label + ")",
			Savepoint:  sp,
		}, nil
	default:
		return ActionResult{}, fmt.Errorf("unsupported reset mode %q", mode)
	}
}

// GetLog returns the last `limit` commits (default 100) using unit-separator format.
func (a *App) GetLog(repoPath string, limit int) ([]CommitInfo, error) {
	if limit <= 0 {
		limit = 100
	}
	res := RunGit(repoPath, "log", fmt.Sprintf("-n%d", limit), "--pretty=format:%H%x1f%h%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e")
	if res.ExitCode != 0 {
		// Handle empty/unborn repo gracefully.
		if strings.Contains(strings.ToLower(res.Stderr), "does not have any commits yet") {
			return []CommitInfo{}, nil
		}
		return nil, FormatGitError("Reading commit log", res)
	}
	return ParseLog(res.Stdout), nil
}

// GetCommitDetail returns changed files and parsed diff (`git show`, or `git diff <hash>^1 <hash>` for merges).
func (a *App) GetCommitDetail(repoPath, hash string) (CommitDetail, error) {
	metaRes := RunGit(repoPath, "show", "-s", "--pretty=format:%H%x1f%h%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e", hash)
	if metaRes.ExitCode != 0 {
		return CommitDetail{}, FormatGitError("Reading commit metadata", metaRes)
	}
	commits := ParseLog(metaRes.Stdout)
	var commit CommitInfo
	if len(commits) > 0 {
		commit = commits[0]
	}

	parents := getCommitParents(repoPath, hash)
	var statRes, diffRes GitResult
	if len(parents) > 1 {
		statRes = RunGit(repoPath, "diff", "--numstat", hash+"^1", hash)
		diffRes = RunGit(repoPath, "diff", hash+"^1", hash)
	} else {
		statRes = RunGit(repoPath, "show", "--numstat", "--pretty=format:", hash)
		diffRes = RunGit(repoPath, "show", "--pretty=format:", hash)
	}

	if statRes.ExitCode != 0 {
		return CommitDetail{}, FormatGitError("Reading commit file stats", statRes)
	}
	files := ParseNumstatList(statRes.Stdout)

	if diffRes.ExitCode != 0 {
		return CommitDetail{}, FormatGitError("Reading commit diff", diffRes)
	}
	diffs := ParseUnifiedDiff(diffRes.Stdout)

	return CommitDetail{
		Commit:  commit,
		Parents: parents,
		Files:   files,
		Diffs:   diffs,
		Command: diffRes.Command,
	}, nil
}

// ListTrackedFiles returns all tracked files in the repository (`git ls-files`).
func (a *App) ListTrackedFiles(repoPath string) (TrackedFilesResult, error) {
	return ListTrackedFiles(repoPath)
}

// GetBlame runs `git blame --porcelain [<commitHash>] -- <path>` (read-only).
func (a *App) GetBlame(repoPath, path, commitHash string) (BlameResult, error) {
	return GetFileBlame(repoPath, path, commitHash)
}

// GetGraphLog fetches commits across all branches with parent hashes and branch refs (read-only).
func (a *App) GetGraphLog(repoPath string, limit, skip int) (GraphLogResult, error) {
	return GetGraphLog(repoPath, limit, skip)
}

// SearchAllHistory searches all commits across all branches by message/author (read-only).
func (a *App) SearchAllHistory(repoPath, query, author string) (GraphLogResult, error) {
	return SearchAllHistory(repoPath, query, author)
}

// GetFileHistory returns commit history for a single file following renames (read-only).
func (a *App) GetFileHistory(repoPath, path string) (FileHistoryResult, error) {
	return GetFileHistory(repoPath, path)
}

// GetCommitFileDiff returns a single file's diff at a commit (read-only).
func (a *App) GetCommitFileDiff(repoPath, hash, pathAtCommit string) (CommitDetail, error) {
	return GetCommitFileDiff(repoPath, hash, pathAtCommit)
}

// GetFileAtCommit reads full file content at a commit via `git show <hash>:<path>` (read-only).
func (a *App) GetFileAtCommit(repoPath, hash, pathAtCommit string) (FileContentResult, error) {
	return GetFileAtCommit(repoPath, hash, pathAtCommit)
}

// CreateSavepoint creates a new savepoint for the repository.
func (a *App) CreateSavepoint(repoPath, label string) (ActionResult, error) {
	sp, cmds, err := CreateRepoSavepoint(repoPath, label)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}
	cmdDisplay := strings.Join(cmds, " && ")
	return ActionResult{
		Success:   true,
		Command:   cmdDisplay,
		Commands:  cmds,
		Message:   fmt.Sprintf("Created savepoint %s (%s)", sp.Label, sp.ShortHead),
		Savepoint: &sp,
	}, nil
}

// ListSavepoints returns all savepoints stored for repoPath.
func (a *App) ListSavepoints(repoPath string) ([]Savepoint, error) {
	return ListRepoSavepoints(repoPath)
}

// ListSavepointsWithMeta returns savepoints plus retention and storage size info.
func (a *App) ListSavepointsWithMeta(repoPath string) (SavepointListResult, error) {
	return ListRepoSavepointsWithMeta(repoPath)
}

// RenameSavepoint renames a savepoint and updates its stash message reference.
func (a *App) RenameSavepoint(repoPath, id, newLabel string) (ActionResult, error) {
	sp, cmds, err := RenameRepoSavepoint(repoPath, id, newLabel)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}
	return ActionResult{
		Success:   true,
		Command:   strings.Join(cmds, " && "),
		Commands:  cmds,
		Message:   fmt.Sprintf("Renamed savepoint to %s", sp.Label),
		Savepoint: &sp,
	}, nil
}

// PreviewDeleteSavepoint returns exact cleanup commands before deleting a savepoint.
func (a *App) PreviewDeleteSavepoint(repoPath, id string) (DeletePreview, error) {
	return PreviewDeleteRepoSavepoint(repoPath, id)
}

// DeleteSavepoint deletes a savepoint record, its stash entry, and its snapshot folder.
func (a *App) DeleteSavepoint(repoPath, id string) (ActionResult, error) {
	cmds, err := DeleteRepoSavepoint(repoPath, id)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}
	return ActionResult{
		Success:  true,
		Command:  strings.Join(cmds, " && "),
		Commands: cmds,
		Message:  "Deleted savepoint",
	}, nil
}

// CleanupExpiredSavepoints deletes all expired auto-savepoints (> 20) for repoPath.
func (a *App) CleanupExpiredSavepoints(repoPath string) (ActionResult, error) {
	count, cmds, err := CleanupExpiredRepoSavepoints(repoPath)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}
	return ActionResult{
		Success:  true,
		Command:  strings.Join(cmds, " && "),
		Commands: cmds,
		Message:  fmt.Sprintf("Cleaned up %d expired auto-savepoint(s)", count),
	}, nil
}

// PreviewRestoreSavepoint returns a preview of what restoring a savepoint will affect.
func (a *App) PreviewRestoreSavepoint(repoPath, id string) (RestorePreview, error) {
	return PreviewRestoreRepoSavepoint(repoPath, id)
}

// ReviewDiffResult bundles a review diff with its exact git command.
type ReviewDiffResult struct {
	Diff    DiffFile `json:"diff"`
	Command string   `json:"command"`
}

// GetReviewSummary computes changes between the selected baseline and working tree.
func (a *App) GetReviewSummary(repoPath, baselineKey string) (ReviewSummary, error) {
	return GetReviewSummary(repoPath, baselineKey)
}

// GetReviewFileDiff returns the baseline-vs-current diff for a file in Review mode.
func (a *App) GetReviewFileDiff(repoPath, baselineKey, path, source string) (ReviewDiffResult, error) {
	df, cmd, err := GetReviewFileDiff(repoPath, baselineKey, path, source)
	return ReviewDiffResult{Diff: df, Command: cmd}, err
}

// SetReviewMark persists or clears a reviewed file mark in review.json.
func (a *App) SetReviewMark(repoPath, path, diffHash string, reviewed bool) error {
	return ToggleReviewMark(repoPath, path, diffHash, reviewed)
}

// PreviewKeepReviewHunk checks whether keeping a review hunk overlaps HEAD<->baseline changes.
func (a *App) PreviewKeepReviewHunk(repoPath, baselineKey, path string, hunkIndex int) (KeepHunkPreview, error) {
	return PreviewKeepReviewHunk(repoPath, baselineKey, path, hunkIndex)
}

// KeepReviewHunk stages a hunk from Review mode.
func (a *App) KeepReviewHunk(repoPath, baselineKey, path string, hunkIndex int) (ActionResult, error) {
	return KeepReviewHunk(repoPath, baselineKey, path, hunkIndex)
}

// UnkeepReviewHunk unstages a previously kept hunk from Review mode.
func (a *App) UnkeepReviewHunk(repoPath, baselineKey, path string, hunkIndex int) (ActionResult, error) {
	return UnkeepReviewHunk(repoPath, baselineKey, path, hunkIndex)
}

// KeepAllReview stages only the review-scope files.
func (a *App) KeepAllReview(repoPath string, paths []string) (ActionResult, error) {
	return KeepAllReview(repoPath, paths)
}

// PreviewRevertAllReview returns literal commands for reverting all changes to baseline.
func (a *App) PreviewRevertAllReview(repoPath, baselineKey string) (RestorePreview, error) {
	return PreviewRevertAllReview(repoPath, baselineKey)
}

// RevertReviewHunk reverts a hunk in the working tree after creating/reusing a savepoint.
func (a *App) RevertReviewHunk(repoPath, baselineKey, path string, hunkIndex int, existingSavepointID string) (ActionResult, error) {
	return RevertReviewHunk(repoPath, baselineKey, path, hunkIndex, existingSavepointID)
}

// RevertReviewFile reverts a file to its baseline state after creating/reusing a savepoint.
func (a *App) RevertReviewFile(repoPath, baselineKey, path, source, existingSavepointID string) (ActionResult, error) {
	return RevertReviewFile(repoPath, baselineKey, path, source, existingSavepointID)
}

// RevertAllReview restores the entire baseline state after creating a safety savepoint.
func (a *App) RevertAllReview(repoPath, baselineKey string) (ActionResult, error) {
	return RevertAllReview(repoPath, baselineKey)
}

// GetConflicts detects unmerged/conflicted files from git status --porcelain=v2.
func (a *App) GetConflicts(repoPath string) (ConflictStatusResult, error) {
	return GetConflictStatus(repoPath)
}

// GetConflictFile reads a conflicted working file with conflict markers tagged.
func (a *App) GetConflictFile(repoPath, path string) (ConflictFileView, error) {
	return ReadConflictFile(repoPath, path)
}

// ResolveConflict resolves a conflicted file via ours, theirs, or manual mark-resolved.
func (a *App) ResolveConflict(repoPath, path, mode, existingSavepointID string) (ActionResult, error) {
	return ResolveConflictFile(repoPath, path, mode, existingSavepointID)
}

// DropRetainedStash drops a retained stash entry after conflicts are resolved.
func (a *App) DropRetainedStash(repoPath, stashRef string) (ActionResult, error) {
	return DropRetainedStash(repoPath, stashRef)
}

// RestoreSavepoint restores a savepoint after creating a fresh pre-restore savepoint.
func (a *App) RestoreSavepoint(repoPath, id string) (ActionResult, error) {
	curHead := strings.TrimSpace(RunGit(repoPath, "rev-parse", "HEAD").Stdout)
	curBranch := strings.TrimSpace(RunGit(repoPath, "branch", "--show-current").Stdout)

	preSp, cmds, err := RestoreRepoSavepoint(repoPath, id)
	if err != nil {
		return ActionResult{Commands: cmds}, err
	}

	undoType := "restore_savepoint"
	undoTarget := preSp.ID
	undoLabel := "Restore pre-restore state"
	if curBranch != "" && curHead != "" {
		undoType = "restore_savepoint_and_ref"
		undoTarget = preSp.ID + "\x1f" + curBranch + "\x1f" + curHead
		undoLabel = fmt.Sprintf("Restore pre-restore state & branch %s", curBranch)
	}

	if cf, cfErr := GetConflictStatus(repoPath); cfErr == nil && cf.HasConflicts {
		names := make([]string, 0, len(cf.Files))
		for _, f := range cf.Files {
			names = append(names, f.Path)
		}
		return ActionResult{
			Success:       true,
			Command:       strings.Join(cmds, " ; "),
			Commands:      cmds,
			HasConflicts:  true,
			ConflictFiles: names,
			Message:       fmt.Sprintf("Restored savepoint with conflicts in %s. Resolve conflicts in the Conflict Resolver.", strings.Join(names, ", ")),
			UndoType:      undoType,
			UndoTarget:    undoTarget,
			UndoLabel:     undoLabel,
			Savepoint:     &preSp,
		}, nil
	}
	return ActionResult{
		Success:    true,
		Command:    strings.Join(cmds, " ; "),
		Commands:   cmds,
		Message:    "Restored savepoint (created pre-restore savepoint first)",
		UndoType:   undoType,
		UndoTarget: undoTarget,
		UndoLabel:  undoLabel,
		Savepoint:  &preSp,
	}, nil
}

// UndoAction executes a safe inverse operation from the Undo timeline.
func (a *App) UndoAction(repoPath, undoType, target string) (ActionResult, error) {
	switch undoType {
	case "unstage":
		return a.UnstageFile(repoPath, target)
	case "stage":
		return a.StageFile(repoPath, target)
	case "unstage_all":
		return a.UnstageAll(repoPath)
	case "unstage_hunk_patch":
		res := RunGitWithStdin(repoPath, target, "apply", "--cached", "--reverse", "-")
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Undoing staged hunk", res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: "Undid hunk stage",
		}, nil
	case "stage_hunk_patch":
		res := RunGitWithStdin(repoPath, target, "apply", "--cached", "--unidiff-zero", "-")
		if res.ExitCode != 0 {
			res = RunGitWithStdin(repoPath, target, "apply", "--cached", "-")
			if res.ExitCode != 0 {
				return ActionResult{Command: res.Command}, FormatGitError("Undoing unstaged hunk", res)
			}
		}
		return ActionResult{
			Success: true,
			Command: FormatGitCommand("apply", "--cached", "-"),
			Message: "Undid hunk unstage",
		}, nil
	case "reset_soft":
		msgRes := RunGit(repoPath, "log", "-1", "--pretty=%B", "HEAD")
		origMsg := strings.TrimSpace(msgRes.Stdout)

		res := RunGit(repoPath, "reset", "--soft", "HEAD~1")
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Undoing last commit", res)
		}
		return ActionResult{
			Success:     true,
			Command:     res.Command,
			Message:     "Undid last commit (changes kept staged)",
			UndoMessage: origMsg,
		}, nil
	case "reset_to_head":
		res := RunGit(repoPath, "reset", "--soft", target)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Restoring previous HEAD", res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: "Restored previous HEAD (" + target[:minInt(7, len(target))] + ")",
		}, nil
	case "recreate_branch":
		parts := strings.SplitN(target, "\x1f", 2)
		if len(parts) != 2 {
			return ActionResult{}, fmt.Errorf("invalid branch undo target")
		}
		res := RunGit(repoPath, "branch", parts[0], parts[1])
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Recreating branch "+parts[0], res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: fmt.Sprintf("Recreated branch %s at %s", parts[0], parts[1][:minInt(7, len(parts[1]))]),
		}, nil
	case "unstage_paths":
		paths := strings.Split(target, "\x1f")
		args := append([]string{"restore", "--staged", "--"}, paths...)
		res := RunGit(repoPath, args...)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Unstaging kept review files", res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: fmt.Sprintf("Unstaged %d kept review file(s)", len(paths)),
		}, nil
	case "restore_index_blob":
		parts := strings.SplitN(target, "\x1f", 3)
		if len(parts) != 3 {
			return ActionResult{}, fmt.Errorf("invalid index restore target")
		}
		cacheInfo := fmt.Sprintf("%s,%s,%s", parts[0], parts[1], parts[2])
		res := RunGit(repoPath, "update-index", "--add", "--cacheinfo", cacheInfo)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Restoring previous index state", res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: "Restored previous staged state for " + parts[2],
		}, nil
	case "restore_savepoint_and_ref":
		parts := strings.SplitN(target, "\x1f", 3)
		if len(parts) != 3 {
			return a.RestoreSavepoint(repoPath, target)
		}
		res, err := a.RestoreSavepoint(repoPath, parts[0])
		if err != nil {
			return res, err
		}
		refRes := RunGit(repoPath, "update-ref", "refs/heads/"+parts[1], parts[2])
		if refRes.ExitCode != 0 {
			return res, FormatGitError("Restoring branch ref "+parts[1], refRes)
		}
		res.Commands = append(res.Commands, refRes.Command)
		res.Command = strings.Join(res.Commands, " ; ")
		res.Message = fmt.Sprintf("Restored pre-restore state and branch %s (%s)", parts[1], parts[2][:minInt(7, len(parts[2]))])
		return res, nil
	case "remove_origin":
		res := RunGit(repoPath, "remote", "remove", target)
		if res.ExitCode != 0 {
			return ActionResult{Command: res.Command}, FormatGitError("Removing remote "+target, res)
		}
		return ActionResult{
			Success: true,
			Command: res.Command,
			Message: "Removed remote " + target + " (GitHub repository remains intact online)",
		}, nil
	case "switch_branch":
		return a.SwitchBranch(repoPath, target)
	case "restore_savepoint":
		return a.RestoreSavepoint(repoPath, target)
	default:
		return ActionResult{}, fmt.Errorf("no safe undo operation is available for %q", undoType)
	}
}

// GetGitHubStatus reads the persisted GitHub connection from Windows Credential Manager.
func (a *App) GetGitHubStatus() GitHubStatus {
	acct, token, err := LoadGitHubConnection()
	if err != nil || acct == nil || token == "" {
		return GitHubStatus{
			Connected:            false,
			DeviceFlowConfigured: strings.TrimSpace(GitHubClientID) != "",
		}
	}
	return GitHubStatus{
		Connected:            true,
		DeviceFlowConfigured: strings.TrimSpace(GitHubClientID) != "",
		Account:              acct,
	}
}

// StartGitHubDeviceFlow initiates GitHub OAuth Device Flow.
func (a *App) StartGitHubDeviceFlow() (DeviceCodeResponse, error) {
	return StartDeviceFlow()
}

// PollGitHubDeviceFlow polls GitHub OAuth Device Flow for authorization.
func (a *App) PollGitHubDeviceFlow(deviceCode string) (DevicePollResult, error) {
	return PollDeviceFlow(deviceCode)
}

// ConnectGitHubWithPAT validates and saves a GitHub Personal Access Token.
func (a *App) ConnectGitHubWithPAT(token string) (GitHubAccount, error) {
	return ConnectGitHubPAT(token)
}

// DisconnectGitHub removes the stored GitHub token and cached profile.
func (a *App) DisconnectGitHub() error {
	return DisconnectGitHubAccount()
}

// GetRepoRemoteInfo inspects origin remote, GitHub web URL, and ahead/behind counts.
func (a *App) GetRepoRemoteInfo(repoPath string) RepoRemoteInfo {
	info := RepoRemoteInfo{}
	info.HasCommits = RunGit(repoPath, "rev-parse", "--verify", "HEAD").ExitCode == 0
	branchRes := RunGit(repoPath, "branch", "--show-current")
	info.Branch = strings.TrimSpace(branchRes.Stdout)
	info.IsDetached = info.HasCommits && info.Branch == ""

	remRes := RunGit(repoPath, "remote", "get-url", "origin")
	if remRes.ExitCode == 0 {
		info.HasOrigin = true
		info.OriginURL = strings.TrimSpace(remRes.Stdout)
		info.IsHTTPS = strings.HasPrefix(strings.ToLower(info.OriginURL), "https://") ||
			strings.HasPrefix(strings.ToLower(info.OriginURL), "http://")
		if webURL := toGitHubWebURL(info.OriginURL); webURL != "" {
			info.IsGitHub = true
			info.GitHubWebURL = webURL
		}
	}

	upRes := RunGit(repoPath, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if upRes.ExitCode == 0 {
		info.HasUpstream = true
		info.UpstreamName = strings.TrimSpace(upRes.Stdout)
		lrRes := RunGit(repoPath, "rev-list", "--left-right", "--count", "HEAD...@{upstream}")
		if lrRes.ExitCode == 0 {
			fields := strings.Fields(strings.TrimSpace(lrRes.Stdout))
			if len(fields) == 2 {
				fmt.Sscanf(fields[0], "%d", &info.Ahead)
				fmt.Sscanf(fields[1], "%d", &info.Behind)
			}
		}
	}
	return info
}

// PublishToGitHub creates a GitHub repository, adds `origin`, and pushes the current branch.
func (a *App) PublishToGitHub(repoPath, name, description string, private bool) (PublishResult, error) {
	rInfo := a.GetRepoRemoteInfo(repoPath)
	if !rInfo.HasCommits {
		return PublishResult{}, fmt.Errorf("NO_COMMITS:Make your first commit first — GitHub needs something to publish")
	}
	if rInfo.IsDetached {
		return PublishResult{}, fmt.Errorf("Cannot publish from a detached HEAD. Switch to or create a branch first.")
	}
	if rInfo.HasOrigin {
		return PublishResult{}, fmt.Errorf("This repository already has an origin remote (%s).", rInfo.OriginURL)
	}

	acct, token, err := LoadGitHubConnection()
	if err != nil || acct == nil || token == "" {
		return PublishResult{}, fmt.Errorf("Connect GitHub first before publishing.")
	}

	repo, statusCode, err := CreateGitHubRepo(name, description, private)
	if err != nil {
		return PublishResult{SessionExpired: statusCode == 401}, err
	}

	addRes := RunGit(repoPath, "remote", "add", "origin", repo.CloneURL)
	if addRes.ExitCode != 0 {
		return PublishResult{Repo: &repo}, FormatGitError("Adding origin remote", addRes)
	}

	pushRes := RunGitWithAuth(repoPath, token, "push", "-u", "origin", rInfo.Branch)
	cmds := []string{addRes.Command, pushRes.Command}
	if pushRes.ExitCode != 0 {
		return PublishResult{
			Success:     false,
			RemoteAdded: true,
			Repo:        &repo,
			Action: ActionResult{
				Command:  strings.Join(cmds, " && "),
				Commands: cmds,
			},
		}, FormatGitError("Created GitHub repo and added origin, but initial push failed", pushRes)
	}

	return PublishResult{
		Success:     true,
		RemoteAdded: true,
		Repo:        &repo,
		Action: ActionResult{
			Success:    true,
			Command:    strings.Join(cmds, " && "),
			Commands:   cmds,
			Message:    fmt.Sprintf("Published to GitHub: %s", repo.FullName),
			UndoType:   "remove_origin",
			UndoTarget: "origin",
			UndoLabel:  "git remote remove origin (keeps GitHub repo online)",
		},
	}, nil
}

// PushRepo pushes the current branch to origin (with `-u origin <branch>` if no upstream).
func (a *App) PushRepo(repoPath string) (ActionResult, error) {
	rInfo := a.GetRepoRemoteInfo(repoPath)
	if !rInfo.HasOrigin {
		return ActionResult{}, fmt.Errorf("No origin remote is configured.")
	}
	if rInfo.IsDetached {
		return ActionResult{}, fmt.Errorf("Cannot push from a detached HEAD. Switch to a branch first.")
	}

	token := ""
	if rInfo.IsHTTPS {
		acct, tok, err := LoadGitHubConnection()
		if err != nil || acct == nil || tok == "" {
			return ActionResult{SessionExpired: true}, fmt.Errorf("Connect GitHub first to push over HTTPS.")
		}
		token = tok
	}

	var res GitResult
	if !rInfo.HasUpstream {
		res = RunGitWithAuth(repoPath, token, "push", "-u", "origin", rInfo.Branch)
	} else {
		res = RunGitWithAuth(repoPath, token, "push")
	}

	if res.ExitCode != 0 {
		lower := strings.ToLower(res.Stderr)
		if strings.Contains(lower, "non-fast-forward") || strings.Contains(lower, "fetch first") || strings.Contains(lower, "rejected") {
			return ActionResult{
				Command:   res.Command,
				NeedsPull: true,
				Message:   "GitHub has newer commits. Pull first — Savepoint will create a savepoint before pulling.",
			}, nil
		}
		if strings.Contains(lower, "401") || strings.Contains(lower, "authentication failed") {
			return ActionResult{Command: res.Command, SessionExpired: rInfo.IsHTTPS}, FormatGitError("Pushing to GitHub", res)
		}
		return ActionResult{Command: res.Command}, FormatGitError("Pushing to origin", res)
	}

	return ActionResult{
		Success: true,
		Command: res.Command,
		Message: fmt.Sprintf("Pushed %s to origin", rInfo.Branch),
	}, nil
}

// PullRepo creates a safety savepoint (`pre-pull/<branch>`), then runs `git pull --ff-only`.
func (a *App) PullRepo(repoPath string) (ActionResult, error) {
	rInfo := a.GetRepoRemoteInfo(repoPath)
	if !rInfo.HasOrigin {
		return ActionResult{}, fmt.Errorf("No origin remote is configured.")
	}
	if rInfo.IsDetached {
		return ActionResult{}, fmt.Errorf("Cannot pull into a detached HEAD. Switch to a branch first.")
	}

	token := ""
	if rInfo.IsHTTPS {
		acct, tok, err := LoadGitHubConnection()
		if err != nil || acct == nil || tok == "" {
			return ActionResult{SessionExpired: true}, fmt.Errorf("Connect GitHub first to pull over HTTPS.")
		}
		token = tok
	}

	a.emitBusyStep("Creating pre-pull savepoint…")
	sp, cmds, err := CreateRepoSavepoint(repoPath, "pre-pull/"+rInfo.Branch)
	if err != nil {
		return ActionResult{Commands: cmds}, fmt.Errorf("pull aborted because safety savepoint failed: %w", err)
	}

	a.emitBusyStep("Pulling (--ff-only) from origin…")
	res := RunGitWithAuth(repoPath, token, "pull", "--ff-only")
	cmds = append(cmds, res.Command)
	if res.ExitCode != 0 {
		if cf, cfErr := GetConflictStatus(repoPath); cfErr == nil && cf.HasConflicts {
			names := make([]string, 0, len(cf.Files))
			for _, f := range cf.Files {
				names = append(names, f.Path)
			}
			return ActionResult{
				Success:       true,
				Command:       strings.Join(cmds, " && "),
				Commands:      cmds,
				HasConflicts:  true,
				ConflictFiles: names,
				Message:       fmt.Sprintf("Pull hit conflicts in %s. Resolve them in the Conflict Resolver.", strings.Join(names, ", ")),
				Savepoint:     &sp,
			}, nil
		}
		lower := strings.ToLower(res.Stderr)
		if strings.Contains(lower, "not possible to fast-forward") || strings.Contains(lower, "diverging") || strings.Contains(lower, "diverged") {
			return ActionResult{
				Command:      strings.Join(cmds, " && "),
				Commands:     cmds,
				Diverged:     true,
				OriginBranch: "origin/" + rInfo.Branch,
				Message:      "Your branch and GitHub's have diverged. Savepoint won't merge automatically yet — pull with merge in a terminal, or reset to GitHub's version (savepoint protects you).",
				Savepoint:    &sp,
			}, nil
		}
		return ActionResult{
			Command:        strings.Join(cmds, " && "),
			Commands:       cmds,
			SessionExpired: rInfo.IsHTTPS && (strings.Contains(lower, "401") || strings.Contains(lower, "authentication failed")),
			Savepoint:      &sp,
		}, FormatGitError("Pulling from origin", res)
	}

	return ActionResult{
		Success:    true,
		Command:    strings.Join(cmds, " && "),
		Commands:   cmds,
		Message:    fmt.Sprintf("Pulled %s (savepoint %s created)", rInfo.Branch, sp.Label),
		UndoType:   "restore_savepoint",
		UndoTarget: sp.ID,
		UndoLabel:  "Restore pre-pull savepoint (" + sp.Label + ")",
		Savepoint:  &sp,
	}, nil
}

// FetchRepo fetches updates from origin (`git fetch origin`).
func (a *App) FetchRepo(repoPath string) (ActionResult, error) {
	rInfo := a.GetRepoRemoteInfo(repoPath)
	if !rInfo.HasOrigin {
		return ActionResult{}, fmt.Errorf("No origin remote is configured.")
	}
	token := ""
	if rInfo.IsHTTPS {
		acct, tok, err := LoadGitHubConnection()
		if err != nil || acct == nil || tok == "" {
			return ActionResult{SessionExpired: true}, fmt.Errorf("Connect GitHub first to fetch over HTTPS.")
		}
		token = tok
	}
	res := RunGitWithAuth(repoPath, token, "fetch", "origin")
	if res.ExitCode != 0 {
		lower := strings.ToLower(res.Stderr)
		return ActionResult{
			Command:        res.Command,
			SessionExpired: rInfo.IsHTTPS && (strings.Contains(lower, "401") || strings.Contains(lower, "authentication failed")),
		}, FormatGitError("Fetching from origin", res)
	}
	return ActionResult{
		Success: true,
		Command: res.Command,
		Message: "Fetched updates from origin",
	}, nil
}

func toGitHubWebURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if strings.HasPrefix(rawURL, "git@github.com:") {
		rest := strings.TrimPrefix(rawURL, "git@github.com:")
		rest = strings.TrimSuffix(rest, ".git")
		if rest != "" {
			return "https://github.com/" + rest
		}
		return ""
	}
	lower := strings.ToLower(rawURL)
	if strings.Contains(lower, "github.com/") {
		idx := strings.Index(lower, "github.com/")
		rest := rawURL[idx+len("github.com/"):]
		rest = strings.TrimSuffix(rest, ".git")
		rest = strings.Trim(rest, "/")
		if rest != "" {
			return "https://github.com/" + rest
		}
	}
	return ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func listUnmergedPaths(repoPath string) []string {
	res := RunGit(repoPath, "ls-files", "-u")
	seen := make(map[string]struct{})
	var out []string
	for _, line := range strings.Split(strings.ReplaceAll(res.Stdout, "\r\n", "\n"), "\n") {
		tabParts := strings.SplitN(line, "\t", 2)
		if len(tabParts) == 2 {
			p := unquoteGitPath(tabParts[1])
			if _, ok := seen[p]; !ok {
				seen[p] = struct{}{}
				out = append(out, p)
			}
		}
	}
	return out
}

func buildDirtyTotals(st StatusResult) (map[string]LineStats, map[string]struct{}) {
	totals := make(map[string]LineStats)
	for _, f := range st.Staged {
		cur := totals[f.Path]
		if f.Added > 0 {
			cur.Added += f.Added
		}
		if f.Deleted > 0 {
			cur.Deleted += f.Deleted
		}
		totals[f.Path] = cur
	}
	for _, f := range st.Changed {
		cur := totals[f.Path]
		if f.Added > 0 {
			cur.Added += f.Added
		}
		if f.Deleted > 0 {
			cur.Deleted += f.Deleted
		}
		totals[f.Path] = cur
	}
	untracked := make(map[string]struct{}, len(st.Untracked))
	for _, u := range st.Untracked {
		untracked[u.Path] = struct{}{}
	}
	return totals, untracked
}

func didDirtyShrink(preTotals map[string]LineStats, preUntracked map[string]struct{}, postTotals map[string]LineStats, postUntracked map[string]struct{}) bool {
	for path, pre := range preTotals {
		post, exists := postTotals[path]
		if !exists {
			return true
		}
		if post.Added < pre.Added || post.Deleted < pre.Deleted {
			return true
		}
	}
	for path := range preUntracked {
		if _, exists := postUntracked[path]; !exists {
			return true
		}
	}
	return false
}
