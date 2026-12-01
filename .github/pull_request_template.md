## What changed

## Why

## Tests

- [ ] `go vet ./...` and `GOOS=windows go vet ./...`
- [ ] `go test ./...`
- [ ] `go build ./...`
- [ ] `gofmt -l .` is empty

## Contract

- [ ] Grammar and `format: 1` files are unchanged, or the SPEC and docs are updated
- [ ] New messages are in `internal/i18n` (en and es)
- [ ] Code-repo writes go through `internal/guard`
- [ ] No network in tests; no execution of imported content
