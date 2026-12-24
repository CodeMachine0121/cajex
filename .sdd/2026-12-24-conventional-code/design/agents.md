# Design — area `agents`

**Covers:** `internal/agent`, `internal/orchestrator` · **Read at:** 14610ff · **Status:** proposed, no code changed

Every production file was read. Baseline: the unit tests of both packages pass (statement coverage 94.1 % and 98.8 %).
Not run for this design: acceptance tests, `-race`, lint.

"Uncovered" below means that no unit test of the package runs the line; an acceptance test may still do so.

## Decisions needed

| # | Question | Proposal |
|---|---|---|
| D1 | A method of one type that another type calls once (today `runningAgent.requestStop`): is it a "single-use private method"? | No. It is behaviour living with its data, which is what the rule asks for. Only a method its **own** type calls once counts |
| D2 | Two methods with one caller that do not merely frame a lock: `followToEnd` (the body of a goroutine) and `resumeOne` (releases a per-agent claim with `defer`, which a loop body cannot) | Accept both as named exceptions. The alternative is a 40-line function literal in `launch` and a hand-released claim in a loop |
| D3 | The five `add*Tools` functions, each called once by `NewToolServer` | Keep: each is one group of registrations of one kind. Inlining makes one function of about 300 lines |
| D4 | `unifiedDiff`, used once, on a generated proto type that can have no method | Keep as a stateless formatter (exception in `code-style.md`) |
| D5 | Two pairs of log **messages** (not keys) differ only because the code was written twice | Use one text: "record queued agent" (drops "record queued resumed agent") and "record agent start failure" (drops "record queued agent stop on closed board"). If log messages count as visible, the shared method takes the text as a parameter |
| D6 | `AgentWorktree.Cut` → `CreatedForAgent`, while "Cut Worktree" is a confirmed term in `UL-MAP.md` | Rename the bool only, pin the column with `gorm:"column:cut"`, and keep `CutWorktreeVo`, `WorktreeCutFor`, `FindCutByWorktreeID` |
| D7 | `HandOut`: may each turn moment become its own method, as the target of a dispatch table? | No: keep the `switch` in place and move the bookkeeping to `agentWakeState` |

## 1. Moves

### New homes

| New | Kind | State and responsibility | Used by |
|---|---|---|---|
| `ProjectAgentsDomain` | Domain Model over `[]Agent` | The recorded agents of one project: `OnBoard(id)`, `Below(id)`, `Unended()`, `Except(ids)`, `Includes(id)`, `AreWithin(reach)`, `ToDtos()`, `ToAgentNodes()` | `CloseBoard`, `unendedBelow`, `StopWithTeam`, `ProjectAgentsOf` |
| `agentListeners` | object, like `orderedRecords` | Who is told about agents, with its own mutex: `Thawed`, `CameToRest`, `Gone`, `Ended` | `Thaw`, `watchForRest`, `retire`; replaces three clone-and-loop places |
| `committedBoardVo` | value | Board id, name, and whether this start opened it | `commitBoardLocked`, `rollbackBoardLocked` |
| `launchedAgentVo` | value | What entering the live set gives: the live agent, its DTO, the freeze still to be written | `launch` |
| `workspaceProvisioner` (orchestrator) | object | Owns links, worktrees and projects; where a Sub-agent works: `Cut`, `Join`, `TakeBack`. `worktreeOf` becomes its private method, shared by `Cut` and `Join` | `SpawnAgent` |
| `workspaceVo` (orchestrator) | value | Directory, worktree, `createdForAgent`; `ToLink(agentID, projectID, now)` | `SpawnAgent` |

### Behaviour that moves to `runningAgent`

| Method | Taken from |
|---|---|
| `Pause()`, `Continue()` | signal, status mark and screen, written in `Freeze`, `Thaw` and `launch` |
| `RequestStop(kind programState)` | `requestStop(daemonStop bool)` |
| `WaitForProgram() (code, ExitReason)` | the waiter in `launch`; `markProgramEnded` is inlined here |
| `CollectOutput()`, `CollectRest()` | the pump and the two-step drain in `launch` |
| `AwaitEnd(ctx, grace)` | wait, then force, then wait, at the end of `stop` |

### Private methods shared by several callers

