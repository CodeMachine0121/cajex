# Design — area `agents`

**Covers:** `internal/agent`, `internal/orchestrator` · **Read at:** 14610ff · **Status:** revision 3, accepted by the
lead; implemented in phase 3, with the deviations in section 10

Every production file was read. Baseline: the unit tests of both packages pass (statement coverage 94.1 % and 98.8 %).
Not run for this design: acceptance tests, `-race`, lint.

"Uncovered" below means that no unit test of the package runs the line; an acceptance test may still do so.

## Decisions

| # | Settled with the lead |
|---|---|
| D1 | A method that another type calls once is not a "single-use private method" when its own type owns the state |
| D2 | No `followToEnd`: the end of a program is a function literal in `launch`. `resumeOne` stays, because its claim is an exclusive hold on one agent released with `defer`; its comment says so |
| D3, D4 | The five `add*Tools` (registration groups) and `unifiedDiff` (stateless formatter) stay, as listed exceptions |
| D5 | One text each: "record queued agent", "record agent start failure" |
| D6 | "Cut Worktree" stays a term, with `CutWorktreeVo` and `WorktreeCutFor`; only the bool becomes `CreatedForAgent`, column `cut` |
| D7 | `HandOut` keeps its `switch` |
| D8 | `liveAgents` has about 34 methods that `AgentUseCase` calls: one lock, one owner of the state, three files by duty. No second lock |
| D9 | `CheckTries` → `FollowUpTries` and `checkTry` → `followUpTry`: they end tries and also begin the next ones |

## 1. Moves

### New objects and values

| New | State | Behaviour |
|---|---|---|
| `openBoards` | `boardMutex`, `IBoardRepository`, `IAgentRepository` (read only) | `List`, `Open`, `Plan`, `Find`, `Hold`, `Close`, `AttachNames` |
| `liveAgents` | `mutex`, `running`, `starting`, `resuming`, `queue`, `stopping`, `inFlight`, `endedOutputs`, `orderedRecords`, `agentListeners` | See below. `lastQueuedAt` goes one step further, into `SpawnQueueDomain` |
| `agentListeners` | the listeners, own mutex held only to copy the list | `Thawed`, `CameToRest`, `Gone`, `Ended` |
| `RecordedAgentsDomain` | agents as recorded, of one project or of all | `OnBoard(id)`, `Below(id)`, `WorkingIn(folder)`, `Unended()`, `Except(id)`, `Includes(id)`, `AreWithin(reach)`, `ToDtos()`, `ToAgentNodes()` |
| `workspaceProvisioner` (orchestrator) | links, worktrees, projects, agents | `Cut`, `Join`, `TakeBack`: where a Sub-agent works |
| `workspaceVo` (orchestrator) | directory, worktree, `createdForAgent` | `ToLink(agentID, projectID, now)`, nil in the project folder |
| `agentWaker` (orchestrator) | ways of waking, settings, the context that ends every try | `Wake`, `Try`, `CanBeWoken`, `IsReachable`, `Stop` |

`AgentUseCase` keeps the repository, the proxies, the projects, the chooser, the preparer and the delays, and coordinates.
It holds no mutex any more; the late `wakeOutlooks` dependency becomes an atomic pointer.

### `openBoards.Hold`: a start that must hold the Boards

```go
// Hold keeps every Board as it is while use runs. use calls commit once it needs the planned Board, which is verified
// or opened then; a Board opened for a use that fails is removed again.
func (b *openBoards) Hold(ctx context.Context, plan boardPlanVo, use func(commit func() (Board, error)) error) error
```

`commit` is a function because `Start` looks for a free place a second time **after** taking `boardMutex` and **before**
any Board is opened. Committing first would open and remove a Board in that case. `boardPlanVo` gets the project id.

`openBoards` never calls `liveAgents`, except through `use`; `liveAgents` never calls `openBoards`. So the order
`boardMutex` → `mutex` → `orderedRecords.mutex` follows from the structure, not only from comments.

### `liveAgents`, by file

| File | Methods |
|---|---|
| live set | `Announce(processID, agentID) (forget)`, `Enter`, `Change`, `AwaitProgramEnd`, `Retire`, `Lookup`, `FindOutput`, `FindByProcessIDs`, `RunningProgram`, `CheckHookOrigin`, `TakeSession`, `WatchForRest`, `RememberWorkGiven`, `QuietSubAgents`, `SettleQuietSpell`, `BeginStopping` |
| line | `Accept() (done, error)`, `Admit`, `AdmitNow`, `AdmitAgain`, `JoinLine`, `TakeNext`, `Release`, `AbandonStart`, `Withdraw`, `ClaimResume`, `WithQueuePosition`, `CountLiveOrWaiting`, `Recover` |
| freeze | `Freeze`, `Thaw`, `IsFrozen`, `IsPaused`, `FrozenProjectIDs`, `ProjectIDsWithAgents` |

