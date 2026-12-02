# Commands

Global flags go before the subject: `--help`, `--version`, `--lang <en|es>`,
`--colorfull`, `--offcolor`, `--json`. `trama <subject> --help` and
`trama <subject> :<action> --help` show detailed help.

Examples label the shell: **PowerShell** or **bash**.

## project

- `project :new <name>` — create a project and its loom. `--loom-remote <url>`.
  ```bash
  trama project :new --loom-remote https://github.com/x/loom demo
  ```
- `project :join <url>` — join an existing loom. `--from loom|repo` (loom),
  `--dir <folder>` (`.`).
  ```powershell
  trama project :join https://github.com/x/loom --dir .
  ```
- `project :link` — re-materialize every active agent. `--missing ask|fetch|abort`.
- `project :unlink` — remove every materialization and keep the agents active.
- `project :status` — offline status of the loom, repos and agents.
- `project :doctor` — diagnostics, agent versions and findings.
- `project :migrate` — apply pending format migrations. `--dry-run`.

## loom

- `loom :pull` — fast-forward the loom and re-materialize the agents.
- `loom :push` — commit and publish the loom. `--message <text>`.

## repo

- `repo :add <url>` — clone a repository and write its pointer. `--name <name>`.
- `repo :fetch` — clone the manifest repositories that are missing.
- `repo :remove <name>` — remove the pointer and the manifest entry; the clone is kept.
- `repo :list` — list repositories and their clone state.
- `repo :check` — check each repository's remote pointer.

## agent

- `agent :add <agent>` — activate and materialize an agent.
  `--mode repo|project`, `--repos <a,b>|all`, `--missing ask|fetch|abort`.
- `agent :remove <agent>` — deactivate and remove its materializations.
- `agent :list` — declared and active agents.

## skill

- `skill :add <origin>` — add a skill to the pool.
  `--from git|path`, `--path <subfolder>`, `--ref <branch|tag|sha>`.
- `skill :list` — pool, origin, selection and agents.
- `skill :remove <id>` — remove a skill and its materializations.

## knowledge

- `knowledge :import <source>` — import existing agent knowledge.
  `--from repo|path`, `--as knowledge|documents|tools`, `--clean ask|yes|no`,
  `--dry-run`.

## mcp

- `mcp :list` — team servers, repos, command or URL, references, trust,
  personal opt-out and the agents that receive each one.
- `mcp :disable <name>` — hide a server on this machine and re-materialize.
- `mcp :enable <name>` — show it again; a local server asks for trust first.

## config

- `config :lang [<code>]` — show or set the interface language.
