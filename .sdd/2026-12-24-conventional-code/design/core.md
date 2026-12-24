# Design — area `core`

**Scope:** every package of `internal/` except `agent`, `orchestrator` and `infrastructure`. Measured on 14610ff: 80
private functions, 17 of them used once.

**How steps are counted:** a step has a name; validation, error handling (rollback included) and logging do not count.
A lock-framing private method is marked **frame**. `D1`–`D9` are the lead's
decisions, listed at the end; this version follows them.

**One judgement used throughout.** An object that owns state (`liveShell`, an attached session, a repository's branches)
gets methods for what is done with that state, also when one caller uses them: that is "the behaviour belongs to someone
else", not a long function cut up (D1). A use case gets no single-use private method except a frame. Section 10 lists
every private method before and after.

## 1. Moves

### 1.1 `internal/shell`

| Function (`usecase.go`) | Named steps today | Where each goes |
|---|---|---|
| `Open` :99 | check the request · read the project · find the split shell's place / a worktree / a repository · choose the size · start | Request checks → `OpenShellDto.Validate() error`; default size → `OpenShellDto.TerminalSize()`. Read + "is it open" → private `openProject`, shared by `Open`, `ProjectOpened` and the second look in `start`. Places → `ProjectPlacesDomain` (below) |
| `ProjectOpened` :164 | wait for an earlier one · read project · read records · look up worktrees · look up repositories · bring each back · settle the tabs | Waiting → keyed lock (D2). Lookups → private `placesFor`, shared with `Open`. Settling the tabs → **frame** `settleTabs` |
| `start` :322 | reserve a name · start the program · build the shell · remember it · release the name, hold it, put it in a tab · watch it · look at the project again | See the sketch. What is held, and the reserved names → `heldShells`; the tab choice → `ShellTabsDomain.PlaceNew(shellID, splitOf)`; building → `newLiveShell` |
| `run` :424 | pump output · wait · hang up the session · drain · release the terminal · wait before forgetting · record the end · let watchers go | Removed. All but the recording → `liveShell` (own file `live_shell.go`); the recording is the **frame** `recordEnd`; the three calls left are the goroutine's function literal in `start` |
| `Close` :562 | let go · forget · hang up · wait · kill | Leave the steps. The wait-then-kill pair goes to `liveShell.End(ctx, gracePeriod)`; `drainWindow * 3` becomes the constant `killWait` |

New objects:

| Object | State | Responsibility |
|---|---|---|
| `ProjectPlacesDomain` | project folder, worktrees and repositories (each with the error of its lookup) | `PlaceOf(ShellPlaceReferenceVo) (ShellPlaceVo, error)`. Absorbs `worktreePlace` and `repositoryPlace`. Gone: `ErrWorktreeNotInProject` / `ErrRepositoryNotInProject`; any other error: not known now |
| `heldShells` | the shells by id, their opening order, the tabs and the reserved names per Project | `Hold`, `Drop`, `Find`, `IDsOf`, `DtosOf`, `DtoOf`, `ReserveName`, `ReleaseName`. Absorbs `drop`, `projectShellIDs`, `projectShellDtos`, `toDto`. Not safe by itself: the caller holds the use case's mutex |
| `shellRecords` | the two repositories | `Save` returns its error; `Tabs`, `SaveTabs(change)`, `Delete`, `DeleteProject` log theirs, with today's texts. When nothing may be written (the Daemon stops) stays with the use case |
| `liveShell` | process, scrollback, domain, done, dropped | `WaitUntilEnded(forgetDelay, stopBegun) (exitCode int)` (pumps, waits, hangs up the session, releases the terminal, waits before forgetting), `LetWatchersGo`, `End(ctx, gracePeriod)` |

```go
func (u *ShellUseCase) start(ctx context.Context, dto StartShellDto) (ShellDto, error) {
	reserved, err := u.reserve(dto)                    // frame: refuses while stopping, u.opening.Add(1)
	if err != nil {
		return ShellDto{}, err
	}
	defer u.opening.Done()
	process, err := u.processProxy.Start(dto.ToProcessSpec(u.settings.Program))
	if err != nil {
		u.mutex.Lock()
		u.held.ReleaseName(reserved)
		u.mutex.Unlock()
		return ShellDto{}, err
	}
	live := newLiveShell(dto.ToDomain(reserved, u.clock()), process, u.settings.ScrollbackCapacity)
	refusal := u.records.Save(ctx, live.domain.ToEntity())
	opened := u.hold(ctx, live, reserved, dto.SplitOf) // frame: releases the name in the same critical section
	go func() {
		exitCode := live.WaitUntilEnded(u.settings.ExitForgetDelay, u.stopBegun)
		u.recordEnd(live, exitCode)                    // frame
		live.LetWatchersGo()
	}()
	if refusal == nil {
		_, refusal = u.openProject(ctx, dto.ProjectID) // the project may have closed while the program started
	}
	if refusal != nil {
		_ = u.Close(context.WithoutCancel(ctx), live.domain.ID())
		return ShellDto{}, refusal
	}
	return opened, nil
}
```

Five steps: reserve, start, remember, hold, watch. The second look at the project is a check. `hold` puts only a new
Terminal in a tab; a remembered one goes back to its own in `settleTabs`.

```go
// inside ProjectOpened, after the records and places are read
for _, record := range records {
	u.mutex.Lock()
	_, held := u.held.Find(record.ID)
	u.mutex.Unlock()
	if held {
		continue
	}
	place, err := places.PlaceOf(record.PlaceReference())
	if err != nil && !places.IsGone(err) {
		waiting = append(waiting, record.ID)           // not known now: kept for the next open
		continue
	}
	if err == nil {
		if _, err = u.start(ctx, record.ToStart(place)); err != nil {
			slog.Warn("bring back a terminal", "project", projectID, "shell", record.ID, "error", err)
		}
	}
	if err != nil {
		u.forgetShell(ctx, record.ID)
	}
}
u.settleTabs(ctx, projectID, waiting)                  // frame
```

### 1.2 `internal/worktree`

| Function | Named steps today | Where each goes |
|---|---|---|
| `Create` usecase.go:116 | check · choose the branch · settle the folder · make an id · find the repository · resolve the base · plan the branch · add · record | Name or made-up name → `CreateWorktreeDto.ChooseBranch() (BranchChoiceVo, error)`. Base, plan and `branchState` → `repositoryBranches`. Id → `utilities/identifier` (D6). `AddWorktreeDto` → `WorktreeDomain.ToAddWorktree(branches)`. Rollback stays |
| `liveBaseLocked` :418 | look at the recorded base · walk the lineage · fall back to the default · store | Leave: four steps |
| `Merge` merge_usecase.go:39 | read under the lock · live base · trial merge · commit · move the branch · remove | Trial merge (`BranchTip` + `MergeTree`) → private `tryMergeLocked`, shared with `isMergedLocked`. `MergeAndRemove` is a second public method (D3); both share `lockRecorded` (find, lock, read again) and `mergeLocked`. `CommitTreeDto` → `WorktreeDomain.ToCommitTree(trial, message)` |
| `CollectGarbage` garbage_collection_usecase.go:21 (nested 4) | list repositories · per repository: lock, list, judge, forget | **Frame** `collectRepository(ctx, path) (forgotten int, err error)` with `defer`; the closure `forget` is inlined there with early `continue`s |
| `Remove` :323, `removeLocked` | ≤ 5 | Leave |

`repositoryBranches{proxy, root}` answers what one repository knows of its branches:

```go
choice, err := dto.ChooseBranch()                      // checks the request; makes a name up when none is given
// … IsValidBranchName only for a named branch, then the folder, the root and the lock, as today
branches, err := newRepositoryBranches(u.proxy, root).Resolve(ctx, choice, dto.BaseBranch) // base first, then the plan
// … FolderIsTaken
domain := NewWorktreeDomain(newID, dto, branches, checkoutPath)
if err := u.proxy.AddWorktree(ctx, domain.ToAddWorktree(branches)); err != nil { … }
// record, or roll back
```

A made-up branch still asks only `BranchExists`; the mocks refuse any other call.

### 1.3 `internal/project`

| Function (`usecase.go`) | Steps today | Where each goes |
|---|---|---|
| `registerRecord` :59, `openContext`, `closeContext` :201, `unregisterRecord` :234 | change the record or context under the lock **and** hand out copies of the listeners | New object `projectListeners` (own mutex, the four lists): `Add…`, and `TellRegistered` / `TellOpened` / `TellClosed` / `TellUnregistered`, which copy under their lock and call outside it. The four methods stay as **frames** and return only what happened |
| `registerRecord`: overlap with other Projects | one named step inside | `ProjectFolderDomain.CheckOverlap(registered []Project) error` |
| `Locate` place_usecase.go:47 | resolve · settle the folder asked for · resolve links · find the repository · describe the place | Folder asked for → `LocatePlaceDto.FolderIn(rootPath) string`. The rest is ≤ 5 |

```go
func (u *ProjectUseCase) Unregister(ctx context.Context, reference string) error {
	projectID, wasOpen, err := u.unregisterRecord(ctx, reference) // frame; was five results
	if err != nil {
		return err
	}
	if wasOpen {
		u.listeners.TellClosed(ctx, projectID)
	}
	u.listeners.TellUnregistered(ctx, projectID)
	return nil
}
```

`ProjectContextRegistry.Close` returns whether the Project was open, which replaces the `Get` before it in two places.

### 1.4 `internal/remote`

| Function | Where the steps go |
|---|---|
| `CreatePairingCode` usecase.go, `PairDevice` :128 | Both filter the pending codes by hand → `PendingPairingCodesDomain`: `Add(code, now)` (drops ended ones, keeps the newest `maxPendingPairingCodes`), `Redeem(candidate, now) error`. The use case only locks around one call |
| `NewRemoteSettingsDomain` domain.go:70 | On/off parsing twice → a method `IsOn() (bool, error)` on a small `switchVo{name, text}`; error texts unchanged |
| `NewPairedDeviceDomain` :254, `RotateTokens` | Token pairs → `DeviceTokensVo{Access, Refresh}`; hash + expiry + constant-time comparison → `tokenCredentialVo` (`Matches(raw, now)`), used by both `Verify…` methods |
| `AuthenticateAccessToken`, `RefreshDeviceToken` | Same first half (trim, hash, find, map not-found) → private `findByToken(ctx, raw, find)` shared by both |
| `EnableRemote`, `DisableRemote` | Reading the controller → **frame** `runtimeController() (IRemoteRuntimeController, error)`, shared |
| `RemoteCallerGuard.Wrap` delivery.go:236 (nested 4) | `RemoteAccessPublic` and the token case both end in `next.ServeHTTP`; the token case becomes an early return, depth 3 |

### 1.5 `internal/change` (results stay exactly the same)

| Function | Change | Why it is the same |
|---|---|---|
| `NewLineVo` changed_words_domain.go:42 (nested 4) | One loop: extend while the next character is of the same class as the first (`tokenCharacter.class()`: word, space, single); a single character never extends | The two inner loops differ only in the class they ask for |
| `match` :159 | Takes the budget instead of `exact`; `affords` goes into it | `affords` is evaluated before `match` today, with the same two lengths: the order and size of every `Spend` stay |
| `markChanged` :211 | Loses `ignoreWhitespace`; `spreadMatches` marks whitespace as matched instead | With the flag, whitespace is never marked in the first loop either way, and the second loop reads only `marked` |
| `Sections` file_diff_domain.go:18 (45 lines), `UnchangedLines` :201 (nested 4) | Both number a hunk's lines → `DiffHunkDto.NumberedLines() []DiffLineDto`; `numberedLine` goes away. Growth before a line → `DiffHunkDto.EndsBefore(number)` and `Growth()` | Same counters; `UnchangedLines` skips lines with no new number |
| `MarkChangedWords` :107 | Cutting lines and choosing between exact and in-order pairs → `LinePairingDomain.Pairs(budget)` | Size limit is still tested before the budget is spent |
| `BestPairs` :152 | Leave; only the closure `similarity`, used once, is inlined | No float operation moves |

### 1.6 The other packages

| Function | Change |
|---|---|
| agentprogram `Choose` catalog_domain.go:29 (74 lines) | Steps: recognise the program · find its executable · check the model · settle the level · refuse a level. The two identical refusals merge: `(byPlace \|\| !found) && !dto.Root`, then `!found`. Model check → `AgentProgramSettingsDomain.CheckModel(kind, model)`; level fallback → `AgentProgramKind.LevelUpTo(ceiling)`; "does not offer" → `AgentProgramKind.CheckOffered(level)`, which absorbs `offeredText`. `displayNames` then has one use left and is inlined |
| agentprogram `Look` report_usecase.go:89 (nested 5) | Models, version and allowance are asked the same way: a bounded question, then keep the answer. They share one private `askAndLearn(ctx, kind, subject, answer)`, which absorbs `ask` and where `answer` returns the change to the report; two closure levels go. `Look` and `LookAfresh` (D4) share `lookAt(ctx, needs)`, `needs` telling which questions a held report needs asked |
| agentprogram `NewAgentProgramSettingsDomain` settings_domain.go:34 | The per-program block → constructor `newProgramSettingsVo(kind, place, options, models)` |
| attach `Attach` usecase.go:25 | Object `attachedAgent{agentID, terminal, sessions, stream}`: `ShowOutput`, `ForwardKeystrokes`, `FollowWindowSize`, `FitWindow` (D1). `Attach` keeps: describe, raw mode, watch, fit, wait for the ending |
| job `JobScheduler.Start` scheduler.go:25 (nested 5) | `scheduledJob{job, logger}` with `RunUntilDone(ctx)` (D1); depth 2 |
| authorization `Classify` domain.go:40 | Five parameters, three bool → `CallerEvidenceVo` (section 5) |
| authorization `Wrap` delivery.go:50 (nested 4) | Uses `LineageFromContext`; the token text comes from `strings.CutPrefix`, which removes one level |
| daemon `Start` control_usecase.go:30 | Leave: check, launch, poll, end on limit; depth 3 |
| daemon `WorktreeHome` / `TailscaleStateDirectory` | Same body → private `folderOr(chosen, environment, name)` shared by both |

**Left alone, read and good:** `health`, `domainerror`, `utilities/rpcerror`, `utilities/terminaltext`, all of
`ShellTabsDomain` and `ShellLayoutVo`, `ShellNamingDomain`, `BaseLineageDomain`, `WorktreeHomeDomain`, `ReachDomain` and
`ReachUseCase`, `KeystrokeFilterDomain`, `ChangeUseCase` except its names, `ProgramReportDomain` except its names,
`BackgroundJobSettingsDomain`.

## 2. Single-use private functions (17)

| Function | Verdict |
|---|---|
| shell `run` | Remove: goroutine literal in `start` (1.1) |
| shell `liveShell.write`, `liveShell.resize` | Remove: one private `actOnRunning(shellID, act func(*liveShell) error)` shared by `SendInput` and `Resize` finds the shell and maps "agent not running" |
| worktree `enqueue` | Keep: frame |
| worktree `await` | Inline into `RemovalRequestUseCase.Remove` (then five steps); `take` stays, `Answer` uses it too |
| worktree `branchState` | Moves into `repositoryBranches` |
| project `registerRecord`, `openContext`, `closeContext`, `unregisterRecord` | Keep: frames, with fewer results |
| agentprogram `offeredText` | Into `CheckOffered` |
| agentprogram `environmentSuffix` | Inline |
| attach `showOutput`, `forwardKeystrokes`, `followWindowSize` | To `attachedAgent` (D1) |
| authorization `tokenRefusal` | Inline |
| shellwords `read` | Inline into `Split`; depth stays 3 |

New single-use private methods: only the frames `reserve`, `hold`, `settleTabs`, `recordEnd` (shell) and
`collectRepository` (worktree).

## 3. Duplicated code

| # | Places | Home |
|---|---|---|
| 1 | "Get the project, refuse when not open": shell `Open`, `ProjectOpened`, `start` | private `openProject` |
| 2 | Place of a Terminal: shell `Open`, `ProjectOpened` | `ProjectPlacesDomain` + private `placesFor` |
| 3 | Delete a record, log "forget a terminal": shell `forget`, `run` | `shellRecords.Delete`; the `stopping` check stays with each caller (`recordEnd` holds the mutex) |
| 4 | "Agent not running" → "shell not running": `write`, `resize` | `actOnRunning` |
| 5 | One mutex per key: shell `restoring`, worktree `lock` | `utilities/keyedmutex`: `Lock(key) (unlock func())` (D2) |
| 6 | Random identifier: shell domain.go:145, tabs_domain.go:114, worktree usecase.go:144, agent domain.go:174 and board_domain.go:69, orchestrator message_domain.go:65 | `utilities/identifier`: `New(prefix, bytes) string` (D6). Made here; area `agents` then uses it |
| 7 | `FindByID` + `liveBase`: worktree `Get`, `MergeTargetOf`, `Diff`, `DiffStats` | private `withLiveBase(ctx, worktreeID)`, absorbing `liveBase` |
| 8 | `ContainingProject` + `Locate`: worktree `CreateAtPlace`, `AdoptLegacy` | private `placeOf(ctx, folder)`; `ErrNotInProject` is mapped by `CreateAtPlace` only |
| 9 | Trial merge: worktree `Merge`, `isMergedLocked` | private `tryMergeLocked` |
| 10 | Records → DTOs: worktree `List`, `ListByProject` | Leave: four lines, a loop with nothing to name |
| 11 | "Was it open, then close": project `closeContext`, `unregisterRecord` | `ProjectContextRegistry.Close` returns it |
| 12 | Pending code filter; token minting; token check; find by token; on/off switch: remote | section 1.4 |
| 13 | "Refuse a remote caller": five of the remote handlers, and `RevokePairedDevice` in a wider form | private function `checkLocalCaller(ctx) error`, five callers; `RevokePairedDevice` stays |
| 14 | Session → response: `PairDevice`, `RefreshDeviceToken` handlers | Leave: two different proto messages |
| 15 | `refuse` + "unauthenticated or internal": both guards | Leave both (D5): an internal error is 403 in one and 500 in the other |
| 16 | The same `ChangeQueryDto` built three times: change delivery.go | private function `changeQuery(ctx, project, worktreeID, wireRange, ignoreWhitespace)` |
| 17 | Numbering a hunk: `Sections`, `UnchangedLines` | `DiffHunkDto.NumberedLines` |
| 18 | On/off words: remote, job, daemon | Leave: they trim and accept different words |

## 4. Renames

**X** = used by more than one area: renamed by the lead alone, at the very end of phase 4 (D8). The others are mine.

| Old | New | Why | X |
|---|---|---|---|
| agentprogram `ProgramReportDomain.ModelsDue` / `AllowanceDue` / `VersionDue` | `NeedsModels` / `NeedsAllowance` / `NeedsVersion` | reads as a question | |
| agentprogram capability `HookServer` | `HasHookServer` | a noun that is a bool | agents |
| agentprogram capability `AllowanceFromAgents` | `LearnsAllowanceFromAgents` | same | |
| agentprogram capability and `ProgramLaunchVo` `TurnReminder` | `ReceivesTurnReminders` | same; the DTO fields of `agent` and `orchestrator` have the same name | agents, tui-frame (`NoTurnReminder`) |
| agentprogram `AgentProgramDto.Default` | `IsDefault` | an adjective without its noun | agents, tui-frame |
| agentprogram `WakeSupportVo.Tried` | `WasTried` | reads as a question | agents, tui-frame (`WakeTried`) |
| orchestrator `AgentWorktree.Cut` (listed for `agents`) | `CreatedForAgent`, stored column stays `cut` | an adjective without object. `CutWorktreeVo`, `IWorktreeCutReader`, `WorktreeCutFor` stay: Cut Worktree is a term of UL-MAP | agents |
| authorization `AgentOfToken` | `FindAgentByToken` | looks up, can fail | agents |
| change `ViewedMarkDomain.State` | `IsCurrent(fingerprint) bool` | two results that are each other's opposite | |
| change `CanBeWithdrawnBy` | `CheckWithdrawalBy` | returns an error, not a bool | |
| change `resolve` | `findWorktree` | says what is found | |
| daemon `WithBackgroundJobs(bool)` | `WithoutBackgroundJobs()` | bool switch | edges |
| daemon `DatabaseDsn` | `DatabaseSource` | abbreviation | edges |
| orderedjson `Object.HasTrue` | `IsTrue` | `entry.IsTrue(key)` | edges |
| project field `listeners` | `closeListeners`, inside `projectListeners` | only one of four kinds | |
| project `ToDto(context *ProjectContextDomain)` | `ToDto(opened …)` | hides the package `context` | |
| project `UseActiveAgentCounter` | `SetActiveAgentCounter` | `remote` says `Set`, `agent` says `Use`: one verb | agents, edges |
| project `resolve`, `show` | `find`, `describe` | `show` prints nothing | |
| remote `mu`, `runtimeMu` | `mutex`, `runtimeMutex` | abbreviation | |
| remote `ChosenListenAddr`, `EnvListenAddr`, `ChosenStateDir`, `EnvStateDir`, other `Env…` | `…ListenAddress`, `…StateDirectory`, `Environment…` | abbreviation | edges |
| remote use case `GetRemoteStatus` | `Status` | a value: no `Get` | |
| remote locals `deviceDomain` | `device` | type in the name | |
| remote `toProto` | `ToProto` | every other package exports it | |
| shell `forget`, `remember`, `drop` | `forgetShell`, `changeTabs`, `heldShells.Drop` | object missing; `remember` also deletes | |
| shell `closeAll` | `closeEach` + a comment | it closes those wanted, not all | |
| worktree `RefuseInUse`, `refuseInUse` | `CheckNotInUse`, `checkNobodyWorksIn` | the verb of checks; two methods differing by one capital | |
| worktree `UncommittedFilesDomain.RefuseLoss` | `CheckLoss` | the verb of checks | |
| remote `VerifyAccessToken`, `VerifyRefreshToken` | `CheckAccessToken`, `CheckRefreshToken` | the verb of checks | |

## 5. Signatures

| Today | Replacement |
|---|---|
| shell `NewShellUseCase`, 9 parameters | 5 dependencies + `ShellSettingsVo{Program, ScrollbackCapacity, CloseGracePeriod, ExitForgetDelay}` (a zero delay means `drainWindow`) + clock. Ends the tests writing `useCase.exitForgetDelay` and `closeGracePeriod` |
| shell `start`, 6 parameters, two of them optional pointers | `StartShellDto` |
| worktree `NewWorktreeDomain`, 7 | id, request, `WorktreeBranchesVo{RepositoryPath, Branch, Origin, Mode, BaseBranch, RemoteRef}`, checkout path; the id stays a parameter, a test passes it |
| worktree `MergeWorktreeDto.Remove` | gone: `Merge` and `MergeAndRemove` (D3). `RemovalRequestUseCase` keeps only `MergeAndRemove`; for an agent that removes nothing the handler calls `WorktreeUseCase.Merge` |
| project `unregisterRecord` 5 results, `closeContext` 4 | 3 each |
| remote `NewPairedDeviceDomain` 4 results | device, `DeviceTokensVo`, error |
| remote `IPairedDeviceRepository.List(includeRevoked bool)` | `List` and `ListActive`; the use case's `ListPairedDevices(bool)` likewise becomes `ListPairedDevices` and `ListActivePairedDevices`, and the handler chooses. One commit with the SQLite implementation, mock, callers and tests (asked by `edges`) |
| change `match(exact bool)`, `markChanged(ignoreWhitespace bool)` | gone (1.5) |
| change `ignoreWhitespace` in constructors | Leave: a setting kept as data |
| agentprogram `Look(ctx, fresh bool)` | `Look` and `LookAfresh` (D4), on `IProgramReporter` of `orchestrator` too |
| authorization `Classify`, 5 with 3 bool | `CallerEvidenceVo{Lineage, WorkingAgentID, InTerminal, HasToken}`; an empty id means no agent. `found` with an empty id never happens: identifiers are never empty |
| authorization `NewCallerGuard` 6, worktree `NewWorktreeUseCase` 6, change `NewChangeUseCase` 6 | Leave: injected dependencies |
| daemon `NewGuardrailSettingsDomain`, 6 strings | `GuardrailSettingsSourcesDto`, as `agentprogram` and `remote` do. One commit with the call in `cmd/cajex` and the tests (asked by `edges`) |
| daemon `NewAgentWakeSettingsDomain`, job `NewBackgroundJobSettingsDomain`, 4 strings | Leave: within five |
| `IWorktreeRepository.ListAll`, `IDetachedProcessProxy.Alive` | `List`, `IsAlive`: renamed by the lead at the end |

## 6. Comments and statements

| Where | What |
|---|---|
| remote `NewRemoteSettingsDomain` | `var enabled bool`, `var tlsEnabled bool`: declared, then assigned |
| shell `ProjectOpened` | `worktrees, worktreesErr := []worktree.WorktreeDto(nil), error(nil)` |
| shell `start` | `saveErr` assigned twice, then shadowed by `if err := saveErr` |
| change `MarkChangedWords` | `var pairs []linePair` |
| change `NewChangedWordsDomainOfLines(old, new …)` | `new` hides the built-in |
| project `append([]I…(nil), list...)` | `slices.Clone` |
| worktree `Create` | `plan, _ = NewBranchPlanDomain(branch, BranchStateVo{})` drops an error silently |
| worktree `CollectGarbage` | `slices.DeleteFunc` with a side effect to remove duplicates |
| worktree `Create` | comment "refused, as before": before what? |
| worktree usecase.go, comment of `Remove`; agentprogram, comment of `Choose` | lines far over 120 characters |
| shell `closeAll`; project `closeContext`, `show` | no comment |
| shell `Close` | `drainWindow * 3` without a name |
| project `ErrProjectOpen` | no user anywhere: delete. The handler comment that still speaks of removing "a closed Project" goes with it |
| remote comments | "orchestrates", "encapsulates", "dynamically": shorter, in the words of UL-MAP |
| daemon `NewHomeDomain`, `DatabaseDsn` | `if` chains where every neighbour uses `cmp.Or` |

## 7. Names seen from outside that read badly (not changed)

| Name | Where | Problem |
|---|---|---|
| `--tailscale-addr`, `CAJEX_TAILSCALE_ADDR` | CLI, environment | abbreviation |
| `--program-args`, beside `--program-models` | CLI | abbreviation |
| `access_token_expires_milli`, `refresh_token_expires_milli` | stored columns | the other times of the table end in `_at_unix_milli` |
| `cut` | stored column of `AgentWorktree` | see `CutWorktreeVo` |
| `turn_reminder`, `wake_tried`, `default` | MCP JSON, proto | bools that do not read as a question |
| `shell` as a log key, `terminal` in the message | logs | two words for one thing |
| `GetRemoteStatusResponse` inside `EnableRemoteResponse` | proto | a response used as a value |
| device names cut at a byte count | remote | not a name: a long name can end in half a character. A bug, outside this refactoring |
| 403 for an internal error to a plain HTTP request | authorization | not a name: the remote guard answers 500 |

## 8. Risks

| Risk | Pinned by |
|---|---|
| shell: releasing the reserved name and holding the shell must be one critical section, else two opens choose one name | `OpenDoesNotStallOtherShells…` pins that names are reserved before the programs start. The instant between release and hold is pinned by nothing and cannot be without a hook in the code: a comment on `hold` and the review keep it |
| shell: the record is saved before the shell is held; the goroutine starts also when saving failed | `RemembersOpenTerminals` |
| shell: delete, leave the tab, mark exited stay one critical section | "shows as exited only once it is forgotten", "closing the tab during the wait" |
| shell: `opening.Add` under the mutex that `BeginStop` takes | `StopAllWhileShellsOpen` |
| shell: a place not known now keeps the Terminal, a gone one forgets it | `ProjectOpened` cases; `placesFor` looks up only what a record needs, pinned by the mocks |
| shell: `start` reads `live.domain.ToDto()` without the mutex while `run` may write it: a data race, found by reading | nothing. D7: a test looks possible without a hook, by letting the shell end (forget delay near zero) while the second read of the project is held up; to be proven under `-race` first |
| worktree: call order of `Create` and `Merge` | mocks refuse unexpected calls, but **do not check order**: add one case each with `mock.InOrder` (base before branch; tip before merge tree) |
| worktree: clean-up looks up the live base before `BranchExists`, `removalLossLocked` after | "no base: kept". The two judgements must not be merged |
| worktree: one lock per repository, also across `Merge` and its removal | `Create_SerializesPerRepository`; for the merge nothing, but the lock frame does not change |
| project: listeners run outside the lock and may call back | `…TellsListeners`; **add a listener that calls `Get` back**, which would deadlock if it broke |
| remote: coverage is 71.9 %; the handlers, several pending codes at once, their limit, a clamped TTL and the internal error of the guard are not covered | **Tests first**, own commit, before any move there |
| remote: the device name is checked before a code is used up | nothing: **add a test** |
| change: exact results | domain tests at 100 %. **Before the move**, a throw-away comparison of old and new code over random lines and hunks, not committed |
| agentprogram: `Look` shares one question among callers; the texts of the questions are the sharing keys | `report_usecase_test.go`; the keys stay letter for letter |
| authorization: a guard that lets one call too many through | `TestCallerGuard`, the tables of `Classify` and `Decide`. Not covered by the package's own tests: `ContextWithLineage`, `LineageFromContext`, `RequireDeveloper`, `RequireWorktreeInProject`; `Wrap` will use the second |

Every shell, worktree, attach and job commit also runs with `-race`.

## 9. Order of commits

Each is green on its own (`go build`, `go vet`, lint, unit tests; acceptance after each package).

1. `test(remote)`: handlers, pending codes, name before code, guard's internal error
2. `test(worktree)`, `test(project)`: the gaps of section 8
3. `utilities/identifier`, `utilities/keyedmutex`; the hashes go to the lead, who puts them where `agents` can rebase
4. `GuardrailSettingsSourcesDto` and `List` / `ListActive`, one commit each, hashes to the lead. Then `utilities`, `daemon`, `job`, `authorization`, `attach`: one commit each, small
5. `agentprogram`: `Choose`; settings; `Look`
6. `change`: tokens and match; hunk numbering; pairing; handler query
7. `remote`: pending codes; tokens; settings; use case; guard
8. `project`: `projectListeners`; folder overlap and place
9. `worktree`: `withLiveBase` and `placeOf`; `tryMergeLocked` and merge; `repositoryBranches` and `Create`; clean-up
10. `shell`: `fix(shell)` for D7 first, on its own; settings; places; `heldShells` and `shellRecords`; `liveShell`; `start`; `ProjectOpened`
11. Phase 4 renames, one commit per package; those marked X are left to the lead
12. `docs`: UL-MAP and the architecture file, for the names and objects that changed

## 10. Private methods per touched type

"Shared" counts methods with two callers or more, or called more than once in the one caller. Types that lose or gain
nothing and are not touched are left out.

| Type | Today | After | Of them frames |
|---|---|---|---|
| `ShellUseCase` | 15 | 15 | 4 |
| `liveShell` | 2 | 0 | |
| `WorktreeUseCase` | 8 | 11 | 1 |
| `RemovalRequestUseCase` | 3 | 2 | 1 |
| `ProjectUseCase` | 8 | 8 | 4 |
| `RemoteUseCase` | 0 | 3 | |
| `ProgramReportUseCase` | 4 | 5 | |
| `AgentProgramKind` | 1 | 0 | |
| `AttachUseCase` | 3 | 0 | |
| `HomeDomain` | 0 | 1 | |
| change `tokenCharacter` | 2 | 1 | |
| change `ChangedWordsDomain` | 1 | 0 | |
| change `tokenList`, `ChangeUseCase` | 5, 3 | 5, 3 | |
| both caller guards, `wordReader` | 1, 1, 2 | 1, 1, 1 | |
| private functions: agentprogram, authorization, change, remote | 4, 2, 0, 0 | 2, 1, 1, 1 | |

`ShellUseCase`, `WorktreeUseCase` and `ProjectUseCase` stay over five. Checked for a second responsibility: what the
shell holds and what it records leave as two objects; what stays needs the mutex, the project reader and the process
proxy together. In `WorktreeUseCase` every method needs the repository lock or the repository and proxy together.

| Type | Method that stays or is new | Callers |
|---|---|---|
| `ShellUseCase` | `start` | `Open`, `ProjectOpened` |
| | `openProject` | `Open`, `ProjectOpened`, `start` |
| | `placesFor` | `Open`, `ProjectOpened` |
| | `projectTabs` | `hold`, `settleTabs` |
| | `changeTabs` | `Close`, `hold`, `recordEnd`, `settleTabs` |
| | `forgetShell` | `Close`, `ProjectOpened` |
| | `forgetProject` | `ProjectClosed`, `ProjectUnregistered` |
| | `isStopping` | `ProjectClosed`, `forgetShell` |
| | `closeEach` | `ProjectClosed`, `StopAll` |
| | `runningShell` | `Open`, `actOnRunning` |
| | `actOnRunning` | `SendInput`, `Resize` |
| | `reserve`, `hold` (frames) | `start` |
| | `recordEnd` (frame) | the goroutine in `start` |
| | `settleTabs` (frame) | `ProjectOpened` |
| `WorktreeUseCase` | `withLiveBase` | `Get`, `MergeTargetOf`, `Diff`, `DiffStats` |
| | `liveBaseLocked` | `withLiveBase`, `mergeLocked`, `removalLossLocked`, `collectRepository` |
| | `lockRecorded`, `mergeLocked` | `Merge`, `MergeAndRemove` |
| | `tryMergeLocked` | `mergeLocked`, `isMergedLocked` |
| | `isMergedLocked` | `removalLossLocked`, `collectRepository` |
| | `removalLossLocked` | `PrepareRemoval`, `Remove` |
| | `removeLocked` | `Remove`, `MergeAndRemove`, `collectRepository` |
| | `checkNobodyWorksIn` | `CheckNotInUse`, `PrepareRemoval`, `Remove`, `MergeAndRemove` |
| | `placeOf` | `CreateAtPlace`, `AdoptLegacy` |
| | `collectRepository` (frame) | `CollectGarbage` |
| `RemovalRequestUseCase` | `take` | `Remove`, `Answer` |
| | `enqueue` (frame) | `Remove` |
| `ProjectUseCase` | `find` | `Get`, `Locate`, `Repositories`, `RepositoryPlaces`, three of the frames |
| | `describe` | `Get`, `List`, `ContainingProject` |
| | `withBranch` | `describe`, three of the frames |
| | `repositoriesOf` | `Locate`, `Repositories`, `RepositoryPlaces` |
| | `registerRecord`, `openContext`, `closeContext`, `unregisterRecord` (frames) | `Register`, `Open`, `Close`, `Unregister` |
| `RemoteUseCase` | `findByToken` | `AuthenticateAccessToken`, `RefreshDeviceToken` |
| | `runtimeController` | `EnableRemote`, `DisableRemote` |
| | `endpoint` | `CreatePairingCode`, `Status` |
| `ProgramReportUseCase` | `lookAt` | `Look`, `LookAfresh` |
| | `askModels` | `lookAt`, `Reminders` |
| | `askAndLearn` | `askModels`, `lookAt` |
| | `report`, `learn` | `lookAt`, `Reminders`, `WakeOutlook`; `askAndLearn`, `RecordAllowance` |
| `HomeDomain` | `folderOr` | `WorktreeHome`, `TailscaleStateDirectory` |
| `tokenCharacter` | `class` | `NewLineVo`, twice |
| `tokenList` | `match`; `weight` | `Ranges`, `Similarity`; `Similarity`, for each line |
| | `spreadMatches`, `markChanged`, `ranges` | `Ranges`, for the old and the new line |
| `ChangeUseCase` | `findWorktree`, `markedFiles`, `changeMark` | four, two and two public methods |
| both guards | `refuse` | `Wrap`, once per kind of refusal |
| `wordReader` | `endWord` | `Split`, twice |
| functions | agentprogram `kindIDs`; `choicesByProgram` | the settings constructor and `choicesByProgram`; the settings constructor, three times |
| | authorization `reachOf` | four public functions |
| | change `changeQuery` | `ListChanges`, `GetFileChange`, `GetUnchangedLines` handlers |
| | remote `checkLocalCaller` | five handlers |

Constructors of private types (`newLiveShell`, `newRepositoryBranches`, `newProgramSettingsVo`) are not counted.

## Decisions of the lead

| # | Decision |
|---|---|
| D1 | Methods on an object that owns the state they work on are allowed (`liveShell`, `attachedAgent`, `scheduledJob`). No exception for `ShellUseCase.run` |
| D2 | `utilities/keyedmutex`; the rule is in `code-style.md` |
| D3 | `Merge` and `MergeAndRemove`. Eight test inputs with `Remove: true` call the other method, no expected value changes |
| D4 | `Look` and `LookAfresh` |
| D5 | Both `refuse` stay; the 403 is on the owner's list |
| D6 | `utilities/identifier`, made by `core`, then used by `agents`. `crypto/rand.Read` never fails, so four error paths disappear |
| D7 | A commit of its own, `fix(shell)`: `hold` returns the DTO, read under the mutex. With a test that fails under `-race` before it, or a word that none can be written |
| D8 | Names used by several areas are renamed by the lead at the very end |
| D9 | `Set…` for a dependency given after construction |

A check that only answers with an error is `Validate` for its own data and `CheckXxx` for a rule; `refuse` writes a
refusal to the caller (`naming.md`).
