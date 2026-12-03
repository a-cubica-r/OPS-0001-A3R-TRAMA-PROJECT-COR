# Comandos

Las banderas globales van antes del sujeto: `--help`, `--version`,
`--lang <en|es>`, `--colorfull`, `--offcolor`, `--json`.
`trama <sujeto> --help` y `trama <sujeto> :<acción> --help` muestran ayuda
detallada.

Los ejemplos indican el shell: **PowerShell** o **bash**.

## project

- `project :new <nombre>` — crea un proyecto y su loom. `--loom-remote <url>`.
  ```bash
  trama project :new --loom-remote https://github.com/x/loom demo
  ```
- `project :join <url>` — se une a un loom existente. `--from loom|repo` (loom),
  `--dir <carpeta padre>` (`.`); el proyecto se crea en
  `<padre>/<nombre del loom.json>`.
  ```powershell
  trama project :join https://github.com/x/loom --dir .
  ```
- `project :link` — re-materializa todos los agentes activos y quita archivos obsoletos de Trama. `--missing ask|fetch|abort`.
- `project :unlink` — quita todas las materializaciones y deja los agentes activos.
- `project :status` — estado offline del loom, los repos y los agentes.
- `project :doctor` — diagnóstico, versiones de agentes y hallazgos.
- `project :migrate` — aplica migraciones de formato pendientes. `--dry-run`.
- `project :builtins` — lista los comandos incluidos con Trama.
  `--disable <nombre>` / `--enable <nombre>`.

## loom

- `loom :pull` — trae el loom y re-materializa los agentes.
- `loom :push` — comitea y publica el loom. `--message <texto>`.
- `loom :relocate <url>` - cambia el origen del loom y reescribe los pointers; reanudable. `--dry-run`, `--from <url-vieja>` cuando el origin ya es la URL nueva.

## repo

- `repo :add <url>` — clona un repositorio y escribe su pointer. `--name <nombre>`.
- `repo :fetch` — clona los repositorios del manifest que faltan.
- `repo :remove <nombre>` — quita el pointer y la entrada del manifest; el clon se conserva.
- `repo :list` — lista repositorios y si tienen clon.
- `repo :check` — comprueba el pointer remoto de cada repositorio.
- `repo :relocate --name <repo> <url>` - cambia la URL de un repositorio en loom.json y el origen del clon.

## agent

- `agent :add <agente>` — activa y materializa un agente.
  `--mode repo|project`, `--repos <a,b>|all`, `--missing ask|fetch|abort`.
- `agent :remove <agente>` — desactiva y quita sus materializaciones.
- `agent :list` — agentes declarados y activos.

## skill

- `skill :add <origen>` — agrega una skill al pool.
  `--from git|path`, `--path <subcarpeta>`, `--ref <rama|tag|sha>`.
- `skill :update <id>` - refresca una skill desde su origen registrado; un sha fijado no se mueve, `--ref` lo cambia.
- `skill :list` — pool, origen, selección y agentes.
- `skill :remove <id>` — quita una skill y sus materializaciones.

## knowledge

- `knowledge :import <origen>` — importa conocimiento existente.
  `--from repo|path`, `--as knowledge|documents|tools`, `--clean ask|yes|no`,
  `--dry-run`.
- `knowledge :imports` — rutas importadas pendientes de normalizar; `--all`
  incluye las resueltas.
- `knowledge :settle <ruta>` — marca una ruta importada como resuelta; `--all`
  marca todas las pendientes.

## mcp

- `mcp :list` — servidores del equipo, repos, comando o URL, referencias,
  confianza, opt-out personal y los agentes que recibe cada uno.
- `mcp :disable <nombre>` — lo oculta en esta máquina y re-materializa.
- `mcp :enable <nombre>` — lo vuelve a mostrar; un servidor local pide
  confianza primero.

## config

- `config :lang [<código>]` — muestra o fija el idioma de la interfaz.
