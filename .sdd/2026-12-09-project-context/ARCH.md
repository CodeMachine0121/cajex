# Project Context — Architecture Design

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Confirmed (autonomous run)
**Source PRD:** `.sdd/2026-12-09-project-context/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + SQLite · conventions of
`.sdd/2026-12-09-skeleton/ARCH.md` §6 (binding)

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** add a `project` feature that persists registered repositories (unique top-level path, unique
  display name), keeps an in-memory `ProjectContext` per open project, exposes it as `ProjectService` on the daemon,
  and adds `cajex project …` CLI sub-commands that call that service.
- **Guiding principle:** **one owner of "is this project open?"** — `ProjectContextRegistry` is the only holder of
  open contexts. Later features (agents, worktrees, MCP) ask it through a consumer-defined interface instead of
  re-deriving state, so adding things *inside* a context is add-only.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/project/v1/project.proto` + `gen/cajex/project/v1/...` | **Add** | `ProjectService` contract (regenerate with `go generate ./...`) |
| `internal/project/` | **Add** | entity, domain, dto, repository interfaces + mocks, registry, usecase, delivery |
| `internal/infrastructure/sqlite/project_repository.go` | **Add** | `ProjectRepository` (GORM), AutoMigrates `project.Project` in its constructor |
| `internal/infrastructure/git/repository_proxy.go` | **Add** | `RepositoryProxy`: resolves a folder to its repository top level via the `git` CLI |
| `internal/infrastructure/uds/client.go` | **Add** | `NewHTTPClient(socketPath)` — h2c-capable client dialing the UDS (anticipated by F0 ARCH §8) |
| `cmd/cajex/daemon.go` `registerFeatures` | **Modify** | one statement wiring `project.Register` |
| `cmd/cajex/main.go` | **Modify** | dispatch `project`; add `project` to the usage text |
| `cmd/cajex/project.go` | **Add** | `runProject`: the `cajex project add|list|open|close|remove` client |
| `test/acceptance/project_test.go` | **Add** (ac-agent) | one subtest per PRD scenario |
| `internal/health`, `internal/daemon`, `rpcerror`, `domainerror`, `uds/listener.go` | **Not touched** | reused as-is |
| worktree / agent packages | **Not touched** | F2/F3 run in parallel; no import of them |

---

## 3. New Classes / Modules

### 3.1 Contract — `proto/cajex/project/v1/project.proto` (`package cajex.project.v1;`)

```proto
syntax = "proto3";
package cajex.project.v1;

import "google/protobuf/timestamp.proto";

service ProjectService {
  rpc RegisterProject(RegisterProjectRequest) returns (RegisterProjectResponse);
  rpc ListProjects(ListProjectsRequest) returns (ListProjectsResponse);
  rpc GetProject(GetProjectRequest) returns (GetProjectResponse);
  rpc OpenProject(OpenProjectRequest) returns (OpenProjectResponse);
  rpc CloseProject(CloseProjectRequest) returns (CloseProjectResponse);
  rpc UnregisterProject(UnregisterProjectRequest) returns (UnregisterProjectResponse);
}

message Project {
  string project_id = 1;                       // UUID v4, never changes
  string name = 2;                             // display name, unique
  string root_path = 3;                        // repository top level, symlinks resolved, unique
  bool open = 4;
  google.protobuf.Timestamp opened_at = 5;     // set only while open
}

message RegisterProjectRequest {
  string path = 1;                             // absolute; any folder inside the repository
  optional string name = 2;                    // absent → folder name of root_path; present but blank → refused
}
message RegisterProjectResponse { Project project = 1; }
message ListProjectsRequest {}
message ListProjectsResponse { repeated Project projects = 1; } // ordered by name
message GetProjectRequest { string project = 1; }               // project_id or name
message GetProjectResponse { Project project = 1; }
message OpenProjectRequest { string project = 1; }
message OpenProjectResponse { Project project = 1; }
message CloseProjectRequest { string project = 1; }
message CloseProjectResponse { Project project = 1; }
message UnregisterProjectRequest { string project = 1; }
message UnregisterProjectResponse {}
```