| Method | Holds the lock for | Then |
|---|---|---|
| `AdmitAgain` | stopping check and admission; the first admission does not check stopping, as today | — |
| `JoinLine` | stopping check, queue time, enqueue, stage | writes; on failure leaves the line, or logs when the agent was taken out meanwhile |
| `Withdraw` | take, mark, stage | writes; on failure restores the place unless stopping |
| `ClaimResume` | stopping check, "is it live already", admission, claim | gives back the function that ends the claim |
| `Change(ctx, domain, change)` | change and stage | writes |
| `AbandonStart(ctx, domain, change)` | gives the place back, change and stage, as today | writes |
| `Enter(live)` | live set, pause if the project is frozen | gives back the function that writes the freeze record, called after `boardMutex` is released, as today |
| `Retire` | leaves the live set and keeps the output | see the sketch |

### Behaviour that moves to `runningAgent`

`Pause()`, `Continue()` (from `Freeze`, `Thaw`, `launch`) · `RequestStop(kind programState)` · `CollectOutput()`,
`CollectRest()` (pump and two-step drain) · `AwaitEnd(ctx, grace)` (wait, force, wait). `markProgramEnded` goes into
`liveAgents.AwaitProgramEnd`.

### Function by function

| Function | Steps today | Where they go | Left |
|---|---|---|---|
| `CloseBoard` (111 lines) | find by id or name; check members; pick whom to stop; close record; stop others; collect; stop caller last | `openBoards.Close(ctx, dto) (Board, RecordedAgentsDomain, error)`; `stopTogether`; `stopLast` | 4 |
| `StopWithTeam` (68) | read top; list the unended; split waiting from others; stop each; collect; stop caller last | `stopTogether`, `stopLast`, `RecordedAgentsDomain`, `StopAgentResultDto.WithStopped(ended)` | 5 |
| `stop` (101, nested 4) | find live; report exited; report stale; withdraw; put back; wait for a start; ask; wake a paused one; wait; force | `Stop` keeps the settling loop; `liveAgents.Withdraw`; `stopLive`. No `daemonStop bool` | 4 |
| `StopAll` | refuse new starts; drain; wait for starts; collect live; stop them | `liveAgents.BeginStopping() []*runningAgent`, then `stopLive` | 2 |
| `Start` (115) | choose program; make agent; accept; plan Board; admit; admit again; commit; join line; record; take back; launch; give place back | `liveAgents`, `openBoards`, `waitInLine` | 5 |
| `launch` (156) | prepare; start; register pid; commit Board; record; enter; freeze; watch; pump; end | `openBoards.Hold`, `liveAgents`, `runningAgent` | 5 |
| `startWaiting` (62) | take next; check Board; record a stop; check folder; launch; record failure | `TakeNext`, `openBoards.Find`, `AbandonStart`; one failure path, for an agent never launched and for a launch that failed | 4 |
| `resumeOne` (123) | check Board, program, folder; claim; admit; join line; record; launch; report | `openBoards.Find`, `ClaimResume`, `waitInLine` | 5 |
| `watchForRest` (nested 4) | tick; read state; compare; tell | `liveAgents.WatchForRest`; telling → `agentListeners` | nested 3 |
| `SpawnAgent` (107) | plan; choose; find the caller's worktree; locate; cut; or join; start; link; undo; describe | `workspaceProvisioner`, `workspaceVo`; one `return` | 5 |
| `SendMessage` (54) | read kind; sender; make message; recipient; answered message; rate; deliver; work given; notice | `SendMessageDto.MessageKind()` | 5 |
| `HandOut` (74) | check origin; settle the moment; reset the last hand-out; act; remember; rest | `HandOutDto.IsHookCall()`, `EffectiveMoment()`; remembering → `agentWakeState` | 5 |

### Sketches of the hardest

