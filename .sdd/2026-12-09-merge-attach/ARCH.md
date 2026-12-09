# Merge & Attach — Architecture Design

**Status:** Confirmed (autonomous run)

> **Superseded in part (2026-12-10):** later changes: merging with removal is refused while an agent still works in the worktree — PR #23; merge, diff and attach are Developer-only — PR #21, except on the caller's own Agent Subtree (its Sub-agents and the worktrees cut for them) — PR #25; the conflict list is stripped of terminal sequences — PR #20. Where this document and the code differ, the code and `docs/tech-stack.md` win.

**Source PRD:** `.sdd/2026-12-09-merge-attach/PRD.md`
**Tech context:** Go 1.27 · package-by-feature · Connect-RPC over UDS · git CLI (≥ 2.38, `merge-tree --write-tree`) ·
`creack/pty` · `golang.org/x/term`. Binding conventions: `.sdd/2026-12-09-skeleton/ARCH.md` §6. Builds on
`.sdd/2026-12-09-worktree-lifecycle/ARCH.md` (F2) and `.sdd/2026-12-09-agent-runtime/ARCH.md` (F3).

---

## 1. Design Goal & Guiding Principle

- **In one sentence:** extend the `worktree` feature with `Merge` (dry-run → squash commit → move the Base Branch, or
  fast-forward the folder where it is checked out) and `Diff` (numstat against the merge base), each behind new
  `IWorktreeProxy` methods; and add an `attach` client feature whose `AttachUseCase` bridges the local terminal
  (`ITerminalProxy`) and the daemon's existing agent RPCs (`IAgentSessionProxy`) — no daemon-side change for attach.
- **Guiding principle:** **git never moves a ref until the dry run says the result is certain, and the moving step is a
  compare-and-swap.** The squash commit is built from the tree `git merge-tree` already wrote, with no working tree
  involved; the only step that touches files is a `--ff-only` move of a *clean* checked-out folder, which git itself
  refuses atomically. All git knowledge stays in `git.WorktreeProxy`; all terminal/OS knowledge stays in
  `terminal.TerminalProxy`; the use cases only sequence.

---

## 2. Change Scope

| Area | Action | What / Why |
| :--- | :--- | :--- |
| `proto/cajex/worktree/v1/worktree.proto` + `gen/...` | **Modify** | add `MergeWorktree`, `DiffWorktree` (additive; regenerate with `go generate ./...`) |
| `internal/worktree/` | **Modify** | `Merge`, `Diff` on `WorktreeUseCase`; new proxy methods; DTOs/VOs; sentinels; handler methods; mocks |
| `internal/infrastructure/git/worktree_proxy.go` | **Modify** | implement the new `IWorktreeProxy` methods |
| `internal/domainerror/domainerror.go` | **Modify (additive)** | `(*Error).WithDetail(detail string) *Error` — a refusal whose message names a folder while `errors.Is(err, sentinel)` still holds |
| `internal/attach/` | **Add** | `AttachUseCase`, `KeystrokeFilterDomain`, DTOs, `ITerminalProxy`, `IAgentSessionProxy`, mocks, tests. Client-side feature: no `delivery.go`, its entry point is the CLI |
| `internal/infrastructure/terminal/terminal_proxy.go` | **Add** | `TerminalProxy` — raw mode, size, SIGWINCH, stdin/stdout (`golang.org/x/term`) |
| `internal/infrastructure/daemonclient/agent_session_proxy.go` | **Add** | `AgentSessionProxy` — `agentv1connect` client over `uds.NewHTTPClient`, maps Connect errors to `attach` sentinels |
| `cmd/cajex/worktree.go` | **Modify** | `merge`, `diff` sub-commands |
| `cmd/cajex/attach.go` | **Add** | `runAttach`; `main.go` dispatches `attach` to it (replaces the "not implemented yet" stub) |
| `cmd/cajex/main.go` | **Modify** | `case "attach"`; `tui`/`mcp` keep the stub |
| `go.mod` | **Modify** | `golang.org/x/term` becomes a direct dependency |
| `test/acceptance/` | **Add** (ac-agent) | `merge_test.go`, `attach_test.go`, PTY helpers in `harness.go` |
| `.sdd/UL-MAP.md` | **Modify** | Merged Change, Conflicting Files, Diff Summary, Detach Key, Attached Client |
| `internal/agent`, `cmd/cajex/daemon.go` | **Not touched** | attach uses F3's public RPCs only; `registerFeatures` needs no new line (merge rides on `worktree.Register`) |
| `internal/project`, `internal/job` | **Not touched** | |

