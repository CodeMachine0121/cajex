# Workspace Pages and the Agents Page — Requirements Brief

## Goal
Replace the current three-column window with an agent-first workspace. The window opens straight onto the **Agents page**:
every agent of the current project is shown live, each in its own tile, and the tiles arrange themselves as agents start
other agents. The Developer never sees a raw terminal unless they ask for one. Two more pages sit beside it — **Terminals**
(the Developer's own shells) and **Review** (reading what a worktree changed) — and are filled in by later features; this
feature builds the page frame they live in. Keys only ever act on what has focus, and the Developer can always get out of
an agent with one key.

Approved mock-ups (160×46 terminal, sample data): `design/p1-normal.png`, `design/p2-zoom-typing.png`,
`design/p3-overflow.png`, `design/p4-two-roots.png`, `design/p6-exited.png`.

## Requirements
- **Top bar** (one line, always visible): product name, the current project with a ▾ marker, the three pages
  `1 Agents · 2 Terminals · 3 Review` with the current page highlighted, and on the right whether the Daemon is reachable
  and how many agents of the current project are running.
- **Pages** switch with alt+1, alt+2, alt+3 from anywhere, including while the Developer is typing into an agent.
  The window always opens on the Agents page. Until the Terminals and Review features land, those pages say plainly that
  they are not available yet.
- **Project switcher** (ctrl+p from anywhere except while typing): a searchable list of registered projects; choosing
  one makes it the current project (opening it if it is closed). Adding a project is done from this list.
- **Project scope:** every page shows only the current project's agents, worktrees and terminals. Nothing of another
  project ever appears.
- **Agent tiles:** each agent of the current project has a tile showing its live screen. The tile's title shows a status
  dot, the agent's name, its status word, its branch, and for an agent working in a worktree the lines added and removed
  so far. Root agents are labelled "root".
- **Automatic layout, by hierarchy:** a root agent takes the left half; the agents it started share the right half,
  stacked, then in two columns when the right half is wide enough. A newly started agent appears without the Developer
  doing anything, and the tiles re-arrange.
- **Several root agents:** the screen is first split into one group per root agent, side by side; inside a group the root
  is on top and the agents it started share the space below.
- **Minimum tile size 60 columns × 12 rows.** Agents that do not fit wait in a one-line strip at the bottom
  (`+N more` followed by small cards with each agent's dot, name and status). The Developer cycles through the strip
  and swaps a waiting agent into the layout.
- **Zoom:** `z` makes the focused tile fill the whole page; `z` again restores the layout. While zoomed, the tile's
  border says how many other agents are hidden and how to restore.
- **Typing into an agent:** `enter` on a tile sends every key to that agent. The tile's title then shows
  "TYPING · ctrl+g to leave". ctrl+g or ctrl+] returns to navigating — this must work even after the agent has switched
  the terminal into its enhanced keyboard mode. If the agent ends while the Developer is typing, the window returns to
  navigating and says the agent ended. The full-screen attach of the old window is replaced by zoom + typing.
- **Finished agents** keep their tile, dimmed, with "EXIT <code>" in the title (rose when the code is not zero) and their
  last screen, until the Developer closes the tile with `x`. A tile never disappears on its own.
- **Keys act only on what has focus.** On the Agents page: arrow keys / hjkl move between tiles, `enter` type, `z` zoom,
  `x` stop (or close a finished tile), `s` start a new root agent, `d` review this agent's worktree (opens the Review
  page once it exists), `f`/`F` freeze project / freeze all, `v` messages of the project. Global keys: ctrl+k command
  palette, ctrl+p projects, alt+1-3 pages, `?` the full key list for the current page, `q` quit. None of these fire while
  typing except alt+1-3 and the leave keys.
- **Bottom line** lists only the keys of the current page and focus, plus the global ones.
- The Daemon-away screen and the guardrail views (messages, freeze, rate-limit warning) keep working in the new frame.
- Colours stay as they are: amber for focus and attention, emerald for running, rose for errors, cyan for information,
  slate for structure.

