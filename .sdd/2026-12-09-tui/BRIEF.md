# Terminal UI — Requirements Brief

## Goal
Give the Developer one full-screen terminal window from which to see and drive everything the Daemon looks after,
instead of typing separate commands. On the left the Developer sees every registered project, whether it is open and
how many of its agents are alive. In the middle the Developer sees the selected project's agents (as a family tree when
agents were started by other agents, as a plain list otherwise) and its worktrees. On the right the Developer sees a
live, simplified view of what the selected agent is printing. A bar at the bottom always says what is going on and which
keys do what. A command palette lists every action by name so nothing has to be memorised. From this window the
Developer adds, opens and closes projects, starts and stops agents, jumps into an agent's full terminal and back, and
merges a worktree. When the Daemon is not running the window says so plainly, and recovers by itself once it is.

## Requirements
- Open the window with one command; leave it with one key.
- **Project rail:** every registered project with its name, whether it is open or closed, and the number of its live
  agents (not yet exited). The Developer can add a project (by folder, optional name), open it and close it.
- **Agent list:** the agents of the selected project with their status and name. When agents record which agent started
  them, children appear indented under their parent; otherwise the list is flat, oldest first.
- **Worktree list:** the selected project's worktrees, under the agents, with their branch.
- **Preview:** the selected agent's recent output followed by live output, drawn as a simplified terminal that fits the
  pane. Switching agents switches the preview. Output of an agent that has exited stays visible.
- **Status bar:** whether the Daemon is reachable and how many projects it holds, the last action's result or error,
  and the most useful keys for the focused pane.
- **Command palette:** opened with one shortcut; lists every action, filters as the Developer types, runs the chosen
  one. An action that cannot run right now shows why instead of running.