```go
// Start, after the agent is made, accepted (Accept) and its Board planned.
if admission == AdmissionQueue {
	queued := AgentDto{}
	err := u.boards.Hold(ctx, plan, func(commit func() (Board, error)) error {
		if admission, err = u.live.AdmitAgain(projectID); err != nil || admission == AdmissionStart {
			return err // no Board was opened
		}
		queued, err = u.waitInLine(ctx, domain, commit) // commit, AssignBoard, JoinLine, BoardName
		return err
	})
	if err != nil {
		return AgentDto{}, err
	}
	if admission == AdmissionQueue {
		go u.startWaiting(projectID)
		return queued, nil
	}
}
started, err := u.launch(ctx, domain, plan)
if err != nil {
	u.live.Release(projectID)
}
return started, err

// launch, after Prepare and proxy.Start. Deferred, in today's order: forget the pid, then remove the files on failure.
err = u.boards.Hold(ctx, plan, func(commit func() (Board, error)) error {
	board, err := commit()
	if err != nil {
		return err
	}
	domain.AssignBoard(board.ID)
	if err := u.live.Change(ctx, domain, domain.MarkRunning); err != nil {
		return err
	}
	live = newRunningAgent(...) // opens the screen only now, as today
	started, writeFreeze = u.live.Enter(live)
	started.BoardName = board.Name
	return nil
})
if err != nil {
	// Kill, wait, close: the program has ended before the start fails.
	return AgentDto{}, err
}
slog.Info("agent started", ...)
writeFreeze() // writes nothing unless the project is frozen
if live.resumed {
	u.live.WatchForRest(live, resumeRestPatience)
}
go live.CollectOutput()
go func() {
	defer close(live.done)
	exit := u.live.AwaitProgramEnd(live) // the place is free from here on
	go u.startWaiting(domain.ProjectID())
	ended, byItself := u.live.Retire(live, exit)
	u.releaseLaunchFiles(context.Background(), domain)
	if byItself {
		u.listeners.Ended(context.Background(), ended)
	}
}()
return started, nil

func (l *liveAgents) Retire(live *runningAgent, exit programExitVo) (ended EndedAgentDto, byItself bool) {
	live.CollectRest()
	// Change to exited, write, log a failure; then live.screen.End().
	// Under the lock: leave running, keep the output, read whether it ended by itself and the Daemon is not stopping.
	l.listeners.Gone(live.domain.ID())
	live.scrollback.Close()
	return ended, byItself
}

func (u *AgentUseCase) stopLive(ctx context.Context, live *runningAgent, kind programState) (AgentDto, error) {
	if live.RequestStop(kind) {
		_ = live.process.Signal(ProcessSignalTerminate)
		if u.live.IsPaused(live) { // read after the request, as today
			_ = live.process.Signal(ProcessSignalResume)
		}
		live.AwaitEnd(ctx, u.stopGracePeriod)
	} else {
		// Ended by itself: wait for its last output, or until ctx ends.
	}
	return u.Get(context.WithoutCancel(ctx), live.domain.ID())
}
```

`resumeOne` tells three kinds of failure of the waiting path apart: a closed Board leaves the agent alone, a failing
Board store or a stopping Daemon ends the whole call, and a record that cannot be written is reported as `failed`. So
`JoinLine` returns the last one as a small error type that keeps the text and unwraps to its cause.

### Read and left alone

`Type`, `StreamOutput`, `AgentDomain.CheckHookOrigin` (today `VerifyHookOrigin`), `NewSpawnPlanDomain`, `ListAgents`,
`ReportResult`, `Look`, `orderedRecords.write`: long or dense, but one subject and at most five steps. Scrollback, quiet
time, screen, token and message-rate models need renames at most.

## 2. Private methods

### Counts per type

Methods that their own type calls. For `runningAgent` and `orderedRecords`, whose unexported methods other types call,
see D1.

| Type | Today | After |
|---|---|---|
| `AgentUseCase` | 19 | **12** |
| `openBoards` | — | 2 |
| `liveAgents` | — | 2 |
| `agentListeners` | — | 1 (`tellActivity`) |
| `RecordedAgentsDomain` | — | 1 (`keep`) |
| `runningAgent` | 3, called by the use case | 0; exported-style names, called by `liveAgents` and the use case |
| `orderedRecords` | 3, called by the use case | 3, called by `liveAgents` only |
| `SpawnQueueDomain` | 2 | 2 |
| `AgentDomain` | 3 | 1 |
| `agent.Handler` | 2 | 3 |
| `OrchestratorUseCase` | 1 | 0 |
| `workspaceProvisioner` | — | 1 |
| `AgentWakeUseCase` | 8 | 4 |
| `agentWaker` | — | 0 |
| `QuietNoticeUseCase` | 1 | 1 |

### Every one that stays, with its callers

