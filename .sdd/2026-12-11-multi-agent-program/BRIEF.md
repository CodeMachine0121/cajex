# Multi Agent Program — Requirements Brief

## Goal
Today an agent is fully at home in Cajex only when it is Claude Code: only Claude Code can use the Agent Tools, receive
Turn Reminders and have its folder trusted. The Developer wants four more agent programs — Codex, OpenCode, Junie and
Antigravity — to be first-class agents too, so that one team can mix them (for example a lead on Claude Code and a
reviewer on Codex). All four are delivered together, each as one interchangeable kind of Agent Program behind the same
idea, so a sixth program later means adding one more kind, not reworking the rest.

## Requirements
- The Developer chooses a **default Agent Program** when starting the Daemon; with no choice it is Claude Code.
- A spawning agent may name the Agent Program of its Sub-agent; with none named the Sub-agent runs the default.
- Only the five supported Agent Programs can run as agents: Claude Code, Codex, OpenCode, Junie, Antigravity. Any other
  program is refused, whether a spawning agent or the Developer asks for it.
- An Agent Program can be used only when it is installed. It counts as installed when it is found under its usual name,
  or at the place the Developer pointed to for it. A place that does not exist leaves it not installed and is warned
  about when the Daemon starts.
- Each Agent Program has its own settings, chosen by the Developer: where it is, the extra options it starts with, and
  the models a spawning agent may choose for it (its Allowed Models).
- A spawning agent may choose a **Permission Level** for its Sub-agent: *ask every time*, *approve edits*, or *approve
  everything*. With none chosen it is *ask every time*. It can never exceed the highest level the Developer allows when
  starting the Daemon. Cajex turns the level into whatever that Agent Program needs, so the spawner never has to know.
  The Developer tells the lead agent which level to use; the lead chooses it on the Developer's behalf.
- Every supported Agent Program joins the team: it can spawn, list, message and report like a Claude Code agent.
- An Agent Program that cannot receive Turn Reminders still joins the team, **degraded**: the team list and its tile
  say it has no Turn Reminder, and it sees messages only when it reads its Inbox.
- In the Terminal UI, starting an agent opens a picker of the five Agent Programs; installed ones are shown in normal
  colour, the others dimmed and marked not installed and cannot be chosen; the default is chosen beforehand.
- Folder Trust covers every Agent Program that asks whether to trust a folder, under the one existing switch.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: choosing the Agent Program of a Sub-agent (default: Claude Code)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | Codex is installed | a Sub-agent is spawned naming Codex | the Sub-agent runs Codex |
| 2 (happy)     | — | a Sub-agent is spawned naming no program | the Sub-agent runs Claude Code |
| 3 (exception) | OpenCode is not installed | a Sub-agent is spawned naming OpenCode | refused: "OpenCode is not installed"; nothing is created |
| 4 (exception) | — | a Sub-agent is spawned naming Aider | refused, listing the five supported Agent Programs |
| 5 (boundary)  | the default Agent Program is not installed | a Sub-agent is spawned naming no program | refused: "the default agent program is not installed" |

### Rule: an Agent Program is usable only when installed
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | Codex is found under its usual name | the Daemon checks Codex | Codex is usable |
| 2 (happy)     | OpenCode is only a shortcut in the Developer's personal shell settings; the Developer pointed to where it is | the Daemon checks OpenCode | OpenCode is usable |
| 3 (exception) | OpenCode is only a shortcut in the Developer's personal shell settings; no place given | the Daemon checks OpenCode | OpenCode counts as not installed |
| 4 (exception) | the Developer pointed Junie to a place that does not exist | the Daemon starts | Junie counts as not installed; the Daemon warns about it |

### Rule: models are allowed per Agent Program (Codex allows GPT-5.5; Claude Code allows Opus)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | — | a Sub-agent is spawned on Codex with GPT-5.5 | it runs Codex on GPT-5.5 |
| 2 (exception) | — | a Sub-agent is spawned on Codex with Opus | refused, listing Codex's Allowed Models |
| 3 (boundary)  | — | a Sub-agent is spawned on Codex naming no model | it runs Codex with the Developer's options for Codex |
| 4 (exception) | OpenCode has no Allowed Models | a Sub-agent is spawned on OpenCode naming a model | refused: "no model may be chosen for this agent program" |