---

## 3. New Classes / Modules

### 3.1 Contract additions — `worktree.proto`

```proto
service WorktreeService {
  // existing three RPCs …
  rpc MergeWorktree(MergeWorktreeRequest) returns (MergeWorktreeResponse);
  rpc DiffWorktree(DiffWorktreeRequest) returns (DiffWorktreeResponse);
}
enum MergeOutcome {
  MERGE_OUTCOME_UNSPECIFIED = 0;
  MERGE_OUTCOME_MERGED = 1;
  MERGE_OUTCOME_CONFLICT = 2;
}
message MergeWorktreeRequest { string worktree_id = 1; string message = 2; bool remove = 3; }
message MergeWorktreeResponse {
  MergeOutcome outcome = 1;
  string base_branch = 2;
  string merged_commit = 3;               // full commit id; empty on conflict
  repeated string conflicting_paths = 4;  // sorted, unique; empty when merged
  bool removed = 5;                       // true only when merged and removal asked and done
}
message DiffWorktreeRequest { string worktree_id = 1; }
message FileChange { string path = 1; int32 added_lines = 2; int32 removed_lines = 3; bool binary = 4; }
message DiffWorktreeResponse { repeated FileChange files = 1; }
```

A conflict is a **successful response** with `MERGE_OUTCOME_CONFLICT` (PRD: a conflict is an answer, not a refusal).

### 3.2 `internal/worktree/` additions

| Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `WorktreeDomain.MergeMessage(given string) string` | Domain | trimmed `given` if non-empty, else `Merge work of <owner> (<branch>)` | US-01 |
| `MergeTreeVo` (`domain.go`) | VO | `NewMergeTreeVo(treeID string, conflictingPaths []string)` sorts + dedupes; `TreeID()`, `ConflictingPaths()`, `HasConflicts()` | US-02 |
| `BranchTipVo` (`domain.go`) | VO | `CommitID`, `TreeID` of a branch tip; `AlreadyContains(merge MergeTreeVo) bool` = tree ids equal → nothing to merge | US-01 |
| `MergeWorktreeDto` | DTO | `WorktreeID`, `Message`, `Remove` | US-01/04 |
| `MergeResultDto` | DTO | `Outcome MergeOutcome` (`MergeOutcomeMerged` / `MergeOutcomeConflict`), `BaseBranch`, `MergedCommitID`, `ConflictingPaths []string`, `Removed bool` | US-01/02/04 |
| `CommitTreeDto` | DTO (proxy input) | `RepositoryPath`, `TreeID`, `ParentCommitID`, `Message` | US-01 |
| `FileChangeDto` | DTO | `Path`, `AddedLines`, `RemovedLines int`, `Binary bool` | US-05 |
| `WorktreeUseCase.Merge(ctx, MergeWorktreeDto) (MergeResultDto, error)` | UseCase | flow §5 | US-01..04 |
| `WorktreeUseCase.Diff(ctx, worktreeID) ([]FileChangeDto, error)` | UseCase | `FindByID` → `BranchExists(base)` else `ErrBaseBranchNotFound` → `proxy.DiffStat(repo, base, branch)` | US-05 |
| `WorktreeUseCase.removeLocked(ctx, WorktreeDomain) error` | private helper | the existing remove sequence (`RemoveWorktree` → `DeleteBranch` → `repository.Delete`) without locking; used by `Remove` and `Merge` (2 callers → allowed) | US-04 |
| `Handler.MergeWorktree`, `Handler.DiffWorktree` | Delivery | proto ↔ DTO; `MergeResultDto.ToProto()`, `FileChangeDto.ToProto()` in `delivery.go` | US-06 |

### 3.3 New `IWorktreeProxy` methods (implemented in `git.WorktreeProxy`)

