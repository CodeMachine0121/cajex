# Orchestrator for Agents — Requirements Brief

## Goal
Let the agents of one project work as a team. Every agent the Daemon starts receives a personal pass that says which
project it belongs to, which agent it is and how deep in the spawn tree it sits. Through a small bridge that every
Claude Code agent loads automatically, an agent can ask the Daemon to spawn a helper (a sub-agent with its own fresh
worktree and branch), see the agents of its own project, send notes to them, read the notes sent to it, and — when it
is a sub-agent that finished its task — report the result to the agent that spawned it, with a summary of how much it
changed. The Daemon decides everything from the pass: an agent can never pick another project, so one project's
agents can never see, reach or message another project's agents. Unread notes are also handed to Claude Code agents
automatically at every turn, so a note is not missed just because the agent forgot to look. From now on an agent can
only be started for a project that is registered and open. The Developer can try every step by hand from the command
line.

## Requirements
- Every agent the Daemon starts gets a pass binding it to its project, its own identity and its spawn depth, valid for
  a limited time (seven days). The pass is signed with a secret that only the Developer's Cajex Home holds.
- The agent receives its pass and the location of the Cajex Home when it starts, so the bridge can reach the Daemon.
- Every request coming through the bridge is answered for the project named in the pass, and only that project. No
  request lets the caller name a project. A missing, altered, forged or expired pass is refused.
- Starting an agent now requires a registered project that is open; the project may be named by identifier or by
  display name, and the agent is recorded under the project's identifier.
- An agent remembers which agent spawned it (none for a root agent) and its spawn depth (root = 0, each spawn adds 1).
- **Spawn a helper:** given a name, a role (architect, coder, reviewer, tester, researcher), a task and optionally a
  base branch, the Daemon creates a worktree in the caller's project repository, starts the helper there one level
  deeper than the caller, and starts the Claude Code agent with the task as its first message. Without a base branch
  the helper works from the caller's branch (for a root agent: the repository's current branch).
- **List agents:** the caller sees every agent of its own project (and none of any other), with name, role, state,
  parent, depth and — for helpers — branch.
- **Send a note** to another agent of the same project. An agent of another project, or an unknown agent, is "not
  found" from the caller's point of view.
- **Read the inbox:** the caller receives its unread notes, oldest first, and they are then marked read; the same note
  is never handed out twice.
- **Report a result:** a helper sends its parent a result report containing its summary and how many files, added
  lines and removed lines its worktree changed compared with where it started from. A root agent has no parent and
  cannot report.
- Every Claude Code agent the Daemon starts is set up to load the bridge and to show its unread notes at the start of
  every turn and when it is about to stop.
- The Developer chooses extra start options for spawned Claude Code agents (for example how freely they may act);
  none by default. The program used for spawned agents can also be changed (Claude Code by default), so the feature
  can be tried without running Claude Code.
- Command-line commands let a person holding a pass spawn, list, send, read and report by hand, and show how the
  inbox looks to an agent at a turn.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: the pass decides the project
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | root agent R1 of project Shop | R1 lists agents | sees Shop's agents only |
| 2 (exception) | agent B1 of project Blog; R1 of Shop | R1 sends a note to B1 | refused: agent not found; B1's inbox stays empty |
| 3 (exception) | no pass | any request | refused: missing or invalid pass |
| 4 (exception) | R1's pass with one character changed | any request | refused: missing or invalid pass |
| 5 (boundary) | a pass issued eight days ago | any request | refused: missing or invalid pass |
| 6 (boundary) | a pass issued six days ago | any request | answered |

### Rule: agents belong to open projects
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Shop registered and open | start an agent for `Shop` (by name) | started, recorded under Shop's identifier, depth 0, no parent |
| 2 (exception) | no project called `Ghost` | start an agent for `Ghost` | refused: project not found |
| 3 (exception) | Shop registered but closed | start an agent for Shop | refused: project is not open |

