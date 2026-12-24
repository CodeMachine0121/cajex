# Agent Wake — Architecture Design

**Status:** Confirmed (2026-12-24)
**Source PRD:** `.sdd/2026-12-24-agent-wake/PRD.md`
**Tech context:** Go daemon + CLI + TUI · package by feature · Connect-RPC over a Unix socket · MCP bridge · GORM/SQLite

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** the Daemon wakes an idle agent when something that wakes lands in its Inbox, whichever of the four
  Agent Programs it runs, and nothing counts as read before the agent has begun to work.
- **Guiding principle:** **a wake is only a nudge.** It says "something arrived"; the content is always handed out by the
  inbox hook at the beginning of the turn, which is also what marks it read. So a wake that gets lost loses nothing, no
  third state between unread and read is needed, and a way of waking has exactly one job.

---

## 2. Approach Decision

| | Lowest cost | Best practice |
| :--- | :--- | :--- |
| **Approach** | Waking inside `OrchestratorUseCase`, a `switch` over the Agent Program | Own use case; shared rules in a Domain Model; how to wake is a Strategy (`IAgentWakeProxy`) chosen by Agent Program |
| **Touches** | Messages, inbox command, four launch proxies | The same, plus the use case, the Domain Model and three wake proxies |
| **Costs** | A 446-line use case also learns connection details; due when a fifth program comes or one changes | More new files. The risk to existing behavior (when a Message counts as read) is the same |

- **Chosen:** Best practice, with Codex included (owner, 2026-12-24).
- **Not chosen because:** the four programs need three different ways of waking, and each maker changes its own at its
  own pace. That is the axis of change; the rules about who is woken and when are not.
- **Also rejected:**
  - Typing into the terminal: would send or destroy a half-typed text and could answer a permission question.
  - Agents polling in the background: every check costs a turn, and it depends on each agent remembering to do it.
  - Claude Code Channels: a research preview.
  - A new wake limit: the owner decided the Request / Reply / Note rules end conversations.

### Evidence gathered on 2026-12-24 (owner's machine)

| Program | Finding |
| :--- | :--- |
| Claude Code 2.1.357 | An `asyncRewake` hook that exits 2 wakes an idle session within a second, any number of times, and fires `UserPromptSubmit`. A half-typed text stays. A waiter armed on `SessionStart` survives Esc in the first turn. |
| Claude Code | Releasing a waiter **while the agent works** puts the text into the running turn and the answer was missing: never release then. |
| Claude Code | The hook `timeout` is enforced and ends the waiter silently. Values of 2,000,000 s and more were accepted; the waiter was only watched for about a minute. |
| Claude Code | Esc fires `Interrupt`, not `Stop` (documented from 2.1.335). |
| Antigravity 1.6.3 | `agy agentapi send-message` wakes an idle session, also after Esc; a half-typed text stays; `PreInvocation` runs with `invocationNum` 0 as for a normal turn. |
| Antigravity | Hooks and MCP servers do **not** get the address and token. Each session writes them to `~/.gemini/antigravity-cli/daemon/cli_<port>.json` (folder 0700, file 0600) with its `pid`, which is the process Cajex started. Keys used: `pid`, `httpPort`, `csrfToken`. |
| Antigravity | Sending to a conversation that does not exist also reports success, so only the beginning of a turn proves a wake. |
| Antigravity | Esc fires no hook, and the conversation metadata shows no working / idle state. The screen stands still within 2 s after Esc or Ctrl-C; Esc on a permission question really ends the turn. A resumed session fires no hook until it is woken. |
| OpenCode 2.3.2 | A v2 plugin (`export default {id, setup(ctx)}`, a **folder** named under `plugins`) loads in `--standalone`; `ctx.session.synthetic` starts work in an idle session; a half-typed text stays; `session.execution.started / succeeded / failed` are reported. Text given with `synthetic` just after `execution.started` joins the same run. |
| OpenCode | **Cajex's present plugin does not load on 2.3.2**: it is a single file ("configured plugin path must be a directory"). The `mcp` and `permission` forms Cajex writes still work. Hooks and plugins run in a second OpenCode process, a direct child of the one Cajex started. Starting or resuming with `--session` and no prompt fires no session event. |
| Codex | Not installed, documentation only. `codex queue --thread <id> --message <text>` queues a text for a session and takes `--remote unix://PATH`. The CLI uses a shared background server unless told otherwise. |