## Examples (Specification by Example)

### Rule: keys act only on what has focus
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Agents page, a tile focused, not typing | Developer presses `a` | nothing happens; adding a project is only offered in the project switcher and the command palette |
| 2 (happy) | any page, not typing | ctrl+k, choose "Add project" | the add-project form opens |
| 3 (boundary) | typing into agent X | Developer presses `q` or `a` | the characters go to X; the window does nothing |
| 4 (boundary) | typing into agent X | alt+2 | the Terminals page shows; X keeps running |
| 5 (happy) | Agents page | `?` | the full key list of the Agents page plus the global keys |
| 6 (happy) | focus moves from the Agents page to the project switcher | — | the bottom line changes to the switcher's keys |

### Rule: everything is scoped to the current project
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | project A has 3 agents, project B has 1 | current project is A | the Agents page shows exactly A's 3 tiles |
| 2 (happy) | current project A | ctrl+p, choose B | the Agents page shows B's agent; the top bar shows B |
| 3 (exception) | project B has no agents | B becomes current | the Agents page says there are no agents and that `s` starts one |

### Rule: tiles arrange themselves by hierarchy
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | one root agent, no others, terminal 160×46 | — | the root fills the page |
| 2 (happy) | root R started A and B | — | R on the left half, A above B on the right half |
| 3 (happy) | R and A shown | R starts C | C appears without any key press; A and C share the right half |
| 4 (boundary) | right half is 80 columns wide, 44 rows tall, R started 4 agents | — | 3 of them fit (each at least 12 rows); the 4th waits in the strip as `+1 more` |
| 5 (boundary) | right half is at least 120 columns wide | R started 4 agents | the right half uses two columns |
| 6 (happy) | two root agents R1 (started A) and R2 (started B) | — | two groups side by side; in each, the root on top and its agent below |
| 7 (happy) | strip holds agent D | Developer cycles to D and presses enter | D takes the focused tile's place; that tile's agent moves to the strip |

### Rule: zoom
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | 3 agents shown, A focused | `z` | A fills the page; its border says "2 more agents · z to restore" |
| 2 (happy) | A zoomed | `z` | the previous layout returns with A focused |

### Rule: typing into an agent, and always being able to leave
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | tile X focused | `enter` | keys go to X; the title shows "TYPING · ctrl+g to leave" |
| 2 (happy) | typing into X | ctrl+g | back to navigating; X keeps running |
| 3 (boundary) | typing into X, and X has switched the terminal into its enhanced keyboard mode | ctrl+] or ctrl+g | back to navigating |
| 4 (exception) | typing into X | X ends | back to navigating; the bottom line says X ended |

### Rule: finished agents stay until closed
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent U ends with code 0 | — | U's tile stays, dimmed, title "EXIT 0", last screen kept |
| 2 (exception) | agent U ends with code 1 | — | as above, "EXIT 1" in rose |
| 3 (happy) | U's finished tile focused | `x` | the tile closes and the layout re-arranges |

### Rule: tile titles tell the work at a glance
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent A works in a worktree on branch cajex/auth-worker that added 42 lines and removed none | — | title: "● auth-worker RUN · cajex/auth-worker +42 −0" |
| 2 (happy) | root agent R works in the project folder on main | — | title: "● R RUN · main", labelled "root", no counts |

## Out of Scope
- The content of the Terminals page and of the Review page (separate features: terminals-page, review-page).
- Mouse support.
- Changing what agents can do (spawning, messages, guardrails stay as they are).

## Open Decisions
- How "lines added / removed" are counted for a tile (whole worktree against its base, committed and uncommitted) — keep
  consistent with the Review page's "All changes".
- Refresh pace for tile titles' counts (the screens themselves are live).

