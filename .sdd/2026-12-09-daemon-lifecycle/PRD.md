# Product Requirements Document (PRD) — Daemon Lifecycle Hygiene

**Status:** Finalized (autonomous run; see Assumptions in `BRIEF.md`)
**Version:** v1.0
**Owner:** CodeMachine0121
**Stakeholders:** Engineering (every team running long-lived Daemons with many Sub-agents)

---

## 1. Background & Goal (Why & Goal)

- **Problem Statement:** A Daemon that runs for a week with hundreds of Sub-agents keeps the output of every ended Agent
  in memory, lets a Worktree be removed from under a working Agent, keeps branches of forgotten Worktrees so the same
  Agent name can never get a Worktree again, forgets Worktrees whose drive is only temporarily away, and re-reads the
  whole Worktree folder every second while the Review page is open — leaving stored copies of files behind in the
  repository on every look.
- **Expected Outcome:**
  - Memory held for ended Agents' output is bounded: only the 20 most recently ended Agents keep their output.
  - No Worktree is ever removed while an Agent that has not ended works in it; a spawn never targets a missing Worktree.
  - Clean-up frees the owner name of a vanished Worktree whose branch holds no unmerged work, never deletes unmerged
    work, and never forgets the Worktrees of a repository it cannot reach.
  - Looking at an unchanged Worktree's changes repeatedly does not make the repository's stored data grow, and costs
    no re-reading of the Worktree's file contents.
- **Out of Scope:** changing the Review page's refresh rhythm or anything it shows; keeping Agent output across restarts;
  Terminals blocking Worktree removal; cleaning up branches left behind before this change; deleting stored
  Agent-to-Worktree links.

---

## 2. User Personas

- **Primary Role(s):** the Developer (removes and merges Worktrees, watches Agents, uses the Review page); Agents that
  spawn Sub-agents.
- **Usage Context:** a Daemon left running for days on the Developer's machine, with many Sub-agents coming and going.

---

## 3. User Stories & Acceptance Criteria

Terms: **ended Agent** = an Agent whose status is exited; **Agent working in a Worktree** = an Agent that has not ended
(waiting in line, starting, running or frozen) whose start folder is the Worktree's folder or a folder inside it;
**unmerged work** = saved changes on the Worktree's branch whose content its Base Branch does not contain (Cajex merges
land as one new change, so content counts, not history); **repository's stored
data** = the files the repository keeps its saved file contents in.

### US-01 — Output of ended Agents is bounded [P0]
**As a** Developer, **I want** the Daemon to keep output only for the most recently ended Agents, **so that** a
long-running Daemon does not grow without limit.

```gherkin
Scenario: An ended Agent's output is replayed
  Given an Agent that printed "hello" and then ended
  And no other Agent ended after it
  When the Developer watches that Agent
  Then "hello" is replayed
  And the watch ends

Scenario: The 20th most recently ended Agent still has its output
  Given an Agent A that printed "hello" and then ended
  And 19 other Agents ended after A
  When the Developer watches A
  Then "hello" is replayed
  And the watch ends

Scenario: The 21st most recently ended Agent has lost its output
  Given an Agent A that printed "hello" and then ended
  And 20 other Agents ended after A
  When the Developer watches A
  Then nothing is replayed
  And the watch ends
  And A is still listed as exited

Scenario: A running Agent keeps its output however many Agents end
  Given a running Agent B that printed "first"
  And 21 other Agents ended after B started
  When the Developer watches B
  Then "first" is replayed
  And output B prints afterwards keeps arriving

Scenario: Watching an unknown Agent is refused
  Given no Agent "ghost"
  When the Developer watches "ghost"
  Then watching is refused as not found
```

### US-02 — A Worktree in use cannot be removed [P0]
**As a** Developer, **I want** removal of a Worktree an Agent still works in to be refused, **so that** no Agent loses its
folder mid-work.

```gherkin
Scenario: A Worktree whose Agent has ended is removed
  Given a Worktree whose only Agent "coder" has ended
  When the Worktree is removed
  Then its folder and its branch no longer exist and it is no longer listed

Scenario: A running Agent blocks even a forced removal
  Given a Worktree in which Agent "coder" is running
  When the Worktree is removed with force
  Then removal is refused as a wrong state with a message "worktree is in use by an agent: coder"
  And its folder, its branch and its listing are all still there

Scenario: A frozen Agent blocks removal
  Given a Worktree in which Agent "coder" is frozen
  When the Worktree is removed
  Then removal is refused as a wrong state with a message "worktree is in use by an agent: coder"

Scenario: An Agent waiting in line blocks removal
  Given a Worktree in which Agent "next" waits in line to start
  When the Worktree is removed
  Then removal is refused as a wrong state with a message "worktree is in use by an agent: next"

Scenario: An Agent in a folder inside the Worktree blocks removal
  Given a Worktree in a folder inside which Agent "deep" is running
  When the Worktree is removed
  Then removal is refused as a wrong state with a message "worktree is in use by an agent: deep"

Scenario: An Agent started from a link to a folder inside the Worktree blocks removal
  Given a Worktree and a link elsewhere that points to its folder
  And Agent "linked" running, started from that link
  When the Worktree is removed with force
  Then removal is refused as a wrong state with a message "worktree is in use by an agent: linked"

Scenario: An Agent in the project folder does not block removal
  Given a Worktree of a project
  And Agent "root" running in the project folder
  When the Worktree is removed
  Then the Worktree is no longer listed
  And "root" is still running
```

