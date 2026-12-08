# Guardrails — Requirements Brief

## Goal
Keep a team of agents from running away. Letting agents spawn helpers is powerful, but without limits one agent can
start a chain of helpers that start more helpers, flood each other with notes, or run so many at once that the machine
and the Developer's budget drown. This feature adds four brakes, each per project: helpers may only nest two levels
deep (the deepest helper is told to do the work itself); a project runs at most six agents at once and any further
helper waits its turn in a first-come-first-served line, starting by itself when a place frees up; agents of one project
may send at most twenty notes a minute, after which further notes are refused and the Developer is warned; and the
Developer can freeze every agent of one project — or of all projects — on the spot, keeping everything exactly as it
was so it can be inspected, then let them continue. Every limit can be changed when the Daemon starts. The terminal
window shows waiting and frozen agents, the line position of a waiting helper, the notes and result reports exchanged
inside the selected project, a visible warning when a project hit the note limit, and a one-key emergency freeze.
The Developer can do the same from the command line. Agents also stop leaving their start-up files behind when they end.

## Requirements
- **Nesting limit.** A root agent is level 0; each helper is one level below the agent that spawned it. A spawn that
  would create an agent deeper than the nesting limit (default 2) is refused before anything is created, with a message
  telling the calling agent to finish the task itself instead of delegating it.
- **Agents at once.** A project may have at most a set number of live agents (default 6). Live means started and not
  ended, frozen agents included; waiting helpers are not live.
- **Waiting line.** A helper spawned while its project is full is accepted but waits: it is recorded as *waiting*, gets
  its worktree and branch right away, and the spawning agent is told it is waiting and its place in line. Helpers of a
  project start in the order they were spawned, one each time a place frees up, without anyone acting. Every project
  has its own line; a full project never delays another project.
- A waiting helper can be stopped like any agent: it leaves the line and is recorded as ended (stopped) without ever
  running.
- Agents started by the Developer are never made to wait and never refused for being over the limit; they do count as
  live, so helpers wait while the Developer's own agents fill the project.
- **Note limit.** Agents of one project may send at most a set number of notes in any sixty-second span (default 20).
  A note beyond that is refused with a message telling the agent to stop messaging and wait for the Developer. Result
  reports are never refused and do not count.
- When a note is refused for the limit, the project carries a **note-limit warning** (how many notes were refused and
  when the last one was) until the Developer clears it. The terminal window and the command line show the warning.
- **Freeze.** The Developer freezes one project or all projects. Every live agent of a frozen project is paused at once,
  together with everything it started; its output, worktree and notes stay as they are; it shows as *frozen*. A frozen
  project accepts no new agent (started by the Developer or spawned) and starts no waiting helper. Freezing a project
  that has no live agent still marks it frozen. "All projects" means every project that has at least one live or
  waiting agent.
- **Thaw.** The Developer lets one project or all frozen projects continue: their agents resume where they were and
  show as running again, and waiting helpers start if there is room.
- Stopping a frozen agent works: it ends as it would when running.
- **Configuration.** The nesting limit, the agents-at-once limit and the note limit are chosen when the Daemon starts
  (option, else environment setting, else default). 0 means "no limit" for each of them. Anything else that is not a
  whole number of zero or more stops the Daemon from starting, with an explanation.
- **Terminal window.** Waiting agents show as waiting with their place in line, frozen agents as frozen; a frozen
  project is marked in the project list; a project with a note-limit warning is marked and a warning stays visible until
  cleared. The right-hand pane can switch from the agent preview to the **notes view**: every note and result report
  exchanged inside the selected project, oldest at the top, with sender, recipient, time and text. One key freezes or
  thaws the selected project, one key freezes all projects (a key every terminal can send), and actions to thaw all
  projects and to clear a warning are available.
- **Command line.** Freeze or thaw one project or all projects; list a project's notes and result reports with its
  warning, and clear the warning; the agent list shows waiting and frozen agents and the place in line.
- **Tidy endings.** When an agent ends (or is found ended after a Daemon restart), the start-up files the Daemon wrote
  for it are removed.
- Closing a project still leaves its agents running (unchanged behaviour); this is written down so the Developer knows.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: nesting limit
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | root R1 (level 0), limit 2 | R1 spawns H1 | H1 runs at level 1 |
| 2 (boundary) | H1 at level 1, limit 2 | H1 spawns H2 | H2 runs at level 2 |
| 3 (exception) | H2 at level 2, limit 2 | H2 spawns another helper | refused: finish the task yourself; no worktree, no agent |
| 4 (boundary) | limit 0 (no limit), an agent at level 2 | it spawns | accepted, new helper at level 3 |
| 5 (boundary) | limit 1, H1 at level 1 | H1 spawns | refused |

### Rule: agents at once and the waiting line
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Shop has 5 live agents, limit 6 | R1 spawns H6 | H6 starts at once |
| 2 (boundary) | Shop has 6 live agents, limit 6 | R1 spawns H7 | H7 is waiting, place 1; its worktree exists; R1 is told it waits |
| 3 (happy) | H7 waiting at place 1, H8 at place 2 | one live agent of Shop ends | H7 starts by itself; H8 is now at place 1 |
| 4 (boundary) | Shop full with a waiting helper; Blog has 1 live agent | an agent of Blog spawns | Blog's helper starts at once |
| 5 (exception) | H7 waiting | the Developer stops H7 | H7 leaves the line, ended (stopped), never ran; the next waiting helper moves up |
| 6 (boundary) | Shop has 6 live agents | the Developer starts an agent in Shop | it starts (7 live) |
| 7 (boundary) | limit 0 (no limit), Shop has 30 live agents | R1 spawns | the helper starts at once |
| 8 (boundary) | 2 agents frozen and 4 running in Shop, limit 6 | the Developer thaws Shop and R1 spawns | the helper waits: frozen agents counted as live, so Shop is full |

