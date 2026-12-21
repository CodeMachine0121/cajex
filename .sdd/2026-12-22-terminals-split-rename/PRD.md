# Product Requirements Document (PRD) — Terminals Split & Rename

**Status:** Finalized (owner delegated the run on 2026-12-22; gaps filled under **Assumptions** below)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering
**Brief:** `BRIEF.md` in this folder. **Supersedes in part:** `.sdd/2026-12-09-terminals-page/PRD.md` — the tab-switching
keys (ctrl+←→, alt+←→, alt+b/f), "arriving on the page types", and "split panes" being out of scope.

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** The Terminals page is driven differently from the Agents page: arriving on it starts typing at
  once, so single keys never reach the page, tabs are switched with ctrl+←→ instead of `[` / `]`, tabs cannot be clicked,
  one tab can only show one Terminal, and a Terminal is stuck with the name Cajex gave it.
- **Expected Outcome:**
  - The Developer drives both pages the same way: arrive in navigation, `enter` types, `ctrl+g` leaves, `[` / `]` switch
    tabs, the mouse picks a tab or a Terminal.
  - One tab can show several Terminals side by side or stacked, and that layout survives the window closing and the
    Daemon restarting.
  - The Developer can give any Terminal a name of their own, and it is kept.
- **Out of Scope:** resizing or dragging the Terminals of a split; moving a Terminal to another tab; a tab name of its
  own; a key that closes one Terminal of a split; any change to the Agents or Review page.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single user, owner of the machine).
- **Usage Context:** The Cajex window in a terminal on the Developer's macOS machine (Linux best-effort), typically 160
  columns × 46 rows, with the mouse available.

---

## 3. User Stories & Acceptance Criteria

All scenarios observe what the window shows in a 160-column × 46-row terminal unless stated; "shows" means visible within
5 seconds. "Navigation" means keys drive the page; "typing" means every key goes to one Terminal (UL-MAP: Typing).
"Terminal", "Terminal Place", "Terminal Name", "Exited Terminal" and "Remembered Terminal" are UL-MAP terms; "Terminal
Split" and "Focused Terminal" are added by this feature.

### US-01 — Arriving in navigation [P0]
**As a** Developer, **I want** the Terminals page to open in navigation, **so that** single keys drive the page as they do
on the Agents page.

```gherkin
Scenario: Arriving on the page does not type
  Given Terminal "main" is running in the current project
  And the Developer is on the Agents page
  When the Developer presses alt+2
  Then the Terminals page shows "main" as the current tab
  And the tab row does not show "TYPING"
  And a key the Developer presses next does not reach the shell of "main"

Scenario: Enter starts typing into the Focused Terminal
  Given the Terminals page is in navigation with "main" focused
  When the Developer presses enter
  Then the tab row shows "TYPING · ctrl+g to leave"
  And the next letter the Developer types appears in the shell of "main"

Scenario: ctrl+g leaves typing
  Given the Developer is typing into "main"
  When the Developer presses ctrl+g
  Then "TYPING" is no longer shown and the page is in navigation

Scenario: A new Terminal is typed into at once
  Given the current project has no Terminals
  When the Developer presses ctrl+t and chooses the project folder
  Then a tab "main" opens
  And the tab row shows "TYPING · ctrl+g to leave"

Scenario: An Exited Terminal cannot be typed into
  Given the Focused Terminal "main" has exited
  When the Developer presses enter
  Then the page stays in navigation
  And the bottom line shows the warning "main has exited"
```

### US-02 — Switching tabs like Boards [P0]
**As a** Developer, **I want** `[` / `]` and the mouse to switch tabs, **so that** I switch tabs the way I switch Boards.

```gherkin
Scenario: ] moves to the next tab
  Given tabs "main" and "auth-worker" with "main" current, in navigation
  When the Developer presses ]
  Then "auth-worker" is the current tab and its screen is shown

Scenario: ] stops at the last tab
  Given the last tab is current, in navigation
  When the Developer presses ]
  Then the last tab stays current

Scenario: [ stops at the first tab
  Given the first tab is current, in navigation
  When the Developer presses [
  Then the first tab stays current

Scenario: While typing, ] goes to the shell
  Given tabs "main" and "auth-worker", typing into "main"
  When the Developer types ]
  Then "]" appears in the shell of "main"
  And "main" stays the current tab

Scenario: The old tab keys no longer switch tabs
  Given tabs "main" and "auth-worker" with "main" current, in navigation
  When the Developer presses ctrl+→, then alt+→
  Then "main" stays the current tab

Scenario: A click on a tab makes it current
  Given tabs "main" and "auth-worker" with "main" current, typing into "main"
  When the Developer clicks the tab "auth-worker"
  Then "auth-worker" is the current tab
  And the page is in navigation

Scenario: A click on a tab's × closes that tab
  Given tabs "main" and "auth-worker"
  When the Developer clicks the × of "main"
  Then the tab "main" is gone, with every Terminal it held
  And "auth-worker" is the only tab

Scenario: A click on + new terminal opens the place chooser
  Given the current project is open
  When the Developer clicks "+ new terminal"
  Then the "New terminal" chooser opens listing the project folder first
```

