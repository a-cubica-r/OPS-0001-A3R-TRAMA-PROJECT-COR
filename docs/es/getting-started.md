# Primeros pasos

Trama requiere git 2.30 o superior en Windows 10/11 o Linux.

## 1. Crea el repositorio del loom

Crea un repositorio **vacío** en GitHub (sin README ni licencia) y copia su URL.
El loom guarda el conocimiento compartido; cada repositorio de código solo
recibe un pointer.

## 2. Instala Trama

PowerShell:

```powershell
irm https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

bash:

```bash
curl -fsSL https://raw.githubusercontent.com/trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

## 3. Crea el proyecto

Ejecuta esto fuera de cualquier repositorio git.

PowerShell:

```powershell
trama project :new --loom-remote "<url-del-loom>" demo
Set-Location demo
```

bash:

```bash
trama project :new --loom-remote "<url-del-loom>" demo
cd demo
```

## 4. Agrega los repositorios de código

```powershell
trama repo :add "<url-del-repo>"
```

```bash
trama repo :add "<url-del-repo>"
```

## 5. Añade conocimiento compartido

Edita `loom/knowledge/main/`: `AGENTS.md`, `context/`, `commands/`, `agents/`,
`adapters/`, `mcp/` y `templates/`; el pool de skills está en `loom/skills/`. Los
comandos y subagentes canónicos se traducen para cada agente.

## 6. Activa los agentes

El modo por defecto es `repo`; el agente vive en cada repositorio:

```powershell
trama agent :add "claude"
```

```bash
trama agent :add "claude"
```

Para un solo agente a nivel de proyecto que lo ve todo:

```powershell
trama agent :add --mode project "claude"
```

## 7. Publica y únete

```powershell
trama loom :push
```

Un compañero se une con:

```powershell
trama project :join --dir "." "<url-del-loom>"
trama agent :add "claude"
```

bash:

```bash
trama project :join --dir "." "<url-del-loom>"
trama agent :add "claude"
```

`--dir` es la carpeta padre: Trama crea `<dir>/<nombre del loom.json>` e imprime
ese destino antes de clonar los repositorios.

## 8. Verifica

```powershell
trama project :status
trama repo :check
trama project :doctor
```

## Notas

- **Worktree de Claude (H-51):** una sesión Worktree solo ve archivos
  versionados, así que las materializaciones bajo `.claude/` pueden no aparecer.
  Usa una sesión normal.
- **Migrar una instancia v0.0.0:** consulta
  [import-and-migration.md](import-and-migration.md) y la guía
  `loom/documents/guides/MIGRATING-FROM-V0.md` del loom.
- Los comandos y subagentes importados empiezan en
  `loom/knowledge/main/context/imported/`; mueve los que conserves a `commands/`
  y `agents/`.
