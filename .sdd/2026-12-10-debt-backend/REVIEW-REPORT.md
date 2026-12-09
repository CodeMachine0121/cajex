# Review Report — 2026-12-10-debt-backend

Independent review (`/review`: integration/bug pass + security pass) by a fresh Claude Opus 5.5 subagent that saw only
the branch diff, `.sdd/REVIEW.md`, CLAUDE.md, `.claude/rules/` and the affected ARCH docs. Three rounds (the maximum).

| Round | Scope | Verdict | Important | Nit | Pre-existing | Resolution |
| :- | :--- | :--- | :- | :- | :- | :--- |
| 1 | `origin/main...c37dc4d` (whole branch) | PASS | 0 | 5 | 2 | all 7 fixed in `0f2286d` |
| 2 | `c37dc4d..0f2286d` (the fixes) | FAIL | 1 | 1 | 0 | both fixed in `5ce3b30` |
| 3 | `0f2286d..5ce3b30` | **PASS** | 0 | 0 | 0 | — |

Final verdict: **PASS** at `5ce3b30` (later commits are rebase-only plus this report).

## Resolutions

- R1 Nit 1 (stop budget claim) — the comments and agent-runtime ARCH now state what is bounded: the forced end, then
  bounded drains (agent output ≤ 2 s, forced Terminal ≤ 3 s).
- R1 Nit 2 (Stop slow on a stale record) — a record that says running for an agent neither live nor launching is
  reported at once (re-read).
- R1 Nit 3 (empty worktree id → Internal) — `WorktreeCutFor("")` is "no spawn cut it".
- R1 Nit 4 (listener context) — removal listeners run with `context.WithoutCancel`.
- R1 Nit 5 (shellwords wording) — neutral messages ("a quote is not closed", "the line ends with a backslash").
- R1 Pre-existing 1 (GC from a stale list) — each repository's worktrees are re-read under its lock.
- R1 Pre-existing 2 (failed queued stop leaves "queued") — the agent is restored to its line.
- R2 Important 1 (Stop missed an agent that just went live) — live and launching are read together after the record.
  Reviewer's deterministic repro passes `-race -count=20`; `TestAgentUseCase_Stop_WhileStarting` 50/50.
- R2 Nit 1 (restore by position) — restore by arrival number.

---


## Round 1 (verbatim)

### Review Report — 2026-12-10-debt-backend, round 1

- **Reviewed:** `origin/main...HEAD`, HEAD `c37dc4d` (the requested `82d09ff` plus one commit `c37dc4d` that only touches `.sdd/**`, which is an Ignore path, so the reviewed code is the same as at `82d09ff`). 96 files, +6210 / -4618. Working tree: only untracked `.sdd/2026-12-10-debt-backend/` (ignored path).
- **Reviewer:** Claude Opus 5.5 (fresh context, read-only). Inputs: the diff, `.sdd/REVIEW.md`, CLAUDE.md + `.claude/rules/`, the three affected ARCH.md files, and the surrounding source. PRD / BRIEF / CONTRACT were not read.
- **Checks run:** `go build ./...` OK, `go vet ./...` OK; `go test -race -count=1` on `internal/agent`, `internal/shell`, `internal/orchestrator`, `internal/worktree`, `internal/utilities/shellwords`, `internal/infrastructure/sqlite` all pass; `go test -race -run 'TestStopStages|TestUserHomeFolder' ./cmd/cajex` passes. I ran every `--end-of-options` invocation in the diff by hand against real git 2.50.1 (merge-base, diff `A...B`, diff `--cached … -- path`, cat-file blob, merge-tree `--write-tree`, commit-tree, update-ref): all accepted.
- **Ceiling:** `sec_scan.py` (defaults) ran no SARIF scanner (none configured). KEV data fresh 2026-12-10, 0 candidates, 0 outside-diff candidates. I also ran `gosec -quiet` by hand over the changed packages (no findings). No dependency change (`go.mod`/`go.sum` untouched), so I did not run govulncheck. The manual security pass was done as well.

## Verdict: PASS (0 Important)

## Important

None.

## Nit

