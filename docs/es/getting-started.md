# Primeros pasos

Instala con el comando de una línea del README y crea el proyecto fuera de
cualquier repositorio git:

```powershell
irm https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

```bash
curl -fsSL https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

Para desinstalar en Windows sin cerrar la sesión:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

En Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

1. Crea el proyecto fuera de cualquier repositorio git:

   ```bash
   trama project :new --loom-remote https://github.com/<org>/<loom> demo
   cd demo
   ```

2. Agrega los repositorios de código por URL:

   ```powershell
   trama repo :add https://github.com/<org>/<repo>
   ```

3. Añade conocimiento compartido en `loom/knowledge/main/`: `AGENTS.md`,
   `context/`, `commands/`, `agents/`, `skills/` y `adapters/`.

4. Activa los agentes:

   ```bash
   trama agent :add --mode project claude
   trama agent :add --mode project opencode
   ```

5. Publica el loom:

   ```bash
   trama loom :push
   ```

6. Un compañero se une desde la URL del loom:

   ```bash
   trama project :join https://github.com/<org>/<loom> --dir .
   trama agent :add --mode project claude
   ```

7. Verifica con `trama project :status` y `trama repo :check`.

Los comandos y subagentes importados empiezan en
`loom/knowledge/main/context/imported/`; mueve los que quieras conservar a
`commands/` y `agents/` para que cada agente reciba la versión traducida.