- **Actions:** add project, open project, close project, start agent (folder and program; program defaults to the
  Claude Code agent; folder defaults to the project's folder), stop agent, attach to agent (the window steps aside for
  the agent's full terminal and comes back when the Developer detaches), merge worktree, refresh, quit.
- Starting an agent is only offered for an open project.
- The window keeps itself up to date (about once a second) without the Developer asking.
- The window stays quick with 5 projects and 15 agents.
- **Daemon not running:** a clear screen says the Daemon cannot be reached, where it was looked for, and how to start
  it; the window keeps trying and returns to normal on its own when the Daemon appears.
- Colours follow the product's visual language: amber for focus and attention, slate for structure and text, cyan for
  information and live things.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: the project rail shows each project's state
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | project `alpha` open with 2 live agents and 1 exited agent | the window shows the rail | `alpha` is shown open with 2 live agents |
| 2 (boundary) | project `beta` closed, no agents | the window shows the rail | `beta` is shown closed with 0 live agents |
| 3 (boundary) | no projects registered | the window shows the rail | the rail says there are no projects and how to add one |

### Rule: adding, opening and closing projects
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | a repository folder not yet registered | the Developer adds it | it appears in the rail, closed |
| 2 (happy) | project `alpha` closed | the Developer opens it | `alpha` is shown open |
| 3 (happy) | project `alpha` open | the Developer closes it | `alpha` is shown closed |
| 4 (exception) | a folder that is not a repository | the Developer adds it | nothing is added; the status bar shows the Daemon's reason |

### Rule: the agent list follows the selected project
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `alpha` has agents `a1` (running) and `a2` (exited); `beta` has `b1` | the Developer selects `alpha` | `a1` and `a2` with their status are shown; `b1` is not |
| 2 (boundary) | `alpha` has no agents | the Developer selects `alpha` | the list says there are no agents and how to start one |
| 3 (happy) | `c1` was started by `p1` | the list is shown | `c1` appears indented under `p1` |
| 4 (boundary) | no agent records who started it | the list is shown | the list is flat, oldest first |

### Rule: starting and stopping agents
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `alpha` open | the Developer starts an agent with program `sleep 30`, folder left as suggested | a new running agent appears in `alpha`'s list, working in `alpha`'s folder |
| 2 (boundary) | `alpha` open | the Developer starts an agent and leaves the program empty | the program is the Claude Code agent |
| 3 (exception) | `alpha` closed | the Developer asks to start an agent | refused before asking the Daemon: "open the project first" |
| 4 (exception) | a folder that does not exist | the Developer starts an agent there | no agent appears; the status bar shows the Daemon's reason |
| 5 (happy) | agent `a1` running | the Developer stops it | `a1` is shown exited |

### Rule: the preview follows the selected agent
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent printing `tick 1`, `tick 2`, … | the Developer selects it | the preview shows the ticks, new ones appearing live |
| 2 (happy) | agents `a1` printing `AAA`, `a2` printing `BBB` | the Developer moves from `a1` to `a2` | the preview shows `BBB` and no longer `AAA` |
| 3 (boundary) | an agent that printed `done` and exited | the Developer selects it | the preview shows `done` |
| 4 (boundary) | no agent selected | the window shows the preview | the preview says to select an agent |

### Rule: attaching and merging hand over to the dedicated commands
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent `a1` selected, attach available | the Developer attaches | the window steps aside, the agent's full terminal runs for `a1`; after detaching the window is back as it was |
| 2 (happy) | worktree `wt-1` selected, merge available | the Developer merges it | the merge runs for `wt-1`; its outcome is shown in the status bar |
| 3 (exception) | merge reports a conflict / failure | the Developer merges | the status bar shows the failure and the merge's message |
| 4 (exception) | attach or merge not available in this build | the Developer asks for it | nothing runs; the window explains it is not available yet |

### Rule: command palette
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | palette open | the Developer types `stop` | only actions matching `stop` are listed |
| 2 (happy) | palette open, `Open project` highlighted, `beta` selected and closed | the Developer confirms | `beta` opens and the palette closes |
| 3 (boundary) | palette open | the Developer types text matching nothing | the palette says nothing matches |
| 4 (exception) | no agent selected | the Developer chooses `Stop agent` | nothing runs; the palette/status bar says to select an agent |

### Rule: the Daemon may be away
| # | Given | When | Then |
|---|---|---|---|
| 1 (exception) | no Daemon running | the Developer opens the window | a screen says the Daemon cannot be reached, shows where it looked and how to start it |
| 2 (happy) | the "cannot reach" screen is showing | the Daemon starts | the window returns to the normal layout by itself |
| 3 (boundary) | the window is in use | the Daemon stops | the "cannot reach" screen replaces the layout |

### Rule: stays quick with a full workspace
| # | Given | When | Then |
|---|---|---|---|
| 1 (boundary) | 5 projects, 15 live agents | the window opens and the Developer moves between projects and agents | every project and the selected project's agents show within a couple of seconds; each key press is answered at once |

## Out of Scope
- Messages between agents, inbox views, freezing (arrive with guardrails).
- A spawn-relationship graph, identicons, drag-to-reorder, mouse support.
- Typing into an agent from the preview (attach is the way to interact).
- Removing projects, creating or removing worktrees from the window (available on the command line).
- A desktop app.

## Open Decisions
- How the window learns attach / merge are available while those features are still being built (resolved in PRD/ARCH:
  a setting chosen when the window is assembled; enabled once those commands exist).

## Assumptions
Answered by main-agent during the autonomous run; the owner should review:
1. Keeping up to date is done by asking the Daemon about once a second (the Daemon has no change feed yet).
2. "Live agents" counts agents that have not exited.
3. Starting an agent requires the project to be open; the window refuses otherwise (the Daemon itself does not check).
4. The folder suggested for a new agent is the project's folder; the program default is the Claude Code agent.
5. Merge runs in the background and reports in the status bar; it is not interactive. Attach is interactive and takes
   over the terminal.
6. The family tree shows only once agents record who started them (another feature adds that); until then the list is flat.
7. Keys: arrows / `j` `k` move, `tab` switches pane, `ctrl+k` opens the palette, single-letter shortcuts for the common
   actions, `q` quits. See DESIGN.md.

## Context / Background
- Product spec section 02 (JetBrains-style layout: project rail, agent tree, split panes, Cajex Everywhere palette),
  adapted to a terminal. Visual language: amber, slate, cyan.
- Builds on project-context, worktree-lifecycle and agent-runtime; attach and merge are built in parallel and wired in
  once they land.
- Stages: clarify → prd → design → architecture → implement (code-first) → acceptance → contract → review.
