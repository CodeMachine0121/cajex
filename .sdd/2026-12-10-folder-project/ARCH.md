# Folder Projects — Architecture Design

**Status:** Confirmed (owner said "go", 2026-12-10)
**Source PRD:** `.sdd/2026-12-10-folder-project/PRD.md`
**Tech context:** Go 1.27 · Package-by-Feature (`internal/<feature>/`) · Connect-RPC over UDS + MCP agent tools ·
GORM + SQLite (Code First) · git CLI behind Proxies · Bubble Tea TUI as a Daemon client

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a Project becomes any folder; its repositories are discovered, every Developer and agent
  entry point that needs "which repository is this place in" asks one component, and a worktree is cut **at a place,
  on a branch**, kept under the Worktree Home, remembering its Project, its Repository Place and whether Cajex started
  its branch.
- **Guiding principle:** two owners, nobody else does path arithmetic.
  - **`project` owns "where"** — `ProjectUseCase.Repositories` and `ProjectUseCase.Locate` are the only code that maps
    a folder to a Project Repository and a Repository Place (links resolved, Project bounds checked, Worktree Home
    excluded).
  - **`worktree` owns "how a worktree is laid out"** — `WorktreeHomeDomain` alone computes a checkout path;
    `BranchPlanDomain` alone decides start / take over / track / refuse; `WorktreeDomain.OwnsBranch()` alone decides
    whether a branch may be deleted.
  - orchestrator, shell, change and the TUI consume DTOs (`ProjectPlaceDto`, `WorktreeDto.ProjectID /
    RepositoryPlace`) and stop comparing `RootPath` with `RepositoryPath`.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/project` | **Modify** | Register any existing folder (links resolved); refuse containment; Open checks only that the folder exists; add `Repositories`, `Locate`, `ContainingProject`. `RootPath` now means Project Folder (column and proto field kept: no data migration). |
| `internal/worktree` | **Modify** | `Create` takes Project, Repository Place, branch; checkout under the Worktree Home; branch start / take-over / track; record `ProjectID`, `RepositoryPlace`, `BranchOrigin`; `ListByProject`; delete only a branch Cajex started (remove, merge-with-remove, rollback, Clean-up forget); legacy back-fill; Clean-up visits discovered repositories. Exclude-list writing goes (nothing is created inside repositories any more). |
| `internal/orchestrator` | **Modify** | `cajex_spawn_agent` gains `place` and `branch` (new worktree only); base default refined; team list carries `repository`; project-folder and shared-worktree lookups use `ListByProject`. |
| `internal/shell` | **Modify** | Terminal Place gains "a Project Repository's folder"; worktree lookups by Project. |
| `internal/change` | **Modify** | A worktree belongs to a Project by `ProjectID`, not by `RepositoryPath == RootPath`. |
| `internal/job` | **Modify** | Back-fill runs once at Daemon start before the scheduler; Clean-up unchanged in shape. |
| `internal/daemon` | **Modify** | `HomeDomain` resolves the Worktree Home: `--worktree-home` > `CAJEX_WORKTREE_HOME` > `<Cajex Home>/worktrees`. |
| `internal/infrastructure/git` | **Modify** | Repository search (walk), branch-name check, remote-tracking lookup, three `worktree add` modes, folder resolution. |
| `internal/infrastructure/sqlite` | **Modify** | New columns via `AutoMigrate`; `ListByProject`, `UpdateProject`; shell `RepositoryPlace`. |
| `proto/cajex/{project,worktree,orchestrator,shell}` | **Modify** | Additive fields and one RPC (below); no field renumbered. |
| `cmd/cajex` | **Modify** | Flags `--worktree-home`; `cajex project repos`; `cajex worktree create --branch`; back-fill call in the composition root. |
| `tui/` | **Modify** | Tile title shows the repository; Worktree Picker and Terminal place chooser grouped by repository; repositories refreshed on a slow cadence; "this agent works in no repository" notice. |
| `internal/authorization`, Caller Guard, Agent Token | **Not touched** | Reach is by agent links and Cut Worktrees, never by path; the Project still comes from the token. `ListProjectRepositories` is a Developer Action by default. |
| Messages, Guardrails, Spawn Queue, Kill Switch | **Not touched** | The collaboration boundary stays the Project. |
| Merge rules, Viewed Marks, Agent start (`--dir`) | **Not touched** | Merge only inherits the branch-deletion rule through `removeLocked`. |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies (PRD scenario) |
| :--- | :--- | :--- | :--- | :--- |
| `project.ProjectFolderDomain` | Domain Model (`project/folder_domain.go`) | Relation of two resolved folders by path segments: `Same`, `Inside`, `Holds`, `Apart` (so `~/workspace-v2` is `Apart` from `~/workspace`) | — | US-02 all |
| `project.RepositorySearchVo` | VO | The search rules handed to the proxy: start folder, skipped names (hidden = leading `.`, plus `node_modules`, `bower_components`, `vendor`, `venv`, `__pycache__`, `target`, `Pods`), excluded folder (Worktree Home), stop inside a found repository, do not follow links | — | US-03 |
| `ProjectUseCase.Repositories(ctx, ref)` | UseCase method | Project Repositories as `[]ProjectRepositoryDto{Place, Folder}`, ordered by Place. Project Folder inside (or at) a repository → exactly one, Place `.`; otherwise the search below it | `IRepositoryProxy.TopLevel`, `IRepositoryProxy.FindRepositories` | US-01, US-03, US-09, US-10 |
| `ProjectUseCase.Locate(ctx, LocatePlaceDto)` | UseCase method | A place (absolute, or relative to the Project Folder; empty = `From`) → `ProjectPlaceDto{ProjectID, ProjectName, RepositoryFolder, RepositoryPlace, SubFolder}`; refuses outside the Project (after links), inside the Worktree Home, in no repository, Project with no repository | `IRepositoryProxy.ResolveFolder`, `TopLevel` | US-04 |
| `ProjectUseCase.ContainingProject(ctx, folder)` | UseCase method | The Project whose folder is or holds the folder (for `cajex worktree create <folder>` and the TUI) | `IProjectRepository.List` | US-04 (Developer) |
| `worktree.WorktreeHomeDomain` | Domain Model (`worktree/home_domain.go`) | `CheckoutPath(projectName, repositoryPlace, branch)` = `<home>/<project>/<place>/<branch>` (place `.` collapses); refuses a result that leaves the home (`ErrBranchNameInvalid`) | — | US-05, US-06, US-10 |
| `worktree.BranchPlanDomain` | Domain Model (`worktree/branch_plan_domain.go`) | From `BranchStateVo{LocalExists, RemoteRef, InUseAt}` decide `Start`, `TakeOver`, `Track(remoteRef)` or refuse `ErrBranchInUse` (detail `<branch> is in use in <folder>`) | — | US-05 |
| `worktree.BranchOrigin` | VO (`started`, `taken_over`; `""` = legacy = started) | Which branches Cajex may delete | — | US-07, US-10 |
| `WorktreeUseCase.AdoptLegacy(ctx)` | UseCase method | Idempotent back-fill: a record with no `ProjectID` gets the Project whose folder equals its `RepositoryPath` (the old invariant) and Place `.` | `IProjectLister` | US-10 |
| `ProjectService.ListProjectRepositories` | RPC | Repositories of one Project for the TUI and `cajex project repos` | `ProjectUseCase.Repositories` | US-03, US-09 |

> Every new method does one business action; no caller sequences Locate → Create → Add itself except the
> orchestrator's spawn, which already owns that sequence.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `project.ProjectUseCase.Register` | `TopLevel(path)` → repository top; unique root | `ResolveFolder(path)` (absolute, exists, is a folder, links resolved) → `ErrFolderMissing` "folder does not exist"; compare with every Project via `ProjectFolderDomain`: `Same` → `ErrProjectAlreadyRegistered` "folder already registered", `Inside` → `ErrFolderInsideProject` "folder lies inside the Project <name>", `Holds` → `ErrFolderHoldsProject` "folder holds the Project <name>". Name rule unchanged. |
| `project.ProjectUseCase.Open` | refuses unless `TopLevel(root) == root` | refuses only when the folder is gone: `ErrProjectFolderMissing` "the Project's folder is missing" (replaces `ErrRepositoryMissing`). |
| `project.ProjectDto` / `withBranch` | branch of the root | unchanged; empty when the folder is in no repository. |
| `project.IRepositoryProxy` | `TopLevel`, `CurrentBranch` | + `ResolveFolder(ctx, path) (string, error)`, `FindRepositories(ctx, RepositorySearchVo) ([]string, error)`. |
| `worktree.Worktree` entity | id, repository, owner, branch, base, checkout | + `ProjectID` (index), `RepositoryPlace`, `BranchOrigin`. |
| `worktree.CreateWorktreeDto` | repository, owner, base | → `{ProjectID, ProjectName, RepositoryPath, RepositoryPlace, OwnerName, Branch, BaseBranch}`. |
| `worktree.WorktreeUseCase.Create` | cut `cajex/<owner>` at `<repo>/.worktrees/<id>` | Validate branch (`IsValidBranchName`), else generate `cajex/<owner slug>` (refused if it exists, as today); base: given (must exist) else `CurrentBranch(repo)`; build `BranchStateVo` → `BranchPlanDomain`; path from `WorktreeHomeDomain` (refuse `ErrWorktreeFolderExists` when the folder exists); `AddWorktree` in the chosen mode; record origin. Rollback deletes the branch only when started. No exclude-list write. |
| `worktree.WorktreeDomain` | branch from owner slug | constructed from a resolved branch + origin; + `ProjectID()`, `RepositoryPlace()`, `OwnsBranch()` (origin ≠ `taken_over`). |
| `WorktreeUseCase.removeLocked` (Remove, merge `--remove`, Clean-up forget) | deletes folder, branch, record | `DeleteBranch` only when `OwnsBranch()`. |
| `WorktreeUseCase.List` / new `ListByProject(ctx, projectID)` | by repository path | `ListByProject` for orchestrator, shell, change, TUI; `List(repositoryPath)` kept for the CLI. |
| `WorktreeUseCase.CollectGarbage` | repositories = records + project roots | the repositories that hold recorded worktrees only (with nothing left to reclaim, visiting a Project's other repositories would only walk folders). The step that reclaimed unowned `cajex/` branches is **removed** (review N1, owner decision 2026-12-10): `removeLocked` deletes a Started Branch before its record and keeps the record when that fails, so the next round retries; the step only caught leftovers of versions before #23/#27 and could delete a Taken-over Branch under `cajex/`. |
| `worktree.IWorktreeProxy` | git touches | + `IsValidBranchName`, `RemoteBranch(ctx, repo, branch) (ref string, found bool, err)` (unique remote ref, `refs/remotes/*/<branch>`); `AddWorktreeDto` gains `Mode` (`start` from base / `checkout` existing / `track` remote ref). `ReadExcludeList` / `WriteExcludeList` and `ExcludeListDomain` are removed. |
| `worktree.IWorktreeRepository` | CRUD | + `ListByProject`, `UpdateProject(id, projectID, place)`. |
| `worktree.IProjectLister` | `List` | + `ContainingProject(ctx, folder)` (CLI create); Clean-up no longer needs `Repositories`. |
| `worktree` delivery `CreateWorktree` | repository path + owner | `repository_path` is now any place: `ContainingProject` → `Locate` → `Create`; refuses `ErrNotInProject` "folder is not inside a Project". `ListWorktrees` accepts `project` (preferred) or `repository_path`. |
| `orchestrator.SpawnPlanDomain` | name, role, task, workspace, base, share, model | + `place`, `branch`; both only with `new_worktree` (`ErrPlaceUnexpected`, `ErrBranchUnexpected`), like `base_branch`. |
| `orchestrator.OrchestratorUseCase.SpawnAgent` | `Create(project.RootPath, callerBranch)` | `Locate({ProjectID, Place, From: caller.WorkingDirectory})` → base default = caller's linked branch **only when the caller's worktree is of the same repository**, else empty (target's current branch) → `Create` → working directory = checkout + `SubFolder`. Project-folder workspace unchanged (`RootPath`). Shared-worktree lookup by `ListByProject`. |
| `orchestrator.IProjectReader` | `Get` | + `Locate`. |
| `orchestrator.IWorktreeProvisioner` | `List(repositoryPath)` | → `ListByProject(projectID)`. |
| `orchestrator.TeamAgentDto` / `ListAgents` | agent + worktree link | + `Repository`: the linked worktree's `RepositoryPlace`, else `Locate(working directory)`'s place, else empty. |
| `shell.ShellPlaceVo` / `Shell` entity / `OpenShellDto` | project folder or worktree | + `RepositoryPlace` (a Project Repository's own folder). Name: `main` (project folder), the Repository Place (repository folder), the Worktree Owner (worktree). Lookups via `ListByProject` / `Repositories`. |
| `change.ChangeUseCase.resolve` | `found.RepositoryPath != owner.RootPath` | `found.ProjectID != owner.ProjectID`. |
| `daemon.HomeDomain` | socket, lock, store, key, agents, snapshots | + `WorktreeHome()` with the option > environment > default rule; created owner-only when it is the default. |
| `cmd/cajex/daemon.go` | composition root | inject Worktree Home into `ProjectUseCase` and `WorktreeUseCase`; call `AdoptLegacy` before `JobScheduler.Start`. |
| `tui/window` | `TileTitle`, snapshot by `RepositoryPath` | snapshot lists worktrees by Project and holds `Repositories`; `TileTitleVo.Repository`; repositories refreshed on Project switch and every 30 s. |
| `tui/review` Worktree Picker, `tui/terminals/place_chooser.go` | flat lists | grouped by Repository Place; chooser rows: Project Folder, each repository folder, each repository's worktrees. |

### Proto (additive)

- `project.v1`: `rpc ListProjectRepositories(ListProjectRepositoriesRequest{string project}) returns
  (ListProjectRepositoriesResponse{repeated ProjectRepository repositories})`; `ProjectRepository{string place; string
  folder}`. `Project.root_path` comment: "the Project Folder".
- `worktree.v1.Worktree`: + `project_id = 7`, `repository_place = 8`, `branch_origin = 9`.
  `CreateWorktreeRequest`: + `branch = 4`. `ListWorktreesRequest`: + `project = 2`.
- `orchestrator.v1.SpawnAgentRequest`: + `place = 8`, `branch = 9`. `TeamAgent`: + `repository`. MCP tool schema of
  `cajex_spawn_agent` gains `place` and `branch` with descriptions.
- `shell.v1`: `Shell` + `repository_place`; `OpenShellRequest` + `repository_place` (exclusive with `worktree_id`).

### Refusal texts (the PRD's quoted meanings)

| PRD text | Error | Connect code |
| :--- | :--- | :--- |
| folder does not exist | `project.ErrFolderMissing` | invalid_argument |
| lies inside the Project workspace | `project.ErrFolderInsideProject` + detail name | already_exists |
| holds the Project backend | `project.ErrFolderHoldsProject` + detail name | already_exists |
| already registered | `project.ErrProjectAlreadyRegistered` ("folder already registered") | already_exists |
| the Project's folder is missing | `project.ErrProjectFolderMissing` | failed_precondition |
| this place is not in a repository; name one | `project.ErrPlaceNotInRepository` | failed_precondition |
| this Project has no repository | `project.ErrProjectHasNoRepository` | failed_precondition |
| outside the Project | `project.ErrPlaceOutsideProject` ("place is outside the Project") | invalid_argument |
| (place inside a worktree) | `project.ErrPlaceInWorktreeHome` ("place is inside a worktree; name the repository") | invalid_argument |
| feature/login is in use in … | `worktree.ErrBranchInUse` + detail `<branch> is in use in <folder>` | failed_precondition |
| not a valid branch name | `worktree.ErrBranchNameInvalid` | invalid_argument |
| (folder already there) | `worktree.ErrWorktreeFolderExists` | already_exists |
| (CLI outside any Project) | `worktree.ErrNotInProject` ("folder is not inside a Project") | failed_precondition |
| this agent works in no repository | TUI notice (`tui/window`) | — |

---

## 5. Component Relationships

```mermaid
flowchart TD
    MCP[cajex_spawn_agent] --> Orch[OrchestratorUseCase.SpawnAgent]
    CLI[cajex worktree create] --> WtDel[worktree delivery]
    Orch -->|Locate| Proj[ProjectUseCase]
    WtDel -->|ContainingProject, Locate| Proj
    Orch -->|Create, ListByProject| Wt[WorktreeUseCase]
    WtDel --> Wt
    Proj --> Folder[ProjectFolderDomain]
    Proj --> Search[RepositorySearchVo]
    Proj --> RP[(IRepositoryProxy: ResolveFolder / TopLevel / FindRepositories)]
    Wt --> Home[WorktreeHomeDomain]
    Wt --> Plan[BranchPlanDomain]
    Wt --> WP[(IWorktreeProxy: IsValidBranchName / RemoteBranch / AddWorktree mode)]
    Wt --> WR[(IWorktreeRepository: ProjectID, RepositoryPlace, BranchOrigin)]
    Shell[ShellUseCase] -->|Repositories| Proj
    Shell -->|ListByProject| Wt
    Change[ChangeUseCase] -->|ProjectID match| Wt
    GC[WorktreeGarbageCollectionJob] --> Wt
    TUI[tui/window] -->|ListProjectRepositories, ListWorktrees project| Proj
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** isolation where there is no repository (copy-on-write copy of a plain folder,
  `IFileCloneProxy` in `docs/tech-stack.md`), or a second version-control system.
- **Where it lands:** `ProjectUseCase.Locate` returns a *place in a Project*, not "a git root". Add a place kind to
  `ProjectPlaceDto` and a provisioner chosen by the orchestrator per kind; `project`, `shell` and the TUI keep working
  from the DTO.
- **How to add it:** implement a new provisioner behind a consumer interface in `orchestrator/repository.go`, add an
  `AgentWorkspace` value, register it in `cmd/cajex/daemon.go`. Do not branch on paths in the orchestrator.
- **Second likely request:** per-Project Worktree Home or another folder naming. Only `WorktreeHomeDomain` changes;
  records keep their checkout path so old worktrees are untouched.
- **Third:** configurable skipped folders. `RepositorySearchVo` is built in one place (`ProjectUseCase`); make its
  names a setting there.
- **Patterns applied & why:** Domain Models for the three decisions that will grow (folder relation, branch plan,
  home layout); consumer-side small interfaces (`Locate` via `IProjectReader`) so `worktree` and `orchestrator` never
  import `project` internals.
- **Do not hardcode:** the Worktree Home (setting), the skipped names (one VO), `cajex/` (constant in `worktree`).
- **Known debt / deferred:** repository search runs on demand with no cache (target ≤ 1 s for 10,000 searched
  folders); revisit with a per-Project memo in `ProjectUseCase` if the TUI's 30 s refresh or Clean-up shows up in
  profiles. A Project rename is out of scope; the home path uses the name at cut time and records keep the path.

---

## 7. Traceability

Public entry points for acceptance tests: `ProjectService` (`RegisterProject`, `OpenProject`, `UnregisterProject`,
`ListProjectRepositories`), `WorktreeService` (`CreateWorktree`, `ListWorktrees`, `RemoveWorktree`),
`OrchestratorService` / MCP (`SpawnAgent`, `ListAgents`, `SendMessage`, `ReadInbox`), `ShellService.OpenShell`,
`ChangeService.ListChanges`, and the Daemon started with `--worktree-home` and a short `--worktree-gc-interval`.
US-09's screen scenarios are verified by `tui/window` and `tui/review` / `tui/terminals` unit tests over the
snapshot; their data (repository per agent and worktree, repositories list) is also covered through the RPCs.

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| A folder with no repository becomes a Project | `ProjectUseCase.Register` (`ResolveFolder`) + `Repositories` (empty) |
| A folder holding several repositories becomes one Project | `Register` + `Repositories` (`FindRepositories`) |
| A folder inside a repository is kept as chosen | `Register` (no `TopLevel` widening) |
| A repository's top folder is registered as before | `Register` + `Repositories` (Place `.`) |
| A folder that does not exist cannot be registered | `ResolveFolder` → `ErrFolderMissing` |
| A folder inside an existing Project is refused | `ProjectFolderDomain` `Inside` → `ErrFolderInsideProject` |
| A folder holding an existing Project is refused | `ProjectFolderDomain` `Holds` → `ErrFolderHoldsProject` |
| The same folder cannot be registered twice | `ProjectFolderDomain` `Same` → `ErrProjectAlreadyRegistered` |
| Folders sharing the start of their name do not contain one another | `ProjectFolderDomain` segment comparison (`Apart`) |
| A repository deep inside the folder is found | `Repositories` + `FindRepositories` walk |
| A repository created after registration is found | `Repositories` searches on every call (no cache) |
| Worktrees are never taken for repositories | `RepositorySearchVo` excluded Worktree Home |
| Hidden folders and installed-dependency folders are not searched | `RepositorySearchVo` skipped names |
| No search goes inside a repository already found | `FindRepositories` stops at a repository |
| The repository holding a Project's folder belongs to the Project | `Repositories` (`TopLevel` of the folder → Place `.`) |
| With no place named, the worktree is of the lead's own repository | `SpawnAgent` (`From` = caller working directory) + `Locate` |
| The lead names another repository of the Project | `Locate` (relative to Project Folder) + `WorktreeUseCase.Create` |
| A lead in no repository names a repository | `Locate` + `Create` |
| Naming a folder inside a repository starts the agent in that folder | `Locate` `SubFolder` + `SpawnAgent` working directory |
| A lead in no Project Repository must name one | `Locate` → `ErrPlaceNotInRepository`; nothing cut |
| A Project with no repository has no worktrees | `Locate` → `ErrProjectHasNoRepository` |
| An agent in a Project with no repository can still work in its folder | `SpawnAgent` `project_folder` (unchanged) |
| A place outside the Project is refused | `Locate` + `ProjectFolderDomain` → `ErrPlaceOutsideProject` |
| A place that leads outside the Project through a link is refused | `Locate` (`ResolveFolder` before the bounds check) |
| The Developer cuts a worktree at a place the same way | worktree delivery `CreateWorktree` (`ContainingProject` → `Locate` → `Create`, `branch`) |
| A branch that does not exist is started from the base | `BranchPlanDomain` `Start` + `AddWorktree` mode `start`; origin `started` |
| A branch that exists on this machine is taken over as it is | `BranchPlanDomain` `TakeOver` + mode `checkout`; origin `taken_over` |
| A branch only on the shared remote becomes a local branch following it | `IWorktreeProxy.RemoteBranch` + `BranchPlanDomain` `Track` + mode `track` |
| A branch in use in the repository's own folder is refused | `CheckoutOfBranch` → `BranchPlanDomain` → `ErrBranchInUse` |
| A branch in use in another worktree is refused | same, detail = that worktree's folder |
| Joining the worktree that already has the branch | `SpawnAgent` `shared_worktree` (unchanged; lookup `ListByProject`) |
| With no branch named, Cajex makes up a new branch | `Create` generated `cajex/<owner slug>`; origin `started` |
| A branch name that is not valid is refused | `IsValidBranchName` → `ErrBranchNameInvalid` |
| A branch name that would lead outside the Worktree Home is refused | `WorktreeHomeDomain` → `ErrBranchNameInvalid` |
| A lead on no branch starts from the branch the repository is on | `SpawnAgent` base default (empty) → `Create` `CurrentBranch(repo)` |
| A named base wins | `Create` given base (must exist) |
| A taken-over branch shows its Changes against its base | record `BaseBranch` for taken-over + `ChangeUseCase` (Split-off Point) |
| By default worktrees are kept under the Cajex Home | `HomeDomain.WorktreeHome` default + `WorktreeHomeDomain`; no exclude write |
| A repository deeper in the Project keeps its place in the path | `WorktreeHomeDomain` (`<project>/<place>/<branch>`) |
| The Developer chooses the Worktree Home | `--worktree-home` → `HomeDomain` → `WorktreeHomeDomain` |
| Worktrees made before the Worktree Home changed stay where they are | stored `CheckoutPath` used by `ListByProject`, `ChangeUseCase`, `ShellUseCase` |
| Clean-up deletes a started branch whose work is on its base | `CollectGarbage` forget + `removeLocked` (`OwnsBranch`) |
| Clean-up keeps a taken-over branch | `removeLocked` skips `DeleteBranch` for `taken_over` |
| Removing a worktree on a taken-over branch keeps the branch | `Remove` → `removeLocked` (`OwnsBranch` false) |
| Removing a worktree on a started branch deletes the branch as before | `Remove` → `removeLocked` (`OwnsBranch` true) |
| A message reaches an agent working in another repository | `SendMessage` (unchanged Project scope) |
| The team list shows every agent of the Project with its repository | `ListAgents` + `TeamAgentDto.Repository` (link place / `Locate`) |
| Agents of another Project stay unknown | `SendMessage` (unchanged) |
| An Agent Tile names its Project Repository | `WindowDomain.TileTitle` `Repository` from `WorktreeDto.RepositoryPlace` |
| An agent in no repository shows no repository | `TileTitle` (no worktree, folder in no repository → empty) |
| The Worktree Picker groups worktrees by repository | Worktree Picker grouped by `RepositoryPlace` |
| A Terminal can be opened in the Project Folder, a Project Repository's folder or a worktree | place chooser rows + `ShellUseCase.Open` (`RepositoryPlace`) |
| A Project with no repository offers only its folder | place chooser with empty `Repositories` |
| Review is not offered where there is no repository | `tui` `d` on a tile without worktree → notice |
| An existing Project keeps its folder and name | unchanged `Project` record (`RootPath` = Project Folder) + `Open` |
| An existing worktree inside its repository keeps working | `AdoptLegacy` back-fill + stored `CheckoutPath` |
| Clean-up still handles worktrees kept inside repositories | `CollectGarbage` (records' repositories) + legacy origin = started |
| New worktrees of an existing Project go to the Worktree Home | `Create` + `WorktreeHomeDomain` (Place `.` → `<home>/shop/fix-2`) |
| Removing a Project leaves its worktrees | `Unregister` (no worktree removal; unchanged) |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - Legacy branch origin is inferred (`""` = started). True for every record the old code wrote (it refused existing
    branches); records made after this change always store an explicit origin.
  - ~~A taken-over `cajex/` branch may be reclaimed~~ — rejected (review N1): Clean-up no longer reclaims unowned
    branches at all, so a Taken-over Branch is never deleted. Cost: `cajex/` branches left behind by versions before
    #23/#27 stay until the Developer deletes them.
  - Worktrees outside the repository break relative paths to neighbouring repositories and hide guidance placed above
    the repositories (accepted in the BRIEF).
  - The Developer can no longer cut a worktree in a repository that belongs to no Project (the home path needs a
    Project).
  - A worktree's `git worktree add` with a branch name containing `/` creates nested folders; `WorktreeHomeDomain`
    checks the cleaned result stays inside the home.
- **Open decisions (for implementation):**
  - Exact skipped-name list may grow; keep it in `RepositorySearchVo` only.
  - Whether `ListProjectRepositories` results are memoised — not in this change unless a test shows the 1 s target is
    missed.
  - UL-MAP: promote the `Archeology` rows added by the PRD to `Confirmed`, retire **Top Folder**, **Private Ignore
    List** and the old **Register a project** row.
