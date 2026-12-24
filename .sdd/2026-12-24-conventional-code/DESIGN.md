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
| `cmd/cajex`: `runAgent`, `runAttach`, `runBoard`, `runCodexHost`, `runDaemon`, `runFreeze`, `runInbox`, `runMcp`, `runMessages`, `runOrchestrator`, `runProject`, `runRemote`, `runThaw`, `runTui`, `runWorktree` | sub-commands of `cajex`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `serveDaemon`, `startDaemon`, `stopDaemon` | actions of `cajex daemon`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `runReportSession`, `runStatusLine` | actions of `cajex agent`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `addProject`, `closeProjectContext`, `listProjectRepositories`, `listProjects`, `openProjectContext`, `resumeProject`, `unregisterProject` | actions of `cajex project`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `createWorktree`, `diffWorktree`, `listWorktrees`, `markWorktreeFileViewed`, `mergeWorktree`, `removeWorktree`, `showWorktreeChanges` | actions of `cajex worktree`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `closeBoard`, `listBoards`, `openBoard` | actions of `cajex board`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `disableRemote`, `enableRemote`, `listRemoteDevices`, `pairRemoteDevice`, `revokeRemoteDevices`, `showRemoteStatus` | actions of `cajex remote`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `listTeam`, `lookAtAgent`, `lookAtPrograms`, `reportResult`, `sendMessage`, `spawnSubAgent`, `typeToAgent` | actions of `cajex orchestrator`, each one entry of a table or switch that chooses by name |
| `cmd/cajex`: `run` | chooses the sub-command and returns the exit code; `main` can do neither under a test |
| `cmd/cajex`: `registerFeatures` | the composition root, which tests wire the features through |
| `internal/infrastructure/process`: `peerProcessID`, `parentProcessID`, `processExecutable` | written once for macOS and once for Linux, so none can move into its caller |

The last eleven rows, 55 functions, were agreed later on 2026-12-24, when `tools/singleuse` found them. That check keeps
the list with a reason for each: `tools/singleuse/exceptions.go`.

A private function or method used in at least two places may stay, also when all of them lie in one function: agreed by
the owner on 2026-12-24.

## Names used by more than one area

Renamed by the lead alone at the end of phase 4, one commit per name, with every user and test. JSON, proto and stored
names stayed then; what became of them is in the last section.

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

## Problems found on the way: all are fixed

On 2026-12-24 the owner decided that every problem found is fixed in this pull request. Each fix is a commit of its own
(`fix(...)`, or `test(...)` for a missing test), after the refactoring commits of its area. It has a test that fails
before it. An expected value changes only in such a commit, and only where the fix is the reason.

| # | Area | Problem | After the fix |
|---|---|---|---|
| 1 | edges | `worktree list`, `diff`, `changes`, `project list` and `remote devices` print names, paths and diff text without the control-character filter | the filter `board list` uses, on every value that comes from a repository, an agent or a device. A tab inside a diff line stays readable |
| 2 | core | a device name over 120 bytes can be cut in the middle of a character | cut at a whole character, still at most 120 bytes |
| 3 | core | an internal error to a plain HTTP request is 403 from the caller guard, 500 from the remote guard | 500 from both; a refusal stays 403 |
| 4 | edges | commands differ in when, and with which words, they say that the Daemon cannot be reached | every command: "cannot reach the cajex daemon at <socket>", for a refused call and for a connection that broke off |
| 5 | edges | three answers to an unknown action | every command: `cajex <command>: unknown action "<name>"`, an empty line, the usage; exit code 2 |
| 6 | tui-frame | the program picker shows the keys of the form on the bottom line (not reproduced yet) | the bottom line shows the picker's keys |
| 7 | tui-frame | the Messages View highlights the first message instead of the newest when a refresh was already on its way (not reproduced yet) | the newest |
| 8 | tui-frame | "opened project" can stay longer than its lifetime after `ctrl+r` (not reproduced yet) | it goes at the end of its lifetime |
| 9 | tui-pages | a file reverted while it is loading is shown as if it were still a Change when the list of Changes arrives before its content | dimmed, with the note, in both orders; one test per order |
| 10 | agents | the text of `ErrTurnMomentUnknown` does not name `hand_out_refused` | it names every moment |
| 11 | edges | nothing tests that the Daemon's jobs end before its store closes, that a failed start of remote access ends them too, or that a second Daemon leaves the snapshots alone | a test for each |
| 12 | tui-frame, tui-pages | texts on screen that disagree with each other: section 7 of both area files | one name for one thing, one word for one meaning, real plurals. The keys themselves stay |

A problem of 6 to 8 that cannot be reproduced is reported as such, with what was tried, and is not "fixed" blindly.

Three more were fixed during phase 3, each in a commit of its own with a test that fails before it:

- `fix(shell)`: the data race in the start of a Terminal.
- `fix(review)`: `n` crashed the Review page when the file opened during a search could not be read, because the search
  kept the matches of the file before. The search line now says "no matches" for such a file. Agreed by the owner on
  2026-12-24.