## Context / Background
Decided with the owner on 2026-12-09 after they rejected the three-column window ("operation is not intuitive", a key
for adding projects worked while the agent list had focus, and they got stuck inside an agent after attaching: the leave
key was not recognised once the agent switched the terminal's keyboard mode). References used for the design (Mobbin):
Chatbase, Cloudflare and Braintrust side-by-side agent panels (tile header: status, name, actions); Claude, ChatGPT
Codex, Cursor and Devin (per-agent change counts). The owner chose: hierarchy layout, overflow strip + zoom like tmux's
prefix+z, one group per root, finished tiles stay until closed, alt+1-3 for pages, a top-bar project switcher.
Sizing (Jev): large → clarify → prd → architecture → implement (code-first) → improve-codebase → contract.

## Assumptions
Decided by main-agent during `/prd` and `/architecture` (owner away). The brief's decisions above are unchanged.

1. **Which finished agents get a tile:** agents that are live when the window opens, or end while it is open. An agent
   that had already ended before the window opened gets no tile (otherwise every past agent would fill the page).
   Closing a finished tile is remembered by this window only; the Daemon's record is untouched.
2. **Line counts (Open Decision 1):** until the Review page's "All changes" exists, a tile's `+added −removed` comes from
   the existing Diff Summary (the worktree's saved work against its base). Switch to "All changes" counts when the
   Review feature lands. **Refresh pace (Open Decision 2):** counts every 5 s; agents and their states every 1 s.
3. **Branch in the title:** an agent working in one of the project's worktrees shows that worktree's branch and counts;
   an agent working in the project folder shows the folder's current branch (told by the Daemon, which already runs
   `git`) and no counts; any other folder shows no branch.
4. **Current project at start:** the first open project, else the first registered one. A closed current project's
   Agents page says it is closed and that ctrl+p opens it.
5. **Typing** is allowed only into a running agent; otherwise the bottom line says why (`<name> has ended`,
   `<name> is waiting in the spawn queue`, `<name> is frozen`).
6. **alt+1-3 while typing** ends typing (the agent keeps running) and switches page. While an overlay is open, alt+1-3
   closes it and switches page.
7. **ctrl+c** quits only while navigating; while typing it goes to the agent (Claude Code uses it to interrupt).
8. **`cajex attach`** keeps its documented leave key ctrl+] (ctrl+g stays the agent's, e.g. Claude Code's editor key)
   and now recognises it in the legacy byte, kitty keyboard protocol / CSI u and xterm modifyOtherKeys forms, also when a
   sequence arrives split; on leaving it resets the terminal's keyboard mode.
9. **Guardrail views in the new frame:** `v` opens the project's messages as a panel over the page (esc or `v` closes);
   a frozen project shows `‖ frozen` after its name in the top bar and its agents' tiles say `FROZEN`; a rate-limit
   warning shows `! rate limit hit (<n> refused) · c clear` in the top bar and `c` clears it; queued agents show
   `QUEUE #<n>`.
10. **Feedback messages** (`✓ …` / `✗ …` / refusals) appear at the left of the bottom line for 5 s, before the key hints.
11. **Running count** in the top bar = the current project's agents that are starting, running or frozen (not queued,
    not ended).
12. **Small windows:** a group is split side by side only when each side gets 60 columns, otherwise stacked; children
    only get a tile when it can be 60 × 12; the root of the first group always gets a tile, whatever the size.
13. **Strip:** `tab` highlights the next card of the strip, `enter` swaps the highlighted agent into the focused tile,
    `esc` or a move key ends the strip highlight. While zoomed, move keys do nothing.
14. **`d`** switches to the Review page aimed at the focused agent's worktree (the page says "not available yet" until
    the review-page feature lands); an agent without a worktree answers `<name> has no worktree to review`.
15. **Terminal size:** every agent shown in a tile gets a terminal the size of the tile's inside (border excluded); a
    zoomed agent gets the zoomed size; agents in the strip keep their last size. With two windows on the same agent the
    last resize wins.
16. Domain vocabulary flagged as "technical" by the Jev hook (worktree, branch, terminal, key names, Daemon) is kept: it
    is this product's business language (see UL-MAP).