| Method | git | Notes |
| :--- | :--- | :--- |
| `BranchTip(ctx, repo, branch) (BranchTipVo, error)` | `rev-parse --verify --end-of-options <b>^{commit}` and `<b>^{tree}` | |
| `MergeTree(ctx, repo, baseRevision, branch) (MergeTreeVo, error)` | `merge-tree --write-tree --name-only --no-messages -z <base tip commit> <branch>` | exit 0 → clean (tree id only); exit 1 → conflict: first NUL field is the tree id, following fields are conflicting paths; other exit → error. Writes objects only; no ref / index / file touched |
| `CommitTree(ctx, CommitTreeDto) (string, error)` | `commit-tree <tree> -p <parent> -F -` (message on stdin) | author/committer = repository config |
| `CheckoutOfBranch(ctx, repo, branch) (path string, found bool, err error)` | `worktree list --porcelain -z`: the entry whose `branch refs/heads/<b>` matches (main folder included; `prunable` entries whose folder is missing are skipped) | |
| `HasUncommittedTrackedChanges(ctx, checkout) (bool, error)` | `status --porcelain --untracked-files=no` non-empty | |
| `FastForwardCheckout(ctx, checkout, commitID) error` | `-C <checkout> merge --ff-only --no-edit <commit>` | stderr "would be overwritten" → `ErrUntrackedFileWouldBeOverwritten`; "Not possible to fast-forward" → `ErrBaseBranchMoved`; git aborts before changing anything in both cases |
| `UpdateBranch(ctx, repo, branch, newCommitID, oldCommitID) error` | `update-ref refs/heads/<b> <new> <old>` | CAS failure (tip ≠ old) → `ErrBaseBranchMoved` |
| `DiffStat(ctx, repo, baseBranch, branch) ([]FileChangeDto, error)` | `diff --numstat -z --no-renames <base>...<branch>` | `-\t-\t` → `Binary: true`, 0/0; ordered as git prints (path order) |

All git commands run with `LC_ALL=C` so stderr classification is locale-independent (review R1-2). Branch names come only from our own records (`cajex/<slug>`, base validated at create), still passed after
`--end-of-options` / as revisions, never through a shell.

### 3.4 `internal/attach/` (package `attach`)

| File / Name | Kind | Responsibility | Satisfies |
| :--- | :--- | :--- | :--- |
| `domain.go` `KeystrokeFilterDomain` | Domain | `NewKeystrokeFilterDomain()` (detach byte `0x1d`, ctrl+]); `Filter(p []byte) (forward []byte, detached bool)` — bytes before the first detach byte are forwarded, the rest dropped | US-08 |
| `domain.go` `TerminalSizeVo` | VO | `Columns`, `Rows uint16` | US-07 |
| `domain.go` sentinels | errors | §7 | US-08 |
| `dto.go` `AttachDto` | DTO | `AgentID` | |
| `dto.go` `AgentStateDto` | DTO | `Exited bool`, `ExitCode *int` | US-08 |
| `dto.go` `AttachResultDto` | DTO | `Ending AttachEnding` (`AttachEndingDetached` / `AttachEndingAgentExited` / `AttachEndingInterrupted`), `ExitCode *int` | US-08 |
| `repository.go` `ITerminalProxy` | Interface | `IsTerminal() bool`; `MakeRaw() (restore func() error, err error)`; `Size() (TerminalSizeVo, error)`; `Resizes(ctx) <-chan TerminalSizeVo` (one value per SIGWINCH, closed when ctx ends); `Read(p) (int, error)` (stdin); `Write(p) (int, error)` (stdout) | US-07/08 |
| `repository.go` `IAgentSessionProxy` | Interface | `Describe(ctx, agentID) (AgentStateDto, error)`; `Watch(ctx, agentID) (IOutputStream, error)`; `SendInput(ctx, agentID, data) error`; `Resize(ctx, agentID, TerminalSizeVo) error`. Errors: unknown → `ErrAgentNotFound`, unreachable → `ErrDaemonUnreachable`, agent not running → `ErrAgentNotRunning` | US-07/08 |
| `repository.go` `IOutputStream` | Interface | `Receive() ([]byte, error)` — `io.EOF` when the agent's output ended normally; `Close() error` | US-07/08 |
| `repository_mock.go` | Mocks | `MockTerminalProxy`, `MockAgentSessionProxy`, `MockOutputStream` | tests |
| `usecase.go` `AttachUseCase` | UseCase | `NewAttachUseCase(terminal ITerminalProxy, sessions IAgentSessionProxy)`; `Attach(ctx, AttachDto) (AttachResultDto, error)` — flow §5 | US-07/08/09 |