---

## 3. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/orchestrator` | **Modify / Add** | Message kinds, replies, handing out by turn moment, the wake use case and its Domain Model |
| `internal/infrastructure/agentwake/{waitingline,antigravity,codex}` | **Add** | The three ways of waking |
| `internal/infrastructure/agentprogram/{claudecode,codex,opencode,antigravity}` | **Modify** | Hooks for turn moments and for the waiter; new OpenCode plugin; private Codex server |
| `internal/agent` | **Modify** | Tell listeners about thaw and interrupt keys; process id for waking; hook origin below the Codex host |
| `internal/agentprogram` | **Modify** | Capability table: can it be woken, was it tried, minimum version; OpenCode gets Turn Reminders |
| `internal/daemon`, `internal/job`, `cmd/cajex` | **Modify / Add** | Two settings, one job, hook moments, `cajex inbox --wait`, the Codex host, wiring |
| `proto/cajex/orchestrator/v1`, `agent/v1`, `agentprogram/v1` | **Modify** | Added fields and one procedure; no field is renumbered |
| `tui/` | **Modify** | `cannot be woken`, message kinds, program list |
| `docs/tech-stack.md` (amendment 1), `docs/agent-programs.md`, `docs/progress.md`, `CLAUDE.md`, `.sdd/PLAYBOOK.md`, `.sdd/UL-MAP.md`, `architecture/go-package-by-feature.md` | **Modify** | They say an idle agent is never woken, or list packages |
| Message Rate Limit, Kill Switch, Spawn Queue, Permission Levels | **Not touched** | Waking uses them as they are |
| Junie launch | **Not touched** | Out of scope; only its capability row says it is not woken |
| `Type` (typing to an agent) | **Not touched** | Waking must never go through the terminal |

---

## 4. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `AgentWakeUseCase` (`agent_wake_usecase.go`) | UseCase | Owns every Inbox: puts messages in, hands them out, and wakes the receiver when due | `IMessageRepository`, `IAgentRunner`, `IAgentWakeProxy` by kind, `IWaitingLine` | US-01, 02, 05, 06, 07 |
| `AgentWakeDomain` (`agent_wake_domain.go`) | Domain Model | One agent's wake state and its legal changes; three failed tries | — | US-02, US-05 |
| `IAgentWakeProxy` (`repository.go`) | Strategy interface | `Wake(ctx, WakeAgentDto) error`: hand the nudge to one agent. `nil` means handed over, **not** that the agent works | — | US-04 |
| `IWaitingLine` (`repository.go`) | Interface | `Await(ctx, agentID) (WakeCallVo, error)`: hold a waiting call until the agent is to be woken | — | US-01 |
| `WaitingLineWakeProxy` | Proxy | Claude Code and OpenCode: releases the call the agent's own waiter holds open. Implements both interfaces | — | US-04 |
| `AntigravityWakeProxy` | Proxy | Finds the session's connection file by process id and runs `agentapi send-message` | the agent's own `agy` | US-04 |
| `CodexWakeProxy` | Proxy | Runs `codex queue --remote unix://<agent's socket>` | the agent's own `codex` | US-04, US-08 |
| Codex host (`cmd/cajex/codex_host.go`) | Sub-command | Runs one agent's private Codex server and its terminal UI, and ends both together | — | US-04, US-08 |
| `AgentWakeJob` (`internal/job`) | Background job | Calls `FollowUpTries` at the check interval | `IAgentWakeChecker` | US-05 |
| `AgentWakeSettingsDomain` (`internal/daemon`) | Domain Model | On / off, how long to wait for a woken agent to begin, check interval | — | US-07 |

