# Review Report — worktree-lifecycle

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: partial. This session did not write any reviewed code, but
  it ran `/contract` first and therefore had read `PRD.md` and the acceptance tests. The author (imple-agent) ran on a
  different model (sonnet).
- Reviewed: `2a5b54c..1543950` · working tree dirty only by the untracked `CONTRACT.md` (ignored path)
- Files reviewed: 26 (ignored: 12 — `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none installed (no `.sdd/security-scanners.json`; built-in secret checks ran, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner installed (`govulncheck` / `gosec` still recommended in REVIEW.md); 0 outside-diff
  candidates. Manual security pass only.
- Actively exploited (KEV), anywhere in the repo: none

### Fail conditions checked

| Fail condition | Result |
|---|---|
| Non-UDS listener | none added; CLI client dials the existing UDS only (`uds/client.go:16-18`) |
| Home / socket permissions | untouched |
| Agent target project from caller | n/a (no agent-facing request in this feature) |
| Agent file op escaping its worktree | n/a; checkout path is always `<root>/.worktrees/<generated id>` (`domain.go:64`) |
| git / SQL by string concatenation | git runs via `exec.CommandContext` with an argv, never a shell; user values sit after `--` or are prefixed `refs/heads/`; owner input reaches git only as a `[a-z0-9-]` slug. `refs/heads/../tags/x` traversal checked: `show-ref --verify` rejects it. SQL is GORM typed/parameterised |
| Dependency direction | `internal/worktree` imports no infrastructure; `infrastructure/git` and `sqlite` import `worktree` (correct direction); Connect types stay in `delivery.go` |
| Model statics / logic in entity / hand-written fakes | entity has only `ToDomain`/`ToDto`; mocks embed `mock.Mock` and only call `m.Called` |
| Hand-written SQL / DDL | none; `AutoMigrate` |
| Money as float | n/a |
| Secrets in logs / errors | git stderr is wrapped into internal errors that the interceptor replaces with `internal error` on the wire (`rpcerror/interceptor.go:69-70`) |
| Subprocess / worktree / socket left behind | scheduler `Wait()` runs before the store closes (`daemon.go` deferred order verified); tests keep repos and worktrees in `t.TempDir()` and stop daemons in `t.Cleanup` |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Nit | | internal/worktree/usecase.go:108-113 | Rollback after a failed record insert reuses the request `ctx`. If the caller goes away (Ctrl-C on `cajex worktree create`) just after `git worktree add` finished, the insert fails on the cancelled context and both rollback git commands are killed immediately → folder and branch `cajex/<slug>` stay with no record; GC never sees them (it only walks records) and every later create for that owner is refused "worktree branch already exists" until cleaned by hand. ARCH §6 accepts this for a daemon crash; using `context.WithoutCancel(ctx)` for the insert + rollback would close the client-cancel window cheaply | open |
| R1-2 | Nit | | internal/worktree/usecase.go:62-67, internal/infrastructure/git/worktree_proxy.go:55-61 | Repository with no commits yet (`git init`, nothing committed): `symbolic-ref` still returns `main`, so `git worktree add … main` fails and the caller only sees `internal error`, with no hint that a first commit is needed | open |
| R1-3 | Nit | | cmd/cajex/worktree.go:31-44, 71-75 | `cajex worktree create <repo> -bob` (owner name starting with `-`) is parsed as an unknown flag → usage error exit 2. Works with `--` before the name; the usage text does not say so | open |

No Important findings. No Pre-existing findings.

### Spec gaps

- What should happen when the repository has no commit yet (R1-2): a clear refusal (e.g. wrong state, "repository has
  no commits") rather than an internal error.

---

## Round 2 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (review-agent) — fresh context: partial (same session as round 1; did not write the fix)
- Reviewed: `cce6cfd..bd00321` · working tree dirty only by `SECURITY-SCAN.json` (ignored path). Code change is
  `fca6716`; `bd00321` touches only `.sdd/**/AC-REPORT.md` (ignored).
- Files reviewed: 2 (`internal/worktree/usecase.go`, `internal/worktree/usecase_test.go`; ignored: 1)
- Scanners: none installed; built-in secret checks ran, 0 candidates · KEV data: 2026-12-09
- Ceiling: manual pass only; 0 outside-diff candidates. Verified with `go vet ./...`, `go test ./...`,
  `go test -race -count=3 ./internal/worktree/`, and the worktree acceptance suite — all pass.
- Actively exploited (KEV), anywhere in the repo: none

### Findings

None new. Checked: `context.WithoutCancel` keeps the request's values but drops its cancellation only from the point the
worktree exists on disk (usecase.go:108-114), so a cancelled request can no longer strand an unrecorded worktree, while
cancellation before `AddWorktree` still aborts early. A daemon shutdown is not delayed in any meaningful way (one SQLite
insert, or two git commands on the rollback path). The new serialization test only asserts that the second create has
not progressed, so a slow machine can at worst false-pass, never false-fail; it passes under `-race`.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed in round 2 | usecase.go:108-114 uses `context.WithoutCancel(ctx)` for the insert and both rollback calls; usecase_test.go `TestWorktreeUseCase_Create_ClientCancellationAfterAdd` cancels inside `AddWorktree` and asserts the insert (and rollback) get a live context |
| R1-2 | open | open (Nit, unchanged) | usecase.go:62-67 — empty repository still surfaces as `internal error` |
| R1-3 | open | open (Nit, unchanged) | cmd/cajex/worktree.go:31-44 — owner names starting with `-` still need `--` |

### Spec gaps

- Unchanged from round 1 (repository with no commits).

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3), reviewed head `bd00321`
- Open Important: none (open Nits: R1-2, R1-3)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