### 3.5 Infrastructure

| Name | Responsibility |
| :--- | :--- |
| `terminal.TerminalProxy` | `NewTerminalProxy(input *os.File, output *os.File)`; `term.IsTerminal`, `term.MakeRaw`/`term.Restore`, `term.GetSize(input fd)`; `Resizes` via `signal.Notify(SIGWINCH)` + `GetSize`. Restore is idempotent |
| `daemonclient.AgentSessionProxy` | `NewAgentSessionProxy(httpClient connect.HTTPClient, baseURL string)`; `Describe` = `GetAgent` (status exited → `Exited`, `ExitCode` when set); `Watch` = `StreamOutput` wrapped as `IOutputStream` (stream end without error → `io.EOF`); `SendInput`, `ResizeAgent`. Error mapping: Connect `not_found` → `attach.ErrAgentNotFound`; `unavailable` or `*net.OpError` → `attach.ErrDaemonUnreachable`; `failed_precondition` on input/resize → `attach.ErrAgentNotRunning`; others unchanged |

### 3.6 CLI

**`cajex worktree merge <id> [--message <text>] [--remove] [--home <dir>]`** (interspersed flags as existing):
- merged: `merged <id> into <base> as <12-char commit>`; if removed also `removed <id>`; exit 0.
- conflict: stdout `conflict: nothing was merged` then one path per line; exit 1.
- refusal/unreachable: same handling as existing worktree commands (`cajex worktree: <message>` / `cannot reach the cajex daemon at <socket>`), exit 1.

**`cajex worktree diff <id> [--home <dir>]`**: per file `<added>\t<removed>\t<path>` (binary `-\t-\t<path>`), then
`<n> file(s) changed, <a> insertion(s)(+), <d> deletion(s)(-)` with git's singular/plural (`1 file changed`,
`3 insertions(+)`, `0 deletions(-)`, `1 insertion(+)`); no files → no output; exit 0. Usage text lists merge/diff.

**`cajex attach <agent-id> [--home <dir>]`** (`cmd/cajex/attach.go`):
- no / extra positional → stderr `usage: cajex attach <agent-id> [--home <dir>]`, exit 2.
- `ctx := signal.NotifyContext(SIGINT, SIGTERM, SIGHUP)`; builds `TerminalProxy(os.Stdin, os.Stdout)` +
  `AgentSessionProxy(uds.NewHTTPClient(socket), "http://cajex")`; runs `Attach`.
- After `Attach` returns (terminal already restored) prints to stderr on a new line (`\r\n` first):
  detached → `detached from agent <id>; it keeps running` (0); agent exited → `agent <id> exited with code <n>` or
  `agent <id> exited` without a code (0); interrupted → `cajex attach: interrupted; agent <id> keeps running` (1);
  `ErrNotATerminal` → `cajex attach: standard input is not a terminal` (1); `ErrAgentNotFound` → `cajex attach: agent not found` (1);
  `ErrDaemonUnreachable` → `cajex attach: cannot reach the cajex daemon at <socket>` (1);
  `ErrConnectionLost` → `cajex attach: connection to the cajex daemon was lost` (1); other → `cajex attach: <err>` (1).

---

## 4. Modified Components

| Component | Current role | Change |
| :--- | :--- | :--- |
| `WorktreeUseCase.Remove` | remove under lock | body after the dirty check moves to `removeLocked`; behaviour unchanged |
| `domainerror.Error` | sentinel with fixed message | add private `cause *Error`; `WithDetail(detail) *Error` returns `&Error{Kind, message: e.message + ": " + detail, cause: e}`; `Unwrap() error` returns `cause` (nil-safe) so `errors.Is(err, ErrX)` holds and the interceptor exposes the detailed message |
| `cmd/cajex/main.go` | stub for attach | dispatch `attach`; usage line `attach    attach the terminal to an agent` |

---

## 5. Flows

### Merge (`WorktreeUseCase.Merge`)

1. `FindByID` → domain; `lock(repositoryPath)` for the whole merge (incl. removal).
2. If `PathExists(checkout)` and `HasUncommittedChanges(checkout)` → `ErrWorktreeHasUncommittedChanges`.
3. `BranchExists(base)` false → `ErrBaseBranchNotFound`.
4. `tip := BranchTip(repo, base)` — read **once**; the dry run, the parent and the compare-and-swap all use this commit
   (review R1-1: a later read could silently revert work committed to the base meanwhile).