1. **The "whole Daemon stop stays under 5 s" budget is not enforced.** Locations: `cmd/cajex/daemon.go:44-53` (the claim, repeated in agent-runtime ARCH.md), `internal/agent/stop_usecase.go:82-86`, `internal/agent/usecase.go:251-259`, `internal/shell/usecase.go:239-243`, `internal/agent/stop_usecase.go:104`, `internal/shell/usecase.go:315`.
   *Scenario:* an agent ignores SIGTERM, and a shell has a job that keeps the PTY open after SIGKILL. The agents hook reaches its 3 s ctx and sends Kill. It then waits on `<-live.done` with no bound, and the waiter can spend up to 2 × `drainWindow` (2 s) before it closes `done`. So the agents hook ends at about 5 s. The terminals hook waits 2 s of grace and then up to `drainWindow*3` (3 s), so it also ends at about 5 s. Its ctx (3 s) is ignored after the Kill. Stage 2 then adds up to 3 s for snapshots, which makes about 8 s in total. Also, `inFlight.Wait()` and `opening.Wait()` ignore the hook's ctx. Nothing breaks functionally: every wait is bounded, so there is no hang. But the documented bound is wrong. Either fix the doc or bound the post-Kill waits by the hook ctx.
2. **Stop on an agent whose store record is stale now waits out the whole grace period.** Location: `internal/agent/stop_usecase.go:20-59`.
   *Scenario:* an agent's exit write fails (only logged at `usecase.go:265`), so the store keeps `running` after the agent left `u.running`. Each `Stop(id)` then matches none of the switch cases. It polls every 5 ms until `giveUp` (stopGracePeriod, 5 s), then returns the stale `running` DTO. Before this diff the same call returned at once. The result is the same, but it is 5 s slower per call. A `starting/running/frozen` record that is neither live nor launching could return immediately.
3. **`sqlite.ErrEmptyIdentifier` is not a domain error, so it reaches clients as `Internal`.** Location: `internal/infrastructure/sqlite/store.go:18-20`, reached through `internal/authorization/usecase.go:53` → `OrchestratorUseCase.WorktreeCutFor` → `FindCutByWorktreeID("")`.
   *Scenario:* an agent calls RemoveWorktree or MergeWorktree with an empty `worktree_id`. The guard returns `Internal: record store: an empty identifier names no record` instead of `OutsideReach` / `NotFound`. This is a clear improvement in safety: before, the empty filter matched the first cut link of *any* project. But code-style.md asks that boundary errors be mapped to errors the domain can recognize. One fix is to have `WorktreeCutFor` treat `""` as "not found", or to wrap the error in a domainerror kind.
4. **The worktree-removal listener gets the request's ctx.** Location: `internal/worktree/usecase.go:235-237` → `internal/orchestrator/usecase.go:192-196`.
   *Scenario:* a client cancels RemoveWorktree just after the record is deleted. `DeleteByWorktreeID` then fails with `context canceled` and is only logged, so the links stay behind. Stale links are still checked when they are used, so nothing is wrong functionally. But the "links are deleted" promise in daemon-lifecycle ARCH §Known debt fails for no good reason. Passing `context.WithoutCancel(ctx)` would fix it, as `Create` already does at line 138.
5. **The shellwords refusal text names "the program" when the daemon is parsing `--spawn-args`.** Locations: `internal/utilities/shellwords/shellwords.go:14-15`, `internal/orchestrator/spawn_domain.go:81`.
   *Scenario:* `cajex daemon --spawn-args '--x "a'` prints `spawn options "--x \"a": the program has a quote that is not closed`. Those are options, not a program. The wording is cosmetic, but the package is now shared, so its messages should be neutral ("the line has a quote…").

## Pre-existing

1. **Clean-up step 1 works from a snapshot of records read outside the repository lock.** Location: `internal/worktree/garbage_collection_usecase.go:23, 77-86`. The logic moved here unchanged from the old `forgetVanishedLocked`.
   *Scenario:* a record is removed, and a new worktree for the same owner (same `cajex/<slug>` branch) is cut before GC takes the lock. GC then calls `forget` on the stale record and reaches `DeleteBranch(cajex/<slug>)` on the new worktree's branch. In practice git refuses `branch -D` on a checked-out branch, and the new branch has no unmerged work, so I found no data loss. The step should still re-read the records under the lock, as reclaim (step 2) now does.
2. **Stopping a queued agent whose stop record fails to write leaves the agent in limbo.** Location: `internal/agent/stop_usecase.go:35-46`. The same pattern exists on origin/main.
   *Scenario:* the agent has already left its queue and `MarkStoppedWhileQueued` lives only on a copy, so the store keeps `queued` until restart. Meanwhile `FindActive` keeps counting it, so `NamesWorkingIn` blocks removing its worktree.

