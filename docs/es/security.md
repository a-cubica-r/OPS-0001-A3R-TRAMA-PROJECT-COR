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
- `tools/` es dato: Trama nunca ejecuta nada de ahí.
- Las únicas operaciones de red son `clone`, `fetch`, `ls-remote` y `push` de
  git, y las descargas HTTPS de los instaladores verificadas con SHA-256.
- Reporta vulnerabilidades en privado por GitHub Security Advisories; consulta
  `SECURITY.md`.
