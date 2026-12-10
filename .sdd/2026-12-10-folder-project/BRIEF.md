# Folder Projects — Requirements Brief

## Goal

A Project is no longer tied to a repository. Any folder the Developer chooses can be a Project; the repositories
inside it — none, one or many, at any depth — are found by themselves. Every agent of a Project can work with every
other agent of that Project, whichever repository each one works in, so the Developer opens one Project and sees and
drives all of it in one place (for example a back end and a front end built together). Repository work — worktrees, branches,
Changes — happens per repository, wherever a repository is. Worktrees are kept together in one place the Developer can
choose, sorted by Project, then repository, then branch. A worktree is asked for by branch: a new branch is started, an
existing one is taken over. How work is merged, rebased or proposed for review stays the user's own choice, made
through their agents; Cajex does not take part in it.

## Requirements

**Projects**
- Any folder can be registered as a Project, whether or not it holds a repository.
- The folder the Developer picks is the Project's folder, even when it lies inside a repository; it is not widened to
  that repository's top folder.
- Two Projects' folders may not contain one another. Folders that only share the start of their name do not count.
- The repositories of a Project are found by themselves: the Project's folder itself, any repository below it at any
  depth, and one that appears after registration. A worktree is never taken for a repository of its own.

**Cutting a worktree for a new agent**
- By default the worktree is cut from the repository the spawning agent is working in; the spawning agent may instead
  name any place inside the Project.
- The request is refused when that place belongs to no repository, when it lies outside the Project, and in a Project
  with no repository at all. An agent can still work directly in the Project's folder.
- When the named place is a folder inside a repository, the worktree still holds the whole repository and the new agent
  starts in the matching folder inside it.
