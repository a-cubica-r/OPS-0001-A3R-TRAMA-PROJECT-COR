# JSON output

`--json` is a global flag (before the subject). The whole command output is one
JSON object on stdout and nothing on stderr, except panics. It implies
`--offcolor`, no tables and no prompts: questions behave as if there were no
terminal. Exit codes are unchanged.

```json
{"schema":1,"ok":true,"command":"repo :list","data":[...],"warnings":[]}
```

On failure:

```json
{"schema":1,"ok":false,"command":"repo :add","error":{"code":"E_URL_INVALID","message":"..."},"warnings":[]}
```

A usage error (exit 2) is also JSON; `command` is empty when it could not be
read. `--help --json` is `E_CLI_FLAG_CONFLICT`. `--version --json` returns
`version`, `commit`, `date`, `go`, `os` and `arch`.

`data` per command (fields in `snake_case`; paths use `/`):

| Command | `data` |
|---|---|
| `project :new` | `root`, `loom`, `remote_configured` |
| `project :join` | `root`, `destination`, `loom`, `repos[]` (`name`, `path`, `cloned`, `error`) |
| `project :link` / `:unlink` | `agents`, `entries` |
| `project :status` | `branch`, `dirty`, `repos[]`, `agents[]` |
| `project :doctor` | `link_dir`, `link_file`, `versions[]`, `builtins[]`, `findings[]` |
| `project :builtins` | array of `name`, `version`, `description`, `disabled`, `overridden` |
| `project :builtins --disable/--enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `project :migrate` | `backup`, `files[]`, `migrated`, `up_to_date`, `agents`, `entries`, `network_pending` |
| `repo :add` / `:remove` | repository fields (`name`, `path`, `branch`, `adopted`, `clone_kept`, `pointer_removed`) |
| `repo :fetch` | array of `name`, `path`, `cloned`, `error` |
| `repo :list` | array of `name`, `url`, `branch`, `clone` |
| `repo :check` | `ok`, `repos[]` with `state` and `loom` |
| `repo :relocate` | `name`, `old_url`, `new_url`, `clone`, `changed` |
| `agent :add` / `:remove` / `:list` | agent fields (`name`, `mode`, `repos`, `declared`, `active`) |
| `skill :add` | `agents`, `entries` |
| `skill :update` | `id`, `source`, `old_commit`, `new_commit`, `ref`, `changed`, `pinned`, `up_to_date`, `agents`, `entries` |
| `skill :list` | array of `id`, `source`, `ref`, `selected`, `agents` |
| `skill :remove` | `skill` |
| `loom :push` | `changes`, `subject`, `branch`, `remote`, `committed`, `pushed`, `up_to_date` |
| `loom :pull` | `branch`, `updated`, `up_to_date`, `agents`, `entries`, `new_repos`, `removed_repos` |
| `loom :relocate` | `url`, `from`, `repos[]`, `missing[]`, `changed`, `dry_run` |
| `knowledge :import` | `source`, counts, `mcp[]`, `mcp_vars[]`, `cleanup`, `committed`, `dry_run`, `plan[]` |
| `knowledge :imports` | array of `path`, `kind`, `source`, `imported_at`, `status`, `file` |
| `knowledge :settle` | `path`, `all`, `settled` |
| `mcp :list` | array of `name`, `type`, `os[]`, `repos[]`, `target`, `references[]`, `trusted`, `disabled`, `agents[]` |
| `mcp :disable` / `:enable` | `name`, `disabled`, `enabled`, `agents`, `entries` |
| `config :lang` | `lang`, `origin`, `saved` |

Warnings always have `code`, `params` and a translated `message`. The schema
number is 1 and will only change with a new major version.
