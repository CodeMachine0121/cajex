# Daemon Lifecycle Hygiene — Requirements Brief

## Goal
Let the Daemon run for weeks with hundreds of Sub-agents without slowly eating memory, disk and processor, and without
pulling the floor from under an Agent that is still working. Four gaps found in a codebase review are closed:

1. the output of every Agent that ever ended is kept in memory until the Daemon stops;
2. a Worktree can be removed (or merged and removed) while an Agent is still working in it, and a later "share that
   Agent's Worktree" spawn then starts in a folder that no longer exists;
3. background clean-up forgets a vanished Worktree but keeps its branch, so the same Agent name can never get a
   Worktree again, and a Worktree that is only temporarily out of reach (its drive is not mounted) is forgotten for good;
4. the Review page looks at a Worktree every second and each look re-reads the whole folder and leaves stored copies of
   the changed files behind in the repository, even when nothing changed.

The smallest change that fixes these; every other behaviour and every existing acceptance criterion stays as it is.

## Requirements

### R1 — Output of ended Agents is kept only for the most recent ones
- While an Agent runs, its recent output is kept and replayed to anyone who watches it, exactly as today.
- After an Agent ends, its output stays available to watch, but the Daemon keeps the output of only the **20 most
  recently ended Agents**. When a 21st Agent ends, the output of the one that ended longest ago is let go.
- Watching an ended Agent whose output was let go behaves exactly like watching an ended Agent after a Daemon restart:
  the Agent is still known and listed, the replay is empty, and the watch ends at once.

### R2 — A Worktree an Agent is working in cannot be removed under it
- An Agent "works in" a Worktree when the folder it was started in is the Worktree's folder or a folder inside it, and
  the Agent has not ended yet (waiting in line, starting, running or frozen).
- Removing such a Worktree is refused, **even when forced**, with a message naming the Agents still working in it. The
  Developer stops those Agents first. Nothing is removed.
- Merging such a Worktree **with removal** is refused the same way, before anything is merged. Merging without removal
  is still allowed (it never touches the folder).
- Once every Agent in it has ended, removal and merge-with-removal work exactly as today.
- Spawning a Sub-agent into "the Worktree of Agent X" is refused, saying that Agent's Worktree no longer exists, when
  the Worktree Agent X worked in no longer exists, instead of starting an Agent in a missing folder.

### R3 — Clean-up never loses work and frees the Agent name
- When a repository's own folder cannot be reached (for example its drive is not mounted), clean-up leaves every
  Worktree of that repository untouched for this round.
- When a Worktree's folder is gone but its repository is reachable:
  - if its branch holds no saved work that is not already on its Base Branch, clean-up forgets the Worktree **and
    deletes its branch**, so a new Worktree for the same owner name can be created again;
  - if its branch holds saved work that is not on its Base Branch, clean-up keeps the Worktree (it stays listed, and
    the Developer can still merge or remove it) and deletes nothing.
- A Worktree whose folder exists is kept, as today. The clean-up interval and the master switch work as today.

### R4 — Looking at a Worktree's changes is cheap when nothing changed
- The answers of the Review page and of the change commands are exactly the same as today in every case.
- When nothing in the Worktree changed since the previous look (no file edited, added or deleted, no new commit, Base
  Branch not moved), a repeated look does not re-read the content of the Worktree's files.
- Looking at changes never leaves lasting data behind in the repository: however often the Review page looks, the
  repository's stored data does not grow because of it.
- Opening one file's change does not re-work every other changed file when nothing changed.
- Checking whether a Viewed file was edited since it was ticked does not re-read that file when the file was not touched
  since the previous check.
- Any change — including another edit to a file that was already changed — shows on the very next look.

## Examples (Specification by Example)
Each example lists only the data that affects the behaviour.

### Rule R1: output of ended Agents
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Agent A printed "hello" and ended; 0 other Agents ended after it | the Developer watches A | "hello" is replayed and the watch ends |
| 2 (boundary) | A ended, then 19 other Agents ended (A is the 20th most recent) | watch A | its output is replayed |
| 3 (boundary) | A ended, then 20 other Agents ended (A is the 21st most recent) | watch A | A is known, the replay is empty, the watch ends |
| 4 (exception) | Agent B still running, 30 Agents ended after it started | watch B | B's recent output is replayed and new output keeps flowing |
| 5 (exception) | no Agent "ghost" | watch "ghost" | refused as not found (as today) |

