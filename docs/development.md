# Development

Requirements: Go (the version in [go.mod](../go.mod)) and `git`. macOS is the primary platform; Linux is supported.

```bash
go build -o cajex ./cmd/cajex                    # build the binary from a clone
go build ./...
go vet ./...
golangci-lint run ./...                          # config: .golangci.yml
go run ./tools/singleuse                         # private functions used in one place only; exceptions: tools/singleuse/exceptions.go
go test -race ./...                              # unit tests
go run ./tools/testshards -tags acceptance ./test/acceptance   # acceptance tests, six processes at a time: real daemon, in-memory SQLite, throwaway git repos
govulncheck ./...
```

CI ([.github/workflows/ci.yml](../.github/workflows/ci.yml)) runs all of the above on Linux, as parallel jobs, for every
pull request and every push to `main`. macOS, the primary platform, is not in CI: run the unit and acceptance suites on
a Mac before shipping (`.sdd/PLAYBOOK.md` step 7).

Protobuf code in `gen/` is generated with [buf](https://buf.build) from `proto/` (`go generate ./...`).

## Versions

`cajex version` (and the daemon's Health Check) reports, in order: a version stamped at build time with
`go build -ldflags "-X main.version=v1.2.3"`; else the module version Go records in the binary — the tag for
`go install github.com/CodeMachine0121/cajex/cmd/cajex@v1.2.3`, a pseudo-version such as
`v1.2.4-0.20261211080000-0123456789ab+dirty` for a build from a clone; else `dev-<commit>` (`-dirty` with uncommitted
changes); else `dev`. A release is an annotated `vX.Y.Z` tag on `main` plus a GitHub release; Go module tags are
lowercase.

## Contributing

Features are built with a spec-driven agent workflow: requirements, Gherkin acceptance criteria and architecture
live in `.sdd/<date>-<feature>/`, and the coding rules live in `.claude/rules/`. Start with [CLAUDE.md](../CLAUDE.md)
and [.sdd/PLAYBOOK.md](../.sdd/PLAYBOOK.md). How the code is laid out: [architecture.md](architecture.md).
