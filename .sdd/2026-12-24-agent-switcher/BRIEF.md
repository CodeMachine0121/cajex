# Agent Switcher — Requirements Brief

## Goal
The Developer reaches every agent of the Current Project through one pop-up that shows who started whom, and puts the
chosen one into the tile they are looking at. The line of agent names below the tiles goes away, and tiles of agents that
somebody else stopped close by themselves.

## Current State
**Foundation exists** — agents without room are named in one line at the bottom and swapped in with `tab` and `enter`; the
messages can already jump to an agent. There is no list of all agents and no view of who started whom. Every ended agent
keeps its tile until the Developer closes it.

## Changes to Earlier Behavior
| Earlier feature | Previously | Now | Why |
|---|---|---|---|
| 2026-12-09-workspace-pages | Line of names, `tab` steps through it | Agent Switcher only | One readable way to switch |
| 2026-12-09-workspace-pages | Every ended agent keeps its tile | Not when somebody else stopped it | Closing it was a chore |
| 2026-12-14-boards | Going to an agent from the messages takes the first tile | It takes the focused tile | One rule for going to an agent |

## Requirements
- `opt+0` on a Mac, `alt+0` elsewhere, opens the pop-up; only while navigating, never while typing.
- It lists the agents of every Board, the shown Board first, as a tree of who started whom.
- The chosen agent takes the focused tile; a zoomed page stays zoomed.
- The line of names and the `tab` key are removed.
- Tiles of stopped agents close by themselves, except those the Developer stopped with `x` in this window.

## Examples (Specification by Example)

### Rule: the pop-up opens while navigating only
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | navigating, "lead" focused | alt+0 | the list opens, highlight on "lead" |
| 2 (boundary) | typing into "lead", then ctrl+g | alt+0 | the list opens |
| 3 (exception) | typing into "lead" | alt+0 | "lead" gets the key, no list |
| 4 (exception) | another pop-up is open | alt+0 | it stays, no list |

### Rule: the list is a tree
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | lead started api, api started api-test | open | api-test hangs from api, api from lead |
| 2 (boundary) | api was stopped, api-test runs | open | api-test hangs from lead |
| 3 (exception) | lead started audit on another Board | open | audit is at the top level there, "by lead" |

### Rule: typing filters
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | api-test hangs from api and lead | type "test" | api-test highlighted, api and lead muted |
| 2 (exception) | no name with "zzz" | type "zzz", enter | "No matching agents", stays open |

### Rule: the chosen agent takes the focused tile
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | lead focused, web without a tile | choose web | web has lead's tile, lead goes on running |
| 2 (boundary) | core has a tile | choose core | only the focus moves |
| 3 (boundary) | lead zoomed | choose web | web is zoomed |
| 4 (exception) | audit on another Board | choose audit | that Board is shown, audit focused |

### Rule: tiles of stopped agents
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | core has a tile | lead stops core | the tile closes by itself |
| 2 (boundary) | core focused | the Developer presses x | the tile stays; x again closes it |
| 3 (exception) | core runs | it ends by itself with code 3 | the tile stays, EXIT 3 |
| 4 (exception) | typing into core | lead stops core, the Developer types on | no other agent is touched until a pause of one second |
| 5 (exception) | core focused, not typing | lead stops core, the Developer presses x at once | no other agent is stopped |

## Out of Scope
- A new sign on the page that some agents have no tile.
- Acting on agents from the pop-up other than going to them.

## Open Decisions
None.

## Assumptions
- The Developer's `x` counts in the window where it was pressed only; nothing records it beyond that.
- The one-second pause after an interrupted typing was added while writing the specs, as for the removal question. It was
  extended to navigating when the implementation showed that an `x` can hit the wrong agent there too.

## Context / Background
The owner approved the behaviour and the prototype in `design/` on 2026-12-24. Stages: clarify → prd → architecture →
ac-prep → implement (code-first) → improve-codebase → ac-prep verify → contract → review.
