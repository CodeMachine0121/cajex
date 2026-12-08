# Agent Runtime — Requirements Brief

## Goal
Let the Daemon start and look after agents. The Developer asks the Daemon to start a program (by default the Claude Code
coding agent) on behalf of a project, in a chosen working folder, inside its own terminal. The Daemon owns that agent:
it keeps it running when nobody is watching, remembers its recent screen output so anyone who looks later sees what
happened, lets several people watch it live at once, passes keystrokes to it, follows terminal size changes, and stops
it — together with everything it started — on request. The Daemon keeps a record of every agent so the list survives a
Daemon restart, and it never claims an agent is still running after the Daemon itself was interrupted. The Developer can
try all of this by hand from the command line.

## Requirements
- Start an agent for a project, giving: the project it belongs to, an optional display name, the working folder, the
  program to run (default: the Claude Code agent) and its arguments, extra environment settings, and the initial
  terminal size.
- Every agent gets its own identity, chosen by the Daemon, and belongs to one project for its whole life.
- An agent's life goes: **starting** → **running** → **exited**. An exited agent records how it ended (its exit code), or
  that it was interrupted because the Daemon restarted.
- The agent runs in its own terminal and its own group of processes, so that stopping the agent also ends everything the
  agent started.
- The Daemon keeps each agent's most recent screen output (a bounded amount, the most recent 2 MiB); older output is
  dropped first.
- Anyone may watch an agent: they first see the kept recent output, then new output as it appears, until the agent ends
  or they stop watching. Several watchers may watch the same agent at once and each sees the same output.