Every RPC that takes `project` accepts an identifier **or** a name (identifier tried first).

### 3.2 `internal/project/`

| Name (file) | Kind | Responsibility | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `Project` (`entity.go`) | Entity | GORM row: `ProjectID string` (primary key), `Name string` (`uniqueIndex`, not null), `RootPath string` (`uniqueIndex`, not null), `CreatedAt time.Time`. `ToDomain()` | — | US-01/02/06 |
| `ProjectDomain` (`domain.go`) | Domain model | `NewProjectDomain(projectID, rootPath string, chosenName *string) (ProjectDomain, error)`: default name = `filepath.Base(rootPath)`; chosen name trimmed, blank → `ErrProjectNameBlank`. `ToEntity()`, `ToDto(context *ProjectContextDomain)` | — | US-01/02 |
| `ProjectContextDomain` (`domain.go`) | Domain model | value of one open context: `ProjectID`, `OpenedAt time.Time`. Empty today; later features add fields here | — | US-04 |
| sentinels (`domain.go`) | `domainerror` | see §3.4 | — | all refusals |
| `RegisterProjectDto`, `ProjectDto` (`dto.go`) | DTO | `RegisterProjectDto{Path string; Name *string}`; `ProjectDto{ProjectID, Name, RootPath string; IsOpen bool; OpenedAt time.Time}` | — | — |
| `IProjectRepository` (`repository.go`) | Interface | `Create(ctx, Project) error`; `FindByID / FindByName / FindByRootPath(ctx, string) (*Project, error)` → `ErrProjectNotFound` when absent; `List(ctx) ([]Project, error)` ordered by name; `Delete(ctx, projectID) error` | — | persistence |
| `IRepositoryProxy` (`repository.go`) | Interface | `TopLevel(ctx, path string) (string, error)` → the repository's top-level folder with symlinks resolved; `ErrNotARepository` when the path is missing or not inside a work tree | — | US-01/02, open check |
| `MockProjectRepository`, `MockRepositoryProxy` (`repository_mock.go`) | testify mocks | — | — | unit tests |
| `ProjectContextRegistry` (`registry.go`) | Stateful in-memory component (mutex + `map[projectID]ProjectContextDomain`) | `Open(projectID, now) ProjectContextDomain` (returns existing if present — idempotent), `Close(projectID)`, `Get(projectID) (ProjectContextDomain, bool)`. Created once in `Register`. The only place open state lives | — | US-04/05/06 |
| `ProjectUseCase` (`usecase.go`) | UseCase | `Register`, `List`, `Get`, `Open`, `Close`, `Unregister`. Holds a `sync.Mutex` serialising every mutating call, so uniqueness pre-checks and "remove only when closed" cannot race. Reference resolution (id → name) is one private helper shared by 4 methods | repository, proxy, registry | all |
| `Handler`, `Deps`, `Register` (`delivery.go`) | Delivery | proto ↔ DTO; `Deps{ProjectRepository IProjectRepository; RepositoryProxy IRepositoryProxy}` | usecase | — |

`ProjectContextRegistry` is stateful by design (it *is* the open state); it is not injected into other components,
only owned by the UseCase created in `Register`.

### 3.3 UseCase behaviour

- **Register(dto):** blank `Path` → `ErrFolderRequired`; relative `Path` → `ErrFolderNotAbsolute`;
  `proxy.TopLevel(path)` (error passes through); `FindByRootPath` hit → `ErrProjectAlreadyRegistered`;
  `NewProjectDomain(uuid.NewString(), root, dto.Name)`; `FindByName` hit → `ErrProjectNameTaken`; `Create`;
  return `ToDto(nil)`.
