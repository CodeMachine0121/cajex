# Worktree Removal Approval — PRD

**Status:** Finalized (scope and place of the answer chosen by the owner on 2026-12-23)

## 1. Background & Goal
See `BRIEF.md`. Success: no agent removes a worktree without the Developer's answer, and an agent can get any idle
worktree of its Project cleaned up without the Developer typing commands.

Out of scope: approving other actions; answering from the command line or a remote device; remembering an answer.

## 2. Changes to Earlier Behavior
| Earlier feature | Previously | Now | Why |
|---|---|---|---|
| 2026-12-23-agent-team-tools, 2026-12-09-agent-authorization | An agent removes its own team's worktrees at once | Every removal by an agent waits for the Developer | The owner wants to decide |
| same | A worktree outside the agent's team is refused | It may be asked for, inside the same Project | Clean-up after another team |

## 3. User Stories & Acceptance Criteria

### US-01 — Ask before removing
```gherkin
Scenario: The Developer approves
  Given lead's teammate coder has ended and its worktree is clean
  When lead asks to remove the worktree
  Then the worktree is still there and the request waits for the Developer
  When the Developer approves
  Then the worktree is gone and lead is told it was removed

Scenario: The Developer refuses
  Given a waiting request of lead
  When the Developer refuses
  Then the worktree stays and lead is told "the Developer refused to remove the worktree"

Scenario: A worktree of another team
  Given other, of the same Project but not of lead's team, has ended
  When lead asks to remove other's worktree and the Developer approves
  Then the worktree is gone

Scenario: A worktree of another Project
  When lead asks to remove a worktree of another Project
  Then it is refused as outside what lead may act on, and the Developer is not asked

Scenario: An unknown worktree
  When lead asks to remove a worktree that does not exist
  Then it is refused with the same words as one of another Project

Scenario: The command line asks too
  When lead removes a worktree with the Cajex command
  Then the request waits for the Developer in the same way

Scenario: The Developer's own removal
  When the Developer removes a worktree
  Then it is removed at once and no request appears
```

### US-02 — Losing work
```gherkin
Scenario: Uncommitted work without accepting the loss
  Given the worktree has uncommitted changes in a.go
  When lead asks to remove it without accepting the loss
  Then it is refused naming a.go, and the Developer is not asked

Scenario: Uncommitted work, accepting the loss
  Given the worktree has uncommitted changes in a.go
  When lead asks to remove it accepting the loss
  Then the request names a.go as lost
  When the Developer approves
  Then the worktree is gone

Scenario: Commits that were never merged
  Given the worktree's branch was started by Cajex and holds a commit its base branch lacks
  When lead asks to remove it
  Then the request says unmerged commits are lost

Scenario: The worktree changed after the request
  Given a waiting request that names a.go as lost
  When b.go is changed in the worktree and the Developer then approves
  Then nothing is removed and lead is told "the worktree changed since the Developer was asked"

Scenario: An agent still works there
  When lead asks to remove a worktree a live agent works in
  Then it is refused naming that agent, and the Developer is not asked
```

### US-03 — Merge and remove
```gherkin
Scenario: The merge does not wait
  Given coder has ended and its worktree holds a commit
  When lead merges it and asks to remove it
  Then the base branch has the work before the Developer answers
  When the Developer approves
  Then the worktree is gone and lead is told merged and removed

Scenario: Merged, removal refused
  Given the same waiting request
  When the Developer refuses
  Then the work stays merged, the worktree stays, and lead is told both
```

### US-04 — Only the Developer answers
```gherkin
Scenario: An agent tries to answer
  Given a waiting request
  When an agent lists or answers removal requests
  Then it is refused as for the Developer only, and the request still waits

Scenario: Nobody answers
  Given a waiting request
  When 5 minutes pass
  Then the worktree stays, lead is told "the Developer did not answer in time", and the request no longer shows

Scenario: The asking agent goes away
  Given a waiting request
  When the asking agent stops waiting
  Then the request no longer shows and nothing is removed

Scenario: Asked twice
  Given a waiting request for a worktree
  When the same worktree is asked for again
  Then the second is refused with "the Developer is already asked about this worktree"
```

### US-05 — The window asks
```gherkin
Scenario: The question
  Given the window is open and no other pop-up is
  When a request waits
  Then the window shows who asks, the worktree's branch, folder and Project, and what is lost

Scenario: Answering
  When the Developer presses y
  Then the request is approved
  When the Developer presses n
  Then the request is refused

Scenario: Enter is no answer
  When the Developer presses enter
  Then the question stays and nothing is removed

Scenario: A question that just opened
  When the Developer presses y within a second after a question opened by itself
  Then nothing is approved and the question stays

Scenario: The asked-about request ends
  Given the window asks about one request and another waits
  When the first ends
  Then its question closes before the window asks about the other

Scenario: A window too small
  Given the window cannot show the whole question
  When the Developer presses y
  Then nothing is approved and the window says it is too small

Scenario: While typing
  Given the Developer types to an agent or a terminal
  When a request waits
  Then the question opens at once
  And no key answers it until the Developer pressed none for a second
  And after the answer the Developer types on where they were

Scenario: Another pop-up is open
  Given the Developer has another pop-up open
  When a request waits
  Then it stays and the top bar says a removal waits

Scenario: Later
  When the Developer presses esc
  Then the question closes, the request still waits, and the command palette's "Answer worktree removal" opens it again
```

## 4. Non-Functional Requirements
- File, branch and agent names are shown without control characters.
- A request is kept in memory only; a stopped Daemon answers every waiting agent and removes nothing.