| Method | Callers |
|---|---|
| `AgentUseCase.launch` | `Start`, `startWaiting`, `resumeOne` |
| `AgentUseCase.startWaiting` | `Start`, `Stop`, `Thaw`, `ProjectOpened`, `launch`, `resumeOne` |
| `AgentUseCase.waitInLine` | `Start`, `resumeOne` |
| `AgentUseCase.resumeOne` | `ResumeProject` (D2) |
| `AgentUseCase.stopLive` | `Stop`, `StopAll` |
| `AgentUseCase.stopTogether`, `stopLast` | `CloseBoard`, `StopWithTeam` |
| `AgentUseCase.describe` | `Get`, `Stop` |
| `AgentUseCase.unendedBelow` | `StopAlone`, `StopWithTeam` |
| `AgentUseCase.notLiveError` (today `requireExisting`) | `SendInput`, `Resize` |
| `AgentUseCase.targetProjects` | `Freeze`, `Thaw` |
| `AgentUseCase.releaseLaunchFiles` | `launch`, `RecoverAfterRestart` |
| `openBoards.findOpenLocked` | `Plan`, `Find`, `Hold`, `Close` |
| `openBoards.createLocked` | `Open`, `Hold` |
| `agentListeners.tellActivity` | `Thawed`, `CameToRest`, `Gone` |
| `RecordedAgentsDomain.keep` | `OnBoard`, `Below`, `WorkingIn`, `Unended`, `Except` |
| `liveAgents.isStartingLocked` | `Lookup`, `ClaimResume` |
| `liveAgents.verifiedLocked` | `CheckHookOrigin`, `TakeSession` |
| `SpawnQueueDomain.book`, `hasRoom` | nearly all; `Admit` and `NextToStart` |
| `AgentDomain.queueTime` | `CompareQueueOrder`, on both agents compared |
| `Handler.toProtoWithWake` (today `listed`) | `StartAgent`, `ListAgents`, `GetAgent` |
| `Handler.resolveBoardProject` | `ListBoards`, `CloseBoard` |
| `Handler.projectWithinReach` | `ListAgents`, `resolveBoardProject` |
| `workspaceProvisioner.worktreeOf` | `Cut`, `Join` |
| `AgentWakeUseCase.wakeStateOf` | `Deliver`, `HandOut`, `AgentThawed`, `AgentCameToRest` |
| `AgentWakeUseCase.takeUnreadLocked` | `HandOut`, in three places |
| `AgentWakeUseCase.recordRestLocked` | `HandOut`, `AgentThawed`, `AgentCameToRest` |
| `AgentWakeUseCase.followUpTry` (today `checkTry`) | `FollowUpTries` (today `CheckTries`); frames the wake state's lock, which must be free before `Deliver` |
| `QuietNoticeUseCase.deliverToParent` | `GiveDueNotices`, `AgentEnded` |

### What becomes of the others

| Today | Verdict |
|---|---|
| `planBoard`, `commitBoardLocked`, `rollbackBoardLocked`, `attachBoardNames` | `openBoards.Plan`, inside `Hold`, inside `Hold`, `AttachNames` |
| `liveAgent`, `withQueuePosition`, `watchForRest` | Methods of `liveAgents` |
| `activeWorkingIn` | `RecordedAgentsDomain.WorkingIn` |
| `stop` | `Stop`, `stopLive` and `liveAgents.Withdraw` |
| `nextQueuedAtLocked` | `SpawnQueueDomain.NextQueuedAt()`; `Enqueue` learns the time of agents recovered after a restart |
| `markProgramEnded`, `notResumableError`, `recordedProgram` | Inline |
| `toolErrorOf` | Inline into `callDaemon`; its two assertions then drive `callDaemon`, same expected values |
| `wakeLocked`, `tryLocked`, `isReachable`, `canBeWoken` | Methods of `agentWaker` |
| `newOrderedRecords` | Constructor, stays |
| `unifiedDiff`, `add*Tools` | Stay (D3, D4) |

## 3. Duplicated code