### Rule: spawning a helper
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | root R1 of open Shop, repository on branch `main` | R1 spawns `Worker Auth`, coder, task "add login" | new worktree on branch `cajex/worker-auth` from `main`; helper runs there, depth 1, parent R1, role coder; its first message is "add login" |
| 2 (boundary) | helper H1 (depth 1) on branch `cajex/worker-auth` | H1 spawns `Tester` without a base branch | the new worktree starts from `cajex/worker-auth`; depth 2, parent H1 |
| 3 (happy) | branch `develop` exists | R1 spawns with base branch `develop` | the worktree starts from `develop` |
| 4 (exception) | — | spawn with role `manager` | refused: unknown role; nothing created |
| 5 (exception) | — | spawn with an empty task or empty name | refused; nothing created |
| 6 (exception) | a helper named `Worker Auth` already has its branch | spawn `Worker Auth` again | refused: branch already exists |
| 7 (exception) | Shop was closed after R1 started | R1 spawns | refused: project is not open; nothing created |
| 8 (exception) | base branch `nope` does not exist | R1 spawns with base `nope` | refused: base branch not found; nothing created |
| 9 (happy) | the Developer chose the extra start option "accept edits without asking" | R1 spawns | the helper's Claude Code is started with that option |

### Rule: notes and the inbox
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | R1 and H1 of Shop | R1 sends "use JWT" to H1; H1 reads its inbox | H1 gets one note "use JWT" from R1 |
| 2 (boundary) | H1 already read that note | H1 reads again | nothing |
| 3 (happy) | two notes sent in order "a", "b" | H1 reads | "a" then "b" |
| 4 (exception) | — | R1 sends an empty note | refused: the note is empty |
| 5 (exception) | unknown agent identity | R1 sends a note | refused: agent not found |

### Rule: reporting a result
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | H1 (parent R1) added one new file with 3 lines in its worktree | H1 reports "login done" | R1's inbox has a result report from H1 with "login done" and 1 file changed, 3 added, 0 removed |
| 2 (boundary) | H1 changed nothing | H1 reports | the report says 0 files changed |
| 3 (exception) | R1 is a root agent | R1 reports | refused: no parent to report to |

### Rule: notes reach Claude Code each turn
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | H1 has one unread note | a turn of H1 begins | the note is shown to H1 and marked read |
| 2 (happy) | H1 has one unread note | H1 is about to stop | H1 is told to continue and shown the note |
| 3 (boundary) | H1 has no unread note | a turn begins or H1 is about to stop | nothing is shown; H1 is not held back |
| 4 (happy) | the Daemon starts any Claude Code agent (root or helper) | — | the agent is set up with the bridge and the turn hooks |
| 5 (boundary) | the Daemon starts a program that is not Claude Code | — | it receives its pass but no Claude Code set-up |

## Out of Scope
- Spawn depth limit, waiting queue when a project has too many agents, note rate limit, freezing (next feature).
- Merging a helper's worktree, attaching to an agent, the terminal UI.
- Keeping the work tree in sync with the parent branch; automatic merge on success.
- Typing notes into a busy agent's terminal (the "nudge").
- Using roles as behaviour templates: the role is recorded and shown only.
- Removing a helper's worktree when it ends.

## Open Decisions
Items the PRD author should resolve:
- Exact wording of refusals and of the note text shown at a turn.

## Context / Background
Feature F5 of `docs/mvp-plan.md`, absorbing F4 (agent pass). Builds on project-context (open projects), worktree-lifecycle
(worktrees) and agent-runtime (agents). Stages: clarify → prd → architecture → implement (code-first) → contract → review.

### Assumptions (autonomous run — for the owner's review)
1. Pass lifetime is seven days; an agent running longer loses access to the bridge (no renewal yet).
2. An agent of another project is reported as "not found" rather than "forbidden", so one project cannot even learn
   that another project's agent exists.
3. Listing shows every agent of the project, exited ones included, oldest first.
4. The change count in a result report covers everything in the helper's worktree — committed, not yet committed and
   new files (except ignored ones) — compared with the point where the helper's branch left its base branch.
5. Notes to an exited agent are accepted and kept.
6. Spawning one helper name twice in a project is refused (its branch already exists) instead of renaming.
7. The pass is not tied to the agent still running; it is only tied to its project, identity, depth and expiry.
8. The task is handed to Claude Code verbatim as its first message; nothing is added around it.
9. A person can obtain a pass for hand testing by starting an agent whose program prints its pass.
