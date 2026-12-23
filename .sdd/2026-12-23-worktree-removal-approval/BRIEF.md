# Worktree Removal Approval — Requirements Brief

## Goal
An agent can ask to remove any worktree of its Project, also one of another team and also when that loses work, and the
Developer decides every time in the Cajex window.

## Current State
**Foundation exists** — an agent can remove the worktrees of its own team without asking, also losing uncommitted work.
A worktree of another team is refused, even when nobody works there any more; the Developer then has to clean up by hand.

## Decisions of the owner (2026-12-23)
- The Developer answers in the Cajex window. An agent saying "the Developer agreed" counts for nothing.
- Every removal an agent starts needs the answer, also a clean worktree of its own team.
- Losing uncommitted work on purpose stays possible, with the same answer.

## Assumptions
- An agent may ask only for worktrees of its own Project.
- "Every removal" includes the command line used by an agent and removing after a merge. The merge itself needs no answer.
- An unanswered request ends after 5 minutes and nothing is removed.
- The Developer's own removals ask nothing new. Cajex's clean-up of worktrees whose folder is gone stays as it is.
- An agent running git itself is outside Cajex's control and is not covered.
- The release is v1.5.0: new features since v1.4.0.