### US-03 — Splitting a tab [P0]
**As a** Developer, **I want** to split a tab into several Terminals, **so that** I can watch and use them side by side.

```gherkin
Scenario: v splits side by side
  Given the current tab holds only "main" in the project folder, in navigation
  When the Developer presses v
  Then the tab shows two Terminals side by side: "main" on the left, "main (2)" on the right
  And "main (2)" runs in the project folder
  And "main (2)" is focused and typed into

Scenario: s splits stacked
  Given the current tab holds only "auth-worker"
  When the Developer presses s in navigation
  Then the tab shows two Terminals stacked: "auth-worker" on top, "auth-worker (2)" below, in the same worktree
  And "auth-worker (2)" is focused and typed into

Scenario: h and ← move the focus left
  Given a tab split side by side with the right Terminal focused, in navigation
  When the Developer presses h
  Then the left Terminal is focused
  And pressing → (or l) focuses the right Terminal again

Scenario: The focus stops at the edge
  Given a tab split side by side with the left Terminal focused, in navigation
  When the Developer presses h
  Then the left Terminal stays focused

Scenario: Splits nest
  Given a tab split side by side with the right Terminal focused, in navigation
  When the Developer presses s
  Then the tab shows three Terminals: one on the left, two stacked on the right

Scenario: A split with no room is refused
  Given the Focused Terminal is narrower than 41 columns
  When the Developer presses v in navigation
  Then the tab keeps its Terminals unchanged
  And the bottom line shows the warning "no room to split this terminal"

Scenario: A click on a Terminal focuses it without typing
  Given a tab split side by side with the right Terminal focused, in navigation
  When the Developer clicks inside the left Terminal
  Then the left Terminal is focused
  And the page is in navigation

Scenario: ctrl+w closes the whole tab
  Given the current tab holds three Terminals, in navigation
  When the Developer presses ctrl+w
  Then the tab is gone and the shells of all three Terminals end

Scenario: A Terminal of a split that ends goes away
  Given a tab split side by side: "main" left, "main (2)" right
  When the shell of "main (2)" exits by itself
  Then the tab shows only "main", filling the whole tab

Scenario: The last Terminal of a tab that ends stays as exited
  Given a tab holding only "main"
  When the shell of "main" exits by itself
  Then the tab stays, reading "main · exited", with its last screen until it is closed

Scenario: The layout comes back after the window is reopened
  Given a tab split into three Terminals
  When the Developer closes the Cajex window and opens it again on the same project
  Then the tab shows the same three Terminals in the same places

Scenario: The layout comes back after a Daemon restart
  Given a tab split into three Terminals
  When the Daemon restarts and the Developer opens the project again
  Then the tab shows three Terminals with the same names in the same places

Scenario: Names on a split tab
  Given a tab split side by side: "main" left, "main (2)" right, with "main (2)" focused
  Then the tab reads "main (2)"
  And each Terminal shows its own name on its top line
```

### US-04 — Renaming a Terminal [P1]
**As a** Developer, **I want** to give a Terminal my own name, **so that** I can tell my Terminals apart by what they do.