## Focus areas checked with no finding

- **`orderedRecords`** (`internal/agent/ordered_records.go`). Writes are numbered under the use-case mutex and serialized per agent by `writeMutex`. An older write is skipped once a newer one is stored. `Update` is GORM `Save`, which upserts when no row matches. So if a later update (for example a queued agent dequeued by `startWaiting`) wins the race against the agent's `Create`, the row still exists and the late `Create` is skipped. No record is lost and no older state overwrites a newer one. A log is forgotten only under `o.mutex` with `pending == 0`, so no writer can still hold `writeMutex` then. There is no lock-order inversion: `writeMutex` is never held while `o.mutex` is acquired, except in the forget path, where nobody else can hold it. No caller writes while holding `u.mutex`.
- **`Start` / `launch` / `startWaiting` / `StopAll`.** Every `inFlight.Add` happens under `u.mutex` with `!stopping`, and `Wait` runs only after `stopping=true` under the same mutex, so the WaitGroup is not misused. An agent goes into `u.running` before `inFlight.Done`, so StopAll sees every start it accepted. Queued arrivals after stopping are refused. `startWaiting` returns once `stopping` is set. `launch` kills and reaps the program when its first write fails, and the deferred preparer `Release` removes the token files.
- **`Stop` on a starting agent.** It is bounded by `giveUp` and ctx. A failed launch returns not-found or start-failed.
- **Freeze / Thaw.** Pausing happens under the mutex. `launch` checks `IsFrozen` after it registers the agent, so an agent that starts during a freeze is still frozen.
- **Shell `Open` / `StopAll`.** `opening.Add` and the `stopping` check happen under the mutex, so no Add follows Wait. A shell whose open was accepted is registered before `Done`, so it cannot escape `closeAll`.
- **`stopStages`.** Each hook gets its own `context.WithTimeout`. Stages run one after another and hooks within a stage run in parallel. `sync.WaitGroup.Go` builds with the module's Go version.
- **GC reclaim.** It deletes only `cajex/*` branches that no record owns (records re-read under the lock), that are checked out nowhere, and whose merge into the *default* branch's tip changes nothing. So work that is not on the default branch is never deleted, and a reverted squash still counts as unmerged. `Create` holds the same lock key from `AddWorktree` through to the record insert. That key is git's real path, and `project.TopLevel` resolves symlinks too, so the keys match. I verified on macOS that `/tmp` resolves to `/private/tmp`. A repository without a default branch keeps every branch.
- **`--end-of-options`.** Every invocation that takes a revision has the marker before it: merge-base, diff, cat-file, merge-tree, commit-tree, merge `--ff-only`, update-ref, rev-parse `--verify`. `worktree add` uses `--`, and `branch -D` uses `--`. The minimum git is effectively 2.38 anyway, because `merge-tree --write-tree` needs it. All of these subcommands accept `--end-of-options` there. Removing the `-` prefix guard in `splitOffPoint` is safe: a base such as `-x` is now read as a revision, which fails and maps to `ErrBaseBranchNotFound`.
- **The sqlite empty-id refusal.** Every caller passes identifiers taken from token claims, from a resolved project, or from a stored record. The only empty input an outside caller can send is `worktree_id`, covered in Nit 3. Replacing struct-filter `Where` with explicit columns closes the zero-value-widens-the-filter hole.
- **Orchestrator `SpawnAgent` and `WorktreeRemoved`.** A spawned target outside the project folder with no listed worktree now gets `ErrSharedWorktreeGone`. A target the Developer started still gets `ErrNoWorktreeToShare`. A failed start or failed link removes only a worktree this spawn cut. The listener runs under the repository lock and only touches the link table, so it never calls back into worktree. `NewResultSummaryVo` at 48 KiB leaves room within the 64 KiB body limit.
- **The shellwords move.** The parser is the same code byte for byte. The TUI keeps `ErrEmptyProgram`. The Daemon now refuses options it cannot split, exiting with 2 at start.
- **Fail conditions in REVIEW.md.** No TCP listener, socket or home-permission change, SQL string, hand-written fake, entity logic, `FromXxx` converter or float money. Mocks embed `mock.Mock` and only call `m.Called`. No token is logged: `AgentLaunchPreparer` keeps the token in the environment and launch files, which are released on failure. Features do not import infrastructure. Proto types stay in `delivery.go`. `AgentDto.ToProto` follows the existing `DiffLineDto.ToProto` precedent.

