# Review Report — agent-runtime (F3)

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-agent-runtime/ARCH.md
Base branch: main (origin/main)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), as review-agent — fresh context: yes for the code (this session wrote no
  code). Caveat: the same session ran `/contract` first and therefore read `PRD.md`, contrary to `/review`'s
  input rule; the orchestrator asked for both in one session.
- Reviewed: `2a5b54c..a558058` · working tree clean (apart from this round's `.sdd/` outputs)
- Files reviewed: 21 (ignored: `gen/**`, `go.sum`, `.sdd/**`)
- Scanners: none configured or installed (built-in secret checks only, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner (`gosec`, `govulncheck`) ran; 0 outside-diff candidates. Concurrency
  findings R1-1 and R1-2 were confirmed with throw-away probe tests in a detached scratch worktree (since
  removed); the branch itself was not modified.
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | concurrency | internal/agent/usecase.go:99-128 (write at :115 via domain.go:143-147, read at :128 via domain.go:181-194) | `Start` launches the waiter goroutine and only then returns `domain.ToDto()`. The waiter mutates the same `*AgentDomain` (`MarkExited`: `status`, `exitCode`, `exitReason`, `exitedAt`) with no synchronization. Given a program that exits immediately (e.g. `true`, or `echo hello` on a loaded machine) → `Start`'s read races the waiter's write: a Go data race (undefined behaviour; torn string/pointer reads possible) and a non-deterministic start response. Reproduced: a probe that starts agents whose mock `Wait` returns at once, run with `go test -race`, reports `DATA RACE` between `usecase.go:115` and `usecase.go:128`. The existing unit tests miss it because their `Wait` blocks on a channel. Fix direction: take the DTO before starting the goroutines (or give the waiter its own copy). | open |
| R1-2 | Important | concurrency, fail-condition | internal/agent/usecase.go:177-183 and :52-81; cmd/cajex/daemon.go:113-118 | Daemon stop runs `StopAll`, which snapshots the live map once, while the HTTP server keeps serving until the hooks return (`cancelServe` only after them). Given a daemon receiving SIGTERM while one agent ignores TERM (so `StopAll` takes the full 3 s), and a client calling `StartAgent` during that window (or a `Start` already between `proxy.Start` and the map insert) → the new agent is never stopped; the daemon exits and the program keeps running, and its record stays `running` until the next start marks it interrupted. Violates REVIEW.md "A started subprocess … left behind on a normal stop" and PRD rule "Daemon stop: stop every running agent". Reproduced with a probe: an agent started 100 ms into `StopAll` was still in the live map after `StopAll` returned. Fix direction: a "closing" flag under the use-case mutex that makes `Start` refuse (and kill an in-flight start) once `StopAll` begins, or loop `StopAll` until the live map is empty under that flag. | open |
| R1-3 | Nit | | internal/agent/usecase.go:160, :111-114 | The live map keeps an agent for up to 2 s after its program ended (drain window). Given a program that exits 0 on its own and a `StopAgent` arriving inside that window → the record gets reason `STOPPED` (exit code 0), although nobody stopped it; the polite signal goes to an already-reaped group. Only the reason is wrong. | open |
| R1-4 | Nit | | internal/agent/usecase.go:105-124 with :204 and :214 | Between `process.Close()` (:105) and the removal from the live map (:122) — up to 1 s of pump drain plus the record update — `SendInput` / `Resize` still find the agent "live" and call `Write` / `Resize` on a closed terminal. Given input sent in that window → the client gets an internal error (`file already closed`) instead of "agent is not running". | open |

Checked and not raised:

- Every REVIEW.md Fail condition: no TCP listener; no shell string building (`exec.Command` with argv); no SQL
  strings (GORM API only, `AutoMigrate`); `internal/agent` imports only `domainerror` outside the stdlib, proto
  types stay in `delivery.go`; entity carries only `ToDomain()`; mocks embed `mock.Mock` and only call
  `m.Called`; extra environment (may hold secrets) is never persisted or logged; `rpcerror` uses `errors.As`, so
  the wrapped `ErrCannotStart` keeps its kind and only the sentinel message reaches clients.
- `ScrollbackDomain`: ring arithmetic, replay/registration under one lock, slow-watcher drop, `Stop` vs `Close`
  vs drop (no double close, `err` read under the lock) — correct.
- Pump goroutine after `Close`: probed on macOS with a helper that ignores SIGHUP; `Read` returns immediately
  after `Close`, so no leaked pump.
- Stop path: polite → grace or caller deadline → group SIGKILL → wait for the recorded exit; daemon stop hooks run
  before HTTP shutdown and before the store closes, so exits are persisted (apart from R1-2).
- Security pass: the service is mounted only on the owner-only UDS mux; agent ids come from `crypto/rand`; no
  outbound requests; one new dependency (`creack/pty v1.1.24`, widely used, no install scripts).

### Spec gaps

- PRD does not say what happens to a `StartAgent` request that arrives while the Daemon is stopping (refuse
  with a clear message, or start and then stop it). Add a scenario before fixing R1-2.
- PRD names only the "interrupted by restart" exit reason; the API also exposes "process exited" vs "stopped".
  Consider a rule stating when an agent counts as stopped (relevant to R1-3).

## Round 2 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), as review-agent — fresh context: yes for the code (this session wrote no
  code; same caveat as round 1: it also ran `/contract` and read `PRD.md`)
- Reviewed: `f55c922..fc2c033` (ce12680, 1ba659a, 2fff0c6, fc2c033) · working tree clean
- Files reviewed: 6 (ignored: `.sdd/**`)
- Scanners: none configured or installed (built-in secret checks only, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran. `go vet` clean; `go test -race -count=3 ./internal/... ./cmd/...`
  green. R2-1 is shown by the code path and by the structure of the new unit test; no end-to-end probe was run.
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Important | concurrency, fail-condition | internal/agent/usecase.go:161-167 and :224-245; cmd/cajex/daemon.go:113-118; internal/infrastructure/uds/server.go (5 s shutdown) | The R1-2 fix refuses an in-flight start correctly, but `StopAll` does not wait for it: an agent registered after `StopAll` took its snapshot is stopped by its own `Start` call, using the **request** context and the 5 s grace, while the daemon's stop hook has already returned (the 3 s `stopFeaturesDeadline` does not apply to it). The daemon then relies on HTTP graceful shutdown (also 5 s) waiting for that `StartAgent` handler. Given a `StartAgent` whose `proxy.Start`/record write straddles the moment `StopAll` begins, for a program that ignores SIGTERM → the grace and the shutdown timeout expire together; `server.Close` cancels the request context, and the SIGKILL is sent from the handler goroutine while `runDaemon` is already returning (store closed, process exiting) — the program can survive the daemon and its exit is not recorded. Even when it does not survive, daemon stop takes ~5 s instead of the 3 s budget. PRD rule "stops every agent it owns, including one whose start was in progress" and REVIEW.md "subprocess left behind on a normal stop". `TestAgentUseCase_StopAll_RefusesNewAgentsWhileStopping` ("a start already in progress") shows the gap: `StopAll` returns before the in-flight program is even created (usecase_test.go:565-566). Fix direction: have `StopAll` also wait for in-flight starts (e.g. count them under the use-case mutex and let `StopAll` stop/await refused ones with its own ctx), so the hook returns only when every owned agent has ended. | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | DTO is taken at usecase.go:108 before the pump/waiter goroutines start; the waiter is the only writer of `domain` afterwards. New test `TestAgentUseCase_Start_ProgramThatEndsAtOnceDoesNotRaceTheResponse` (usecase_test.go:518) is green under `-race -count=3`. |
| R1-2 | open | partly fixed → superseded by R2-1 | `stopping` flag set under the mutex together with the snapshot (usecase.go:225-226); `Start` refuses early (:84-86) and re-checks at registration (:110), so no agent can escape both the snapshot and the refusal. Remaining gap: the refused in-flight agent is not awaited by `StopAll` (R2-1). |
| R1-3 | open | fixed | `programState` CAS (usecase.go:37-46): the waiter marks "ended" right after `Wait` (:133-136); `Stop` on an ended program sends no signal and waits for the record (:200-207). Covered by `TestAgentUseCase_ProgramThatEndedOnItsOwn`. |
| R1-4 | open | fixed | `SendInput`/`Resize` refuse once the program ended (usecase.go:252-254, 263-265); a write/resize racing `Close` is mapped to `ErrAgentNotRunning` in the proxy (process_proxy.go:84-99). Covered by `TestRunningProcess_ReleasedTerminalMeansNotRunning`. |

Checked and not raised: `ErrDaemonStopping` is a `FailedPrecondition` domain error, mapped by `rpcerror`; the
`stopping` flag is only read/written under `u.mutex`; `requestStop`/`markProgramEnded` cannot both win; no new
goroutine without an end; no REVIEW.md Fail condition other than R2-1 is touched.

### Spec gaps

- None new. (Round 1 gaps are now PRD rules: the "daemon is stopping" scenario and the "counts as stopped" rule.)
  Consider making the PRD say the Daemon's stop is bounded (it currently says nothing about how long a stop may
  take; ARCH uses 3 s).

## Round 3 — PASS

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (Anthropic), as review-agent — fresh context: yes for the code (this session wrote no
  code; same caveat as rounds 1–2: it also ran `/contract` and read `PRD.md`)
- Reviewed: `4c62182..586da2f` (750d462 fix, 586da2f AC report) · working tree clean
- Files reviewed: 2 (ignored: `.sdd/**`)
- Scanners: none configured or installed (built-in secret checks only, 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST or dependency scanner ran. `go vet` clean; `go test -race -count=5 ./internal/agent/...` and
  `-count=2` over `./internal/... ./cmd/...` green. No end-to-end probe of the daemon stop was run this round.
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Nit | concurrency | internal/agent/usecase.go:234 | `StopAll` waits for in-flight starts with `inFlight.Wait()`, which ignores its context, so the daemon's 3 s stop budget does not bound that wait. Given an in-flight start whose record write is held up (e.g. SQLite busy for longer than the budget) when the daemon is asked to stop → daemon stop takes as long as that write. Bounded by the store's own timeout and the fork/exec time, so not blocking. | open |
| R3-2 | Nit | | internal/agent/usecase.go:116-119, 169-173 | A start that is refused *while in flight* has already created its record before `refused` is detected. Given `StartAgent` racing a daemon stop → the client receives "daemon is stopping", yet after the restart `cajex agent list` shows an agent (exited, stopped) for that request. The `Start` doc comment ("A failed start records nothing") no longer holds for this case. Spec gap below. | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R2-1 | open | fixed | `Start` adds itself to `inFlight` under the mutex that guards `stopping` and only after checking it (usecase.go:86-93); `StopAll` sets `stopping` under that mutex, then `inFlight.Wait()`s (231-234), so no `Add` can follow the `Wait` and every accepted start is registered before the snapshot. The refused start no longer stops itself with the request context; `StopAll` stops it with its own deadline, and the stop hook returns only when it has ended and been recorded. Test "a start already in progress is refused and StopAll waits until its program ended" (usecase_test.go:553) pins it; AC 46/46 at 750d462. |
| R1-1, R1-3, R1-4 | fixed in round 2 | still fixed | Code paths unchanged by 750d462. |

Checked and not raised: `WaitGroup` usage is valid (every `Add` happens-before `stopping` is set, `Done` is
deferred on every return path including proxy and record errors); no lock is held across `inFlight.Wait()`, so no
deadlock with `Start`; the removed `isStopping` helper has no other callers.

### Spec gaps

- Say whether a start refused because the Daemon is stopping may leave a record (R3-2), or add "nothing is
  recorded" to the "daemon is stopping" scenario.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 3 of max 3)
- Open Important: none (R1-1, R1-3, R1-4 fixed in round 2; R1-2 superseded by R2-1; R2-1 fixed in round 3)
- Open Nit: R3-1, R3-2
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
