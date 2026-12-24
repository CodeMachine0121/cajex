# Design — the five areas together

**Status:** the owner agreed to the design and to the exceptions below on 2026-12-24. Phase 3 has begun.

Each area has its own file in `design/`. This file holds what belongs to more than one of them. Where it differs from an
area's file, this one holds.

## Result by number

Private methods of the types that had the most:

| Type | Today | After | New objects that take the rest |
|---|---|---|---|
| `Model` | 64 | 11 | the pop-ups, `PagesDomain`, `BottomLineDomain`, `RefreshCycleDomain` |
| `ReviewPage` | 49 | 9 | the parts of the page, each drawing itself |
| `TerminalsPage` | 36 | 11 | the same, and `LiveTerminalsDomain` |
| `AgentsPage` | 26 | 7 | `ShownAgentsDomain`, `TileFocusDomain`, `LineCountsDomain`, `LiveTerminalsDomain` |
| `AgentUseCase` | 19 | 12 | `openBoards` (2), `liveAgents` (2) |
| `ShellUseCase` | 15 | 4 | `heldShells` (6), `shellRecords` (0) |
| `WorktreeUseCase` | 8 | 5 | `lockedRepository` (2), `removalListeners` (0) |
| `ProjectUseCase` | 8 | 1 | `registeredProjects` (0), `projectListeners` (0) |

In brackets: private methods of the new object. `liveAgents` has about 34 methods and `heldShells` about 20 that their use
case calls, because one lock guards all of the state; splitting them needs a second lock.

## Exceptions to "no private method or function with one caller"

Those that frame a lock are allowed by the rule and are listed in the area files. The owner agreed to these others, and to no more:

| What | Why |
|---|---|
| `AgentUseCase.resumeOne` | holds one agent exclusively while it is resumed, and lets go with `defer` inside a loop |
| `addTeamTools`, `addProgramTools`, `addAgentTools`, `addWorktreeTools`, `addBoardTools` | each registers one group of MCP tools; together one function of about 300 lines |
| `unifiedDiff` | stateless formatter of a generated type, which can have no method |
| `parseLineRange`, `markedText`, `formatResumeProjectOutput`, `messageListText`, `endingNote`, `programVersion` (`cmd/cajex`); `parseRaw`, `parseHunks` (`git`) | stateless parsers and formatters that existing tests call directly |

## Names used by more than one area

Renamed by the lead alone at the end of phase 4, one commit per name, with every user and test. JSON, proto and stored
names stay.

| Today | New |
|---|---|
| `TurnReminder` (capability, `ProgramLaunchVo`, `AgentDto`, `TeamAgentDto`) | `ReceivesTurnReminders` |
| `HookServer` | `HasHookServer` |
| `AgentProgramDto.Default` | `IsDefault` |
| `WakeSupportVo.Tried` | `WasTried` |
| `AgentWorktree.Cut` | `CreatedForAgent`, column pinned as `cut`; the term Cut Worktree and `CutWorktreeVo` stay |
| `OrchestratorUseCase.AgentOfToken` | `FindAgentByToken` |
| `AgentWakeUseCase.CheckTries`, `checkTry` | `FollowUpTries`, `followUpTry` |
| `IMessageRepository.HasUnreadWaking` | `HasUnreadWakingMessage` |
| `IAgentRepository.FindAll`, `FindActive` | `List`, `ListActive` |
| `IBoardRepository.FindByIDs` | `ListByIDs` |
| `IWorktreeRepository.ListAll` | `List` |
| `IDetachedProcessProxy.Alive` | `IsAlive` |
| `UseActiveAgentCounter`, `UseWakeOutlookReader` | `SetActiveAgentCounter`, `SetWakeOutlookReader` |
| `WithBackgroundJobs(bool)` | `WithoutBackgroundJobs()` |
| `DatabaseDsn` | `DatabaseSource` |
| orderedjson `HasTrue` | `IsTrue` |

`tui-frame` and `tui-pages` rename what only they share. The abbreviations of the remote settings are renamed by `core`
together with their users in `cmd/cajex`.

## Changes one area makes for another

| Change | Made by | Waits for it |
|---|---|---|
| `utilities/keyedmutex`, `utilities/identifier` | `core`, first commits after its tests | `agents`, `edges` |
| `IPairedDeviceRepository.List` and `ListActive`; `GuardrailSettingsSourcesDto` | `core`, with sqlite and `cmd/cajex` | `edges` |
| `IBoardRepository.ListByProject` and `ListOpenByProject` | `agents`, with sqlite | `edges` |
| `ProgramLaunchDto.BridgeEnvironment()`, `ProcessSpecDto.EnvironmentOver(base)` | `edges` | — |
| `page.DaemonCmd`, `page.PopUpAnswerVo` | `tui-frame`, commit 2 | `tui-pages` |
| `canvas.PopUp`, `screen.LiveTerminalsDomain` | `tui-pages`, commits 2 to 5 | `tui-frame`, commits 6 and 14 |

Each area commits on its own branch. When others wait for a commit, it sends the lead the hash; the lead puts it on
`refactor/conventional-code`, and the others rebase onto that. Nobody merges from another area's branch.

## For the owner to decide afterwards

None of these is changed by the refactoring.

| # | What | State |
|---|---|---|
| 1 | `worktree list`, `diff` and `changes`, `project list` and `remote devices` print names, paths and diff text without the control-character filter other commands use | confirmed in the source |
| 2 | A device name over 120 bytes can be cut in the middle of a character | confirmed in the source |
| 3 | An internal error to a plain HTTP request is 403 from the caller guard, 500 from the remote guard | reported by `core` |
| 4 | Commands differ in when, and with which words, they say that the Daemon cannot be reached | reported by `edges` |
| 5 | The program picker shows the keys of the form on the bottom line | read in the code, not reproduced |
| 6 | The Messages View highlights the first message instead of the newest when a refresh was already on its way | read in the code, not reproduced |
| 7 | "opened project" can stay longer than its lifetime after `ctrl+r`, until the resume answers (at most 15 s) | read in the code, not reproduced |
| 8 | Names seen from outside that read badly: section 7 of each area file | listed |

Three mistakes **are** fixed, each in a commit of its own with a test that fails before it:

- `fix(shell)`: the data race in the start of a Terminal.
- `fix(review)`: `n` crashed the Review page when the file opened during a search could not be read, because the search
  kept the matches of the file before. The search line now says "no matches" for such a file. Agreed by the owner on
  2026-12-24.
- `fix(review)`: after a change to a range without Changes, the search line still showed the count of the file before. It
  now says "no matches". Agreed by the owner on 2026-12-24.
