<!-- Title: feat: add cajex daemon skeleton with health service and acceptance harness -->

## Risk: High

- Sensitive path changed — `internal/infrastructure/uds/**` (socket permissions, single-instance lock), `cmd/cajex/daemon.go` (composition root, home folder permissions), `internal/utilities/rpcerror/**` (error exposure)
- More than 800 changed lines — 2,068 lines added outside ignore paths (`gen/`, `go.sum`, `.sdd/`)
- Dependency manifest added — `go.mod` (connect, protobuf, GORM, glebarez/sqlite, testify; buf + protoc plugins as `tool` directives; `google.golang.org/protobuf` is `v1.37.0-rc.1` because buf v1.76.0 requires it)
- Public interface added — `proto/cajex/health/v1/health.proto`
- Owners required: none found (no code-owners file)
- Warning: sensitive paths have no owner rule

## Summary

Cajex now exists as one `cajex` program. `cajex daemon` starts the Daemon in a Cajex home folder (`--home` > `CAJEX_HOME` > `~/.cajex`), created owner-only; it listens only on an owner-only Unix socket inside it, refuses to start when another Daemon holds that home (including one still stopping), reclaims the socket left by a crashed Daemon, opens its SQLite record store, answers a health check with "serving" and its version, and stops cleanly on SIGINT/SIGTERM. `tui`, `attach` and `mcp` say "not implemented yet"; `cajex version` prints the version. The branch also fixes the conventions every later feature follows (one proto package per feature, a per-feature `Register(mux, deps)`, domain error kind → Connect code mapping) and ships the black-box acceptance harness.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Command line (`cmd/cajex`) | Sub-command dispatch, daemon composition root, `registerFeatures` | +307 / −0 |
| Daemon / Cajex Home (`internal/daemon`) | `HomeDomain`: home precedence, socket / lock / database paths | +102 / −0 |
| Socket & lock (`internal/infrastructure/uds`) | flock single instance, owner-only socket, h2c serving, graceful then forced shutdown | +402 / −0 |
| Record store (`internal/infrastructure/sqlite`) | `Open(dsn)` with one connection (works with `file::memory:`) | +82 / −0 |
| Health Check (`internal/health`, `proto/cajex/health/v1`) | First feature, template for later ones | +164 / −0 |
| Error mapping (`internal/domainerror`, `internal/utilities/rpcerror`) | Shared error kinds; interceptor mapping them to Connect codes, hiding unknown errors | +227 / −0 |
| Codegen (`go.mod`, `buf*.yaml`, `generate.go`) | `go generate ./...` runs `go tool buf lint` + `generate`; output committed in `gen/` | +139 / −0 |
| Acceptance harness (`test/acceptance`) | Builds the binary, starts throwaway daemons, Connect clients over UDS, temp git repos; 23 scenarios | +644 / −0 |

## Testing

- `go test -count=1 ./...` on `f3e7103`: 77/77 tests passed (7 packages with tests)
- `go test -tags acceptance -count=1 ./test/acceptance/...` on `f3e7103`: 26/26 subtests passed (23 PRD scenarios); ac-agent also ran it 3× with `-race`, all green
- `go vet ./...` clean; `golangci-lint run`: 0 issues
- Spec conformance: 23/23 acceptance scenarios conform; 0 violations, 0 gaps, 0 mis-asserted. Judgement items flagged for the owner: test for "finish in-flight questions / store closed" is shallow, the 2 s start-up and 50 ms health targets are not pinned by a test
- Independent review: 3 rounds, reviewer Opus (implementation by Sonnet); 1 Important found (daemon released its lock and socket at the start of graceful shutdown, letting a second daemon start and then deleting its socket), 1 fixed, 0 dismissed; 0 security findings

## How to revert

No data migration and no records written by this feature; reverting the merge commit is safe. Later features depend on it, so revert only before they land.

## Where to look first

1. `internal/infrastructure/uds/listener.go:18-88` (~70 lines) — the Important fix: lock and socket must outlive `http.Server` shutdown; `Close` removes the socket only if it is still ours.
2. `cmd/cajex/daemon.go:55-92` (~40 lines) — start-up / shutdown order: lock → store → register → serve; defers close store before releasing lock.
3. `internal/utilities/rpcerror/interceptor.go` (~70 lines) — unknown errors become `internal error` without leaking details; this mapping is what every feature relies on.

## Known issues (not introduced here)

- Nit: `--home` pointing at an existing shared folder silently `chmod`s it to 0700 — `cmd/cajex/daemon.go:50`
- Nit: a second Ctrl-C during the 5 s graceful shutdown is swallowed — `cmd/cajex/daemon.go:55-56`
- Nit: extra positional arguments after `cajex daemon` are ignored rather than rejected — `cmd/cajex/daemon.go:35`
- Nit: `shutdownTimeout` is a mutable package var for tests — `internal/infrastructure/uds/server.go:12`
- Nit: if `Listen` fails after binding (chmod / lstat error) a stale socket file stays until the next start reclaims it — `internal/infrastructure/uds/listener.go:59-71`
- Forced close after the grace period does not wait for handler goroutines; matters once handlers write records
