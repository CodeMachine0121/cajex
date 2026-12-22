# Product Requirements Document (PRD) — Terminals Page

**Status:** Finalized (autonomous run; decisions in `BRIEF.md`, gaps filled under its **Assumptions** heading)

> **Superseded in part (2026-12-10):** later changes: mouse wheel scrolls a shell through its scrollback (PR #16), text selection (PR #19). The terminal emulator module is renamed from `charmbracelet/x/vt` to `charm.land/cvt` (PR #22, same API). Where this document and the code differ, the code and `docs/tech-stack.md` win.

> **Superseded in part (2026-12-22):** `.sdd/2026-12-22-terminals-split-rename/PRD.md` replaces the tab-switching keys
> (ctrl+←→, alt+←→, alt+b/f are gone; `[` / `]` and a click switch tabs), "arriving on the page types" (the page now
> arrives in navigation; `enter` types), the bottom line and `?` key list, and lifts "split panes" out of Out of Scope
> (a tab may hold a Terminal Split; `n` renames a Terminal).

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering
**Approved look:** `design/p5-terminals.png` — layout, wording and colours of the page follow it.
**Frame:** the window frame of `.sdd/2026-12-09-workspace-pages/PRD.md` (top bar, alt+1-3, ctrl+p, ctrl+k, `?`, typing
and Leave Keys) is unchanged; this PRD fills page 2.

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Agents page deliberately never shows a raw shell, and page 2 only says "Terminals is not
  available yet". To run tests, look at git or poke around a worktree, the Developer has to leave Cajex for another
  terminal window.
- **Expected Outcome:**
  - From page 2 the Developer opens several shells of the current project, each in its own tab, in the project folder or
    in one of the project's worktrees, and tells them apart by the tab name.
  - Typing into a shell feels like a normal terminal, and ctrl+g / ctrl+] always bring the Developer back, whatever
    keyboard mode a program in the shell chose.
  - Shells keep running when the Developer switches page or project or closes the window, and end when their tab is
    closed, when they exit by themselves, or when their project is closed.
  - Shells are the Developer's own: they never appear as agents and never count against the guardrails.
- **Out of Scope:** split panes inside the page; choosing a shell program; sharing terminals between projects; bringing
  shells back after the Daemon restarts; mouse; scrolling back through a shell's earlier output.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine).
- **Usage Context:** The Cajex window in a terminal on the Developer's macOS machine (Linux best-effort), typically
  160 columns × 46 rows; the terminal may switch to the enhanced keyboard mode.

---

## 3. User Stories & Acceptance Criteria

All scenarios observe what the window shows in a 160-column × 46-row terminal unless stated. "Shows" means visible within
5 seconds. The top bar is the first line, the tab row is the line under it, the bottom line is the last line. "Typing"
means every key goes to the current tab's shell (see the Typing term in UL-MAP). "Terminal", "Shell", "Terminal Place",
"Terminal Name" and "Exited Terminal" are UL-MAP terms.

### US-01 — Opening and naming terminals [P0]
**As a** Developer, **I want** to open shells of the current project in tabs named after where they run, **so that** I can
work in the project folder or a worktree without leaving Cajex.

