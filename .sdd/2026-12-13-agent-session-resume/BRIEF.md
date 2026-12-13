# Agent Session Resume and Delete Project — Requirements Brief

## Goal
A Developer runs several agents at once. When the Daemon is stopped or the machine restarts, those agents end today
and their conversations are lost: after starting the Daemon and Cajex again the Developer sees them only as
"interrupted" and has to start over. The Developer wants to see the same agents again and return to the same
conversations, each agent keeping its place in the team. Separately, the Developer wants to delete a Project from the
Terminal UI, and deleting a Project must not leave its agents behind.

## Requirements
- When an agent starts, Cajex remembers which conversation of its Agent Program it is having, for every Agent Program
  that can return to a conversation (a **Resumable** program).
- After the Daemon was stopped or the machine restarted, every agent that was active (starting, running or frozen)
  and runs a Resumable program is shown as **resumable**. Agents of other programs stay "interrupted" and the Terminal
  UI says they cannot be resumed.
- Resuming is manual: the Developer resumes one agent at a time, from the Terminal UI or from the command line.
  Nothing is resumed on its own.
- A resumed agent is the same agent: same name, same folder, same role, same parent, same place in the agent tree; it
  returns to the same conversation and does not get its first task again. Its team tools work again, and its parent
  and its own Sub-agents keep acting on it as before.
- An agent that only waited in the Spawn Queue (never started) is not lost: it waits in the Spawn Queue again and starts
  when its Project is opened and has room.
- Only the Developer may resume an agent.
- In the Terminal UI the Developer can delete a Project. The Developer confirms by typing the Project's name.
- A Project that still has agents running, frozen, starting or waiting is not deleted; the Developer is told to stop
  them first.
- Deleting a Project also forgets its agents and their messages. The Project's folder and its worktrees are never
  touched.
- An agent's earlier screen output is not kept across a restart; the resumed program shows its own history.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: which agents are resumable after a restart (Claude Code is Resumable; Junie is not)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | agent "lead" on Claude Code was running | the Daemon is stopped and started again | "lead" is listed as resumable |
| 2 (happy)     | agent "lead" on Claude Code was running | the machine restarts and the Daemon starts | "lead" is listed as resumable |
| 3 (happy)     | agent "lead" on Claude Code was frozen | the Daemon is stopped and started again | "lead" is listed as resumable |
| 4 (exception) | agent "rev" on Junie was running | the Daemon is stopped and started again | "rev" is interrupted; it says it cannot be resumed |
| 5 (boundary)  | agent "lead" on Claude Code was stopped by the Developer before the Daemon stopped | the Daemon starts again | "lead" stays stopped, not resumable |
| 6 (boundary)  | agent "lead" on Claude Code had already finished on its own | the Daemon starts again | "lead" stays ended, not resumable |
| 7 (boundary)  | agent "old" was recorded before this change (no conversation remembered) | the Daemon starts again | "old" is interrupted, cannot be resumed |

### Rule: resuming an agent
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | "lead" is resumable; its Project is open | the Developer resumes "lead" | "lead" runs again in the same folder, back in the same conversation, without its first task repeated |
| 2 (happy)     | Sub-agent "coder" of "lead" is resumable | the Developer resumes "coder" | "coder" is still "lead"'s Sub-agent; it can message and report to "lead"; "lead" can stop it |
| 3 (exception) | "rev" cannot be resumed | the Developer resumes "rev" | refused: "rev cannot be resumed" |
| 4 (exception) | "lead" is running | the Developer resumes "lead" | refused: it is not resumable |
| 5 (exception) | "lead" is resumable; its Project is closed | the Developer resumes "lead" | refused: open the Project first |
| 6 (exception) | "coder" is resumable; its folder was deleted | the Developer resumes "coder" | refused: its folder is gone |
| 7 (boundary)  | "lead" is resumable; its Project already has as many agents running as allowed | the Developer resumes "lead" | refused: the Project is full |
| 8 (exception) | "lead" is resumable | an agent asks to resume "lead" | refused: this action is for the Developer only |
| 9 (boundary)  | "lead" was resumed, then the Daemon is stopped again | the Daemon starts again | "lead" is resumable again, to the same conversation |