## Spec gaps to add to PRD

None found.

## Dismissals

| Finding | Dismissed by | Reason |
|---|---|---|

REVIEW_PASS

## Round 2 (verbatim)

### Review Report: 2026-12-10-debt-backend, round 2

- **Reviewed:** `c37dc4d..0f2286d` (the round-1 fixes only). 16 files, +216 / -61. 2 of them are under `.sdd/**`, an Ignore path; I read them only to check the wording of Nit 1. Working tree: clean.
- **Reviewer:** Claude Opus 5.5, in a fresh context and read-only. Inputs: the diff, the round-1 report, `.sdd/REVIEW.md`, CLAUDE.md, `.claude/rules/`, and the surrounding source.
- **Checks run:**
  - `go build ./...` and `go vet ./internal/... ./cmd/...` both pass.
  - `go test -race` passes on `internal/worktree`, `internal/orchestrator` and `internal/utilities/...` (count=5 each), and on `TestAgentsPage_StartAndReview` in `tui`.
  - I ran `go test -race -count=20/30` on the changed agent tests. Every run passed except `TestAgentUseCase_Stop_WhileStarting`, which failed 3/20 and then 6/30. See Important 1.
  - I wrote a deterministic repro test in a scratch copy of the tree, not in the repo. It fails at HEAD and passes at `c37dc4d`.
- **Ceiling:** `sec_scan.py --base c37dc4d` found no SARIF scanner configured or installed. KEV data is fresh (2026-12-10). It reported 0 candidates and 0 outside-diff candidates. The diff changes no dependency. I also did the manual security pass and found nothing.

## Verdict: BLOCKED (1 Important)

## Round-1 findings: are they fixed?

| Round-1 finding | Status |
|---|---|
| Nit 1: the 5 s stop budget is not enforced | **Fixed (doc).** `cmd/cajex/daemon.go:44-46` and agent-runtime ARCH.md now state the real guarantee: about 5 s when programs end once forced, and every wait is bounded. |
| Nit 2: a stale `running` record makes Stop wait out the grace period | **Fixed, but the fix causes a regression.** See Important 1. |
| Nit 3: `ErrEmptyIdentifier` reaches clients as `Internal` | **Fixed.** `internal/orchestrator/usecase.go:71-74` turns `""` into "not found". `RequireWorktree` then returns `ErrOutsideReach` (`internal/authorization/usecase.go:57-59`). A test covers it. |
| Nit 4: the removal listener gets the request's ctx | **Fixed.** `internal/worktree/usecase.go:236-237` passes `context.WithoutCancel(ctx)`. A test cancels the caller's ctx and checks that the listener's ctx is still live. |
| Nit 5: the shellwords message says "the program" | **Fixed.** The messages are now neutral (`shellwords.go:14-15`). No other code or test still relies on the old text. |
| Pre-existing 1: GC step 1 works from a list read outside the lock | **Fixed.** `garbage_collection_usecase.go:54-59` reads the records again under the repository lock, and steps 1 and 2 both use that list. If the read fails, that repository is skipped and the error is joined. Tests cover both cases. |
| Pre-existing 2: a queued agent whose stop record fails to write is left in limbo | **Fixed.** `stop_usecase.go:47-57` puts the agent back in its line when the write fails (unless StopAll has already started), then calls `startWaiting`. One small ordering caveat is in Nit 1 below. |

## Important

