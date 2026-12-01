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
- **Comando no encontrado tras instalar**: abre una terminal nueva; el instalador
  solo toca el PATH de usuario cuando usa la carpeta por defecto.

Usa `trama project :doctor --json` al reportar un problema.
