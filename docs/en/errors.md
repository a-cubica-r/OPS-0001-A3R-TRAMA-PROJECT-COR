# Errors and warnings

Codes are stable and language-independent. The message is translated; the
parameters are in the JSON output and in the dictionary. Run the command with
`--json` to see `code`, `params` and `message`.

Common fixes:

- CLI usage errors exit 2: check `trama <subject> --help`.
- `E_PROJECT_NOT_FOUND`: run commands inside a project root.
- `E_MIGRATE_PENDING`: run `trama project :migrate`.
- `E_LOOM_BEHIND`: run `trama loom :pull` before pushing.
- `E_GIT_IDENTITY`: configure `user.name` and `user.email`.
- `E_IMPORT_EXISTS`: remove or rename `context/imported/<source>`.

## Codes

- `E_AGENT_ACTIVE` — see the command help and the message parameters.
- `E_AGENT_NOT_ACTIVE` — see the command help and the message parameters.
- `E_AGENT_NOT_DECLARED` — see the command help and the message parameters.
- `E_AGENT_UNKNOWN` — see the command help and the message parameters.
- `E_CLI_ARG_POSITION` — see the command help and the message parameters.
- `E_CLI_DUPLICATE_FLAG` — see the command help and the message parameters.
- `E_CLI_FLAG_CONFLICT` — see the command help and the message parameters.
- `E_CLI_INVALID_VALUE` — see the command help and the message parameters.
- `E_CLI_MISSING_ACTION` — see the command help and the message parameters.
- `E_CLI_MISSING_ARG` — see the command help and the message parameters.
- `E_CLI_MISSING_VALUE` — see the command help and the message parameters.
- `E_CLI_MULTIPLE_ACTIONS` — see the command help and the message parameters.
- `E_CLI_NOT_IMPLEMENTED` — see the command help and the message parameters.
- `E_CLI_TOO_MANY_ARGS` — see the command help and the message parameters.
- `E_CLI_UNKNOWN_ACTION` — see the command help and the message parameters.
- `E_CLI_UNKNOWN_FLAG` — see the command help and the message parameters.
- `E_CLI_UNKNOWN_SUBJECT` — see the command help and the message parameters.
- `E_CONFIG_INVALID_LANG` — see the command help and the message parameters.
- `E_CONFIG_NO_DIR` — see the command help and the message parameters.
- `E_CONFIG_UNREADABLE` — see the command help and the message parameters.
- `E_FORMAT_INVALID` — see the command help and the message parameters.
- `E_FORMAT_NEWER` — see the command help and the message parameters.
- `E_GIT_AUTH` — see the command help and the message parameters.
- `E_GIT_FAILED` — see the command help and the message parameters.
- `E_GIT_HOOK_FAILED` — see the command help and the message parameters.
- `E_GIT_IDENTITY` — see the command help and the message parameters.
- `E_GIT_MISSING` — see the command help and the message parameters.
- `E_GIT_TIMEOUT` — see the command help and the message parameters.
- `E_GIT_TOO_OLD` — see the command help and the message parameters.
- `E_GUARD_PATH` — see the command help and the message parameters.
- `E_IMPORT_EXISTS` — see the command help and the message parameters.
- `E_IMPORT_SOURCE` — see the command help and the message parameters.
- `E_IMPORT_UNKNOWN` — `knowledge :settle` names a path that is not in the import ledger (`{path}`).
- `E_LOOM_BEHIND` — see the command help and the message parameters.
- `E_LOOM_DIRTY` — see the command help and the message parameters.
- `E_LOOM_DIVERGED` — see the command help and the message parameters.
- `E_LOOM_NO_REMOTE` — see the command help and the message parameters.
- `E_LOOM_SECRET_SUSPECT` — see the command help and the message parameters.
- `E_MIGRATE_BROKEN` — see the command help and the message parameters.
- `E_MIGRATE_FAILED` — see the command help and the message parameters.
- `E_MIGRATE_MISSING` — see the command help and the message parameters.
- `E_MIGRATE_PENDING` — see the command help and the message parameters.
- `E_POINTER_FOREIGN` — see the command help and the message parameters.
- `E_POINTER_MISSING` — see the command help and the message parameters.
- `E_POINTER_NOT_OURS` — see the command help and the message parameters.
- `E_PROJECT_DIR_NOT_EMPTY` — see the command help and the message parameters.
- `E_PROJECT_INSIDE_REPO` — see the command help and the message parameters.
- `E_PROJECT_INVALID_NAME` — see the command help and the message parameters.
- `E_PROJECT_NESTED` — see the command help and the message parameters.
- `E_PROJECT_NOT_FOUND` — see the command help and the message parameters.
- `E_REPO_BUSY` — see the command help and the message parameters.
- `E_REPO_EXISTS` — see the command help and the message parameters.
- `E_REPO_FETCH_FAILED` — see the command help and the message parameters.
- `E_REPO_INVALID_NAME` — see the command help and the message parameters.
- `E_REPO_MISSING` — see the command help and the message parameters.
- `E_REPO_MISSING_CLONES` — see the command help and the message parameters.
- `E_REPO_NOT_FOUND` — see the command help and the message parameters.
- `E_SKILL_EXISTS` — see the command help and the message parameters.
- `E_SKILL_INVALID` — see the command help and the message parameters.
- `E_SKILL_MISSING` — see the command help and the message parameters.
- `E_SKILL_SOURCE` — see the command help and the message parameters.
- `E_STORE_NOT_FOUND` — see the command help and the message parameters.
- `E_STORE_READ` — see the command help and the message parameters.
- `E_STORE_WRITE` — see the command help and the message parameters.
- `E_URL_INVALID` — see the command help and the message parameters.
- `E_URL_SCHEME` — see the command help and the message parameters.
- `W_CANONICAL_INVALID` — see the command help and the message parameters.
- `W_IMPORT_CLEANUP_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_CONFLICT` — see the command help and the message parameters.
- `W_IMPORT_LEGACY_ADAPTER` — see the command help and the message parameters.
- `W_IMPORT_LINK_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_NOTHING` — see the command help and the message parameters.
- `W_IMPORT_SECRET_SKIPPED` — see the command help and the message parameters.
- `W_IMPORT_SKILL_INVALID` — see the command help and the message parameters.
- `W_IMPORT_TOO_LARGE` — see the command help and the message parameters.
- `W_LOCAL_EDIT` — see the command help and the message parameters.
- `W_MIGRATE_PENDING` — see the command help and the message parameters.
- `W_PUBLIC_REPO_PRIVATE_LOOM` — see the command help and the message parameters.
- `W_PUSH_SKIPPED` — see the command help and the message parameters.
- `W_SKILL_LINK_SKIPPED` — see the command help and the message parameters.
- `W_SKILL_LOCAL_SOURCE` — see the command help and the message parameters.
- `W_SKILL_SCRIPTS` — see the command help and the message parameters.
- `W_STRATEGY_FALLBACK` — see the command help and the message parameters.
- `W_TARGET_EXISTS` — see the command help and the message parameters.
- `W_TARGET_TRACKED` — see the command help and the message parameters.