- **List:** `repo.List` → each `ToDomain().ToDto(registry.Get(id))`.
- **Get / Open / Close / Unregister(reference):** blank reference → `ErrProjectNotFound`; resolve `FindByID`, on
  `ErrProjectNotFound` `FindByName`.
  - **Open:** if already in registry → return it unchanged; else `proxy.TopLevel(root)` must succeed and equal
    `root`, otherwise `ErrRepositoryMissing`; `registry.Open(id, time.Now())`.
  - **Close:** `registry.Close(id)` (no-op when closed); return closed DTO.
  - **Unregister:** open → `ErrProjectOpen`; else `repo.Delete`. Never touches the repository on disk.

### 3.4 Sentinels (`domain.go`; message = Connect message)

| Var | Kind | Message |
| :--- | :--- | :--- |
| `ErrFolderRequired` | InvalidArgument | `folder is required` |
| `ErrFolderNotAbsolute` | InvalidArgument | `folder must be an absolute path` |
| `ErrNotARepository` | InvalidArgument | `folder is not a repository` |
| `ErrProjectNameBlank` | InvalidArgument | `project name must not be blank` |
| `ErrProjectAlreadyRegistered` | AlreadyExists | `repository already registered` |
| `ErrProjectNameTaken` | AlreadyExists | `project name already taken` |
| `ErrProjectNotFound` | NotFound | `project not found` |
| `ErrRepositoryMissing` | FailedPrecondition | `repository is missing` |
| `ErrProjectOpen` | FailedPrecondition | `project is open: close the project first` |

`ErrNotARepository` is declared in `internal/project/domain.go`; `git.RepositoryProxy` returns it (infrastructure →
feature is the allowed direction).

### 3.5 Infrastructure

- **`git.RepositoryProxy`** (`internal/infrastructure/git/repository_proxy.go`): `NewRepositoryProxy()`;
  `TopLevel` runs `exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--show-toplevel")`; non-zero exit or a
  missing folder → `project.ErrNotARepository`; `git` not installed → plain error (internal). Output trimmed, then
  `filepath.EvalSymlinks` + `filepath.Clean`. File name keeps clear of F2's worktree proxy in the same folder.
- **`sqlite.ProjectRepository`** (`internal/infrastructure/sqlite/project_repository.go`):
  `NewProjectRepository(db *gorm.DB) (*ProjectRepository, error)` AutoMigrates `&project.Project{}`.
  `gorm.ErrRecordNotFound` → `project.ErrProjectNotFound`. `List` orders by `name`. Typed GORM API only.
- **`uds.NewHTTPClient(socketPath) *http.Client`** (`internal/infrastructure/uds/client.go`): `http.Transport` with
  `DialContext` to the unix socket and `Protocols` allowing unencrypted HTTP/2 (same as the harness dialer).

### 3.6 CLI — `cmd/cajex/project.go`

`run` dispatches `project` → `runProject(args, stdout, stderr) int`.

```
usage: cajex project <action> [--home <dir>]

actions:
  add <folder> [--name <name>]   register the repository containing <folder>
  list                           list projects
  open <project>                 open a project (identifier or name)
  close <project>                close a project
  remove <project>               unregister a closed project
```

- Flags may appear before or after the positional argument (`add /w/shop --name x`): parse with a `flag.FlagSet`
  repeatedly, collecting non-flag arguments. `--home` on every action; home = `daemon.NewHomeDomain(--home,
  $CAJEX_HOME, userHome)`; socket = `home.SocketPath()`.
