# Product Requirements Document (PRD) — Merge & Attach

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)

> **Superseded in part (2026-12-10):** later changes: merging with removal is refused while an agent still works in the worktree — PR #23; merge, diff and attach are Developer-only — PR #21, except on the caller's own Agent Subtree (its Sub-agents and the worktrees cut for them) — PR #25; the conflict list is stripped of terminal sequences — PR #20. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (the terminal UI and orchestrator build on these)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Agents finish work in their own Worktrees, but there is no safe way to bring that work back to
  the Base Branch, and no way for the Developer to step into a running agent's terminal and take over.
- **Expected Outcome:**
  - A finished Worktree lands on its Base Branch as one change, or — on conflict — nothing at all changes and the
    Developer gets the list of conflicting files.
  - No merge ever overwrites unsaved edits or leaves a folder where the Base Branch is open out of step with its branch.
  - The Developer can attach to any running agent, type into it, resize it, detach without stopping it, and always gets
    their terminal back intact.
- **Out of Scope:** resolving conflicts for the Developer; updating a Worktree onto its moved Base Branch; merging into
  another branch than the Base Branch; merging unsaved Worktree edits; merge triggered by an agent or from the terminal
  UI; a configurable detach key; automatic reconnection.

---

## 2. User Personas

- **Primary Role(s):** the Developer, at a terminal on their own machine with a running Daemon.
- **Usage Context:** reviewing and merging agent work by hand; watching and typing into an agent interactively.

---

## 3. User Stories & Acceptance Criteria

Terms: **merged change** = the one new change a successful merge adds on top of the Base Branch's previous latest
change; **open folder** = a folder whose current branch is the Base Branch (the repository folder itself or another
Worktree); **unsaved edit** = a change to a file the repository tracks that is not yet saved as a change; **untracked
file** = a file never added to the repository; **echoing agent** = an agent running a program that prints back every
line it is typed.

### US-01 — Merge a clean Worktree [P0]
**As a** Developer, **I want** a finished Worktree's saved work to land on its Base Branch as one change, **so that** the
Base Branch history stays tidy.

```gherkin
Scenario: A clean Worktree is merged as one change with the given message
  Given a Worktree of owner "Coder 1" on Base Branch "main" with two saved changes adding "a.txt" and "b.txt"
  And "main" is not open in any folder
  When the Worktree is merged with message "add a and b"
  Then the merge succeeds and names the merged change
  And "main" points at the merged change, whose only parent is the previous latest change of "main"
  And the merged change has message "add a and b" and contains "a.txt" and "b.txt"

Scenario: Without a message the merged change names the owner
  Given a Worktree of owner "Coder 1" with a saved change
  When the Worktree is merged without a message
  Then the merged change has message "Merge work of Coder 1 (cajex/coder-1)"

Scenario: Work added to the Base Branch meanwhile is kept
  Given a Worktree that added "a.txt"
  And afterwards "main" gained "c.txt" in a separate change
  When the Worktree is merged
  Then "main" contains both "c.txt" and "a.txt"

Scenario: A Worktree with nothing new is refused
  Given a Worktree with no saved changes beyond its Base Branch
  When the Worktree is merged
  Then the merge is refused with "nothing to merge"
  And "main" is unchanged

Scenario: A Worktree merged once has nothing new the second time
  Given a Worktree that was merged without removal
  When the Worktree is merged again
  Then the merge is refused with "nothing to merge"

Scenario: A Worktree with unsaved edits is refused
  Given a Worktree with an unsaved edit to a tracked file
  When the Worktree is merged
  Then the merge is refused with "worktree has uncommitted changes"
  And "main" and the Worktree are unchanged

Scenario: A Worktree with a new untracked file is refused
  Given a Worktree with a saved change and a new untracked file
  When the Worktree is merged
  Then the merge is refused with "worktree has uncommitted changes"

Scenario: A deleted Base Branch falls back to the branch it was cut from
  Given a Worktree on Base Branch "develop"
  And "develop" was deleted
  And no other Worktree records the branch "develop" was cut from
  When the Worktree is merged
  Then the saved change lands on the repository's default branch "main"
  And the Worktree's Base Branch is now "main"

Scenario: An unknown Worktree cannot be merged
  When Worktree "wt-00000000" is merged
  Then the merge is refused with "worktree not found"
```

### US-02 — Hand conflicts to the Developer [P0]
**As a** Developer, **I want** a conflicting merge to change nothing and tell me which files conflict, **so that** I can
resolve them by hand.