```gherkin
Scenario: A project without terminals
  Given project "alpha" is open and has no terminals
  When the Developer presses alt+2
  Then the top bar shows "2 Terminals" highlighted
  And the page says "No terminals" and "ctrl+t opens one"
  And the bottom line shows "ctrl+t new" and no "ctrl+w close"

Scenario: Opening a terminal in the project folder
  Given the Terminals page of project "alpha" without terminals
  When the Developer presses ctrl+t
  Then a chooser lists "project folder" first, highlighted
  When the Developer presses enter
  Then a tab "main" shows, current, and the right end of the tab row shows the project folder
  And the Developer is typing into "main": typing "pwd" and enter shows the project folder in the shell

Scenario: A second terminal in the same place gets a number
  Given project "alpha" has a terminal "main"
  When the Developer opens another terminal in the project folder
  Then the tab row shows "main" then "main (2)", with "main (2)" current

Scenario: Opening a terminal in a worktree
  Given project "alpha" has a worktree for "auth-worker"
  When the Developer presses ctrl+t, chooses "auth-worker" and presses enter
  Then a tab "auth-worker" shows, current
  And typing "pwd" and enter in it shows that worktree's folder

Scenario: A project without worktrees offers only the project folder
  Given project "alpha" has no worktrees
  When the Developer presses ctrl+t
  Then the chooser lists "project folder" and nothing else

Scenario: Cancelling the chooser
  Given the chooser is open
  When the Developer presses esc
  Then the chooser closes and no terminal is opened

Scenario: A closed project has no terminals to open
  Given the current project "gamma" is closed
  When the Developer presses ctrl+t on the Terminals page
  Then the bottom line shows "open the project first" and no chooser opens
```

### US-02 — Switching and closing terminals [P0]
**As a** Developer, **I want** to move between tabs and close the ones I no longer need, **so that** the page stays tidy.

```gherkin
Scenario: Moving to the next tab
  Given tabs "main" and "auth-worker", "main" current, not typing
  When the Developer presses ctrl+→
  Then "auth-worker" is current and the right end of the tab row shows the worktree's folder

Scenario: Moving past the last tab stays on it
  Given tabs "main" and "auth-worker", "auth-worker" current, not typing
  When the Developer presses ctrl+→
  Then "auth-worker" is still current
  When the Developer presses ctrl+←
  Then "main" is current

Scenario: Tabs switch in every key encoding a terminal sends
  Given tabs "main" and "auth-worker", "main" current, not typing
  When the Developer's terminal sends ctrl+→ as rxvt "ESC O c" or with the kitty lock modifiers,
    or sends alt+→ ("CSI 1;3 C") or option+→ of macOS Terminal ("ESC f")
  Then "auth-worker" is current
  And the matching ctrl+←, alt+← or "ESC b" makes "main" current again

Scenario: Closing one of two terminals
  Given tabs "main" and "auth-worker", "main" current, not typing
  When the Developer presses ctrl+w
  Then the tab "main" is gone and its shell has ended
  And "auth-worker" is current

Scenario: Closing the last terminal
  Given one tab "main", not typing
  When the Developer presses ctrl+w
  Then no tab is left and the page says "No terminals" and "ctrl+t opens one"
```

### US-03 — Typing into a shell and leaving it [P0]
**As a** Developer, **I want** my keys to reach the shell while I type and ctrl+g to bring me back, **so that** the shell
behaves like a terminal and I never get stuck in it.

```gherkin
Scenario: Keys reach the shell while typing
  Given the Developer is typing into "main"
  When the Developer types "q", "echo hi" and enter
  Then the shell receives them: the screen shows "hi"
  And the window is still open

Scenario: The tab row says how to leave while typing
  Given the Developer is typing into "main"
  Then the tab row shows "TYPING · ctrl+g to leave"
  And the bottom line shows "ctrl+g back to Cajex"

Scenario: Leaving with ctrl+g
  Given the Developer is typing into "main"
  When the Developer presses ctrl+g
  Then typing stops: "TYPING" is gone and the bottom line shows "ctrl+t new · ctrl+w close · ctrl+←→ switch tab"
  And ctrl+t now opens the chooser instead of reaching the shell

Scenario: enter resumes typing
  Given the Terminals page with tab "main" current, not typing
  When the Developer presses enter
  Then the Developer is typing into "main" again

Scenario: Leaving works in every keyboard encoding
  Given the Developer is typing into "main"
  When the Developer presses ctrl+g or ctrl+] while the terminal uses the plain keyboard mode or either enhanced keyboard mode
  Then typing stops each time
  And the shell never receives the leave key

Scenario: Switching page while typing keeps the shell running
  Given the Developer is typing into "main" and the shell runs "sleep 600"
  When the Developer presses alt+1
  Then the Agents page shows
  When the Developer presses alt+2
  Then the tab "main" is still there, not marked "exited", and the shell is still running "sleep 600"

Scenario: Coming back to the page types into the current shell
  Given tab "main" is current and its shell is running
  When the Developer switches from the Agents page to the Terminals page with alt+2
  Then the Developer is typing into "main"
```

