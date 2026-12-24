# Review Report — Agent Wake

Rules: .sdd/REVIEW.md (last updated 2026-12-10)
Design: ARCH.md
Base branch: main

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-24
- Reviewer: Claude Opus 5.5 (Anthropic), a different model from the author — fresh context: yes (this session wrote no
  code; it also ran `/contract` first, as the lead asked, so it had read the PRD before this pass)
- Reviewed: `64b34e0..997e4da` · working tree clean (apart from the new `CONTRACT.md`)
- Files reviewed: 120 (ignored: 13 under `gen/`, `go.sum`, `.sdd/`)
- Checks run on `997e4da`: `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` — all pass. The
  acceptance suite was not re-run: it passed on `ea27d69` and no code changed since.
- Scanners: the skill's `sec_scan.py` found no SARIF scanner configured or installed (0 candidates; secret checks on
  added lines: none). `gosec ./...` (run locally, per `.sdd/REVIEW.md`): 43 issues, of which one in a changed file —
  G101 at `internal/infrastructure/agentprogram/reportcommand/report_command.go:20`, the *name* of the token variable,
  pre-existing and a false positive; the rest are in `gen/` or unchanged files. `govulncheck` runs in CI only.
  KEV data: 2026-12-24.
- Ceiling: no dependency scanner ran locally; no real Agent Program was started (all four are stand-ins in the
  acceptance suite), so behaviour that depends on Codex or OpenCode internals is judged by reading.
- Actively exploited (KEV), anywhere in the repo: none found.

### What was looked at hard