- `fix(review)`: after a change to a range without Changes, the search line still showed the count of the file before. It
  now says "no matches". Agreed by the owner on 2026-12-24.

Found and fixed while the areas were put together:

- `fix(remote)`: half characters that older versions stored in the names of devices are dropped when they are shown.
- The freeze entries of the Command Palette, which offered to freeze what was frozen already.

Found by two independent reviewers, on another model than the author's, in 870a29a; all fixed:

- `fix(daemon)`: `daemon stop` and `start` took a Daemon whose answer broke off for one that is not running.
- `fix(cli)`: `inbox`, `remote status` and `remote pair` printed terminal sequences; in `messages` and `orchestrator look` a
  sequence without an end hid every line after it.
- `fix`: three places still said "1 files changed".
- `fix(tui)`: the Command Palette no longer found remote access by "settings".
- `test(git)`: the branch for a link swapped before it is read had lost its test. Old names in tests and comments.

## Names seen from outside: renamed, the old ones keep working

Decided by the owner on 2026-12-24. The title "Cajex Everywhere" of the Command Palette stays.

Rules for all of them:

- The new name is the one that help, documents, error texts and Cajex's own code use. The old one still works and is named
  once, in the table "Old names" of `docs/cli.md`.
- Flags: old and new set the same value; given both, the later one counts. Environment: the new name counts, else the old.
- Proto: field numbers never change their meaning. A renamed field is a new field; the old one is marked `deprecated` and
  the Daemon fills both. A client reads the new one and falls back to the old, so an older Daemon still serves it.
  MCP answers carry both names.
- Stored columns are renamed with GORM's migrator (no hand-written SQL) when the Daemon opens the store, before
  `AutoMigrate`, with the data kept. v1.6.0 does not start on such a store when a device was ever paired. Otherwise it
  starts and puts its own columns back beside the new ones, so a later start finds both: it takes the old value over where
  the new column has none, and drops the old column, in one transaction. `docs/cli.md` says what v1.6.0 cannot do on such
  a store and how to be able to go back.
- The acceptance tests that use an old name stay as they are and must pass: they prove that it still works. New tests
  cover the new names, both together, and a store written by v1.6.0.

| Old | New | Made by |
|---|---|---|
| `--tailscale-addr`, `CAJEX_TAILSCALE_ADDR` | `--tailscale-address`, `CAJEX_TAILSCALE_ADDRESS` | `edges` |
| `--tailscale-state-dir`, `CAJEX_TAILSCALE_STATE_DIR` | `--tailscale-state-directory`, `CAJEX_TAILSCALE_STATE_DIRECTORY` | `edges` |
| `--worktree-gc-interval`, `CAJEX_WORKTREE_GC_INTERVAL` | `--worktree-cleanup-interval`, `CAJEX_WORKTREE_CLEANUP_INTERVAL` | `edges` |
| `--program-args`, `CAJEX_PROGRAM_ARGS_<PROGRAM>` | `--program-arguments`, `CAJEX_PROGRAM_ARGUMENTS_<PROGRAM>` | `edges` |
| `agent start --dir` | `--directory` | `edges` |
| `worktree changes --scope`, `--large` | `--range`, `--show-large` | `edges` |
| `--hook` of `inbox`, `agent report-session`, `agent status-line` | `--hook-protocol <program>`; the bare `--hook` stays Claude Code's old form. The commands Cajex writes keep `--hook`, see below | `edges` |
| log key `state_dir` | `state_directory` | `edges` |
| proto and MCP `turn_reminder` | `receives_turn_reminders` | `agents` |
| proto and MCP `default` of a program | `is_default` | `agents` |
| proto and MCP `wake_tried` | `was_wake_tried` | `agents` |
| `MESSAGE_KIND_MESSAGE` | `MESSAGE_KIND_REQUEST`, an alias of the same number | `agents` |
| stored message kind `message` | `request` | `agents` |
| wake outcome `replaced` | `ended` | `agents` |
| `seq` of a Session Report | `sequence` | `agents` |
| column `cut` of `AgentWorktree` | `created_for_agent` | `agents` |
| columns `access_token_expires_milli`, `refresh_token_expires_milli` | `access_token_expires_at_unix_milli`, `refresh_token_expires_at_unix_milli` | `core` |
| proto message `GetRemoteStatusResponse` | `RemoteStatus`, same fields and numbers, so the same bytes and JSON | `core` |
| log key `shell` | `terminal` | `core` |

Log keys have no old form: a log line has one name for a thing.

Exception to the first rule: the commands that Cajex writes into launch files and into the settings of Agent Programs keep
`--hook`. The old form has to work for good anyway, as agents that already run were started with it; nobody types these
commands; and that no program asks the Developer to trust a changed hook again was found by reading, not by trying.
`--hook-protocol` is the documented name for people.
