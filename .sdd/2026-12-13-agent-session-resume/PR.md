<!-- Title: feat: resume a project's agents after a restart and delete projects from the TUI -->

## Risk: High

- Touches Sensitive paths — `internal/agent/**` (launch, Spawn Queue, stop, restart recovery, resume),
  `internal/orchestrator/**` (launch preparer, Agent Token issue per launch, project cleanup),
  `cmd/cajex/daemon.go` (wiring, restart recovery).
- More than 800 changed lines — 85 files, +4725 / −273 outside `gen/`, `go.sum`, `.sdd/`
  (about 1260 of them acceptance tests).
- Public interface changed — `proto/cajex/agent/v1/agent.proto`: new `ResumeProject` RPC, `Agent.resumable`,
  `EXIT_REASON_DAEMON_STOPPED`, `ResumeOutcome`.
- Data schema changed — `agents` gains `program_session_id` and `queued_at` (GORM `AutoMigrate`, additive).
- Reads another program's private store — Antigravity's `conversation_summaries.db`, read-only.
- Owners required: none found (no code-owners file).
- Override: `CONTRACT.md` keeps two 🟠 rows (resume skips an agent whose folder is gone, and Delete Project), where
  the automated judge returned low-confidence "mis-asserted/shallow" and the reviewer re-read and disagreed (the tests
  assert every part of the oracle). Shipped on the reviewer's reading.

## Summary

After the Daemon is stopped or the machine restarts, agents that were active come back as **resumable** when their
Agent Program can return to a conversation (Claude Code, OpenCode, Antigravity). The Developer resumes a whole Project
with one action — `cajex project resume <project>`, `ctrl+r` in the Project Switcher, or the offer the Terminal UI shows
when a Project with resumable agents is opened — and every resumable agent continues its own conversation as the same
agent (same id, name, folder, role, parent and Spawn Depth), parents before Sub-agents, queueing beyond the Concurrency
Cap; agents that cannot be resumed are skipped and reported with the reason. Agents that were waiting in the Spawn
Queue wait again in their original order. The Developer can also delete a Project from the Terminal UI (`ctrl+d`,
typed-name confirmation); it is refused while the Project has active agents, closes an open Project first, and forgets
its agents, messages and agent-worktree links while its folder and worktrees stay untouched.

## Changes

| Area | What changed | Lines |
|---|---|---|
| Agents (`internal/agent`) | Program Session recorded per agent; `daemon_stopped` exit reason; restart recovery (interrupt or re-queue in queue order); `ResumeProject`; session discovery loop; active-agent count and project cleanup | +1532 / −102 |
| Agent Programs (`internal/agentprogram`, `internal/infrastructure/agentprogram`) | `Resumable` / `DiscoversSession` capabilities; Claude Code `--session-id`/`--resume`, OpenCode `--session ses_…`, Antigravity snapshot + `FindSession` + `--conversation`; session options stripped from the Developer's options | +723 / −65 |
| Orchestrator (`internal/orchestrator`) | session id and resume flag through the launch preparer; `FindSession` pass-through; forget a Project's messages and agent-worktree links | +142 / −6 |
| Projects (`internal/project`) | Unregister refuses active agents, closes an open Project, tells listeners | +118 / −26 |
| Store, files (`internal/infrastructure/sqlite`, `filesystem`) | delete by project, `queued_at`, folder-exists proxy | +126 / −4 |
| CLI (`cmd/cajex`) | `cajex project resume`; `agent list` shows `daemon stopped` / `resumable`; names sanitised | +129 / −21 |
| Terminal UI (`tui`) | resume offer, switcher `ctrl+r` / `ctrl+d` with typed-name confirmation, resumable / cannot-be-resumed labels | +668 / −31 |
| Protocol (`proto`) | `ResumeProject`, `resumable`, `daemon_stopped` | +28 |
| Acceptance tests (`test/acceptance`) | 36 scenarios for US-01 … US-05; stand-ins run script files | +1259 / −18 |

## Testing

- `go build ./... && go vet ./...` on `3876482`: OK.
- `go test ./...` on `3876482`: 42/42 packages ok.
- `golangci-lint run` on `3876482`: 0 issues.
- `go test -tags acceptance ./test/acceptance/...` on `d25a54c` (only `.sdd/` commits since) by the acceptance agent:
  whole suite ok; feature scenarios 36/36 pass (US-01 7, US-02 12, US-03 3, US-04 7, US-05 7) — `AC-REPORT.md`.
- Spec conformance: 45/50 clauses conform, no violations or gaps; 3 partial (non-functional, no test), 2 disputed 🟠
  (see Risk) — `CONTRACT.md`.
- Independent review: 5 rounds by Claude Code (author: Antigravity); 5 Important found (R1-1, R1-2, R1-3, R3-1, R3-2), all
  fixed; the token question R1-5 settled in the spec; every Nit fixed; final round PASS on `d25a54c` — `REVIEW-REPORT.md`.
- Manually verified on 2026-12-13: OpenCode 2.3.2 accepts and creates a Cajex-chosen `ses_…` session; Antigravity's
  store lists conversations with their folders.

## How to revert

Revert the branch's commits (or reset `main` to the commit before them). The schema change is additive (two nullable
columns), so the old code keeps working on a migrated store; agents recorded `daemon_stopped` read as an unknown exit
reason in old clients. Nothing outside the Cajex store is written (Antigravity's store is only read).

## Where to look first

1. `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:249-339` (~90 lines) — `FindSession`:
   a conversation goes to an agent only when it is the one possible owner; check it can never hand one agent's
   conversation to another (fixes R3-1, R3-2).
2. `internal/agent/resume_usecase.go:14-139` (~125 lines) — `ResumeProject`: parents first, queue beyond the cap,
   double-resume guard, a failed resume stays resumable (fixes R1-2).
3. `internal/agent/usecase.go:374-470` (~95 lines) — `startWaiting` and `discoverSession`: queued resumes, the
   discovery goroutine's lifetime and record writes.

## Known issues (not introduced here)

- None open. Follow-ups (scheduled work, not debt): resume for Codex and Junie; per-agent resume; optional automatic
  resume when a Project opens.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
