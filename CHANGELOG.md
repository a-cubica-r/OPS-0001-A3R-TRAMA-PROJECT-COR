# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.1.0] - 2026-12-02

MCP servers: the team defines them once in the loom and every agent receives
them, without secrets in the loom and without Trama ever running a server.

### Added

- Canonical MCP definition `knowledge/main/mcp/<name>.json` (`local` and
  `remote`), strict validation, `${NAME}` references only in `env`, `headers`
  and URL credentials, and `W_MCP_INVALID`/`W_MCP_UNKNOWN_REPO`.
- Translation to Claude `.mcp.json` (with the Windows `cmd /c` wrapper for
  `.cmd`/`.bat` commands) and to the generated OpenCode `opencode.json`
  (`{env:NAME}`, V2 `mcp.servers`, V1 only for a detected 1.x). V2 writes
  `disabled` and `oauth.client_id`/`client_secret`; V1 writes `enabled` and keeps
  the original oauth names.
- Per-repo selection, personal `mcp :list`/`:disable`/`:enable`, and trust for
  local servers stored by hash of `type + command + args` in `.trama/state.json`;
  the prompt states that a local MCP inherits the whole user environment.
- `knowledge :import` converts `.mcp.json` and the `mcp` section of
  `opencode.json` into canonical files, turns every literal into
  `${<SERVER>_<KEY>}`, lists the variables created and never copies the raw
  files.
- `loom :push` rejects literal MCP secrets; `project :doctor` reports missing
  variables (presence only) and executables; `repo :remove` warns when a
  definition still names the removed repo.
- `loom :push` shows the change list before committing and pushing and hides
  git's `create mode` summary.

### Fixed

- MCP `claude`/`opencode` overrides are restricted to `timeout` (and `enabled`/
  `disabled`/`oauth` for OpenCode); `oauth` text values must be `${NAME}`
  references except `scope`. Trust hashes and the push secret check include the
  overrides.
- The Windows `project :doctor` reminder now says to reopen the agent after
  creating or changing a variable and, in OpenCode 2.x, to stop its background
  service or restart the computer.

### Changed

- New English and Spanish `mcp.md`, and updated commands, JSON, errors, security
  and troubleshooting documentation, including the OpenCode service, the agent
  reading the environment, `permission bash: ask`, read-only database users and
  alphanumeric passwords for `{env:}`.

## [1.0.1] - 2026-12-01

Fixes from the first real migration of Trama itself.

### Fixed

- Canonical commands and subagents without an explicit `name` use the file name
  (without `.md`) as the name, if it is a safe segment.
- `README.md` inside `commands/` or `agents/` (and their adapter overrides) is
  ignored without warnings.
- Canonical agent maps accept one nested block such as `permission`, so OpenCode
  subagents keep `mode` and `permission` inside `opencode:`.
- Installers warn when another `trama` is earlier in `PATH`, with its path, and
  never delete it.
- `install.ps1` downloads from a local test folder with `Copy-Item` (PowerShell 7
  rejects local paths in `Invoke-WebRequest`), and exits 1 only when run as a
  file, not through `irm | iex`.

### Changed

- `getting-started.md` (en/es) explains creating an empty loom repository,
  labels every shell, places modifiers before the argument, uses the default
  `repo` agent mode and links the v0.0.0 migration.

## [1.0.0] - 2026-11-30

First stable release. Grammar and the `format: 1` files are fixed as the
compatible baseline for future 1.x releases.

### Added

- Project management: `project :new`, `:join`, `:link`, `:unlink`, `:status`,
  `:doctor` and `:migrate` with backup, restore and `--dry-run`.
- Repositories: `repo :add`, `:fetch`, `:remove`, `:list` and `:check`; scoped
  pointer commits, push lock and tree integrity rules.
- Agents: Claude Code and OpenCode drivers, repo/project modes, reference, link
  and copy strategies, `agent :add/:remove/:list`.
- Loom synchronization: `loom :pull` and `:push` with secret checks, remote
  format validation, fast-forward only and re-materialization.
- Skills: `skill :add/:list/:remove` from git (`--path`, `--ref`) or a local
  path, with safe copying and script warnings.
- Canonical commands and subagents translated per driver, with overrides and
  invalid-file warnings.
- Import: `knowledge :import --from repo|path`, `--as documents|tools`,
  `--clean ask|yes|no`, `--dry-run`, safe copy and scoped cleanup.
- Global `--json` output with a stable schema, per-command `data`, warnings and
  errors on stdout; non-interactive by default.
- Complete help per subject and action in English and Spanish.
- Installers for Windows (PowerShell) and Linux (sh) with SHA-256 verification,
  user-local installation and uninstall; draft release workflow and installer
  CI.
- English and Spanish user documentation, migration guide from v0.0.0, MIT
  license and community files.

### Security

- Trama never executes imported files or skills.
- Secrets, links and files over 1 MiB are never imported.
- Code repositories only receive pointers and recorded materializations; no
  force pushes, no `--no-verify`, no recursive deletion of user data.
