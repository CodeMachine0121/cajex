# Product Requirements Document (PRD) — Worktree Lifecycle

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)

> **Superseded in part (2026-12-10):** later changes: a worktree is cut for one agent but may be shared, or skipped (`project_folder`) — PR #17; a deleted Base Branch falls back up the lineage — PR #18; a worktree an agent works in cannot be removed even forced, and clean-up deletes a vanished worktree's branch when its work is already on the Base Branch (otherwise keeps it) — PR #23 (`.sdd/2026-12-09-daemon-lifecycle/`); worktree actions are Developer-only — PR #21, except merge / remove / diff / review of the worktrees cut for the caller's own Agent Subtree — PR #25; Folder Projects (`.sdd/2026-12-10-folder-project/`): worktrees are cut at a place inside a Project on a branch (started, taken over or followed from the remote), kept under the Worktree Home instead of `.worktrees/` (no `.git/info/exclude` line any more), and only branches Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (the orchestrator, merge and terminal UI features build on this)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** Several agents working on one repository at once overwrite each other's files when they share
  one checkout. Each agent needs its own Worktree on its own branch, created fast, kept out of the repository's change
  list, removed safely, and forgotten when it disappears behind Cajex's back.
- **Expected Outcome:**
  - A Worktree for a named owner is ready in under one second on a small repository.
  - The repository's own change list never shows Worktree folders.
  - Unsaved edits are never discarded without an explicit force.
  - Worktrees whose folder vanished stop being listed after the next background clean-up.
  - A Developer can create, list and remove Worktrees by hand from the command line.
- **Out of Scope:** linking Worktrees to registered Projects or Agents; a Base Branch taken from a parent agent;
  merging, rebasing, checkpoint commits; fast copy of dependency folders; locking an agent to its Worktree; deleting
  branches during background clean-up.

---

## 2. User Personas

- **Primary Role(s):** The Developer (single owner of the machine), and — through later features — the Daemon acting on
  behalf of agents.
- **Usage Context:** A terminal on the developer's own macOS (Linux best-effort) machine with a running Daemon.

---

## 3. User Stories & Acceptance Criteria

Terms: **repository** = a local git repository named by its folder; **owner name** = who the Worktree is for;
**slug** = the owner name in lower-case letters and digits, every other run of characters replaced by one dash,
no leading or trailing dash; **private ignore list** = the repository's own, uncommitted list of ignored paths.

### US-01 — Create a Worktree [P0]
**As a** Developer, **I want** a new Worktree on its own branch for an owner, **so that** that owner works without
touching anyone else's files.

```gherkin
Scenario: A Worktree is created from the current branch
  Given a repository whose current branch is "main"
  When a Worktree is created for owner "Coder 1" without a Base Branch
  Then the answer gives an identifier, the folder "<repository>/.worktrees/<identifier>", branch "cajex/coder-1" and Base Branch "main"
  And that folder is a checkout of branch "cajex/coder-1" pointing at the same commit as "main"

Scenario: A Worktree is created from a named Base Branch
  Given a repository with a branch "develop" one commit ahead of "main"
  When a Worktree is created for owner "api" with Base Branch "develop"
  Then the Worktree is on branch "cajex/api" pointing at the tip of "develop"
  And the answer gives Base Branch "develop"

Scenario: The owner name is turned into a slug for the branch
  Given a repository
  When a Worktree is created for owner "  --Fix__Login!!  "
  Then the Worktree is on branch "cajex/fix-login"

Scenario: An owner name with nothing usable is refused
  Given a repository
  When a Worktree is created for owner "!!!"
  Then creation is refused as invalid input with "owner name is not usable"
  And no Worktree folder or branch is created

Scenario: An empty owner name is refused
  Given a repository
  When a Worktree is created for owner ""
  Then creation is refused as invalid input with "owner name is not usable"

Scenario: A folder that is not a repository is refused
  Given a folder that is not a repository
  When a Worktree is created in it for owner "api"
  Then creation is refused as invalid input with "not a git repository"

Scenario: An unknown Base Branch is refused
  Given a repository without a branch "nope"
  When a Worktree is created for owner "api" with Base Branch "nope"
  Then creation is refused as not found with "base branch not found"
  And no branch "cajex/api" exists

Scenario: A repository on no branch needs a named Base Branch
  Given a repository whose checkout is on no branch
  When a Worktree is created for owner "api" without a Base Branch
  Then creation is refused as a wrong state with "repository has no current branch; name a base branch"

Scenario: A second Worktree for the same branch is refused
  Given a repository that already has a Worktree for owner "api"
  When another Worktree is created for owner "api"
  Then creation is refused as already existing with "worktree branch already exists"
  And the repository still has exactly one Worktree

Scenario: Two Worktrees in one repository get different identifiers
  Given a repository
  When Worktrees are created for owners "a" and "b"
  Then the two identifiers differ and the two folders differ

Scenario: A folder inside the repository stands for the repository
  Given a repository with a sub-folder "src"
  When a Worktree is created in "<repository>/src" for owner "api"
  Then the Worktree folder is "<repository>/.worktrees/<identifier>"
```

