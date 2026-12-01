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

## Releasing

1. Replace `## [1.0.0] - unreleased` in `CHANGELOG.md` with the release date
   before creating the tag (the release workflow extracts that section).
2. Commit and push `main`, then create and push the annotated tag `v1.0.0`.
3. The workflow builds the four binaries, writes `SHA256SUMS` and creates a
   **draft** release. Review it and publish it manually.

## Pull requests

Describe the change, the tests run and any user-visible behavior. Update
`CHANGELOG.md`, the affected docs and the SPEC when the contract changes.
