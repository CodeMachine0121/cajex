# Daemon Lifecycle Hygiene — Architecture Design

**Status:** Confirmed (autonomous run)
**Source PRD:** `.sdd/2026-12-09-daemon-lifecycle/PRD.md`
**Tech context:** Go 1.27 daemon · package-by-feature (`internal/<feature>/`) · Connect-RPC over UDS + MCP · git CLI behind Proxies

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** bound the Daemon's memory for ended Agents, make Worktree removal aware of the Agents working in
  it, make clean-up branch-aware and reachability-aware, and make the change looks of the Review page reuse a per-Worktree
  git snapshot so an unchanged Worktree costs one stat walk and writes nothing into the repository.
- **Guiding principle:** each fix lives where its data lives — the ended-output bound in an agent Domain Model, the
  "in use" rule behind one consumer-defined interface on the worktree side, the "may clean-up forget it" rule inside
  `WorktreeUseCase.CollectGarbage`, and all git-cost work inside the git Proxy. No feature learns a new concept from
  another; no public RPC / MCP contract changes.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `internal/agent/domain.go` | **Modify** | add `EndedOutputsDomain` + `KeptEndedOutputCount = 20`; add `(*AgentDomain).WorksIn(folder string) bool` (US-01, US-02) |
| `internal/agent/usecase.go` | **Modify** | replace `exitedScrollbacks map` with `*EndedOutputsDomain`; add `NamesWorkingIn(ctx, folder) ([]string, error)` (US-01, US-02) |
| `internal/worktree/repository.go` | **Modify** | add consumer interface `IAgentPresenceReader`; add `HasUnmergedWork` to `IWorktreeProxy` (US-02, US-03, US-05) |
| `internal/worktree/domain.go` | **Modify** | add sentinel `ErrWorktreeInUse` (FailedPrecondition, `"worktree is in use by an agent"`) |
| `internal/worktree/usecase.go` | **Modify** | `NewWorktreeUseCase(repository, proxy, agents)`; in-use check in `Remove` and in `Merge` when `dto.Remove`; new clean-up rule in `CollectGarbage` (US-02, US-03, US-05) |
| `internal/worktree/delivery.go` | **Modify** | `Deps.AgentPresenceReader` passed to the use case; `ErrWorktreeInUse` maps through the existing FailedPrecondition path |
| `internal/orchestrator/repository.go`, `usecase.go`, `domain.go` | **Modify** | `IWorktreeManager.Get`; `SpawnAgent` shared-worktree path checks the linked Worktree still exists; sentinel `ErrSharedWorktreeGone` (US-04) |
| `internal/infrastructure/git/worktree_proxy.go` | **Modify** | `withThrowawayIndex` replaced by the snapshot store (private index + private object folder); `HasUnmergedWork` (US-05, US-06) |
| `internal/infrastructure/git/worktree_change_proxy.go` | **Modify** | listings memoised per snapshot state; `ReadFileDiff` reuses the memoised listing; `Fingerprints` reuses unchanged-file fingerprints (US-06) |
| `internal/infrastructure/git/change_snapshot.go` | **Add** | `ChangeSnapshotStore` — per-checkout snapshot (see §3) |
| `cmd/cajex/daemon.go` | **Modify** | register agent before worktree; one shared git proxy for worktree + change, rooted at `<CAJEX_HOME>/snapshots/` (wiped at start, removed on stop); pass `agentUseCase` as `AgentPresenceReader` |
| `internal/daemon/domain.go` | **Modify** | `HomeDomain.SnapshotsDirectory()` (R1-2) |
| `tui/` | **Not touched** | the Review page keeps polling every second; the cost is removed on the Daemon side (BRIEF A6) |
| `proto/`, MCP tool schemas | **Not touched** | no contract change; new refusals reuse FailedPrecondition |
| `IAgentWorktreeRepository` | **Not touched** (superseded) | stale links are checked at use (BRIEF A4), not deleted — *superseded by the 2026-12-10 debt sweep: links are now deleted when their worktree is gone, see §Known debt* |
| `internal/shell` | **Not touched** | Terminals do not block removal (out of scope) |
| `internal/job` | **Not touched** | the job still calls `CollectGarbage`; only the rule inside changes |