| What | Places | Home |
|---|---|---|
| Stop these at the same time | `CloseBoard`, `StopWithTeam` | `stopTogether` |
| Stop the caller last | `CloseBoard`, `StopWithTeam` | `stopLast` |
| Commit the Board, join the line, record, take back | `Start`, `resumeOne` | `waitInLine` over `openBoards.Hold` and `liveAgents.JoinLine` |
| Refuse when stopping, count the start | `Start`, `ResumeProject` | `liveAgents.Accept` |
| Give the place back | `Start`, `resumeOne`, waiter in `launch` | `liveAgents.Release` |
| Pause a program | `Freeze`, `launch` | `runningAgent.Pause` |
| Tell every listener | `Thaw`, `watchForRest`, `launch` | `agentListeners` |
| One DTO through `attachBoardNames` | `Get`, `stop` twice | `describe` |
| Remove launch files and log | `launch` twice, `RecoverAfterRestart` | `releaseLaunchFiles` |
| Live agent plus origin check | `RecordProgramSession`, `VerifyHookOrigin` | `liveAgents.verifiedLocked` |
| Records to agent nodes | `unendedBelow`, `ProjectAgentsOf` | `RecordedAgentsDomain.ToAgentNodes` |
| Project reference within reach | `Handler.ListAgents`, `resolveBoardProject` | `projectWithinReach` |
| "Has ended" (exited, or program just ended) | `Authenticate`, `NoticeAbout`, `ParentToTell` | `AgentWakeUseCase.HasEnded(agent)` |
| Last message between two agents, none is fine | `give` twice, `Look` | `AgentWakeUseCase.LastBetween(...) (Message, bool, error)`; it owns every Inbox |

Alike but **not** the same, left apart: finding a worktree by folder in `worktreeOf` and in `ListAgents` (only the first
skips an empty checkout path); `StopAll`'s loop (live agents, other stop kind, no result).

## 4. Renames

### Renamed by the lead at the end of phase 4 (used by more than one area)

| Old | New | Used in |
|---|---|---|
| `AgentWorktree.Cut` | `CreatedForAgent`, with `gorm:"column:cut"` | sqlite tests; UL-MAP row |
| `IMessageRepository.HasUnreadWaking` | `HasUnreadWakingMessage` | sqlite repository and test |
| `OrchestratorUseCase.AgentOfToken` | `FindAgentByToken` | `authorization` |
| `AgentUseCase.UseWakeOutlookReader` | `SetWakeOutlookReader` | `cmd/cajex` |
| `TurnReminder` (`AgentDto`, `TeamAgentDto`, capability) | `ReceivesTurnReminders` | `agentprogram`; the JSON and proto names stay |
| `HookServer` (capability) | `HasHookServer` | `agentprogram` |
| `AgentWakeUseCase.CheckTries`, `checkTry` | `FollowUpTries`, `followUpTry` (D9) | `job` |
| `IAgentRepository.FindAll`, `FindActive` | `List`, `ListActive` | sqlite repository and test |
| `IBoardRepository.FindByIDs` | `ListByIDs` | sqlite repository and test |

### Renamed in this area

| Old | New | Reason |
|---|---|---|
| `VerifyHookOrigin` (use case, `AgentDomain`, `IAgentRunner`) | `CheckHookOrigin` | A rule that answers only with an error |
| `SpawnDepthLimitDomain.Check` | `CheckDepth` | Check what? |
| `AgentUseCase.requireExisting` | `notLiveError` | It always returns an error: which one |
| `QuietNoticeUseCase.give` | `deliverToParent` | The rule's own example |
| `AgentUseCase.WorkGiven` (and `IAgentRunner`) | `RememberWorkGiven` | An action named like data |
| `AgentDomain.ReportProgramSession` | `AcceptProgramSession` | The agent takes the report. The use case method and the RPC of the same name stay |
| `AgentDomain.RunBelowHost(hosted)` | `RecordHost(hosted)` | Runs nothing |
| `Handler.listed` | `toProtoWithWake` | A participle for a conversion |
| `handOutVo.with` | `agentWakeState.RememberHandedOut` | With what? |
| `AgentWakeDomain.Marked()`, `marked` | `WithWakingGivenUp()`, `wakingGivenUp` | Marked as what? |
| `AgentWakeDomain.refused` | `tryRefused` | Subject missing |
| `takeLocked`, `restLocked` | `takeUnreadLocked`, `recordRestLocked` | Object missing |
| `AgentScreenDomain.armed`, `failed`, `ended` | `comparisonDue`, `drawingFailed`, `lastOutput` | `ended` holds lines, not a yes or no |
| `agentRecordLog.staged`, `stored`, `ended` | `lastStaged`, `lastStored`, `isFinal` | Numbers named like yes/no |
| `AgentUseCase.closerStopDelay` | `callerStopDelay` | Also used for a team |
| `FreezeDto.All` | `AllProjects` | All of what? |

## 5. Signatures

