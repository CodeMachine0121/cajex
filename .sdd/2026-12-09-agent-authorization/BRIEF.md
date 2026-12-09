# Agent Authorization — Requirements Brief

## Goal
Today the Daemon only checks who is calling when an agent uses its agent tools (spawn a helper, list the team, send a
note, read the inbox, report a result). Every other action — starting or stopping agents, typing into them, creating,
merging or removing worktrees, registering, opening or closing projects, freezing and thawing — is accepted from
anyone who can reach the Daemon. Every agent can reach it, because agents run as the Developer on the Developer's
computer. So an agent that was tricked by what it read can start agents with no nesting limit, no waiting line and no
note limit, reach other projects, and merge or delete the worktrees of other agents. On top of that, an agent's pass
stays good for seven days and is never withdrawn: a pass copied out of an agent, or a program the agent left behind,
keeps spawning helpers and emptying inboxes long after the agent ended.

This feature makes the Daemon tell **the Developer's calls** from **an agent's calls**, lets agents do only what the
agent tools allow, and makes an agent's pass stop working the moment its agent ends. The terminal window and the
Developer's command line keep working exactly as before.

## Requirements
- **Who is calling.** A call is an *agent's call* when it is made from inside the work of an agent that has not ended —
  by the agent program itself or by anything it started (a command it runs, the bridge it loads, its turn reminder) —
  or when it carries an agent's pass. Every other call is a *Developer's call*.
  - The Developer's own terminal, the terminal window, attaching to an agent from a terminal, and the Developer's Terminals inside Cajex are
    the Developer's.
  - Once an agent has ended, nothing it left behind counts as inside its work any more.
- **Agents do only agent things.** An agent's call may use the agent tools and may ask whether the Daemon is alive.
  Every other action is refused with a message saying it is for the Developer only, and nothing changes. This covers
  every action of agents, worktrees, projects, Terminals, Changes / Viewed Marks, the notes view and its warnings,
  freezing and thawing — reading actions included (an agent has no business watching another agent's screen or
  another project's notes).
- **The Developer keeps everything.** A Developer's call may do every Developer action, exactly as today. The agent
  tools still need an agent's pass, as today; a Developer's call without a pass is refused there as before.
- **A pass belongs to its agent and lives with it.** A pass is accepted only while its agent has not ended (queued,
  starting, running and frozen agents count as not ended). Once the agent ends — it exits by itself, the Developer
  stops it, or it is found ended after a Daemon restart — its pass is refused as "missing or invalid", like a forged
  one. The seven-day ceiling stays as an outer limit.
- **No borrowing passes.** A call made from inside one agent's work that carries another agent's pass is refused as
  "missing or invalid". (Every agent's start-up files hold its pass and agents of one project can read each other's
  files, so this stops a helper posing as its parent to escape the nesting limit.)
- A call from outside every agent's work carrying a live agent's valid pass acts as that agent (agent tools only).
- Refusals reveal nothing: an unknown, forged, expired, ended or borrowed pass all read the same.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: an agent may not use Developer actions
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | The Developer, in their own terminal | starts an agent in project "shop" | the agent starts |
| 2 (exception) | Agent A (running) runs a command | that command starts a new agent in "shop" | refused, "for the Developer only"; no agent starts |
| 3 (exception) | Agent A (running) runs a command | that command merges agent B's worktree and removes it | refused; B's worktree and branch are untouched |
| 4 (exception) | Agent A (running) runs a command | that command freezes project "shop" | refused; nothing is frozen |
| 5 (exception) | Agent A (running) runs a command | that command lists the agents of project "blog" | refused (reading counts too) |
| 6 (exception) | A program started by agent A, A still running | it registers a new project | refused |
| 7 (boundary) | Agent A (running) runs a command | that command asks whether the Daemon is alive | answered |
| 8 (happy) | The Developer, in a Cajex Terminal of project "shop" | merges a worktree | merged (Terminals are the Developer's) |
| 9 (happy) | The terminal window | shows, freezes and stops agents | works as before |

### Rule: agents keep their agent tools
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 10 (happy) | Agent A (running), its own pass | spawns a helper | spawned, nesting limit and waiting line apply |
| 11 (happy) | Agent A (running), its own pass | reads its inbox | gets its notes |
| 12 (exception) | The Developer, no pass | uses an agent tool | refused, "missing or invalid", as today |

### Rule: a pass works only while its agent has not ended
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 13 (happy) | Agent A running, A's pass | used to send a note | sent |
| 14 (boundary) | Agent A frozen, A's pass | used to list the team | answered (frozen has not ended) |
| 15 (exception) | Agent A stopped by the Developer, A's pass | used to spawn a helper | refused, "missing or invalid"; nothing spawned |
| 16 (exception) | Agent A exited by itself, A's pass | used to read A's inbox | refused; the notes stay unread |
| 17 (exception) | Daemon restarted, A found ended, A's pass | used for any agent tool | refused |
| 18 (exception) | A's pass is seven days old, A still running | used | refused (outer limit, as today) |

### Rule: a pass cannot be borrowed
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 19 (exception) | Helper H (depth 2) carries parent P's pass from inside H's work | spawns a helper | refused, "missing or invalid" |
| 20 (happy) | A call from outside every agent's work carries running agent A's pass | lists the team | answered as agent A |
| 21 (exception) | A call from outside every agent's work carries running agent A's pass | starts an agent (Developer action) | refused, "for the Developer only" |

## Out of Scope
- Separating agents from the Developer at the level of the computer's user accounts or a sandbox. Agents run as the
  Developer; a program written on purpose to break away from its agent's work and then call with no pass can still pass
  as the Developer. This feature closes the ordinary routes (the command line, the bridge, borrowed or stale passes).
- Shortening the seven-day ceiling or rotating the signing secret.
- Asking the agent to do Developer actions on the Developer's behalf (typing into an agent "merge this for me" no
  longer works through the agent; the Developer does it in the window or their own terminal).
- New screens or messages in the terminal window.

## Open Decisions
- How the Daemon recognises "inside an agent's work" on the supported systems (macOS first, Linux best-effort) — PRD/ARCH.

## Assumptions
Made autonomously while the owner was away (recommended / best-practice choice each time):
1. **Identity by where the call comes from, not by a Developer password.** A Developer secret file would sit in the
   Cajex Home that every agent can read, so it would protect nothing. The only fact agents cannot fake by copying a
   file is that their commands run inside their own work.
2. **Allow-list for agents:** agent tools + "is the Daemon alive" only; everything else Developer-only, reads included.
   Smallest rule, nothing to keep in step when new Developer actions are added (new ones are Developer-only by default).
3. **Pass validity follows the agent's life** (not ended = valid), checked on every call; no separate revocation list.
4. **Borrowed passes refused** when the call comes from inside a different agent's work.
5. A pass used from outside every agent's work is still honoured while its agent lives (keeps the bridge, hooks and
   existing tests working; the stale-pass hole is closed by rule 3).
6. Jev flagged worktree, Daemon, terminal, Terminal, pass and agent tools as technical language; they are Cajex's
   domain vocabulary (UL-MAP), so they are kept.
7. Jev sized this as large (0.74); stages: clarify → prd → architecture → implement (code-first) → improve-codebase →
   contract → review.

## Context / Background
- From a verified codebase review: only the agent-tools service checks passes; agent, worktree, project and freeze
  services accept anyone; passes live seven days and are never withdrawn.
- Every agent starts in its own session and process group (guardrails / kill switch), which is what makes "inside an
  agent's work" recognisable.
- Owner away: no clarification round; examples confirmed by the main agent against the task statement.