- `add`: `filepath.Abs(folder)` before sending (relative paths resolve from the caller's working directory).
- Output (stdout): `add` → `registered <name> <id> <root>`; `list` → one line per project
  `<id>\t<name>\t<open|closed>\t<root>` (nothing for an empty list); `open|close|remove` → `opened|closed|removed <name>`
  (`removed <reference>` for remove).
- Errors: Connect `unavailable` (or dial failure) → `cajex project: cannot reach the cajex daemon at <socket>`, exit 1;
  any other Connect error → `cajex project: <message>`, exit 1. Missing / unknown action, wrong argument count or bad
  flag → usage on stderr, exit 2; an unknown action is named first (`cajex project: unknown action "<name>"`, an empty line).
- `main.go` usage gains `  project   manage registered projects`.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `registerFeatures` (`cmd/cajex/daemon.go`) | wires health | build `sqlite.NewProjectRepository(store)` (propagate error) and `git.NewRepositoryProxy()`, call `project.Register(mux, project.Deps{...})` — kept to the feature's own lines so F2/F3 rebases only add lines |
| `run` (`cmd/cajex/main.go`) | dispatches daemon/version/stubs | add `case "project"` and the usage line |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cmd/cajex project.go] -->|ProjectServiceClient over uds.NewHTTPClient| H
    H[project.Handler] --> UC[ProjectUseCase]
    UC --> REG[ProjectContextRegistry in memory]
    UC --> IR[[IProjectRepository]]
    UC --> IP[[IRepositoryProxy]]
    SR[sqlite.ProjectRepository] -.implements.-> IR
    GP[git.RepositoryProxy] -.implements.-> IP
    MAIN[registerFeatures] --> SR & GP & H
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** agents / worktrees / MCP need "is project X open, and give me its context"; the
  TUI needs project change events; freeze (F6) needs per-project state.
- **Where it lands:** `ProjectContextDomain` gets fields; `ProjectContextRegistry` gets methods. Other features
  declare their own consumer interface (e.g. `IProjectContextReader{ Get(projectID) (…, bool) }`) and the composition
  root hands them the registry. When that happens, `Register` starts returning the registry (or the registry is
  built in `registerFeatures` and passed in `Deps`) — a one-line change.
- **How to add it:** add-only on `ProjectContextDomain` / registry; no change to persistence.
- **Patterns:** consumer-defined interfaces, composition root, single owner of mutable state.
- **Do not hardcode:** the `git` invocation outside `RepositoryProxy`; socket path outside `HomeDomain`.
- **Known debt / deferred:** no rename, no events/streaming, CLI has no `get`/`show` (RPC exists), no daemon
  auto-start from the CLI, UseCase mutex serialises all mutations (fine for one user; revisit if contention appears).

### Notes for ac-agent (black-box)

- Entry points: `projectv1connect.NewProjectServiceClient` via `NewClient(d, …)`; CLI via `RunCLI` with env
  `CAJEX_HOME=<d.Home>` (or `exec.Command(BinaryPath, …)` with `Dir` set for the relative-path scenario).
- Expected `root_path` = `filepath.EvalSymlinks(repoDir)` (macOS temp dirs live behind `/var → /private/var`).
- Refusals: assert the Connect code from §3.4 and that the message contains the PRD's quoted text.
- Restart scenario: `WithFileDatabase()` + `WithHome(sameHome)` for the second daemon.

---

## 7. Traceability

