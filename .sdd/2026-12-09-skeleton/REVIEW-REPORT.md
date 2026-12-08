# Review Report — skeleton

Rules: .sdd/REVIEW.md (last updated 2026-12-09; created this round, pending owner confirmation)
Design: ARCH.md
Base branch: main (origin/main `8c81d60`)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes (this session wrote no code in the diff; it ran
  `/contract` just before, so it had read PRD.md — noted for transparency)
- Reviewed: `8c81d60..ba70ce4` · working tree clean
- Files reviewed: 29 (ignored: 8 — `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none installed (built-in secret checks on added lines ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran (`govulncheck` / `gosec` / `semgrep` not installed); 0 outside-diff
  candidates. Manual pass covered all non-ignored files. `go vet ./...`, `go test ./...` and
  `go test -tags acceptance ./test/acceptance/...` all green at `ba70ce4`. Manually confirmed a real daemon run
  creates `cajex.lock` 0600 and `cajex.sock` 0600 in a 0700 home, removes the socket on SIGTERM, and with
  `--database file::memory:` creates no stray file in the working directory.
- Actively exploited (KEV), anywhere in the repo: none

### Scope check against ARCH.md

All added files are listed in ARCH §2/§3.1. Nothing declared "not touched" (tui/, MCP SDK, PTY, git proxy,
entities) was changed. `tui`/`attach`/`mcp` are stubs only. Dependency direction holds: `internal/health` imports
only `gen/...` and `internal/utilities/rpcerror`; no feature imports `internal/infrastructure/...`.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | | internal/infrastructure/uds/server.go:26-33, cmd/cajex/daemon.go:87-90 | A request (or, from F8/F9 on, a streaming RPC such as attach) still running 5 s after SIGTERM makes `Shutdown` return `context deadline exceeded`; `runDaemon` then prints it and exits **1**, and the deferred store close runs while that handler may still be using the DB. Unreachable in F0 (health is a fast unary call), but the first streaming feature will turn every stop with an attached client into a failed exit. Consider `server.Close()` after the timeout and treating that as a clean stop. | open |
| R1-2 | Nit | | cmd/cajex/daemon.go:50 | `--home` pointing at an existing shared folder (e.g. `--home ~/work`) silently `chmod`s it to 0700. Correct per "home is owner-only", but surprising; a refusal or warning when the existing folder is not already owner-only would be safer. | open |
| R1-3 | Nit | | cmd/cajex/daemon.go:55-56 | After the first SIGTERM/SIGINT the `NotifyContext` stays registered until return, so a second Ctrl-C during the up-to-5 s graceful shutdown is swallowed instead of forcing exit. | open |
| R1-4 | Nit | | internal/utilities/rpcerror/interceptor.go:58 | `codeOf` is an unexported helper used by a single caller (`mapError`); `.claude/rules/architecture.md` asks single-use private helpers to be inlined. (A `map[domainerror.Kind]connect.Code` would also work.) | open |
| R1-5 | Nit | | cmd/cajex/daemon.go:35 | Extra positional arguments after `cajex daemon` (e.g. `cajex daemon /path`) are silently ignored rather than reported as a usage error (exit 2). | open |

No Important findings. No security findings.

### Earlier findings re-checked this round

None (first round).

### Spec gaps

- PRD §4 says a stop request "finishes in-flight questions" but does not bound how long; ARCH sets 5 s. When
  streaming features land, the PRD should say what happens to clients still connected after that bound
  (see R1-1).

---

## Round 2 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes (wrote no code in the diff)
- Reviewed: `eabba02..c8e496b` (excluding `.sdd/`) · working tree clean
- Files reviewed: 3 (`internal/infrastructure/uds/server.go`, `internal/infrastructure/uds/uds_test.go`,
  `internal/utilities/rpcerror/interceptor.go`; ignored: 0)
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran; 0 outside-diff candidates. `go vet ./...`, `go test -race ./...` and
  the acceptance suite are green at `c8e496b`. R2-1 was reproduced against a real binary built from `c8e496b`
  (steps below). The scenario has no acceptance test, so a green suite does not show it.
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Important | | internal/infrastructure/uds/server.go:21,31-34; cmd/cajex/daemon.go:67,87; internal/infrastructure/uds/listener.go:59-67 | `runDaemon` passes the `*uds.Listener` itself to `http.Server.Serve`. `net/http` closes the listeners it serves at the **start** of `Shutdown` (and again from `Close` and when `Serve` returns), so `uds.Listener.Close` runs right away. It removes the socket and releases the home `flock` while the grace period is still running. ARCH §7 requires the opposite order: serve → close DB → `Listener.Close`. **Reproduced:** daemon A on home H; a client holds a request open (partial HTTP request on the socket); SIGTERM A → A stays alive during the grace period but has already released the lock and removed the socket; daemon B starts on H and succeeds (lock + new `cajex.sock`) while A still has its record store open; A then exits 0 and its deferred `listener.Close()` (`daemon.go:67`) runs `os.Remove(socketPath)` again and **deletes B's socket**. Result: B is alive and holds the lock but has no address. Every client gets "cannot reach the Daemon", and every new start is refused with "a cajex daemon is already running" until B is killed by hand. This breaks "one Daemon per home folder" (PRD BR-3, US-05) and the clean-stop guarantee (BR-4). It came in with round 1's code and was missed then. R1-1's fix sits on the same shutdown path, and a full-length grace window is exactly the case R1-1 now handles. Fix direction: give `http.Server` the inner `net.Listener` (so it cannot release the lock or remove the socket), release lock and socket only from the explicit `listener.Close()` after the store is closed, and have `Close` remove the socket only if it is still the file this listener created (compare with `os.SameFile`). Worth an acceptance scenario: "a Daemon started while the previous one is still stopping is refused, or stays reachable." | open |
| R2-2 | Nit | | internal/infrastructure/uds/server.go:12 | `shutdownTimeout` became a mutable package variable only so a test can shorten it. Safe today because no test in the package runs `t.Parallel()`, but a future parallel test in `uds` would race on it. Passing the timeout in (for example as a field or parameter) would avoid the global. | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | `server.go:32-35`: on `context.DeadlineExceeded`, `server.Close()` force-closes remaining connections and the result counts as a clean stop. `Close` after `Shutdown` returns nil because `Serve` already untracked the listener. Covered by `uds_test.go:170-210` (busy request cut off, `Serve` returns nil). Caveat: `Close` does not wait for handler goroutines, so a handler can still be running briefly while the deferred store close runs. That is harmless in F0 and becomes relevant once handlers write records. The lock/socket ordering problem on this same path is tracked separately as R2-1. |
| R1-2 | open | open | not addressed (Nit, non-blocking) |
| R1-3 | open | open | not addressed (Nit, non-blocking) |
| R1-4 | open | fixed | `interceptor.go:15-23,63-67`: `codeOf` removed; mapping is a `connectCodes` table read inline in `mapError`. Unknown kinds still map to `internal`; behavior unchanged. Existing interceptor tests pass. |
| R1-5 | open | open | not addressed (Nit, non-blocking) |

### Spec gaps

- PRD US-05 does not cover a start attempted while the previous Daemon on the same home folder is still stopping.
  Suggested scenario: "Given a Daemon on home folder A is stopping with a question still in flight, when the
  Developer starts a Daemon with home folder A, then either the start is refused, or the new Daemon keeps
  answering that it is serving after the old one has ended."

---

## Round 3 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: yes (wrote no code in the diff)
- Reviewed: `c0391c4..409d9a2` excluding `.sdd/`, plus the PRD/ARCH change in `e37bf63` · working tree clean
  (apart from this report)
- Files reviewed: 4 code files (`cmd/cajex/daemon.go`, `internal/infrastructure/uds/listener.go`,
  `internal/infrastructure/uds/uds_test.go`, `test/acceptance/skeleton_test.go`) + PRD.md / ARCH.md hunks
- Scanners: none installed (built-in secret checks ran: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran; 0 outside-diff candidates. `go vet ./...`, `go test -race ./...` and
  the full acceptance suite are green at `409d9a2`. The round 2 reproduction was re-run against a binary built from
  `939d1e3` (see R2-1 below).
- Actively exploited (KEV), anywhere in the repo: none

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Nit | | internal/infrastructure/uds/listener.go:59-71 | Unlink-on-close is now off. So when `Listen` fails *after* the socket is bound (the `chmod` at :61 or the `Lstat` at :66 fails), `listener.Close()` no longer removes the socket file, and a stale `cajex.sock` stays behind with nobody serving it. Harmless: the lock is released and the next start reclaims the stale file under the lock. An explicit `os.Remove(socketPath)` in those two error branches would keep the folder tidy. | open |

No Important findings. No security findings.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R2-1 | open | fixed | `daemon.go:87` passes only `listener.NetListener()` to `uds.Serve`, so `net/http` can no longer release the lock or the socket. `listener.go:60` turns off unlink-on-close, so closing the inner listener at the start of `Shutdown` leaves the socket file in place. Lock and socket are released only by the deferred `listener.Close()` (`daemon.go:67`), which runs after the store-close defer. `Close` removes the socket only when `os.SameFile` matches the file this listener created (`listener.go:81-86`). **Re-ran the round 2 reproduction on `939d1e3`:** A held a request during its grace period; the second start printed "a cajex daemon is already running" and exited 1; A exited 0 and removed its socket; a third start served and stopped cleanly. Covered by the unit test `uds_test.go` "lock and socket stay in place while the grace period runs" and by the acceptance scenario "A Daemon that is still stopping keeps its home folder" (`skeleton_test.go:173-218`), which fails against the pre-fix code. The failure path (record store cannot open, `daemon.go:69-72`) still removes the socket, because the file is still this listener's (`cmd/cajex/daemon_test.go` refusal test green). |
| R2-2 | open | open | `shutdownTimeout` is still a mutable package variable; the new unit test also sets it. Still no `t.Parallel()` in package `uds`. Nit, non-blocking. |
| R1-2, R1-3, R1-5 | open | open | unchanged (Nits, non-blocking) |

### PRD / ARCH change (`e37bf63`)

- The new PRD scenario under US-05 matches the spec gap raised in round 2. It picks the "refused" option, and it is
  written in business language with no implementation detail.
- ARCH §7 now states why `http.Server` gets the inner listener and when the socket is removed. The §9 traceability
  row names the acceptance approach that `skeleton_test.go:173-218` implements. The code matches both.

### Spec gaps

None new.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3) at `409d9a2`
- Open Important: none (R2-1 fixed in round 3)
- Open Nits: R1-2, R1-3, R1-5, R2-2, R3-1
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