- Agents keep running when every watcher leaves.
- The Developer can list agents (all, or only one project's), look at one agent, send keystrokes to a running agent,
  change the terminal size of a running agent, and stop an agent.
- Stopping asks the agent's whole process group to end, and forces it after a short grace period if it does not.
- Agent records are kept across Daemon restarts. An agent the previous Daemon left running is shown as exited, interrupted
  by the restart.
- When the Daemon is asked to stop, it stops all of its agents first.
- Command-line commands let the Developer start, list, stop and watch agents by hand.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: starting an agent
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | an existing folder | start `echo hello` for project `p1` named `greeter` | the agent gets an identity, belongs to `p1`, is named `greeter`, is running or already exited |
| 2 (boundary) | no name given | start `sleep 30` | the agent's name is the program's name, `sleep` |
| 3 (boundary) | no program given | start an agent | the program is the Claude Code agent (`claude`) |
| 4 (boundary) | no terminal size given | start a program that reports its size | it sees 80 columns by 24 rows |
| 5 (happy) | terminal size 120 × 40 | start a program that reports its size | it sees 120 columns by 40 rows |
| 6 (happy) | extra setting `GREETING=hi` | start a program that prints `GREETING` | output contains `hi` |
| 7 (exception) | no project given | start | refused: a project is required; no agent recorded |
| 8 (exception) | working folder does not exist | start | refused: the folder does not exist; no agent recorded |
| 9 (exception) | program cannot be found | start | refused: the program cannot be started; no agent recorded |
| 10 (exception) | terminal size 0 columns | start | refused: invalid terminal size |

### Rule: how an agent ends
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent running `sh -c "exit 0"` | it finishes | exited, exit code 0 |
| 2 (boundary) | agent running `sh -c "exit 3"` | it finishes | exited, exit code 3 |
| 3 (happy) | agent running `sleep 30` | the Developer stops it | exited, ended by the stop |

### Rule: stopping ends the whole agent
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | an agent that started a background helper process | stop the agent | both the agent and its helper are gone |
| 2 (boundary) | an agent that ignores the polite request to end | stop the agent | it is forced to end after the grace period |
| 3 (boundary) | an agent that already exited | stop it again | nothing changes; it stays exited with its original exit code |
| 4 (exception) | unknown agent identity | stop | refused: agent not found |

### Rule: watching an agent
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | an agent that printed `ready` and keeps running | a watcher starts watching | the watcher first sees `ready`, then new output as it appears |
| 2 (happy) | two watchers on the same agent | the agent prints `ping` | both watchers see `ping` |
| 3 (boundary) | an agent that already exited after printing `bye` | a watcher starts watching | sees `bye`, then the watch ends |
| 4 (happy) | a watcher is watching | the agent exits | the watch ends |
| 5 (happy) | the only watcher leaves | — | the agent keeps running |
| 6 (boundary) | an agent printed more than 2 MiB | a watcher starts watching | sees only the most recent 2 MiB; the newest output is included, the oldest is gone |
| 7 (exception) | unknown agent identity | watch | refused: agent not found |

### Rule: typing into and resizing an agent
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | an agent running `cat` | send `hello` and a new line | its output shows `hello` |
| 2 (happy) | a running agent | resize to 100 × 30 | the program now sees 100 columns by 30 rows |
| 3 (exception) | an exited agent | send keystrokes or resize | refused: the agent is not running |
| 4 (exception) | a running agent | resize to 0 rows | refused: invalid terminal size |
| 5 (exception) | unknown agent identity | send keystrokes or resize | refused: agent not found |

### Rule: listing and looking at agents
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agents A (project `p1`) and B (project `p2`) | list all | both, oldest first |
| 2 (happy) | same | list project `p1` | only A |
| 3 (boundary) | same | list project `p9` | empty list |
| 4 (happy) | agent A | look at A | its project, name, folder, program, arguments, status and exit code |
| 5 (exception) | unknown agent identity | look at it | refused: agent not found |

### Rule: records survive the Daemon
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | an agent that exited with code 0 | the Daemon restarts | the agent is still listed, exited with code 0 |
| 2 (exception) | a Daemon crashed while its agent was running | a new Daemon starts on the same home | the agent is listed as exited, interrupted by restart |
| 3 (happy) | a Daemon with a running agent | the Daemon is asked to stop | the agent is stopped first; after restart it is listed as exited |

### Rule: trying it by hand
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | a running Daemon | `cajex agent start --project p1 --dir <folder> -- sleep 30` | prints the new agent's identity |
| 2 (happy) | that agent | `cajex agent list` / `cajex agent list --project p1` | shows it with its status |
| 3 (happy) | an agent that printed `hello` | `cajex agent logs <id>` | prints `hello`, keeps following, ends when the agent exits |
| 4 (happy) | a running agent | `cajex agent stop <id>` | the agent is exited |
| 5 (exception) | no Daemon running | any agent command | told the Daemon cannot be reached; ends unsuccessfully |
| 6 (exception) | `cajex agent start` without project or folder | — | usage error; ends unsuccessfully |

## Out of Scope
- Checking that the project is registered (linked to registered projects later); the project is just a label for now.
- Worktrees, agent tokens, spawning sub-agents, messages, guardrails, freezing.
- Full interactive attach from the command line (a later feature); the `logs` command only watches.
- Detecting whether an agent is waiting for input (idle), queued or frozen.
- Keeping screen output across Daemon restarts.
- Restarting an exited agent.

## Open Decisions
- Exact error messages and the way the identity is generated — PRD / ARCH.
- Grace period length for stop (assumed 5 seconds).

## Context / Background
F3 of `docs/mvp-plan.md`, Wave 1, built in parallel with F1 project-context and F2 worktree-lifecycle, without depending
on them. Stages: clarify → prd → architecture → implement (code-first) → contract → review. Run autonomously; no
questions were put to the owner.

## Assumptions
Decisions taken without the owner, for review:
1. **Project is an unchecked label** until the orchestrator feature links agents to registered projects.
2. **Default name** is the program's name (last part of its path); names need not be unique.
3. **Default terminal size** 80 × 24; both sides must be between 1 and 1000.
4. **Environment:** the agent inherits the Daemon's environment, plus a terminal type setting, plus the extra settings
   (extra settings win).
5. **A failed start leaves no record** (missing folder, program not found): nothing was started, so there is nothing to list.
6. **Exit code for an agent ended by a signal** follows the shell convention 128 + signal number (stop with the polite
   request reads 143, forced 137).
7. **Stop grace period** is 5 seconds; stopping an already exited agent succeeds and changes nothing.
8. **Scrollback size** is 2 MiB per agent, kept in memory only; after a Daemon restart an interrupted agent has no output to replay.
9. **A watcher that cannot keep up is disconnected** rather than slowing the agent or the other watchers.
10. **Daemon stop stops agents** (polite request, then forced) so no agent outlives its Daemon unmanaged. After a crash the
    Daemon does not try to find leftover processes; the operating system hangs them up when their terminal goes away.
11. **List order** is oldest first.
12. **Command-line commands** find the Daemon the same way the Daemon finds its home (`--home`, then the environment, then the default).
