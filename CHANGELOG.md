# Changelog

All notable changes to this project are documented here. The format is based on
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.0] - unreleased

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
