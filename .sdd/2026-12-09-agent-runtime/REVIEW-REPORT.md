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

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: BLOCKED (round 1 of max 3)
- Open Important: R1-1, R1-2
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