1. **Stop can return without stopping an agent that became live while Stop was reading its record.** This regression comes from the round-1 Nit 2 fix.
   - **Location:** `internal/agent/stop_usecase.go:18-35`, together with `:72`.
   - **Why:** the new early return (`status != queued && !launching`) treats "neither launching nor live" as "stale". But Stop checks liveness in one critical section (`liveAgent`, line 18 or 72) and `launching` in another (line 23), with `FindByID` in between. In `launch` (`internal/agent/usecase.go:187-211`), the agent enters `u.running` and only then leaves `u.starting`, when the deferred cleanup runs as the function returns.
   - **Scenario:**
     1. An agent is starting: just started by `Start`, or just taken out of its line by `startWaiting`.
     2. Stop's `liveAgent` returns false because the first record is still being written.
     3. `launch` finishes its write. The agent goes into `u.running`, `launch` returns, and the agent leaves `u.starting`.
     4. Stop's `FindByID` returns `running`, and `launching` is now false.
     5. Stop returns the `running` DTO with no error and never signals the program. The agent keeps running after a Stop the user asked for.

     Before this diff, such a record matched no case, so the loop polled again, found the agent live, and stopped it.
   - **Evidence:**
     - The project's own `TestAgentUseCase_Stop_WhileStarting` now fails intermittently at HEAD, 3/20 and 6/30 with `-race`. It fails at `usecase_test.go:1138-1139`: Terminate was never sent and no exit record was written.
     - A deterministic repro passes at `c37dc4d` and fails at HEAD. In it, `Create` blocks until Stop's first `FindByID`. That `FindByID` releases `Create`, waits for `Start` to return, and then returns `running`. Stop returns `running`, and `liveAgent(id)` is still true afterwards.
   - **Fix direction:** after `FindByID`, read `u.running[id]` and `u.starting` in the same critical section. If the agent is live by then, leave the loop and stop it. This is sound because an agent always enters `running` before it leaves `starting`, and leaves `running` only after its exit is recorded. So a record that is neither live nor launching under that single lock really is stale. (The loop could also simply re-check `liveAgent` before returning early.)

## Nit

1. **A queued agent put back after a failed stop can lose its place to an agent that was behind it.**
   - **Location:** `internal/agent/spawn_queue_domain.go:91-95` (`Restore`), called from `stop_usecase.go:53`.
   - **Scenario:** the line is `[A, B, C]`. Stop B: `Take` returns position 2. While B's stop write fails, A's place frees and `startWaiting` starts A, so the line is `[C]`. `Restore(B, 2)` inserts at index `min(1, 1) = 1`, which gives `[C, B]`. B was ahead of C and is now behind it.
   - **Impact:** this happens only on a failed DB write and only affects queue fairness.
   - **Fix direction:** restore relative to the neighbour B had in front of it, or keep a per-agent enqueue sequence number. Either is cheap.

## Pre-existing

None new.

## Focus areas checked with no finding

- **Queued restore vs StopAll and startWaiting.**
  - `Take`, `stage`, `Restore` and the `stopping` check all run under `u.mutex`. If StopAll has already drained the lines, the agent is deliberately not put back. Its `queued` record is left for the next start's recovery, as the comment says. If StopAll runs after `Restore`, it drains the agent normally.
  - The stop is marked on `record.ToDomain()`, a separate copy, so the domain that goes back in line is unmodified.
  - The `go u.startWaiting` call adds to `inFlight` only while not stopping. When the line has no room it returns without touching the repository.
  - A second concurrent Stop on the same id finds nothing to `Take`, polls, and picks the agent up once it is back in line.
  - In `orderedRecords`, a failed write does not advance `stored`, so the next state of the agent (for example `running` after a dequeue) is still written.
- **`SpawnQueueDomain.Take` / `Restore`.** `Restore` clamps the index to `[0, len]` for any position (0, negative, or past the end). `Remove` keeps its contract. Neither touches the admitted count. Tests cover them.
- **GC re-read and the `forgotten` map.**
  - Every write to worktree records happens under the same per-repository lock: Create, Remove, Merge and base re-pointing. So `current`, minus `forgotten`, is exact for step 2.
  - A branch is marked `forgotten` only after `removeLocked` succeeds, and that path has already run `DeleteBranch`. A record whose branch could not be deleted stays "owned", so step 2 never reclaims it.
  - Base branches go stale in `current` after a parent is re-pointed, but `liveBaseLocked` reads the records again, so this is unchanged from before.
  - Skipping a repository whose re-read failed loses nothing: it is retried next round.
- **Test changes that replace mock `ExpectedCalls`.**
  - In `guardrails_test.go:167`, nothing calls the preparer between `startQueued` returning and `runningProcess.end()`.
  - In `guardrails_test.go:274`, the only background goroutine is `startWaiting` with no room in the line, and it never calls the repository.
  - So these direct field writes do not race in practice, and they passed `-race -count=20`. The `atomic.Bool` matchers in `TestAgentUseCase_Stop_WhileStarting` remove the old `Unset` race, which was the flake seen at `c37dc4d`. The test's remaining failures come from Important 1.