5. `merge := MergeTree(repo, tip.CommitID(), branch)`; `HasConflicts()` → return `{Outcome: Conflict, BaseBranch, ConflictingPaths}`
   (nothing changed; no removal). `tip.AlreadyContains(merge)` → `ErrNothingToMerge`.
6. `folder, open := CheckoutOfBranch(repo, base)`; open and `HasUncommittedTrackedChanges(folder)` →
   `ErrBaseCheckoutHasUncommittedChanges.WithDetail(folder)`.
7. `commit := CommitTree({repo, merge.TreeID(), tip.CommitID, domain.MergeMessage(dto.Message)})` (dangling until a ref points at it — harmless).
8. open → `FastForwardCheckout(folder, commit)`; else `UpdateBranch(repo, base, commit, tip.CommitID)`.
   (Both refuse if the base moved after step 5 → `ErrBaseBranchMoved`; nothing changed.)
9. `dto.Remove` → `removeLocked(domain)`; failure → return `ErrMergedButNotRemoved.WithDetail(<commit 12>)` joined with cause
   (the merge stands). Success → `Removed: true`.
10. Return `{Outcome: Merged, BaseBranch, MergedCommitID: commit}`.

### Attach (`AttachUseCase.Attach`)

1. `!terminal.IsTerminal()` → `ErrNotATerminal`.
2. `state := sessions.Describe(agentID)` (errors pass through: not found / unreachable).
3. `restore := terminal.MakeRaw()`; `defer restore()` — **every** return path after this restores (also panics, via defer).
4. `ctx, cancel := context.WithCancel(ctx)`; `defer cancel()`.
5. `stream := sessions.Watch(ctx, agentID)`.
6. If `!state.Exited`: `size := terminal.Size()` → `sessions.Resize` (`ErrAgentNotRunning` ignored).
7. Goroutines (all end when `ctx` is cancelled):
   - **output:** `Receive` → `terminal.Write` until error; sends the error on `outputEnded`.
   - **input:** `terminal.Read` → `filter.Filter` → non-empty forward → `SendInput` (`ErrAgentNotRunning` ignored);
     `detached` → signal `detached`. A read error (stdin closed) just ends the goroutine.
   - **resize:** for each size from `terminal.Resizes(ctx)` → `sessions.Resize` (errors ignored).
8. `select`: `detached` → `{Detached}`; `outputEnded` with `io.EOF` → `Describe` again (background ctx) →
   `{AgentExited, ExitCode}`; `outputEnded` other error → `ErrConnectionLost`; `ctx.Done()` (signal) → `{Interrupted}`.
9. `cancel()`, `stream.Close()`, restore (deferred). The blocked stdin `Read` goroutine is abandoned (the CLI exits right after).

Several attached clients: each is an independent watcher + input sender on the daemon (F3 fan-out); no coordination needed.
Size: last resize wins.

---

## 6. Extensibility & Handoff Notes

- **Most likely next requirements:** (a) F8 TUI merge action and attach pane, (b) F5 "merge ready" report → merge,
  (c) worktree sync/rebase, (d) conflict-resolver agent.
- **Where they land:** (a) TUI calls `WorktreeService.MergeWorktree/DiffWorktree`; for attach it reuses
  `IAgentSessionProxy` + `KeystrokeFilterDomain` with its own `ITerminalProxy`-like view (the use case doesn't know
  stdin). (b) F5 defines its own consumer interface over `WorktreeUseCase.Merge`. (c) new `IWorktreeProxy` methods +
  a `Sync` use-case method reusing `MergeTree`/`CheckoutOfBranch`. (d) consumes `ConflictingPaths`.
- **Do not hardcode:** the detach byte lives only in `KeystrokeFilterDomain`; the default message format only in `MergeMessage`.
- **Known debt:** merge refuses when the base folder has staged-only changes (counted as uncommitted, by design); a dangling
  commit object remains if step 8 refuses (git GC cleans it); attach does not translate keyboard protocols that encode
  ctrl+] differently (kitty CSI-u).

---

## 7. Behavior Details

### Sentinels