### US-02 — Worktree folders stay out of the change list [P0]
**As a** Developer, **I want** Worktree folders ignored by my repository automatically, **so that** my own change list stays clean.

```gherkin
Scenario: The ignore line is added on create
  Given a repository whose private ignore list has no ".worktrees/" line
  When a Worktree is created
  Then the private ignore list contains the line ".worktrees/"
  And the repository's change list shows nothing

Scenario: The ignore line is never duplicated
  Given a repository whose private ignore list already contains ".worktrees/"
  When two more Worktrees are created
  Then the private ignore list contains ".worktrees/" exactly once

Scenario: Other ignore lines are kept
  Given a repository whose private ignore list contains "*.log" and no line break at the end
  When a Worktree is created
  Then the private ignore list contains "*.log" and ".worktrees/" on separate lines, each exactly once

Scenario: A missing private ignore list is created
  Given a repository without a private ignore list
  When a Worktree is created
  Then the private ignore list exists and contains ".worktrees/"
```

### US-03 — List Worktrees [P0]
**As a** Developer, **I want** to see the Worktrees Cajex made in a repository, **so that** I know who works where.

```gherkin
Scenario: Worktrees are listed oldest first with their details
  Given a repository with a Worktree for owner "a" created before one for owner "b"
  When the Worktrees of the repository are listed
  Then the list is "a" then "b", each with identifier, owner name, branch, Base Branch and folder

Scenario: A repository with no Worktrees lists nothing
  Given a repository with no Worktrees
  When its Worktrees are listed
  Then the list is empty

Scenario: Only the named repository's Worktrees are listed
  Given repository R1 with a Worktree for "a" and repository R2 with a Worktree for "b"
  When the Worktrees of R1 are listed
  Then the list holds only "a"
```

### US-04 — Remove a Worktree [P0]
**As a** Developer, **I want** to remove a Worktree when its owner is done, **so that** the repository does not fill
up — without losing edits by accident.

```gherkin
Scenario: A clean Worktree is removed with its branch
  Given a Worktree with no unsaved edits
  When it is removed by identifier
  Then its folder no longer exists
  And its branch no longer exists
  And it is no longer listed

Scenario: A changed tracked file blocks removal
  Given a Worktree in which a committed file was changed
  When it is removed without force
  Then removal is refused as a wrong state with "worktree has uncommitted changes"
  And its folder, branch and listing are kept

Scenario: A new untracked file blocks removal
  Given a Worktree containing a new file not yet committed
  When it is removed without force
  Then removal is refused as a wrong state with "worktree has uncommitted changes"

Scenario: A forced removal discards unsaved edits
  Given a Worktree with unsaved edits
  When it is removed with force
  Then its folder and branch no longer exist and it is no longer listed

Scenario: A Worktree whose folder was deleted by hand is still removed
  Given a Worktree whose folder was deleted by hand
  When it is removed by identifier
  Then removal succeeds
  And its branch no longer exists and it is no longer listed

Scenario: An unknown identifier is refused
  Given no Worktree with identifier "wt-unknown"
  When "wt-unknown" is removed
  Then removal is refused as not found with "worktree not found"
```

### US-05 — Background clean-up [P1]
**As a** Developer, **I want** vanished Worktrees forgotten automatically, **so that** lists stay truthful.

```gherkin
Scenario: A Worktree whose folder disappeared is forgotten
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree whose folder was deleted by hand
  When a few clean-up intervals pass
  Then the Worktree is no longer listed
  And the repository's own list of worktrees no longer includes that folder

Scenario: A Worktree whose folder still exists is kept
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree whose folder exists
  When a few clean-up intervals pass
  Then the Worktree is still listed

Scenario: An interval of zero turns clean-up off
  Given the Daemon's clean-up interval is zero
  And a Worktree whose folder was deleted by hand
  When one second passes
  Then the Worktree is still listed

Scenario: The master switch turns all background work off
  Given the Daemon's background work is switched off and its clean-up interval is 200 milliseconds
  And a Worktree whose folder was deleted by hand
  When one second passes
  Then the Worktree is still listed
```

### US-06 — Worktrees are remembered [P0]
**As a** Developer, **I want** Worktree records to survive a Daemon restart, **so that** I can still list and remove them.