| Method | Callers | Does |
|---|---|---|
| `stopTogether(ctx, agents, logger, what) []AgentDto` | `CloseBoard`, `StopWithTeam` | Stops all at the same time, logs failures, returns the ended ones in the given order |
| `stopLast(ctx, agentID, logger, what)` | `CloseBoard`, `StopWithTeam` | Stops the caller after `callerStopDelay`, on a detached context, once it was answered |
| `stopLive(ctx, live, kind)` | `Stop`, `StopAll` | Ends a live agent and reports it |
| `describe(ctx, domain) (AgentDto, error)` | `Get`, `Stop` (exited), `withdrawQueued` | Queue position and Board name of one agent |
| `acceptStart() error` | `Start`, `ResumeProject` | Refuses when stopping, else counts the start in `inFlight` |
| `joinLineLocked(ctx, domain, plan)` | `admitOrWait`, `resumeOne` | Commit the Board, join the line, record, take it all back on failure |
| `releasePlace(projectID)` | `Start`, `resumeOne`, `followToEnd` | Gives a place back under the lock |
| `recordChange(ctx, domain, change, what)` | `followToEnd`, `startWaiting` | Change and stage under the lock, write after it |
| `openBoard(ctx, boardID)` | `resumeOne`, `startWaiting` | `findOpenBoardLocked` within `boardMutex` |
| `isPaused(live)` | `Type`, `stopLive` | Reads the frozen mark under the lock |
| `releaseLaunchFiles(ctx, domain)` | `launch`, `retire`, `RecoverAfterRestart` | Same call, same log text, three times today |
| `verifiedProgramLocked(agentID, origin)` | `RecordProgramSession`, `VerifyHookOrigin` | Finds the live agent and checks where the call comes from |
| `projectWithinReach(ctx, reference, reach)` on `Handler` | `ListAgents`, `resolveBoardProject` | Reference to id, or `ErrOutsideReach` |

### Function by function

| Function | Steps today | Where they go | Left |
|---|---|---|---|
| `board_usecase.go:CloseBoard` (111 lines) | find by id or name; check members; pick whom to stop; close record; stop others; collect the stopped; stop caller last | locked half → `closeBoardRecord` (frames `boardMutex` with `defer`); picking → `ProjectAgentsDomain`; stops → the shared pair | 4 |
| `team_stop_usecase.go:StopWithTeam` (68) | read top; list the unended; split waiting from others; stop each; collect; stop caller last | `stopTogether`, `stopLast`, `ProjectAgentsDomain`; collecting → `StopAgentResultDto.WithStopped(ended)` | 5 |
| `stop_usecase.go:stop` (101, nested 4) | find live; report exited; report stale; withdraw queued; put back on failure; wait for a start; ask; wake a paused one; wait; force | `Stop` keeps the settling loop; `withdrawQueued` frames the lock; ending → `stopLive` | 4 |
| `stop_usecase.go:StopAll` | refuse new starts; drain lines; wait for starts; collect live; stop them | Passes the live agents to `stopLive` instead of ids; `daemonStop bool` goes | 5 |
| `usecase.go:Start` (115) | choose program; make agent; accept; plan Board; admit; admit again; commit Board; join line; record; take back; launch; give place back | `acceptStart`, `admitOrWait` (frames `boardMutex`), `joinLineLocked`, `releasePlace` | 5 |
| `usecase.go:launch` (156) | prepare files; start program; register pid; commit Board; record; enter live set; freeze; watch for rest; pump; wait for the end and nine steps of ending | `enterLiveSet` (frames `boardMutex`); `runningAgent`; `followToEnd` (D2); `retire` (frames the lock) | 5 |
| `usecase.go:startWaiting` (62) | take next; check Board; record a stop; check folder; launch; record failure | `takeNextToStart` (frames the lock), `openBoard`, `recordChange`; one failure path instead of two | 4 |
| `resume_usecase.go:resumeOne` (123) | check Board; check resumable; check folder; claim; admit; join line; record; launch; report | `openBoard`; `claimResume` (frames the lock); `joinLineLocked`; `releasePlace` | 5 |
| `rest_usecase.go:watchForRest` (nested 4) | tick; read state; compare; tell | telling → `agentListeners.CameToRest` | nested 3 |
| `orchestrator/usecase.go:SpawnAgent` (107) | plan; choose program; find the caller's worktree; locate; cut; or find target and join; start; link; undo; describe | `workspaceProvisioner`, `workspaceVo`; one `return` instead of two | 5 |
| `orchestrator/usecase.go:SendMessage` (54) | read kind; sender; make message; recipient; answered message; rate; deliver; work given; notice | kind and reply address → `SendMessageDto.MessageKind()` | 5 |
| `agent_wake_usecase.go:HandOut` (74) | check origin; settle the moment; reset the last hand-out; act on the moment; remember messages; rest | settling → `HandOutDto.IsHookCall()` and `EffectiveMoment()`; remembering → `agentWakeState` | 5 |

