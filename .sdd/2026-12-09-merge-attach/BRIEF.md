# Merge & Attach — Requirements Brief

## Goal
Two ways for the Developer to take over from an agent's work.

**Merge:** when the work in a Worktree is finished, the Developer brings it back into the Worktree's Base Branch as one
tidy change. Cajex always tries the merge in a dry run first, so the Base Branch is only ever touched when the result is
certain. A clean result lands as a single new change on the Base Branch, described by a message the Developer gives (or a
default naming the Worktree Owner). If the two sides conflict, nothing changes at all and the Developer is told which
files conflict so they can resolve them by hand. A folder where the Base Branch is open is never left out of step
with its branch, and never has unsaved edits overwritten. Optionally the Worktree is removed after a successful merge.
Before merging, the Developer can see a summary of what the Worktree changed.

**Attach:** the Developer opens a running agent in their own terminal as if they were sitting in it: they see what the
agent showed recently, then its live screen; their keystrokes go to the agent; resizing their window resizes the agent's
terminal. A special key leaves the agent running and gives the terminal back. When the agent ends, attach ends with a
short note. Several people may be attached to the same agent at once. Whatever happens, the Developer's terminal is put
back the way it was.

## Requirements

### Merge
- A merge names one Worktree; optional: a message, and whether to remove the Worktree afterwards.
- The merge is always tried in a dry run first, without touching any branch, folder or file.
- Clean dry run → the Worktree's work lands on the Base Branch as **exactly one** new change on top of the Base Branch's
  latest change, with the Developer's message or, if none, the default message `Merge work of <owner> (<worktree branch>)`.
- Conflicting dry run → nothing changes anywhere; the answer lists every conflicting file.
- If the Base Branch is open in some folder (the repository folder itself or another Worktree):
  - that folder has unsaved edits to tracked files → refused, with a reason naming that folder; nothing changes;
  - otherwise that folder's files follow the branch, so they show the merged result afterwards.
- Files in a folder where the Base Branch is open that were never added to the repository are kept; if the merge would overwrite
  one of them, the merge is refused and nothing changes.
- The Worktree itself must have no unsaved edits (tracked or new files) — otherwise refused, because unsaved work would
  silently be left out of the merge.
- When the Worktree adds nothing that the Base Branch does not already have → refused, "nothing to merge"; nothing changes.
- A Base Branch that no longer exists → refused.
- After a successful merge, if removal was asked for, the Worktree, its branch and its record are removed. Without
  removal, the Worktree stays as it was.
- The answer of a successful merge names the new change on the Base Branch.
- A diff summary of a Worktree lists every file the Worktree's saved work changed compared with the point where it left
  the Base Branch, with lines added and removed per file.
- By hand: `cajex worktree merge <id> [--message <text>] [--remove]` and `cajex worktree diff <id>`.

### Attach
- `cajex attach <agent>` connects the Developer's terminal to the agent.
- First the agent's recent output is shown, then live output.
- Every keystroke is passed to the agent unchanged, including ctrl+c — except the detach key.
- On attach, and each time the Developer's window changes size, the agent's terminal is set to the Developer's window size.
- The detach key **ctrl+]** leaves the agent running and ends attach with a short note.
- When the agent ends, attach ends with a short note giving how the agent ended.
- Several Developers' terminals may be attached to one agent at once; each sees the same output and each may type.
- The Developer's terminal settings are restored on every way out: detach, agent end, lost Daemon, being told to quit.
- Attach is refused for an unknown agent, when the Daemon cannot be reached, and when the input is not a terminal.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: a clean merge lands as one change
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Worktree of owner `Coder 1`, two saved changes adding `a.txt` and `b.txt`; Base Branch `main` not checked out anywhere | merge with message `add a and b` | `main` has one new change on top of its previous latest, message `add a and b`, containing `a.txt` and `b.txt` |
| 2 (boundary) | same, no message | merge | the new change's message is `Merge work of Coder 1 (cajex/coder-1)` |
| 3 (happy) | `main` moved on after the Worktree was cut (new `c.txt`), no overlap | merge | `main` keeps `c.txt` and gains the Worktree's files |
| 4 (boundary) | Worktree adds nothing `main` does not already have | merge | refused: nothing to merge; `main` unchanged |
| 5 (exception) | Worktree has an unsaved edit or a new unsaved file | merge | refused: the Worktree has uncommitted changes; nothing changes |
| 6 (exception) | Base Branch `develop` was deleted | merge | refused: base branch not found |
| 7 (exception) | unknown Worktree | merge | refused: worktree not found |

### Rule: a conflict changes nothing
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `main` and the Worktree both changed line 1 of `shared.txt` differently | merge | answer: conflict, files `shared.txt`; `main` unchanged; the folder where `main` is open unchanged; Worktree unchanged |
| 2 (boundary) | two files conflict | merge | both files are listed |
| 3 (boundary) | conflict and removal asked | merge | Worktree is **not** removed |

