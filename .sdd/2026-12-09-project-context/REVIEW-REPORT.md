# Review Report — project-context

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent — fresh context: partial. This session wrote no code (the
  author was imple-agent on Sonnet), but by the team flow it ran `/contract` first and therefore had read PRD.md
  and CONTRACT.md before this pass.
- Reviewed: `2a5b54c..29ac532` · working tree clean (only the uncommitted CONTRACT.md under `.sdd/`)
- Files reviewed: 26 (ignored: 8 — `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none installed (no `.sdd/security-scanners.json`); built-in secret checks on added lines ran (0
  candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran (`govulncheck` / `gosec` absent); 0 outside-diff candidates. Unit
  suite (`go test ./...`) and `go vet ./...` green at HEAD; acceptance suite green per AC-REPORT and re-run of the
  disputed subtests.
- Actively exploited (KEV), anywhere in the repo: none reported (no dependency scanner ran)

### Fail conditions checked

| Condition | Result |
|---|---|
| Non-UDS listener | none added; `project.Register` mounts on the existing F0 UDS mux (`cmd/cajex/daemon.go:25-34`) |
| Home / socket permissions | untouched; CLI only reads the socket path |
| Agent-facing project scoping | n/a in this feature (no agent requests) |
| Worktree escape | n/a |
| Shell / git / SQL by concatenation | `git` runs via `exec.CommandContext` with an argv (`repository_proxy.go:24`); the path is required absolute before it reaches git (`usecase.go:32`), so it cannot be read as an option; GORM conditions are `?`-parameterised (`project_repository.go:33-62`) |
| Dependency direction | `internal/project` imports no `internal/infrastructure`; Connect / proto types appear only in `delivery.go`; UseCase and Domain are free of Connect / GORM |
| Logic in entity / static factory / hand-written fake | entity has only `ToDomain()`; mocks embed `mock.Mock` and only call `m.Called` |
| Hand-written SQL / DDL | none; `AutoMigrate` in `NewProjectRepository` |
| Money as float | n/a |
| Secrets in logs / errors | unknown errors reach clients as `internal error` via the existing `rpcerror` interceptor |
| Leftover subprocess / socket in tests | `git` subprocesses are waited on (`Output()`); test daemons, listeners and repos live in `t.TempDir()` / `t.Cleanup` |

Other checks that came back clean: register uniqueness and "remove only when closed" are serialised by the
use-case mutex, with `uniqueIndex` on name and root path as a backstop; open/close idempotency lives in one
registry; on macOS a case-variant path (`/w/SHOP`) resolves to the on-disk case through `git rev-parse`, so it
cannot bypass top-folder uniqueness (verified by hand). Scope matches ARCH §2; no area declared "not touched" was changed.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | | internal/project/usecase.go:95-98 | Every `TopLevel` error becomes `ErrRepositoryMissing`, including `git` not on the daemon's PATH and a cancelled request context. With git uninstalled, opening an existing, intact repository tells the Developer "repository is missing" (FailedPrecondition) instead of an internal error, which points them the wrong way. Only `ErrNotARepository` (and a root mismatch) should map to "repository is missing" | open |
| R1-2 | Nit | | cmd/cajex/project.go:70 | `os.UserHomeDir()` error is discarded. With `HOME` unset and no `--home` / `CAJEX_HOME`, the socket path becomes the relative `.cajex/cajex.sock`, resolved from the caller's working directory, and the CLI reports "cannot reach the cajex daemon at .cajex/cajex.sock" instead of the clear "cannot find the user's home folder" the daemon gives (`cmd/cajex/daemon.go:48-52`) | open |
| R1-3 | Nit | | internal/infrastructure/uds/client.go:13 | The CLI's HTTP client has no timeout and `runProject` uses `context.Background()` (`cmd/cajex/project.go:73`). A daemon that accepts the connection but stops answering (wedged, or blocked behind a slow `git` call under the use-case mutex) leaves `cajex project …` hanging forever | open |

No Important findings. No security findings.

### Spec gaps

- PRD §4 says "referring to a Project: identifier first, then display name" but does not say whether a display
  name may equal another Project's identifier. Today it is accepted and then shadowed by the identifier lookup.
  Low practical risk with UUID identifiers, but the PRD could make the rule explicit.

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