### 4.1 `AgentWakeUseCase`

| Method | Called by | What it does |
| :--- | :--- | :--- |
| `Deliver(ctx, MessageDomain) error` | `SendMessage`, `ReportResult`, Quiet Notice | Stores the message, then wakes the receiver if due. The only place that creates a Message |
| `HandOut(ctx, claims, HandOutDto{Origin, Moment}) ([]InboxMessageDto, error)` | `ReadInbox` | Records the turn moment and returns what the agent is to see now, marking it read |
| `Await(ctx, claims, origin) (WakeCallVo, error)` | `AwaitWake` | Verifies the hook origin, then waits in the `IWaitingLine` |
| `Outlook(agent.AgentDto) WakeOutlook` | lists, `SendMessage` | `woken`, `not_woken` or `cannot_be_woken` |
| `FollowUpTries(ctx) error` | `AgentWakeJob` | Ends tries that took too long and starts the next |
| `AgentThawed`, `AgentCameToRest`, `AgentGone` | `internal/agent` | Consider waking again; treat as idle; forget the agent |

`Deliver` and `HandOut` hold the same per-agent lock from reading the store until the state has changed. That closes the gap
at the end of a turn: either the ending turn's `HandOut` sees the message, or the agent is already idle when `Deliver`
looks. The proxy is called after the lock is released.

### 4.2 `AgentWakeDomain`

| State | Entered when | A waking message arrives |
| :--- | :--- | :--- |
| `working` (also: starting with a Task) | a turn begins | nothing; it is seen at the end of the turn |
| `idle` | a turn ends with nothing to hand out; interrupted; session starts without a Task or is resumed | wake |
| `waking` (try 1–3, since when) | a wake was handed over or is being tried | nothing; the running try covers it |
| `cannot_be_woken` | the third try failed | tried anew, three tries; the mark stays until a turn begins |

- A try fails when the proxy returns an error or no turn begins within the Wake Wait. The next follows at the next check.
- A begun turn, from any cause, clears tries and mark.
- Time in which the Project is frozen does not count; a frozen agent is not woken.
- An agent that ends while being woken is forgotten: no failed try, its messages stay unread.
- The mark appears → the Parent Agent, if it has one that has not ended, gets one `wake_failure_notice`. A later series of
  tries that fails while the mark still stands sends no second notice.
- State lives in memory. After a restart it is rebuilt when resumed agents report their session start.

### 4.3 Message rules (`MessageDomain`)

- Kinds: `message` (stored value kept; read as **Request**), `reply`, `note`, `result_report`, `quiet_notice`,
  `wake_failure_notice`.
- New columns on `Message`, by AutoMigrate: `ReplyToMessageID string`, `WakesRecipient bool`. `WakesRecipient` is decided once, on creation:

  | Kind | `WakesRecipient` |
  | :--- | :--- |
  | Request, Result Report, Quiet Notice, wake failure notice | true |
  | Reply | true only if the answered message is a Request |
  | Note | false |

- A Reply must answer a message whose recipient is the sender, and goes to that message's sender.
- Only a Request counts as work given: `RememberWorkGiven` and the `FindLastBetween` look-up of Quiet Notices use that kind alone.
- Messages unread from before the upgrade have `WakesRecipient = false`: they are seen at the next turn but wake nobody.

### 4.4 Turn moments

`HandOut` treats the moment as follows. The hook command derives it from the program's own event name.

| Moment | Handed out | State afterwards |
| :--- | :--- | :--- |
| none (`cajex_read_inbox`, plain `cajex inbox`) | everything unread | unchanged |
| `session_started` | nothing | `idle` without a Task or when resumed; otherwise unchanged |
| `turn_began` | everything unread | `working` |
| `turn_ended` | everything unread **if any of it wakes**, and the agent is told to go on; else nothing | `working` if handed out, else `idle` |
| `interrupted` | nothing | `idle` |

A Note alone therefore no longer keeps a finishing agent going. This holds with Agent Wake on or off.

### 4.5 How each program is wired

