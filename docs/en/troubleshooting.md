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
- **MCP variable missing**: `project :doctor` lists `W_MCP_VAR_MISSING` without
  reading the value. On Windows, after creating or changing a user variable,
  reopen the agent; in OpenCode 2.x, stop its background service or restart the
  computer (in the real validation, OpenCode did not see the variable until the
  machine was restarted).
- **Special characters in a variable**: values containing `$`, `{`, `}` or `%`
  have not been ruled out as failing in OpenCode's `{env:}` substitution. Use
  alphanumeric passwords for the variables a `{env:NAME}` reference expands.
  `project :doctor` reports `W_MCP_VAR_CHARS` for servers that reach OpenCode;
  the value is examined in memory and never printed, stored or logged.
- **MCP `os` filter**: a definition with `os` that does not include this system
  is not materialized (it is not an error); `mcp :list` shows the column.
- **`${TRAMA_LOOM}`**: it is only valid in `command` and `args`; in `env`,
  `headers` or `url` the definition is invalid (`W_MCP_INVALID`).
- **Adapter permissions**: only `permission` in
  `knowledge/main/adapters/opencode/opencode.json` and `permissions` in
  `knowledge/main/adapters/claude/settings.json` are read; any other key is
  ignored with `W_ADAPTER_KEY_IGNORED`. An invalid adapter JSON is ignored with
  `W_ADAPTER_INVALID` and never merged.
- **JSONC import**: `opencode.jsonc` is normalized before import; an invalid one
  is skipped with `W_IMPORT_JSONC_INVALID` and not copied.
- **Relocation**: `loom :relocate` rewrites the pointers of repos that point to
  the old URL and creates a missing one like `repo :add`; it answers
  `E_POINTER_FOREIGN` only for a pointer that is neither the old nor the new URL.
  Repos without a clone are reported with `W_RELOCATE_MISSING_CLONE`; run
  `repo :fetch` and repeat. `E_REPO_BUSY` means the repo is in the middle of an
  operation. `--dry-run` writes nothing. If the origin is already the new URL but
  the pointers still have the old one (for example after `project :join` with the
  new URL), pass `--from "<old-url>"`. If the command is interrupted, run it again
  with the same new URL: the pending mark in `.trama/state.json` resumes it.
  After either relocate command, publish the loom with `loom :push`.
- **Imported knowledge and `/cmd-trama-normalize`**: `knowledge :imports` lists
  the pending ledger entries; `knowledge :settle` marks them settled. The builtin
  command only works on those entries and on `context/imported/`. If it is
  missing, check `project :builtins` (it may be disabled on this machine or
  overridden by a loom file).
- **The agent can read the environment**: when an MCP failed, OpenCode used
  `psql` with the database password from its own environment. Prefer
  `permission bash: ask` and a read-only database user per MCP.
- **`npx` MCP does not start on Windows**: the Claude driver wraps commands that
  resolve to `.cmd`/`.bat` as `cmd /c`; the OpenCode driver does not (2.4.x
  launches `npx` directly). The canonical file never contains the wrapper.
- **Remote MCP headers**: variable expansion in `headers` of a remote server is
  not verified in the desktop app (P-15); prefer `env` for local servers and
  check the agent's own logs.
- **Command not found after install**: open a new terminal; the installer adds
  the install folder to the user PATH only when it uses the default location.

Use `trama project :doctor --json` when reporting a problem.
