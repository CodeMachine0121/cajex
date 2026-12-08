# Worktree Lifecycle — Requirements Brief

## Goal
Give every future agent a private, conflict-free working copy of a repository. The Daemon can create a Worktree inside
a repository for a named owner (later: an agent), each on its own new branch started from a Base Branch, list the
Worktrees it made in a repository, and remove one when the owner is done — refusing to throw away unsaved edits unless
told to. Worktree folders never show up as noise in the repository's own change list. A periodic clean-up forgets
Worktrees whose folder has disappeared behind Cajex's back. A developer can try all of this by hand from the command line.
Linking Worktrees to registered Projects and to Agents comes later; here a repository is named by its folder.

## Requirements
- Create a Worktree for an owner name in a repository given by its folder:
  - the Worktree gets a short unique identifier, and its folder is `.worktrees/<identifier>` inside the repository;
  - it is on a new branch `cajex/<owner name in slug form>` (lower-case letters and digits, everything else becomes a
    single dash, no leading or trailing dash);
  - the branch starts from the Base Branch: the one the developer names, otherwise the repository's current branch;
  - the answer includes the identifier, the folder, the branch and the Base Branch.
- On every create, the repository's private ignore list contains the line `.worktrees/` exactly once — added if
  missing, never duplicated, other lines left untouched — so the repository's own change list stays clean.
- Creating a Worktree on a small repository finishes in under one second.
- List the Worktrees Cajex created in a repository, oldest first, each with identifier, owner name, branch, Base Branch and folder.
- Remove a Worktree by its identifier: its folder, its branch and the record are all gone afterwards.
  - Refused when the Worktree has unsaved edits (changed or new files not yet committed), unless the removal is forced.
  - If the folder was already deleted by hand, removal still succeeds and cleans up the branch and the record.
- Every Worktree is remembered by the Daemon across restarts.
- Clean-up runs periodically in the background: it forgets every Worktree whose folder has disappeared and tells the
  repository to forget its stale Worktree bookkeeping. How often it runs is a start-up setting; zero turns it off.
  A master switch turns off all background work.
- The command line offers: create (repository, owner name, optional Base Branch), list (repository), remove (identifier,
  optional force). It talks to the running Daemon and says clearly when no Daemon is reachable.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: creating a Worktree
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | repository on branch `main` | create for owner `Coder 1`, no Base Branch | new Worktree in `.worktrees/<id>` on branch `cajex/coder-1`, started from `main`, Base Branch `main` |
| 2 (happy) | repository with branch `develop` | create for owner `api`, Base Branch `develop` | branch `cajex/api` starts at the tip of `develop`; Base Branch `develop` |
| 3 (boundary) | — | create for owner `  --Fix__Login!!  ` | branch `cajex/fix-login` |
| 4 (exception) | — | create for owner `!!!` (nothing left after slugging) | refused: the owner name is not usable |
| 5 (exception) | — | create for owner `` (empty) | refused: the owner name is not usable |
| 6 (exception) | folder is not a repository | create | refused: not a repository |
| 7 (exception) | repository has no branch `nope` | create with Base Branch `nope` | refused: Base Branch not found |
| 8 (exception) | repository is on no branch (detached) | create with no Base Branch | refused: a Base Branch must be named |
| 9 (exception) | branch `cajex/api` already exists | create for owner `api` | refused: already exists; nothing is created |
| 10 (boundary) | two creates in the same repository | both done | two different identifiers and folders |

### Rule: the Worktree folder stays out of the repository's change list
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | private ignore list has no `.worktrees/` line | create | the line is added; the repository's change list shows nothing new |
| 2 (boundary) | private ignore list already has `.worktrees/` | create again | still exactly one such line |
| 3 (boundary) | private ignore list has other lines `*.log` | create | `*.log` kept, `.worktrees/` added once |
| 4 (boundary) | private ignore list does not exist | create | it is created holding `.worktrees/` |

### Rule: listing
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | repository with Worktrees for `a` then `b` | list | `a`, `b` in that order with their details |
| 2 (boundary) | repository with no Worktrees | list | empty list |
| 3 (boundary) | Worktrees in repositories R1 and R2 | list R1 | only R1's Worktrees |

