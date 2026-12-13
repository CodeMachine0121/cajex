# Review Report — Agent Session Resume and Delete Project

Rules: .sdd/REVIEW.md (last updated 2026-12-10)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-13
- Reviewer: Claude Opus 5.5 (Claude Code, Anthropic) — fresh context: yes (author program: Antigravity). The same
  session ran `/contract` first, as the lead asked, so it had read `PRD.md` before this pass.
- Reviewed: `f90a685..2757a29` · working tree clean
- Files reviewed: 74 (ignored: 7 — `gen/**`, `.sdd/**`)
- Scanners: no SARIF scanner installed (none ran) · built-in secret check on added lines (0 candidates) · KEV data: 2026-12-13
- Ceiling: no dependency or SAST scanner ran locally (CI runs `govulncheck`); 0 outside-diff candidates
- Actively exploited (KEV), anywhere in the repo: none found (no dependency scanner ran)
- Build: `go build ./...`, `go vet ./...`, `go test ./...` green; `go test -tags acceptance -run TestSessionResume ./test/acceptance/` green.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | security | cmd/cajex/project.go:151-170 (`formatResumeProjectOutput`) | Agent names are chosen by the spawning agent (`SpawnAgent` name, only trimmed at internal/orchestrator/spawn_domain.go:79). An agent spawns a Sub-agent named `"\x1b]52;c;<base64>\x07x"` (or any CSI/OSC sequence); after a restart the Developer runs `cajex project resume shop` → the line `<id> <name> resumed` writes the raw sequence to the Developer's terminal (clipboard write, title change, screen rewrite). The `reason` of a `failed:` line (launch error text) goes out the same way. REVIEW.md Fail condition: terminal control sequences from an agent printed without `internal/utilities/terminaltext`. Fix: pass name and reason through `TerminalTextSanitizer.SanitizeLine` (as `cmd/cajex/orchestrator.go:81` does). | open |
| R1-2 | Important | | internal/agent/usecase.go:342-349 (`startWaiting` failure path) with internal/agent/resume_usecase.go:110-130 (queued resume) | Concurrency Cap 1; Project "shop" has resumable A and B. Developer resumes "shop": A resumed, B queued #1 (record now `queued`, exit reason cleared). Before A ends, B's worktree folder is removed (or Claude Code is uninstalled). A ends → `startWaiting` launches B → `launch` fails → `MarkStartFailed` records B `exited / start_failed` → `IsResumable()` is false forever; B's conversation can never be resumed through Cajex. ARCH §3.2 promises "the record is not written before the program starts, so it stays resumable" and PRD §4 says the agent "stays resumable"; that only holds on the direct path. The folder-gone check (resume_usecase.go:69) is also skipped for an agent that waits. Fix: when a queued agent that carries a Program Session fails to start, put it back to an interrupted, resumable state (e.g. the reason it had before `Resume()`) instead of `start_failed`, and/or re-check the folder before launching it. | open |
| R1-3 | Important | | internal/agent/query_usecase.go:147-160 (`RecoverAfterRestart`), internal/infrastructure/sqlite/agent_repository.go:65 (`FindActive` order) | Re-enqueue order is `created_at, id`, not the queue order. Cap 1, lead running in "shop": lead spawns Y → Y queued #1. The Developer resumes "shop": older agent X (created days ago) is queued #2. Daemon stops and starts → X is #1 and Y #2; X starts first. ARCH §3.4 ("re-enqueued agents keep QueuePosition order") and PRD §4 ("in its original order") are broken. The records carry no queue order, so it cannot be rebuilt. Fix: record when the agent joined the queue (e.g. a `QueuedAt` set by `MarkQueued`, GORM AutoMigrate) and re-enqueue by it. | open |
| R1-4 | Nit | | internal/project/usecase.go:241-247 with internal/agent/project_listener_usecase.go:22-34 (`CountActive`) | `CountActive` reads only stored records, but a Start/Resume whose program is still launching has no `starting` record yet (a start is recorded only once the program runs). The Developer starts a Root Agent in an otherwise idle "shop" and deletes "shop" while that launch is in flight → count 0 → project deleted, agents' rows deleted, then the launch completes and records a running agent whose project no longer exists (invisible in the TUI, still holding a token). Narrow, Developer-only race. Fix: also count `u.starting` / `u.resuming` / `u.running` entries of the project under `u.mutex`. | open |
| R1-5 | Nit | | internal/orchestrator/usecase.go:44-62 (`Authenticate`), internal/orchestrator/token_domain.go:53 | The token key persists across restarts (`agent-token.key`) and a token is not bound to a launch, so once an agent is resumed its pre-restart token verifies again (signature valid, agent not exited). Only a caller outside every agent's process tree can use it (`caller.AgentID` must match otherwise), and such a caller is already the Developer, so there is no privilege gain. PRD §6 says "the old one stays refused"; ARCH §6 accepts reuse. See Spec gaps. | open |
| R1-6 | Nit | | internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:232-234 | `-r <id>` / `-c` are stripped only when the first option starts with `-`. Options `["somefile", "-c"]` keep `-c` next to the `--session-id` Cajex adds, so Claude Code may continue the folder's latest conversation instead of the fixed one, and a later resume would continue the recorded (empty) session. The long forms are stripped unconditionally; the short forms should be too, or the reason for the guard written down. | open |
| R1-7 | Pre-existing | security | cmd/cajex/agent.go:215 (`agentLine`) | `cajex agent list` prints agent names raw (same agent-chosen-name scenario as R1-1). Not introduced by this diff, but the same one-line fix applies. | recorded |

Checked and not reported: `ResumeProject` is Developer-only (not in `subtreeProcedures`, cmd/cajex/daemon.go:186);
the session id and task are separate arguments, task after `--` and absent on resume; new `DeleteByProject` methods use
GORM `Where(...).Delete` with an empty-id guard; no feature package imports `internal/infrastructure`; new mocks only
call `m.Called`; TUI labels and resume notice pass `terminaltext`; `StopAll` waits for in-flight resumes
(`inFlight`); concurrent `ResumeProject` calls are guarded by the `resuming` set; `Unregister` takes the project
mutex then calls the agent repository only (no lock cycle).

### Earlier findings re-checked this round

None (first round).

### Spec gaps

- PRD §6 says a resumed agent's old Agent Token "stays refused"; ARCH §6 and the code accept it again for callers
  outside any agent tree. main-agent should either amend PRD §6 to ARCH §6's wording or require tokens bound to a
  launch (R1-5).
- PRD §4 "stays resumable" on a start failure should state that it also holds for an agent that first waited in the
  Spawn Queue, and whether the folder-gone rule applies when it finally starts (R1-2).
- PRD §4 "original order" should say it covers resumed agents queued among spawned ones (R1-3).

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: BLOCKED (round 1 of max 3)
- Open Important: R1-1, R1-2, R1-3
- Security findings, all rounds: 1 found · 0 fixed · 0 dismissed (plus 1 pre-existing)
- Pre-existing recorded: 1