- The spawning agent asks for a branch:
  - a branch that does not exist is started from the base;
  - a branch that exists on this machine is taken over as it is;
  - a branch that exists only on the shared remote is taken over as a local branch following it;
  - a branch already in use somewhere else (the repository's own folder or another worktree) is refused, saying where;
  - with no branch named, Cajex makes up a new one under `cajex/`, as today.
- A branch name that is not a valid branch name, or one that would lead outside the place worktrees are kept, is refused.
- The base, when not named, is the spawning agent's branch; when the spawning agent is on no branch, the branch the
  target repository is on. A taken-over branch records a base too, so its Changes can be shown.

**Where worktrees are kept**
- Worktrees are kept together under the Cajex Home by default; the Developer may choose another place when starting
  Cajex.
- Inside it they are sorted as Project, then the repository's place inside the Project, then the branch.
- The user's repositories are not touched to hold worktrees.
- Worktrees made before the place was changed stay where they are and keep working.

**Clean-up**
- Worktree Clean-up deletes only branches Cajex started itself. A branch that was taken over is never deleted; only
  its worktree is let go.

**Working together**
- The agents of one Project may spawn, message and list one another whichever repository each works in.
- Nothing crosses from one Project to another, as today.

**What the Developer sees**
- Where there is no repository there are no worktrees and no Changes. Each repository's worktrees, branches and
  Changes are its own.
- The screens show which repository each agent, worktree and Terminal belongs to.

**Existing Projects**
- Projects registered before this change keep working unchanged.
- Worktrees made before this change, inside their repository, keep working, show their Changes and are cleaned up as
  before.
- Removing a Project never deletes its worktrees.

## Examples (Specification by Example)

Each example lists **only** the data that affects the behavior — nothing more. In the examples `~/workspace` holds two
repositories, `backend` and `frontend`, and is not a repository itself.

### Rule: any folder can be a Project
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 1 (happy) | `~/notes`, no repository inside | the Developer registers it | it is a Project; agents can work in it; it has no worktrees and no Changes |
| 2 (happy) | `~/workspace` | the Developer registers it | it is a Project; `backend` and `frontend` are its repositories |
| 3 (boundary) | `~/work/shop/src`, inside the repository `shop` | the Developer registers it | the Project's folder is `src`, not `shop` |
| 4 (boundary) | `~/work/shop`, a repository itself | the Developer registers it | it behaves as a Project does today |

### Rule: Projects' folders may not contain one another
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 5 (exception) | a Project at `~/workspace` | the Developer registers `~/workspace/backend` | refused: it lies inside an existing Project |
| 6 (exception) | a Project at `~/workspace/backend` | the Developer registers `~/workspace` | refused: it holds an existing Project |
| 7 (boundary) | a Project at `~/workspace` | the Developer registers `~/workspace-v2` | registered: a shared start of the name is not containment |

### Rule: a Project's repositories are found by themselves
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 8 (happy) | Project `~/workspace`; `services/api` is a repository two levels down | the Developer looks at the Project | `services/api` is one of its repositories |
| 9 (boundary) | a repository is created inside the Project after it was registered | it is next needed | it is one of the Project's repositories, without registering again |
| 10 (boundary) | the Developer chose to keep worktrees inside `~/workspace` | repositories are found | the worktrees there are not counted as repositories |

### Rule: a worktree is cut from the repository at the place asked for
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 11 (happy) | the lead works in `backend` | it cuts a worktree, naming no place | the worktree is of `backend` |
| 12 (happy) | the lead works in `backend` | it cuts a worktree, naming `frontend` | the worktree is of `frontend` |
| 13 (happy) | the lead works in `~/workspace`, in no repository | it cuts a worktree, naming `backend` | the worktree is of `backend`; the new agent works in it |
| 14 (boundary) | the lead works in `~/workspace` | it cuts a worktree, naming `backend/src` | the worktree holds all of `backend`; the new agent starts in its `src` |
| 15 (exception) | the lead works in `~/workspace` | it cuts a worktree, naming no place | refused: this place is not a repository; name one |
| 16 (exception) | Project `~/notes`, no repository | a lead cuts a worktree | refused; agents can only work in the Project's folder |
| 17 (exception) | Project `~/workspace` | a lead cuts a worktree, naming `~/elsewhere` | refused: outside the Project |

### Rule: a worktree is asked for by branch
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 18 (happy) | `feature/login` does not exist in `backend` | a worktree is cut on `feature/login` | the branch is started from the base and the worktree is on it |
| 19 (happy) | `feature/login` exists on this machine | a worktree is cut on `feature/login` | the branch is taken over as it is; nothing new is started |
| 20 (boundary) | `feature/login` exists only on the shared remote | a worktree is cut on `feature/login` | a local branch following the remote one is made and the worktree is on it |
| 21 (exception) | `feature/login` is in use in `backend`'s own folder or in another worktree | a worktree is cut on `feature/login` | refused, saying where the branch is in use |
| 22 (boundary) | `feature/login` is in use by another agent's worktree | the lead asks to share that agent's worktree instead | the new agent joins that worktree, as today |
| 23 (boundary) | — | a worktree is cut naming no branch | Cajex makes up a new branch under `cajex/`, as today |
| 24 (exception) | — | a worktree is cut on a name that is not a valid branch name, or one that would lead outside the worktree place | refused |
| 25 (boundary) | the lead works in `~/workspace`, on no branch; `backend` is on `develop` | a new branch is started in `backend`, naming no base | the branch starts from `develop` |
| 26 (happy) | the lead is on `develop` in `backend` | a new branch is started in `backend`, naming no base | the branch starts from `develop` |

### Rule: worktrees are kept together, sorted by Project, repository and branch
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 27 (happy) | Project `workspace`; the Developer chose no place | a worktree of `backend` is cut on `feature/login` | it is kept at `workspace/backend/feature/login` under the Cajex Home; nothing is added inside `backend` |
| 28 (boundary) | repository `services/api` of Project `workspace` | a worktree is cut on `fix-1` | it is kept at `workspace/services/api/fix-1` |
| 29 (happy) | the Developer starts Cajex choosing `~/worktrees` as the place | a worktree is cut | it is kept under `~/worktrees` |
| 30 (boundary) | worktrees were made before the place was changed | the Developer uses them | they stay where they are and keep working |

### Rule: Clean-up deletes only branches Cajex started
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 31 (happy) | a worktree's folder is gone; its branch was started by Cajex; its work is already on its base | Clean-up runs | the worktree is forgotten and its branch deleted, as today |
| 32 (exception) | a worktree's folder is gone; its branch was taken over; its work is already on its base | Clean-up runs | the worktree is forgotten; the branch is kept |

### Rule: the agents of one Project work together across repositories
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 33 (happy) | a back-end agent and a front-end agent of the same Project | the back-end agent messages the front-end agent | the message is delivered |
| 34 (exception) | the receiver is an agent of another Project | an agent messages it | it is unknown to the sender, as today |

### Rule: existing Projects keep working
| # | Given (only relevant data) | When | Then |
|---|---|---|---|
| 35 (boundary) | a Project and worktrees made before this change, kept inside their repository | the Developer opens the Project | the old worktrees work, show their Changes and are cleaned up as before; new worktrees go to the new place |
| 36 (boundary) | a Project with worktrees | the Developer removes the Project | its worktrees are not deleted |

## Out of Scope

- Merging, rebasing, resolving conflicts or proposing changes for review across repositories — the user decides these
  through their agents.
- One agent holding protected copies of several repositories at once.
- Moving worktrees made before this change to the new place.
- One branch in use in two places at once (repositories themselves forbid it).

## Open Decisions

Items the PRD author should resolve:
- How the Agents Page marks each agent's repository; how the Review Page and Terminals pick among the worktrees of
  several repositories.
- Which folders are skipped when repositories are found (for example installed dependencies), and how far the search
  may go before it stops.
- The form of the branch names Cajex makes up.
- How Cajex knows a branch was started by itself rather than taken over.
- How Clean-up goes through both the new place and the old places inside repositories.
- What Terminal places a Project offers when its folder is not a repository.

## Context / Background

- **Owner's intent:** a Project must not be tied to a repository. Cajex should behave as an IDE / agent
  development environment would and not shape itself around one way of working. The motivating case is a Developer
  whose work spans a back end and a front end, built together toward one goal, whose agents need to talk to each other.
  Two earlier ideas were dropped as too narrow: one agent holding a set of worktrees across repositories, and a Project
  made of a declared list of repositories.
- **Accepted costs** of keeping worktrees away from the repository: paths that point at a neighbouring repository by
  relative position no longer reach it from inside a worktree, and shared guidance placed in a folder above the
  repositories is not seen by agents working in worktrees. The Developer can choose where worktrees are kept to soften
  this. Where there is no repository there is no undo for an agent's edits, and the Project's folder bounds how far
  agents can reach each other.
- **Reference:** herdr keeps its worktrees together under a folder of its own (changeable), sorted by repository and
  branch, asks for a worktree by branch and takes over an existing branch, and leaves merging to the user. Those
  details came partly from a summary of a third-party article and should be checked against herdr itself if relied on.
- **Sizing:** Jev sized this as large (0.94). Chosen stages: clarify → prd → architecture → implement (code-first) →
  improve-codebase → contract. Per `CLAUDE.md` this is Tier 2 (cross-module, protocol change).
- **Vocabulary:** "Project", "Top Folder", "Agent Workspace", "Worktree", "Base Branch" and "Worktree Clean-up" in the
  language map change meaning with this feature; the PRD updates them.