| Sentinel | Package | Kind | Message |
| :--- | :--- | :--- | :--- |
| `ErrNothingToMerge` | worktree | FailedPrecondition | `nothing to merge` |
| `ErrBaseCheckoutHasUncommittedChanges` | worktree | FailedPrecondition | `base branch is checked out with uncommitted changes` (+ `: <folder>` via `WithDetail`) |
| `ErrUntrackedFileWouldBeOverwritten` | worktree | FailedPrecondition | `merge would overwrite untracked files in the base branch folder` |
| `ErrBaseBranchMoved` | worktree | FailedPrecondition | `base branch moved during the merge; try again` |
| `ErrMergedButNotRemoved` | worktree | FailedPrecondition | `merged but the worktree could not be removed` (+ `: <commit>`) |
| (existing) `ErrWorktreeHasUncommittedChanges`, `ErrBaseBranchNotFound`, `ErrWorktreeNotFound` | worktree | | reused |
| `ErrNotATerminal` | attach | InvalidArgument | `standard input is not a terminal` |
| `ErrAgentNotFound` | attach | NotFound | `agent not found` |
| `ErrAgentNotRunning` | attach | FailedPrecondition | `agent is not running` |
| `ErrDaemonUnreachable` | attach | FailedPrecondition | `cannot reach the cajex daemon` |
| `ErrConnectionLost` | attach | FailedPrecondition | `connection to the cajex daemon was lost` |
| `ErrTerminalWriteFailed` | attach | FailedPrecondition | `cannot write to the terminal` (review R1-3) |

### Notes for ac-agent (public surface only)

- Merge/diff: drive `worktreev1connect.WorktreeServiceClient` (`MergeWorktree`, `DiffWorktree`) and `RunCLI`
  (`worktree merge|diff`). Make commits in the worktree folder with `git -C <checkout_path> …`. Verify with
  `git rev-parse`, `git log --format=%P/%s`, `git status --porcelain`, `git ls-tree`. To open the base branch in another
  Worktree: put the repository folder on `develop` (`git switch -c develop`), then `git -C <B> switch main`.
  Conflict scenario: change `shared.txt` line 1 on `main` (repository folder) and in the worktree, commit both.
- Merge outcome on the wire: `outcome` enum, `merged_commit` full id, `conflicting_paths`, `removed`. Refusals are
  Connect `failed_precondition` (nothing to merge, uncommitted, untracked overwrite), `not_found` (worktree, base branch).
- Attach: run `cajex attach` under a PTY. The harness gains (ac-agent writes it; may import `github.com/creack/pty` and
  `golang.org/x/term` besides the existing allow-list):
  `StartCLIInPTY(t, env []string, columns, rows uint16, args ...string) *PTYSession` — `pty.Open()`, child gets the tty as
  stdin/stdout/stderr with `Setsid`+`Setctty`, the test keeps master **and** tty; methods `Write(s)`,
  `WaitFor(t, substring, timeout)` (accumulating reader on master), `Resize(cols, rows)` (`pty.Setsize` on master →
  kernel SIGWINCH), `Signal(sig)`, `Wait(t) (exitCode int)`, `TerminalState()` (`term.GetState(tty fd)` snapshot;
  compare before/after to prove restore — or `stty -g` on the tty).
