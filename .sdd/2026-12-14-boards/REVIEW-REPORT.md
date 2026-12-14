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
