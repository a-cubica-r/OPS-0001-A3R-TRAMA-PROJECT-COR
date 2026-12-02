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
- MCP definitions in the loom store only `${NAME}` references. `loom :push`
  refuses a literal value in `env` or `headers`, and literal credentials in a
  URL (`E_LOOM_SECRET_SUSPECT`); `knowledge :import` converts every literal it
  finds and lists the variables it created, never their values.
- Trama never runs an MCP command. The first time a local server reaches a
  machine, it shows the command and asks for trust. A local MCP process inherits
  **every** environment variable of the member, and everything it returns reaches
  the model provider; the prompt says so. A remote server runs nothing locally.
- The **agent itself** can also read the user environment. In the real
  validation, when an MCP failed, OpenCode used `psql` with the database password
  from its environment. Prefer `permission bash: ask` in the repository and a
  **read-only** database user for each MCP.
- Values with `$`, `{`, `}` or `%` have not been ruled out as failing in
  OpenCode's `{env:}` substitution; use alphanumeric passwords for the variables
  a `{env:NAME}` reference expands.
- On Windows, after creating or changing a variable, reopen the agent; in
  OpenCode 2.x, stop its background service or restart the computer.
- `tools/` is data: Trama never runs anything from it.
- The only network operations are git `clone`, `fetch`, `ls-remote` and `push`,
  and the installers' HTTPS downloads verified with SHA-256.
- Report vulnerabilities privately through GitHub Security Advisories; see
  `SECURITY.md`.
