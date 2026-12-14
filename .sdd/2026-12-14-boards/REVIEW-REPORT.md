# Review Report — 2026-12-14-boards

Rules: .sdd/REVIEW.md (last updated 2026-12-10)
Design: .sdd/2026-12-14-boards/ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review sub-agent — fresh context: yes (did not write the code)
- Reviewed: `f90a685..c3f7098` · working tree clean
- Files reviewed: 70 (ignored: gen/**, go.sum, .sdd/**)
- Scanners: gosec ran (0 findings on internal/agent, internal/infrastructure/sqlite, cmd/cajex, tui) · govulncheck not
  run locally (CI runs it) · sec_scan.py not run · KEV data: unavailable
- Ceiling: no dependency scanner run locally; no go.mod change in the diff; acceptance tests not re-run by the reviewer.
- Actively exploited (KEV), anywhere in the repo: not checked

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | internal/agent/board_usecase.go:140-180, internal/agent/usecase.go:150-154, internal/agent/board_usecase.go:79-114 | An agent can end up live on a closed Board, never stopped and invisible in the window. `resolveBoard` releases `boardMutex` and returns a Board id long before the agent record is written (`launch` writes it only after `preparer.Prepare` and the process start, usecase.go:205-232). `CloseBoard` reads members with `FindAll` and stops only the agents recorded at that moment. (a) A lead spawns `cajex_spawn_agent{board:"search"}` while the Developer confirms Close board "search": the spawn resolves the open Board, the close finds no record for the new agent and closes the Board, then the record is written with the closed `BoardID` and the agent runs. (b) An agent that closes its own Board stays alive for `closerStopDelay` (1 s). If it spawns a teammate without `board` in that time, the blank-name path (lines 141-156) inherits `parent.BoardID` with no closed check and takes no lock, so the teammate lands on the closed Board. Stopping the closer does not cascade to the teammate (Stop ends the process group only). In both cases the Agents Page shows open Boards only, so the live agent appears on no tab. The `ErrOutsideReach` check is also skipped for that agent. Fix direction: re-check or hold the Board open/closed state when the record is written, or make `CloseBoard` refuse starts on a Board being closed. | open |
| R1-2 | Important | | internal/agent/board_usecase.go:116-123; tui/frame_actions.go:118-121 with tui/page/message.go:12 | `CloseBoard` marks the Board closed and then stops members one by one with the request `ctx`. The window calls it under `ActionTimeout` = 5 s, and each live agent that ignores SIGTERM takes up to `stopGracePeriod` = 5 s. Given a Board with one such live agent plus one queued agent: the first Stop uses up the deadline. For the queued agent, `Stop` → `repository.FindByID(ctx)` returns `context deadline exceeded`, which is logged and skipped (line 119). The Board is closed but the queued agent stays in the Spawn Queue and later starts on the closed Board, where no tab shows it. The window also reports the close as failed although it happened. The same happens when the CLI caller is interrupted. Fix direction: stop members with `context.WithoutCancel(ctx)` (or concurrently, like `StopAll`), and do not let the caller's deadline decide which members get stopped. | open |
| R1-3 | Nit | | internal/agent/usecase.go:150 (resolveBoard before queue admission / launch) | Contradicts the doc comment "A failed start records nothing". Given `Start{board:"x"}` that is refused afterwards (Spawn Queue full without `QueueWhenFull`, or a launch failure), the Board "x" has already been created and persisted. An empty tab "x" then appears, and a later `OpenBoard x` is refused as taken. | open |
| R1-4 | Nit | | internal/agent/board_usecase.go:86-103 | The reach check is "every agent on the Board is in the caller's subtree", which holds vacuously for an empty Board. An agent can therefore close an empty Board the Developer just opened (for example from the window, before starting anyone on it). This is probably acceptable, but the PRD does not state it (see Spec gaps). | open |
| R1-5 | Nit | | tui/frame_actions.go:118-121 | The confirm overlay captures `board.Name` and closes by name, not by id. If the shown Board is closed elsewhere and a new Board with the same name is opened before the Developer presses `y`, the confirmation closes the new Board, which the Developer never saw in the question. | open |
| R1-6 | Nit | | internal/agent/board_usecase.go:117 | Members are stopped sequentially, and each can take `stopGracePeriod`. Closing a Board of N stubborn agents blocks the RPC for up to N×5 s, so CLI/MCP callers may time out. `StopAll` already stops concurrently. | open |

Verified as sound (no finding):
- Name uniqueness: `OpenBoard`, the named `resolveBoard` path and `CloseBoard` all hold `boardMutex` around find-or-create/close.
  A single Daemon owns the store, so two concurrent spawns naming a new Board (any letter case) produce one Board.
- Authorization (cmd/cajex/daemon.go): `OpenBoard` stays Developer-only (not in `subtreeProcedures`). An agent's
  `ListBoards`/`CloseBoard` gets the project confined by `ReachDomain.IncludesProject`. `resolveBoardProject` answers
  `ErrOutsideReach` both for an unknown project ref and for an existing project outside reach, so it does not disclose
  whether a project exists. Remote additions match the existing remote surface (StopAgent, Freeze are already remote).
- Terminal text: Board names are sanitized in `cajex board list/open/close`, `cajex agent list`, `cajex orchestrator
  list` (`dash`), the TUI tabs, the palette and the confirm overlay (`BoardDto.DisplayName`).
- No hand-written SQL beyond GORM's parameterized `Where`. Schema comes from `AutoMigrate`. No infrastructure import
  from `internal/agent`.

### Earlier findings re-checked this round

None (round 1).

### Spec gaps

- What happens to an agent being started (or queued) on a Board at the moment that Board is closed: is it stopped,
  refused, or moved? (R1-1, R1-2)
- Whether an agent may close an empty Board it did not open (R1-4).
- Whether a refused start should still open the Board it named (R1-3).

---

## Round 2 — PASS

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review sub-agent — fresh context: yes (did not write the code)
- Reviewed: `c3f7098..a2be941` (fix round: only what changed since round 1) · working tree dirty (uncommitted
  `test/acceptance/boards_test.go`, outside the reviewed range)
- Files reviewed: 14 (ignored: gen/**, .sdd/**); PRD delta read for the settled close races and empty-Board rule
- Scanners: none run this round (sec_scan.py not run, gosec not re-run) · KEV data: unavailable
- Ceiling: corroboration only — `go build ./... && go vet ./...` clean, `go test -race ./internal/agent/... ./tui/...`
  green; acceptance tests not re-run by the reviewer.

### Earlier findings re-checked this round

| ID | Status | Evidence |
|----|--------|----------|
| R1-1 | fixed | The Board is now checked open (or created) when the agent commits, under `boardMutex`, together with the record write and live registration: `launch` internal/agent/usecase.go:249-294 (`commitBoardLocked`, board_usecase.go:236-258), and the queued path usecase.go:165-195. `CloseBoard` reads members and closes under the same lock (board_usecase.go:88-152), so either the close comes first and the start is refused with `ErrBoardClosed` (the started process is killed, usecase.go:250-254, launch files released by the deferred `Release`), or the record is already there and the close stops it. (b) A blank-name spawn now inherits the parent's Board only if it is open (`planBoard`, board_usecase.go:196-211 → `ErrBoardClosed`). A queued agent dequeued after its Board closed is ended as stopped-while-queued (usecase.go:374-388, and again via `launch` → usecase.go:390-398). |
| R1-2 | fixed | Members are stopped on `context.WithoutCancel(ctx)` (board_usecase.go:156) in parallel (`group.Go`, :160) and the call waits for all of them, so a caller deadline no longer skips a queued member. The window gives the call `closeBoardTimeout` = 15 s (tui/frame.go:22, tui/frame_actions.go:121). |
| R1-3 | fixed (residual, see R2-2) | `planBoard` no longer creates; the Board is created in `commitBoardLocked` only after admission and process start (board_usecase.go:245-256). A frozen project, a full queue or a Prepare/process-start failure opens no Board. |
| R1-4 | fixed | board_usecase.go:137-140 refuses an agent caller (`IncludesAgent("")` is true only for the Developer, internal/authorization/domain.go:105) on a Board with no members, with `ErrOutsideReach`. |
| R1-5 | fixed | The confirm overlay captures `board.ID` and closes by id (tui/frame_actions.go:119-124 → tui/client/daemon_proxy.go:229-233, proto `board_id`). `CloseBoard` by id answers `board not found` for a closed, unknown or other-project id alike (board_usecase.go:91-101), so no project or Board existence leaks. |
| R1-6 | fixed | Stops run concurrently (board_usecase.go:157-167). |

Lock order and leaks checked (no finding): `boardMutex` is always taken before `u.mutex` (usecase.go:165-166,
249-261, 293-294; `startWaiting` releases `u.mutex` before taking `boardMutex`, usecase.go:371-377); `Stop`,
`StopAll`, `LiveAgentByProcessIDs` and `orderedRecords` never take `boardMutex`; `CloseBoard` releases it before any
`Stop`. No lock is held across `Prepare` or `proxy.Start`; `killStarted` runs after `boardMutex` is released.
Process-close goroutines and the extra `go u.startWaiting` return on their own. `Admit` is only counted on
`AdmissionStart`, so the double `Admit` in the queued path (usecase.go:157, :172) neither leaks nor double-counts a
place, and every refused start after `AdmissionStart` is released (usecase.go:211-214, 391-393).

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Nit | | internal/agent/usecase.go:167-187 | The `u.stopping` check and `Enqueue` are no longer in one `u.mutex` section: the mutex is released at :173 and retaken at :185 after `commitBoardLocked` (a DB read or Board create). If `StopAll` sets `stopping` and drains the lines (stop_usecase.go:122-130) in that gap, the start still enqueues the agent, writes it as `queued` and returns it as queued; `startWaiting` then returns at once (usecase.go:362), so it never starts before the Daemon exits. No process is left behind and `RecoverInterrupted` fixes the record at the next start, but the caller was told "queued" instead of `daemon is stopping` (the case round 1's code handled explicitly). Re-check `u.stopping` in the section that calls `Enqueue`. | open |
| R2-2 | Nit | | internal/agent/usecase.go:250-273, :179-202; board_usecase.go:252 | A Board named for the first time is created in `commitBoardLocked` before the agent's record is written. If that write fails (launch path :270-274, or queued path :194-201 with the agent still in line), the start fails but the new Board stays open and empty, so an empty tab appears and a later `OpenBoard` of that name is refused as taken. Narrower than R1-3 (DB write failure only); PRD now says "a refused start opens no Board". | open |
| R2-3 | Nit | | internal/agent/usecase.go:237-261 | The program now runs before it is registered in `u.starting`, for as long as `launch` waits on `boardMutex` (held by other launches' record writes and by `CloseBoard`'s `FindAll`/`Update`). Before this change it was registered immediately after start. During that window a call from the new agent's process is not matched to the agent (`LiveAgentByProcessIDs`, query_usecase.go:175-189) and is classified as a Daemon helper (internal/authorization/domain.go:46): it fails closed (agent services only, Subtree Actions refused), and `Stop(id)` answers "agent not found". No privilege is gained. Registering the pid before taking `boardMutex` (and removing it on the `ErrBoardClosed` path) would restore the earlier guarantee. | open |

No security finding: the new `board_id` field is confined to the caller's reach project the same way as `name`, and
gives the same `board not found` answer for unknown, closed and other-project ids.

### Spec gaps

None new. The round 1 gaps are now in PRD.md (US-07 scenarios "An agent may not close an empty Board", "No agent
joins a Board once it is closed", "An agent being started while its Board closes does not survive the close", and the
business rule about refused starts opening no Board).

---

## Round 3 — PASS

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. It did not write the code, which is by the antigravity author.
- Reviewed: `e2d56b0..9f7cd25` (fix-round diff only) · 7 files, of which 2 are tests
- Checks: `go build ./...`, `go vet` and `go test -race` on `internal/agent/...` and `internal/infrastructure/sqlite/...`
  pass. No scanner was run: there is no dependency change. The acceptance suite is ac-agent's (AC-REPORT Round 3).

### Earlier findings re-checked this round

| ID | Status | Evidence |
|----|--------|----------|
| R2-1 | fixed | internal/agent/usecase.go:185-191: the queued path re-checks `u.stopping` under `u.mutex` right before `Enqueue`, so a `StopAll` cannot drain the lines between the check and the enqueue. On `stopping` the start is refused with `ErrDaemonStopping` and a Board created for it is rolled back. |
| R2-2 | fixed | `commitBoardLocked` now returns `createdBoardID` (board_usecase.go:238-261). `rollbackBoardLocked` deletes that Board (`context.WithoutCancel`) on every failure after it was created: daemon stopping and a failed queued-record write (usecase.go:186-190, 205-208), and a failed launch-record write (usecase.go:281). A queued agent an exit already took out of the line keeps its Board, as it should, because the agent goes on starting. Creation, rollback and every other start or close all run under `boardMutex`, so no other agent can join a Board between its creation and its rollback. |
| R2-3 | fixed | usecase.go:249-258: the pid goes into `u.starting` as soon as the process exists, before `boardMutex` is taken, and is removed by `defer` on every return, including the `ErrBoardClosed` kill path. `Stop` on such an agent waits while it is launching, then sees it recorded or not found. No lock order changes: `u.mutex` is taken and released on its own, and `boardMutex` is still always taken before `u.mutex`. |

### Findings

None. Bug pass: lock order, the rollback / commit atomicity and the `defer` cleanup were traced. Security pass:
`Delete` uses the parameterised GORM `Where("id = ?", …)` form, the same as the other repositories, with no string
building. An early-registered pid gives the new process no more reach than before: reach still comes from recorded
agents, so an unrecorded agent's calls fail closed.

### Spec gaps

None.

---

## Rebase — PASS

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. It did not write the code.
- Reviewed: only the conflict resolutions, `git range-diff e60f9d8~16..e60f9d8 b4ec161~16..b4ec161 -- . ':!gen'
  ':!.sdd' ':!go.sum'`. The branch was rebased onto `origin/main`, which gained agent session resume, `FolderProxy`
  and hook sessions. Head reviewed: `4326234` (docs only since `b4ec161`).
- Checks: `go build ./...` and `go vet ./...` pass, and `go test -race` passes on `internal/agent/...`, `tui/...` and
  `cmd/...`. The full acceptance suite passed on `b4ec161`, as the lead reported.

### Conflict resolutions checked

| Area | Result |
|------|--------|
| `agent.proto` / `gen` | `Agent.resumable = 21` (main) kept; `board_id` / `board_name` renumbered to **22 / 23**. Board messages and RPCs are intact. Wire compatibility: Boards never shipped on `main`, so the renumber breaks no client. |
| `NewAgentUseCase` / `Deps` / `daemon.go` | Both the `BoardRepository` (branch) and the `FolderProxy` (main) are passed, in every call site and test fixture. |
| `Register` | It calls main's `RecoverAfterRestart`; the old `RecoverInterrupted` is gone. Board wiring is unchanged. |
| `AgentDomain` / `Agent` entity / `AgentDto` | Both sides are kept: `programSessionID` / `Resumable` (main) and `boardID` / `BoardID` / `BoardName` (branch). |
| `stop_usecase.go` | The Board-name hunks moved onto main's `stop(ctx, id, daemonStop)`. Behaviour is unchanged. |
| Spawn Queue / `launch` | Every `launch` call site passes a Board plan: Start, `startWaiting` and `resume_usecase.go:131` (`boardPlanVo{boardID: domain.BoardID()}`). `MarkQueued(u.nextQueuedAtLocked())` (main) is kept on the Board-serialised queued path. In `startWaiting` the failure switch keeps all three outcomes: `ErrBoardClosed` → stopped while queued, a resume → interrupted, otherwise → start failed. A resume whose folder is gone still fails with `ErrWorkingDirectoryMissing`. |
| `cmd/cajex` agent list | The BOARD column sits after QUEUE inside main's sanitised format (`SanitizeLine` on name and model). Test expectations gain the BOARD column, `-`. `runAgent` takes main's `os.Stdin` argument. |
| `tui/client/daemon_proxy.go`, `tui/window/dto.go` | The branch's duplicate `ExitReason` constants and map were dropped in favour of main's, which already map every reason and add `daemon_stopped`. `BoardID` / `BoardName` are still copied from the wire, so `HasBoardWarning` still sees the exit reason. |
| `tui/agents/agents_page.go` | main's rule "agents ended by a Daemon restart stay visible" and the Board filter both apply. The Board filter runs on the shown Board first. |
| `tui` frame | main's resume-confirm overlay and the branch's Board confirm overlay are both present (`FocusResumeConfirm` and `FocusConfirm`, both modal). The form submit `switch` keeps delete-project, open-board and start-agent; the started agent still carries the shown Board. |

No behaviour from either side was lost.

### Findings

| ID | Severity | Confidence | Location | Finding | Status |
|----|----------|------------|----------|---------|--------|
| RB-1 | Nit | High | internal/agent/resume_usecase.go:131-136 | Resume (main) meets closed Boards (branch). An agent ended by a Daemon stop stays `Resumable`, even after its Board is closed: the close skips exited agents. Each Resume Project then launches it, kills it at the Board commit, and reports it `failed: board is closed`. Every later Resume does the same, because the agent stays resumable. Suggested: treat an agent on a closed Board as not resumable (`not resumable: board is closed`), or make closing a Board clear its members' resumability. | open |
| RB-2 | Nit (spec gap) | Medium | tui/window/dto.go:117-128 | main added the exit reason `daemon_stopped` for agents ended by a graceful Daemon stop. `HasBoardWarning` treats it as no warning, because only `interrupted_by_restart` warns. The PRD's warning case "was interrupted by a Daemon restart" predates `daemon_stopped`: a crash still warns, but a clean stop and restart does not. That is probably right, since main presents those agents as resumable, not failed. The PRD should say so explicitly. | open |

No security finding: the rebase changes no authorization list (`subtreeProcedures` and `remoteAllowedProcedures` keep
the Board entries next to main's).

### Spec gaps

- RB-2: say whether agents ended by a graceful Daemon stop (`daemon_stopped`, resumable) put a Board tab in the
  warning colour.

---

## Rebase follow-up — BLOCKED

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. It did not write the code.
- Reviewed: `git diff ee1c08d..43f2c57 -- . ':!.sdd'` (`43f2c57` fix) and the PRD delta `844c489`. The evidence is AC
  Round 4 (`fb2d058`).
- Checks: `go build ./...`, `go vet` and `go test -race ./internal/agent/...` pass. AC Round 4 passes 54 of 55
  scenarios and fails 1, see RF-1.

### Earlier findings re-checked this round

| ID | Status | Evidence |
|----|--------|----------|
| RB-1 | fixed | `resumeOne` (resume_usecase.go:62-75) looks the Board up under `boardMutex` first. An agent on a closed or missing Board is skipped with `handled=false`: it is not resumed and not listed in the result. The queued path re-checks under `boardMutex` before enqueueing (resume_usecase.go:129-148). The direct path treats `ErrBoardClosed` from `launch` the same way (resume_usecase.go:176-178); the process started for it is killed inside `launch`, and its record is left as it was. `attachBoardNames` clears `Resumable` for agents of a closed or missing Board (board_usecase.go:328-336). Every client reads agents through `List` / `Get`, so the window's resume offer (`tui/window/domain.go:148`) and the CLI's "resumable" note no longer count them. AC Round 4 confirms it: "An agent of a closed Board cannot be resumed" passes. |
| RB-2 | **open, now RF-1** | PRD `844c489` settled the spec: a clean Daemon stop is not a tab warning. The code does **not** follow it, see RF-1. The rebase section said `daemon_stopped` gives no warning. That was wrong: the reviewer read the `switch` without checking the `default` branch. |

### Findings

| ID | Severity | Confidence | Location | Finding | Status |
|----|----------|------------|----------|---------|--------|
| RF-1 | Important | High | tui/window/dto.go:121-128 | `HasBoardWarning` has no case for `ExitReasonDaemonStopped`, so the `default` branch handles it: `ExitCode != nil && *ExitCode != 0`. An agent ended by a clean Daemon stop is killed by a signal and carries a non-zero exit code, so its tab turns rose. Scenario: "search-lead" is the only agent of "search"; the Developer runs `cajex daemon stop` and starts the Daemon again; the tab "search" shows `#f43f5e` (warning) instead of the idle colour. This breaks the PRD scenario "An agent ended by a clean Daemon stop is not a failure" and BR-6. AC Round 4 fails it (`boards_test.go:770`). Fix: return `false` for `ExitReasonDaemonStopped` next to `ExitReasonStopped`, update the doc comment, and add a row to `board_tabs_domain_test.go`. | open |

Re-checked and sound in `43f2c57`:

- **Lock order:** the queued resume path drops `u.mutex`, takes `boardMutex`, then takes `u.mutex` again, which
  matches `boardMutex` before `u.mutex`. It re-checks `stopping` after relocking. Every return unlocks `boardMutex`
  before the deferred `resuming` cleanup takes `u.mutex`.
- **No slot leaked:** `Admit` returned `AdmissionQueue`, which holds no slot, so an early return on a closed Board
  releases nothing.
- **`go u.startWaiting(projectID)`:** this is new on the queued resume path. It covers a slot that frees while
  `u.mutex` is released, before `Enqueue`. `startWaiting` is safe to run more than once, because each pass takes the
  next item under `u.mutex`.
- **Security:** no authorization list changed.

### Spec gaps

None.

---

## RF-1 fix — PASS

- Date: 2026-12-14
- Reviewer: Claude Opus 5.5 (Anthropic), review-agent. It did not write the code.
- Reviewed: `git diff 722ecf4..9323730 -- . ':!.sdd'`. The evidence is the AC Round 4 re-run (`0fb3761`).
- Checks: `go test -race ./tui/window/... ./tui/agents/...` passes. The AC re-run passes "An agent ended by a clean
  Daemon stop is not a failure" and the warning outline 4/4, so Boards passes 55/55.

### Earlier findings re-checked this round

| ID | Status | Evidence |
|----|--------|----------|
| RF-1 | fixed | tui/window/dto.go:122: `case ExitReasonStopped, ExitReasonDaemonStopped: return false`. A crash cut-off (`interrupted_by_restart`) still warns. The doc comment is updated. `TestAgentDto_HasBoardWarning` covers 8 cases, among them "clean daemon stop with signal code does not warn", and `board_tabs_domain_test.go` gains a `daemon_stopped` row. |

### Findings

None.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (RF-1 fix, reviewed head 9323730)
- Open Important: none (R1-1, R1-2 fixed in round 2; RF-1 fixed in 9323730)
- Open Nit: none (RB-1 fixed in 43f2c57; RB-2 became Important RF-1)
- Security findings, all rounds: 0 found · 0 fixed · 0 dismissed
- Pre-existing recorded: 0