### US-03 — Merging with removal respects a Worktree in use [P0]
**As a** Developer, **I want** merge-with-removal to be all-or-nothing when an Agent works in the Worktree, **so that** I
never get a half-done answer.

```gherkin
Scenario: Merge with removal is refused while an Agent works in the Worktree
  Given a Worktree with one saved change in which Agent "coder" is running
  When the Worktree is merged with removal
  Then merging is refused as a wrong state with a message "worktree is in use by an agent: coder"
  And the Base Branch has not moved
  And the Worktree is still listed

Scenario: Merge without removal is allowed while an Agent works in the Worktree
  Given a Worktree with one saved change in which Agent "coder" is running
  When the Worktree is merged without removal
  Then the Base Branch contains the change
  And the Worktree is still listed

Scenario: Merge with removal works once the Agent has ended
  Given a Worktree with one saved change whose Agent "coder" has ended
  When the Worktree is merged with removal
  Then the Base Branch contains the change
  And the Worktree is no longer listed
```

### US-04 — A spawn never targets a missing Worktree [P0]
**As an** Agent, **I want** a spawn into another Agent's Worktree to be refused when that Worktree is gone, **so that** no
Sub-agent starts in a folder that does not exist.

```gherkin
Scenario: Sharing the Worktree of an Agent whose Worktree was removed is refused
  Given Agent X was spawned into a new Worktree and has ended
  And that Worktree was removed
  When an Agent of the same project spawns a Sub-agent into the Worktree of X
  Then the spawn is refused as a wrong state with a message saying that agent's worktree no longer exists
  And no new Agent is listed
```

### US-05 — Clean-up never loses work and frees the owner name [P0]
**As a** Developer, **I want** clean-up to free names of vanished Worktrees without losing work, **so that** Agents can be
spawned again under the same name.

```gherkin
Scenario: A vanished Worktree without unmerged work is forgotten with its branch
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree for owner "api" whose folder was deleted by hand and whose branch has no unmerged work
  When a few clean-up intervals pass
  Then the Worktree is no longer listed
  And its branch no longer exists
  And creating a Worktree for owner "api" in that repository succeeds

Scenario: A vanished Worktree with unmerged work is kept
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree whose folder was deleted by hand and whose branch has one saved change its Base Branch does not contain
  When a few clean-up intervals pass
  Then the Worktree is still listed
  And its branch still exists

Scenario: A vanished Worktree whose work was merged without removal is forgotten with its branch
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree for owner "api" whose saved change was merged without removal
  And whose folder was then deleted by hand
  When a few clean-up intervals pass
  Then the Worktree is no longer listed
  And its branch no longer exists

Scenario: The Worktrees of an unreachable repository are kept
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree whose repository folder can no longer be reached
  When a few clean-up intervals pass
  Then the Worktree is still listed

Scenario: A Worktree whose folder still exists is kept
  Given the Daemon runs clean-up every 200 milliseconds
  And a Worktree whose folder exists
  When a few clean-up intervals pass
  Then the Worktree is still listed
```

The existing scenarios "An interval of zero turns clean-up off" and "The master switch turns all background work off"
(feature `2026-12-09-worktree-lifecycle`) stay unchanged.

### US-06 — Looking at an unchanged Worktree is cheap [P1]
**As a** Developer, **I want** the Review page's repeated looks to cost nothing when nothing changed, **so that** a big
repository is not slowed down or filled up while I review.

