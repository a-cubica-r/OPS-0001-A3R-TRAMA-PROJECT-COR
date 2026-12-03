# Getting started

Trama requires git 2.30 or newer on Windows 10/11 or Linux.

## 1. Create the loom repository

Create an **empty** repository on GitHub (no README, no license) and copy its
URL. The loom holds the shared knowledge; each code repository only gets a
pointer.

## 2. Install Trama

PowerShell:

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash:

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

## 3. Create the project

Run this outside any git repository.

PowerShell:

```powershell
trama project :new --loom-remote "<loom-url>" demo
Set-Location demo
```

bash:

```bash
trama project :new --loom-remote "<loom-url>" demo
cd demo
```

## 4. Add the code repositories

```powershell
trama repo :add "<repo-url>"
```

```bash
trama repo :add "<repo-url>"
```

## 5. Add shared knowledge

Edit `loom/knowledge/main/`: `AGENTS.md`, `context/`, `commands/`, `agents/`,
`adapters/`, `mcp/` and `templates/`; the skill pool is `loom/skills/`. Canonical
commands and subagents are translated for each agent.

## 6. Activate the agents

The default mode is `repo`; the agent lives in each repository:

```powershell
trama agent :add "claude"
```

```bash
trama agent :add "claude"
```

For a single project-level agent that sees everything:

```powershell
trama agent :add --mode project "claude"
```

## 7. Publish and join

```powershell
trama loom :push
```

A teammate joins with:

```powershell
trama project :join --dir "." "<loom-url>"
trama agent :add "claude"
```

bash:

```bash
trama project :join --dir "." "<loom-url>"
trama agent :add "claude"
```

`--dir` is the parent folder: Trama creates `<dir>/<name from loom.json>` and
prints that destination before cloning the repositories.

## 8. Verify

```powershell
trama project :status
trama repo :check
trama project :doctor
```

## Notes

- **Claude Worktree (H-51):** a Worktree session only sees tracked files, so
  Trama materializations under `.claude/` may not appear. Use a normal session.
- **Migrating a v0.0.0 instance:** see
  [import-and-migration.md](import-and-migration.md) and the guide
  `loom/documents/guides/MIGRATING-FROM-V0.md` in the loom.
- Imported commands and subagents start under
  `loom/knowledge/main/context/imported/`; move the ones you keep into
  `commands/` and `agents/`.