### Rule: a checked-out Base Branch stays in step
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `main` is the current branch of the repository folder, which has no unsaved edits | clean merge | the repository folder shows the merged files and reports no unsaved edits |
| 2 (exception) | same, but `README` has an unsaved edit there | merge | refused, reason names the folder with uncommitted changes; `main` and the edit unchanged |
| 3 (boundary) | same, but only an untracked `notes.txt` that the Worktree does not touch | merge | merged; `notes.txt` kept |
| 4 (exception) | untracked `a.txt` in the repository folder and the Worktree adds `a.txt` | merge | refused; nothing changes; `notes`/`a.txt` kept |
| 5 (happy) | Base Branch `develop` is not checked out; the repository folder is on `main` with unsaved edits | merge into `develop` | merged; the repository folder and its edits untouched |

### Rule: remove after merge
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | clean merge, removal asked | merge | merged; the Worktree folder, its branch and its listing are gone |
| 2 (boundary) | clean merge, no removal | merge | merged; the Worktree is still listed and its folder still there |

### Rule: diff summary
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Worktree added `a.txt` (3 lines) and changed 1 line of `README` | diff | `a.txt` +3 −0, `README` +1 −1 |
| 2 (boundary) | Worktree changed nothing yet | diff | an empty summary |
| 3 (boundary) | `main` moved on (new `c.txt`) | diff | `c.txt` is **not** listed — only the Worktree's own work |
| 4 (exception) | unknown Worktree | diff | refused: worktree not found |

### Rule: attach shows and types
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | agent running a program that echoes what it is typed, which already showed `ready` | attach | the Developer sees `ready` |
| 2 (happy) | attached to the echoing agent | type `hello` + enter | `hello` appears |
| 3 (happy) | attached, window 100 × 30 | — | the agent sees 100 columns by 30 rows |
| 4 (happy) | attached | the window becomes 120 × 40 | the agent sees 120 columns by 40 rows |
| 5 (boundary) | attached to the echoing agent | press ctrl+c | passed to the agent (the program ends); attach then ends because the agent ended |

### Rule: leaving attach
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | attached | press ctrl+] | attach ends successfully with a note that the agent keeps running; the agent is still running; the terminal settings are restored |
| 2 (happy) | attached | the agent exits with code 3 | attach ends successfully with a note that the agent exited with code 3; terminal restored |
| 3 (boundary) | agent already exited after printing `bye` | attach | shows `bye`, then the note that the agent exited |
| 4 (exception) | attached | the Daemon goes away | attach ends unsuccessfully with a note that the connection was lost; terminal restored |
| 5 (exception) | attached | attach is told to quit | terminal restored; the agent keeps running |
| 6 (exception) | unknown agent | attach | refused: agent not found; ends unsuccessfully |
| 7 (exception) | no Daemon | attach | told the Daemon cannot be reached; ends unsuccessfully |
| 8 (exception) | input is not a terminal | attach | refused: needs a terminal; ends unsuccessfully |
| 9 (exception) | no agent named | attach | usage shown; ends unsuccessfully |

### Rule: several attached at once
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | two terminals attached to one echoing agent | one types `ping` + enter | both see `ping` |
| 2 (happy) | same | one detaches | the other still sees new output and can type |

## Out of Scope
- Resolving conflicts for the Developer (automatic or assisted); the hand-off is the list of conflicting files.
- Updating the Worktree onto its moved Base Branch (rebase / sync).
- Merging into a branch other than the Worktree's Base Branch; merging unsaved Worktree edits.
- Merge triggered by an agent's "result report" (orchestrator feature) and merge from the terminal UI (TUI feature).
- Choosing a different detach key; reconnecting automatically after a lost Daemon.
- Attaching from a terminal UI pane (TUI feature).

## Open Decisions
- Exact wording of the notes and refusal messages — PRD.
- How a merge answer tells a conflict apart from a refusal — PRD/ARCH (assumed: a conflict is an answer, not a refusal).

## Context / Background
F7 merge and F9 attach-cli of `docs/mvp-plan.md`, Wave 2, delivered together. Built on F2 worktree-lifecycle (Worktrees,
Base Branch, removal) and F3 agent-runtime (watching, keystrokes, resizing). Runs in parallel with F5 orchestrator and
F8 terminal UI. Stages: clarify → prd → architecture → implement (code-first) → contract → review. Autonomous run; no
questions were put to the owner.

## Assumptions
Decisions taken without the owner, for review:
1. **One change, linear history:** the squash lands on the Base Branch's latest change (one parent); the Worktree's own
   changes are not kept as separate history on the Base Branch.
2. **Default message:** `Merge work of <owner> (<worktree branch>)`.
3. **Author of the merged change** is the repository's configured identity.
4. **Unsaved edits in a folder where the Base Branch is open:** only tracked files block; never-added files are kept and only block
   when the merge would overwrite them.
5. **Unsaved edits in the Worktree** (tracked or new) block the merge, the same rule Worktree removal already uses.
6. **A conflict is a normal answer** listing files (the command line ends unsuccessfully and prints them); a refusal is an error.
7. **After a merge without removal** the Worktree stays; merging it again reports nothing to merge.
8. **Diff summary** shows only saved work, compared with the point where the Worktree left its Base Branch.
9. **Attach sets the agent's size to the attaching window** on attach and on every resize; with several attached, the
   last change wins.
10. **Detach key ctrl+]** is fixed. Leaving attach (any way) never stops the agent.
11. **Attach exit status:** success on detach and on agent end; failure on lost Daemon, refusal, usage error.
12. **Attaching to an already exited agent** shows its kept output then the exit note (same as watching).