```gherkin
Scenario: A conflict changes nothing and lists the file
  Given "main" and a Worktree changed line 1 of "shared.txt" differently
  And "main" is open in the repository folder with no unsaved edits
  When the Worktree is merged
  Then the answer is a conflict listing exactly "shared.txt"
  And "main" still points at its previous latest change
  And the repository folder has no unsaved edits and its "shared.txt" is unchanged
  And the Worktree branch and folder are unchanged

Scenario: Every conflicting file is listed
  Given "main" and a Worktree changed "one.txt" and "two.txt" differently
  When the Worktree is merged
  Then the answer is a conflict listing "one.txt" and "two.txt"

Scenario: A conflict never removes the Worktree
  Given a Worktree that conflicts with "main"
  When the Worktree is merged with removal asked
  Then the answer is a conflict
  And the Worktree is still listed and its folder still exists
```

### US-03 — Keep open folders of the Base Branch in step [P0]
**As a** Developer, **I want** a folder where the Base Branch is open to follow the merge, and my unsaved edits there to
be protected, **so that** I never lose work or see stale files.

```gherkin
Scenario: The repository folder shows the merge when the Base Branch is open there
  Given "main" is open in the repository folder with no unsaved edits
  And a Worktree that added "a.txt"
  When the Worktree is merged
  Then the repository folder contains "a.txt"
  And the repository folder reports no unsaved edits

Scenario: Unsaved edits in an open folder block the merge
  Given "main" is open in the repository folder
  And "README" has an unsaved edit there
  When a Worktree with a saved change is merged
  Then the merge is refused with a reason that says the folder has uncommitted changes and names the repository folder
  And "main" is unchanged
  And the unsaved edit to "README" is still there

Scenario: An untracked file in an open folder that the merge does not touch is kept
  Given "main" is open in the repository folder with an untracked "notes.txt"
  And a Worktree that added "a.txt"
  When the Worktree is merged
  Then the merge succeeds
  And the repository folder contains "a.txt" and still contains "notes.txt"

Scenario: An untracked file the merge would overwrite blocks the merge
  Given "main" is open in the repository folder with an untracked "a.txt" containing "mine"
  And a Worktree that added "a.txt" containing "theirs"
  When the Worktree is merged
  Then the merge is refused
  And "main" is unchanged
  And the repository folder's "a.txt" still contains "mine"

Scenario: A Base Branch open nowhere is merged without touching other folders
  Given the repository folder is on "main" with an unsaved edit to "README"
  And a Worktree on Base Branch "develop", which is open in no folder
  When the Worktree is merged
  Then the merge succeeds and "develop" points at the merged change
  And the repository folder is still on "main" with its unsaved edit to "README"

Scenario: A Base Branch open in another Worktree is kept in step there
  Given a Worktree "A" on Base Branch "main" with a saved change adding "a.txt"
  And the repository folder is on "develop"
  And another Worktree "B" whose current branch was switched to "main", with no unsaved edits
  When Worktree "A" is merged
  Then Worktree "B"'s folder contains "a.txt" and reports no unsaved edits
```

### US-04 — Remove the Worktree after merging [P1]
**As a** Developer, **I want** to remove a Worktree in the same step as merging it, **so that** finished work leaves
nothing behind.

```gherkin
Scenario: A merged Worktree is removed when asked
  Given a Worktree with a saved change
  When the Worktree is merged with removal asked
  Then the merge succeeds and says the Worktree was removed
  And the Worktree is no longer listed, its folder is gone and its branch is gone

Scenario: A merged Worktree stays without removal
  Given a Worktree with a saved change
  When the Worktree is merged without removal
  Then the merge succeeds
  And the Worktree is still listed, its folder exists and its branch exists
```

### US-05 — See what a Worktree changed [P1]
**As a** Developer, **I want** a per-file summary of a Worktree's saved work, **so that** I know what I am about to merge.

```gherkin
Scenario: The summary lists each changed file with lines added and removed
  Given a Worktree that saved a new "a.txt" of 3 lines and changed 1 line of "README"
  When its diff summary is asked
  Then the summary lists "a.txt" with 3 added and 0 removed, and "README" with 1 added and 1 removed

Scenario: A Worktree with no saved work has an empty summary
  Given a Worktree with no saved changes
  When its diff summary is asked
  Then the summary lists no files

Scenario: Work added to the Base Branch meanwhile is not in the summary
  Given a Worktree that added "a.txt"
  And afterwards "main" gained "c.txt"
  When its diff summary is asked
  Then the summary lists "a.txt" and not "c.txt"

Scenario: An unknown Worktree has no summary
  When the diff summary of Worktree "wt-00000000" is asked
  Then it is refused with "worktree not found"
```