- **`VerifyHookOrigin` (`internal/agent/domain.go:370-416`).** Traced the OpenCode rule (direct child with the same
  executable), the host rule (direct child of the host, or what a `node` launcher there started) and the default rule
  against: the agent's own tool shell; a nested copy started from that shell (with and without `exec`, with and
  without an npm `node` launcher); a nested Codex below the host. Every nested copy is refused (a second program
  process, an unknown executable, or a Codex-named executable below the agent's own program). What passes is the
  agent's own program or its own tool shell — which could already call the hook before this branch. The Inbox read
  or marked is always the one the Agent Token names, and the token is bound to the calling process tree by
  `Authenticate`; no path reads or marks another agent's messages. One residual case is N-7.
- **Codex host (`cmd/cajex/codex_host.go`).** Both halves are direct children in the agent's process group, so the
  Caller decision and the group stop reach them; the socket lives in the agent's owner-only files folder, which
  `AgentLaunchPreparer.Release` removes; the server is ended when the UI ends (TERM, then KILL after 2 s) and vice
  versa; a socket path over 103 characters is refused at launch; `--no-daemon` is the fallback and the Developer's
  `--remote` / `--no-daemon` are stripped. See P-1 and N-6.
- **Races and locks.** `Deliver` and `HandOut` hold the per-agent mutex from the store read to the state change, so a
  Request at the end of a turn is either handed out by the `turn_ended` answer or wakes an idle agent. The proxy is
  called on a goroutine bounded by the Wake Wait and the Daemon's stop context. `internal/agent` always releases its
  own mutex before calling an activity listener, so the wake mutex → agent mutex order never inverts; `Outlook`
  takes the map mutex, then the agent mutex, and nobody takes them the other way. Freeze, thaw, stop and Daemon end
  were traced; the Daemon closes the waiting line in `StopBegins`, so no long-held `AwaitWake` call delays shutdown.
  No goroutine outlives its agent or the Daemon. N-2 and N-3 are the leftovers.
- **Antigravity token.** Read from the session's file when needed, put only in the child's environment
  (`antigravity_wake_proxy.go:77-83`), never on the command line, never stored; the error is redacted before it is
  logged. N-5 is an edge of that redaction.
- **What a woken agent is told.** The nudge is a fixed text; every handed-out message is headed with its kind and its
  sender's name and id; the Bridge's server instructions say a request comes from a teammate, not from the Developer,
  and approves nothing on the Developer's behalf. P-2 is the remaining hole, which predates this branch.
- **Older acceptance tests.** The changes to `agent_program_test.go`, `agent_team_harness_test.go`,
  `session_report_test.go`, `session_resume_test.go` and `main_test.go` loosen no expectation that still holds: the
  "degraded agent" case moves from OpenCode (which now gets Turn Reminders) to Junie; "one SessionStart hook" becomes
  "exactly one session-report hook, all run by this Cajex", because ARCH adds the inbox and waiter hooks there; the
  shell stand-ins learn `--version`; Codex runs below the host. One test was added (a nested Codex below the host is
  refused).

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `internal/infrastructure/agentprogram/opencode/plugin/index.js:70-96`, with `internal/orchestrator/agent_wake_usecase.go:166-179` | **A message an OpenCode agent never saw counts as read and is lost.** The Daemon marks a hand-out read when the plugin tells it a turn moment; the plugin then gives the text to the conversation with `ctx.session.synthetic`. When OpenCode refuses it, the text is held only in the plugin's memory and retried every second. Given coder's Request is handed out at tester's `session.execution.succeeded` (or `.started`) and `synthetic` throws (the session is busy, or after an OpenCode update that changes `synthetic`), when OpenCode ends before a retry succeeds — the Developer stops the agent, OpenCode crashes, the Daemon restarts and the Project is resumed — then the Request is read, tester never sees it, nobody is told, and coder waits for an answer that never comes. With a permanently refusing `synthetic`, every turn the Developer types swallows what is unread the same way, while the mark "cannot be woken" disappears. This breaks the PRD's "a Message counts as read once the agent has started working on it" and its promise that a broken update loses nothing. Suggested fix (the team's choice): for the `opencode` protocol, mark read only after the plugin confirms the text was taken (hand out without marking, then acknowledge the message ids), or let the plugin put a refused hand-out back to unread. Keeping held texts in a file does not help: the agent's files folder is removed when the agent ends. | open |
| R1-2 | Nit | | `internal/infrastructure/agentprogram/claudecode/agent_program_proxy.go:142-145`, `internal/orchestrator/agent_wake_usecase.go:90-93` | On a resumed Claude Code agent, `SessionStart` runs the inbox hook and the waiter side by side. When the inbox hook's `session_started` reaches the Daemon first and something waking is unread, the first try finds nobody waiting and is refused. With background jobs on the next check (≤ 1 s) succeeds; with `--background-jobs off` there is no retry, so given a Daemon started with background jobs off, when a Project with an unread Request is resumed, the agent is not woken until the next message arrives. ARCH accepts "one try only" with jobs off, but this race makes that one try fail often. Waiting briefly for a waiter before refusing (or retrying once inside `handOver`) would close it. | open |
| R1-3 | Nit | | `internal/infrastructure/agentwake/waitingline/waiting_line_wake_proxy.go:45-55` | If the waiting call's context ends at the same moment `Wake` releases it, `release` removes the waiter and reports success, but `Await` takes the `ctx.Done` branch and drops the text. The try then counts as failed after the Wake Wait instead of at once. Nothing is lost (the message stays unread). Draining `own` after `ctx.Done` would make `Wake` truthful. | open |
| R1-4 | Nit | | `internal/orchestrator/agent_wake_usecase.go:62-71`, `389-394` | `AgentGone` deletes an agent's state, but any later `Deliver` to the ended agent (allowed: messages to ended agents are kept) creates it again through `wakeOf`, and nothing removes it. Each ended agent that is written to keeps a small entry until the Daemon stops; `CheckTries` clones and walks them every second. Do not create state for a recipient that is not running (or delete it in `Deliver` when the recipient has ended). | open |
| R1-5 | Nit | | `internal/orchestrator/agent_wake_usecase.go:136-147` | `handOver` is a private method used by one caller (`tryLocked`) and frames no lock, against `.claude/rules/architecture.md` ("private method used by only one public method: inline it"). | open |
| R1-6 | Nit | security | `internal/infrastructure/agentwake/antigravity/antigravity_wake_proxy.go:83-85`, `internal/infrastructure/agentprogram/reportcommand/report_command.go:104` | The token is redacted from the error with `strings.ReplaceAll` *after* `ReportCommand` cut the program's complaint to 200 characters. If `agy` ever echoes the token and the cut falls inside it, the prefix of the token survives the redaction and reaches `daemon.log` through `slog.Warn("wake an agent", …)`. Not reachable with the Antigravity seen so far (it does not echo the token); graded Nit because it needs that program behaviour. Redact the complaint before it is cut, or drop the complaint from this error. | open |
| R1-7 | Nit | security | `cmd/cajex/codex_host.go:119-130` | The private Codex server gets only the `-c` overrides and the hook trust switch; the level's `-s` / `-a` / `--approve-for-me` / `--dangerously-bypass-approvals-and-sandbox` go to the UI alone. The server runs the agent's tools, so the agent keeps its Permission Level only if `codex --remote` passes sandbox and approval to the server for each conversation. Given a Codex whose server takes them from its own configuration and a Developer whose `~/.codex/config.toml` sets a looser sandbox, an agent started at `ask_every_time` would run commands with that looser sandbox. Unverified (Codex is "not yet tried", ARCH §10 lists it as open); graded Nit for that reason. Passing the level to the server as `-c sandbox_mode=…` / `-c approval_policy=…` too would make it independent of Codex's behaviour. Check this when Codex is first tried. | open |
| R1-8 | Nit | security | `internal/agent/domain.go:374-376` | A call that carries an agent's token but comes from outside its process tree (Caller source "token", e.g. a process the agent detached itself) skips the hook-origin check, so it can send turn moments and run `cajex inbox --wait`, replacing the agent's real waiter (which exits silently) — after which wakes go to the stray process and the agent is never woken. It can only affect the token's own agent, and only that agent could have started it, so it is self-harm; but requiring `FromAgentWork` for `AwaitWake` and for turn moments would close it at no cost. | open |
| R1-9 | Pre-existing | security | `internal/infrastructure/agentprogram/codex/agent_program_proxy.go:135-152` | With `--agent-wake off` a Codex agent runs without the host and without `--no-daemon`, so — per the Codex documentation ARCH §4.6 cites — it uses the user's shared background server. Commands it runs then execute outside the agent's process tree; if the Developer started that server, they run without the Agent Token and are classified as the Developer (a `.sdd/REVIEW.md` fail condition). Not introduced here (Codex ran like this before), but this branch now knows the hole and fixes it only when Agent Wake is on. Adding `--no-daemon` when Agent Wake is off closes it. | recorded |
| R1-10 | Pre-existing | security | `cmd/cajex/inbox.go:118-124` | A message body is printed unframed under a `--- <kind> from <name> (<id>) at …, message <id> ---` heading. A teammate can put a line of that exact form in its body, so the receiver sees a forged second message "from" its Parent Agent (or anyone). The format predates this branch, but waking now makes the receiver act on it without the Developer, and OpenCode now receives it as conversation text. Escape or indent body lines that start with `--- `, or frame the body with a length or a delimiter the body cannot contain. | recorded |

Status values: `open` · `fixed in round {k}` · `dismissed (see Dismissals)` · `recorded` (Pre-existing).

### Earlier findings re-checked this round

None (first round).

### Spec gaps

- PRD §4 "Seeing" says a woken agent sees the sender of each message; it does not say that one teammate's text must
  never be shown as another's (R1-10). Worth a scenario: "A message cannot pass for another sender's".

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: BLOCKED (round 1 of max 3)
- Open Important: R1-1
- Security findings, all rounds: 5 found (R1-6, R1-7, R1-8 Nit; R1-9, R1-10 Pre-existing) · 0 fixed · 0 dismissed
- Pre-existing recorded: 2