### Sketches of the hardest

```go
func (u *AgentUseCase) CloseBoard(ctx context.Context, dto CloseBoardDto) (CloseBoardResultDto, error) {
	board, unended, err := u.closeBoardRecord(ctx, dto) // holds boardMutex, released with defer
	if err != nil {
		return CloseBoardResultDto{}, err
	}
	logger := slog.With("board", board.Name)
	result := CloseBoardResultDto{StoppedAgentIDs: []string{}}
	for _, ended := range u.stopTogether(context.WithoutCancel(ctx), unended.Except(dto.CallerAgentID).ToDtos(), logger, "stop agent while closing board") {
		result.StoppedAgentIDs = append(result.StoppedAgentIDs, ended.ID)
	}
	if unended.Includes(dto.CallerAgentID) {
		result.StoppedAgentIDs = append(result.StoppedAgentIDs, dto.CallerAgentID)
		u.stopLast(ctx, dto.CallerAgentID, logger, "stop board closer")
	}
	return result, nil
}

// Start, after the agent is made, accepted and its Board planned.
admission, err := admit(project.ProjectID) // queue.Admit or queue.AdmitNow, under the lock
if err != nil {
	return AgentDto{}, err
}
if admission == AdmissionQueue {
	queued, again, err := u.admitOrWait(ctx, domain, plan) // boardMutex; admits a second time, as today
	if err != nil || again == AdmissionQueue {
		return queued, err
	}
}
started, err := u.launch(ctx, domain, plan)
if err != nil {
	u.releasePlace(project.ProjectID)
}
return started, err

// launch, after Prepare and proxy.Start. The two defers keep their order: forget the pid, then remove the files.
launched, err := u.enterLiveSet(ctx, domain, process, plan) // boardMutex: commit Board, record, live set, pause if frozen
if err != nil {
	// Kill, wait, close: the program has ended before the start fails.
	return AgentDto{}, err
}
slog.Info("agent started", ...)
u.records.writeAll(ctx, launched.freeze, "record agent freeze")
if launched.live.resumed {
	u.watchForRest(launched.live, resumeRestPatience)
}
go launched.live.CollectOutput()
go u.followToEnd(launched.live)
return launched.dto, nil

func (u *AgentUseCase) followToEnd(live *runningAgent) {
	defer close(live.done)
	code, reason := live.WaitForProgram()
	u.releasePlace(live.domain.ProjectID())
	go u.startWaiting(live.domain.ProjectID())
	live.CollectRest()
	u.recordChange(context.Background(), live.domain, func() { live.domain.MarkExited(code, reason, time.Now()) }, "record agent exit")
	live.screen.End()
	u.retire(live, reason) // leave the live set (lock) → tell Gone → close scrollback → remove files → tell Ended
}

func (u *AgentUseCase) stopLive(ctx context.Context, live *runningAgent, kind programState) (AgentDto, error) {
	if live.RequestStop(kind) {
		_ = live.process.Signal(ProcessSignalTerminate)
		if u.isPaused(live) { // read after the request, as today
			_ = live.process.Signal(ProcessSignalResume)
		}
		live.AwaitEnd(ctx, u.stopGracePeriod)
	} else {
		// Ended by itself: wait for its last output, or until ctx ends.
	}
	return u.Get(context.WithoutCancel(ctx), live.domain.ID())
}
```

