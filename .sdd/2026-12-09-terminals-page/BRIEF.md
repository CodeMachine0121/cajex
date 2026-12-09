# Terminals Page — Requirements Brief

## Goal
The Agents page never shows a raw shell. When the Developer wants their own command line — to run tests, look at git,
poke around a worktree — they go to the **Terminals page** (alt+2). There they can open several shells of the current
project, each in a tab, start each in the project folder or in one of the project's worktrees, and switch between them.

Approved mock-up: `design/p5-terminals.png` (160×46, sample data). The page lives in the frame built by
`.sdd/2026-12-09-workspace-pages/` (top bar, alt+1-3, ctrl+p, ctrl+k, key rules).

## Requirements
- **Tabs:** one row of tabs under the top bar. Each tab shows where its shell runs (`main` for the project folder, the
  worktree's name otherwise) and a `×`. A second shell in the same place gets a number: `main (2)`. After the last tab,
  `+ new terminal`. The right end of the row shows the current tab's folder.
- **New terminal:** ctrl+t asks where to start — the project folder (default, first) or one of the current project's
  worktrees — and opens a new tab there, focused, ready to type.
- **Close:** ctrl+w closes the current tab and ends its shell. Closing the last tab leaves the page empty with a hint.
- **Switch:** ctrl+← / ctrl+→ move between tabs.
- **Typing:** on this page the current shell receives the keys. ctrl+g leaves typing (so ctrl+t, ctrl+w, ctrl+←→, ctrl+k,
  ctrl+p and `?` work); `enter` resumes typing. alt+1-3 always switch pages. The leave keys work even after a program in
  the shell switched the terminal's keyboard mode.
- **Project scope:** tabs belong to a project. Switching project shows that project's tabs only.
- **Lifetime:** shells keep running when the Developer switches page or project, and when the Cajex window is closed
  and reopened; they end when their tab is closed, when the shell itself exits, or when the project is closed.
- A shell that exits keeps its tab with "exited" in the tab and its last screen, until closed.
- Shells are the Developer's own: they never appear on the Agents page, are not counted as agents and are not subject
  to the agent guardrails (spawn depth, concurrency cap).
- The page shows the shell's screen at the size of the page, and follows the window when it is resized.

## Examples (Specification by Example)

### Rule: opening and naming terminals
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | no terminals in the project | alt+2 | an empty page saying ctrl+t opens a terminal |
| 2 (happy) | empty page | ctrl+t, choose the project folder | a tab "main" opens in the project folder, ready to type |
| 3 (happy) | tab "main" exists | ctrl+t, project folder again | a second tab "main (2)" |
| 4 (happy) | worktree auth-worker exists | ctrl+t, choose auth-worker | tab "auth-worker" opens in that worktree's folder |
| 5 (exception) | project has no worktrees | ctrl+t | only the project folder is offered |

### Rule: switching and closing
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | tabs main, auth-worker; main current; not typing | ctrl+→ | auth-worker becomes current |
| 2 (boundary) | last tab current | ctrl+→ | stays on the last tab |
| 3 (happy) | two tabs | ctrl+w on the current | that shell ends, the other tab becomes current |
| 4 (boundary) | one tab | ctrl+w | the page is empty with the ctrl+t hint |

### Rule: typing and leaving
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | typing into "main" | `q` | `q` goes to the shell |
| 2 (happy) | typing into "main" | ctrl+g | typing stops; ctrl+t etc. work |
| 3 (boundary) | typing into "main" | alt+1 | Agents page shows; the shell keeps running |

### Rule: scope and lifetime
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | project A has 2 terminals, B has 1 | current project B | the page shows B's 1 tab |
| 2 (happy) | A has a terminal running `sleep 600` | Developer closes and reopens the Cajex window | the tab is still there and the command still running |
| 3 (exception) | the shell in "main" exits | — | the tab shows "exited" and keeps its last screen until closed |
| 4 (happy) | A has 2 terminals | project A is closed | both shells end and their tabs are gone |
| 5 (happy) | 3 terminals open | the Agents page | no terminal appears as an agent; the running count in the top bar is unchanged |

## Out of Scope
- Split panes inside the Terminals page.
- Choosing a shell program other than the Developer's default shell.
- Sharing terminals between projects.

## Open Decisions
- Whether the leave key ctrl+g is also shown in the tab row while typing (recommended: yes, as on agent tiles).

## Context / Background
Decided with the owner on 2026-12-09: "I do not want the user to see a terminal; opening Cajex shows the agents.
Terminals are a separate page where the user can open several and tell them apart by tabs." Choices: project-scoped,
start in the project folder or a chosen worktree, tab named after the place. References (Mobbin): AWS CloudShell
(named tabs with ×, + to add), Bolt (terminal tab row with +).

## Assumptions
Taken by main-agent during the autonomous run (owner away); each fills a gap the brief leaves open, none changes a
decision above.

1. **"main" is a fixed label** for a terminal in the project folder (whatever branch the folder has checked out). A
   worktree's terminal is named after the Worktree Owner (`auth-worker` in the mock-up). In the place chooser the first
   row reads `project folder` with the folder path.
2. **Numbering:** a new terminal takes the lowest free number among the project's terminals (exited ones included) in the
   same place: `main`, `main (2)`, `main (3)`; after `main (2)` is closed, the next one is `main (2)` again.
3. **Arriving on the page types:** when the Developer comes to the Terminals page (alt+2) and the current tab's shell is
   running, typing starts at once, as in any terminal application. The mock-up shows the page after ctrl+g (not
   typing). A newly opened terminal is always typing.
4. **Open decision resolved (recommended option):** while typing, the right end of the tab row shows
   `TYPING · ctrl+g to leave` (amber) before the folder, as on agent tiles; the bottom line is the frame's typing line.
5. **Shells live as long as the Daemon:** they survive the window closing; when the Daemon stops, its shells end and are
   not brought back after a Daemon restart.
6. **Default shell** = the Daemon's `SHELL` setting, `/bin/sh` when unset. Shells start in a fresh environment of the
   Daemon plus `TERM=xterm-256color`; they never receive an Agent Token.
7. **Not guarded:** freezing a project (kill switch) does not pause its shells; shells never wait in the Spawn Queue.
8. **Exited tab:** the tab reads `main · exited` and the last screen stays, dimmed, until ctrl+w.
9. **Closed project:** a closed project has no terminals; ctrl+t there is refused with `open the project first`.
10. **Closing a terminal** hangs up its shell, so programs started from it end too; anything still alive after 2 s is
    ended by force.
11. **Bottom line** (not typing): `ctrl+t new · ctrl+w close · ctrl+←→ switch tab` + the global keys, exactly as the
    mock-up; `enter type` is in the `?` list. Empty page: `ctrl+t new` + global keys.
12. Words such as terminal, shell, worktree, tab and the key names are Cajex domain vocabulary (UL-MAP), not technical
    leakage.