```gherkin
Scenario: n renames the Focused Terminal
  Given "main (2)" is focused, in navigation
  When the Developer presses n, replaces the name with "tests" and presses enter
  Then the Terminal reads "tests" in its tab and on its top line

Scenario: A renamed Terminal gives its number back
  Given the project-folder Terminals "main" and "tests" (once "main (2)")
  When the Developer opens a new Terminal in the project folder
  Then the new Terminal is named "main (2)"

Scenario: Two Terminals may share a name
  Given a Terminal named "tests"
  When the Developer renames another Terminal to "tests"
  Then both Terminals read "tests"

Scenario: A blank name is refused
  Given "main" is focused, in navigation
  When the Developer presses n, clears the name and presses enter
  Then the bottom line shows the warning "a terminal name may not be blank"
  And the Terminal still reads "main"

Scenario: esc cancels the rename
  Given "main" is focused, in navigation
  When the Developer presses n, types "x" and presses esc
  Then the Terminal still reads "main"

Scenario: A Terminal Name is kept across a Daemon restart
  Given a Terminal renamed "tests"
  When the Daemon restarts and the Developer opens the project again
  Then the Terminal reads "tests"

Scenario: An Exited Terminal cannot be renamed
  Given the Focused Terminal "main" has exited
  When the Developer presses n
  Then no name is asked for
  And the bottom line shows the warning "main has exited"
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - **Focus:** every tab has one Focused Terminal; `enter`, `n`, `v`, `s` act on it. A tab is current; switching tabs
    keeps each tab's Focused Terminal.
  - **Split:** `v` halves the Focused Terminal's area into left and right, `s` into top and bottom; the new Terminal takes
    the right / bottom half. It starts in the Focused Terminal's Terminal Place and is named by the Terminal Name rule.
  - **Minimum size:** a Terminal of a split is never smaller than 20 columns × 5 rows of screen; a split that would break
    this is refused.
  - **Neighbour:** `h j k l` and the arrow keys focus the nearest Terminal of the tab in that direction; none → no change.
  - **A Terminal of a split ends by itself:** its half goes back to its sibling. The last Terminal of a tab stays as an
    Exited Terminal.
  - **Closing a tab** (ctrl+w or a click on ×) ends every Terminal in it.
  - **Terminal Name:** a new Terminal takes the lowest free number among the project's Terminals in the same place whose
    name is still the generated one; a renamed Terminal holds no number. A Developer's name is trimmed, may not be blank,
    may repeat another name, and is drawn made safe (control characters dropped).
  - **Lasting:** a tab's layout and its Terminals' names are kept with the Remembered Terminals; the window and a Daemon
    restart bring them back.
- **Edge Cases:**
  - A Terminal of a split that cannot be brought back after a Daemon restart (its place is gone) is left out; its sibling
    fills its half. A tab with none left is gone.
  - A split refused by the Daemon (project closed meanwhile) leaves the tab unchanged and shows the Daemon's reason.
  - A rename that fails at the Daemon leaves the old name and shows the reason.

---

## 5. UI/UX Design & Interaction

- **Tab row:** unchanged look; a tab reads its Focused Terminal's name. Clickable: a tab, its `×`, `+ new terminal`.
- **Split tab:** each Terminal has a top line with its name; the Focused Terminal's line is amber, and while typing it
  also reads `TYPING · ctrl+g to leave`. A one-column muted divider separates side-by-side Terminals; the top line of
  the lower one separates stacked Terminals. An unsplit tab looks exactly as today (no top line).
- **Rename prompt:** a small box over the page, drawn like the "New terminal" chooser, titled "Rename terminal", with
  one line holding the current name; `enter` saves, `esc` cancels.
- **Bottom line (navigation, tabs present):** `enter type · [ ] switch tab · v/s split · n rename · ctrl+t new · ctrl+w
  close`, then the global keys. Empty page: `ctrl+t new`. `?` lists also `hjkl/←↑↓→ move`.

---

## 6. Non-Functional Requirements

- **Performance:** splitting shows the new Terminal within 1 second; keys and output feel as today.
- **Security:** a Developer's name never repaints the window (control characters dropped); Terminals stay Developer's
  Calls only.
- **Compatibility:** macOS and Linux, any terminal size; the mouse needs a terminal that reports clicks.

---

## 7. Dependencies & Risks

- **Dependencies:** the Daemon's Terminals (naming, Remembered Terminals, Terminal Restore).
- **Known Risks:** a layout kept by the Daemon must stay consistent when Terminals end while no window is open.

---

## 8. Appendix

### Assumptions
Taken by the lead during the delegated run; each fills a gap the brief leaves open.

1. Minimum Terminal size in a split: 20 columns × 5 rows of screen.
2. Rename prompt: a box over the page like the "New terminal" chooser ("Rename terminal", the current name to edit).
3. Split tab drawing: a name line on top of each Terminal; a muted one-column divider between side-by-side Terminals.
4. Each tab remembers its own Focused Terminal; the layout is kept by the Daemon so it survives both the window and a
   Daemon restart.
5. The warnings reuse the bottom line's warning level, as every other refusal on the page.