- Agents for attach scenarios (started via `AgentService.StartAgent`): echoing → `cat`; size reporter →
  `sh -c 'while read l; do stty size; done'`; ctrl+c → `sleep 300` (raw ctrl+c byte `\x03` → agent's PTY → SIGINT);
  exit code 3 → `sh -c 'read l; exit 3'`. Detach byte `\x1d`.
- Not-a-terminal: `RunCLI` (stdin not a tty) → exit 1, stderr contains `standard input is not a terminal`.
- Lost daemon: `d.Kill(t)` while attached → exit 1, `connection to the cajex daemon was lost`.

---

## 8. Traceability

| PRD Scenario | Fulfilled by |
| :--- | :--- |
| A clean Worktree is merged as one change with the given message | `Merge` steps 4–8, `CommitTree` (single parent), `UpdateBranch` |
| Without a message the merged change names the owner | `WorktreeDomain.MergeMessage` |
| Work added to the Base Branch meanwhile is kept | `MergeTree` (3-way on current base tip), `CommitTree` parent = tip |
| A Worktree with nothing new is refused | `BranchTipVo.AlreadyContains` → `ErrNothingToMerge` |
| A Worktree merged once has nothing new the second time | same (merge-tree result equals base tree) |
| A Worktree with unsaved edits is refused | `Merge` step 2, `HasUncommittedChanges` |
| A Worktree with a new untracked file is refused | same (porcelain includes untracked) |
| A deleted Base Branch is refused | `Merge` step 3 → `ErrBaseBranchNotFound` |
| An unknown Worktree cannot be merged | `FindByID` → `ErrWorktreeNotFound` |
| A conflict changes nothing and lists the file | `MergeTree` exit 1 → `MergeTreeVo.HasConflicts`, step 4 returns before any write |
| Every conflicting file is listed | `MergeTreeVo` paths (sorted, unique) |
| A conflict never removes the Worktree | step 4 returns before step 9 |
| The repository folder shows the merge when the Base Branch is open there | `CheckoutOfBranch` + `FastForwardCheckout` |
| Unsaved edits in an open folder block the merge | `HasUncommittedTrackedChanges` → `ErrBaseCheckoutHasUncommittedChanges.WithDetail(folder)`, `domainerror.WithDetail` |
| An untracked file in an open folder that the merge does not touch is kept | `--untracked-files=no` check; ff-only keeps untracked files |
| An untracked file the merge would overwrite blocks the merge | `FastForwardCheckout` → `ErrUntrackedFileWouldBeOverwritten` (git aborts first) |
| A Base Branch open nowhere is merged without touching other folders | `CheckoutOfBranch` not found → `UpdateBranch` |
| A Base Branch open in another Worktree is kept in step there | `CheckoutOfBranch` (any worktree entry) + `FastForwardCheckout` |
| A merged Worktree is removed when asked | step 9 `removeLocked`, `Removed: true` |
| A merged Worktree stays without removal | step 9 skipped |
| The summary lists each changed file with lines added and removed | `Diff`, `DiffStat` numstat |
| A Worktree with no saved work has an empty summary | `DiffStat` empty |
| Work added to the Base Branch meanwhile is not in the summary | three-dot `base...branch` |
| An unknown Worktree has no summary | `FindByID` → `ErrWorktreeNotFound` |
| The merge command reports the merged change | `runWorktree merge` |
| The merge command removes the Worktree when asked | `runWorktree merge --remove` |
| The merge command lists conflicts | `runWorktree merge` conflict output, exit 1 |
| The merge command shows a refusal | existing worktree error mapping |
| The diff command shows the summary | `runWorktree diff` |
| The merge command without an identifier shows the usage | `runWorktree` usage, exit 2 |
| Attach shows the agent's recent output | `AttachUseCase` output goroutine over `Watch` (F3 replay) |
| Keystrokes reach the agent | input goroutine → `KeystrokeFilterDomain` → `SendInput` |
| The agent takes the size of the attaching window | step 6 `Size` → `Resize` |
| A resized window resizes the agent | `TerminalProxy.Resizes` (SIGWINCH) → `Resize` |
| ctrl+c goes to the agent, not to attach | raw mode (no ISIG) → byte forwarded; agent exit → `AgentExited` |
| ctrl+] detaches and the agent keeps running | `KeystrokeFilterDomain` → `Detached`; restore deferred; no stop call exists |
| Attach ends when the agent exits | stream `io.EOF` → `Describe` → `AgentExited` + code |
| Attaching to an exited agent shows its output and the exit note | `Describe` exited → no resize; `Watch` replays then EOF |
| A lost Daemon ends attach | stream error ≠ EOF → `ErrConnectionLost`, restore deferred |
| Attach told to quit restores the terminal and leaves the agent running | `signal.NotifyContext` → `Interrupted`, restore deferred |
| Attaching to an unknown agent is refused | `Describe` → `ErrAgentNotFound` before raw mode |
| Attach without a Daemon is refused | `AgentSessionProxy` → `ErrDaemonUnreachable` |
| Attach needs a terminal | `IsTerminal` → `ErrNotATerminal` |
| Attach without an agent shows the usage | `runAttach` usage, exit 2 |
| Two attached terminals see the same output | F3 watcher fan-out, one `Watch` per client |
| One terminal detaching leaves the other attached | detach only cancels that client's own stream |
