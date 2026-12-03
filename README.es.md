<p><img src="docs/assets/trama-logo-3x3.svg" alt="Trama" width="120"></p>

# Trama

Trama comparte el conocimiento de tus agentes de IA (instrucciones, skills,
comandos, subagentes, documentos y herramientas) entre todos los repositorios de
un proyecto, sin ensuciar esos repositorios. El conocimiento vive en su propio
repositorio git, el **loom**; cada repo de código solo recibe un pointer.

Requiere git 2.30 o superior. Windows 10/11 y Linux.

## Instalación

PowerShell (Windows):

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash (Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

Desinstalar (PowerShell, sin cerrar la sesión):

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

Desinstalar (bash):

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

## Inicio en cinco minutos

```bash
trama project :new --loom-remote https://github.com/<org>/<loom> demo
cd demo
trama repo :add https://github.com/<org>/<repo>
trama agent :add --mode project claude
trama loom :push
```

Un compañero se une con:

```bash
trama project :join https://github.com/<org>/<loom> --dir .
trama agent :add --mode project claude
```

## Documentación

- [Primeros pasos](docs/es/getting-started.md)
- [Conceptos](docs/es/concepts.md)
- [Comandos](docs/es/commands.md)
- [Servidores MCP](docs/es/mcp.md)
- [Salida JSON](docs/es/json.md)
- [Errores y avisos](docs/es/errors.md)
- [Importar una instancia v0.0.0](docs/es/import-and-migration.md)
- [Seguridad](docs/es/security.md)

English: [README.md](README.md) and [docs/en/](docs/en/).