```gherkin
Scenario: Repeated looks at an unchanged Worktree leave no stored data behind
  Given a Worktree with one edited tracked file and one new file
  When its All changes are listed 20 times with nothing touched in between
  Then all 20 answers are identical
  And the repository's stored data has not grown

Scenario: Opening one file repeatedly leaves no stored data behind
  Given a Worktree with one edited tracked file "a.txt" and one new file
  When the change of "a.txt" is opened 20 times with nothing touched in between
  Then all 20 answers are identical
  And the repository's stored data has not grown

Scenario: A further edit to an already changed file shows on the next look
  Given a Worktree whose edited file "a.txt" was listed with 1 added line
  When one more line is added to "a.txt" and the changes are listed again
  Then "a.txt" is listed with 2 added lines

Scenario: A new saved change shows on the next look
  Given a Worktree whose changes were listed once with no saved change
  When a change adding file "b.txt" is saved in the Worktree and the Committed changes are listed again
  Then "b.txt" is listed as added

Scenario: A new split-off point shows on the next look
  Given a Worktree with a saved change adding "b.txt" whose Committed changes list "b.txt"
  When the Base Branch gains the same change, the Worktree's branch takes in the Base Branch, and the Committed changes are listed again
  Then "b.txt" is no longer listed among the Committed changes

Scenario: An untouched Viewed file stays Viewed
  Given a Worktree whose changed file "a.txt" is ticked as Viewed
  When the changes are listed 5 times with nothing touched in between
  Then "a.txt" is Viewed every time

Scenario: A Daemon that was killed leaves no change-look copies behind after it restarts
  Given a Daemon whose changes of a Worktree with a new file were listed
  And that Daemon was killed without a chance to stop
  When the Daemon starts again with the same Cajex home
  Then no copy of the previous run's change looks remains in the Cajex home

Scenario: A Daemon that stops normally leaves no change-look copies behind
  Given a Daemon whose changes of a Worktree with a new file were listed
  When the Daemon stops normally
  Then no copy of its change looks remains in the Cajex home

Scenario: A Viewed file edited afterwards shows as changed since viewed
  Given a Worktree whose changed file "a.txt" is ticked as Viewed
  When "a.txt" is edited and the changes are listed again
  Then "a.txt" is shown as changed since it was viewed
```

---

## 4. Business Flow & Logic

- **Core Business Rules:**
  - Ended-Agent output: the 20 most recently ended Agents (Daemon-wide) keep their output; when another Agent ends, the
    oldest kept output is dropped. A dropped output replays as empty, exactly like after a restart.
  - Worktree in use: removal (forced or not) and merge-with-removal are refused, before anything changes, while any Agent
    works in the Worktree. The refusal names every such Agent. Merge without removal is unaffected.
  - Shared-Worktree spawn: the Worktree of the target Agent must still be listed; otherwise the spawn is refused saying
    that agent's worktree no longer exists.
  - Clean-up, per repository: an unreachable repository is skipped. A Worktree whose folder is gone is forgotten together
    with its branch only when the branch holds no unmerged work (judged by content, so work merged without removal
    counts as merged; a merge that would conflict counts as unmerged); otherwise it is kept. A failure on one Worktree leaves it
    for the next round and does not stop the others.
  - Change looks: answers are identical to before. A look at a Worktree that has not changed since the previous look
    reuses what that look learned; any change to the Worktree's current change, its Base Branch, or any file that is or
    becomes changed is seen on the next look. Looks never add to the repository's stored data.
- **Edge Cases:**
  - An Agent ends while a removal is checking: the removal is judged on the Agents not ended at that moment.
  - The Base Branch of a vanished Worktree is itself gone: unmerged work is judged against the Base Branch the Worktree
    falls back to (as merge already does); if none can be found, the Worktree is kept.
  - A daemon restart drops everything kept for cheap looks; the first look afterwards reads the Worktree in full.
  - Copies kept for cheap looks live in the Cajex home only while the Daemon runs: removed on a normal stop, and wiped at
    start for a Daemon that was killed. A copy that vanished while the Daemon runs is rebuilt on the next look.

---

## 5. UI/UX Design & Interaction

- No screen changes. The refusal message for a Worktree in use appears wherever removal and merge refusals already appear
  (command line, terminal UI).

---

## 6. Non-Functional Requirements

- **Performance:** a repeat look at an unchanged Worktree does not re-read the content of its files; memory for ended
  Agents' output is bounded by 20 × the existing per-Agent output limit.
- **Security:** unchanged; project isolation of spawns and change looks stays as it is.
- **Compatibility:** macOS first, Linux best-effort (as the project).

---

## 7. Dependencies & Risks

- **External Dependencies:** the `git` command line.
- **Known Risks:**
  - Judging "nothing changed" from file sizes and modification times can miss an edit that keeps both the same; file
    systems with fine-grained modification times make this practically impossible during a review.
  - A Worktree started by the Developer outside the Daemon's knowledge is not protected (no Agent is known to work in it).

---

## 8. Appendix

- `BRIEF.md` (this folder) — examples and Assumptions.
- Sibling features: `2026-12-09-worktree-lifecycle`, `2026-12-09-merge-attach`, `2026-12-09-agent-runtime`,
  `2026-12-09-orchestrator-mcp`, `2026-12-09-review-page`, `2026-12-09-diff-content`.
