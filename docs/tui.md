# TUI key bindings

Open the terminal UI with `cajex tui` (it starts the daemon when none is running). It has three pages: Agents,
Terminals and Review. When you open a project whose agents were interrupted by a Daemon stop or a restart and can be
resumed, the TUI asks whether to resume them (`enter` resume, `esc` not now).

The bottom line always shows the keys that work where you are; press `?` for the full list of the current page.
On a Mac the keys with `alt+` read `opt+`.

**Everywhere**

| Key | Action |
|---|---|
| `alt+1` / `alt+2` / `alt+3` | Agents / Terminals / Review page |
| `alt+0` | Go to an agent: a tree of who started whom, for every Board; type to find one by its name or its Board. While typing into an agent leave with `ctrl+g` first; an open pop-up has to be closed first |
| `ctrl+k` | Command palette |
| `ctrl+p` | Switch or add a project; in the switcher `ctrl+r` resumes the highlighted project's agents and `ctrl+d` deletes it (type its name to confirm) |
| `?` | Show keys |
| `q`, `ctrl+c` | Quit |
| `ctrl+g` | While typing into an agent: back to Cajex |
| drag / `shift+drag` | Select and copy text (shift selects over a program that uses the mouse) |

When an agent asks to remove a worktree, a pop-up shows who asks, which worktree and what would be lost: `y` approves,
`n` refuses, `esc` leaves it open (not now). `enter` does nothing. It opens at once, also while you type into an agent:
the keys then go to the question, and it takes an answer only when you have pressed none for a second, so a half-typed
word answers nothing. `ctrl+c` does not quit meanwhile. After the answer you type on where you were. While another
pop-up is open the top bar says that a removal waits. `ctrl+k` → "Answer worktree removal" opens it again.

**Agents page**

| Key | Action |
|---|---|
| `s` | Start an agent (on the shown Board) |
| `[` / `]` | Previous / next Board tab (or click a tab, or `ctrl+k` → "Go to board: …") |
| `enter` | Type into the selected agent |
| `z` | Zoom / restore |
| `x` | Stop the agent; on an ended one, close its tile |
| `d` | Review its changes |
| `f` / `F` | Freeze the project, or thaw it when it is frozen / freeze all projects |
| `v` | Messages |
| `c` | Clear a rate-limit warning |
| `←↑↓→` | Move between the tiles |

When there are more agents than tiles, `alt+0` lists them all; the one you choose takes the tile of the focused agent.
The focused agent keeps a tile when others start or end and when the window gets smaller.
`enter` in `v` Messages goes to the sender in the same way.

An agent that you stop, or that ends by itself, keeps its tile with its last screen until you press `x`. The tile of an
agent that anybody else stopped, another agent for example, closes by itself. Whenever the focused tile closes without
a key of yours, Cajex ignores every key until you have pressed none for a second, so a key meant for that agent does not
reach the next one. If you were typing into it, the bottom line says that it ended.

**Terminals page**

| Key | Action |
|---|---|
| `enter` | Type into the focused terminal (`ctrl+g` or `ctrl+]` to leave) |
| `[` / `]` (or click a tab) | Switch tab |
| `v` / `s` | Split the focused terminal side by side / stacked |
| `h` `j` `k` `l` / `←↑↓→` (or click a terminal) | Move the focus inside a split tab |
| `n` | Rename the focused terminal |
| `ctrl+t` (or click `+ new terminal`) | New terminal |
| `ctrl+w` (or click a tab's `×`) | Close the tab with every terminal in it |

**Review page**

| Key | Action |
|---|---|
| `w` | Pick a worktree |
| `j` / `k`, `g` / `G`, `ctrl+d` / `ctrl+u` | Scroll, top / bottom, half page |
| `n` / `N`, `]` / `[` | Next / previous change, next / previous file |
| `v` | Mark the file viewed; a file an agent viewed shows `viewed by <agent>` until you do |
| `s` | Split / unified |
| `a` / `c` / `u` | Range: all / committed / uncommitted |
| `i` | Ignore whitespace |
| `/` | Search |
| `tab` | Files ⇄ changes |
