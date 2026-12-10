# Follow-up core — Requirements Brief

## Goal

Close the three non-window follow-ups left in `docs/progress.md`: the Developer's Terminals come back after the Daemon
restarts, an agent can ask for a specific model for a Sub-agent within the models the Developer allows (so the Tier 2
review really runs on a different model), and an agent the Daemon starts in a folder Claude Code has not seen before no
longer stops at Claude Code's "do you trust this folder?" question waiting for someone to type an answer.

## Requirements

### A. Terminals come back after a Daemon restart

- A Terminal that was still open when the Daemon stopped (or ended unexpectedly) is opened again the next time its
  Project is opened: same Project, same place (project folder or the same worktree), same Terminal Name, in the same
  order as before.
- What ran inside it cannot survive: the restored Terminal is a fresh shell with an empty screen.
- Only Terminals the Developer left open come back. A Terminal whose tab the Developer closed, whose shell ended by
  itself, or whose Project the Developer closed does not come back.
- A Terminal whose place no longer exists (worktree removed, folder gone) is not restored and is forgotten.
- Forgetting a Project (removing it from Cajex) forgets its Terminals too.
- Restoring never opens a Terminal in a Project that is not open.

### B. A Sub-agent can be spawned on a chosen model

- The Developer lists, when starting the Daemon, which models spawning agents may choose (the Allowed Models). By
  default the list is empty: no agent may choose a model.
- An agent spawning a Sub-agent may name a model. A model on the list is used for that Sub-agent only; any other model
  is refused with a message naming the allowed ones, and nothing is started.
- Naming no model changes nothing: the Sub-agent runs with the Developer's Spawn Settings exactly as today.
- A chosen model replaces whatever model the Developer's Spawn Settings name, for that Sub-agent only; every other
  Spawn Setting stays.
- The chosen model is visible when agents list their team.
- The Tier 2 process uses it: the review agent is spawned on a model other than the author's when the Daemon allows
  one; the fresh sub-session is the fallback when it does not.

### C. No manual answer to Claude Code's folder trust question

- Before the Daemon starts Claude Code in a folder (a Root Agent or a Sub-agent), it marks exactly that folder as
  trusted in Claude Code's own settings, so the trust question is not asked.
- Nothing else in Claude Code's settings changes: no other folder, no other permission, no tool approvals.
- A folder that Claude Code already trusts (itself or a folder above it) is left alone: the settings are not touched.
- Before changing Claude Code's settings the Daemon keeps a copy of them as they were.
- If Claude Code's settings cannot be read or understood, or do not exist yet, the Daemon leaves them alone and still
  starts the agent (the Developer answers the question as before).
- The Developer can turn the behaviour off when starting the Daemon. It is on by default.
- Programs other than Claude Code are never affected.

## Examples (Specification by Example)

### Rule A1: a Terminal left open comes back when its Project is next opened

| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Project `shop` open with Terminals `main` and `auth-worker` | Daemon stops, starts again, Developer opens `shop` | `shop` has Terminals `main` and `auth-worker` again, running, in that order, empty screens |
| 2 (boundary) | Project `shop` open with `main` and `main (2)` | Daemon restarts, `shop` opened | Both come back with the same names (`main`, `main (2)`) |
| 3 (boundary) | Daemon restarted, `shop` not opened yet | Developer lists `shop`'s Terminals | None (Project closed) |
| 4 (exception) | Daemon ended unexpectedly while `shop` had `main` open | Daemon starts, `shop` opened | `main` comes back |

### Rule A2: only Terminals the Developer left open come back

| # | Given | When | Then |
|---|---|---|---|
| 1 | Developer closed the tab `main (2)` before the restart | Restart, `shop` opened | `main (2)` does not come back |
| 2 | `main`'s shell ended by itself (exited tab) before the restart | Restart, `shop` opened | `main` does not come back |
| 3 | Developer closed Project `shop` (its Terminals ended) | Restart, `shop` opened | No Terminal comes back |
| 4 | Restored Terminals are open | Daemon restarts again, `shop` opened | They come back again |

### Rule A3: a Terminal whose place is gone is forgotten

| # | Given | When | Then |
|---|---|---|---|
| 1 | Terminal `auth-worker` was in a worktree removed while the Daemon was down | `shop` opened | `main` comes back, `auth-worker` does not, and it never comes back later |
| 2 | Project `shop` forgotten while closed | `shop` registered again and opened | No Terminal comes back |

### Rule B1: the model choice is bounded by the Allowed Models

| # | Given (Allowed Models) | When an agent spawns with model | Then |
|---|---|---|---|
| 1 (happy) | opus, sonnet | sonnet | Sub-agent starts on sonnet; the team list shows sonnet |
| 2 (exception) | opus, sonnet | haiku | Refused: "model not allowed (allowed: opus, sonnet)"; nothing starts |
| 3 (boundary) | none (default) | sonnet | Refused: no model may be chosen |
| 4 (boundary) | none | no model | Starts as today with the Spawn Settings |
| 5 (boundary) | opus, sonnet | no model | Starts as today; the team list shows no model |
| 6 (exception) | opus | ` opus ` (blanks around it) | Treated as opus |

