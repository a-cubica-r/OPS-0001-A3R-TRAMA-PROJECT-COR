# Getting started

Install with the one-line command from the README, then create the project
outside any git repository:

```powershell
irm https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1 | iex
```

```bash
curl -fsSL https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh
```

To uninstall on Windows without closing the session:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.ps1))) -Uninstall
```

On Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/a-cubica-r/OPS-0001-A3R-TRAMA-PROJECT-COR/main/install.sh | sh -s -- --uninstall
```

1. Create the project outside any git repository:

   ```bash
   trama project :new --loom-remote https://github.com/<org>/<loom> demo
   cd demo
   ```

2. Add the code repositories by URL:

   ```powershell
   trama repo :add https://github.com/<org>/<repo>
   ```

3. Add shared knowledge to `loom/knowledge/main/`: `AGENTS.md`, `context/`,
   `commands/`, `agents/`, `skills/` and `adapters/`.

4. Activate the agents:

   ```bash
   trama agent :add --mode project claude
   trama agent :add --mode project opencode
   ```

5. Publish the loom:

   ```bash
   trama loom :push
   ```

6. A teammate joins from the loom URL:

   ```bash
   trama project :join https://github.com/<org>/<loom> --dir .
   trama agent :add --mode project claude
   ```

7. Verify with `trama project :status` and `trama repo :check`.

Imported commands and subagents start under
`loom/knowledge/main/context/imported/`; move the ones you want to keep into
`commands/` and `agents/` so every agent receives the translated version.
