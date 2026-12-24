# Worktree Lifecycle — Architecture Design

> **Superseded in part (2026-12-10, Folder Projects — `.sdd/2026-12-10-folder-project/`):** a Project is any folder
> (kept as chosen, no repository needed; no Project Folder holds another); its repositories are found by themselves;
> worktrees are cut at a place on a branch (started, taken over or followed from the remote) and kept under the
> Worktree Home, not in `<repository>/.worktrees/` (nothing is written to `.git/info/exclude` any more); only branches
> Cajex started are deleted. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: a worktree is cut for one agent but may be shared, or skipped (`project_folder`) — PR #17; a deleted Base Branch falls back up the lineage — PR #18; a worktree an agent works in cannot be removed even forced, and clean-up deletes a vanished worktree's branch when its work is already on the Base Branch (otherwise keeps it) — PR #23 (`.sdd/2026-12-09-daemon-lifecycle/`); worktree actions are Developer-only — PR #21, except merge / remove / diff / review of the worktrees cut for the caller's own Agent Subtree — PR #25. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-worktree-lifecycle/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · GORM + SQLite · git CLI. Binding conventions:
`.sdd/2026-12-09-skeleton/ARCH.md` §6 (proto layout, `Register(mux, Deps)`, persistence, domain errors, harness).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** a `worktree` feature that creates / lists / removes git worktrees for an owner inside a repository
  given by path, persists them in SQLite, exposes them over `WorktreeService` and `cajex worktree ...`, and runs a
  periodic garbage-collection job — with every git and filesystem touch behind one `IWorktreeProxy`.
- **Guiding principle:** **all git knowledge lives in one proxy; all rules live in `WorktreeDomain` / `ExcludeListDomain`;
  the UseCase only sequences.** F5 (spawn) and F7 (merge) will call `WorktreeUseCase` (via a consumer-side interface)
  and extend `IWorktreeProxy` — they never shell out to git themselves.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/worktree/v1/worktree.proto` + `gen/cajex/worktree/v1/...` | **Add** | `WorktreeService` contract (regenerate with `go generate ./...`) |
| `internal/worktree/` | **Add** | entity, domain, dto, repository (interfaces), mocks, usecase, delivery |
| `internal/infrastructure/git/worktree_proxy.go` | **Add** | `WorktreeProxy`: git CLI + `info/exclude` file access |
| `internal/infrastructure/sqlite/worktree_repository.go` | **Add** | `WorktreeRepository`; constructor AutoMigrates `worktree.Worktree` |
| `internal/infrastructure/uds/client.go` | **Add** | `NewHTTPClient(socketPath)` — h2c client for CLI clients (planned in F0 ARCH §8) |
| `internal/job/` | **Add** | `IBackgroundJob`, `JobScheduler`, `BackgroundJobSettingsDomain`, `WorktreeGarbageCollectionJob` (per `background-jobs.md`) |
| `cmd/cajex/daemon.go` | **Modify** | two flags, job settings, `registerFeatures` returns jobs, start/wait scheduler |
| `cmd/cajex/main.go` | **Modify** | `worktree` sub-command in dispatch + usage |
| `cmd/cajex/worktree.go` | **Add** | `runWorktree`: create / list / remove CLI client |
| `test/acceptance/worktree_test.go` | **Add** (ac-agent) | PRD scenarios, black-box |
| `internal/project`, `internal/agent` | **Not touched** | F1/F3 run in parallel; no import of them. Repository is a path here; linking comes in F5 |
| Run-tracking table | **Not added** | GC is a single step, not a multi-step pipeline (`background-jobs.md` run tracking applies to pipelines) |

---

## 3. New Classes / Modules

### 3.1 Contract — `proto/cajex/worktree/v1/worktree.proto`

```proto
syntax = "proto3";
package cajex.worktree.v1;

