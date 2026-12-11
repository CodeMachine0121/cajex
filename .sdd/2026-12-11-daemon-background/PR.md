<!-- Title: feat(daemon): run the daemon in the background with daemon start and stop -->

## Risk: High

- Sensitive path changed — `cmd/cajex/daemon.go` (composition root, Daemon process group, new Developer-only service wiring), `internal/infrastructure/process/**` (new detached-process proxy)
- More than 800 changed lines — 2,289 added / 560 removed outside `gen/`, `go.sum` and `.sdd/`
- Public interface (proto) — new `cajex.daemon.v1.DaemonService.StopDaemon`; additive `process_id = 3` on `HealthService.Check`
- Owners required: none found (no code-owners file in the repository)
- Warning: Sensitive paths have no owner rule, so the platform will not force a human reviewer

## Summary

The Developer no longer keeps a terminal open for the Daemon. `cajex daemon start [flags]` starts it detached (its own
session, standard input from `/dev/null`, output appended to the owner-only `<home>/daemon.log`, rotated to
`daemon.log.1` at 10 MiB) and returns once it answers a Health Check; a running Daemon is reported, never doubled, and a
Daemon that fails to come up is reported with its own error. `cajex tui` starts the Daemon the same way when none
answers, and leaving the TUI leaves it running. `cajex daemon stop` stops it with the same graceful sequence as before
(agents and Terminals, then serving, then the store) through a Developer-only RPC that agents are refused. The
foreground `cajex daemon [flags]` and its Supervisor are gone.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Daemon (`internal/daemon`) | Daemon Stop service (use case + delivery), Daemon Control use case (start / stop with limits), Daemon Log paths | +638 / −0 |
| Health (`internal/health`, proto) | Health Check answer carries the Daemon's process id | +18 / −10 |
| Infrastructure | `daemonclient.DaemonControlProxy` (Health + StopDaemon over the socket), `process.DetachedProcessProxy` (setsid spawn, log, reaping) | +452 / −1 |
| CLI (`cmd/cajex`) | `daemon start\|stop` (+ hidden `serve`), TUI auto-start, Supervisor removed, Developer-only registration test | +387 / −266 |
| Proto + generated code | `cajex.daemon.v1` service; health field | +313 / −5 |
| Acceptance (`test/acceptance`) | Harness drives `daemon start` / `daemon stop`; 22 new scenarios; Supervisor scenarios replaced | +753 / −274 |
| Docs | README, tech-stack (correction 10), progress, UL-MAP (Daemon Start / Stop / Log), PLAYBOOK, CLAUDE.md, REVIEW.md | small |

## Testing

- `go build ./... && go vet ./...` on `8c523f0`: clean
- `go test ./...` on `8c523f0`: 34/34 packages ok
- `golangci-lint run` on `8c523f0`: 0 issues
- `go test -tags acceptance ./test/acceptance/...` on `8c523f0` (code at `dcd8aaa`): whole suite ok, 22/22 new scenarios pass (`AC-REPORT.md`); re-run after the rebase before shipping
- Spec conformance: 24/24 clauses conform, 0 violations, 0 gaps (`CONTRACT.md`)
- Independent review: 2 rounds, reviewer on Sonnet (author on Opus); 0 Important; Nits N-1 (concurrent start mis-reported as started) and N-2 (unsanitized log text on the terminal) fixed and verified (`REVIEW-REPORT.md`)

## How to revert

No schema or data change. Revert the branch's commits (they land on `main` by fast-forward); the old foreground
`cajex daemon [flags]` comes back. A Daemon started in the background by this version is stopped with
`cajex daemon stop` (or `kill <pid>`, which is still a graceful stop) before switching binaries.

## Where to look first

1. `internal/daemon/control_usecase.go:30-104` (~75 lines) — start/stop decisions: pid comparison against the child, early exit, terminate-then-kill at the limit, stop polling until the process is gone.
2. `internal/infrastructure/process/detached_process_proxy.go:20-113` (~95 lines) — `Setsid`, stdin `/dev/null`, `CAJEX_AGENT_TOKEN` dropped, log `0600` + rotation, reaping goroutine.
3. `cmd/cajex/daemon.go` stop wiring + `daemon.Register` — the stop request cancels the same context SIGTERM does; `DaemonService` stays off the agent allow-list.

## Known issues (not introduced here)

- Pre-existing P-1: a program an agent runs can start its own Daemon on another home pointing at the real record store and be that Daemon's Developer; it could already open the owner-readable store directly, so the boundary is unchanged.
- Nit N-3 (by design, matches the PRD): `daemon.log` rotates only at a start; a long-running Daemon's log grows until the next start.