### Rule: note limit
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Shop's agents sent 19 notes in the last minute, limit 20 | R1 sends a note | delivered |
| 2 (boundary) | 20 notes sent in the last minute | R1 sends a note | refused: stop messaging and wait for the Developer; Shop carries a warning (1 refused) |
| 3 (boundary) | 20 notes were sent, the oldest 61 seconds ago | R1 sends a note | delivered |
| 4 (boundary) | 20 notes sent in Shop in the last minute | an agent of Blog sends a note | delivered (limits are per project) |
| 5 (happy) | 20 notes sent in the last minute | H1 reports its result | delivered; nothing counted |
| 6 (happy) | Shop carries a warning | the Developer clears it | no warning shown; earlier notes unchanged |
| 7 (boundary) | limit 0 (no limit) | 100 notes in a minute | all delivered |

### Rule: freeze and thaw
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Shop has R1 and H1 running | the Developer freezes Shop | both paused and shown frozen; their output so far is kept |
| 2 (happy) | Shop and Blog have running agents | the Developer freezes all | every agent of both is frozen |
| 3 (happy) | Shop frozen | the Developer thaws Shop | R1 and H1 continue and show running |
| 4 (exception) | Shop frozen | the Developer starts an agent in Shop, or R1 spawns | refused: the project is frozen |
| 5 (boundary) | Shop frozen with a waiting helper, a live agent ends | — | the waiting helper stays waiting until Shop is thawed |
| 6 (happy) | H1 frozen | the Developer stops H1 | H1 ends (stopped) |
| 7 (boundary) | Shop has no live agent | the Developer freezes Shop | Shop is marked frozen; thawing removes the mark |
| 8 (exception) | no project named Ghost | the Developer freezes Ghost | refused: project not found |
| 9 (boundary) | nothing frozen | the Developer thaws all | nothing changes, not an error |

### Rule: configuration
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | no choice made | the Daemon starts | limits 2 / 6 / 20 |
| 2 (happy) | option says nesting limit 3, environment says 1 | the Daemon starts | nesting limit 3 (option wins) |
| 3 (boundary) | agents-at-once set to 0 | the Daemon starts | no agents-at-once limit |
| 4 (exception) | agents-at-once set to "-1" or "many" | the Daemon starts | refused to start, explaining which setting is wrong |

### Rule: tidy endings
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | a Claude Code agent with its start-up files | it ends | its start-up files are gone |
| 2 (boundary) | an agent was running when the Daemon died | the Daemon starts again | that agent's start-up files are gone |

## Out of Scope
- Pausing a project automatically when the note limit is hit (the note is refused and the Developer warned instead).
- Making the Developer's own agents wait in line.
- Freezing a single agent; per-project limits that differ between projects.
- Remembering frozen projects, waiting lines or warnings across a Daemon restart (agents do not survive one either).
- Removing a helper's worktree or branch when it ends; stopping agents when a project closes.
- Desktop shortcut "⌘ + ." — terminals cannot send it; a terminal key is used instead.

## Open Decisions
- Exact wording of refusals and warnings; key choices in the terminal window (must be keys every terminal sends).

## Context / Background
Feature F6 of `docs/mvp-plan.md`, the last MVP feature; spec section 06 "Guardrails". Builds on orchestrator-mcp
(spawn, notes, reports), agent-runtime (agents, stop), project-context and the terminal UI. Stages: clarify → prd →
architecture → implement (code-first) → contract → review, then a real end-to-end run with Claude Code.

### Assumptions (autonomous run — for the owner's review)
1. 0 means "no limit" for all three limits (nesting, agents at once, notes).
2. The nesting check comes first: an agent at the deepest level is refused even if its other spawn details are wrong.
3. Agents started by the Developer are never queued or refused for the agents-at-once limit; they count as live.
4. Frozen agents count as live; waiting helpers do not.
5. A waiting helper gets its worktree and branch at spawn time, so naming problems are refused at once.
6. The note limit counts only notes between agents; result reports are never refused and never counted.
7. The note-limit warning stays until the Developer clears it (terminal window or command line); it does not pause
   agents (the spec's "pause" is covered by the freeze the Developer can apply).
8. A frozen project refuses new agents and holds its waiting line; a waiting helper whose start fails is recorded as
   ended with the reason "could not start".
9. "Freeze all" covers projects with live or waiting agents; projects without any agent are not marked.
10. Global freeze key in the terminal window is `F` (shift+f); `f` toggles the selected project; ⌘+. is not sendable.
11. The notes view shows the newest 200 notes of the project, read and unread alike; viewing them never marks them read.
12. Waiting lines, frozen marks and warnings live only while the Daemon runs; after a restart, agents that were waiting
    or frozen are recorded as interrupted like any other live agent.