### US-04 — Terminals belong to a project and outlive the window [P0]
**As a** Developer, **I want** each project's terminals kept apart and kept alive while I work elsewhere, **so that** I
can come back to them.

```gherkin
Scenario: Only the current project's terminals have tabs
  Given project "alpha" has 2 terminals and project "beta" has 1 terminal
  When the current project is "beta"
  Then the Terminals page shows exactly 1 tab, "beta"'s
  When the Developer switches the current project to "alpha"
  Then the Terminals page shows exactly "alpha"'s 2 tabs

Scenario: Terminals survive closing and reopening the window
  Given project "alpha" has a terminal "main" running "sleep 600"
  When the Developer closes the Cajex window and opens it again
  And goes to the Terminals page
  Then the tab "main" is there and the shell is still running "sleep 600"

Scenario: A shell that exits keeps its tab
  Given tab "main" is current and the Developer is typing into it
  When the Developer types "echo bye; exit" and enter
  Then the tab reads "main · exited" and the page still shows "bye"
  And typing has stopped
  When the Developer presses ctrl+w
  Then the tab is gone

Scenario: Typing into an exited shell is refused
  Given tab "main" reads "main · exited" and is current
  When the Developer presses enter
  Then the bottom line shows "main has exited" and typing does not start

Scenario: Closing the project ends its terminals
  Given open project "alpha" has 2 Terminals whose shells are running
  When the Developer closes project "alpha"
  Then the shells of both Terminals have ended
  And when "alpha" is opened again its Terminals Page says "No terminals"
```

### US-05 — Terminals are the Developer's, not agents [P0]
**As a** Developer, **I want** my shells kept out of the agents' world, **so that** they never confuse the agent view or
use up the agents' limits.

```gherkin
Scenario: Terminals never appear as agents
  Given project "alpha" has 1 running agent and 3 open terminals
  When the Developer looks at the Agents page
  Then it shows exactly 1 tile
  And the top bar shows "1 running"

Scenario: Terminals do not use up the concurrency cap
  Given the Daemon allows 1 live agent per project and project "alpha" has 2 open terminals
  When the Developer starts an agent in "alpha"
  Then the agent starts and is running
```

### US-06 — The shell is drawn at the size of the page [P1]
**As a** Developer, **I want** the shell's screen to fit the page and follow the window, **so that** programs in it draw
correctly.

