# Solución de problemas

- **Junctions y Modo para desarrolladores**: Trama prueba el soporte de enlaces
  una vez por comando. Si no está disponible usa `copy` y avisa
  `W_STRATEGY_FALLBACK`; no hace falta Modo para desarrolladores.
- **Worktree de Claude (H-51)**: una sesión Worktree solo ve archivos
  versionados, así que las materializaciones bajo `.claude/` pueden no aparecer.
  Usa una sesión normal o la copia propia del repo mientras se investiga.
- **Rutas con espacios**: soportadas; los imports de Claude escapan los espacios
  con `\ `.
- **Credenciales de git**: Trama nunca las guarda. Los comandos de red heredan la
  terminal cuando stdin es una terminal; si no, git usa
  `GIT_TERMINAL_PROMPT=0`.
- **Remoto adelantado**: `loom :push` responde `E_LOOM_BEHIND`; ejecuta
  `loom :pull` antes.
- **Loom sucio**: `loom :pull` responde `E_LOOM_DIRTY`; comitea con
  `loom :push` o descarta los cambios a mano.
- **Archivo de agente sin actualizar**: nunca se sobrescribe un destino
  versionado o ajeno (`W_TARGET_TRACKED`/`W_TARGET_EXISTS`); una copia editada
  se conserva (`W_LOCAL_EDIT`). Revisa `project :doctor`.
- **Falta una variable de un MCP**: `project :doctor` lista `W_MCP_VAR_MISSING`
  sin leer el valor. En Windows, tras crear o cambiar una variable de usuario,
  reabre el agente; en OpenCode 2.x, detén su servicio en segundo plano o reinicia
  el equipo (en la validación real, OpenCode no vio la variable hasta reiniciar).
- **Caracteres especiales en una variable**: no se ha descartado que los valores
  con `$`, `{`, `}` o `%` fallen en la sustitución `{env:}` de OpenCode. Usa
  contraseñas alfanuméricas en las variables que expande `{env:NOMBRE}`.
  `project :doctor` avisa `W_MCP_VAR_CHARS` para los servidores que llegan a
  OpenCode; el valor solo se examina en memoria y nunca se imprime, guarda ni
  registra.
- **Filtro `os` de un MCP**: una definición cuyo `os` no incluye este sistema no
  se materializa (no es un error); `mcp :list` muestra la columna.
- **`${TRAMA_LOOM}`**: solo vale en `command` y `args`; en `env`, `headers` o
  `url` la definición es inválida (`W_MCP_INVALID`).
- **Permisos de adaptadores**: solo se leen `permission` en
  `knowledge/main/adapters/opencode/opencode.json` y `permissions` en
  `knowledge/main/adapters/claude/settings.json`; cualquier otra clave se ignora
  con `W_ADAPTER_KEY_IGNORED`. Un JSON de adaptador inválido se ignora con
  `W_ADAPTER_INVALID` y nunca se fusiona.
- **Importación de JSONC**: `opencode.jsonc` se normaliza antes de importar; uno
  inválido se omite con `W_IMPORT_JSONC_INVALID` y no se copia.
- **Reubicación**: `loom :relocate` reescribe los pointers de los repos que
  apuntan a la URL vieja y crea el que falta igual que `repo :add`; responde
  `E_POINTER_FOREIGN` solo para un pointer que no es ni la URL vieja ni la nueva.
  Los repos sin clon se reportan con `W_RELOCATE_MISSING_CLONE`; ejecuta
  `repo :fetch` y repite. `E_REPO_BUSY` significa que el repo está en medio de una
  operación. `--dry-run` no escribe nada. Si el origin ya es la URL nueva pero los
  pointers siguen con la vieja (por ejemplo tras `project :join` con la URL
  nueva), pasa `--from "<url-vieja>"`. Si el comando se interrumpe, ejecútalo otra
  vez con la misma URL nueva: la marca pendiente de `.trama/state.json` lo
  reanuda. Tras cualquiera de los dos comandos de reubicación, publica el loom con
  `loom :push`.
- **Conocimiento importado y `/cmd-trama-normalize`**: `knowledge :imports` lista
  las entradas pendientes del registro; `knowledge :settle` las marca resueltas.
  El comando incluido solo trabaja sobre esas entradas y sobre
  `context/imported/`. Si falta, revisa `project :builtins` (puede estar
  desactivado en esta máquina o reemplazado por un archivo del loom).
- **El agente puede leer el entorno**: cuando un MCP falló, OpenCode usó `psql`
  con la contraseña de la base tomada de su propio entorno. Prefiere
  `permission bash: ask` y un usuario de base de datos de solo lectura por MCP.
- **Un MCP con `npx` no arranca en Windows**: el driver de Claude envuelve como
  `cmd /c` los comandos que resuelven a `.cmd`/`.bat`; el de OpenCode no (2.4.x
  lanza `npx` directo). El archivo canónico nunca lleva el envoltorio.
- **Headers de un MCP remoto**: la expansión de variables en `headers` de un
  servidor remoto no está verificada en la app de escritorio (P-15); prefiere
  `env` para servidores locales y revisa los logs del agente.
- **Comando no encontrado tras instalar**: abre una terminal nueva; el instalador
  solo toca el PATH de usuario cuando usa la carpeta por defecto.

Usa `trama project :doctor --json` al reportar un problema.