### US-06 — Merge and diff by hand [P0]
**As a** Developer, **I want** command-line commands for merge and diff, **so that** I can do this without a UI.

```gherkin
Scenario: The merge command reports the merged change
  Given a Worktree with a saved change
  When the Developer runs "cajex worktree merge <id> --message 'add a'"
  Then it ends successfully and prints "merged <id> into main as <change>"
  And "main" has the merged change with message "add a"

Scenario: The merge command removes the Worktree when asked
  Given a Worktree with a saved change
  When the Developer runs "cajex worktree merge <id> --remove"
  Then it ends successfully, prints the merged line and "removed <id>"
  And the Worktree is no longer listed

Scenario: The merge command lists conflicts
  Given a Worktree that conflicts with "main" on "shared.txt"
  When the Developer runs "cajex worktree merge <id>"
  Then it ends unsuccessfully
  And it prints "conflict: nothing was merged" and the line "shared.txt"

Scenario: The merge command shows a refusal
  Given a Worktree with no saved changes beyond its Base Branch
  When the Developer runs "cajex worktree merge <id>"
  Then it ends unsuccessfully with "cajex worktree: nothing to merge"

Scenario: The diff command shows the summary
  Given a Worktree that saved a new "a.txt" of 3 lines
  When the Developer runs "cajex worktree diff <id>"
  Then it ends successfully and prints a line with "3", "0" and "a.txt"
  And a last line "1 file changed, 3 insertions(+), 0 deletions(-)"

Scenario: The merge command without an identifier shows the usage
  When the Developer runs "cajex worktree merge"
  Then it ends with a usage error and shows the worktree usage
```

### US-07 — Attach to an agent [P0]
**As a** Developer, **I want** my terminal to become the agent's terminal, **so that** I can watch it and type into it.

```gherkin
Scenario: Attach shows the agent's recent output
  Given an echoing agent that already showed "ready"
  When the Developer attaches to it from a terminal
  Then the Developer's terminal shows "ready"

Scenario: Keystrokes reach the agent
  Given the Developer is attached to an echoing agent
  When the Developer types "hello" and enter
  Then the Developer's terminal shows "hello" echoed back by the agent

Scenario: The agent takes the size of the attaching window
  Given an agent that reports its terminal size on request
  And the Developer's window is 100 columns by 30 rows
  When the Developer attaches and asks the agent for its size
  Then the agent reports 30 rows and 100 columns

Scenario: A resized window resizes the agent
  Given the Developer is attached to an agent that reports its terminal size on request
  When the Developer's window becomes 120 columns by 40 rows and the agent is asked for its size
  Then the agent reports 40 rows and 120 columns

Scenario: ctrl+c goes to the agent, not to attach
  Given the Developer is attached to an agent that keeps running until interrupted
  When the Developer presses ctrl+c
  Then the agent is interrupted and exits
  And attach ends because the agent exited
```

### US-08 — Leave attach safely [P0]
**As a** Developer, **I want** every way out of attach to give me back my terminal and never stop the agent by accident,
**so that** attaching is safe.

```gherkin
Scenario: ctrl+] detaches and the agent keeps running
  Given the Developer is attached to an echoing agent
  When the Developer presses ctrl+]
  Then attach ends successfully with "detached from agent <id>; it keeps running"
  And the agent is still running
  And the Developer's terminal settings are what they were before attaching

Scenario: Attach ends when the agent exits
  Given the Developer is attached to an agent
  When the agent exits with code 3
  Then attach ends successfully with "agent <id> exited with code 3"
  And the Developer's terminal settings are what they were before attaching

Scenario: Attaching to an exited agent shows its output and the exit note
  Given an agent that showed "bye" and exited with code 0
  When the Developer attaches to it
  Then the terminal shows "bye"
  And attach ends successfully with "agent <id> exited with code 0"

Scenario: A lost Daemon ends attach
  Given the Developer is attached to an agent
  When the Daemon goes away
  Then attach ends unsuccessfully with "connection to the cajex daemon was lost"
  And the Developer's terminal settings are what they were before attaching

Scenario: Attach told to quit restores the terminal and leaves the agent running
  Given the Developer is attached to an echoing agent
  When attach is told to quit
  Then attach ends
  And the agent is still running
  And the Developer's terminal settings are what they were before attaching

Scenario: Attaching to an unknown agent is refused
  When the Developer attaches to agent "000000000000"
  Then attach ends unsuccessfully with "cajex attach: agent not found"

Scenario: Attach without a Daemon is refused
  Given no Daemon is running
  When the Developer attaches to an agent
  Then attach ends unsuccessfully with "cajex attach: cannot reach the cajex daemon at <socket>"

Scenario: Attach needs a terminal
  Given a running agent
  When the Developer attaches with input that is not a terminal
  Then attach ends unsuccessfully with "cajex attach: standard input is not a terminal"
  And the agent is still running

Scenario: Attach without an agent shows the usage
  When the Developer runs "cajex attach" with no agent
  Then it ends with a usage error and shows "usage: cajex attach"
```