| PRD Scenario | Fulfilled by | Verified by (AC) |
| :--- | :--- | :--- |
| Registering a repository's top folder creates a closed Project named after it | `ProjectUseCase.Register`, `NewProjectDomain`, `RepositoryProxy` | RPC: name `shop`-like folder name, root, non-empty id, `open=false` |
| Registering a folder inside a repository registers the repository's top folder | `RepositoryProxy.TopLevel` | RPC: path `<repo>/src/api` → root = repo |
| A plain folder cannot be registered | `RepositoryProxy` → `ErrNotARepository` | RPC: `invalid_argument`, "is not a repository"; list empty |
| A folder that does not exist cannot be registered | `RepositoryProxy` | RPC: `invalid_argument`, "is not a repository" |
| A folder is required to register | `Register` → `ErrFolderRequired` | RPC: `invalid_argument`, "folder is required" |
| A repository already registered is refused from a folder inside it | `FindByRootPath` → `ErrProjectAlreadyRegistered` | RPC: `already_exists`; list length 1 |
| A repository reached through a link is still the same repository | `RepositoryProxy` (EvalSymlinks) | RPC: symlink path → `already_exists` |
| The Developer can choose the display name | `NewProjectDomain(chosenName)` | RPC: name `storefront` |
| A default name that is already taken is refused | `FindByName` → `ErrProjectNameTaken` | RPC: `already_exists`, "name already taken" |
| A different name resolves a name clash | `Register` | RPC: name `shop-x` |
| A blank name is refused | `NewProjectDomain` → `ErrProjectNameBlank` | RPC: `invalid_argument`, "name must not be blank" |
| Listing shows every Project with its open state, ordered by name | `List`, `repo.List` order, registry | RPC: order blog, shop; open flags |
| Listing with no Projects is empty | `List` | RPC: zero projects |
| A Project can be looked up by its identifier | `Get` | RPC `GetProject(id)` |
| Looking up an unknown identifier is refused | resolve → `ErrProjectNotFound` | RPC: `not_found`, "project not found" |
| A Project can be referred to by its name | resolve (id, then name) | RPC `OpenProject("shop")` |
| Opening a closed Project gives it a Project Context | `Open`, `ProjectContextRegistry.Open` | RPC: `open=true`, `opened_at` set |
| Opening an open Project again changes nothing | registry idempotent `Open` | RPC: same `opened_at` |
| Closing an open Project drops its Project Context | `Close` | RPC: `open=false` |
| Closing a closed Project changes nothing | `Close` no-op | RPC: success, `open=false` |
| Opening an unknown Project is refused | resolve → `ErrProjectNotFound` | RPC: `not_found` |
| A Project whose repository is gone cannot be opened | `Open` → `ErrRepositoryMissing` | RPC: delete repo dir → `failed_precondition`, "repository is missing"; still closed |
| Closing one Project leaves other Projects open | registry keyed by project id | RPC: other stays open |
| Removing a closed Project forgets it and leaves the repository alone | `Unregister`, `repo.Delete` | RPC: not listed; repo dir + `git rev-list --count HEAD` unchanged |
| An open Project cannot be removed | `Unregister` → `ErrProjectOpen` | RPC: `failed_precondition`, "close the project first"; still listed & open |
| Removing an unknown Project is refused | resolve → `ErrProjectNotFound` | RPC: `not_found` |
| A removed repository can be registered again | `Delete` frees unique keys; new UUID | RPC: new id ≠ old |
| After a restart every Project is still registered and closed | SQLite persistence; in-memory registry | `WithFileDatabase`, stop/start on same home, `ListProjects` |
| The command line adds a Project | `runProject add` | `RunCLI project add <repo>`: exit 0, stdout has name, id, root |
| The command line adds a Project with a chosen name | `runProject add --name` | stdout has `storefront` |
| The command line takes a relative folder from where the Developer stands | `filepath.Abs` in CLI | run in `<repo>/src`, `project add .` → root = repo |
| The command line lists Projects with their open state | `runProject list` | stdout line with name, root, `open` |
| The command line opens, closes and removes a Project by name or identifier | `runProject open/close/remove` | each exit 0; state via RPC or `list` |
| The command line reports a refusal and ends unsuccessfully | CLI error path | exit 1, stderr "close the project first" |
| The command line says when the Daemon cannot be reached | CLI unavailable path | `CAJEX_HOME=<empty temp>`: exit 1, stderr "cannot reach the cajex daemon" |
| An unknown project action shows the project command list | CLI usage | exit ≠ 0, stderr names add/list/open/close/remove |
| No project action shows the project command list | CLI usage | as above |

---

## 8. Risks & Open Decisions

- **Parallel rebase conflicts** in `cmd/cajex/daemon.go`, `main.go` usage/switch, `internal/infrastructure/git/`
  and possibly `uds/client.go` (F3 may also need a client): keep every side; if two UDS clients appear, keep one.
- **`git` must be installed** on the daemon's machine (already a product prerequisite).
- **Relative-path rejection on the RPC** (`ErrFolderNotAbsolute`) is not in the PRD: the daemon's working directory
  is meaningless to a client, so only the CLI resolves relative paths.
