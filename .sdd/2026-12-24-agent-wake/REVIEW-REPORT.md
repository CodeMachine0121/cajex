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

## Round 2 — PASS

- Date: 2026-12-24
- Reviewer: Claude Opus 5.5 (Anthropic), a different model from the author — fresh context: yes (no code written in
  this session)
- Reviewed: `2a1a459..d0d4a5d` (only what changed since round 1) · working tree clean
- Files reviewed: 37 (ignored: 4 under `gen/`, `.sdd/`)
- Checks run on `d0d4a5d`: `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` — all pass. The
  acceptance suite is verified on the same commit by ac-agent in parallel; this verdict is from the code.
- Scanners: as in round 1 (no SARIF scanner installed; `gosec` findings unchanged in kind). KEV data: 2026-12-24.
- Ceiling: no real Agent Program started; Codex behaviour (that its server honours `-c` level settings) is still
  untried, as ARCH §10 says.
- Actively exploited (KEV), anywhere in the repo: none found.
- Known and accepted by the lead, not graded: OpenCode ending between a hand-out and its refusal leaves those
  messages read (ARCH §10); a name can look like part of a heading, the real id follows (`docs/progress.md`).

### The refused hand-out, looked at hard

`HandOut` keeps per agent only what the **last** hook moment handed out (`agent_wake_usecase.go:191-200`); every
later moment replaces it, and `cajex_read_inbox` (moment none) never touches it.