### US-09 — Several Developers attached at once [P1]
**As a** Developer, **I want** several terminals attached to one agent at once, **so that** I can follow it from more
than one place.

```gherkin
Scenario: Two attached terminals see the same output
  Given two terminals attached to one echoing agent
  When one of them types "ping" and enter
  Then both terminals show "ping"

Scenario: One terminal detaching leaves the other attached
  Given two terminals attached to one echoing agent
  When the first presses ctrl+]
  And the second types "still here" and enter
  Then the second terminal shows "still here"
  And the agent is still running
```

---

## 4. Business Flow & Logic

- **Merge:** find the Worktree → refuse unsaved edits in it → find the Base Branch (refuse if gone) → dry run of the
  merge without touching anything → conflict: answer with the conflicting files, stop → the dry run already contains
  everything on the Base Branch: refuse "nothing to merge" → find whether the Base Branch is open in a folder → open with
  unsaved edits to tracked files: refuse naming the folder → make the merged change on top of the Base Branch's latest
  change → if open in a folder, move that folder forward to the merged change (refused, nothing changed, if an untracked
  file would be overwritten); otherwise move the Base Branch to it, only if it has not moved meanwhile → if asked, remove
  the Worktree (its folder, branch and record) → answer with the merged change.
- **One at a time per repository:** merges, creates, removes and clean-up of the same repository never overlap.
- **Diff summary:** files changed by the Worktree branch since the point where it left the Base Branch, saved work only,
  with lines added and removed (binary files count as 0 and 0).
- **Attach:** check the input is a terminal → look up the agent (refuse unknown) → switch the terminal to raw mode →
  set the agent's size to the window → show recent output then live output; pass every keystroke except ctrl+] → on
  window resize set the agent's size again → end on ctrl+], agent exit, lost Daemon or being told to quit → restore the
  terminal → print the closing note on a new line.
- **Edge cases:** Base Branch moved by someone else between dry run and update → refused, nothing changed; removal
  after a successful merge fails → the merge stands and the failure is reported; keystrokes reaching an agent that just
  exited are dropped silently (attach ends with the exit note).

---

## 5. UI/UX Design & Interaction

- `cajex worktree merge <id> [--message <text>] [--remove] [--home <folder>]`:
  success → `merged <id> into <base> as <change>` (+ `removed <id>`), exit 0; conflict → `conflict: nothing was merged`
  then one conflicting file per line (control characters and escape sequences removed), exit 1; refusal → `cajex worktree: <reason>`, exit 1; usage error exit 2.
- `cajex worktree diff <id> [--home <folder>]`: one line per file `<added>\t<removed>\t<file>`, then
  `<n> file(s) changed, <a> insertions(+), <d> deletions(-)`; exit 0.
- `cajex attach <agent> [--home <folder>]`: closing notes printed on the error output on their own line:
  `detached from agent <id>; it keeps running`, `agent <id> exited with code <n>` (or `agent <id> exited` when no code is
  known), `connection to the cajex daemon was lost`. Exit 0 on detach / agent exit, 1 on refusal or lost Daemon, 2 on usage.
- Commands reach the Daemon on the same home choice as the Daemon (`--home`, then the environment, then the default).

---

## 6. Non-Functional Requirements

- **Performance:** a merge on a small repository answers in under 1 s; keystrokes and output show no perceptible lag.
- **Safety:** a refused or conflicting merge changes no branch, folder or file; a merge never discards an unsaved edit.
- **Compatibility:** git 2.38+ (dry-run merge support); macOS first, Linux best-effort.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **Dependencies:** Worktree Lifecycle (Worktrees, Base Branch, removal); Agent Runtime (watch, keystrokes, resize, look up).
- **Risks:** the repository has no configured author identity → merge fails with an internal error (reported, nothing
  changed); a slow attached terminal can be disconnected by the Daemon as a slow watcher (attach ends with the lost-connection note).

---

## 8. Appendix

- `BRIEF.md` (examples, assumptions), `docs/mvp-plan.md` (F7, F9).
