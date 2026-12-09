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
- **Agents do only agent things.** *(Superseded on 2026-12-10 for the actions listed under "Agents manage their own
  descendants" below; still in force for everything else.)* An agent's call may use the agent tools and may ask whether the Daemon is alive.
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

- **Agents manage their own descendants** *(owner decision, 2026-12-10)*. An agent's call that belongs to a known
  agent — made from inside that agent's work, or carrying its valid pass from outside every agent's work — may act on
  the agent's **Agent Subtree**: the agent itself and every agent it spawned, and every agent those spawned, and so on.
  On that subtree it may:
  - agents: stop them, see them (one or the list — the list shows only the subtree), watch their screen, type into them,
    change their screen size;
  - worktrees: merge them (removing them or not), remove them (forced or not — a worktree an agent still works in is
    still refused, as for the Developer), look at their changes and tick files viewed. A worktree belongs to the subtree
    when it was cut for an agent of the subtree **and** no agent outside the subtree that has not ended works in it.
  Everything else stays for the Developer only, for agents too: starting agents through the Developer's command line
  (agents spawn through the agent tools, so the nesting limit, the waiting line and the note limit apply), adding,
  opening, closing and removing projects, freezing and thawing, Terminals, the notes view, and anything on another
  project or outside the subtree.
  A program the Daemon runs (a version-control hook) is an agent's call with no agent: it gets no subtree, only the Health
  Check and the agent tools.
  **Why:** the first version made every Developer action forbidden to agents. The owner ruled that contradicts the
  product: the Developer wants agents to merge, remove worktrees and stop agents — a root agent cleaning up the subtree it
  started is how the owner's own orchestration session finishes its work. "An agent manages its own descendants" keeps
  agents out of their siblings', parents' and other projects' work while giving them that.
- **The Daemon stops on Ctrl-C again** *(review nit N-3)*. `cajex daemon` started in the foreground of a script stops
  cleanly on Ctrl-C (interrupt) and on a stop request (terminate), while the programs the Daemon runs stay recognisable
  as the Daemon's (the protection against hooks is kept).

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

### Rule: an agent manages its own descendants (2026-12-10; replaces examples 3 and 5's reasoning, not their outcome)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 22 (happy) | Root agent R (running) spawned helper H | R's command stops H | H has ended |
| 23 (happy) | R spawned H into a new worktree; H saved work and ended | R's command merges H's worktree and removes it | merged into the base branch; worktree and branch gone |
| 24 (happy) | R spawned H, H spawned G | R's command stops G | G has ended (the subtree is transitive) |
| 25 (happy) | R spawned H into a new worktree with saved work | R's command lists H's worktree changes | the changed files are listed |
| 26 (boundary) | R spawned H; agent S also runs in "shop" | R's command lists the agents of "shop" | R and H only |
| 27 (exception) | R spawned H1 and H2 | H1's command stops H2 (its sibling) | refused, "for the Developer only"; H2 keeps running |
| 28 (exception) | R spawned H | H's command stops R (its parent) | refused; R keeps running |
| 29 (exception) | R runs in "shop", agent B runs in "blog" | R's command stops B | refused; B keeps running |
| 30 (exception) | R spawned H into a new worktree; agent S (not in R's subtree) spawned a helper sharing H's worktree, still running | R's command merges H's worktree | refused; the base branch is unchanged |
| 31 (exception) | R (running) | R's command starts an agent with the Developer's command line | refused (agents spawn through the agent tools) |
| 32 (exception) | R (running) | R's command freezes "shop" | refused |
| 33 (exception) | R placed a version-control hook; the Daemon runs it during R's spawn | the hook lists the agents | refused (a program the Daemon runs has no subtree) |
| 34 (happy) | A call from outside every agent's work carries R's pass | stops R's helper H | H has ended |

### Rule: the Daemon stops on Ctrl-C (N-3)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 35 (happy) | `cajex daemon` runs in the foreground of a script started from a terminal | Ctrl-C | the Daemon stops cleanly |
| 36 (happy) | same | the script's process is asked to terminate | the Daemon stops cleanly |
| 37 (exception) | same; agent R placed a version-control hook | the hook, run during R's spawn, registers a project | refused |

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
8. *(2026-12-10)* **"Cut for an agent" is recorded, not guessed.** A spawn now records whether it cut the worktree it
   links (a shared or Developer-made worktree is linked but not cut). Links recorded before this change count as not
   cut, so agents cannot reach them (fail closed); the Developer still can.
9. *(2026-12-10)* **One refusal for everything outside the subtree:** "this action is for the Developer only, or for an
   agent on itself and the agents it started" — an unknown agent, a sibling, a parent, another project's agent and a
   worktree outside the subtree all read the same, so nothing is revealed about what exists outside the subtree.
10. *(2026-12-10)* **A pass alongside a subtree action must be the caller's own.** From inside an agent's work, a pass
    that is not that agent's is refused as "missing or invalid" (no borrowing, as for the agent tools); the subtree is
    always the subtree of the agent the call is identified as.
11. *(2026-12-10)* **N-3 fix: a small foreground supervisor.** When `cajex daemon` does not already lead its process
    group, it re-starts itself as its own group's leader and stays in the terminal's group to pass Ctrl-C (interrupt),
    terminate and hang-up on to the Daemon, then exits with the Daemon's exit code. If the supervisor itself is killed,
    the Daemon stops cleanly too. Interactive shells, launchd and systemd start it as a group leader already: nothing
    changes there.
12. *(2026-12-10)* Data race at agent exit and check-then-act ordering: the subtree is read at request time and the
    action follows; an agent of the subtree cannot leave the subtree (a parent never changes), and the one destructive
    step that depends on who works in a worktree — removing it — is re-checked under the worktree lock by the existing
    "in use" guard. Accepted.
13. *(2026-12-10)* **The team list names each agent's worktree.** Agents cannot list worktrees (Developer only), so the
    agent tools' team list and the answer of a spawn now carry the worktree's identifier — otherwise an agent could
    never name its Sub-agent's worktree to merge it.
14. *(2026-12-10, review round 4, I-3)* **A merge writes only inside the subtree.** A Sub-agent may be cut from any
    branch, including a sibling's; merging its worktree would write into that sibling's branch. An agent's merge is
    therefore refused unless the branch it writes into belongs to a worktree of its own subtree or to no worktree at
    all (the project folder's branch). Restricting spawn bases was rejected: delegating from a sibling's branch is
    legitimate read access.
15. *(2026-12-10, review round 4, N-4/N-5)* The supervisor ends with 128 + signal when the Daemon is killed by a
    signal and suspends / resumes the Daemon on Ctrl-Z; a leaked "supervised" mark without an inherited pipe is
    ignored.
16. *(2026-12-10, review round 5)* **Branch names are exact.** Spelling a sibling's branch in other letters' case made
    git (on a case-insensitive disk) write into the sibling's branch (I-4); branch existence now compares names
    exactly and merge targets are matched ignoring case. A merge re-checks, under its lock, that the base branch is
    still the one it was allowed to write into (N-6), reading the worktree record there (P-2). Review rounds of this
    change are numbered 4, 5, 6… after the three rounds of the first version; the three-round limit applies to this
    change's rounds (4–6).
17. *(2026-12-10, after review round 6, nits N-9/N-10)* git's own "branch already exists" refusal (a look-alike name on
    a case-insensitive disk) maps to the existing "worktree branch already exists" refusal; look-alike names count as
    the same owner when deciding where a merge writes (fail closed), and PRD §7 says so.

