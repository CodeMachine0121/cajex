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

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 1 of max 3)
- Open Important: none
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