```gherkin
Scenario: Worktrees survive a restart with records on disk
  Given a Daemon that keeps records on disk and has a Worktree for owner "api"
  When the Daemon is stopped and started again on the same home folder
  Then the Worktree for "api" is still listed with the same identifier

Scenario: A throwaway Daemon forgets its Worktrees on restart
  Given a Daemon that keeps records only in memory and has a Worktree for owner "api"
  When the Daemon is stopped and started again
  Then the repository lists no Worktrees
```

### US-07 — Command line [P0]
**As a** Developer, **I want** worktree commands on the Cajex program, **so that** I can try the feature by hand.

```gherkin
Scenario: The create command reports the new Worktree
  Given a running Daemon and a repository
  When the Developer runs the worktree create command with the repository and owner "api"
  Then the output shows the identifier, the folder and branch "cajex/api"
  And the command ends successfully

Scenario: The create command accepts a Base Branch
  Given a running Daemon and a repository with branch "develop"
  When the Developer runs the worktree create command with owner "api" and Base Branch "develop"
  Then the output shows Base Branch "develop"
  And the command ends successfully

Scenario: The list command shows the Worktrees
  Given a running Daemon and a repository with a Worktree for owner "api"
  When the Developer runs the worktree list command with the repository
  Then the output shows a line with its identifier, "api" and "cajex/api"
  And the command ends successfully

Scenario: The remove command removes the Worktree
  Given a running Daemon and a clean Worktree
  When the Developer runs the worktree remove command with its identifier
  Then the output says the Worktree was removed
  And the folder no longer exists

Scenario: The remove command shows a refusal
  Given a running Daemon and a Worktree with unsaved edits
  When the Developer runs the worktree remove command without force
  Then the error output contains "worktree has uncommitted changes"
  And the command ends unsuccessfully

Scenario: The remove command with force discards edits
  Given a running Daemon and a Worktree with unsaved edits
  When the Developer runs the worktree remove command with force
  Then the command ends successfully and the folder no longer exists

Scenario: No running Daemon is reported
  Given no Daemon runs on the chosen home folder
  When the Developer runs the worktree list command
  Then the error output contains "cannot reach the cajex daemon"
  And the command ends unsuccessfully

Scenario: A missing owner name shows the usage
  When the Developer runs the worktree create command with only a repository
  Then the error output shows the worktree usage
  And the command ends with a usage failure
```

---

## 4. Business Flow & Logic

- **Create:** resolve the repository's top folder → pick the Base Branch (named, else current) → check the slug →
  make sure the private ignore list holds `.worktrees/` once → create branch + checkout in one step → remember it.
  If remembering fails, the checkout and branch just made are taken back.
- **Remove:** find the record → unless forced, refuse when the checkout has unsaved edits → remove the checkout
  (tolerating a folder already gone) → delete the branch even if unmerged → forget the record.
- **Clean-up:** for each remembered Worktree whose folder is gone, forget it; for each repository touched, ask the
  repository to forget stale worktree bookkeeping. A repository folder that vanished entirely: the record is forgotten.
  A failure on one repository does not stop the others. Branches are kept.
- **Identifier:** `wt-` followed by 8 lower-case hexadecimal characters, unique among remembered Worktrees.
- **One at a time per repository:** creates and removes in the same repository never overlap.
- **Edge cases:** Daemon stops mid-create → whatever git finished stays; the record may be missing (accepted, removed by
  hand); record store error → the request fails with an internal error and no detail leaks.

---

## 5. UI/UX Design & Interaction

- Command line only. Usage: `cajex worktree create <repository> <owner-name> [--base <branch>]`,
  `cajex worktree list <repository>`, `cajex worktree remove <identifier> [--force]`; options may come before or after
  the positional values. A relative repository folder is taken relative to the current folder.
- The commands reach the Daemon on the same home folder choice as the Daemon (`--home`, then the environment, then the default).
- Exit: 0 success, 1 refusal / unreachable Daemon, 2 usage error. Refusals print `cajex worktree: <reason>` on the error output.
- Empty list prints nothing and ends successfully.

---

## 6. Non-Functional Requirements

- **Performance:** create < 1 s on a small repository (one commit, a few files).
- **Security:** only the Daemon's owner reaches it (inherited); Worktree folders are always inside `<repository>/.worktrees/`.
- **Compatibility:** git 2.30+ on macOS; Linux best-effort.
- **Analytics / Tracking:** N/A.

---

## 7. Dependencies & Risks

- **External Dependencies:** the developer's installed git program.
- **Known Risks:** git refuses some operations while another git command holds the repository's lock — surfaced as an
  internal error; slugs of different owners may collide (`A B` and `a-b`) — the second is refused as already existing.

---

## 8. Appendix

- `BRIEF.md` (examples and assumptions), `docs/mvp-plan.md` (F2), `docs/tech-stack.md` (git via CLI, `.worktrees/` exclusion).