### Rule B2: a chosen model replaces the Spawn Settings' model for that Sub-agent only

| # | Given | When | Then |
|---|---|---|---|
| 1 | Spawn Settings name model sonnet and edit permission; opus allowed | Spawn with opus | Sub-agent runs on opus, still with edit permission |
| 2 | Same | Next spawn names no model | That Sub-agent runs on sonnet |

### Rule C1: Claude Code is started without the trust question

| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | New repository `blog`, Claude Code never asked about it | Developer starts a Root Agent in `blog` | `blog` is marked trusted, a copy of Claude Code's settings as they were is kept, the agent starts without the question |
| 2 (boundary) | Claude Code already trusts `shop` | A Sub-agent starts in a worktree inside `shop` | Settings untouched, no copy made |
| 3 (boundary) | Claude Code already trusts `blog` exactly | Agent starts in `blog` | Settings untouched |
| 4 (exception) | Claude Code's settings file missing or unreadable | Agent starts in `blog` | Settings left alone, agent still starts |
| 5 (exception) | Behaviour turned off by the Developer | Agent starts in `blog` | Settings untouched |
| 6 (exception) | Agent program is not Claude Code | Agent starts in `blog` | Settings untouched |
| 7 | `blog` trusted by Cajex; settings had other folders and preferences | Settings read afterwards | Everything else is as it was |

## Out of Scope

- Keeping a Terminal's programs or screen across a restart (impossible: processes end with the Daemon).
- Reopening Projects automatically after a restart (Projects stay closed until the Developer opens them).
- Choosing a model for a Root Agent (the Developer already types its whole command line).
- Choosing a program other than the Spawn Program per spawn.
- Removing trust marks Cajex added.

## Open Decisions

Resolved by main-agent (see Assumptions); none left for the PRD.

## Assumptions

Owner away; main-agent decided these (CLAUDE.md "Flow (Tier 2)"):

1. **"Restore" means reopen, at the next open of the Project.** Projects are closed after every restart (UL-MAP "Open
   / Closed Project"), so Terminals cannot come back at Daemon start; they come back when their Project is next opened.
   Reopening Projects automatically would change a confirmed rule and is out of scope.
2. **Which Terminals come back:** only those still open when the Daemon stopped or crashed. Closing a tab, a shell that
   exits by itself and closing the Project are the Developer's choices and are honoured.
3. **A restored Terminal keeps its identity** (same Terminal, same name and number), not only its place.
4. **A Terminal whose place is gone is forgotten**, not moved to the project folder: moving it would put a shell where
   the Developer did not open one.
5. **Allowed Models default to none**, so nothing changes until the Developer opts in; an empty list refuses every
   model choice rather than allowing any (an agent could otherwise pick an expensive model).
6. **A chosen model replaces the Spawn Settings' model** instead of being added after it, so the program never sees two
   model choices.
7. **The model choice is recorded with the agent and shown in the team list**, so the main-agent can check that the
   reviewer runs on a different model than the author.
8. **No per-launch way exists to skip Claude Code's trust question** (Claude Code 2.1.341: it is skipped only in
   non-interactive mode, which agents are not, and the only flag that skips it also drops every permission check).
   So the Daemon marks the exact launch folder as trusted in Claude Code's own settings, only when not already trusted,
   keeps a copy first, and never changes anything else. On by default because the owner asked for the manual step to
   go; an off switch exists.
9. **Trust is marked for every Claude Code agent the Daemon starts** (Root Agents and Sub-agents), not only Root Agents:
   a Sub-agent in a project folder outside any trusted folder hits the same question.
10. **A missing settings file is left missing**: creating it could skip Claude Code's own first-run set-up.

## Context / Background

- Source: `docs/progress.md` "Open follow-ups" rows "Terminals are not restored after a Daemon restart", "Spawned
  agents cannot choose a model", "Claude Code's first 'trust this folder?' prompt".
- Tier 2: B changes the agent-tool protocol and the spawn path; C runs on every agent launch (Sensitive paths).
- Sizing: Jev not consulted (autonomous run). Stages: clarify → prd → architecture → implement (code-first) +
  independent acceptance tests → contract → review → pr-prep.
- A parallel team (followup-tui) owns the window follow-ups; this feature does not touch `tui/`.
- Jev flagged every rule as "technical language". Kept as written: Daemon, Terminal, shell, worktree, Project, agent,
  Sub-agent, model, Spawn Settings and Claude Code are this product's domain vocabulary (`.sdd/PLAYBOOK.md` step 1,
  `.sdd/UL-MAP.md`); the brief names no code, storage or protocol detail.
