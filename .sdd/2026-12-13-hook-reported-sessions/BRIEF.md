# Hook-reported Program Sessions — Requirements Brief

Follow-up of `.sdd/2026-12-13-agent-session-resume/` (merged). Its decisions stay: resume is manual and per Project,
parents before Sub-agents, the Developer only.

## Goal
Cajex remembers which conversation (Program Session) each agent is having so the Developer can resume it after a
restart. Today Cajex fixes the conversation at launch (Claude Code, OpenCode) or guesses it afterwards from
Antigravity's private conversation list. Both go wrong: a Claude Code agent that clears its conversation is resumed into
the old one, Antigravity agents sharing a folder cannot be told apart, and Codex agents cannot be resumed at all. The
Developer wants each agent's program to tell Cajex, from inside the agent, which conversation it is having now.

## Requirements
- Every agent's program tells Cajex which conversation the agent is having, from inside the agent: when the
  conversation starts, and again whenever the agent moves to another conversation (clears it, starts a new one,
  returns to an old one). Cajex keeps the last one it was told.
- Cajex prepares this telling as part of starting the agent, as it already prepares the agent's message reminders.
- The agent tells Cajex as itself, so agents working in the same folder are never confused. An agent can only tell
  Cajex about its own conversation, never about another agent's.
- A late message that is older than one Cajex already took never replaces the newer one.
- Telling never disturbs the agent: if Cajex cannot be reached, nothing is shown to the agent and it keeps working.
- A helper conversation the program runs inside the agent (its own sub-agents) never replaces the agent's
  conversation.
- Claude Code and OpenCode keep the conversation Cajex chooses when they start, until they tell Cajex otherwise.
- Antigravity tells Cajex its conversation like the others. Cajex no longer guesses it, and Antigravity agents that
  share a folder can each be resumed.
- Codex agents can be resumed too.
- An agent whose program never told Cajex its conversation, and for which Cajex chose none, cannot be resumed, as
  today.
- Cajex refuses anything that does not look like a conversation name, so it can never be mistaken for an instruction
  to the program when the agent is resumed.
- Junie is unchanged: its agents cannot be resumed.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: an agent is resumed into the conversation it last told Cajex about
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | "lead" (Claude Code) started on conversation A | the Daemon restarts and the Developer resumes the Project | "lead" continues A |
| 2 (happy)     | "lead" started on A, then cleared its conversation and is now in B | the Daemon restarts, the Project is resumed | "lead" continues B, not A |
| 3 (happy)     | "ag" (Antigravity) is in conversation C | the Daemon restarts, the Project is resumed | "ag" continues C |
| 4 (happy)     | "ag1" and "ag2" (Antigravity) share one folder, in C1 and C2 | the Daemon restarts, the Project is resumed | "ag1" continues C1 and "ag2" continues C2 |
| 5 (happy)     | "cx" (Codex) is in conversation X | the Daemon restarts, the Project is resumed | "cx" continues X |
| 6 (happy)     | "oc" (OpenCode) started on S1, then the Developer opened a new conversation S2 in it | the Daemon restarts, the Project is resumed | "oc" continues S2 |
| 7 (boundary)  | "ag" (Antigravity) never told Cajex its conversation | the Daemon restarts | "ag" cannot be resumed |
| 8 (boundary)  | "cx" (Codex) never told Cajex its conversation | the Daemon restarts | "cx" cannot be resumed |
| 9 (boundary)  | "lead" (Claude Code) never told Cajex anything | the Daemon restarts, the Project is resumed | "lead" continues the conversation chosen when it started |
| 10 (boundary) | "lead" told Cajex B, then an older, delayed message naming A arrives | — | "lead" keeps B |
| 11 (boundary) | "lead" told Cajex B, then tells B again | — | nothing changes |
| 12 (exception)| a sub-agent that Claude Code runs inside "lead" starts its own conversation | — | "lead" keeps its own conversation |
| 13 (exception)| "lead" names something that is not a conversation (for example an option of its program) | — | refused; "lead" keeps its conversation |
| 14 (exception)| something that is not an agent tells Cajex a conversation | — | refused; nothing changes |
| 15 (exception)| Cajex cannot be reached when the agent tells it | — | the agent keeps working; nothing is shown to it |

## Out of Scope
- Junie (follow-up).
- Turn Reminders for OpenCode (it stays a Degraded Agent for messages; only the session plugin is added).
- Showing the conversation id in the Terminal UI.
- Resuming automatically, per agent, or agents the Developer stopped (unchanged from the parent feature).