| Program | Turn moments | Wake |
| :--- | :--- | :--- |
| Claude Code | `UserPromptSubmit`, `Stop`, `Interrupt` → `cajex inbox --hook claude-code`; `SessionStart` (sources `startup`, `resume`, `clear` only: `compact` happens during work) | `cajex inbox --wait --hook claude-code` as an `asyncRewake` hook with a 2,000,000 s timeout on `SessionStart` and `UserPromptSubmit` (a waiter armed at the beginning of a turn outlives an interrupted one, for which `Stop` never fires); released → nudge on stderr, exit 2 |
| OpenCode | The plugin follows its own top session's `session.execution.*` events and runs `cajex inbox --hook opencode`; what it gets goes in through `ctx.session.synthetic` | The plugin keeps `cajex inbox --wait --hook opencode` running; released → `synthetic` with the nudge |
| Antigravity | `SessionStart`, `PreInvocation` with number 0, `Stop`. Interrupted: the Developer's Esc or Ctrl-C passed through Cajex, then a still screen and no new turn | `agentapi send-message`, address and token in the child's environment only |
| Codex | `SessionStart`, `UserPromptSubmit`, `Stop`, `Interrupt` | `codex queue` |

- **A resumed Antigravity session** tells nothing until its first turn, so it counts as idle once its screen has come to a
  stand after the start. A `Stop` that a Stop hook itself caused cannot be held up again and counts as `interrupted`.
- **Waiting line.** One waiter per agent. A newer one replaces the older, which is told `replaced` and exits 0 without a
  word. A waiter whose agent or Daemon has gone does the same. With no waiter in line, `Wake` fails and counts as a try.
  With Agent Wake off, no waiter is installed and Codex runs without the host.
- **Still screen alone never means idle**: an agent waiting for permission looks the same. The key press is required.
- **Nudge text:** `[cajex] Something arrived in your inbox. If it is not shown here, read it with cajex_read_inbox.`
- **Secrets.** The Antigravity token is read when needed, never stored, logged or put on a command line.

### 4.6 The Codex host

The documentation says the Codex CLI shares one background server. An agent's commands would then run outside the process
tree Cajex started, and Caller identification relies on that tree: such a command could be taken for the Developer's.
Every Codex agent therefore gets a private server.

- `ProgramLaunchAdditionsDto` gains `Host []string`: when set, the agent's process is `<cajex> codex-host …`, which starts
  `codex app-server --listen unix://<agent files folder>/codex.sock` and then `codex --remote unix://… <arguments>`. Both
  stay in the agent's process group. When either ends the host ends the other and exits with the UI's exit code.
- The socket lives in the agent's owner-only folder and goes with it. If its path exceeds the system's limit for socket
  paths, the start is refused with a message naming the path.
- The server gets the `-c` settings and the hook trust of the UI as well, since it runs the hooks and the agent tools, and
  the Permission Level as `-c sandbox_mode`, `approval_policy` and `approvals_reviewer`, since it runs the commands: these
  stand behind `--socket <path>` in the host's own arguments. The UI gets the level as its own options, and
  `approvals_reviewer="user"` at the levels that ask, so that the Developer's configuration cannot loosen them. When
  it does not start, Codex runs with `--no-daemon` instead of `--remote`: the agent works and cannot be woken, and never uses
  the shared background server. A Codex too old for that option refuses to start, and so does the agent, visibly. With
  Agent Wake off there is no host, and Codex runs with `--no-daemon` for the same reason. A
  `--remote` in the Developer's extra options is dropped. Either option stands behind `resume`.
- The launch proxy makes the agent's files folder with an empty `codex-server.log` before the host starts. The server's
  output goes there, and so does the reason when there is no server; a failed wake in `daemon.log` names that file.
- `CheckHookOrigin`: below a host, the hook must come from a Codex process that is the host's **direct child** (or what a
  `node` launcher in that place started directly), with no other Codex process nearer to the caller. A program whose
  capability row says that it runs hooks in a server of its own (OpenCode) may also call from a **direct child** of the
  agent's process that runs the same executable, with no further copy nearer. All other programs keep today's rule.

