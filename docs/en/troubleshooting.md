# Troubleshooting

- **Junctions and Developer Mode**: Trama probes link support once per command.
  If links are not available it falls back to `copy` and warns
  `W_STRATEGY_FALLBACK`; Developer Mode is not required.
- **Claude desktop Worktree (H-51)**: a Worktree session only sees tracked files,
  so materializations under `.claude/` may not appear. Use a normal session or
  the repository's own copy until this is investigated.
- **Paths with spaces**: supported everywhere; generated Claude imports escape
  spaces with `\ `.
- **Git credentials**: Trama never stores credentials. Network commands inherit
  the terminal when stdin is one; otherwise git runs with
  `GIT_TERMINAL_PROMPT=0`.
- **Behind the remote**: `loom :push` answers `E_LOOM_BEHIND`; run
  `loom :pull` first.
- **Dirty loom**: `loom :pull` answers `E_LOOM_DIRTY`; commit with `loom :push`
  or discard the changes manually.
- **Agent file not updated**: a tracked or unmanaged target is never overwritten
  (`W_TARGET_TRACKED`/`W_TARGET_EXISTS`); a locally edited copy is kept
  (`W_LOCAL_EDIT`). Check `project :doctor`.
- **Command not found after install**: open a new terminal; the installer adds
  the install folder to the user PATH only when it uses the default location.

Use `trama project :doctor --json` when reporting a problem.