---

## 3. New Classes / Modules

| Name | Kind | Responsibility (purpose) | Collaborators | Satisfies |
| :--- | :--- | :--- | :--- | :--- |
| `agent.EndedOutputsDomain` | Domain Model | keep the scrollbacks of at most N most recently ended Agents; `Keep(id, scrollback)` drops the oldest beyond N; `Find(id)` | `ScrollbackDomain` | US-01 all |
| `agent.KeptEndedOutputCount` | const (`= 20`) | the bound of US-01 | — | US-01 |
| `worktree.IAgentPresenceReader` | Interface (in `worktree/repository.go`) | `NamesWorkingIn(ctx, folder string) ([]string, error)`: names (oldest first) of Agents not ended whose start folder is `folder` or inside it | implemented by `*agent.AgentUseCase` (structural; no import) | US-02, US-03 |
| `worktree.ErrWorktreeInUse` | sentinel | FailedPrecondition `"worktree is in use by an agent"`, used as `.WithDetail(strings.Join(names, ", "))` → `"worktree is in use by an agent: coder"` | — | US-02, US-03 |
| `orchestrator.ErrSharedWorktreeGone` | sentinel | FailedPrecondition `"that agent's worktree no longer exists; use workspace new_worktree or project_folder"` | — | US-04 |
| `git.ChangeSnapshotStore` (`change_snapshot.go`) | Infrastructure (owned by `WorktreeProxy`) | per checkout path: a private index file + private object folder under one temp root, a per-checkout mutex, and the memo of the last listing per (range, revision, folder tree). `With(ctx, checkoutPath, func(snapshot) error)` runs `git add -A` + `git write-tree` against the private index/objects and hands back the environment and the folder tree id | `WorktreeProxy.readOnlyGit` | US-06 all |

### 3.1 Agent — ended output (US-01)

```go
// domain.go
const KeptEndedOutputCount = 20

type EndedOutputsDomain struct {
	capacity int
	order    []string                     // oldest first
	byID     map[string]*ScrollbackDomain
}
func NewEndedOutputsDomain(capacity int) *EndedOutputsDomain
func (e *EndedOutputsDomain) Keep(id string, scrollback *ScrollbackDomain) // appends; drops order[0] while len > capacity
func (e *EndedOutputsDomain) Find(id string) (*ScrollbackDomain, bool)
```

`AgentUseCase` holds `endedOutputs *EndedOutputsDomain` (guarded by the existing `u.mutex`), built in `NewAgentUseCase`
with `KeptEndedOutputCount`. The waiter calls `u.endedOutputs.Keep(exited.ID, live.scrollback)` where it wrote the map;
`Watch` calls `Find`. A dropped output falls into the existing "not kept" branch (empty, closed scrollback) — identical
to after a restart.

### 3.2 Agent — who works in a folder (US-02, US-03)

```go
// domain.go — equal after filepath.Clean, or folder + string(filepath.Separator) is a prefix of the working directory
func (a *AgentDomain) WorksIn(folder string) bool

// usecase.go
func (u *AgentUseCase) NamesWorkingIn(ctx context.Context, folder string) ([]string, error) {
	// repository.FindActive (queued, starting, running, frozen) → ToDomain → WorksIn(folder) → Name(), oldest first
}
```

### 3.3 Worktree — removal and merge (US-02, US-03)

Both run **after** taking the repository lock and **before** any other check or change:

```go
if names, err := u.agents.NamesWorkingIn(ctx, domain.CheckoutPath()); err != nil { return err } else if len(names) > 0 {
	return ErrWorktreeInUse.WithDetail(strings.Join(names, ", "))
}
```

- `Remove`: always (force does not bypass it).
- `Merge`: only when `dto.Remove` — so the refusal comes before anything is merged (all-or-nothing, BRIEF A3).
- `removeLocked` stays check-free (used by clean-up on vanished folders, where nobody can still be working).
- The orchestrator's `removeCut` cleanup is unaffected: it removes only after the Agent failed to start or was stopped
  (`Stop` returns after the exit is recorded).