---

## 5. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `OrchestratorUseCase.SendMessage` | Checks and creates a Message | Takes `SendMessageDto{TargetAgentID, Body, Kind, ReplyToMessageID}`, returns `SentMessageDto{MessageID, Notice}`; creates through `Deliver` |
| `OrchestratorUseCase.ReadInbox`, `ReportResult` | Take unread; create the report | Through `HandOut` and `Deliver` |
| `QuietNoticeUseCase` | Creates notices | Through `Deliver`; only Requests are work given |
| `IMessageRepository` | Stores messages | Add `FindByID` and `HasUnreadWakingMessage(projectID, recipientAgentID)` |
| `TeamMemberDomain`, agent list | Facts about an agent | Add the wake outlook |
| `agent.AgentUseCase` | Runs agents | one `IAgentActivityListener` (came to rest, thawed, gone); process id, program path and session id for `WakeAgentDto` |
| `AgentProgramCapabilitiesVo` | Program facts | `Wake WakeSupportVo{Supported, WasTried bool; MinimumVersion string}`; OpenCode `ReceivesTurnReminders: true` |
| `cajex inbox` | Turn Reminder | `--wait`; protocol `opencode`; events → moments; kinds and answered message in the text |
| OpenCode launch proxy | v1 plugin file | v2 plugin **folder** under `plugins`: session report, moments, waiter |
| MCP tool descriptions, server instructions | Teach the tools | Guidance and "end your turn, do not poll" from PRD §4; the earlier way when `wake` is `not_woken` |
| `cmd/cajex/daemon.go` | Composition root | The kind → proxy map, listeners, job, settings; `AwaitWake` is an agent procedure |

---

## 6. Component Relationships

```mermaid
flowchart TD
    Send[SendMessage / ReportResult / Quiet Notice] --> Wake[AgentWakeUseCase]
    Hook[cajex inbox --hook: turn moments] --> Wake
    Runtime[internal/agent: thaw, interrupt, end] --> Wake
    Job[AgentWakeJob] --> Wake
    Wake --> State[AgentWakeDomain]
    Wake --> Store[(Messages)]
    Wake --> Strategy{{IAgentWakeProxy by Agent Program}}
    Strategy --> Line[WaitingLineWakeProxy] --> CC[Claude Code / OpenCode]
    Strategy --> Agy[AntigravityWakeProxy] --> AG[Antigravity]
    Strategy --> Cdx[CodexWakeProxy] --> CX[Codex private server]
    Waiter[cajex inbox --wait] --> Line
```

---

## 7. External Interface

### 7.1 Tools and procedures

| Entry point | Input | Output |
| :--- | :--- | :--- |
| `cajex_send_message` · `OrchestratorService/SendMessage` | `target_agent_id`, `body`, optional `kind` = `request` (default) or `note`, optional `reply_to` (message id; makes it a Reply) | `message_id`, `notice` (empty when there is nothing to say) |
| `cajex_read_inbox` · `ReadInbox` | tool: none. RPC: `hook_protocol`, `turn_moment` | per message, besides today's fields: `kind` = `request`, `reply`, `note`, `result_report`, `quiet_notice`, `wake_failure_notice`; `reply_to`; `reply_to_excerpt` (the answered message's first 80 characters) |
| `OrchestratorService/AwaitWake` (new; not a tool) | `hook_protocol` | returns once: `outcome` = `wake` with `text`, or `replaced` |
| `cajex_list_agents`, `cajex_get_agent` · `ListAgents` | as today | adds `wake` = `woken`, `not_woken`, `cannot_be_woken` |
| `cajex_list_programs` · program list | as today | adds `wake` = `woken`, `not_woken`; `wake_tried` = true / false |

`MESSAGE_KIND_MESSAGE` (1) stays on the wire and is shown as `request`; new kinds take new numbers.

### 7.2 Exact texts