- **Fail conditions in REVIEW.md.** None hit. There is no new listener, SQL, fake, entity logic, `FromXxx` converter, logged token, or leftover subprocess on a normal Daemon stop. StopAll stops everything in `u.running` regardless of Important 1.

## Spec gaps to add to PRD

None.

## Dismissals

| Finding | Dismissed by | Reason |
|---|---|---|

REVIEW_FAIL

## Round 3 (verbatim)

### Review Report: 2026-12-10-debt-backend, round 3

- **Reviewed:** `0f2286d..5ce3b30`. 3 files changed, +55 / -21: `internal/agent/spawn_queue_domain.go`, `spawn_queue_domain_test.go` and `stop_usecase.go`. The working tree was clean.
- **Reviewer:** Claude Opus 5.5, read-only, in the same reviewer context as rounds 1 and 2. That context did not author any code.
- **Checks run:**
  - `go build ./...` and `go vet ./internal/agent/` both pass.
  - My round-2 deterministic repro, run at HEAD in a scratch copy (not added to the repo), now **passes** `-race -count=20`. It failed at `0f2286d` and passed at `c37dc4d`.
  - `go test -race -count=50 -run TestAgentUseCase_Stop_WhileStarting ./internal/agent/` passes 50 of 50. In round 2 it failed 3 of 20 and 6 of 30.
  - `go test -race -count=10 ./internal/agent/` (the whole package) passes.
- **Ceiling:** I did not run a separate security scan this round, because the diff touches only in-memory queue and stop logic, with no I/O, input parsing or dependency change. The round-2 scan ran no scanners and found 0 candidates; its KEV data was fresh as of 2026-12-10. I also did a manual security pass and found nothing.

## Verdict: PASS (0 Important)

## Round-2 findings: are they fixed?

| Round-2 finding | Status |
|---|---|
| Important 1: Stop could return without stopping an agent that became live while its record was read | **Fixed.** `stop_usecase.go:21-30` now reads the record first. It then checks `u.running[id]` and `u.starting` under one lock, and if the agent is live it breaks out of the loop and stops it. This is sound because of the ordering in `launch`: an agent enters `running` (usecase.go:211) before the deferred code removes it from `starting`, and it leaves `running` only after its exit is recorded. So an agent that is neither live nor launching after the read was also neither at the moment of the read. The `break` sits before the `switch`, so it leaves the `for` loop as intended, and it reuses the outer `live`/`found` variables (no shadowing). |
| Nit 1: Restore by numeric position could let a later agent overtake | **Fixed.** Each agent now gets an arrival number per project. `Restore` inserts the agent ahead of the first waiting agent with a larger arrival number, or at the end if there is none. |

## Important

None.

## Nit

None.

## Pre-existing

None new.

## Focus areas checked with no finding

- **Every change to `waiting` keeps `arrivals` in step:**
  - `Enqueue` gives the agent the next number.
  - `NextToStart`, `Take` (and so `Remove`, which calls it) and `DrainAll` all remove the entry.
  - `Restore` puts the entry back.
  - Nothing else writes to `waiting`. No entry is left behind, so the map does not grow without bound.
- **The line stays sorted by arrival:** `Enqueue` uses a number that only goes up, and `Restore` inserts before the first larger number. So the first-larger search always finds the right place.
- **No zero arrival numbers:** a taken agent always came from `Enqueue`, so its number is at least 1. Every agent still waiting has an entry, so the lookup never falls back to the map's zero value.
- **`Restore` versus `DrainAll`:** `DrainAll` runs only in `StopAll`, after `stopping = true` is set under `u.mutex`. `Restore` runs only while `!u.stopping`, under the same mutex. So a restore can never put an agent back into a line that was already drained.
- **The stale-record return now calls `u.Get(ctx, id)`:**
  - The record may have been read just before the exit write, while the agent was still live. In that case the fresh read reports it as exited.
  - If the exit really was never stored, the read still returns `running`, which is correct.
  - If `ctx` is already cancelled, Stop now returns that error instead of the old DTO. That is acceptable for a caller that has given up, and the other ctx path already uses `WithoutCancel`.
- **`FindByID` errors while the agent is live:** the agent is now stopped instead of the error being returned, which is the better outcome.
- **REVIEW.md Fail conditions:** none hit.

## Spec gaps to add to PRD

None.

## Dismissals

| Finding | Dismissed by | Reason |
|---|---|---|

REVIEW_PASS