### 3.4 Orchestrator — shared Worktree must exist (US-04)

In `SpawnAgent`, `AgentWorkspaceSharedWorktree`, when `targetLink` is found:

```go
if _, err := u.worktrees.Get(ctx, targetLink.WorktreeID); errors.Is(err, worktree.ErrWorktreeNotFound) {
	return TeamAgentDto{}, ErrSharedWorktreeGone
} else if err != nil { return TeamAgentDto{}, err }
```

`IWorktreeManager` gains `Get(ctx, worktreeID) (worktree.WorktreeDto, error)` (already on `WorktreeUseCase`). Nothing is
started or created before this check, so nothing needs rolling back. A recorded Worktree whose folder is gone still fails
at start with the existing "working directory missing" refusal.

### 3.5 Worktree — clean-up rule (US-05)

`CollectGarbage`, per repository, under the repository lock:

1. `!proxy.PathExists(repositoryPath)` → skip the whole repository (records kept; not counted as failure).
2. For each record whose `CheckoutPath` is gone:
   1. `domain, err := u.liveBaseLocked(ctx, record.ToDomain())` — the base the Worktree counts from (falls back like
      merge). Error → join into failures, keep the record.
   2. `unmerged, err := u.proxy.HasUnmergedWork(ctx, repositoryPath, domain.BaseBranch(), domain.Branch())`. Error →
      failure, keep. `unmerged` → keep (not forgotten, not a failure).
   3. Otherwise `u.removeLocked(ctx, domain)` — prunes git's stale entry, deletes the branch, re-points children,
      deletes the record. Error → failure (the next round retries). Success → `ForgottenCount++`.
3. The separate trailing `Prune` call becomes redundant (`RemoveWorktree` already prunes a missing folder); drop it and
   drop `Prune` from `IWorktreeProxy` if nothing else uses it.

**"Unmerged" is judged by content, not ancestry** (review R1-1: Cajex merges are squash merges, so a merged branch's
commits never become ancestors of the Base Branch). The rule is the one `Merge` already uses for "nothing to merge":

```go
tip, err := u.proxy.BranchTip(ctx, repo, base)                  // missing branch → handled below
merge, err := u.proxy.MergeTree(ctx, repo, tip.CommitID(), branch)
unmerged := merge.HasConflicts() || !tip.AlreadyContains(merge)
```

A branch that no longer exists counts as "no unmerged work". Whether this lives as a use-case private step or as
`IWorktreeProxy.HasUnmergedWork` built on the same two calls is the implementer's choice; the judgement (merge-tree +
`AlreadyContains`, conflict = unmerged) is fixed. A test must land the change through Cajex's own `Merge` (squash), not
`git merge --ff-only`.

### 3.6 Git — cheap change looks (US-06)

**Snapshot store.** `WorktreeProxy` gets one lazily created `*ChangeSnapshotStore` (field set by `NewWorktreeProxy`; the
proxy stays safe for concurrent use). A snapshot per checkout path holds:

