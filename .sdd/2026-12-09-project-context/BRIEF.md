# Project Context — Requirements Brief

## Goal
Let the developer tell Cajex which repositories on their machine it should work on. A repository the developer
registers becomes a **Project**: Cajex remembers it, under a short display name, until the developer removes it. The
developer can open a Project to give it its own isolated **Project Context** — the space where, in later features, that
project's agents, worktrees and messages will live — and close it again. Nothing in one Project's context is visible
from another. The developer can do all of this by hand from the command line, so the feature can be tried before the
terminal UI exists.

## Requirements
- Register a Project from a folder on the machine. The folder must belong to a repository;
  any folder inside the repository is accepted and Cajex remembers the repository's top folder, not the folder given.
- A repository can be registered only once. Registering it again (from any folder inside it, or through another
  route to the same place on disk) is refused.
- Each Project has a display name. By default it is the name of the repository's top folder; the developer may choose
  another. Display names are unique, so the developer can refer to a Project by name.
- Each Project also gets an identifier chosen by Cajex that never changes.
- The developer can list all Projects (with name, top folder and whether it is open) and look one up by identifier.
- The developer can refer to a Project by its identifier or by its display name.
- Open a Project: Cajex creates that Project's context. Opening an already open Project changes nothing and succeeds.
  A Project whose repository has disappeared from disk (or is no longer a repository) cannot be opened.
- Close a Project: Cajex drops that Project's context. Closing a Project that is not open changes nothing and succeeds.
- Remove (unregister) a Project: Cajex forgets it. Only allowed while the Project is closed. Removing never touches
  the repository on disk.
- Registered Projects survive a Daemon restart. Every Project is closed after a restart.
- Command-line: add a Project from a folder (optionally with a name), list Projects, and open / close / remove a
  Project by identifier or name. The commands talk to the running Daemon on the same home folder the Daemon uses.

## Examples (Specification by Example)
Each example lists **only** the data that affects the behavior — nothing more.

### Rule: registering needs a repository
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | repository with top folder `/w/shop` | register `/w/shop` | Project `shop` with top folder `/w/shop`, closed |
| 2 (boundary) | repository with top folder `/w/shop` | register `/w/shop/src/api` | Project `shop` with top folder `/w/shop` |
| 3 (exception) | `/w/notes` is a plain folder, not a repository | register `/w/notes` | refused: not a repository |
| 4 (exception) | `/w/missing` does not exist | register `/w/missing` | refused: not a repository |
| 5 (exception) | — | register with no folder given | refused: folder is required |

### Rule: a repository is registered once
| # | Given | When | Then |
|---|---|---|---|
| 1 (exception) | `/w/shop` already registered | register `/w/shop/src` | refused: already registered |
| 2 (boundary) | `/w/shop` registered; `/links/shop` leads to the same place on disk | register `/links/shop` | refused: already registered |

### Rule: display names
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | repository `/w/shop` | register with name `storefront` | Project named `storefront` |
| 2 (exception) | Project named `shop` exists; another repository `/x/shop` | register `/x/shop` with no name | refused: name already taken (choose another) |
| 3 (happy) | Project named `shop` exists; another repository `/x/shop` | register `/x/shop` with name `shop-x` | Project `shop-x` registered |
| 4 (exception) | — | register with a name made only of spaces | refused: name must not be blank |

### Rule: finding Projects
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Projects `shop` (open) and `blog` (closed) | list | both shown, each with name, top folder and open/closed |
| 2 (boundary) | no Projects | list | empty list, success |
| 3 (happy) | Project `shop` | look up by its identifier | `shop` shown |
| 4 (exception) | — | look up an unknown identifier | refused: not found |
| 5 (happy) | Project `shop` | open `shop` by name | `shop` is open |

### Rule: open and close
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `shop` closed | open `shop` | `shop` open; it has its own context |
| 2 (boundary) | `shop` open | open `shop` again | succeeds; still open; same context |
| 3 (happy) | `shop` open | close `shop` | `shop` closed |
| 4 (boundary) | `shop` closed | close `shop` | succeeds; still closed |
| 5 (exception) | — | open `ghost` (unknown) | refused: not found |
| 6 (exception) | `shop` registered, then its folder deleted | open `shop` | refused: repository is missing; stays closed |
| 7 (happy) | `shop` and `blog` both open | close `shop` | `blog` still open |

### Rule: removing
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `shop` closed | remove `shop` | `shop` no longer listed; repository untouched on disk |
| 2 (exception) | `shop` open | remove `shop` | refused: close it first; `shop` still listed and open |
| 3 (exception) | — | remove `ghost` | refused: not found |
| 4 (boundary) | `shop` removed | register `/w/shop` again | succeeds (a new identifier) |

### Rule: restart
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | `shop` registered and open | Daemon restarts | `shop` still listed, closed |

### Rule: command line
| # | Given | When | Then |
|---|---|---|---|
| 1 (happy) | Daemon running, repository `/w/shop` | `project add /w/shop` | prints the new Project; success |
| 2 (happy) | developer is inside `/w/shop/src` | `project add .` | Project `shop` with top folder `/w/shop` |
| 3 (happy) | `shop` registered | `project list` | `shop` shown with its open/closed state |
| 4 (exception) | `shop` open | `project remove shop` | message says to close it first; ends unsuccessfully |
| 5 (exception) | no Daemon running | `project list` | message says the Daemon cannot be reached; ends unsuccessfully |
| 6 (exception) | — | `project` with no or an unknown action | shown the project command list; ends unsuccessfully |

## Out of Scope
- What lives inside a Project Context (agents, worktrees, messages) — later features fill it.
- Renaming a Project or changing its top folder after registration.
- Freezing a Project (kill switch, later feature).
- Watching the repository for changes; any write to the repository.
- Closing a Project automatically when its repository disappears while it is open.

## Note on vocabulary
Folder locations (`/w/shop`), "repository", "Daemon" and "command line" are this product's own business vocabulary:
its users are developers and these are the things they handle (see `.sdd/UL-MAP.md`). They are kept on purpose.

## Open Decisions
- Exact wording of messages and command-line output layout.
- How the identifier looks (only that it is stable and unique).

## Context / Background
F1 of `docs/mvp-plan.md`, Wave 1 (parallel with worktree-lifecycle and agent-runtime; no dependency on them).
Jev sized this as large (0.83). Stages: clarify → prd → architecture → implement (code-first) → improve-codebase →
contract → review. Run autonomously; no questions were put to the owner.

## Assumptions
Decisions taken without the owner, for review:
1. **Any folder inside a repository registers that repository** (its top folder); a folder given relative on the command line
   is taken from where the developer stands.
2. **"Same repository" means the same place on disk** after following shortcuts (links), so a repository reached by two
   routes is still registered once.
3. **Display names are unique** (exact match), so names can be used in commands. A clash with the default name is
   refused rather than auto-suffixed; the developer picks another name.
4. **Identifier first, then name** when the developer refers to a Project.
5. **Open and close are both idempotent** (repeating them succeeds and changes nothing).
6. **Opening checks the repository is still there**; registration does not re-check later.
7. **Remove is refused while open** rather than closing automatically, so an open context is never dropped by surprise.
8. **List is ordered by display name.**
9. **Command-line commands reach the Daemon on the same home folder** as the Daemon (start-up choice > environment >
   default) and do not start a Daemon themselves.