| When | Text |
| :--- | :--- |
| Receiver's program cannot be woken, or Agent Wake is off (`notice`) | `<name> is not woken by itself; it sees the message when it reads its inbox` |
| Receiver has ended (`notice`; the message is kept) | `<name> has ended and will not answer` |
| Reply to something not received (invalid argument) | `<sender name> did not receive that message` |
| `reply_to` together with `kind: note`, or a target that is not the answered message's sender (invalid argument) | `a reply goes to the agent that sent the message, without a kind` |
| Unknown `kind` (invalid argument) | `kind must be request or note` |
| Receiver in another Project (not found) | as for an unknown agent today |
| Notice to the Parent Agent | `<name> cannot be woken: 3 tries failed. Its messages are kept; look at it with cajex_get_agent.` |
| Tile, `cajex agent list` | `cannot be woken` |
| Program list, Codex | `not yet tried` |

### 7.3 Command line and settings

| Setting | Environment | Default | Meaning |
| :--- | :--- | :--- | :--- |
| `cajex daemon --agent-wake on\|off` | `CAJEX_AGENT_WAKE` | `on` | Anything else is refused at start |
| `cajex daemon --wake-wait <duration>` | `CAJEX_WAKE_WAIT` | `30s` | How long a woken agent may take to begin; must be positive. The check interval is derived from it, as for the Quiet Time |

`cajex inbox --wait --hook <protocol>`: exit 2 with the nudge on stderr (Claude Code) or exit 0 with it on stdout
(OpenCode); replaced, agent ended or Daemon gone: exit 0 and no output.

### 7.4 Details both sides build against