`SpawnAgent` after the checks: `workspace, err := u.workspaces.Cut(...)` or `Join(...)`; start; on failure
`errors.Join(err, u.workspaces.TakeBack(cleanup, workspace))`; link when `workspace.IsWorktree()`; describe once with
the reminders.

### Read and left alone

`planBoard`, `attachBoardNames`, `Freeze`, `Thaw`, `Type`, `StreamOutput`, `AgentDomain.VerifyHookOrigin`,
`NewSpawnPlanDomain`, `ListAgents`, `ReportResult`, `Look`, `orderedRecords.write`, `wakeLocked`: long or dense, but one
subject and at most five steps. Scrollback, quiet time, screen, token and message-rate models need renames at most.

## 2. Single-use private methods and functions

| Name | Verdict |
|---|---|
| `runningAgent.markProgramEnded` | Inline into `WaitForProgram` |
| `runningAgent.requestStop` | Becomes `RequestStop(kind)`; called by the use case, not by its own type (D1) |
| `AgentDomain.notResumableError`, `AgentDomain.recordedProgram` | Inline |
| `AgentDomain.queueTime` | Keep: one caller, but called on both agents compared |
| `AgentUseCase.planBoard` | Keep: frames `boardMutex` |
| `AgentUseCase.resumeOne` | Keep (D2) |
| `AgentUseCase.nextQueuedAtLocked` (two callers today, one after `joinLineLocked`) | Move to `SpawnQueueDomain.NextQueuedAt()` with `lastQueuedAt`; `Enqueue` learns the time of agents recovered after a restart |
| `newOrderedRecords` | Keep: constructor |
| `AgentWakeUseCase.checkTry` | Keep: frames the wake state's lock, which must be free before `Deliver` |
| `toolErrorOf` | Inline into `callDaemon`; its two assertions then drive `callDaemon`, same expected values |
| `unifiedDiff` | Keep (D4) |
| `addTeamTools`, `addProgramTools`, `addAgentTools`, `addWorktreeTools`, `addBoardTools` | Keep (D3) |

New ones this design adds, each framing a lock: `closeBoardRecord`, `admitOrWait`, `enterLiveSet`, `retire`,
`takeNextToStart`, `claimResume`, `withdrawQueued`. Also new: `followToEnd` (D2).

## 3. Duplicated code

| What | Places | Home |
|---|---|---|
| Stop these at the same time | `CloseBoard`, `StopWithTeam` | `stopTogether` |
| Stop the caller last | `CloseBoard`, `StopWithTeam` | `stopLast` |
| Join the line, record, take back | `Start`, `resumeOne` | `joinLineLocked` |
| Refuse when stopping, count the start | `Start`, `ResumeProject` | `acceptStart` |
| Give the place back | `Start`, `resumeOne`, waiter in `launch` | `releasePlace` |
| Pause a program | `Freeze`, `launch` | `runningAgent.Pause` |
| Tell every listener | `Thaw`, `watchForRest`, `launch` | `agentListeners` |
| One DTO through `attachBoardNames` | `Get`, `stop` twice | `describe` |
| Remove launch files and log | `launch` twice, `RecoverAfterRestart` | `releaseLaunchFiles` |
| Live agent plus origin check | `RecordProgramSession`, `VerifyHookOrigin` | `verifiedProgramLocked` |
| Records to agent nodes | `unendedBelow`, `ProjectAgentsOf` | `ProjectAgentsDomain.ToAgentNodes` |
| Project reference within reach | `Handler.ListAgents`, `resolveBoardProject` | `projectWithinReach` |
| "Has ended" (exited, or program just ended) | `Authenticate`, `NoticeAbout`, `ParentToTell` | `AgentWakeUseCase.HasEnded(agent)` |
| Last message between two agents, none is fine | `give` twice, `Look` | `AgentWakeUseCase.LastBetween(...) (Message, bool, error)`; it owns every Inbox |

Alike but **not** the same, left apart: finding a worktree by folder in `worktreeOf` and in `ListAgents` (only the first
skips an empty checkout path); `StopAll`'s loop (live agents, other stop kind, no result).

## 4. Renames

"Outside" = used outside this area, found by searching for the name.