### Rule: removing
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | clean Worktree | remove | folder, branch and record gone; no longer listed |
| 2 (exception) | Worktree with a changed tracked file | remove, not forced | refused: unsaved edits; everything kept |
| 3 (exception) | Worktree with a new untracked file | remove, not forced | refused: unsaved edits |
| 4 (happy) | Worktree with unsaved edits | remove, forced | removed, edits discarded |
| 5 (boundary) | folder was deleted by hand | remove | succeeds; branch and record gone |
| 6 (exception) | unknown identifier | remove | refused: Worktree not found |

### Rule: background clean-up
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Worktree whose folder was deleted by hand; clean-up every short interval | an interval passes | Worktree no longer listed; repository no longer lists it among its worktrees |
| 2 (boundary) | Worktree whose folder still exists | an interval passes | still listed |
| 3 (boundary) | interval set to zero | Daemon runs a while with a deleted folder | Worktree still listed (clean-up off) |
| 4 (boundary) | master switch off, interval short | Daemon runs a while with a deleted folder | Worktree still listed |

### Rule: remembered across restarts
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Worktree created, Daemon keeps records on disk | Daemon restarts | Worktree still listed |
| 2 (boundary) | Worktree created by a throwaway Daemon that keeps records only in memory | Daemon restarts | Worktree no longer listed (its folder stays until removed by hand) |

### Rule: command line
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Daemon running | developer runs create with repository and owner name | sees identifier, folder and branch; ends successfully |
| 2 (happy) | Daemon running, one Worktree | developer runs list | sees that Worktree |
| 3 (happy) | Daemon running | developer runs remove with the identifier | told it is removed; ends successfully |
| 4 (exception) | Worktree with unsaved edits | developer runs remove without force | sees the refusal reason; ends unsuccessfully |
| 5 (exception) | no Daemon running | developer runs list | told no Daemon is reachable; ends unsuccessfully |
| 6 (exception) | — | developer runs create with the owner name missing | shown the usage; ends unsuccessfully |

## Out of Scope
- Linking Worktrees to registered Projects or Agents (later feature); Base Branch defaulting to a parent agent's branch.
- Merging a Worktree back, rebasing, checkpoint commits.
- Fast copy of dependency folders into new Worktrees (cache).
- Locking an agent's working directory to its Worktree.
- Removing a Worktree's branch during background clean-up (only the record and the repository's bookkeeping are cleaned).

## Open Decisions
Items the PRD author should resolve:
- Exact form of the identifier, the clean-up default interval and the names of the start-up settings.
- Exact wording of command-line output.

## Context / Background
- Feature F2 of Wave 1; runs in parallel with project-context and agent-runtime and must not depend on them.
- Jev sizes this as large (1.00). Stages: clarify → prd → architecture → implement (code-first) → improve-codebase → contract → review.
- No clarification round was held: the owner is away (autonomous run). Decisions below were taken by main-agent.

## Assumptions
- A folder inside a repository but not its top folder is treated as that repository's top folder (the record keeps the top folder).
- Removing a Worktree also deletes its branch even if the branch holds commits not merged anywhere: removal means
  "discard this owner's work". Only uncommitted edits are protected (by refusal without force).
- Owner names are not unique by themselves: the uniqueness that matters is the branch; a second create for the same
  owner name in the same repository is refused while the first one's branch exists.
- The Base Branch must be an existing local branch; other starting points are not accepted.
- Background clean-up keeps the orphan branch so committed work is never lost silently.
- Background clean-up is a single step, not a multi-step pipeline, so no per-run record is kept.
- A Worktree record whose repository folder vanished entirely is also forgotten by the clean-up.
- Concurrent creates/removes in the same repository are handled one at a time.
- The automatic language review flagged "technical language" on every rule; kept as is on purpose: Worktree, branch,
  repository, Base Branch and the `.worktrees/` folder are the product's own vocabulary (see the language map) for
  a developer-facing tool, not implementation detail.