| Today | Instead |
|---|---|
| `commitBoardLocked` returns four results | Gone: `commit` in `openBoards.Hold` gives `(Board, error)`, and `Hold` remembers what it opened |
| `NewMessageDomain`, six parameters | `(MessageDraftDto, now)` |
| `stop(…, daemonStop bool)`, `requestStop(daemonStop bool)` | `programState` as the kind of stop |
| `launch(…, create bool, …)`, `orderedRecords.stage(domain, create bool)` | `AgentDomain` knows whether it was recorded: set by `ToDomain()` and by `stage` under the lock |
| `SpawnQueueDomain.Admit(projectID, queueWhenFull bool)` | `Admit` (waits when full) and `AdmitNow` |
| `AgentWakeDomain.WithTimePassed(now, counts bool)` | `WithTimeWaited(now)` and `WithTimeSkipped(now)` |
| `IBoardRepository.ListByProject(…, includeClosed bool)` | `ListByProject` and `ListOpenByProject`; done here with the sqlite repository and its test, then `refactor-edges` is told |

`launch` can call `AssignBoard` always: an agent that was recorded before is planned with its own Board id.
Constructors with many injected dependencies are exempt.

## 6. Statements and comments

| Place | Change |
|---|---|
| `CloseBoard` | `var targetName`, `var record`, `var err` disappear with the move |
| `startWaiting` | `var err error` assigned in branches disappears with the single failure path |
| `StopAll` | `group.Add` / `go` / `Done` → `group.Go`, as elsewhere |
| `scrollback_domain.go:84`, `token_domain.go:45` | `append([]byte(nil), x...)` → `bytes.Clone(x)` |
| `tryLocked` (then `agentWaker.Try`) | `err := error(ErrNoWayToWake)`, then overwritten → return early in the goroutine |
| `openBoards.findOpenLocked`, `AttachNames` | Ask `BoardDomain.IsClosed()`, which only tests use today |
| `agent/dto.go:100` | "before this change" → name the state: recorded with no supported Agent Program |
| `orchestrator/usecase.go:92`, `launch.go:65`, `HandOut` | Overlong or broken comment lines: rewrap |
| Locals `project`, `launch` in `Start`; `project` in `ProjectIDOf` and twice in `orchestrator/usecase.go` | → `owner`, `chosen`: they hide a package or a method name |

Leave `append([]string{}, x...)` in the MCP deliveries: it turns nil into an empty list, so the JSON shows `[]`, not
`null`. `slices.Clone` would change the output.

`refactor-edges` adds `ProgramLaunchDto.BridgeEnvironment()` and `ProcessSpecDto.EnvironmentOver(base)` itself in phase 3.
The random identifiers of agents, Boards and messages come from `utilities/identifier` once area `core` has it.

## 7. Visible from outside (list only, not changed)

| Name | Why it reads badly |
|---|---|
| Message kind `message`, stored and on the wire | It means a Request; senders write `request` |
| Column `cut` | See D6 |
| `WakeCallReplaced` ("replaced") | Also the answer when nobody is ever woken |
| Text of `ErrTurnMomentUnknown` | Does not name `hand_out_refused` among the moments |
| `seq` of a Session Report | Abbreviation |

## 8. Risks

**Lock order, unchanged:** `openBoards.mutex` (today `boardMutex`) → `liveAgents.mutex` → `orderedRecords.mutex`; and
`agentWakeState.mutex` → `liveAgents.mutex`. Listeners are never called while `liveAgents.mutex` is held.

| Risk | Pinned by |
|---|---|
| An agent is in `running` before it leaves `starting`; the pid is known before `boardMutex` is taken | `Start_Boards` (pid registered), `Stop_WhileStarting`, `LiveAgentByProcessIDs` |
| A Board closing during a start either kills the program or sees the agent | `Start_Boards` (closed while starting); acceptance "does not survive the close" |
| A Board opened by a failed start is removed again | `Start_Boards` (rollback, both paths) |
| The place is free before the last output is collected | `ThePlaceIsFreedWhenTheProgramEnds…` |
| Order of ending: exit recorded, files removed, end told, `done` closed | `LaunchFilesAreRemovedBeforeAStopReturns`, `TellsWhenAnAgentEndsByItself` |
| A queued stop that cannot be recorded goes back to its place in the line | `Stop_QueuedAgentThatCannotBeRecorded` |
| Waiting agents are stopped before the others, the caller last | `StopAloneAndStopWithTeam`, `CloseBoard` |
| Records are written outside the lock, in order | `RecordsAreWrittenOutsideTheLock`, `OrderedRecords` |
| Nothing is delivered while a wake state is locked | `AgentWakeUseCase_CheckTries` (told once, which wakes the parent) |

Tests reach into private fields on 16 lines: `queue` (6), `mutex` (4), `stopping` (2), `boardMutex` (2), `liveAgent` (1),
`closerStopDelay` (1). They are pointed at the new place; expected values stay.

**Uncovered: a test is needed before the move.** All of them come first, in commit 1.