| Old | New | Reason | Outside |
|---|---|---|---|
| `AgentWorktree.Cut` | `CreatedForAgent` | A bool that says nothing alone (D6) | **edges**: `sqlite` tests; the column stays `cut`. Also the UL-MAP row |
| `IMessageRepository.HasUnreadWaking` | `HasUnreadWakingMessage` | Waking what? | **edges**: `sqlite` repository and its test |
| `QuietNoticeUseCase.give` | `deliverToParent` | The rule's own example | no |
| `AgentUseCase.WorkGiven` (and `IAgentRunner`) | `RememberWorkGiven` | An action named like data | no |
| `AgentDomain.ReportProgramSession` | `AcceptProgramSession` | The agent takes the report. The use case method and the RPC of the same name stay | no |
| `AgentDomain.RunBelowHost(hosted)` | `RecordHost(hosted)` | Runs nothing | no |
| `Handler.listed` | `toProtoWithWake` | A participle for a conversion | no |
| `handOutVo.with` | `agentWakeState.RememberHandedOut` | With what? | no |
| `AgentWakeDomain.Marked()`, `marked` | `WithWakingGivenUp()`, `wakingGivenUp` | Marked as what? | no |
| `AgentWakeDomain.refused` | `tryRefused` | Subject missing | no |
| `AgentWakeUseCase.tryLocked` | `beginTryLocked` | Reads like `TryLock` | no |
| `wakeLocked`, `takeLocked`, `restLocked` | `beginWakingLocked`, `takeUnreadLocked`, `recordRestLocked` | Object missing | no |
| `AgentWakeSettingsVo.Retries` | `ChecksTries` | It means that somebody checks on the tries | **edges**: `cmd/cajex/daemon.go` |
| `AgentScreenDomain.armed`, `failed`, `ended` | `comparisonDue`, `drawingFailed`, `lastOutput` | `ended` holds lines, not a yes or no | no |
| `agentRecordLog.staged`, `stored`, `ended` | `lastStaged`, `lastStored`, `isFinal` | Numbers named like yes/no | no |
| `AgentUseCase.closerStopDelay` | `callerStopDelay` | Also used for a team | no |
| `FreezeDto.All` | `AllProjects` | All of what? | no |

## 5. Signatures

| Today | Instead |
|---|---|
| `commitBoardLocked` returns four results | `(committedBoardVo, error)` |
| `NewMessageDomain`, six parameters | `(MessageDraftDto, now)` |
| `stop(…, daemonStop bool)`, `requestStop(daemonStop bool)` | `programState` as the kind of stop |
| `launch(…, create bool, …)`, `orderedRecords.stage(domain, create bool)` | `AgentDomain` knows whether it was recorded: set by `ToDomain()` and by `stage` under the lock |
| `SpawnQueueDomain.Admit(projectID, queueWhenFull bool)` | `Admit` (waits when full) and `AdmitNow` |
| `AgentWakeDomain.WithTimePassed(now, counts bool)` | `WithTimeWaited(now)` and `WithTimeSkipped(now)` |
| `IBoardRepository.ListByProject(…, includeClosed bool)` | `ListByProject` and `ListOpenByProject` — **edges** implements it |

`launch` can call `AssignBoard` always: an agent that was recorded before is planned with its own Board id.
Constructors with many injected dependencies are exempt.

## 6. Statements and comments

| Place | Change |
|---|---|
| `CloseBoard` | `var targetName`, `var record`, `var err` disappear with the move |
| `startWaiting` | `var err error` assigned in branches disappears with the single failure path |
| `StopAll` | `group.Add` / `go` / `Done` → `group.Go`, as elsewhere |
| `scrollback_domain.go:84`, `token_domain.go:45` | `append([]byte(nil), x...)` → `bytes.Clone(x)` |
| `tryLocked` | `err := error(ErrNoWayToWake)`, then overwritten → return early in the goroutine |
| `findOpenBoardLocked`, `attachBoardNames` | Ask `BoardDomain.IsClosed()`, which only tests use today |
| `agent/dto.go:100` | "before this change" → name the state: recorded with no supported Agent Program |
| `orchestrator/usecase.go:92`, `launch.go:65`, `HandOut` | Overlong or broken comment lines: rewrap |
| Locals `project`, `launch` in `Start`; `project` in `ProjectIDOf` and twice in `orchestrator/usecase.go` | → `owner`, `chosen`: they hide a package or a method name |

