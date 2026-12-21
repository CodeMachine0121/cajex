# Terminals Split & Rename — Requirements Brief

## Goal
The Terminals page should be driven the same way as the Agents page: the Developer arrives in navigation, presses
`enter` to type and `ctrl+g` to leave, switches tabs with `[` / `]` (as Boards are switched) and can click tabs and
terminals with the mouse. On top of that, one tab can be split into several terminals side by side or stacked, and the
Developer can give any terminal a name of their own.

## Requirements
- **Arriving navigates:** coming to the Terminals page never starts typing; the current terminal is focused and keys
  drive the page. `enter` types into the focused terminal, `ctrl+g` leaves typing. A terminal the Developer just opened
  (new tab or split) is typed into at once.
- **Switching tabs:** `[` and `]` move to the previous / next tab and stop at the first / last one, exactly as Boards on
  the Agents page. The old tab keys (ctrl+← / ctrl+→, alt+← / alt+→, alt+b / alt+f) no longer switch tabs.
- **Mouse on the tab row:** a click on a tab makes it current (in navigation); a click on a tab's `×` closes that tab
  with every terminal in it; a click on `+ new terminal` opens the place chooser.
- **Split:** in navigation, `v` splits the focused terminal into two side by side (new one on the right), `s` splits it
  into two stacked (new one below). The new terminal starts in the same place as the focused one, is named like any new
  terminal of that place, takes the focus and is typed into at once. Splits nest without a fixed limit; a split that
  would leave a terminal smaller than a minimum size is refused with a notice.
- **Moving between terminals of a tab:** `h j k l` and the arrow keys move the focus to the neighbouring terminal, and
  stop at the edge. A click on a terminal focuses it without typing.
- **Closing:** `ctrl+w` closes the whole current tab and ends every terminal in it. There is no key to close a single
  terminal of a split; the Developer ends its shell (for example with `exit`). When a terminal of a split ends by itself,
  its space goes to its neighbours; when the last terminal of a tab ends by itself, the tab stays, reading "exited", with
  its last screen, until closed (as today).
- **Layout lasts:** a tab's split layout comes back when the Cajex window is closed and reopened, and when the project's
  terminals are brought back after a Daemon restart.
- **Rename:** in navigation, `n` asks for a new name for the focused terminal, filled with its current name. `enter`
  saves, `esc` cancels. The name may not be blank; it may equal another terminal's name. The new name is kept when the
  terminal is brought back later. A renamed terminal no longer holds its number, so the next new terminal in that place
  may take it. An exited terminal cannot be renamed.
- **Names on screen:** the tab reads the name of its focused terminal; while a tab is split, every terminal shows its
  own name at its top.
- The bottom line and the `?` list show the new keys.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: arriving and typing
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | on the Agents page; terminal `main` running | alt+2 | navigation; `main` focused; keys do not reach the shell |
| 2 (happy)     | navigation, `main` focused | `enter` | typing into `main` (TYPING · ctrl+g to leave) |
| 3 (happy)     | typing into `main` | `ctrl+g` | back to navigation |
| 4 (happy)     | empty page | `ctrl+t`, choose the project folder | the new `main` opens and is typed into at once |
| 5 (exception) | focused terminal has exited | `enter` | no typing; notice "main has exited" |

### Rule: switching tabs
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | tabs `main`, `auth-worker`; `main` current; navigation | `]` | `auth-worker` current |
| 2 (boundary)  | last tab current | `]` | stays on the last tab |
| 3 (boundary)  | first tab current | `[` | stays on the first tab |
| 4 (exception) | typing | `]` | `]` goes to the shell; no switch |
| 5 (exception) | navigation | ctrl+→ or alt+→ | nothing switches |
| 6 (happy)     | two tabs, any mode | click the `auth-worker` tab | `auth-worker` current, in navigation |
| 7 (happy)     | two tabs | click `×` on `main` | the `main` tab and every terminal in it close |
| 8 (happy)     | — | click `+ new terminal` | the place chooser opens |

### Rule: splitting
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | tab holds only `main` (project folder); navigation | `v` | side by side: `main` left, new `main (2)` right in the project folder; focus right, typing |
| 2 (happy)     | tab holds only `auth-worker` | `s` | stacked: `auth-worker` top, new `auth-worker (2)` below in that worktree; focus below, typing |
| 3 (happy)     | side by side, focus right, navigation | `h` or `←` | focus left |
| 4 (boundary)  | focus already leftmost | `h` | focus stays |
| 5 (happy)     | side by side, focus right | `s` | the right one splits into two stacked; three terminals in the tab |
| 6 (exception) | the focused terminal would fall under the minimum size | `v` | refused; notice that there is no room |
| 7 (happy)     | side by side | click the left terminal | focus left, no typing |
| 8 (happy)     | tab with three terminals | `ctrl+w` | the tab and all three terminals close |
| 9 (happy)     | side by side; the right shell runs `exit` | — | the right terminal goes away; the left one fills the tab |
| 10 (boundary) | tab holds one terminal; its shell runs `exit` | — | the tab stays, reading "exited", with its last screen until closed |
| 11 (happy)    | tab split into three | window closed and reopened, or Daemon restarted and project reopened | the tab comes back with the same three-way layout |
| 12 (happy)    | split tab, `main (2)` focused | — | the tab reads `main (2)`; every terminal shows its own name at its top |

### Rule: renaming
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy)     | `main (2)` focused; navigation | `n`, type `tests`, `enter` | the terminal is named `tests` in its tab and at its top |
| 2 (happy)     | terminals `main` and `tests` (once `main (2)`) | open a new terminal in the project folder | it is named `main (2)` |
| 3 (boundary)  | a terminal named `tests` exists | rename another to `tests` | allowed; both read `tests` |
| 4 (exception) | — | `n`, clear the name, `enter` | refused: the name may not be blank; name unchanged |
| 5 (exception) | — | `n`, then `esc` | cancelled; name unchanged |
| 6 (happy)     | terminal renamed `tests` | Daemon restarted, project reopened | it is still `tests` |
| 7 (exception) | focused terminal has exited | `n` | refused: it has exited |

## Out of Scope
- Resizing terminals of a split, dragging them, or moving a terminal to another tab.
- A name for a tab of its own (the tab shows its focused terminal's name).
- A key that closes one terminal of a split.

## Open Decisions
Items the PRD author should resolve:
- The minimum size of a terminal in a split.
- How the rename prompt looks.
- How each terminal's name is shown at its top while a tab is split.

## Context / Background
Decided with the owner on 2026-12-22. Supersedes, in `.sdd/2026-12-09-terminals-page/`: the ctrl+←→ switching rule,
Assumption 3 ("arriving on the page types") and the out-of-scope "split panes". The owner chose: navigate on arrival
(option B) so that single keys work; `s` rather than `h` for the stacked split so that `h j k l` move as on the Agents
page; `ctrl+w` closes the whole tab; a terminal of a split that ends goes away by itself.

Words such as terminal, shell, tab, split, typing, navigation and the key names are Cajex domain vocabulary (UL-MAP,
and Assumption 12 of the terminals-page brief): the keys the Developer presses are the requirement itself here, not
implementation detail.

Jev sized this as large (0.98). Chosen stages: clarify → prd → architecture → implement (code-first) → improve-codebase
→ contract → review. Implementation, improve-codebase, contract and review run as Cajex agents.