| Behaviour | Needed by commit |
|---|---|
| `CloseBoard`: the record cannot be updated, so nobody is stopped; one member that cannot be stopped is left out of the result | 3, 8 |
| `Stop`: the caller gives up while an agent that ended by itself is still collecting output | 7 |
| `Start`: a place frees between the two admissions, so the agent starts instead of waiting, and no Board is opened twice | 9 |
| `Start`: the Project is frozen, or the Board closed, between the two admissions | 9 |
| `resumeOne` while waiting: Board closed, Daemon stopping, record cannot be written | 9 |
| `startWaiting`: a waiting agent on no Board or on a closed one never starts and ends as stopped | 10 |

Not reachable, so no test: `resumeOne` handles an error of `domain.Resume()`, although it checked `IsResumable` on the
same private copy just before. `ClaimResume` treats it like any refusal.

**Differences accepted on purpose**

| Difference | Why it is harmless |
|---|---|
| `resumeOne` keeps `boardMutex` while it takes a failed entry out of the line | `Start` does so today; same lock order |
| `StopWithTeam` reads the delay before its goroutine starts | `CloseBoard` does so today; the value never changes while running |
| Log texts (D5) | Keys stay the same |

## 9. Commits

Each is green on its own (`go build`, `go vet`, lint, unit tests with `-race`); acceptance tests after 6, 10 and 16.

| # | Commit |
|---|---|
| 1 | `test(agent)`: pin the uncovered behaviour of section 8 |
| 2 | `refactor(agent)`: inline `notResumableError` and `recordedProgram`; `RecordedAgentsDomain`, `describe`, `releaseLaunchFiles`, `projectWithinReach` |
| 3 | `refactor(agent)`: `openBoards` |
| 4 | `refactor(agent)`: `agentListeners` |
| 5 | `refactor(agent)`: `liveAgents` takes the lock and its state; queries, sessions, quiet time, freeze, watch for rest |
| 6 | `refactor(agent)`: `liveAgents` owns the line; the queue owns queue times; `AdmitNow`; no `create` parameter |
| 7 | `refactor(agent)`: `runningAgent` pauses, continues and ends its program; `Withdraw`, `stopLive`, `Stop`, `StopAll` |
| 8 | `refactor(agent)`: `stopTogether` and `stopLast`; `CloseBoard`, `StopWithTeam` |
| 9 | `refactor(agent)`: `waitInLine`, `ClaimResume`; `Start`, `resumeOne` |
| 10 | `refactor(agent)`: `Enter`, `Retire`, `AbandonStart`; `launch`, `startWaiting` |
| 11 | `refactor(orchestrator)`: `workspaceProvisioner`; `SpawnAgent` |
| 12 | `refactor(orchestrator)`: `HasEnded`, `LastBetween`, `MessageDraftDto`; `SendMessage` |
| 13 | `refactor(orchestrator)`: `agentWaker`; `HandOut`; `callDaemon` |
| 14 | `refactor`: `ListOpenByProject`, with the sqlite repository and its test |
| 15 | `refactor`: renames in this area, one commit per package |
| 16 | `style`: statements and comments of section 6 not already gone |

## 10. Deviations in phase 3

| Design | Code | Why |
|---|---|---|
| Commit 14 comes late | `ListOpenByProject` was the first commit | Area `edges` waited for it |
| `create` goes with commit 6 | A commit of its own, before `openBoards` | It stands alone |
| `waitInLine`, `ClaimResume`, `AbandonStart` in commits 9 and 10 | With `openBoards` and with the line | Both objects need them to be complete; a step in between would have been thrown away |
| Commits 12 and 13 | `LastBetween` came with `agentWaker`; `callDaemon` is a commit of its own | Same file; the other is independent |
| `agentListeners`, `RecordedAgentsDomain`: no private method | One each: `tellActivity` with three callers, `keep` with five | The same loop would stand there three and five times |
| `Lookup` answers whether an agent is live | It answers the live agent or nil, and whether it is launching | It also serves the plain look-up |
| — | `ClaimResume` refuses an agent that is live already with the unexported `errAlreadyLive` | `resumeOne` leaves such an agent alone and has to tell it from the other refusals |
| Separate checks for "on no Board" | `findOpenLocked` answers `ErrBoardClosed` for an empty id | Both cases were treated alike in `resumeOne` and `startWaiting` |
| `commit` and `Find` give a `Board` | They give a `BoardDomain` | Callers ask it for name and id |
| — | The `ErrBoardRequired` for a plan with neither id nor name is gone from the commit of a Board | `Plan` refuses it before; it could not be reached |
| — | `stopTogether` and `stopLast` take what to do with a failure | Each place keeps its own log text and keys |
| — | `stopLast` in `CloseBoard` uses `context.WithoutCancel(ctx)`, not `context.Background()` | One way for both callers; the stop goes on after the call in both |
| — | A map from the kind of stop to the exit reason replaces a `switch` | Shorter |
| `workspaceVo.IsWorktree()` | Not made; `ToLink` gives nil | Nobody else asked |
| Local `launch` in `Start` becomes `chosen` | `program` | Says what it is |