- `E_MCP_UNKNOWN` - `mcp :enable` or `mcp :disable` names a server that does not exist.
- `W_MCP_EXE_MISSING` - (doctor) the local server command is not in `PATH`.
- `W_MCP_INVALID` - a canonical MCP definition was skipped; see `name` and `reason`.
- `W_MCP_REPO_REFERENCED` - `repo :remove` removed a repository an MCP definition still names.
- `W_MCP_UNKNOWN_REPO` - an MCP definition names a repository that is not in the manifest.
- `W_MCP_UNTRUSTED` - a local server was not materialized until the member trusts it.
- `W_MCP_VAR_MISSING` - (doctor) a referenced variable is not defined; the value is never read.
- `W_MCP_VAR_CHARS` - (doctor) a referenced variable contains `$`, braces or `%`, which OpenCode may not expand; the value is examined in memory and never printed, stored or logged.
- `W_ADAPTER_KEY_IGNORED` - an adapter settings file has a top-level key Trama does not read; it is ignored. Adapters may only set permissions.
- `W_ADAPTER_INVALID` - an adapter settings file exists but is not valid JSON; it is ignored (`{agent}`, `{path}`).
- `W_IMPORT_JSONC_INVALID` - an opencode.jsonc could not be read as JSONC; it was not imported.
- `W_RELOCATE_MISSING_CLONE` - `loom :relocate` skipped repositories without a clone; run `repo :fetch` and repeat.