- **Other, older or another agent's messages unread?** No. `MarkUnread` (`message_repository.go:61-69`) is limited to
  the caller's Project, the caller as recipient (both from the token) and the ids of that last hand-out; an empty
  list returns before the query. What an earlier moment handed out is not in the list (test: "what was handed out
  before stays read", "the messages of another agent stay as they are").
- **Twice?** No. The refusal itself resets the remembered hand-out, so a second refusal finds nothing.
- **Loop?** No. Each refusal is one failed try (`WithHandOutRefused`, `agent_wake_domain.go:81-94`); the third makes
  the agent `cannot be woken`, and a marked agent is not tried again by itself (test "It is refused every time": one
  notice, mark stays).
- **Race with a new hand-out?** The plugin reports the refusal inside the same serial `telling` chain, right after
  the call whose text was refused (`plugin/index.js:73-85`), and OpenCode has no other source of turn moments; the
  per-agent mutex orders it against `Deliver`. A refusal from outside the agent's work is ignored
  (`agent_wake_usecase.go:180-186`).
- **Freeze?** OpenCode's second process (where the plugin runs) is not stopped by a freeze, so a refusal may arrive
  while frozen: the messages become unread and the try counts no time until the thaw, when `CheckTries` goes on
  (`isReachable`). Nothing is handed out while frozen (`takeLocked`).
- **Stop?** A refusal after the agent has ended fails the hook-origin check (no live agent) before anything changes.
- **Error path.** If `MarkUnread` fails, the remembered hand-out is restored, so a retried refusal still works.

### Earlier findings re-checked this round

| ID | Was | Now | Evidence |
|----|-----|-----|----------|
| R1-1 | open (Important) | fixed | Refused text is unread again at once: `agent_wake_usecase.go:191-212`, `plugin/index.js:80-83`; edges `TestAgentWake_ARefusedHandOutIsNotLost` covers next hand-out, end + restart + resume, and refusal every time. The residual window is accepted (ARCH §10). |
| R1-2 | open | fixed | `waiting_line_wake_proxy.go:16-18,81-95`: a wake waits up to 2 s for a waiter to join. See R2-2 for the one side effect. |
| R1-3 | open | fixed | `waiting_line_wake_proxy.go:20-34`: unbuffered hand-over, `end` reports `true` only when the waiter took the call; a waiter that has gone makes `Wake` fail truthfully. `end` blocks with the line's mutex held, but only until the waiter's `select` takes the call or its context ends; the waiter takes no lock before that, so there is no deadlock. |
| R1-4 | open | fixed | `agent_wake_usecase.go:90-100`: a message to an ended agent that has no wake state is stored without creating any. |
| R1-5 | open | fixed | `handOver` inlined into `tryLocked` (`agent_wake_usecase.go:144-166`). |
| R1-6 | open | fixed | `report_command.go:56-60,106-111`: the secret is replaced before the complaint is cut; Antigravity passes its token with `WithSecret` (`antigravity_wake_proxy.go:82`). |
| R1-7 | open | fixed | `codex/agent_program_proxy.go:39-58,160-163`: the host passes each level to the server as `-c sandbox_mode` / `approval_policy` / `approvals_reviewer`; the UI gets `approvals_reviewer="user"` at the asking levels, and the Developer's `approvals_reviewer` / `default_permissions` overrides are dropped. `codex_host.go:42-47,134` puts them after the UI's own `-c`, so they win. Effective only if Codex honours them (untried). |
| R1-8 | open | fixed | `agent_wake_usecase.go:180-186,290`: from outside the agent's work a turn moment is read as a plain read, a refusal does nothing, and `AwaitWake` is refused. |
| R1-9 | recorded (Pre-existing) | fixed | `codex/agent_program_proxy.go:136-142`: with Agent Wake off Codex runs with `--no-daemon` (behind `resume`), and the Developer's own `--no-daemon` is dropped in every case. |
| R1-10 | recorded (Pre-existing) | fixed | `team_output.go:104-111`: every body line is indented, with `\r\n`, `\r`, `\v`, `\f`, NEL, LS and PS all turned into line breaks first; names and excerpts go through `SanitizeLine` (control characters removed, `\n` / LS / PS → space). Applied to the hook text and `cajex messages`. Test `TestAgentWake_AMessageCannotPassForAnotherSenders` (4 programs + the Developer's view). |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R2-1 | Nit | | `internal/orchestrator/agent_wake_usecase.go:202-212`, `internal/orchestrator/agent_wake_domain.go:81-94` | A refusal of a hand-out made at `turn_began` counts as a failed try although OpenCode's run goes on. Given the refusal is passing (OpenCode refuses `synthetic` once, then the run continues for minutes), the next tries' nudges join the running run, no new `session.execution.started` comes, and after two more Wake Waits lead gets "tester cannot be woken" while tester is working. At the end of the run `turn_ended` hands the messages out and clears the mark, so nothing is lost; the notice is false. ARCH §7.4 chose "it counts as a failed try"; consider leaving the state `working` when the refused hand-out was made at `turn_began`, so the turn's end hands them out. | open |
| R2-2 | Nit | | `internal/infrastructure/agentwake/waitingline/waiting_line_wake_proxy.go:81-95` | The 2 s wait for a waiter does not look again at whether the agent is still idle. Claude Code arms a new waiter at every `UserPromptSubmit`, so given an idle Claude Code agent with no waiter in line (just started or resumed) when a wake begins, if the Developer submits a prompt within those 2 s, the waiter armed by that turn is released inside the turn (ARCH §2: a release while the agent works puts the nudge into the running turn). The Request is still handed out by that turn's hook, but the agent then has no waiter until its next turn, so the next wake fails three times and the agent shows `cannot be woken`. Narrow window. Releasing only a waiter that was already in line when the try began, or checking the agent's wake state before releasing, would close it. | open |

No Important finding. No security finding this round.

### Spec gaps

- Still open from round 1: "A message cannot pass for another sender's" is tested but is not a PRD scenario.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: PASS (round 2 of max 3)
- Open Important: none (R1-1 fixed in round 2)
- Security findings, all rounds: 5 found (R1-6, R1-7, R1-8, R1-9, R1-10) · 5 fixed · 0 dismissed
- Pre-existing recorded: 2 (both fixed in round 2)
- Open Nits: R2-1, R2-2