```gherkin
Scenario: A shell gets the page's size
  Given the window is 160 columns × 46 rows
  When the Developer opens a terminal and runs "stty size"
  Then the shell shows "41 158"

Scenario: Resizing the window resizes the shell
  Given a terminal "main" in a window of 160 × 46
  When the window becomes 120 × 40
  And the Developer runs "stty size" in "main"
  Then the shell shows "35 118"
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Place:** a terminal starts in the project folder or in one of the current project's worktrees; nowhere else.
  - **Tab name:** `main` for the project folder, the Worktree Owner otherwise. The lowest free number among the project's
    terminals in the same place (exited ones included) is added from 2 on: `main`, `main (2)`, `main (3)`.
  - **Order:** tabs in the order the terminals were opened; a new terminal is current and typing.
  - **Current tab after closing:** the tab to its right, else the one to its left, else none.
  - **Arriving on the page:** current tab running → typing; exited or no tab → not typing.
  - **Lifetime:** a shell lives in the Daemon, not in the window: it ends when its tab is closed (its programs are hung
    up; anything still alive after 2 s is ended by force), when the shell exits by itself, when its project is closed, or
    when the Daemon stops. An exited shell keeps its tab and last screen until closed.
  - **Not an agent:** terminals are never listed as agents, never counted in "running", never queued, frozen, or limited
    by spawn depth or the concurrency cap.
- **Edge Cases:**
  - The Daemon goes away while typing: the frame's daemon-away screen shows (unchanged) and typing stops.
  - A terminal closed elsewhere (another window) disappears from the tab row at the next refresh.
  - A worktree removed after its terminal was opened: the shell keeps running in whatever is left; the tab keeps its name.
  - A project switch while typing stops typing; the other project's tabs show.

---

## 5. UI/UX Design & Interaction

- **Look:** `design/p5-terminals.png` (binding).
- **Tab row** (line under the top bar): each tab ` <name>  × `; the current tab bold light text with an amber underline on
  the line below it; other tabs muted with a muted `×`; after the last tab, an amber `+` and muted `new terminal`. Right
  end: the current tab's folder, home shortened to `~`, muted; while typing, `TYPING · ctrl+g to leave` in amber before it.
  An exited tab reads `<name> · exited`.
- **Shell screen:** under the tab row, its underline line and one blank line, one column of margin on each side; the
  shell's own colours. Exited: the last screen, dimmed.
- **Chooser (ctrl+t):** a small box over the page, title `New terminal`, rows `project folder  <folder>` then one row per
  worktree `<owner>  <folder>`; the highlighted row amber; ↑/↓ move, enter opens, esc cancels.
- **Empty state:** centred, muted: `No terminals · ctrl+t opens one`.
- **Bottom line:** not typing `ctrl+t new · ctrl+w close · ctrl+←→ switch tab · ctrl+p projects · ctrl+k commands ·
  alt+1-3 pages` (page keys amber, as the mock-up); empty `ctrl+t new · …global`; chooser `enter open · ↑↓ choose · esc
  cancel`; typing: the frame's line `Every key goes to <name>. ctrl+g back to Cajex`.
- **`?` key list:** `ctrl+t new`, `ctrl+w close`, `ctrl+←→ switch tab`, `alt+←→ switch tab`, `enter type` + the global keys.
- **Tab keys:** ctrl+←/→ in every encoding Bubble Tea decodes (xterm `CSI 1;5 D/C`, rxvt `ESC O d/c`, kitty, lock
  modifiers ignored); alt+←/→ and `ESC b` / `ESC f` (alt+b/f) do the same, for terminals whose ctrl+arrows are taken by
  the system (macOS Mission Control) or that send ESC b / ESC f for option+arrows (macOS Terminal).

---

## 6. Non-Functional Requirements

- **Performance:** keys reach the shell and its output shows with no perceptible lag; switching tabs shows the other
  shell's screen at once.
- **Security:** only the Developer's own Daemon (owner-only socket) opens shells; a shell starts only in the project
  folder or one of that project's worktrees; shells never receive an Agent Token. Shell output is drawn through the
  window's terminal emulation, never written raw; folder and tab names are made inert before drawing.
- **Compatibility:** bash, zsh and sh as the default shell; legacy and enhanced keyboard encodings.

---

## 7. Dependencies & Risks

- **Dependencies:** the page frame (workspace-pages, merged), the Daemon's terminal machinery for agents (agent-runtime,
  merged), projects and worktrees.
- **Risks:** an interactive shell ignores the polite stop request, so closing must hang it up; several terminals each keep
  up to 2 MiB of output history in the Daemon.
- **Supersedes:** workspace-pages scenario "alt+2 and alt+3 show pages that are not available yet" — page 2 now shows
  the Terminals page; the "Review is not available yet" part stays until the Review page lands.

---

## 8. Appendix

- `.sdd/2026-12-09-terminals-page/BRIEF.md` (examples, Assumptions)
- `.sdd/2026-12-09-workspace-pages/PRD.md` (frame, keys)
- `.sdd/2026-12-09-agent-runtime/PRD.md` (shell terminals, output history)