### Rule: agents waiting in the Spawn Queue survive a restart
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)    | "tester" waits in the Spawn Queue, place 1 | the Daemon is stopped and started again, and the Project is opened | "tester" starts |
| 2 (boundary) | "tester" waits; the Project is not opened yet after the restart | the Daemon starts | "tester" still waits, place 1 |
| 3 (boundary) | "a" waits at place 1 and "b" at place 2 | the Daemon is stopped and started again | they wait in the same order |

### Rule: deleting a Project in the Terminal UI
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | Project "shop" has only ended agents | the Developer deletes "shop" and types "shop" | "shop" is gone from the list, with its agents and messages; its folder and worktrees are untouched |
| 2 (exception) | Project "shop" | the Developer types "sho" | nothing is deleted; the confirmation cannot be accepted |
| 3 (exception) | Project "shop" has a running agent | the Developer deletes "shop" | refused: stop its agents first; nothing is deleted |
| 4 (exception) | Project "shop" has an agent waiting in the Spawn Queue | the Developer deletes "shop" | refused: stop its agents first |
| 5 (boundary)  | Project "shop" is open, with no active agent | the Developer deletes "shop" | "shop" is closed (its Terminals end) and deleted |
| 6 (boundary)  | Project "shop" has resumable agents only | the Developer deletes "shop" | deleted; the resumable agents are forgotten too |
| 7 (exception) | the Developer starts deleting "shop" | the Developer cancels | nothing changes |

## Out of Scope
- Resuming agents on their own when the Daemon starts (follow-up).
- Keeping an agent's screen output across a restart.
- Resuming agents of Codex, OpenCode, Junie and Antigravity (see Context: follow-up per program).
- Resuming an agent the Developer stopped, or one that ended on its own.
- Deleting a Project's folder or worktrees.

## Open Decisions
Items the PRD author should resolve:
- None left open; see Assumptions.

## Assumptions
Judgement calls made by main-agent in the autonomous run (owner away), for the owner's review:
1. **Only Claude Code is Resumable in this feature.** Checked on 2026-12-13: Claude Code lets Cajex fix the
   conversation when it starts and return to it later. OpenCode can also be told which conversation to use at start
   (create it if missing), but the accepted form was not verified; Junie, Antigravity and Codex choose their own
   conversation and only let a caller return to one it already knows, so Cajex would have to find it out after the
   start. Each is a follow-up; until then their agents keep today's "interrupted" behaviour, marked "cannot be resumed".
2. **Stopping the Daemon counts like a restart.** Today stopping the Daemon ends every agent as "stopped", the same as
   the Developer stopping it. From now on an agent ended because the Daemon stopped is recorded as ended by the Daemon
   stop, so it is resumable; one the Developer stopped is not.
3. **Waiting agents start when their Project is opened**, because after a restart no Project is open.
4. **A resumed agent counts toward the Project's limit like an agent the Developer starts:** when the Project is full
   it is refused, not queued.
5. **Deleting closes an open Project first** (its Terminals end, as closing does), instead of refusing it. This also
   changes the command line's "project remove": it no longer asks the Developer to close the Project first.
6. **"Active" for the delete refusal includes agents waiting in the Spawn Queue**, because they would otherwise start
   later in a Project that no longer exists.
7. **Deleting a Project also forgets its messages and its agents' worktree links** (not the worktrees), so nothing of
   the Project is left orphaned.
8. **A resumed agent keeps the program, model and permission level it was recorded with**; changing them is not offered.
9. Extra settings the Developer gave a waiting agent's start that are not recorded (private settings are never stored)
   are not given again when it starts after a restart.

## Context / Background
- Owner decisions (2026-12-13): remember each agent's conversation at start, with a per-program "Resumable"
  capability; resume is manual from the Terminal UI and the command line; same agent identity, tree position and team
  tools; waiting agents go back to the Spawn Queue; delete a Project in the Terminal UI with typed-name confirmation,
  refused while it has live agents, forgetting its agents; no screen-output persistence.
- Today agent records are already kept; what is missing is the conversation each agent was having.
- Stages: clarify → prd → architecture → implement (code-first) → improve-codebase → acceptance tests → contract →
  review, as a Tier 2 feature (it changes the agent protocol and touches Sensitive paths).