service WorktreeService {
  rpc CreateWorktree(CreateWorktreeRequest) returns (CreateWorktreeResponse);
  rpc ListWorktrees(ListWorktreesRequest) returns (ListWorktreesResponse);
  rpc RemoveWorktree(RemoveWorktreeRequest) returns (RemoveWorktreeResponse);
}
message Worktree {
  string worktree_id = 1;
  string repository_path = 2;   // repository top folder as git reports it (symlinks resolved)
  string owner_name = 3;
  string branch = 4;            // "cajex/<slug>"
  string base_branch = 5;
  string checkout_path = 6;     // "<repository_path>/.worktrees/<worktree_id>"
}
message CreateWorktreeRequest { string repository_path = 1; string owner_name = 2; string base_branch = 3; }
message CreateWorktreeResponse { Worktree worktree = 1; }
message ListWorktreesRequest { string repository_path = 1; }
message ListWorktreesResponse { repeated Worktree worktrees = 1; }
message RemoveWorktreeRequest { string worktree_id = 1; bool force = 2; }
message RemoveWorktreeResponse {}
```

### 3.2 `internal/worktree/` (package `worktree`)

| File / Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `entity.go` `Worktree` | Entity | GORM fields: `ID string` (pk, `wt-xxxxxxxx`), `RepositoryPath` (index), `OwnerName`, `Branch`, `BaseBranch`, `CheckoutPath`, `CreatedAt time.Time` (GORM auto). `ToDomain()`, `ToDto()` | US-03, US-06 |
| `domain.go` `WorktreeDomain` | Domain Model | `NewWorktreeDomain(worktreeID, repositoryPath, ownerName, baseBranch string) (WorktreeDomain, error)` slugs the owner name (lower-case; every run of non-`[a-z0-9]` → one `-`; trim `-`), refuses empty slug with `ErrOwnerNameNotUsable`; derives `Branch()` = `cajex/<slug>`, `CheckoutPath()` = `<repo>/.worktrees/<id>`. `ToEntity()`, `ToDto()` | US-01 |
| `domain.go` `ExcludeListDomain` | Domain Model | `NewExcludeListDomain(content string)`; `WithLine(line string) (content string, changed bool)` — adds the line once (trimmed exact match), keeps other lines, inserts a missing trailing newline before appending | US-02 |
| `domain.go` sentinels | errors | see §7 | all refusals |
| `dto.go` | DTOs | `CreateWorktreeDto{RepositoryPath, OwnerName, BaseBranch}`, `RemoveWorktreeDto{WorktreeID, Force}`, `WorktreeDto{WorktreeID, RepositoryPath, OwnerName, Branch, BaseBranch, CheckoutPath}`, `AddWorktreeDto{RepositoryPath, CheckoutPath, Branch, BaseBranch}` (proxy input), `GarbageCollectionDto{ForgottenCount int}` | — |
| `repository.go` `IWorktreeRepository` | Interface | `Create(ctx, *Worktree) error`; `FindByID(ctx, id) (*Worktree, error)` (unknown → `ErrWorktreeNotFound`); `ListByRepository(ctx, repositoryPath) ([]Worktree, error)` ordered `created_at, id`; `ListAll(ctx) ([]Worktree, error)`; `Delete(ctx, id) error` | US-03/04/06 |
| `repository.go` `IWorktreeProxy` | Interface | see §3.3 | US-01/02/04/05 |
| `repository_mock.go` | Mocks | `MockWorktreeRepository`, `MockWorktreeProxy` (testify, `m.Called` only) | unit tests |
| `usecase.go` `WorktreeUseCase` | UseCase | `Create(ctx, CreateWorktreeDto) (WorktreeDto, error)`, `List(ctx, repositoryPath) ([]WorktreeDto, error)`, `Remove(ctx, RemoveWorktreeDto) error`, `CollectGarbage(ctx) (GarbageCollectionDto, error)`. Holds a per-repository mutex map so create/remove/GC on the same repository never overlap | all |
| `delivery.go` `Handler`, `Deps`, `Register` | Delivery | proto ↔ DTO; `Deps{WorktreeRepository IWorktreeRepository; WorktreeProxy IWorktreeProxy}`; **`Register(mux, deps) *WorktreeUseCase`** returns the use case so the composition root can build the GC job (only deviation from F0 §6.2, see §6) | US-01..04 |

### 3.3 `IWorktreeProxy` (implemented by `internal/infrastructure/git.WorktreeProxy`)

All commands run via `exec.CommandContext("git", ...)` — never a shell — with `-C <dir>`; stderr is wrapped into the
returned error (internal). Arguments that come from users are separated by `--` where git supports it.

| Method | git / fs | Notes |
| :--- | :--- | :--- |
| `RepositoryRoot(ctx, path) (string, error)` | `git -C path rev-parse --show-toplevel` | non-zero / missing dir → `ErrNotARepository` |
| `CurrentBranch(ctx, repositoryPath) (string, error)` | `git symbolic-ref --quiet --short HEAD` | detached → `ErrNoCurrentBranch` |
| `BranchExists(ctx, repositoryPath, branch) (bool, error)` | `git show-ref --verify --quiet refs/heads/<branch>` | exit 1 → false |
| `ReadExcludeList(ctx, repositoryPath) (string, error)` | path from `git rev-parse --git-path info/exclude` (made absolute) | missing file → `""` |
| `WriteExcludeList(ctx, repositoryPath, content) error` | `MkdirAll(info, 0755)` + write `0644` | |
| `AddWorktree(ctx, AddWorktreeDto) error` | `git worktree add -b <branch> -- <checkout> <base>` | |
| `PathExists(ctx, path) bool` | `os.Stat` | |
| `HasUncommittedChanges(ctx, checkoutPath) (bool, error)` | `git -C checkout status --porcelain` non-empty | includes untracked files |
| `RemoveWorktree(ctx, repositoryPath, checkoutPath) error` | folder exists → `git worktree remove --force -- <checkout>`; else `git worktree prune` | always forced: the UseCase owns the dirty check |
| `DeleteBranch(ctx, repositoryPath, branch) error` | `git branch -D -- <branch>` | branch already gone → nil |
| `Prune(ctx, repositoryPath) error` | `git worktree prune` | |

### 3.4 `internal/infrastructure/sqlite/worktree_repository.go`

`NewWorktreeRepository(db *gorm.DB) (*WorktreeRepository, error)` AutoMigrates `&worktree.Worktree{}`; GORM typed API only.
`FindByID` maps `gorm.ErrRecordNotFound` → `worktree.ErrWorktreeNotFound`.

### 3.5 `internal/job/` (package `job`)

| File / Name | Responsibility |
| :--- | :--- |
| `repository.go` `IBackgroundJob` | `Name() string`, `Interval() time.Duration`, `Run(ctx) error` |
| `repository.go` `IWorktreeGarbageCollector` | `CollectGarbage(ctx) (worktree.GarbageCollectionDto, error)` — consumer-side view of `*worktree.WorktreeUseCase` |
| `scheduler.go` `JobScheduler` | `NewJobScheduler(jobs []IBackgroundJob, settings BackgroundJobSettingsDomain, logger *slog.Logger)`; `Start(ctx)` starts one goroutine per job with `Interval() > 0` (ticker; first run after one interval; errors logged, never fatal); does nothing when the master switch is off; `Wait()` blocks until all goroutines returned after ctx ends. Knows no concrete job |
| `domain.go` `BackgroundJobSettingsDomain` | `NewBackgroundJobSettingsDomain(chosenEnabled, environmentEnabled, chosenInterval, environmentInterval string) (BackgroundJobSettingsDomain, error)`: precedence flag > env > default; enabled accepts `true/false/on/off/1/0` (default on); interval is a Go duration (`10m` default; `0` or negative → disabled). Invalid value → error. `Enabled()`, `WorktreeGarbageCollectionInterval()` |
| `worktree_garbage_collection_job.go` `WorktreeGarbageCollectionJob` | `NewWorktreeGarbageCollectionJob(collector IWorktreeGarbageCollector, interval time.Duration)`; `Run` calls `CollectGarbage` |

### 3.6 CLI — `cmd/cajex/worktree.go`

`runWorktree(args []string, stdout, stderr io.Writer) int`, dispatched from `main.run` on `worktree`.

- Sub-commands `create <repository> <owner-name> [--base B]`, `list <repository>`, `remove <worktree-id> [--force]`;
  shared `--home` flag. Flags may appear before or after positionals (parse, take positional, re-parse the rest).
- Repository argument → `filepath.Abs` against the CLI's cwd.
- Socket: `daemon.NewHomeDomain(--home, $CAJEX_HOME, os.UserHomeDir()).SocketPath()`; client
  `worktreev1connect.NewWorktreeServiceClient(uds.NewHTTPClient(socket), "http://cajex")`.
- Output (stdout):
  - create: four lines `worktree <id>` / `folder <checkout>` / `branch <branch>` / `base <base>` (label, single space).
  - list: one line per worktree, tab-separated: `<id>\t<owner>\t<branch>\t<base>\t<checkout>`; empty list → no output.
  - remove: `removed <id>`.
- Errors (stderr, exit 1): Connect code `unavailable` or a dial error → `cajex worktree: cannot reach the cajex daemon at <socket>`;
  other Connect errors → `cajex worktree: <connect message>` (e.g. `worktree has uncommitted changes`).
- Usage errors (missing positional, unknown sub-command / flag) → worktree usage text on stderr, exit 2; an unknown sub-command is named first (`cajex worktree: unknown action "<name>"`, an empty line). Usage text
  begins `usage: cajex worktree <create|list|remove>`.

### 3.7 `internal/infrastructure/uds/client.go`

`NewHTTPClient(socketPath string) *http.Client` — HTTP/1 + unencrypted HTTP/2 transport whose `DialContext` dials the socket.

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `cmd/cajex/daemon.go` `runDaemon` | flags, home, listen, store, register, serve | add flags `--background-jobs` (env `CAJEX_BACKGROUND_JOBS`) and `--worktree-gc-interval` (env `CAJEX_WORKTREE_GC_INTERVAL`); build `BackgroundJobSettingsDomain` right after flag parsing (invalid → stderr message, exit 2); after `registerFeatures`, `scheduler := job.NewJobScheduler(jobs, settings, logger); scheduler.Start(ctx)`; after `Serve` returns, `scheduler.Wait()` before the store closes |
| `cmd/cajex/daemon.go` `registerFeatures` | one line per feature, returns `error` | signature becomes `registerFeatures(mux, store, programVersion, settings) ([]job.IBackgroundJob, error)`; worktree lines: build `sqlite.NewWorktreeRepository(store)` (error propagated), `worktreeUseCase := worktree.Register(mux, worktree.Deps{...git.NewWorktreeProxy()})`, return `job.NewWorktreeGarbageCollectionJob(worktreeUseCase, settings.WorktreeGarbageCollectionInterval())` |
| `cmd/cajex/main.go` | dispatch + usage | add `case "worktree": return runWorktree(args[1:], stdout, stderr)` and usage line `worktree  manage git worktrees` |

---

## 5. Component Relationships

```mermaid
flowchart TD
    CLI[cmd/cajex worktree.go] -->|Connect over UDS| H[worktree.Handler]
    H --> UC[WorktreeUseCase]
    Job[job.WorktreeGarbageCollectionJob] -->|IWorktreeGarbageCollector| UC
    Sched[job.JobScheduler] --> Job
    UC --> D[WorktreeDomain / ExcludeListDomain]
    UC --> R[(IWorktreeRepository)]
    UC --> P[IWorktreeProxy]
    R -.impl.- SR[sqlite.WorktreeRepository]
    P -.impl.- GP[git.WorktreeProxy] --> Git[(git CLI / .git/info/exclude)]
    Main[registerFeatures] --> SR & GP & H & Job
