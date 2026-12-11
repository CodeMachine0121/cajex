# Development

Requirements: Go (the version in [go.mod](../go.mod)) and `git`. macOS is the primary platform; Linux is supported.

```bash
go build -o cajex ./cmd/cajex                    # build the binary from a clone
go build ./...
go vet ./...
golangci-lint run ./...                          # config: .golangci.yml
go test -race ./...                              # unit tests
go test -tags acceptance ./test/acceptance/...   # acceptance tests: real daemon, in-memory SQLite, throwaway git repos
govulncheck ./...
```

CI ([.github/workflows/ci.yml](../.github/workflows/ci.yml)) runs all of the above on macOS and Linux for every pull
request and every push to `main`.

Protobuf code in `gen/` is generated with [buf](https://buf.build) from `proto/` (`go generate ./...`).

## Contributing

Features are built with a spec-driven agent workflow: requirements, Gherkin acceptance criteria and architecture
live in `.sdd/<date>-<feature>/`, and the coding rules live in `.claude/rules/`. Start with [CLAUDE.md](../CLAUDE.md)
and [.sdd/PLAYBOOK.md](../.sdd/PLAYBOOK.md). How the code is laid out: [architecture.md](architecture.md).
