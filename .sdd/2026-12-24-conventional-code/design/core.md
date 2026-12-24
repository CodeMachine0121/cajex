# Design — area `core`

**Scope:** every package of `internal/` except `agent`, `orchestrator` and `infrastructure`. Measured on 14610ff: 80
private functions, 17 of them used once.

**How steps are counted:** a step has a name; validation, error handling (rollback included) and logging do not count.
A lock-framing private method is marked **frame**. `D1`–`D9` are the decisions asked of the lead, listed at the end.

**One judgement used throughout.** An object that owns state (`liveShell`, an attached session, a repository's branches)
gets methods for what is done with that state, also when one caller uses them: that is "the behaviour belongs to someone
else", not a long function cut up. A use case gets no single-use private method except a frame.

## 1. Moves

### 1.1 `internal/shell`

| Function (`usecase.go`) | Named steps today | Where each goes |
|---|---|---|
| `Open` :99 | check the request · read the project · find the split shell's place / a worktree / a repository · choose the size · start | Request checks → `OpenShellDto.Validate() error`; default size → `OpenShellDto.TerminalSize()`. Read + "is it open" → private `openProject`, shared by `Open`, `ProjectOpened` and the second look in `start`. Places → `ProjectPlacesDomain` (below) |
| `ProjectOpened` :164 | wait for an earlier one · read project · read records · look up worktrees · look up repositories · bring each back · settle the tabs | Waiting → keyed lock (D2). Lookups → private `placesFor`, shared with `Open`. Settling the tabs → **frame** `settleTabs` |
| `start` :322 | reserve a name · start the program · build the shell · remember it · release the name, hold it, put it in a tab · watch it · look at the project again | See the sketch. Reservations → `ReservedNamesDomain`; the tab choice → `ShellTabsDomain.PlaceNew(shellID, splitOf)`; building → `NewLiveShell` |
| `run` :424 | pump output · wait · hang up the session · drain · release the terminal · wait before forgetting · record the end · let watchers go | First five → `liveShell` (own file `live_shell.go`). The use case keeps the wait and the **frame** `recordEnd` |
| `Close` :562 | let go · forget · hang up · wait · kill | Leave the steps. The wait-then-kill pair goes to `liveShell.End(ctx, gracePeriod)`; `drainWindow * 3` becomes the constant `killWait` |

New objects:

| Object | State | Responsibility |
|---|---|---|
| `ProjectPlacesDomain` | project folder, worktrees and repositories (each with the error of its lookup) | `PlaceOf(ShellPlaceReferenceVo) (ShellPlaceVo, error)`. Absorbs `worktreePlace` and `repositoryPlace`. Gone: `ErrWorktreeNotInProject` / `ErrRepositoryNotInProject`; any other error: not known now |
| `ReservedNamesDomain` | names of Terminals being started, per Project | `Reserve`, `Release`, `Of(projectID)`. Not safe by itself: the caller holds the mutex |
| `liveShell` | process, scrollback, domain, done, dropped | `PumpOutput`, `WaitUntilEnded() (exitCode int)`, `End` |

```go
func (u *ShellUseCase) start(ctx context.Context, dto StartShellDto) (ShellDto, error) {
	reserved, err := u.reserve(dto)                    // frame: refuses while stopping, u.opening.Add(1)
	if err != nil {
		return ShellDto{}, err
	}
	defer u.opening.Done()
	process, err := u.processProxy.Start(dto.ToProcessSpec(u.settings.Program))
	if err != nil {
		u.release(reserved)                            // frame
		return ShellDto{}, err
	}
	live := NewLiveShell(dto.ToDomain(reserved, u.clock()), process, u.settings.ScrollbackCapacity)
	refusal := u.repository.Save(ctx, live.domain.ToEntity())
	opened := u.hold(ctx, live, reserved, dto.SplitOf) // frame: releases the name in the same critical section
	go u.run(live)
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
	if u.isHeld(record.ID) {                           // frame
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
		u.forget(ctx, record.ID)
	}
}
u.settleTabs(ctx, projectID, waiting)                  // frame
```

### 1.2 `internal/worktree`

| Function | Named steps today | Where each goes |
|---|---|---|
| `Create` usecase.go:116 | check · choose the branch · settle the folder · make an id · find the repository · resolve the base · plan the branch · add · record | Name or made-up name → `CreateWorktreeDto.ChooseBranch() (BranchChoiceVo, error)`. Base, plan and `branchState` → `repositoryBranches`. `AddWorktreeDto` → `WorktreeDomain.ToAddWorktree(cut)`. Rollback stays |
| `liveBaseLocked` :418 | look at the recorded base · walk the lineage · fall back to the default · store | Leave: four steps |
| `Merge` merge_usecase.go:39 | read under the lock · live base · trial merge · commit · move the branch · remove | Trial merge (`BranchTip` + `MergeTree`) → private `tryMergeLocked`, shared with `isMergedLocked`. Removal → its own method (D3). `CommitTreeDto` → `WorktreeDomain.ToCommitTree(trial, message)` |
| `CollectGarbage` garbage_collection_usecase.go:21 (nested 4) | list repositories · per repository: lock, list, judge, forget | **Frame** `collectRepository(ctx, path) (forgotten int, err error)` with `defer`; the closure `forget` is inlined there with early `continue`s |
| `Remove` :323, `removeLocked` | ≤ 5 | Leave |

`repositoryBranches{proxy, root}` answers what one repository knows of its branches:

```go
choice, err := dto.ChooseBranch()                      // checks the request; makes a name up when none is given
// … IsValidBranchName only for a named branch, then the folder, the root and the lock, as today
cut, err := newRepositoryBranches(u.proxy, root).Cut(ctx, choice, dto.BaseBranch) // base first, then the plan
// … FolderIsTaken
domain := NewWorktreeDomain(newID, dto, cut, checkoutPath)
if err := u.proxy.AddWorktree(ctx, domain.ToAddWorktree(cut)); err != nil { … }
// record, or roll back
```

A made-up branch still asks only `BranchExists`; the mocks refuse any other call.

### 1.3 `internal/project`

| Function (`usecase.go`) | Steps today | Where each goes |
|---|---|---|
| `registerRecord` :59, `openContext`, `closeContext` :201, `unregisterRecord` :234 | change the record or context under the lock **and** hand out copies of the listeners | New object `projectListeners` (own mutex, the four lists): `Add…`, and `TellRegistered` / `TellOpened` / `TellClosed` / `TellUnregistered`, which copy under their lock and call outside it. The four methods stay as **frames** and return only what happened |
| `registerRecord`: overlap with other Projects | one named step inside | `ProjectFolderDomain.RefuseOverlap(registered []Project) error` |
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
| agentprogram `Choose` catalog_domain.go:29 (74 lines) | Steps: recognise the program · find its executable · check the model · settle the level · refuse a level. The two identical refusals merge: `(byPlace \|\| !found) && !dto.Root`, then `!found`. Model check → `AgentProgramSettingsDomain.RefuseModel(kind, model)`; level fallback → `AgentProgramKind.LevelUpTo(ceiling)`; "does not offer" → `AgentProgramKind.RefuseNotOffered(level)`, which absorbs `offeredText` |
| agentprogram `Look` report_usecase.go:89 (nested 5) | Models, version and allowance are asked the same way: a bounded question, then keep the answer. They share one private `askAndLearn(ctx, kind, subject, answer)`, where `answer` returns the change to the report; two closure levels go. `fresh`: D4 |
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
| shell `run` | Keep: body of the shell's goroutine, after the move four steps (D1) |
| shell `liveShell.write`, `liveShell.resize` | Remove: one private `actOnRunning(shellID, act func(*liveShell) error)` shared by `SendInput` and `Resize` finds the shell and maps "agent not running" |
| worktree `enqueue` | Keep: frame |
| worktree `await` | Inline into `RemovalRequestUseCase.Remove` (then five steps); `take` stays, `Answer` uses it too |
| worktree `branchState` | Moves into `repositoryBranches` |
| project `registerRecord`, `openContext`, `closeContext`, `unregisterRecord` | Keep: frames, with fewer results |
| agentprogram `offeredText` | Into `RefuseNotOffered` |
| agentprogram `environmentSuffix` | Inline |
| attach `showOutput`, `forwardKeystrokes`, `followWindowSize` | To `attachedAgent` (D1) |
| authorization `tokenRefusal` | Inline, unless D5 shares it |
| shellwords `read` | Inline into `Split`; depth stays 3 |

New single-use private methods: only the frames `reserve`, `release`, `hold`, `isHeld`, `settleTabs`, `recordEnd`
(shell) and `collectRepository` (worktree).

## 3. Duplicated code

| # | Places | Home |
|---|---|---|
| 1 | "Get the project, refuse when not open": shell `Open`, `ProjectOpened`, `start` | private `openProject` |
| 2 | Place of a Terminal: shell `Open`, `ProjectOpened` | `ProjectPlacesDomain` + private `placesFor` |
| 3 | Delete a record, log "forget a terminal": shell `forget`, `run` | private `deleteRecord`; the `stopping` check stays with each caller (`run` holds the mutex) |
| 4 | "Agent not running" → "shell not running": `write`, `resize` | `actOnRunning` |
| 5 | One mutex per key: shell `restoring`, worktree `lock` | D2 |
| 6 | Random identifier: shell domain.go:145, tabs_domain.go:114, worktree usecase.go:144, agent domain.go:174 and board_domain.go:69, orchestrator message_domain.go:65 | D6 |
| 7 | `FindByID` + `liveBase`: worktree `Get`, `MergeTargetOf`, `Diff`, `DiffStats` | private `withLiveBase(ctx, worktreeID)`, absorbing `liveBase` |
| 8 | `ContainingProject` + `Locate`: worktree `CreateAtPlace`, `AdoptLegacy` | private `placeOf(ctx, folder)`; `ErrNotInProject` is mapped by `CreateAtPlace` only |
| 9 | Trial merge: worktree `Merge`, `isMergedLocked` | private `tryMergeLocked` |
| 10 | Records → DTOs: worktree `List`, `ListByProject` | Leave: four lines, a loop with nothing to name |
| 11 | "Was it open, then close": project `closeContext`, `unregisterRecord` | `ProjectContextRegistry.Close` returns it |
| 12 | Pending code filter; token minting; token check; find by token; on/off switch: remote | section 1.4 |
| 13 | "Refuse a remote caller": five of the remote handlers, and `RevokePairedDevice` in a wider form | private function `refuseRemoteCaller(ctx) error`, five callers; `RevokePairedDevice` stays |
| 14 | Session → response: `PairDevice`, `RefreshDeviceToken` handlers | Leave: two different proto messages |
| 15 | `refuse` + "unauthenticated or internal": both guards | D5 |
| 16 | The same `ChangeQueryDto` built three times: change delivery.go | private function `changeQuery(ctx, project, worktreeID, wireRange, ignoreWhitespace)` |
| 17 | Numbering a hunk: `Sections`, `UnchangedLines` | `DiffHunkDto.NumberedLines` |
| 18 | On/off words: remote, job, daemon | Leave: they trim and accept different words |

## 4. Renames

**X** = used outside the area.

| Old | New | Why | X |
|---|---|---|---|
| agentprogram `ProgramReportDomain.ModelsDue` / `AllowanceDue` / `VersionDue` | `NeedsModels` / `NeedsAllowance` / `NeedsVersion` | reads as a question | |
| agentprogram capability `HookServer` | `HasHookServer` | a noun that is a bool | agents |
| agentprogram capability `AllowanceFromAgents` | `LearnsAllowanceFromAgents` | same | |
| agentprogram capability and `ProgramLaunchVo` `TurnReminder` | `ReceivesTurnReminders` | same; the DTO fields of `agent` and `orchestrator` have the same name | agents, tui-frame (`NoTurnReminder`) |
| agentprogram `AgentProgramDto.Default` | `IsDefault` | an adjective without its noun | agents, tui-frame |
| agentprogram `WakeSupportVo.Tried` | `WasTried` | reads as a question | agents, tui-frame (`WakeTried`) |
| authorization `CutWorktreeVo`, `IWorktreeCutReader.WorktreeCutFor` | `SpawnedWorktreeVo`, `ISpawnedWorktreeReader.SpawnedWorktree` | "cut" says neither for whom nor by whom; UL-MAP entry changes too | agents |
| authorization `AgentOfToken` | `FindAgentByToken` | looks up, can fail | agents |
| change `ViewedMarkDomain.State` | `IsCurrent(fingerprint) bool` | two results that are each other's opposite | |
| change `CanBeWithdrawnBy` | `RefuseWithdrawalBy` | returns an error, not a bool | |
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
| shell `forget`, `remember`, `drop` | `forgetRecord`, `saveTabs`, `letGo` | object missing; `remember` also deletes | |
| shell `closeAll` | `closeEach` + a comment | it closes those wanted, not all | |
| worktree `lock` | `lockRepository` | object missing | |
| worktree `refuseInUse` beside `RefuseInUse` | `refuseWhileUsed` | two methods differing by one capital | |

## 5. Signatures

| Today | Replacement |
|---|---|
| shell `NewShellUseCase`, 9 parameters | 5 dependencies + `ShellSettingsVo{Program, ScrollbackCapacity, CloseGracePeriod, ExitForgetDelay}` (a zero delay means `drainWindow`) + clock. Ends the tests writing `useCase.exitForgetDelay` and `closeGracePeriod` |
| shell `start`, 6 parameters, two of them optional pointers | `StartShellDto` |
| worktree `NewWorktreeDomain`, 7 | id, request, `WorktreeCutVo{RepositoryPath, Branch, Origin, Mode, BaseBranch, RemoteRef}`, checkout path; the id stays a parameter, a test passes it |
| worktree `Merge` with `dto.Remove` | D3 |
| project `unregisterRecord` 5 results, `closeContext` 4 | 3 each |
| remote `NewPairedDeviceDomain` 4 results | device, `DeviceTokensVo`, error |
| remote `ListPairedDevices(includeRevoked bool)` | Leave: a filter copied from the request, and pure data down to the query |
| change `match(exact bool)`, `markChanged(ignoreWhitespace bool)` | gone (1.5) |
| change `ignoreWhitespace` in constructors | Leave: a setting kept as data |
| agentprogram `Look(ctx, fresh bool)` | D4 |
| authorization `Classify`, 5 with 3 bool | `CallerEvidenceVo{Lineage, WorkingAgentID, InTerminal, HasToken}`; an empty id means no agent. `found` with an empty id never happens: identifiers are never empty |
| authorization `NewCallerGuard` 6, worktree `NewWorktreeUseCase` 6, change `NewChangeUseCase` 6 | Leave: injected dependencies |
| daemon `NewGuardrailSettingsDomain`, 6 strings | `GuardrailSettingsSourcesDto`, as `agentprogram` and `remote` do |
| daemon `NewAgentWakeSettingsDomain`, job `NewBackgroundJobSettingsDomain`, 4 strings | Leave: within five |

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
| device names cut at a byte count | remote | not a name: a long name can end in half a character. A bug to fix apart |

## 8. Risks

| Risk | Pinned by |
|---|---|
| shell: releasing the reserved name and holding the shell must be one critical section, else two opens choose one name | `OpenDoesNotStallOtherShells…` pins that names are reserved before the programs start. The instant between release and hold is pinned by nothing and cannot be without a hook in the code: a comment on `hold` and the review keep it |
| shell: the record is saved before the shell is held; the goroutine starts also when saving failed | `RemembersOpenTerminals` |
| shell: delete, leave the tab, mark exited stay one critical section | "shows as exited only once it is forgotten", "closing the tab during the wait" |
| shell: `opening.Add` under the mutex that `BeginStop` takes | `StopAllWhileShellsOpen` |
| shell: a place not known now keeps the Terminal, a gone one forgets it | `ProjectOpened` cases; `placesFor` looks up only what a record needs, pinned by the mocks |
| shell: `start` reads `live.domain.ToDto()` without the mutex while `run` may write it: a data race today, hidden by the forget delay | nothing. D7 |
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
3. Shared objects, when agreed: keyed lock (D2), random identifier (D6)
4. `utilities`, `daemon`, `job`, `authorization`, `attach`: one commit each, small
5. `agentprogram`: `Choose`; settings; `Look`
6. `change`: tokens and match; hunk numbering; pairing; handler query
7. `remote`: pending codes; tokens; settings; use case; guard
8. `project`: `projectListeners`; folder overlap and place
9. `worktree`: `withLiveBase` and `placeOf`; `tryMergeLocked` and merge; `repositoryBranches` and `Create`; clean-up
10. `shell`: settings; places; `liveShell`; `start`; `ProjectOpened`
11. Phase 4 renames, one commit per package; those marked X last, one commit per name with every user in it
12. `docs`: UL-MAP and the architecture file, for the names and objects that changed

## Decisions asked of the lead

| # | Question | Proposal |
|---|---|---|
| D1 | Is the body of a goroutine a single-use private method? | Allowed on an object that owns the state it works on (`liveShell`, `attachedAgent`, `scheduledJob`); `ShellUseCase.run` stays as the one exception |
| D2 | Home of the mutex per key (shell, worktree) | `utilities/keyedmutex`, one type, `Lock(key) (unlock func())`. The rule says utilities are stateless: needs one sentence there. Otherwise: leave both |
| D3 | `Merge` with `Remove` | Two public methods, `Merge` and `MergeAndRemove`, sharing `mergeLocked`, on `RemovalRequestUseCase` too; the handler chooses. Eight test inputs with `Remove: true` call the other method, no expected value changes |
| D4 | `Look(ctx, fresh bool)`, shared with `orchestrator` | `Look` and `LookAfresh`, on `IProgramReporter` too |
| D5 | One `refuse` for both guards | Not identical: an internal error to a plain HTTP request is 403 from `authorization`, 500 from `remote`. Leave both, and list the 403 for the owner |
| D6 | Home of the random identifier (six places, two areas) | `utilities/identifier`, `New(prefix, bytes) string`; `crypto/rand.Read` never fails, so four error paths disappear |
| D7 | The data race in shell `start` | `hold` returns the DTO, read under the mutex. Own commit, `fix(shell)` |
| D8 | `TurnReminder`, `Default`, `Tried`, `Cut…` across `core`, `agents` and `tui-frame` | The names of section 4; whoever owns the most uses renames all of them in one commit |
| D9 | `Use…` or `Set…` for a dependency given after construction | `Set…` |
