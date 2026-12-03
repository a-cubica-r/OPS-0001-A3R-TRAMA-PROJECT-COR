# Contributing

## Build and test

```bash
go build ./...
go vet ./...
go test ./...
gofmt -l .   # must be empty
```

Only the Go standard library is allowed; adding a dependency requires prior
agreement. Tests never use the network: git remotes are bare repositories in
`t.TempDir()` and `file://` is enabled only by an injected URL policy, never by
the binary.

## Rules

- No commit, tag or push is made by the agent; the maintainer does it.
- Everything written inside a code repository goes through `internal/guard`.
  Never overwrite a tracked or unmanaged file; never delete a clone or a local
  edit.
- Messages come from `internal/i18n`, never hardcoded user text.
- Never execute imported files, skill scripts or anything from `tools/`.
- Keep the grammar and the `format: 1` files stable; new behavior goes through
  tests and documentation.

## Versioning

The version follows the scope of the change, not its diff size (ADR0003):

- **vN.x.x — structural changes:** many large changes that affect several main
  topics of Trama (orchestrators, its own console, advanced git tooling,
  harness-like behavior).
- **vx.N.x — focused structural changes:** one flow or feature area, a new agent
  adapter, a new kind of skill, a single integration with the existing
  architecture.
- **vx.x.N — fixes:** bugs, tests, small file changes, a command that extends an
  existing one, small pending items not included in other batches.

File formats (`format: N`) are independent of the tool version; every format
change ships with its migration.

Before tagging, classify the change with those three questions, bump the
corresponding digit, replace the `unreleased` date in `CHANGELOG.md`, and only
then create the tag.

## Releasing

1. Replace `## [1.0.0] - unreleased` in `CHANGELOG.md` with the release date
   before creating the tag (the release workflow extracts that section).
2. Commit and push `main`, then create and push the annotated tag `v1.0.0`.
3. The workflow builds the four binaries, writes `SHA256SUMS` and creates a
   **draft** release. Review it and publish it manually.

## Pull requests

Describe the change, the tests run and any user-visible behavior. Update
`CHANGELOG.md`, the affected docs and the SPEC when the contract changes.