```

### UseCase flows

**Create** (`repository_path` must be absolute, else `ErrRepositoryPathNotAbsolute`):
1. `WorktreeDomain` is built with a fresh id (`wt-` + 8 hex from `crypto/rand`) — refuses unusable owner names before any git call.
   (Build with the raw path first to validate the name; rebuild with the resolved root in step 2.)
2. `root := proxy.RepositoryRoot(path)`; lock the root's mutex.
3. base: named → `BranchExists` else `ErrBaseBranchNotFound`; empty → `CurrentBranch` (`ErrNoCurrentBranch` passes through).
4. `BranchExists(domain.Branch())` → `ErrWorktreeBranchExists`.
5. `ReadExcludeList` → `ExcludeListDomain.WithLine(".worktrees/")` → `WriteExcludeList` only if changed.
6. `AddWorktree(AddWorktreeDto)`.
7. `repository.Create(domain.ToEntity())`; on failure roll back: `RemoveWorktree` + `DeleteBranch` (errors joined), return the store error.
8. Return `domain.ToDto()`.

**List:** `root := RepositoryRoot(path)` (absolute required) → `ListByRepository(root)` → DTOs.

**Remove:** `FindByID` → lock root → if `PathExists(checkout)` and not forced and `HasUncommittedChanges` → `ErrWorktreeHasUncommittedChanges`
→ `RemoveWorktree` → `DeleteBranch` → `repository.Delete`.

**CollectGarbage:** `ListAll` → group by repository → per repository (locked): every record with `!PathExists(checkout)` is
deleted; if any were deleted and `PathExists(repository)` → `Prune`. Per-repository errors are collected (`errors.Join`)
and the loop continues; returns the count forgotten.

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** F5 spawn — create a worktree for an agent (id = agent id, base = parent agent's branch,
  repository = the project's root) and F7 merge (diff / dry-run merge / squash).
- **Where it lands:** F5 defines its own consumer interface over `WorktreeUseCase.Create` / `Remove` and is wired in
  `registerFeatures`; letting the caller choose the id is an additive optional field on `CreateWorktreeDto`
  (`WorktreeID` empty → generated). F7 adds methods to `IWorktreeProxy` + `WorktreeUseCase`; nothing else shells out to git.
- **New background jobs:** add one `internal/job/<name>_job.go` implementing `IBackgroundJob`, return it from
  `registerFeatures`; `JobScheduler` is untouched.
- **Convention deviation:** `worktree.Register` returns `*WorktreeUseCase` (F0 §6.2 had no return). Needed so the
  composition root can hand the use case to the GC job without the feature importing `internal/job`. Features without
  jobs keep the void form.
- **Do not hardcode:** `.worktrees/` and `cajex/` live as constants in `domain.go` only; GC interval only via settings.
- **Known debt / deferred:** no CoW dependency cache (spec 300 ms target); a crash between `git worktree add` and the
  record insert leaves an unrecorded worktree (GC only handles the reverse case); slug collisions are refused rather
  than suffixed; GC keeps orphan branches.

---

## 7. Behavior Details

### Domain errors (`internal/worktree/domain.go`)

| Sentinel | Kind | Message |
| :--- | :--- | :--- |
| `ErrOwnerNameNotUsable` | InvalidArgument | `owner name is not usable` |
| `ErrRepositoryPathNotAbsolute` | InvalidArgument | `repository path must be absolute` |
| `ErrNotARepository` | InvalidArgument | `not a git repository` |
| `ErrBaseBranchNotFound` | NotFound | `base branch not found` |
| `ErrNoCurrentBranch` | FailedPrecondition | `repository has no current branch; name a base branch` |
| `ErrWorktreeBranchExists` | AlreadyExists | `worktree branch already exists` |
| `ErrWorktreeNotFound` | NotFound | `worktree not found` |
| `ErrWorktreeHasUncommittedChanges` | FailedPrecondition | `worktree has uncommitted changes` |

Return sentinels unwrapped (or wrapped with `%w` but without changing the message the interceptor exposes — the
interceptor uses the sentinel's own message).

### Daemon settings

| Setting | Flag | Env | Default | Invalid |
| :--- | :--- | :--- | :--- | :--- |
| Master switch | `--background-jobs` | `CAJEX_BACKGROUND_JOBS` | on | exit 2, `cajex daemon: invalid background jobs switch ...` |
| GC interval | `--worktree-gc-interval` | `CAJEX_WORKTREE_GC_INTERVAL` | `10m` | exit 2, `cajex daemon: invalid worktree gc interval ...` |

### Notes for ac-agent (public surface only)

- Paths: git reports symlink-resolved paths (macOS `/var` → `/private/var`). Compare paths after `filepath.EvalSymlinks`
  on the expected repository folder.
- GC scenarios: `StartDaemon(t, WithEnv("CAJEX_WORKTREE_GC_INTERVAL=200ms"))` (and `CAJEX_BACKGROUND_JOBS=off`), or
  `WithArgs("daemon", "--database", "file::memory:", "--worktree-gc-interval", "200ms")`. Poll with `require.Eventually`.
- CLI: `RunCLI(t, []string{"CAJEX_HOME=" + d.Home}, "worktree", "list", repo)`. Usage error exit code is 2, refusal 1.
- "Private ignore list" = `<repo>/.git/info/exclude`; "change list" = `git status --porcelain`; "repository's own list
  of worktrees" = `git worktree list --porcelain`.
- Error kinds on the wire: invalid input → `invalid_argument`, not found → `not_found`, wrong state →
  `failed_precondition`, already existing → `already_exists`.
- Restart with records on disk: `WithFileDatabase()` + `WithHome(home)` twice (Stop the first).

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| A Worktree is created from the current branch | `WorktreeUseCase.Create`, `WorktreeDomain`, `WorktreeProxy.CurrentBranch/AddWorktree` |
| A Worktree is created from a named Base Branch | `Create` step 3, `BranchExists`, `AddWorktree` |
| The owner name is turned into a slug for the branch | `NewWorktreeDomain` slug |
| An owner name with nothing usable is refused | `NewWorktreeDomain` → `ErrOwnerNameNotUsable` (before git) |
| An empty owner name is refused | same |
| A folder that is not a repository is refused | `WorktreeProxy.RepositoryRoot` → `ErrNotARepository` |
| An unknown Base Branch is refused | `Create` step 3 → `ErrBaseBranchNotFound` |
| A repository on no branch needs a named Base Branch | `WorktreeProxy.CurrentBranch` → `ErrNoCurrentBranch` |
| A second Worktree for the same branch is refused | `Create` step 4 → `ErrWorktreeBranchExists` |
| Two Worktrees in one repository get different identifiers | random id in `Create`, `CheckoutPath()` |
| A folder inside the repository stands for the repository | `RepositoryRoot` (`--show-toplevel`) |
| The ignore line is added on create | `ExcludeListDomain.WithLine`, `Read/WriteExcludeList` |
| The ignore line is never duplicated | `ExcludeListDomain.WithLine` (changed=false → no write) |
| Other ignore lines are kept | `ExcludeListDomain.WithLine` (trailing-newline handling) |
| A missing private ignore list is created | `ReadExcludeList` → `""`, `WriteExcludeList` mkdir |
| Worktrees are listed oldest first with their details | `WorktreeUseCase.List`, `WorktreeRepository.ListByRepository` order |
| A repository with no Worktrees lists nothing | `List` → empty |
| Only the named repository's Worktrees are listed | `ListByRepository(root)` filter |
| A clean Worktree is removed with its branch | `WorktreeUseCase.Remove`, `RemoveWorktree`, `DeleteBranch`, `Delete` |
| A changed tracked file blocks removal | `HasUncommittedChanges` → `ErrWorktreeHasUncommittedChanges` |
| A new untracked file blocks removal | `status --porcelain` includes untracked |
| A forced removal discards unsaved edits | `Remove` skips the check; `worktree remove --force` |
| A Worktree whose folder was deleted by hand is still removed | `PathExists` false → `RemoveWorktree` prunes |
| An unknown identifier is refused | `WorktreeRepository.FindByID` → `ErrWorktreeNotFound` |
| A Worktree whose folder disappeared is forgotten | `WorktreeGarbageCollectionJob` → `CollectGarbage`, `Prune`; `JobScheduler` |
| A Worktree whose folder still exists is kept | `CollectGarbage` (`PathExists` true) |
| An interval of zero turns clean-up off | `BackgroundJobSettingsDomain` interval 0, `JobScheduler` skips |
| The master switch turns all background work off | `BackgroundJobSettingsDomain.Enabled()` false, `JobScheduler.Start` no-op |
| Worktrees survive a restart with records on disk | `sqlite.WorktreeRepository` on file DSN |
| A throwaway Daemon forgets its Worktrees on restart | `file::memory:` DSN (F0) |
| The create command reports the new Worktree | `runWorktree create` |
| The create command accepts a Base Branch | `runWorktree create --base` |
| The list command shows the Worktrees | `runWorktree list` |
| The remove command removes the Worktree | `runWorktree remove` |
| The remove command shows a refusal | `runWorktree` Connect error message → stderr, exit 1 |
| The remove command with force discards edits | `runWorktree remove --force` |
| No running Daemon is reported | `runWorktree` unavailable/dial error → `cannot reach the cajex daemon` |
| A missing owner name shows the usage | `runWorktree` usage, exit 2 |

Performance (create < 1 s): one `rev-parse`, ≤ 3 cheap ref checks, one exclude read, one `worktree add`; unit-free, verified by AC timing.
