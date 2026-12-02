# Importar y migrar

`knowledge :import` copia conocimiento existente de agentes al loom.

- Desde un repositorio del proyecto (solo lectura):

  ```powershell
  trama knowledge :import --from repo --clean no --dry-run api
  trama knowledge :import --from repo --clean no api
  ```

  Los archivos de agente van a `knowledge/main/context/imported/api/`; las
  skills válidas al pool. `.env`, claves, enlaces y archivos de más de 1 MiB se
  omiten con aviso. `--clean yes` quita solo copias versionadas, sin cambios y
  con el hash importado, con un commit acotado y push bajo candado. `ask`
  necesita terminal; si no la hay, conserva los archivos y avisa.

- Desde una carpeta:

  ```bash
  trama knowledge :import --from path /old/AGT/knowledge-core
  trama knowledge :import --from path --as documents /old/DOC
  trama knowledge :import --from path --as tools /old/TLS
  ```

  Una carpeta con `AGENTS.md` y `context/`, `commands/`, `agents/`, `skills/` o
  `adapters/` se trata como knowledge v0.0.0 y se mapea a `knowledge/main/`.
  Lo que no encaja se copia bajo `context/imported/<carpeta>/`.

`--dry-run` imprime el plan y no escribe. `--clean` solo aplica a repo. La guía
completa está en `loom/documents/guides/MIGRATING-FROM-V0.md` del loom.
