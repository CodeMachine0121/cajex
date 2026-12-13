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

## Round 2 — PASS

- Date: 2026-12-13
- Reviewer: Claude Opus 5.5 (Claude Code, Anthropic) — fresh context relative to the author (Antigravity); same reviewer session as round 1
- Reviewed: `10afc96..980eb95` (fixes a9fad56, 2ca9246, acbef56; spec b143f80; AC record 980eb95) · working tree clean
- Files reviewed: 16 (ignored: 3 — `.sdd/**`)
- Scanners: no SARIF scanner installed · built-in secret check: 0 candidates (round 1 run; this round adds no dependency or credential) · KEV data: 2026-12-13
- Ceiling: no dependency or SAST scanner ran locally (CI runs `govulncheck`)
- Build: `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` (0 issues) green at `980eb95`; AC 29/29 per AC-REPORT.md at `980eb95`.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Nit | | internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:122-126 | The proxy keeps `-c` when the Developer's options start with `sh -c` — a branch that exists only because acceptance and CLI tests (test/acceptance/orchestrator_test.go:301, :819, agent_test.go:109, cmd/cajex/agent_test.go:117) start "claude" with `sh -c <script>`. Production code now carries test knowledge, and a real Claude Code agent started with options `sh -c …` keeps a `-c` (continue the folder's latest conversation) next to the `--session-id` Cajex adds. **Answer to the lead: not acceptable; change the stand-in, not the proxy.** E.g. write the script to a file in `t.TempDir()` and pass `sh <file>` (or let the Claude Code stand-in run `$CAJEX_TEST_SCRIPT`), then drop the guard so `-c` is always stripped. | open |
| R2-2 | Nit | | .sdd/2026-12-13-agent-session-resume/PRD.md §6 (b143f80); ARCH.md §6; BRIEF.md Assumption 11 | The amended rule says a pre-restart token is usable again "only from inside that agent's own process tree". internal/orchestrator/usecase.go:51 only compares when `caller.AgentID != ""`; a process outside every agent tree (the Developer's own shell) presenting the old token is accepted too. No privilege gain (that caller is the Developer), but the spec states something the code does not do. Reword to "only for the same agent, and never from another agent's process tree". (BRIEF numbering also goes 9, 11, 10.) | open |

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open | fixed | cmd/cajex/project.go:175-190 sanitizes id, name and reason with `TerminalTextSanitizer.SanitizeLine` before every line |
| R1-2 | open | fixed | internal/agent/usecase.go:357-372: a resuming agent (Program Session set) re-checks its folder and, on any start failure, is `MarkInterrupted` (resumable) instead of `start_failed`; the next queued agent is tried. Tests resume_usecase_test.go:176, :201 |
| R1-3 | open | fixed | `Agent.QueuedAt` persisted (entity.go:24, AutoMigrate); `MarkQueued(now)` under `u.mutex` with strictly increasing `nextQueuedAtLocked` (usecase.go:136); `RecoverAfterRestart` sorts by `CompareQueueOrder` (query_usecase.go:169) and restores `lastQueuedAt`. Probe via `go test -overlay` (worktree untouched): SQLite keeps nanoseconds, so the 1 ns tie-break survives. Test project_listener_usecase_test.go:32 |
| R1-4 | open | fixed (narrowed) | `CountActive` takes `max(stored, queue live + waiting)` (project_listener_usecase.go:22-38); an admitted launch now counts. A Start still between `projects.Get` and `queue.Admit` is not counted; that window is a few instructions and Developer-only. No lock cycle: `projects.Get` is never called under `u.mutex`. |
| R1-5 | open | fixed (spec settled) | PRD §6 amended (b143f80) to ARCH §6; wording nit R2-2 |
| R1-6 | open | fixed, replaced by R2-1 | short `-r`/`-c` now stripped after positional words (test "somefile -c -r old-4"); the new `sh -c` exception is R2-1 |
| R1-7 | recorded | fixed | cmd/cajex/agent.go:217-221 sanitizes name and model |

### Spec gaps

- PRD §6 / ARCH §6 / BRIEF #11 token wording (R2-2).

---

## Round 3 — BLOCKED

- Date: 2026-12-13
- Reviewer: Claude Opus 5.5 (Claude Code, Anthropic) — fresh context relative to the author (Antigravity); same reviewer session as rounds 1–2
- Reviewed: `5071349..cdea325` (f963624, 595739b, b9516f1, 18f7742, b8807c8, 34ab1c5, cdea325) · working tree clean
- Files reviewed: 29 (ignored: 5 — `.sdd/**`)
- Scanners: no SARIF scanner installed · built-in secret check not re-run (no credential-shaped additions seen; no new dependency — `glebarez/sqlite`, `gorm`, `crypto/rand` already in use) · KEV data: 2026-12-13
- Ceiling: no dependency or SAST scanner ran locally (CI runs `govulncheck`)
- Build: `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` (0 issues) green at `cdea325`; AC 34/34 per AC-REPORT.md at `34ab1c5`.
- Probes: two throwaway tests run through `go test -overlay` (files in the reviewer's scratch folder; nothing added to the worktree) reproduce R3-1 and R3-2.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Important | | internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:228-285 (`FindSession`) with internal/agent/usecase.go:415-456 (per-agent polling) | Two Antigravity agents share a folder (the team's usual shared worktree): lead spawns tester, then coder, both into the same worktree. Both snapshots predate both conversations. Coder's conversation `C` is recorded first; tester's 2-second tick happens to come before coder's → tester's candidates are `{C}` (new, matching, unclaimed) → tester is handed `C`; when tester's own `T` appears, coder is handed `T`. **Reproduced** (probe: `tester polls first: found conv-of-coder`, `coder polls next: found conv-of-tester`). After the next restart, resuming the Project puts coder into tester's conversation and vice versa — silently, as "resumed". The candidate set only excludes what *this* agent saw and what was already claimed; it never asks whether another agent still waiting for its conversation in the same folder could own the new one. Fix: a new conversation may be given only when exactly one agent awaiting discovery in that folder could own it (started before it appeared and still without a session); otherwise mark it contested and answer `ambiguous` for every such agent. Add a proxy test with two pending agents in one folder. | open |
| R3-2 | Important | | internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:187-200 (`Prepare` snapshot) | When reading Antigravity's store fails at `Prepare` (store busy while another agy process writes, unreadable file, schema hiccup), the error is dropped and an **empty** snapshot is stored. On a later successful read every existing conversation of that folder counts as new: with one older conversation there (the Developer used `agy` in that folder yesterday) the agent is handed the Developer's own conversation and a resume continues it. **Reproduced** (probe: `after a read error at Prepare: found developers-old-conversation`). PRD §4 BR-1 says a conversation is found only when it "appears after the start". Fix: on a read error do not record a snapshot (or record "unknown"), and have `FindSession` answer `ambiguous`/not discoverable for an agent without a snapshot; a missing store file can stay an empty snapshot. | open |
| R3-3 | Nit | | internal/agent/usecase.go:427-433 with antigravity/agent_program_proxy.go:233-236 | An unreadable Antigravity store makes `FindSession` log a warning and answer `not_yet`, and the loop asks again every 2 s for up to 10 minutes: ~300 identical warnings per Antigravity agent. Log once per agent (or back off). | open |

Checked and not reported: the discovery goroutine is started only after the agent is registered, is cancelled and
awaited by the exit waiter before `MarkExited` is staged, and writes its record under `u.mutex` staging, so its write
and the exit write keep their order (no race with `orderedRecords`); `StopAll` ends it through the agents' waiters; a
resumed agent (session set) never starts discovery. The store is opened `mode=ro` through GORM with a two-column model
(no SQL strings, no writes); the path is `<home>/.gemini/antigravity-cli/conversation_summaries.db` with a constant
suffix (no caller-controlled path parts beyond HOME, which `Prepare` already used for writing before this diff); a
missing file is an empty list, other errors become `not_yet`. OpenCode session ids use `crypto/rand` via `rand.Int`
over a 62-letter alphabet (unbiased, 26 chars, `ses_` prefix). Session ids are passed as separate arguments after
`--session` / `--conversation`; on resume no task (`--prompt` / `-i=`) is added. Option stripping covers `--session`,
`-s`, `--continue`, `-c`, `--fork` (OpenCode) and `--conversation`, `--resume`, `-r`, `--continue`, `-c` (Antigravity),
Go-flag spellings included. R2-1 (claudecode `-c` always stripped; stand-ins run script files) and R2-2 (token
wording; BRIEF numbering) are fixed.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R2-1 | open | fixed | f963624 removes the `sh -c` exception (`-c` always stripped); 18f7742 runs stand-in scripts from files (test/acceptance/main_test.go, agent_test.go, orchestrator_test.go; cmd/cajex/stand_in_test.go) |
| R2-2 | open | fixed | 595739b / b9516f1: PRD §6, ARCH §6 and BRIEF #11 now say "never from another agent's process tree"; BRIEF assumptions in order |

### Spec gaps

- PRD §4 BR-1 (Antigravity): "exactly one new conversation for the agent's folder appears after the start and no other
  agent claimed it" lets one agent take a conversation that belongs to another agent still waiting in the same folder
  (R3-1). Suggested wording: "…and no other agent waiting for its conversation in that folder could own it; otherwise
  none of those agents can be resumed." Add a US-05 scenario: two Antigravity agents in one folder whose conversations
  appear one after the other are not given each other's conversation.
- State that a conversation that cannot be checked against the store at the agent's start is never taken (R3-2).

---

## Round 4 — PASS (US-05 scope round 1)

- Date: 2026-12-13
- Reviewer: Claude Opus 5.5 (Claude Code, Anthropic) — fresh context relative to the author (Antigravity); same reviewer session as rounds 1–3
- Round numbering: main-agent restarts the count for the owner-added US-05 scope (BRIEF Assumption 12); this is round 1 of that scope
- Reviewed: `c3c461d..ef3e4cc` (f5d13e7, 6c50800, ef3e4cc) · working tree clean
- Files reviewed: 4 (ignored: 3 — `.sdd/**`)
- Scanners: none installed · no new dependency · KEV data: 2026-12-13
- Build: `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` (0 issues) green at `ef3e4cc`; AC 36/36 per AC-REPORT.md at `6c50800`.
- Probes: the round-3 overlay probes now return `ambiguous` for both shared-folder agents (R3-1) and for the agent whose snapshot read failed (R3-2).

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R4-1 | Nit | | internal/infrastructure/agentprogram/antigravity/session_store.go:53 | A missing `conversation_summaries` table is recognised by matching the driver's error text `"no such table"`. If a driver upgrade rewords it, a store without the table becomes a read error and every Antigravity agent started then is not resumable (fails safe, but silently). Check the table with GORM's `Migrator().HasTable` before the select instead. | open |

Checked and not reported: `FindSession` re-reads the agent's entry under the mutex after the unlocked store read, so a
`Release` in between answers `ambiguous` instead of touching a deleted entry; contender state (`ambiguous`, `loggedErr`)
is only changed under the mutex; contenders are matched on the same home and canonical folder; an agent whose 10-minute
discovery timed out stays a contender until it ends, which keeps a later agent in that folder from taking a
conversation that may still be the first one's (fail safe, as PRD BR-1 now requires); the read-error warning is logged
once per agent (R3-3).

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R3-1 | open | fixed | antigravity/agent_program_proxy.go: a candidate is handed out only when no other waiting agent in the same home and folder lacks it in its snapshot; otherwise all candidates are claimed as contested and every contender is marked ambiguous. Probe: both agents `ambiguous`. AC SR:1033, proxy tests in ef3e4cc |
| R3-2 | open | fixed | `Prepare` stores no entry when the snapshot read fails (a missing file or table is still an empty snapshot); `FindSession` answers `ambiguous` for an agent without an entry. Probe: `ambiguous`. AC SR:1055 |
| R3-3 | open | fixed | read error logged once per agent (`loggedErr`) |

### Spec gaps

None new; f5d13e7 added the rule and two scenarios the round-3 spec gaps asked for.

---

## Round 5 — PASS (US-05 scope round 2)

- Date: 2026-12-13
- Reviewer: Claude Opus 5.5 (Claude Code, Anthropic) — fresh context relative to the author (Antigravity); same reviewer session as rounds 1–4
- Reviewed: `8672c61..d25a54c` (d25a54c only; `session_store.go`) · working tree clean
- Files reviewed: 1 (ignored: 0)
- Scanners: none installed · no new dependency
- Build: `go build ./...`, `go vet`, `go test` and `golangci-lint run` on the antigravity package green at `d25a54c`; the round-3 overlay probes still answer `ambiguous` for both shared-folder agents and for the failed snapshot. Acceptance re-run is in progress by ac-agent (not yet recorded in AC-REPORT.md at review time).

### Findings

None.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R4-1 | open | fixed | session_store.go:50-56: `Migrator().GetTables()` runs first, so an unreadable or corrupt store is still returned as an error (`HasTable` alone would hide it as "no table" and reopen R3-2); `HasTable(&conversationSummary{})` then decides "no table → empty list" without matching driver text. Both only read `sqlite_master`; the connection stays `mode=ro`. |

### Spec gaps

None.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 5 overall; round 2 of the US-05 scope per BRIEF Assumption 12) at `d25a54c`
- Open Important: none
- Open Nit: none
- Security findings, all rounds: 1 found · 1 fixed · 0 dismissed (plus 1 pre-existing, fixed)
- Pre-existing recorded: 1 (R1-7, fixed in round 2)