### Rule: the spawner chooses the Permission Level (Developer's highest allowed: *approve edits*)
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | — | the lead spawns a coder at *approve edits* | the coder edits files without asking and still asks before anything else, whichever Agent Program it runs |
| 2 (happy)     | — | a Sub-agent is spawned naming no level | it runs at *auto* (changed in the PRD, 2026-12-11) |
| 3 (boundary)  | — | a Sub-agent is spawned at exactly the highest allowed level | allowed |
| 4 (exception) | — | a Sub-agent is spawned at *approve everything* | refused, naming the highest allowed level |
| 5 (exception) | the chosen Agent Program has no such level | a Sub-agent is spawned at that level | refused, listing the levels that Agent Program offers |

### Rule: every supported Agent Program joins the team; one without Turn Reminders is degraded
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)    | a Sub-agent runs Codex | it spawns, messages and reports its result | each works as for a Claude Code agent |
| 2 (degraded) | the Agent Program cannot receive Turn Reminders | it joins the team | the team list and its tile say "no turn reminder"; a message waits until it reads its Inbox |
| 3 (happy)    | the agent runs Claude Code | it is listed | no degraded mark |

### Rule: programs other than the five supported are refused
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (exception) | — | the Developer starts a plain command shell as an agent | refused: "not a supported agent program; open a Terminal for that" |
| 2 (boundary)  | — | the Developer starts OpenCode by naming exactly where OpenCode's program is | accepted as OpenCode |

### Rule: the Terminal UI picker of Agent Programs
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | Claude Code and Codex installed | the Developer starts an agent | the picker lists all five; Claude Code and Codex in normal colour, the other three dimmed and marked not installed; the default is chosen beforehand |
| 2 (exception) | Junie not installed | the Developer picks Junie | it cannot be confirmed; the picker says it is not installed |
| 3 (boundary)  | the default is not installed | the picker opens | the first installed Agent Program is chosen beforehand |
| 4 (exception) | none installed | the picker opens | it says no agent program is available; nothing can be started |

### Rule: Folder Trust for every Agent Program that asks
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)    | an Agent Program asks whether to trust a new folder; Folder Trust is on | an agent of it starts there | the Daemon marks that folder trusted first, as it does for Claude Code today |
| 2 (boundary) | an Agent Program never asks about trust | an agent of it starts | nothing is marked |

## Out of Scope
- Passing each permission question a running Sub-agent meets to its Parent Agent one by one, to answer then.
- Agent Programs other than the five named.
- Installing, updating or signing in to any Agent Program for the Developer.

## Open Decisions
Items the PRD author should resolve:
- How each Agent Program is given the agent tools, receives Turn Reminders, maps each Permission Level and is asked about
  folder trust — to be checked against each program's current documentation before the architecture is fixed
  (Codex is not installed on the Developer's machine yet).
- Refusing unsupported programs changes how the acceptance checks stand in for a real agent today; they need another way.
- How agents recorded before this change, which ran a program now unsupported, are shown after the upgrade.
- Which Agent Programs offer which Permission Levels, and what the Developer's highest allowed level is by default.

## Context / Background
- Owner decisions (2026-12-11): all four programs in one feature behind one abstraction; teams may mix programs; a
  program lacking Turn Reminders is degraded and marked, not refused; usable programs are the installed ones; the
  default when none is named is the Developer's default; each program has its own settings; the lead chooses the
  Permission Level on the Developer's behalf; unsupported programs are always refused; the Terminal UI offers a
  coloured picker.
- Antigravity was checked on the Developer's machine: it runs as an interactive program, lets the caller choose its model,
  accepts settings for one session only and can use Cajex's agent tools, so it can be an agent.
- On the Developer's machine OpenCode is only a shortcut in the Developer's personal shell settings, and Codex is not installed.
- Jev sized this as large (0.67). Stages: clarify → prd → architecture → implement (code-first) → improve-codebase →
  contract, run as a Tier 2 feature (it changes what agents can ask Cajex for).
