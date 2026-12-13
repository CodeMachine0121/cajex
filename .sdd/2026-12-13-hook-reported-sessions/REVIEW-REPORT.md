# Review Report — 2026-12-13-hook-reported-sessions

Rules: .sdd/REVIEW.md (last updated 2026-12-10)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-13
- Reviewer: review-agent fresh sub-session, Claude Opus 5.5 (author: Antigravity agent) — fresh context: yes
- Reviewed: `4718144..666869f` (Reviewed HEAD 666869f) · working tree clean apart from an untracked `.sdd/` file (ignored path)
- Files reviewed: 41 (ignored: 7 — `gen/**`, `.sdd/**`)
- Scanners: gosec ran (0 findings in `cmd/`, `internal/agent`, `internal/orchestrator`, `internal/infrastructure/agentprogram`) · golangci-lint ran (0 issues) · `sec_scan.py` found no other scanner installed · govulncheck runs in CI only · KEV data: 2026-12-13
- Ceiling: no local dependency scanner (no dependency changes in this diff: `go.mod` untouched); 0 outside-diff candidates. Program behaviour that cannot be verified here (Codex `resume` accepting `-c` / `--dangerously-bypass-hook-trust` after the sub-command, whether Codex sets `CODEX_THREAD_ID` in a hook's environment, OpenCode loading a `file://` plugin and the order of its `session.created` event vs. `chat.message`) was not tested against the real programs. `go build`, `go vet`, `go test ./...` green at 666869f.
- Actively exploited (KEV), anywhere in the repo: none

### Security pass — checked and holding

- **Agent Token path for `ReportProgramSession`**: `internal/orchestrator/delivery.go:181` calls `authenticate` like the other agent RPCs; `OrchestratorUseCase.Authenticate` (`internal/orchestrator/usecase.go:47-63`) refuses a token whose agent is not the calling process tree's, is unknown, exited or whose program ended. The agent id reaches `RecordProgramSession` only from `claims.AgentID` (`internal/orchestrator/usecase.go:385-391`); the request carries no agent id. `RecordProgramSession` additionally refuses an agent not in `u.running` (`internal/agent/session_report_usecase.go:17-21`). Caller Guard lists (`agentServices`, `subtreeProcedures` in `cmd/cajex/daemon.go`) are unchanged.
- **Session id before argv**: `NewProgramSessionIDVo` (`internal/agent/domain.go:97-112`) requires 1–128 chars, an ASCII alphanumeric first, then `[A-Za-z0-9._:-]`, so a reported id can never read as an option for `--resume`, `--session`, `--conversation` or `codex resume … <id>`; it is applied before the record is touched. Codex resume puts the id as its own final argv element (`internal/infrastructure/agentprogram/codex/agent_program_proxy.go:97-99`); no shell.
- **Where hooks are installed**: Claude Code — the per-agent `--settings` file only (`claudecode/agent_program_proxy.go:96-118`); Codex — `-c hooks.SessionStart=…` for the run only (`codex/agent_program_proxy.go:457`); Antigravity — the existing global `cajex` entry via idempotent `putEntry` (`antigravity/agent_program_proxy.go:144-160`); OpenCode — per-agent `opencode.json` plus `cajex-session.js` in the agent's owner-only files folder through `IPrivateFileProxy` (`opencode/agent_program_proxy.go:68-80`), removed with that folder.
- **OpenCode plugin injection**: the cajex path enters the JS as `json.Marshal` output (`opencode/agent_program_proxy.go:69-70`), which escapes quotes, backslashes, `<>&` and U+2028/2029; it is the `Sprintf` argument, not the format. The plugin spawns with an argv array (no shell), ignores every error, and filters child sessions by `parentID`.
- **Hook stdout**: `antigravity` prints exactly `{}` via a `defer` on every path after argument parsing (`cmd/cajex/report_session.go:50-52`); `claude-code`, `codex`, `opencode` write nothing to stdout — failures go to stderr and exit 0 (`cmd/cajex/report_session.go:53-95`).
- No secrets or tokens logged: `describeFailure` prints only the RPC message or socket path.

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `internal/agent/usecase.go:243-273` (program started at 243, record written at 258, agent made live only at 273); `internal/agent/session_report_usecase.go:17-21`; `internal/orchestrator/usecase.go:55-57`; `cmd/cajex/report_session.go:86-94` | The program's first hook can run before the Daemon registers the agent. Between `u.proxy.Start` and `u.running[id] = live` the record write (`records.write`, a SQLite write that can wait behind other agents' writes) runs; a hook arriving before the write gets `ErrAgentTokenInvalid` from `Authenticate` (record not found), and one arriving after it but before line 273 gets `ErrAgentNotRunning`. The CLI logs to stderr and exits 0 with no retry. **Concrete case:** a fresh Codex agent (no session fixed at launch, `ProgramSessionID` empty) fires `SessionStart` once, immediately, because Cajex passes the task as the first prompt; if that report lands in the window it is lost for good — Codex fires `SessionStart` again only on resume/clear — so after a Daemon stop the agent shows "cannot be resumed" although it had a conversation. Antigravity's first `SessionStart` + turn-0 `PreInvocation` are lost the same way, so an Antigravity agent stopped during its first (long) turn is not resumable either. The removed discovery loop covered this window; the hook design does not. Fix direction (author's choice): make the agent reportable from process start (e.g. register the live entry / accept reports for agents in `u.starting` and record once written), or have `report-session` retry `NotFound`/`FailedPrecondition`/`Unauthenticated` for a short bounded time (within the hooks' timeouts). | open |
| R1-2 | Important | | `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:107-118` (global `SessionStart`/`PreInvocation` session hook); `cmd/cajex/report_session.go:76-79`; `internal/agent/domain.go:308-314`; `internal/infrastructure/pty/process_proxy.go:45` (agents inherit the Daemon environment plus their token, and pass it to every child) | Antigravity's hooks are global and `CAJEX_AGENT_TOKEN` is inherited by everything an agent runs. Any `agy` run *beneath* a Cajex agent therefore reports its own conversation as that agent's Program Session: the `antigravity` protocol has no nesting guard (unlike Claude Code's `agent_id` and Codex's `CODEX_THREAD_ID`), the RPC carries no protocol, and `ReportProgramSession` only checks that the agent's program is Resumable. **Concrete case:** a Claude Code agent runs `agy -p "second opinion on X"` from its Bash tool → Antigravity's `SessionStart` runs `cajex agent report-session --hook antigravity` with the Claude agent's token → the Daemon replaces the Claude agent's `--session-id` with the Antigravity conversation id (valid charset, newer seq) → after a Daemon stop, resume runs `claude --resume <antigravity-uuid>`, which finds no such conversation, and the agent's real conversation is lost. The same happens for an Antigravity agent that runs a nested `agy` (the nested conversation replaces the agent's). Fix direction: send the hook protocol with the report and refuse a protocol that is not the agent's program; for same-program nesting, have Cajex mark the agent's own program process (e.g. an environment variable the program's hook sees but its tool shell's children are given a different value / the report checks it) — design call for the author. | open |
| R1-3 | Nit | | `cmd/cajex/report_session.go:72-75`; `cmd/cajex/daemon_control.go:87`; `internal/infrastructure/pty/process_proxy.go:45` | The Codex skip rule depends on `CODEX_THREAD_ID`, but agents inherit the Daemon's whole environment. If the Daemon was started from a Codex shell (where Codex sets `CODEX_THREAD_ID`), every Codex agent inherits that foreign thread id; unless Codex overwrites the variable for its hook processes (not verifiable here), every report differs from it and is skipped, so no Codex agent is ever resumable. Removing `CODEX_THREAD_ID` from the agent's environment at launch would make the rule depend only on Codex itself. | open |
| R1-4 | Nit | docs | `docs/progress.md:191-193`; `docs/progress.md` (no entry for this feature); `docs/cli.md:12,140-156` and `cmd/cajex/agent.go:26` (`agentUsage`); `.sdd/UL-MAP.md:63`; `docs/tech-stack.md:122-127` | Docs the change made wrong (zero-tech-debt policy): progress.md still lists "Session resume for Codex and Junie … add `Resumable` + `DiscoversSession` and a `FindSession`" — Codex is now done and both named seams were deleted; the Junie follow-up should point at the hook seam (ARCH §5). No progress entry records this feature (ARCH §2 promises one). `cajex agent report-session --hook <protocol>` is absent from docs/cli.md ("Acting as an agent" and the command table) and from `agentUsage`. UL-MAP "Launch Files" still says Claude Code gets "Bridge and hooks" for messages only and OpenCode "Bridge, permission rules, model" — OpenCode now also gets `cajex-session.js` and the `plugin` entry. tech-stack.md describes the Antigravity global entry as harmless because "`cajex inbox --hook` says nothing" without a token; the entry now also runs `cajex agent report-session`, which likewise does nothing (and prints `{}`). | open |
| R1-5 | Pre-existing | | `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:103-106` (inbox handler, unchanged behaviour) | The same inheritance as R1-2 already lets a nested `agy` under any Cajex agent run `cajex inbox --hook antigravity` with that agent's token, consuming (marking read) the parent agent's unread messages and showing them to the nested conversation. Not introduced by this diff; recorded so it is fixed together with R1-2. | recorded |

### Earlier findings re-checked this round

None (round 1).

### Spec gaps

- A Session Report must come from the agent's own Agent Program process, not from any program run beneath it that inherits its token (R1-2). PRD US-05 covers Claude Code sub-agents and nested Codex only; it states nothing for nested Antigravity / OpenCode / a different program under the agent.
- A program's first report, made as the program starts, must not be lost because the Daemon has not finished registering the agent (R1-1). PRD US-01/US-03 assume the first report is taken.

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
- Pre-existing recorded: 1
