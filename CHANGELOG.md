# Changelog

All notable changes to Savepoint are documented in this file.

## v1.0.0 — 2026-12-07

First public Windows release of Savepoint.

### Safety & Undo
- Automatic savepoints before destructive actions (discard, restore, dirty branch switch, mixed/hard reset, amend, branch delete, review revert)
- Conflict-safe snapshots preserving unmerged index stages (`git ls-files -u -s`) and worktree conflict files
- Session Undo Timeline displaying exact `git` commands run with safe one-click Undo (`Ctrl+Z`)
- Always-visible Command Preview bar showing the exact command for every action
- Pre-commit secret & large-file guard blocking private keys, GitHub/AWS tokens, hardcoded secret assignments, and sensitive files (`.env`, `.pem`, `.key`, `id_rsa*`, `credentials*`), plus >10 MB and binary warnings
- GitHub noreply email guard with one-click repo-local configuration

### Review & Conflict Resolution
- **Review mode** comparing the working tree against a pinned savepoint or `HEAD` baseline
- Per-hunk **Keep** and **Unkeep** with algorithmic index splicing, plus per-hunk and per-file **Revert**
- Scoped **Keep all** and **Revert all**, persisted reviewed checkboxes with automatic diff-hash invalidation, and quick `"Review changes since last savepoint"` action
- Built-in **Conflict Resolver** with Keep current branch / Keep incoming / Open diff (highlighted conflict markers) / Mark resolved / Drop retained stash

### History & Everyday Git
- Built-in **Blame** view (`git blame --porcelain`) with grouped commit headers and jump-to-commit
- **Commit Graph** across branches, tags, and remotes (excluding stash internals) with merge indicators, branch pills, Load More pagination, live filtering, and full-history search
- **Per-File History** (`git log --follow`) with rename detection and read-only **View file at this commit**
- **All Tracked Files** browser (`git ls-files`) for Blame and History on clean files
- Grouped Status view, file/hunk staging, commit & amend (with pushed-commit warning), branch switching/creation/deletion, and Savepoint rename/delete/retention management
