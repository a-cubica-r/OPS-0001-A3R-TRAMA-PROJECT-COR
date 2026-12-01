# Security

Trama is conservative about writes and execution.

- In a code repository it only writes `.trama-loomref.json` (with a scoped
  commit) and materialized agent files recorded in `.trama/state.json`, plus the
  marked block in `.git/info/exclude`.
- It never overwrites a tracked or unmanaged file, never deletes a local edit and
  never follows a link when removing materializations.
- Commits are scoped (`--only`), never `--no-verify`; pushes are explicit and
  never forced. The push lock only publishes commits with
  `Trama-Generated: true`.
- `knowledge :import` and `skill :add` copy only regular files, skip links and
  secret-like names, and never execute imported scripts. `W_SKILL_SCRIPTS` lists
  them for review.
- `tools/` is data: Trama never runs anything from it.
- The only network operations are git `clone`, `fetch`, `ls-remote` and `push`,
  and the installers' HTTPS downloads verified with SHA-256.
- Report vulnerabilities privately through GitHub Security Advisories; see
  `SECURITY.md`.