### Rule R2: Worktree in use
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Worktree W, its only Agent "coder" has ended | remove W | W, its folder and branch are gone |
| 2 (exception) | Agent "coder" running in W | remove W with force | refused: W is in use by "coder"; folder, branch and record still there |
| 3 (exception) | Agent "coder" frozen in W | remove W | refused the same way |
| 4 (exception) | Agent "next" waiting in line to start in W | remove W | refused the same way |
| 5 (boundary) | Agent "deep" running in a folder inside W | remove W | refused the same way |
| 6 (boundary) | Agent "root" running in the project folder (W is inside the project) | remove W | W is removed; "root" is not in W |
| 7 (exception) | "coder" running in W, W has saved work | merge W with removal | refused before merging; Base Branch unchanged |
| 8 (happy) | "coder" running in W, W has saved work | merge W without removal | merged as today; W still exists |
| 9 (happy) | "coder" ended in W, W has saved work | merge W with removal | merged and removed as today |
| 10 (exception) | Agent X worked in W, W was later removed | an Agent spawns a Sub-agent into "the Worktree of X" | refused: that Agent's Worktree no longer exists; no Agent is started |

### Rule R3: clean-up
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | W for owner "api", folder deleted by hand, branch has no work beyond its Base Branch | clean-up runs | W is no longer listed, its branch is gone; creating a Worktree for "api" again succeeds |
| 2 (exception) | W, folder deleted by hand, branch has one commit not on its Base Branch | clean-up runs | W is still listed and its branch still exists |
| 3 (exception) | repository folder itself unreachable | clean-up runs | every Worktree of that repository is still listed |
| 4 (boundary) | W's folder exists | clean-up runs | W is kept (as today) |
| 5 (boundary) | clean-up interval zero, or master switch off | time passes | nothing is forgotten (as today) |

### Rule R4: cheap looks
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | W with an edited file and a new file | the changes are listed 20 times with nothing touched in between | all 20 answers are identical; the repository's stored data did not grow |
| 2 (boundary) | W listed once; file `a.txt` (already changed) edited again | list again | the new counts of `a.txt` show |
| 3 (boundary) | W listed once; a new commit made in W | list again | the commit's changes show in the right ranges |
| 4 (boundary) | W's saved change adds `b.txt`, listed once; the Base Branch gains the same change and W's branch takes in the Base Branch | list again | `b.txt` is no longer among the saved changes (counted from the new split-off point) |
| 5 (happy) | `a.txt` ticked as Viewed and not touched | the list is looked at repeatedly | `a.txt` stays Viewed |
| 6 (exception) | `a.txt` ticked as Viewed, then edited | list again | `a.txt` shows as changed since viewed (as today) |
| 7 (happy) | W with 1 000 changed files, nothing touched | open one file's change repeatedly | each answer equals today's answer |

## Out of Scope
- Changing how often the Review page asks, or anything it shows.
- Agent output kept across Daemon restarts; a size limit per ended Agent other than the existing one.
- Terminals (shells) working in a Worktree folder — only Agents block removal.
- Cleaning up branches left behind by clean-up runs before this change.
- Deleting the stored "Agent → Worktree" links; they are only checked before being used.

## Context / Background
From a verified codebase review of the long-running Daemon. Sibling features this builds on:
`2026-12-09-worktree-lifecycle` (create / remove / clean-up), `2026-12-09-merge-attach` (merge), `2026-12-09-agent-runtime`
(output replay), `2026-12-09-orchestrator-mcp` (spawning, shared Worktrees), `2026-12-09-review-page` and
`2026-12-09-diff-content` (change listing, Viewed Marks). Stages: clarify → prd → architecture → implement (code-first)
→ contract → review → pr-prep.

## Assumptions
Run autonomously while the owner is away; every open question was answered with the safest best-practice option:
- **A1 (R1)** Keep ended-Agent output for the 20 most recently ended Agents, Daemon-wide (not per project), fixed, not a
  setting. At the existing per-Agent limit this bounds the memory to a few tens of megabytes. Considered: a time limit
  (more moving parts), dropping all ended output (loses the common "look at what the Sub-agent printed" case).
- **A2 (R2)** "In use" blocks removal even when forced: force was meant to discard unsaved edits, not to pull the folder
  from under a live Agent. The Developer can stop the Agent first. Waiting Agents count, because they would start in a
  missing folder.
- **A3 (R2)** Merge-with-removal is refused up front (nothing merged) rather than merging and then refusing only the
  removal, so the answer is all-or-nothing.
- **A4 (R2)** Stale "Agent → Worktree" links are checked when a spawn uses them instead of being deleted when the Worktree
  goes, which needs no new cross-feature notification.
- **A5 (R3)** Clean-up deletes a branch only when it holds no work beyond its Base Branch; a branch with unmerged work is
  never deleted by background work, and its Worktree stays listed so the Developer decides. An unreachable repository is
  skipped, not forgotten.
- **A6 (R4)** The fix lives in the Daemon; the Review page keeps asking every second. "Nothing changed" is judged from the
  Worktree's current commit, its Base Branch, and the list of changed files with their sizes and modification times.
- **A7** Worktree, branch, commit, Base Branch, Daemon, Review page and Viewed are Cajex domain vocabulary (see UL-MAP).
