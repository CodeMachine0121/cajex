# Skeleton — Requirements Brief

## Goal
Give Cajex a body every later capability can grow into: one program the developer installs once, that can run as the
background Daemon on their machine, answer "are you alive?" from local clients, keep its records in a private home
folder, and refuse anyone else on the machine. The other entry points (the terminal UI, attaching to an agent, the
agent-side bridge) exist by name but say plainly that they are not available yet. The same body gives the team a
repeatable way to prove behavior end to end: start a throwaway Daemon with throwaway records and a throwaway
repository, talk to it like a real client would, and leave nothing behind.

## Requirements
- One program, several commands: start the Daemon, open the terminal UI, attach to an agent, run the agent bridge.
- Only "start the Daemon" works in this feature; the other three report "not implemented yet" and end unsuccessfully.
- An unknown command, or no command at all, shows the list of commands and ends unsuccessfully.
- The Daemon keeps everything under one Cajex home folder: by default a hidden Cajex folder in the user's home;
  the developer can point it elsewhere when starting the Daemon or through their environment. An explicit choice at
  start-up wins over the environment, which wins over the default.
- The home folder is created if missing, readable only by its owner.
- The Daemon is reachable only from this machine, only through a private address inside the home folder, and only by
  the user who owns it.
- While running, the Daemon answers a health question from a client with "serving" and its version.
- The Daemon opens its record store inside the home folder on start-up and prepares it so later features can add
  their own kinds of records without any manual setup step.
- Only one Daemon may run per home folder. A second one refuses to start and says a Daemon is already running.
  A leftover address from a Daemon that crashed does not block a new start.
- Asked to stop (from its terminal or by the operating system), the Daemon finishes in-flight questions, closes its record store,
  removes its address and exits successfully.
- The developer can refresh the agreed vocabulary between clients and the Daemon with one standard step, without
  installing extra tools by hand.
- The team has a reusable test kit that starts a real Daemon in a throwaway home folder with a throwaway record store,
  hands back a connected client, can create a throwaway repository, and cleans everything up when the test ends.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: only the Daemon command works yet
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | — | developer runs the terminal UI command | told "not implemented yet"; ends unsuccessfully |
| 2 (happy) | — | developer runs the attach command | told "not implemented yet"; ends unsuccessfully |
| 3 (happy) | — | developer runs the agent bridge command | told "not implemented yet"; ends unsuccessfully |
| 4 (exception) | — | developer runs an unknown command `frobnicate` | shown the command list; ends unsuccessfully |
| 5 (boundary) | — | developer runs the program with no command | shown the command list; ends unsuccessfully |

### Rule: where the home folder is
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | no choice at start-up, no environment setting | Daemon starts | uses the hidden Cajex folder in the user's home |
| 2 (happy) | environment points to folder A | Daemon starts | uses folder A |
| 3 (boundary) | environment points to A, start-up choice says B | Daemon starts | uses B |
| 4 (boundary) | folder A does not exist yet | Daemon starts with A | A is created, owner-only |

### Rule: the Daemon answers health questions
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Daemon running | the owner's client asks "are you alive?" | answer "serving" with the program version |
| 2 (exception) | Daemon not running | client asks | client cannot connect |

### Rule: only the owner, only on this machine
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Daemon running | look at its address | only the owner may use it; no network address is opened |
| 2 (boundary) | Daemon running | look at the home folder | only the owner may enter it |

### Rule: one Daemon per home folder
| # | Given | When | Then |
|---|---|---|---|
| 1 (exception) | a Daemon is running on home A | a second Daemon starts on home A | second refuses, says one is already running, ends unsuccessfully; first keeps serving |
| 2 (boundary) | a previous Daemon on home A crashed and left its address behind | a new Daemon starts on home A | it starts normally and serves |
| 3 (happy) | a Daemon runs on home A | a Daemon starts on home B | both run |

### Rule: clean stop
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Daemon running | asked to stop | exits successfully; its address is gone |
| 2 (happy) | Daemon stopped cleanly | a new Daemon starts on the same home | starts normally; previous records are still there |

### Rule: record store ready on start-up
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | fresh home folder | Daemon starts | a record store exists inside the home folder |
| 2 (boundary) | test kit run | Daemon starts | records live only in memory and vanish when the test ends |

### Rule: the test kit leaves nothing behind
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | a test started a Daemon and a throwaway repository | the test ends | no Daemon still running, no folders left |
| 2 (boundary) | two tests each start their own Daemon at the same time | both ask "are you alive?" | each reaches only its own Daemon |
| 3 (exception) | a test fails half-way | the test ends | no Daemon still running, no folders left |

## Out of Scope
- Any project, agent, worktree, token, message or merge behavior (later features).
- A working terminal UI, attach, or agent bridge.
- Running the Daemon in the background automatically (start-on-login, detaching from the terminal).
- Network access from other machines; multiple users.
- A command to stop a running Daemon (the developer stops it from its terminal or with a signal).

## Open Decisions
- Exact wording of the "already running" and "not implemented yet" messages.
- Which conventions later features follow (contract layout, registration, error mapping, test-kit API) — fixed in ARCH.

## Context / Background
F0 of `docs/mvp-plan.md`, Wave 0. Stages: clarify → prd → architecture → implement (code-first) → contract → review.
Run autonomously; no questions were put to the owner.

## Assumptions
Decisions taken without the owner, for review:
1. **Exit codes:** stubs and unknown commands end unsuccessfully (non-zero), so scripts don't mistake them for success.
2. **Precedence:** start-up choice > environment setting > default hidden Cajex folder in the user's home.
3. **Second Daemon on the same home is refused**, not allowed to take over; a stale address left by a crash is reclaimed.
4. **Health answer carries the program version** so clients can detect a mismatched Daemon later.
5. **Stopping** is from the Daemon's terminal or by the operating system only; no stop command in F0.
6. **Test kit record store is in-memory**, as required by the testing rules; the production Daemon stores records in a
   file inside the home folder.
7. **No extra input to the unavailable commands** is checked (e.g. `attach` without an agent still says "not implemented yet").
