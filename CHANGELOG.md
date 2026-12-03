# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.1] - 2026-12-02

Organization move, import ledger, embedded normalization command and join/relocate fixes.

### Added

- Import ledger `knowledge/main/context/imported/ledger.json` (`format: 1`):
  `knowledge :import` records every written file (path, source, from, kind,
  sha256, date, Trama version, status) and replaces an earlier entry for the same
  path. `knowledge :imports` lists pending entries (`--all` includes settled) with
  whether the file is unchanged, changed or missing; `knowledge :settle "<path>"`
  (or `--all`) marks entries settled without deleting anything.
- Embedded `cmd-trama-normalize`, materialized for every active agent with the
  normal state/hash rules. It tells the agent to normalize only ledger-pending and
  `context/imported/` material, append or create files, never rewrite unrelated
  content and never run `loom :push`.
- `project :builtins` lists the embedded commands with their version and whether
  they are disabled or overridden; `--disable`/`--enable` store a personal opt-out
  and re-materialize. A loom file with the same name wins and `project :doctor`
  reports `builtin.overridden`.
- `loom :relocate --from "<old-url>"` when the loom origin is already the new URL
  (for example after `project :join` with the new URL) while the pointers still
  have the old one.
- `project :join` announces the destination path before cloning repositories and
  returns it as `destination` in `--json`; `--dir` is documented as the parent
  folder and the project is created at `<dir>/<name from loom.json>`.
- Brand assets: the logos and generator live in `loom/documents/brand/`; the two
  SVGs are copied to `docs/assets/` and shown above both README titles.

### Changed

- Module path, installers, download bases, workflows, README, docs and context
  move to `github.com/trama-project/...` and `https://github.com/trama-project/...`.
- The embedded command uses `source: builtin` and `version` in its canonical
  frontmatter; the canonical parser accepts those scalars.

## [1.2.0] - 2026-12-02

Pending items, relocation, adapter permissions and a stable versioning convention.

### Added

- MCP `os` filter (`windows`/`linux`; omitted means every system). The filter is
  not part of the trust hash, the server is not materialized on another system
  and `mcp :list` shows the column.
- Reserved `${TRAMA_LOOM}` reference in MCP `command`/`args`, resolved to the
  absolute loom path with native separators; invalid in `env`, `headers`, `url`
  and `oauth`. The trust hash uses the unresolved text and the prompt shows the
  resolved command.
- `project :doctor` warns `W_MCP_VAR_CHARS` when a variable used by a server that
  reaches OpenCode contains `$`, `{`, `}` or `%`; the value is examined in memory
  and never printed, stored or logged, not even its length.
- `skill :update "<id>"`: refreshes a git or path skill, keeps a pinned sha,
  moves the ref with `--ref`, replaces the pool copy atomically, updates the
  manifest, warns about scripts and re-materializes.
- Adapter permissions: `knowledge/main/adapters/opencode/opencode.json`
  (`permission`, merged into the generated file) and
  `knowledge/main/adapters/claude/settings.json` (`permissions`, materialized as
  `.claude/settings.json`). Any other key is ignored with
  `W_ADAPTER_KEY_IGNORED`; `settings.local.json` is never touched.
- `opencode.jsonc` import after a dependency-free normalization of comments and
  trailing commas; invalid JSONC is skipped with `W_IMPORT_JSONC_INVALID`.
- `loom :relocate "<url>"` (with `--dry-run`): changes the loom origin and
  rewrites every repo pointer with a scoped commit and the push lock; recognizes
  the old URL, reports repos without a clone with `W_RELOCATE_MISSING_CLONE` and
  aborts on a foreign or missing pointer.
- `repo :relocate --name "<repo>" "<url>"`: updates the URL in `loom.json` and
  the clone origin without touching the working tree.
- `project :migrate --dry-run` no longer needs the network; `network_pending`
  reports that the loom will be checked against origin when applying.

### Changed

- OpenCode 2.4.3 is the tested version.
- Windows CI runs the representative subset with `go test -short ./...`; the
  Linux job runs the full suite. The `cli` tests share one copied bare fixture.
- Explicit `.gitattributes` (`*.md`/`*.go`/`*.sh` LF, `*.ps1` CRLF) in the
  repository and in the loom.

### Fixed

- `project :link` and `loom :pull` now remove recorded materializations whose
  command, subagent, skill or MCP definition no longer exists in the loom; an
  edited copy is kept with `W_LOCAL_EDIT`.
- An adapter settings file that exists but is not valid JSON is reported with
  `W_ADAPTER_INVALID` instead of being ignored silently.
- `loom :relocate` is resumable through `pendingRelocation` in
  `.trama/state.json`; a clone without a pointer receives the new one, and
  `E_POINTER_FOREIGN` is only for a pointer that is neither the old nor the new
  URL.
- `docs/es/errors.md` and `docs/en/errors.md` are valid UTF-8 without BOM; a
  test checks every file under `docs/`.

### Docs

- Updated commands, MCP, errors, JSON, troubleshooting and import/migration docs
  in English and Spanish, including the move-to-another-organization guide.
- SPEC 0.5.0 and ADR0003 (versioning convention: structural, focused structural
  and fixes; `format` numbers stay independent and always ship a migration).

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
