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