Leave `append([]string{}, x...)` in the MCP deliveries: it turns nil into an empty list, so the JSON shows `[]`, not
`null`. `slices.Clone` would change the output.

## 7. Visible from outside (list only, not changed)

| Name | Why it reads badly |
|---|---|
| Message kind `message`, stored and on the wire | It means a Request; senders write `request` |
| Column `cut` | See D6 |
| `WakeCallReplaced` ("replaced") | Also the answer when nobody is ever woken |
| Text of `ErrTurnMomentUnknown` | Does not name `hand_out_refused` among the moments |
| `seq` of a Session Report | Abbreviation |

## 8. Risks

**Lock order, unchanged:** `boardMutex` → `AgentUseCase.mutex` → `orderedRecords.mutex`; and `agentWakeState.mutex` →
`AgentUseCase.mutex`. Listeners are never called while `AgentUseCase.mutex` is held. `agentListeners`' own mutex is
held only to copy the list.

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

Tests reach into `mutex`, `boardMutex`, `stopping`, `queue`, `liveAgent` and `closerStopDelay`. The first five keep
their names; only the last is renamed.

**Uncovered: a test is needed before the move**

| Behaviour | Before commit |
|---|---|
| `Start`: a place frees between the two admissions, so the agent starts instead of waiting | 7 |
| `Start`: the Project is frozen, or the Board closed, between the two admissions | 7 |
| `resumeOne` while waiting: Board closed, Daemon stopping, record cannot be written | 7 |
| `startWaiting`: a waiting agent on no Board or on a closed one never starts and ends as stopped | 9 |
| `CloseBoard`: the record cannot be updated, so nobody is stopped; one member that cannot be stopped is left out of the result | 4 |
| `Stop`: the caller gives up while an agent that ended by itself is still collecting output | 5 |

Not reachable, so no test: `resumeOne` handles an error of `domain.Resume()`, although it checked `IsResumable` on the
same private copy just before. `claimResume` treats it like any refusal.

**Differences accepted on purpose**

| Difference | Why it is harmless |
|---|---|
| `resumeOne` keeps `boardMutex` while it takes a failed entry out of the line | `Start` does so today; same lock order |
| `StopWithTeam` reads the delay before its goroutine starts | `CloseBoard` does so today; the value never changes while running |
| Log texts, if D5 is accepted | Keys stay the same |

## 9. Commits

Each is green on its own (`go build`, `go vet`, lint, unit tests with `-race`); acceptance tests after 6, 10 and 14.

| # | Commit |
|---|---|
| 1 | `test(agent)`: pin the uncovered behaviour of section 8 |
| 2 | `refactor(agent)`: inline `notResumableError` and `recordedProgram`; `describe`, `releaseLaunchFiles`, `verifiedProgramLocked`, `projectWithinReach` |
| 3 | `refactor(agent)`: `ProjectAgentsDomain` |
| 4 | `refactor(agent)`: `stopTogether` and `stopLast`; `CloseBoard`, `StopWithTeam` |
| 5 | `refactor(agent)`: `runningAgent` pauses, continues and ends its program; `stopLive`, `Stop`, `StopAll` |
| 6 | `refactor(agent)`: `committedBoardVo`; the queue owns queue times; `AdmitNow`; no `create` parameter |
| 7 | `refactor(agent)`: one way to wait in line: `acceptStart`, `admitOrWait`, `joinLineLocked`; `Start`, `resumeOne` |
| 8 | `refactor(agent)`: `agentListeners` |
| 9 | `refactor(agent)`: `launch`, `followToEnd`, `retire`, `startWaiting` |
| 10 | `refactor(orchestrator)`: `workspaceProvisioner`; `SpawnAgent` |
| 11 | `refactor(orchestrator)`: `HasEnded`, `LastBetween`, `MessageDraftDto`; `SendMessage` |
| 12 | `refactor(orchestrator)`: `HandOut` and the wake state; `callDaemon` |
| 13 | `refactor`: `ListOpenByProject` (with **edges**) |
| 14 | `refactor`: renames within the area, one commit per package |
| 15 | `refactor`: renames shared with **edges**, and the UL-MAP row |
| 16 | `style`: statements and comments of section 6 not already gone |