- `folder` — `os.MkdirTemp(root, "snapshot-*")` (`root` = the store's root, see "Snapshot root" below), containing `index` and `objects/`;
- `mutex` — one look at a time per checkout (git's index lock);
- `treeChanges` — how many distinct folder trees it has seen;
- `memo` — last listing per `listingKey{rangeKind, revision, folderTree, ignoreNothing}` → `[]rawEntry`.

`With(ctx, checkoutPath, action func(snapshotState) error)`:

1. Lock the snapshot (create it on first use by copying the checkout's own index with its modification time preserved,
   exactly as `withThrowawayIndex` does today; a missing index means "no index file").
2. Environment = read-only environment + `GIT_INDEX_FILE=<folder>/index`, `GIT_OBJECT_DIRECTORY=<folder>/objects`,
   `GIT_ALTERNATE_OBJECT_DIRECTORIES=<repository common dir>/objects` (absolute, from
   `git rev-parse --path-format=absolute --git-common-dir`, resolved once per snapshot).
3. `git add -A` (only files whose stat changed are re-read: the private index keeps git's stat cache) then
   `git write-tree` → `folderTree`. New blobs and trees land in the **private** object folder, never in the repository.
4. If `folderTree` differs from the previous one, `treeChanges++`; when `treeChanges > 32` the snapshot is discarded
   after this look (folder removed; the next look rebuilds it) so the private object folder stays bounded.
5. Run `action` with `{environment, folderTree, memo}`.

The store keeps at most 16 snapshots (least recently used evicted, its folder removed).

**Snapshot root (review R1-2, decided with the Developer).** The root is `<CAJEX_HOME>/snapshots/` (a `HomeDomain`
method, e.g. `SnapshotsDirectory()`), created `0700`. The composition root:

- **wipes** that folder at Daemon start, before any look (covers a Daemon killed by SIGKILL / crash, whose stop hooks
  never ran);
- passes it to the proxy (`git.NewWorktreeProxy(snapshotsDirectory)` or an equivalent constructor argument — no
  `os.TempDir()` anywhere);
- **removes** it on normal stop (a `Close`/stop hook added to the Daemon's stop hooks next to `agentUseCase.StopAll`).

Unit and acceptance tests root it under `t.TempDir()` (or a per-test Cajex home), so no test leaves a folder behind.

**Vanished snapshot heals (review R1-3).** If `git add -A` or `git write-tree` fails for a prepared snapshot (e.g. its
folder was removed under a running Daemon), the store discards that snapshot (removes its entry and whatever is left of
its folder) and the look is retried once on a freshly created snapshot; a second failure is returned as today.

**Uses.**

- `withFolderSide` (Ranges All / Uncommitted) and `DiffStats` (worktree proxy, the per-tile counts) use
  `ChangeSnapshotStore.With` instead of `withThrowawayIndex` + `add -A`. `withThrowawayIndex` is deleted.
- `ListChangedFiles` / `ReadFileDiff` resolve the revision first (`HEAD` id for Uncommitted, split-off id for All and
  Committed; Committed also keys on the `HEAD` id) and look up the memo before calling `listEntries`; on a miss they
  compute and store. `ReadFileDiff` then runs only the one-file patch (and `cat-file` when asked) with the same
  environment. Committed (two commits, no folder side) is memoised by `{Committed, splitOff, HEAD}` in a small
  per-checkout memo too, so it never touches the folder.
- Answers are byte-for-byte what they are today: the sides are the same tree content, only stored elsewhere.

**Fingerprints.** `WorktreeProxy` keeps a fingerprint memo `map[absolutePath]fingerprintMemo{size, modTime, inode,
fingerprint}` (mutex-guarded, cleared when it exceeds 4 096 entries). In `fingerprintIn`, for a regular file whose
`Lstat` size, modification time (nanoseconds) and inode equal the memo, the memoised fingerprint is returned without
reading the file. Links, folders, absent/outside/unreadable paths are not memoised (they cost no read).

---

## 4. Modified Components

| Component | Current role | Change needed |
| :--- | :--- | :--- |
| `AgentUseCase` | runs Agents, keeps every ended output | bounded ended outputs; `NamesWorkingIn` |
| `AgentDomain` | Agent state | `WorksIn(folder)` |
| `WorktreeUseCase` | create/remove/merge/clean-up | in-use check in `Remove` / `Merge(remove)`; branch- and reachability-aware `CollectGarbage`; new constructor dependency |
| `worktree.Register` / `Deps` | wires the use case | `AgentPresenceReader IAgentPresenceReader` |
| `OrchestratorUseCase.SpawnAgent` | spawn into a shared Worktree | checks the linked Worktree still exists |
| `IWorktreeManager` | orchestrator's view of worktrees | `+ Get` |
| `WorktreeProxy` (git) | git CLI for worktree + change | snapshot store, listing memo, fingerprint memo, `HasUnmergedWork`; `withThrowawayIndex` removed |
| `cmd/cajex/daemon.go` | composition root | agent before worktree; one shared git proxy; pass `agentUseCase` |

Mocks to update: `worktree/repository_mock.go` (`MockAgentPresenceReader`, `HasUnmergedWork`, drop `Prune` if dropped),
`orchestrator/repository_mock.go` (`Get`).

---

## 5. Component Relationships

```mermaid
flowchart TD
    RPC[worktree delivery: Remove / Merge] --> WUC[WorktreeUseCase]
    Job[WorktreeGarbageCollectionJob] --> WUC
    WUC -- IAgentPresenceReader --> AUC[AgentUseCase.NamesWorkingIn]
    AUC --> AD[AgentDomain.WorksIn]
    AUC --> EO[EndedOutputsDomain]
    WUC -- IWorktreeProxy --> GP[git.WorktreeProxy]
    MCP[orchestrator MCP: spawn] --> OUC[OrchestratorUseCase] -- IWorktreeManager.Get --> WUC
    CRPC[change delivery] --> CUC[ChangeUseCase] -- change.IWorktreeProxy --> GP
    GP --> SS[ChangeSnapshotStore]
```

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirement:** "make the ended-output bound / snapshot bounds configurable", or "Terminals should
  block Worktree removal too".
- **Where it lands:** the bound is one constructor argument (`NewEndedOutputsDomain(capacity)`), wired from a Daemon
  setting the same way `ConcurrencyCap` is. Terminals: `ShellUseCase` implements `NamesWorkingIn` too, and the
  composition root passes a reader that asks both (the interface already speaks in names + folder, not Agents).
- **How to add it:** add-only — a setting in `daemon` settings, or a second `IAgentPresenceReader` implementation.
- **Patterns applied & why:** consumer-defined interface (`IAgentPresenceReader`) keeps `worktree` free of `agent`
  imports; memoisation keyed by content ids (tree / commit ids) so correctness never depends on timestamps except the
  fingerprint memo.
- **Do not hardcode:** the in-use message composition anywhere but `ErrWorktreeInUse.WithDetail`; git object paths
  (always from `rev-parse`).
- **Known debt / deferred:** none left. (R1-4 was fixed: the folder an Agent is started from is resolved through links
  when the Agent is accepted, so `WorksIn` compares real paths.) Both items deferred here were paid in the 2026-12-10
  backend debt sweep (`.sdd/2026-12-10-debt-backend/`):
  - **Stale `AgentWorktree` links are deleted.** `WorktreeUseCase` tells its `IWorktreeRemovalListener`s whenever a
    worktree is gone (removed, merged away, forgotten by clean-up), after its record is deleted; `OrchestratorUseCase`
    is one and deletes every link of that worktree (`IAgentWorktreeRepository.DeleteByWorktreeID`). US-04 still holds:
    a *spawned* agent works either in the project folder or in a worktree, so a spawned agent whose folder is neither a
    listed worktree nor the project folder lost its worktree → `ErrSharedWorktreeGone`; an agent the Developer started
    may work in any folder → `ErrNoWorktreeToShare` as before.
  - **Branches left by older clean-ups are reclaimed.** `CollectGarbage` also visits every registered project's
    repository (`IProjectLister`) and, under the repository lock, deletes each `cajex/*` branch that no worktree record
    owns (records re-read under the lock), that is checked out nowhere, and whose content the repository's **default
    branch** already holds (merge-tree into its tip changes nothing — the same rule as US-05). The original base of a
    left branch is unknown, so the default branch is the conservative judge: anything not on it is kept. A repository
    without a default branch keeps every branch.

---

## 7. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| US-01 An ended Agent's output is replayed | `EndedOutputsDomain.Keep/Find` + `AgentUseCase.Watch` |
| US-01 The 20th most recently ended Agent still has its output | `EndedOutputsDomain` (capacity 20 boundary) |
| US-01 The 21st most recently ended Agent has lost its output | `EndedOutputsDomain` drop + `Watch` "not kept" branch |
| US-01 A running Agent keeps its output however many Agents end | `AgentUseCase.running` untouched by `EndedOutputsDomain` |
| US-01 Watching an unknown Agent is refused | existing `Watch` → `repository.FindByID` |
| US-02 A Worktree whose Agent has ended is removed | `WorktreeUseCase.Remove` (no names) |
| US-02 A running Agent blocks even a forced removal | `Remove` in-use check before force/dirty logic + `ErrWorktreeInUse` |
| US-02 A frozen Agent blocks removal | `NamesWorkingIn` via `FindActive` (frozen) |
| US-02 An Agent waiting in line blocks removal | `NamesWorkingIn` via `FindActive` (queued) |
| US-02 An Agent in a folder inside the Worktree blocks removal | `AgentDomain.WorksIn` prefix rule |
| US-02 An Agent started from a link to a folder inside the Worktree blocks removal | start folder resolved through links on accept + `AgentDomain.WorksIn` |
| US-02 An Agent in the project folder does not block removal | `AgentDomain.WorksIn` (parent folder is not inside) |
| US-03 Merge with removal is refused while an Agent works in the Worktree | `Merge` in-use check when `dto.Remove`, before `liveBaseLocked`/merge |
| US-03 Merge without removal is allowed while an Agent works in the Worktree | `Merge` skips the check when `!dto.Remove` |
| US-03 Merge with removal works once the Agent has ended | `Merge` + `removeLocked` (unchanged) |
| US-04 Sharing the Worktree of an Agent whose Worktree was removed is refused | `SpawnAgent` + `IWorktreeManager.Get` + `ErrSharedWorktreeGone` |
| US-05 A vanished Worktree without unmerged work is forgotten with its branch | `CollectGarbage` → `HasUnmergedWork=false` → `removeLocked` |
| US-05 A vanished Worktree with unmerged work is kept | `CollectGarbage` → `HasUnmergedWork=true` → keep |
| US-05 A vanished Worktree whose work was merged without removal is forgotten with its branch | `CollectGarbage` content rule (merge-tree + `AlreadyContains`) → `removeLocked` |
| US-05 The Worktrees of an unreachable repository are kept | `CollectGarbage` repository `PathExists` skip |
| US-05 A Worktree whose folder still exists is kept | `CollectGarbage` (unchanged) |
| US-06 Repeated looks at an unchanged Worktree leave no stored data behind | `ChangeSnapshotStore` private objects + listing memo |
| US-06 Opening one file repeatedly leaves no stored data behind | `ChangeSnapshotStore` + `ReadFileDiff` reusing memo |
| US-06 A further edit to an already changed file shows on the next look | `git add -A` + `write-tree` → new `folderTree` → memo miss |
| US-06 A new saved change shows on the next look | memo keyed by `HEAD` / split-off ids |
| US-06 A new split-off point shows on the next look | memo keyed by split-off id |
| US-06 An untouched Viewed file stays Viewed | fingerprint memo returns the same fingerprint |
| US-06 A Daemon that was killed leaves no change-look copies behind after it restarts | composition root wipes `<CAJEX_HOME>/snapshots/` at start |
| US-06 A Daemon that stops normally leaves no change-look copies behind | snapshot root removed by a Daemon stop hook |
| US-06 A Viewed file edited afterwards shows as changed since viewed | fingerprint memo misses on size/mtime/inode change |

---

## 8. Risks & Open Decisions

- **Risks / trade-offs:**
  - `git add -A` still stats the whole Worktree once per look; it reads no unchanged content and writes nothing to the
    repository. Removing the stat walk too would need file-system notifications — not worth it now.
  - The fingerprint memo trusts size + nanosecond mtime + inode; an edit keeping all three is practically impossible.
  - The in-use check and a concurrent spawn into the same Worktree can race; the window is the duration of one removal.
  - The private index keeps git's racy-timestamp safety because it is seeded with the original index's mtime and then
    written by git itself.
- **Open decisions (for implementation):**
  - Exact unexported type names inside `change_snapshot.go` (keep `ChangeSnapshotStore` as the one exported type).
  - Unit-test seam for the snapshot store: test it through `WorktreeProxy` against a real temp git repo (existing
    `worktree_change_proxy_test.go` style), asserting the repository's `objects` folder file count does not grow.
