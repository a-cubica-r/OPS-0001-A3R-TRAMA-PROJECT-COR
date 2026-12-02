# Seguridad

Trama es conservadora con las escrituras y la ejecución.

- En un repositorio de código solo escribe `.trama-loomref.json` (con commit
  acotado) y los archivos de agente materializados registrados en
  `.trama/state.json`, más el bloque marcado en `.git/info/exclude`.
- Nunca sobrescribe un archivo versionado o ajeno, nunca borra una edición local
  y nunca sigue un enlace al quitar materializaciones.
- Los commits son acotados (`--only`), nunca `--no-verify`; los push son
  explícitos y nunca forzados. El candado solo publica commits con
  `Trama-Generated: true`.
- `knowledge :import` y `skill :add` copian solo archivos regulares, omiten
  enlaces y nombres de secretos, y nunca ejecutan scripts importados.
  `W_SKILL_SCRIPTS` los lista para revisión.
- Las definiciones MCP del loom guardan solo referencias `${NOMBRE}`.
  `loom :push` rechaza un valor literal en `env` o `headers`, y credenciales
  literales en una URL (`E_LOOM_SECRET_SUSPECT`); `knowledge :import` convierte
  todo literal que encuentra y lista las variables creadas, nunca sus valores.
- Trama nunca ejecuta un comando MCP. La primera vez que un servidor local llega
  a una máquina, muestra el comando y pide confianza. Un MCP local hereda
  **todas** las variables de entorno del miembro, y todo lo que devuelve llega al
  proveedor del modelo; la pregunta lo dice. Un servidor remoto no ejecuta nada
  localmente.
- El **propio agente** también puede leer el entorno del usuario. En la
  validación real, cuando un MCP falló, OpenCode usó `psql` con la contraseña de
  la base tomada de su entorno. Prefiere `permission bash: ask` en el repositorio
  y un usuario de base de datos de **solo lectura** para cada MCP.
- No se ha descartado que los valores con `$`, `{`, `}` o `%` fallen en la
  sustitución `{env:}` de OpenCode; usa contraseñas alfanuméricas en las
  variables que expande `{env:NOMBRE}`.
- En Windows, tras crear o cambiar una variable, reabre el agente; en OpenCode
  2.x, detén su servicio en segundo plano o reinicia el equipo.
- `tools/` es dato: Trama nunca ejecuta nada de ahí.
- Las únicas operaciones de red son `clone`, `fetch`, `ls-remote` y `push` de
  git, y las descargas HTTPS de los instaladores verificadas con SHA-256.
- Reporta vulnerabilidades en privado por GitHub Security Advisories; consulta
  `SECURITY.md`.
