# Savepoint

**Every risky Git action gets a savepoint first.**

Savepoint is a visual, safe native Windows Git client built with Go and Wails v2. Every destructive operation creates a savepoint first, every action shows the exact `git` command it runs, and Review mode lets you inspect, keep, or revert changes from any editor or tool hunk by hunk against a pinned baseline.

> Screenshot placeholder: add `docs/screenshot.png` after building and capturing the app window.
> `![Savepoint Screenshot](docs/screenshot.png)`

---

## Why Savepoint

`lazygit` is an excellent keyboard-driven terminal client. Savepoint is built for developers who want a native Windows window, built-in blame and file history without dropping to `tig`, and automatic safety nets before destructive operations.

| Capability | Savepoint | lazygit |
| --- | --- | --- |
| Built-in Blame & File History | Built-in (`git blame`, `--follow` rename history, view-at-commit) | Sends to external `tig` / custom commands |
| Safety Savepoints | Automatic stash-backed & conflict-safe snapshots before destructive ops + 1-click restore | Manual stash / reflog |
| Undo Timeline | Session timeline with exact commands + 1-click safe Undo | Undo via reflog |
| Change Review Mode | Pinned savepoint baseline, hunk-level Keep/Revert, persisted review marks | N/A |
| Identity & Secret Guard | Warns on real email + blocks staged keys/tokens/`.env` before commit | N/A |
| Interface | Native Windows WebView2 window (mouse-first + shortcuts) | Terminal UI |
| Private Repos | Free, local-only, zero accounts or telemetry | Free, local-only |

---

## Features

### Safety
- Automatic pre-action savepoints before discard, restore, dirty branch switch, mixed/hard reset, amend, branch delete, and review revert
- Conflict-safe snapshots (`git ls-files -u -s` + worktree backup) when unmerged entries exist
- Session Undo Timeline with exact commands and safe inverse operations (`Ctrl+Z`)
- Secret & large-file pre-commit guard (private keys, GitHub tokens, AWS keys, generic secret assignments, `.env`/`.pem`/`.key`/`id_rsa*`/`credentials*`, >10 MB & binary warnings)
- GitHub noreply email guard with one-click repo-local configuration

### Review
- Pinned savepoint or `HEAD` baseline comparison
- Per-hunk **Keep** (algorithmic index splicing via `git hash-object` + `update-index`) and **Unkeep**
- Per-hunk and per-file **Revert** with pre-revert savepoints
- Scoped **Keep all** (`git add -A -- <review-files>`) and **Revert all**
- Persisted reviewed checkboxes that auto-clear when a file's diff changes

### History
- Built-in **Blame** view (`git blame --porcelain`) with grouped commit headers, `"Not committed yet"` lines, and click-through to Log
- **Commit Graph** across branches/tags/remotes (excluding stash internals) with merge rings, branch pills, and Load More pagination
- **Per-File History** (`git log --follow`) with rename detection and **View file at this commit**
- Live local filter + author dropdown + full-history `--grep` search
- **All Tracked Files** browser (`git ls-files`) for Blame/History on clean files

### Everyday Git
- Grouped **Status** view (Staged, Changed, Untracked) with `+N -M` counts and horizontal-scroll diff viewer
- File-level and hunk-level stage/unstage, commit, and amend (with pushed-commit warning)
- Branch switcher with stash-and-reapply dirty switch, branch creation, and safe/force delete
- Built-in **Conflict Resolver** (Keep current branch / Keep incoming / Open diff with highlighted markers / Mark resolved / Drop retained stash)

---

## Install

1. Download `Savepoint.exe` from [GitHub Releases](https://github.com/F0rS3c/Savepoint/releases).
2. Ensure **Git for Windows** (`https://git-scm.com/downloads`) is installed and on your `PATH`.
3. Run `Savepoint.exe`.
   - *SmartScreen note:* `Savepoint.exe` is currently an unsigned binary. If Windows Defender SmartScreen prompts, click **More info → Run anyway**.

---

## Build from Source

### Prerequisites
- **Go 1.23+** (`https://go.dev/dl/`)
- **Wails v2 CLI** (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)
- **Git for Windows** (`https://git-scm.com/downloads`)
- **WebView2 Runtime** (pre-installed on Windows 10/11)

### Build
```powershell
go mod tidy
wails build -platform windows/amd64
```
The compiled binary is written to `build\bin\Savepoint.exe`.

---

## Safety Model & Data Storage

- **How savepoints work:** On clean/normal indices, savepoints record `HEAD`, branch, and working/staged changes via `git stash create` + `git stash store`, plus untracked file copies in `%APPDATA%\Savepoint\snapshots\`. When unmerged entries exist, Savepoint creates a `conflict-snapshot` recording `git ls-files -u -s` stages and worktree backups in `%APPDATA%\Savepoint\conflict-backups\`.
- **Where data lives:** Local app metadata (`recents.json`, `savepoints.json`, `review.json`, snapshots) is stored in `%APPDATA%\Savepoint\`.
- **Privacy:** Nothing leaves your machine. No accounts, no cloud sync, and no telemetry.

---

## License

MIT — Copyright © 2026 F0rS3c. See [LICENSE](LICENSE).