- **OpenCode hook input** (written by Cajex's plugin): `{"type": "...", "sessionID": "ses_..."}`. `session.created` →
  `session_started`; `session.execution.started` → `turn_began`; `session.execution.interrupted` → `interrupted`;
  `session.execution.succeeded` and `.failed` → `turn_ended`. Output: plain text on stdout, exit 0, nothing when there is
  nothing to hand out.
- **A refused hand-out (OpenCode).** When the conversation does not take the text, the plugin calls the same command at once
  with `{"type": "cajex.handout.refused", "sessionID": "ses_..."}` → `hand_out_refused`. It prints nothing, exit 0. Exactly
  the messages of the last hand-out to a hook of that agent are unread again, once. After another turn moment there
  is nothing left to refuse, and what the agent read with `cajex_read_inbox` is never part of it. It counts as a failed try: the try that began the turn, or the first of a new
  series. The next try follows at the next check, and after the third the agent is `cannot be woken` and its Parent Agent is
  told. A turn whose hand-out was refused neither starts the count anew nor takes the mark away. With Agent Wake off nobody
  tries: the next turn moment hands the messages out.
- **Where these calls come from.** Turn moments, refusals and `AwaitWake` count only from inside the agent's own work, and
  there only from its own program. With the Agent Token alone, from outside, `cajex inbox --hook <protocol>` shows what is
  unread like a plain `cajex inbox` and changes nothing else, a refusal does nothing, and `AwaitWake` is refused, so it never
  takes the place of the agent's own command.
- **Text of a hand-out.** Only Cajex's own lines (the count, the headings, `answers message …`) begin at the margin. Every
  line of a message's body is indented by two spaces, whatever kind of line break ends it, and names and excerpts are kept
  on one line, so no body can pass for another message. `cajex messages` does the same.
- **Message id.** The hook text shows each message's id, and `cajex_read_inbox` returns it as `message_id`: without it
  nobody could send a Reply.
- **Antigravity.** Port and token reach `agy agentapi send-message` in its environment only; the conversation id and the
  nudge are arguments.
- **Program version.** Asked with a time limit, never while an agent waits to start, and never as an agent launch. A program
  that does not tell its version counts as able to be woken: if it is not, that ends in `cannot be woken`. Only a version
  known to be too old is `not_woken`.

### 7.5 Outcomes by scenario

Stand-in programs play the receivers. They call the hook commands as the real programs do: `cajex inbox --hook <protocol>`
with the event on stdin, and the waiter. For Antigravity the stand-in `agy` writes a connection file and accepts
`agentapi`; for Codex the stand-in accepts `app-server`, `--remote` and `queue`.

| Scenario | Entry point · input | Visible outcome |
| :--- | :--- | :--- |
| A Request wakes an idle agent | `cajex_send_message` to an idle agent | Its waiter ends with the nudge; the next turn's hook prints the Request and the sender |
| A Result Report / Quiet Notice wakes the Parent Agent | `cajex_report_result` / Quiet Time passes | The same at the parent |
| A Request arrives at the moment an agent finishes | `Stop` event and send at the same time | Printed exactly once, by the `Stop` answer or after a wake |
| The Developer has half typed a text | bytes typed without Enter, then a Request | No byte reaches the terminal from Cajex |
| Working; several Requests; waiting for permission | sends after `turn_began` | No wake before the turn ends; then all, oldest first, in one answer |
| Replies and Notes | `reply_to`, `kind: note` | Woken or left waiting as in §4.3; the hook text names the answered message |
| Reply must answer something received | `reply_to` of another's message | Refused with the text of §7.2 |
| Mixed programs, all 16 pairs | send between programs | Receiver woken by its own program's way; the parent is not |
| Program that cannot be woken; team list | send to Junie; `cajex_list_agents` | `notice`; `wake: not_woken` |
| Read once it works | look at the Inbox between nudge and `turn_began` | Unread before, read after, not shown again |
| Two failures, then success; three failures | the stand-in begins no turn | Nothing told; or the mark plus one `wake_failure_notice` |
| Frozen, queued, resumed | freeze / thaw, Spawn Queue, resume | Woken after thaw; the first turn shows the Request; only the agent with an unread waking message is woken |
| Off; other Project | `--agent-wake off`; foreign id | `notice` and no wake; not found |
| Codex marked | `cajex_list_programs`, program list | `wake_tried: false`, `not yet tried` |

---

## 8. Extensibility & Handoff Notes

- **Most likely next requirement:** waking Junie, or a maker changing its way of being woken.
- **Where it lands:** `IAgentWakeProxy` and the program's capability row.
- **How to add it:** implement `IAgentWakeProxy` (or reuse the waiting line if the program can hold a hook open), let its
  launch proxy report turn moments, register it in the map in `cmd/cajex/daemon.go`, set the row. No rule changes.
- **Patterns applied & why:** Strategy for the way of waking, because it differs by maker and changes on its own. The
  other direction, "it began, it ended", is **not** in that interface: every program reports it through one command.
- **Do not hardcode:** Agent Programs in `AgentWakeUseCase`; "handed over" as "read"; idleness from a still screen.
- **Known debt / deferred:**
  - Wake state is in memory; revisit if agents ever outlive the Daemon.
  - `WakesRecipient` is stored, so changing the rules does not touch messages already sent.

---

## 9. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| A Request wakes an idle agent | `AgentWakeUseCase.Deliver` + `IAgentWakeProxy`; `HandOut` |
| A Result Report wakes the Parent Agent | `ReportResult` → `Deliver` |
| A Quiet Notice wakes the Parent Agent | `QuietNoticeUseCase` → `Deliver` |
| A Request arrives at the moment an agent finishes | Per-agent lock over `Deliver` / `HandOut` |
| The Developer has half typed a text | No proxy writes to the terminal |
| A Request arrives while the agent works | `AgentWakeDomain` `working`; `turn_ended` hand-out |
| Several Requests arrive while the agent works | `HandOut` returns all unread, oldest first |
| The agent waits for the Developer's permission | `working` until the turn ends; no idleness from a still screen |
| A Reply wakes the one who asked | `MessageDomain.WakesRecipient`; `reply_to` in the hand-out |
| A second Reply to the same Request wakes again | `MessageDomain.WakesRecipient`, per message |
| A Reply to a Reply wakes nobody | `MessageDomain.WakesRecipient` |
| A Note wakes nobody | `MessageDomain.WakesRecipient`; `turn_ended` rule |
| A Reply to a Result Report wakes nobody and asks for nothing | `MessageDomain.WakesRecipient`; work given = Request only |
| A new Request makes a Sub-agent owe a Result Report again | `SendMessage` → `RememberWorkGiven`; `QuietNoticeUseCase` |
| A Reply must answer something the sender received | `SendMessage` + `IMessageRepository.FindByID` |
| Antigravity reports to Claude Code | `Deliver` + `WaitingLineWakeProxy` |
| Sub-agents on different programs work together directly | `Deliver` + `CodexWakeProxy`; only the recipient is considered |
| Every program wakes every program | Kind → `IAgentWakeProxy` map; the sender's program plays no part |
| The receiver runs a program that cannot be woken | Capability row + `Outlook` → `notice` |
| The team list says who can be woken | `TeamMemberDomain` + `Outlook` |
| A Request counts as read once the agent works on it | The nudge carries no content; `HandOut(turn_began)` marks read |
| The third try works | `AgentWakeDomain` tries + `AgentWakeJob` |
| Three tries in a row fail | `AgentWakeDomain` → mark + `wake_failure_notice` |
| A Root Agent cannot be woken | The same; no parent, no notice |
| The agent works again | `turn_began` clears the mark and hands out |
| The receiver has ended | `SendMessage` → `notice` |
| A frozen Project | `IsProjectFrozen` check; `IAgentActivityListener.AgentThawed` |
| The receiver waits in the Spawn Queue | Message kept; first `turn_began` hands it out beside the Task |
| A resumed Project | `session_started` → `idle` → `HasUnreadWakingMessage` |
| Agent Wake is on by default | `AgentWakeSettingsDomain` |
| The Developer turned Agent Wake off | `AgentWakeSettingsDomain`; `Outlook` → `notice` |
| Agents of different Projects | Existing Project check in `SendMessage` |
| Waking Codex is marked | `WakeSupportVo.Tried` in the capability row |
| Waking Codex does not work | State per agent; other agents unaffected |

---

## 10. Risks & Open Decisions

- **Risks / trade-offs:**
  - **Codex is built from documentation.** Unproven: that `codex queue` starts a turn in an idle session, that this fires
    `UserPromptSubmit`, that the UI shows the turn, and that `-c` settings reach the private server. If one is wrong, waking
    fails visibly. The changed start is the greater risk: it could stop Codex agents from working at all.
  - **Antigravity's connection file is undocumented.** If it changes, agents show `cannot be woken`; nothing is lost.
  - **Background jobs off:** a wake is tried once; there are no retries and no mark.
  - The new hand-out rule changes the end of every turn, also with Agent Wake off: a Note alone is seen one turn later.
  - Two agents sending each other new Requests are not stopped (accepted in the PRD).
  - **Freezing OpenCode** stops the process Cajex started, as before this feature; its second process is not looked after.
    Nothing is handed out or woken while a Project is frozen.
  - **A text OpenCode refuses** to take into the conversation is unread again at once (§7.4). What stays: when OpenCode ends
    in the moment between the hand-out and that word, the messages count as read; the Messages View still shows them. When
    OpenCode takes a text and reports an error all the same, the agent sees it twice.
- **Decided by trials (2026-12-24):**
  1. OpenCode 2.3.2 still applies the `permission` form Cajex writes; nothing to fix.
  2. OpenCode: text from `synthetic` just after `execution.started` joins the same run.
  3. Claude Code: the model sees what `UserPromptSubmit` prints in a turn begun by a waiter. It may take it for hook output
     rather than work, so the server instructions say that a request is work from a teammate, within the agent's own task
     and Permission Level, and approves nothing on the Developer's behalf.
  4. Antigravity: 2 seconds of a still screen after the key. Esc on a permission question ends the turn, so it is no false
     idle; an external editor opened by Antigravity can cause one, which is harmless.
  5. Minimum versions: Claude Code 2.1.335, OpenCode 2.0; none known for Antigravity and Codex. Older ones are `not_woken`.
