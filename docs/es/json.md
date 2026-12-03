# Salida JSON

`--json` es una bandera global (antes del sujeto). Toda la salida del comando es
un único objeto JSON en stdout y stderr queda vacío, salvo pánicos. Implica
`--offcolor`, sin tablas ni spinner y sin interacción: las preguntas se comportan
como si no hubiera terminal. Los códigos de salida no cambian.

```json
{"schema":1,"ok":true,"command":"repo :list","data":[...],"warnings":[]}
```

Si falla:

```json
{"schema":1,"ok":false,"command":"repo :add","error":{"code":"E_URL_INVALID","message":"..."},"warnings":[]}
```

Un error de uso (código 2) también es JSON; `command` queda vacío si no se pudo
leer. `--help --json` es `E_CLI_FLAG_CONFLICT`. `--version --json` devuelve
`version`, `commit`, `date`, `go`, `os` y `arch`.

`data` por orden (campos en `snake_case`; rutas con `/`):

| Orden | `data` |
|---|---|
| `project :new` | `root`, `loom`, `remote_configured` |
| `project :join` | `root`, `destination`, `loom`, `repos[]` (`name`, `path`, `cloned`, `error`) |
| `project :link` / `:unlink` | `agents`, `entries` |
| `project :status` | `branch`, `dirty`, `repos[]`, `agents[]` |
| `project :doctor` | `link_dir`, `link_file`, `versions[]`, `builtins[]`, `findings[]` |
| `project :builtins` | array de `name`, `version`, `description`, `disabled`, `overridden` |
| `project :builtins --disable/--enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `project :migrate` | `backup`, `files[]`, `migrated`, `up_to_date`, `agents`, `entries`, `network_pending` |
| `repo :add` / `:remove` | campos del repo (`name`, `path`, `branch`, `adopted`, `clone_kept`, `pointer_removed`) |
| `repo :fetch` | array de `name`, `path`, `cloned`, `error` |
| `repo :list` | array de `name`, `url`, `branch`, `clone` |
| `repo :check` | `ok`, `repos[]` con `state` y `loom` |
| `repo :relocate` | `name`, `old_url`, `new_url`, `clone`, `changed` |
| `agent :add` / `:remove` / `:list` | campos del agente (`name`, `mode`, `repos`, `declared`, `active`) |
| `skill :add` | `agents`, `entries` |
| `skill :update` | `id`, `source`, `old_commit`, `new_commit`, `ref`, `changed`, `pinned`, `up_to_date`, `agents`, `entries` |
| `skill :list` | array de `id`, `source`, `ref`, `selected`, `agents` |
| `skill :remove` | `skill` |
| `loom :push` | `changes`, `subject`, `branch`, `remote`, `committed`, `pushed`, `up_to_date` |
| `loom :pull` | `branch`, `updated`, `up_to_date`, `agents`, `entries`, `new_repos`, `removed_repos` |
| `loom :relocate` | `url`, `from`, `repos[]`, `missing[]`, `changed`, `dry_run` |
| `knowledge :import` | `source`, contadores, `mcp[]`, `mcp_vars[]`, `cleanup`, `committed`, `dry_run`, `plan[]` |
| `knowledge :imports` | array de `path`, `kind`, `source`, `imported_at`, `status`, `file` |
| `knowledge :settle` | `path`, `all`, `settled` |
| `mcp :list` | array de `name`, `type`, `os[]`, `repos[]`, `target`, `references[]`, `trusted`, `disabled`, `agents[]` |
| `mcp :disable` / `:enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `config :lang` | `lang`, `origin`, `saved` |

Los avisos siempre tienen `code`, `params` y `message` traducido. El número de
esquema es 1 y solo cambiará con una versión mayor.
