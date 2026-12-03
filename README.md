<p><img src="docs/assets/trama-logo-3x3.svg" alt="Trama" width="120"></p>

# Trama

Trama shares the knowledge of your AI agents (instructions, skills, commands,
subagents, documents and tools) across every repository of a project, without
polluting those repositories. The knowledge lives in its own git repository, the
**loom**; each code repository only receives a small pointer.

Requires git 2.30 or newer. Windows 10/11 and Linux.

## Install

PowerShell (Windows):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash (Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

Uninstall (PowerShell, keep the session open):

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

Uninstall (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

## Five-minute start

```bash
trama project :new --loom-remote https://github.com/<org>/<loom> demo
cd demo
trama repo :add https://github.com/<org>/<repo>
trama agent :add --mode project claude
trama loom :push
```

A teammate joins with:

```bash
trama project :join https://github.com/<org>/<loom> --dir .
trama agent :add --mode project claude
```

## Documentation

- [Getting started](docs/en/getting-started.md)
- [Concepts](docs/en/concepts.md)
- [Commands](docs/en/commands.md)
- [MCP servers](docs/en/mcp.md)
- [JSON output](docs/en/json.md)
- [Errors and warnings](docs/en/errors.md)
- [Importing an old v0.0.0 instance](docs/en/import-and-migration.md)
- [Security](docs/en/security.md)

Spanish: [README.es.md](README.es.md) and [docs/es/](docs/es/).
