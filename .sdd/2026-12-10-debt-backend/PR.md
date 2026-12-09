# Backend debt sweep — PR

**Branch:** `cajex/debt-backend` · **Goal (owner):** zero technical debt in `internal/` and `cmd/`.
**Risk:** Medium (concurrency in the agent runtime and the Daemon's stop; git argument handling; clean-up deletes
branches). Every change is covered by unit tests; the acceptance suite runs unchanged.

## Summary

| # | Item | Outcome |
| :- | :--- | :--- |
| 1 | git option hardening | **Fixed.** `diff`, `merge-base`, `merge-tree`, `commit-tree`, `merge`, `update-ref`, `cat-file` take every revision after `--end-of-options`; the change proxy's diff keeps options (`--cached`) and revisions apart. The ad-hoc "starts with a dash" check is gone. Test: an option-shaped revision (`--output=<file>`) is refused and writes nothing, for every ref-taking call. |
| 2 | GORM struct filters drop zero values | **Fixed.** Message and agent-worktree repositories (and `AgentRepository.FindAll`) name their columns; an empty project / recipient / agent / worktree id is refused with `sqlite.ErrEmptyIdentifier` instead of matching every row. |
| 3 | Shutdown budgets; shells opened while stopping | **Fixed.** `stopStages`: agents (3 s) and Terminals (2 s hang-up grace + 1 s) stop side by side, each with its own context, then the change snapshots go; with programs that end when forced the stop takes about 5 s (the acceptance harness's bound), and every wait after a forced end is bounded. `ShellUseCase` refuses opens once `StopAll` begins (`ErrDaemonStopping`) and waits for opens in flight. |
| 4 | Spawn during shutdown removes a live agent's worktree | **Fixed.** `AgentUseCase.Start` returns the agent it launched even when the Daemon began stopping meanwhile (`StopAll` waits for in-flight starts and stops it), so `SpawnAgent` never removes the worktree it cut under a live agent. A start that fails after its program ran waits for that program to end before reporting. |
| 5 | Stop on a starting agent | **Fixed** (#23's `starting` map only served authorization). `Stop` waits for an agent whose first record is still being written, or that is recorded as running but not registered yet, and stops it once live (bounded by the grace period if its record never settles). |
| 6 | DB writes under the agent mutex | **Fixed.** `orderedRecords` stages each agent state (numbered) under the mutex and writes it after; a write that finds a later state of the same agent already stored is skipped. The exit is recorded before the agent leaves the live set. |
| 7 | Size limits on messages / result summaries | Message bodies were already limited (64 KiB, #6). **Fixed** for summaries: `ResultSummaryVo` refuses a summary over 48 KiB before anything is looked at; both refusals name the size and the limit. |
| 8 | Spawn options split with `strings.Fields` | **Fixed.** The TUI's shell-word grammar moved to `internal/utilities/shellwords` (pure parser; TUI and Daemon both use it). Options a shell could not split stop the Daemon at start (exit 2). |
| 9 | Rule violations | **Fixed.** `change`: `fileDomain` → `ViewedMarksDomain.ChangedFile`, `toGit` → `ChangeQueryDto.ToGit` in `dto.go`, eight free functions → `tokenList`, `tokenCharacter`, `LinePairingDomain`. `shell`: `newShellID` → `NewShellDomain` makes its identity, `notRunningWhenGone` → `liveShell.write/resize`, the token variable is `agent.EnvironmentToken` (moved from orchestrator; shell and orchestrator both import agent). `IWorktreeManager` → `IWorktreeProvisioner` + `IWorktreeChangeCounter` per debt-docs' naming rule (confirmed by message). `IAgentRunner`, `IProjectReader`, `IAgentLaunchPreparer`, `IWorktreeLister`, `IWorktreeReader`, `IAgentPresenceReader` already comply. New interfaces: `IWorktreeRemovalListener`, `IProjectLister`. |
| 10 | Oversized files | **Fixed.** `agent/domain.go` → + `spawn_queue_domain.go`, `scrollback_domain.go`; `agent/usecase.go` → + `stop_usecase.go`, `freeze_usecase.go`, `query_usecase.go`, `terminal_usecase.go`, `ordered_records.go`; `change/domain.go` → + `file_diff_domain.go`, `changed_words_domain.go`; `orchestrator/domain.go` → + `token_domain.go`, `spawn_domain.go`, `message_domain.go`, `launch_files_domain.go`; `worktree/usecase.go` → + `merge_usecase.go`, `garbage_collection_usecase.go`. Tests follow. Convention added to the architecture rule. |
| 11 | Lifecycle known debt | **Fixed.** Stale `AgentWorktree` links are deleted when their worktree is gone (`IWorktreeRemovalListener`). Branches left by older clean-ups are reclaimed by `CollectGarbage` (only when no record owns them, they are checked out nowhere and the default branch already holds their content). |
| 12 | Load-only flakes | **Fixed.** Queue hand-off test: same fix as #22 (updates in any order), plus it now waits for the launch-file release that follows the exit record. pty output loss: fixed by #22 (verified under load, 40×). Two races between new tests and the code they watch were found under load and made deterministic. After rebasing on #22: `go test -race -count=20 -p 8` with six CPU-burning loops passes for agent, pty, shell, orchestrator, worktree and cmd/cajex; the whole `./internal/...` passed the same run before the last fixes except those two (now fixed). |
| 13 | Everything else | `job` uses `cmp.Or`; `AgentDto.ToProto`, `ChangedSectionDto.ToProto` replace free converters; an unreadable git change count is an error; every sub-command finds the user's home the same way (`userHomeFolder`, falling back to the account's home when `$HOME` is unset); the remaining deliberate ignores say why; a misplaced doc comment in `shell` fixed. |

## Decisions (made autonomously; recorded in the affected SDD docs)

1. **A start in flight is not refused** (item 4): refusing it after its program ran forced the caller to undo things
   under a live agent. The agent is returned and the Daemon's `StopAll` stops it. (`agent-runtime/ARCH.md`.)
2. **Daemon stop budgets** (item 3): agents keep a 3 s forced-end budget instead of their 5 s per-Stop grace, so the
   stop stays around the 5 s the harness (and a supervising TUI) allow; Terminals get their full 2 s hang-up grace
   in parallel. (`agent-runtime/ARCH.md`.)
3. **Ordering without the lock** (item 6): skip-stale per-agent writes rather than a global write queue — no goroutine,
   no agent waits for another, and an older state can never overwrite a newer one.
4. **US-04 after deleting links** (item 11): a *spawned* agent works in the project folder or a worktree, so a spawned
   agent outside both lost its worktree → still "that agent's worktree no longer exists". (`daemon-lifecycle/ARCH.md`.)
5. **Left branches are judged against the default branch** (item 11): their original base is unknown; anything not
   provably on the default branch is kept. (`daemon-lifecycle/ARCH.md`.)
6. **Summary limit 48 KiB** (item 7): leaves room for the report's heading and counts inside the 64 KiB message body.
7. **`shellwords` lives in `internal/utilities/`** (item 8): a pure, stateless parser with no domain data — exactly what
   the code-style rule allows there; the TUI may import `internal/utilities`. (`orchestrator-mcp/ARCH.md`.)

## Testing

- `go build ./...`, `go vet ./...`, `go test -race ./...`
- `go test -race -count=20 -p 8` (agent, pty, shell, orchestrator, worktree, cmd/cajex; earlier the whole `./internal/...`) with six CPU-burning loops running alongside
- `golangci-lint run ./...` with the repository's `.golangci.yml` (v2.15.0): 0 issues; `gosec -exclude-generated -tests=false ./...`: 0 issues
- `go vet -tags acceptance ./test/acceptance/...`, `go test -tags acceptance ./test/acceptance/...`: pass
- `govulncheck ./...`: no vulnerabilities
- Independent review: 3 rounds, final PASS (`REVIEW-REPORT.md`)

## How to revert

One squashed commit: `git revert <sha>`. No schema change (no new columns; `DeleteByWorktreeID` only deletes rows).

## Where to look first

1. `internal/agent/ordered_records.go`, `usecase.go` (`Start`, `launch`), `stop_usecase.go` — concurrency.
2. `cmd/cajex/daemon.go` `stopStages` and `internal/shell/usecase.go` `Open` / `StopAll`.
3. `internal/worktree/garbage_collection_usecase.go` step 2 — deletes branches.
4. `internal/infrastructure/git/worktree_proxy.go` / `worktree_change_proxy.go` — `--end-of-options`.