Two places where a test asserts or waits for something else than before, agreed with the lead:

- `TestAgentUseCase_CloseBoard`, "stops run in parallel …": the order of the signals (both programs get Terminate before
  either gets Kill) replaces `elapsed < 150ms`. Tests assert no running times, and this one failed on a busy machine
  before this work as well. Checked once: with the stops one after the other it fails.
- `testGrace` in `internal/agent` is 5 s instead of 50 ms, except in the tests that want the kill, and tests that slept
  until the Daemon was stopping wait for it. With 50 ms a busy machine killed programs that were about to end politely.

### Old names in documents of earlier features

What `ARCH.md` files mention and this area renamed or moved. Found by comparing the declared names of both packages before
and after, and searching `.sdd` and `docs` for those that are gone. Reviews, contracts and reports are history and are not
listed; `docs/` and `.sdd/UL-MAP.md` mention none. The lead changes them at the end of phase 4.

| Old | New, or who has the job now | Mentioned in |
|---|---|---|
| `VerifyHookOrigin` | `CheckHookOrigin` | `2026-12-23-agent-team-tools` 146; `2026-12-24-agent-wake` 189 |
| `WorkGiven` | `RememberWorkGiven` | `2026-12-24-agent-wake` 133, 356 |
| `AgentDomain.ReportProgramSession` | `AgentDomain.AcceptProgramSession`; the RPC and `OrchestratorUseCase.ReportProgramSession` keep the name | `2026-12-13-hook-reported-sessions` 25, 190 |
| `SpawnDepthLimitDomain.Check`, `depthLimit.Check` | `CheckDepth` | `2026-12-09-guardrails` 77, 185, 305–310 |
| `FreezeDto.All`, `Freeze{All}` | `AllProjects`; `all` in the proto stays | `2026-12-09-guardrails` 63, 327 |
| `closerStopDelay` | `callerStopDelay` | `2026-12-14-boards` 83, 132 |
| `planBoard` | `openBoards.Plan` | `2026-12-14-boards` 9 |
| `IBoardRepository.ListByProject(projectID, includeClosed)` | `ListByProject` (all) and `ListOpenByProject` | `2026-12-14-boards` 61, 82 |
| The Board names filled by the use case | `openBoards.AttachNames` | `2026-12-14-boards` 82 |
| `queue.Admit(projectID, true)`, `Admit(projectID, queueWhenFull)` | `Admit` (waits when full) and `AdmitNow`; reached through `liveAgents`, for a resume through `ClaimResume` | `2026-12-13-agent-session-resume` 82, 228; `2026-12-09-guardrails` 62, 146 |
| `u.mutex`, `u.running`, `u.starting`, `u.resuming`, `u.stopping`, `inFlight`, the queue, as state of `AgentUseCase` | The same fields of `liveAgents` | `2026-12-09-agent-authorization` 77, 187, 190; `2026-12-09-guardrails` 62, 146, 158; `2026-12-13-agent-session-resume` 75, 81, 88, 104, 176; `2026-12-13-hook-reported-sessions` 26, 64, 71 |
| `AgentUseCase.endedOutputs` | `liveAgents.endedOutputs` | `2026-12-09-daemon-lifecycle` 72, 73 |
| `markProgramEnded()` | Inline in `liveAgents.AwaitProgramEnd` | `2026-12-13-agent-session-resume` 104 |
| `NewMessageDomain(projectID, sender, recipientID, kind, body, now)` | `NewMessageDomain(MessageDraftDto, now)` | `2026-12-09-orchestrator-mcp` 122; its use in 178, 180 |

Same words, other things, not to be changed: `Check` in `2026-12-09-skeleton` (`HealthService.Check`), `All` in
`2026-12-09-diff-content` and `2026-12-09-review-page`, `requestStop` in `2026-12-11-daemon-background`, `u.mutex` in
`2026-12-22-terminals-split-rename`, `stopping` in `2026-12-10-followup-core` (`ShellUseCase`), and `running`, `starting` as agent states.