## Open Decisions
- None left open; see Assumptions.

## Assumptions
Judgement calls made by main-agent in the autonomous run (owner away), for the owner's review:
1. **The report is a new Daemon call made with the Agent Token** (`OrchestratorService.ReportProgramSession`, the
   service `cajex inbox` already uses), run from a new command `cajex agent report-session --hook <program>`. It is
   not an MCP tool: the agent's model is not meant to call it. An agent's model could still run the command itself;
   it can only change its own conversation, and the id must pass the format check, so it gains nothing.
2. **The sequence number is the reporting process's start time in nanoseconds** (as the reference design does), and
   the Daemon keeps the last taken number per live agent in memory, reset at each launch. A report for an agent that
   is not live is refused.
3. **Accepted reports with a new id are written to the agent's record at once**, so a crash right after still resumes
   the right conversation. A repeated report of the same id writes nothing.
4. **Antigravity reports on `SessionStart` and on the first model call of every turn (`PreInvocation`, invocation 0)**,
   because a conversation switched inside Antigravity is only seen on the next turn. Every payload of Antigravity
   1.5.30 carries `conversationId` (its built-in hook documentation, checked 2026-12-13).
5. **Claude Code reports on `SessionStart` (every source: startup, resume, clear, compact)** and skips payloads that
   carry `agent_id` (its sub-agents). Nothing is printed on stdout, because Claude Code adds a SessionStart hook's
   stdout to the conversation.
6. **Codex reports on `SessionStart`** from the payload's `session_id`, skipping a payload whose `CODEX_THREAD_ID`
   (inherited from an outer Codex) differs from it. **Codex is not installed on this machine**, so its hook payload and
   its resume form `codex resume [options] <id>` follow the reference design and Codex's public documentation, not a
   local run; the acceptance tests use a stand-in program. A Codex agent that never reported cannot be resumed.
7. **OpenCode reports through a plugin** written into the agent's own files folder and named in the agent's own
   OpenCode configuration (never the Developer's): on `session.created` of a root session and on every `chat.message`
   (the conversation the agent is talking in), skipping child sessions (`parentID`). The `--session` fixed at launch
   stays the fallback.
8. **Conversation name check** (Daemon side): letters, digits and `-_.:`, first a letter or digit, at most 128
   characters. It covers the UUIDs of Claude Code, Codex and Antigravity and OpenCode's `ses_…`, and keeps an id from
   being read as an option when it is handed back to the program on resume.
9. **Records written before this change keep their conversation**; Antigravity agents that were "cannot be resumed"
   only because their conversation could not be told apart stay so until they run and report again.

## Context / Background
- **Suspected bug 2 is real** (checked 2026-12-13, Claude Code 2.1.346): started in a PTY with
  `--session-id 33333333-2222-4333-8444-555555555555` and a SessionStart hook that records its input, then `/clear`
  typed: the hook received `source=startup session_id=33333333-…` and then `source=clear
  session_id=dc032b34-d03e-47c5-b468-ac2705ce57b7` (a new transcript file). Cajex keeps the launch id, so it would
  resume the conversation from before `/clear`.
- Antigravity 1.5.30 (`agy`): hooks live in `~/.gemini/config/hooks.json` (Cajex already keeps an entry named `cajex`
  there); every hook payload carries `conversationId`, `transcriptPath`, `hookEventName`; `SessionStart`,
  `PreInvocation`, `PostInvocation`, `Stop` exist; hook stdout is parsed strictly, so a hook that has nothing to say
  prints `{}`.
- OpenCode 2.3.2 loads plugins named in its configuration; plugin events carry `sessionID`, sessions carry `parentID`
  when they are child sessions.
- Reference design: a terminal agent multiplexer installed on this machine reports each program's session from inside
  the program over its local socket with a nanosecond `seq`, from the same hook inputs as above.
- Owner decisions (2026-12-13): hook reporting for every program, the agent's own token identifies it, installed
  through Cajex's existing per-agent launch preparation (never more of the Developer's global settings than today),
  keep launch-fixed ids as fallback, remove Antigravity discovery and its "cannot tell apart" rule, add Codex,
  Junie stays a follow-up, an agent reports only its own session.
- Tier 2: it changes a protocol (proto, hooks) and touches the Agent Token path.
