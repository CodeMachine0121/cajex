# Design — area `edges`

`internal/infrastructure` and `cmd/cajex`: 9,528 lines of production code, read line by line on 14610ff. No exit code,
output text, file permission, argument order or hook answer changes. Nothing here has been built or run yet.

Accepted by the lead on 2026-12-24; the rulings **D1–D5** are at the end. No code changes before the lead asks for them. "Pinned by" names the existing test that should fail when it
changes, judged by reading the tests; "none found" means I found none.

## 0. Shape

### What the sub-commands share

Today every `run<Command>` does the same six things by hand: choose the action, declare its flags, parse, find the
socket, call, turn the failure into text and an exit code. Two objects take that over.

| # | Object (file) | State | Responsibility |
|---|---|---|---|
| C1 | `commandSession` (`cmd/cajex/command_session.go`) | command name, socket path, HTTP client, stdout, stderr | One command's way to the Daemon. `newCommandSession(command, chosenHome, …)`, `describeFailure(err) string`, `reportFailure(err) int` |
| C2 | `actionTable` (`cmd/cajex/action_table.go`) | usage text, actions by name | `run(args, session…)`: look up, declare, parse, open the session, run. An action is `{positionals int, declare func(*flag.FlagSet) actionRun}`; `actionRun` gets the session and the positionals and returns an error. The closure keeps its own flag values, so `var name, role, task … *string` goes away |

Two error values let an action answer without a special case: `usageError{text}` (printed, exit 2) and `exitStatus`
(already reported, e.g. a merge conflict: stdout only, exit 1).

| Command | Uses | Stays its own, and why |
|---|---|---|
| orchestrator, board, worktree (with `changes`, `viewed`), project | C1 + C2 | — |
| remote | C1 + C2 | — |
| agent | C1 | Program words follow `--`, so plain `flags.Parse`; Go's own flag errors are shown; every action takes every flag |
| messages, freeze, thaw, attach, tui | C1 (tui: only the base URL) | One action. attach keeps its own texts (`\r\n`, `%v at %s`) |
| inbox, report-session, status-line, mcp | `orchestratorSession`, which embeds C1 and adds the Agent Token | Hook rules, below |

### What the five `Prepare` share

Little, and that is right: they frame the same start for five programs whose spelling, order and files differ. The common
part already has a home (`launch.Options`). A common base type or a template would hide the order that matters. Shared
after this design: the bridge's environment, the folder with links resolved, one entry in a JSON file (§3).

### Other new objects

| Object (file) | State | Responsibility |
|---|---|---|
| `daemonFlags` (`daemon_settings.go`) | the raw flag values | Declares the 23 flags; `Settings() (daemonSettings, error)` validates them |
| `daemonPlace` (`daemon_place.go`) | home, user home, Worktree Home, program path, shell | Where this Daemon runs, every folder made ready |
| `heldHome` (`daemon_place.go`) | listener (with the lock), record store, background jobs | What only the one running Daemon has. `Close()`: jobs, then store, then listener |
| `runningDaemon` (`running_daemon.go`) | served features, remote runtime, held home | `ServeUntil(ctx) error`: serves, then stops everything in order |
| `privateFolder` (`private_folder.go`) | label, path, owner-only | `Make()`, `MakeResolved()` |
| `codexHalf` (`codex_half.go`) | command, ended channel | One of the host's two children: `End()`, `ExitCode()` |
| `codexArguments` (`codex_half.go`) | the UI's arguments | `WithServer(option…)`, `ForServer(socket, settings)` |
| `codexServer` (`codex_half.go`) | socket, program, settings, patience | `Start(arguments) (*codexHalf, error)` |
| `hookProtocol` (`hook_protocol.go`) | the protocol's name | `CanWait()`, `FailureCode()`, `NothingToSay()`, `Answer(messages, moment)` |
| `folderTrust` (`agentprogram/antigravity/folder_trust.go`) | settings path, agent files folder, private files | Antigravity's trusted list and Cajex's marks in it: `Trust(folder)`, `TakeBack(mark)` |
| `settingsCopy` (`agentprogram/settingsfile/`) | target, content as read, mode | `BackUp()`, `Replace(content)` |
| `blobSizeQuestion` (`git/blob_sizes.go`) | object ids, where each size goes | `Ask(id, target)`, `Read(output)` |
| `hunkReader` (`git/hunk_reader.go`) | hunks, lines still expected on each side | `Read(line)`, `Hunks()` |

## 1. Moves

Validation, error handling and logging are not counted. Functions not named here were read and do at most five things.

### cmd/cajex

| Function | Named steps today | Where they go |
|---|---|---|
| `daemon.go: registerFeatures` (179 lines) | open 10 repositories between the features; token key; Agent Programs; 8 features; listeners between the features; quiet notice; guards; jobs; stop order | Stays the composition root. Repositories → `sqlite.NewRepositories(store)`, which takes 10 of the 13 error checks. The rest becomes five groups in this order: keys and programs, features, listeners, guards and jobs, what is served. Sketch A |
| `daemon.go: parseDaemonSettings` (91) | declare; parse; validate 7 groups; read the environment | `newDaemonFlags(flags)`, parse, `Settings()`. Order of validation unchanged: it decides which error is reported |
| `daemon.go: serveDaemon` (144) | settings; process group; program; home; Worktree Home; signals; listen; clear snapshots; open store; wire; adopt; jobs; remote; log; serve; stop in order | Sketch B |
| `codex_host.go: runCodexHost` (71) | read the call; watch signals; place the server option; start the server or say why not; start the UI; pass signals on; exit code | `codexArguments`, `codexServer.Start`, `codexHalf`. Left: read the call, watch signals, start server, start UI, wait for either |
| `codex_host.go: startCodexServer` (49) | remove the old socket; open the log; choose arguments; start; wait until it listens | `codexServer.Start`; choosing → `codexArguments.ForServer`; start and wait goroutine → `newCodexHalf`, shared with the UI |
| `inbox.go: runInbox` (89) | parse; session; wait; read the moment; read the inbox; answer in 7 forms | Sketch C |
| `report_session.go: runReportSession` (66) | parse; session; read input; choose the session id per protocol; report | Choice → `sessionHookInput.OwnSession(protocol, codexThread)`; five steps stay |
| `status_line.go: runStatusLine` (43) | parse; read input; draw; is a report due; build the request; report | Draw → `StatusLineFolder.Draw(ctx, input, stdout, stderr)`, beside `Command()`; request → `StatusLineInput.Allowance()` stays the source, built inline |
| `orchestrator.go: runOrchestrator` (134, 4 levels) | two switches over 7 actions, session, call error | C2, one action each: spawn, list, programs, look, type, send, report |
| `worktree.go: runWorktree` (115) | as above, 5 actions and 2 dispatches | C2; `changes` and `viewed` become entries |
| `changes.go: runWorktreeChanges` (51) | parse; check combinations; list, lines or file | An action. The check returns `usageError`; `changesQuestion{project, worktree, range, whitespace}` holds the four fields every request repeats |
| `project.go: runProject` (63), `runProjectAction` (66, 7 parameters) | parse, count, session, call, print | C2, one action each. `resume` checks its own count for its own text; `--name` stays known to every action and is refused by all but `add` |
| `remote.go: runRemote` (63), `runRemoteAction` (76, 6 parameters) | same | C2, one action each |
| `board.go: runBoard` (72) | same | C2 |
| `agent.go: runAgent` (79) | dispatch; flags; required values; session; call; failure | C1 takes socket, client and failure; five steps stay |
| `messages.go: runMessages` (44) | parse; session; clear or list; failure; print | `parseInterspersed`, C1, `messageListText` |
| `freeze.go: runFreezeChange` (46) | parse; session; one of two calls chosen by a string; failure; print | C1; the two calls become a value `{command, past tense, call}` |
| `remote_runtime.go: Enable` | already on; prepare folder; listen; remember; serve; log | Six with the log left out of the count: five. Leave |

`run` in `main.go` is a dispatch table: leave. `startBackgroundDaemon`, `stopDaemon`, `runTui`, `runAttach`, `runMcp`: leave.

**Sketch A — `registerFeatures`**

```go
repositories, err := sqlite.NewRepositories(store)          // the ten, in today's order
...
tokenKey, programUseCase, programReportUseCase, launchPreparer   // keys and programs, statements as today
...
projectUseCase := project.Register(mux, …)                  // features, bottom up, as today
agentUseCase, err := agent.Register(mux, …)
worktreeUseCase, removalRequestUseCase := worktree.Register(mux, …)
...
// Listeners, once every feature exists. The order within one list is the order they are told in.
projectUseCase.AddOpenListener(agentUseCase)                // then shell
projectUseCase.AddUnregisterListener(agentUseCase)          // then orchestrator, then shell
...
return servedFeatures{…}, nil
```

Two orders change, accepted by the lead: all tables are migrated before the token secret is read, and listeners are added
after the last feature. A start that fails in between leaves migrated tables and perhaps no secret; the next start
migrates nothing new and makes the secret. No listener was told anything, as nothing was served. The commit says so. Nothing is served in between; `agent.Register` recovers agents before any listener is added today too.

**Sketch B — `serveDaemon`**

```go
func serveDaemon(args []string, stderr io.Writer) int {
	settings, ok := parseDaemonSettings("cajex daemon serve", args, stderr)
	if !ok {
		return 2
	}
	refuse := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	_ = syscall.Setpgid(0, 0) // comment as today
	if syscall.Getpgrp() != os.Getpid() {
		return refuse(errors.New("cannot lead its own process group"))
	}
	place, err := newDaemonPlace(settings)       // shell, program, home, Worktree Home
	if err != nil {
		return refuse(err)
	}
	stopRequested, requestStop := context.WithCancel(context.Background())
	defer requestStop()
	ctx, stop := signal.NotifyContext(stopRequested, syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	held, err := place.Hold(settings.chosenDatabase) // lock and socket, clear snapshots, open store
	if err != nil {
		return refuse(err)
	}
	defer held.Close()
	running, err := newRunningDaemon(ctx, held, settings.featuresAt(place, stopRequest(requestStop)), logger)
	if err != nil {
		return refuse(err)
	}
	if err := running.ServeUntil(ctx); err != nil {
		return refuse(err)
	}
	return 0
}
```

`refuse` prints before the deferred closes, as today. `newRunningDaemon` wires, adopts legacy worktrees, starts the jobs
and the remote access; when remote access fails it stops the jobs itself before it returns, since the store closes next.
`Hold` closes what it opened when a later step of it fails. `ServeUntil` logs, serves, waits, stops the features
(jobs, `StopBegins`, `StopStages`) and ends serving (UDS, then remote).

**Sketch C — `runInbox`**

```go
call, ok := parseInboxCall(args)                 // home, protocol, wait
session := newOrchestratorSession(…)             // no token: fail
if call.wait { return session.AwaitWake(protocol) }
moment, told := protocol.ReadMoment(stdin)       // not told: NothingToSay, exit 0
messages, err := session.readInbox(protocol, moment)
_, _ = io.WriteString(stdout, protocol.Answer(messages, moment))
```

| `Answer` | no protocol | claude-code, codex | antigravity | opencode |
|---|---|---|---|---|
| nothing unread | `no unread messages` | nothing | `{}` | nothing |
| unread, turn ended | reminder | `{"decision":"block",…}` | `{"decision":"continue",…}` | reminder |
| unread, else | reminder | reminder | `{"injectSteps":…}` | reminder |

The first lines stay inline in `runInbox`; `parseInboxCall` above only names the step.

### internal/infrastructure

| Function | Named steps today | Where they go |
|---|---|---|
| `antigravity: Prepare` (108) | home; lock; MCP entry; hooks entry; trust; frame options; session or task | `putEntry` → `JSONFile.PutEntry(parent, key, value)`; trust → `folderTrust.Trust(folder)`; the hooks → a constructor on `hookEntry` |
| `antigravity: Release` (49) | lock; read the mark; check whose settings; take back; clear kept marks; forget the mark | `folderTrust.TakeBack(mark)` does the middle two; `marksAddedFor` and `editTrusted` move with them. Both locks stay in the proxy |
| `claudecode: Prepare` (88) | bridge; hooks; Developer's status line; three files; frame options; session; trust | `newMcpConfig(dto)`, `newSettings(dto, line)`: constructors of the two existing types. Left: status line, files, options, session or task, trust, in today's order |
| `claudecode: trust` (47) | home; resolve; already trusted; own entry; write | Five; frames the lock. Leave |
| `codex: Prepare` (85) | bridge; hooks; trust; clean options; level and model; host; resume or task | `configOverrides` (a list) with `Set(key, value)`; `tomlText` with `Quoted()`; leading `resume` / `fork` → `Options.WithoutLeading(names…)`. Sketch D |
| `junie: Prepare` (52), `opencode: Prepare` (48) | four and five | Leave, apart from §3 |
| `launch: WithoutLists` (4 levels) | — | Find the option's name with `slices.ContainsFunc`, then skip the list: 3 levels |
| `settingsfile: Edit` (65) | resolve and read; parse; change; lay out; back up; replace | Read gives a `settingsCopy`; `BackUp()` and `Replace(content)` move there. Backup stays before the replace |
| `reportcommand: Output` (41) | environment; run; end the group; shorten the complaint | Environment → §3. Four: leave the rest |
| `git: ChangeSnapshotStore.With` (48) | acquire; prepare; seed; clear the lock; add; write tree; count changes; act | `changeSnapshot.Refresh(ctx, git, checkout) (tree string, err error)` does seed, lock, add, write tree, so the three "evict and return" become one. `prepare` → `changeSnapshot.Open(…)`. Sketch E |
| `git: listEntries` (43), `readBinarySizes` (44) | raw list; two counts; combine; ask sizes; match sizes; sort | `rawEntry.Count(shown, ignoring)`; `blobSizeQuestion`. `readBinarySizes` disappears; `listEntries` keeps five, as `diffSides.Entries` (§2) |
| `git: ReadFileDiff`, `withListing` | five each | Leave |
| `git: parseHunks` (51) | file header; hunk header; lines; end check | `hunkReader`; the parser function stays as its loop (D3) |
| `git: DiffStats` | split-off point; snapshot; count | `splitOffPoint(ctx, checkout, base)` shared with `withListing` |
| `git: DiffStat` | list; parse | Own parser on purpose: git's order is kept and the failure texts differ from `parseNumstat`. Leave |
| `pty: Start` (56) | check folder; merge environment; open terminal; start; wait | Merge → `ProcessSpecDto.EnvironmentOver(base)`, added by `edges` in the commit that uses it; `refactor-agents` is told |
| `process: Start` | rotate; open log; open input; start; reap | Leave; `reap` inline |
| `process: Lineage` (46) | peer; group and session; ancestors | Leave |
| `tailscale: EndpointStatus` (51, 4 levels) | state; addresses; login URL; name; endpoint | First what turns the node's answer (`ipnstate.Status`) into the status moves, unchanged, to a constructor that takes the answer as data, and gets a test; then it is flattened (D5) |
| `tailscale: Listen` (49) | folder; server; start; listen | Leave |

**Sketch D — `codex: Prepare`**

```go
overrides := configOverrides{}
overrides.Set(bridge+".command", tomlText(dto.CajexProgram).Quoted())
...                                              // same nine, same order, then the hook trust switch
if dto.TrustFolders { overrides.Set("projects", …) }
arguments := framed(overrides, options, level, model)   // inline; PrivateOption first when !dto.Wake
if dto.Wake { host = … }                         // length check, then the log file, then the words
... resume first and the session last, or "-- <task>"
```

**Sketch E — `With`**

```go
snapshot := s.acquire(checkoutPath)
defer s.release(snapshot)
snapshot.mutex.Lock()
defer snapshot.mutex.Unlock()
madeByEarlierLook := snapshot.IsOpen()
if !madeByEarlierLook {
	if err := …open…; err != nil {
		return false, err                        // neither evicted nor tried again, as today
	}
}
folderTree, err := snapshot.Refresh(ctx, s.git, checkoutPath)
if err != nil {
	s.evict(checkoutPath, snapshot)
	return madeByEarlierLook, err
}
if snapshot.ChangedTooOften(folderTree) {
	s.evict(checkoutPath, snapshot)
}
return false, action(…)
```

Read and left alone as good code: `terminal`, `uds`, `filesystem`, `agentwake/*`, `launch` apart from the rows above,
`git/worktree_proxy.go` apart from `DiffStats`, `git/fingerprint_memo.go`, `internal/infrastructure/claudecode`.

## 2. Single-use private functions

| Function | Verdict |
|---|---|
| every `run<Command>`, `startDaemon`, `stopDaemon`, `serveDaemon`, `agentCommand.start`, `logs` | Keep: entries of a dispatch table (D1) |
| `runWorktreeChanges`, `runWorktreeViewed` | Become actions of the worktree table (D1) |
| `runProjectAction`, `runRemoteAction` | Gone: one action each |
| `messagesOutput` | The two calls go into `runMessages`; what is left is a formatter, `messageListText(response)`. Three tests call it with the response they now hand to a fake client; expected texts unchanged (D3) |
| `registerFeatures` | Keep: the composition root, and `remote_test.go` wires through it |
| `prepareWorktreeHome`, `prepareTailscaleStateDirectory` | Gone: `newDaemonPlace` and `Enable` ask `HomeDomain` for the folder and hand it to `privateFolder.MakeResolved()`. Their tests call that; expected values unchanged (D5) |
| `newRemoteRuntimeController`, `newFingerprintMemoStore`, `newDeveloperStatusLine` | Keep: constructors |
| `newSessionID` (opencode) | Inline: `Prepare` then does five things. If `utilities/identifier` (area core) can make the same text (prefix, alphabet, length), use it |
| `clearIfCurrent`, `claudecode.trust`, `newFolder`, `acquire`, `release`, `setAuthURL` | Keep: each frames a lock |
| `drawDeveloperStatusLine` | Move: `claudecode.StatusLineFolder.Draw` |
| `toolServices` | Keep: a method of the session, called by `runMcp` (D2) |
| `waitForWake` | Becomes `orchestratorSession.AwaitWake(protocol) int`: it uses the session's client, token and output (D1) |
| `hookInput.moment`, `developerStatusLine.drawnBy` | Keep: methods of the type that owns the data, called by another type: the hook protocol, and Claude Code's settings (D2) |
| `startCodexServer` | Move: `codexServer.Start` |
| `printChangeList`, `printFileChange`, `printDiffSummary`, `printPrograms`, `printLook` | Inline into their action |
| `markedText`, `parseLineRange`, `formatResumeProjectOutput`, `programVersion` | Keep: parsers and formatters (D3) |
| `reportEnding` | Becomes the formatter `endingNote(agentID, result) (string, int)`; `runAttach` prints it (D3) |
| `version.go: init` | Keep: Go calls it |
| `ChangeSnapshotStore.prepare` | Move: `changeSnapshot.Open` |
| `splitOffPoint` | Keep: gets its second caller, `DiffStats` |
| `listEntries` | Inline into the listing closure of `withListing` is worse (seven steps there); moves with `diff` to `diffSides`, which then knows its checkout and git runner: `sides.Diff(…)` (listing and `ReadFileDiff`) and `sides.Entries(ctx)`, called by the proxy's `withListing` (D2) |
| `readBinarySizes` | Gone: `blobSizeQuestion` |
| `parseRaw`, `parseHunks` | Keep: parsers (D3) |
| `linkFingerprint` | Inline into `fingerprintIn`: it reads the disk, so it is no parser. Its test hands the error of `root.Readlink` on a regular file to `fingerprintOfError`; still "unreadable" |
| `isContentFingerprint`, `isOwnRepository`, `pathEscapesRoot` | Inline; the comment on the Go message moves along |
| `detachedProcess.reap` | Inline into the goroutine |
| `peerProcessID`, `parentProcessID`, `processExecutable`, `sessionMembers` | Keep: one per platform |

### Exceptions for the owner (D3)

Stateless parsers and formatters with one caller, kept as functions because existing tests call them directly.

| Function | What it does | Test |
|---|---|---|
| `cmd/cajex: parseLineRange` | reads `FROM-TO` | `changes_test.go` |
| `cmd/cajex: markedText` | marks the changed words of a line | `changes_test.go` |
| `cmd/cajex: formatResumeProjectOutput` | text of `project resume` | `agent_test.go` |
| `cmd/cajex: messageListText` (today inside `messagesOutput`) | text of `messages` | `messages_test.go` |
| `cmd/cajex: endingNote` (today `reportEnding`) | closing note and exit code of `attach` | `attach_test.go` |
| `cmd/cajex: programVersion` | the version from the build information | `version_test.go` |
| `git: parseRaw` | git's raw listing | `worktree_change_proxy_test.go` |
| `git: parseHunks` | git's patch text | `worktree_change_proxy_test.go` |

## 3. Duplicated code

| What | Places | One home |
|---|---|---|
| Home → socket → HTTP client → `"http://cajex"` | 10 files of `cmd/cajex`; `tui` and `daemon stop` in part | `newCommandSession`; the literal → exported `daemonclient.BaseURL` |
| Failure text and exit code | 9 commands | `commandSession.reportFailure` |
| `--home` and its help text | 18 declarations | A constant; four of them (freeze, messages, project, remote) have an empty text today, and nobody can see either: their flag output is discarded |
| Loop for flags among positionals | `messages`, `project`, `remote` beside `parseInterspersed` | `parseInterspersed`, moved to `action_table.go` |
| Make a folder owner-only | `prepareHome`, `prepareWorktreeHome`, `prepareTailscaleStateDirectory` | `privateFolder`. The home itself is neither required to be absolute nor resolved: `Make()` only |
| The same once more in `tailscale.Listen` | — | Leave: the proxy protects its key folder itself |
| Start a child, wait in a goroutine, end it | server and UI in `codex_host.go` | `codexHalf` |
| Exit code, else 128 + signal | `pty`, `process`, `codex_host` | `process.ExitCode(*os.ProcessState) int` |
| Environment without the Agent Token, and its name | `reportcommand`, `process` | `process.EnvironmentWithout(variables, name)`; name: `agent.EnvironmentToken` |
| `CODEX_THREAD_ID`, `--dangerously-bypass-hook-trust`, `"unix://"`, 103 | `cmd/cajex` and `codex`; `codex` and `uds` | Exported from `codex`; the length from `uds` |
| Token and home for the bridge | `claudecode`, `junie` | `ProgramLaunchDto.BridgeEnvironment()`, added by `edges` in the commit that uses it; `refactor-agents` is told |
| Folder with links resolved, else as it is | `codex`, `antigravity`, `agentCommand.start` | `launch.Folder.Resolved()`. `git.FindRepositories` skips on failure: different, leave |
| Set one entry of a JSON file | twice in `antigravity` | `JSONFile.PutEntry` |
| Latest common change with the base | `withListing`, `DiffStats` | `splitOffPoint` |
| "Not found" → the feature's error | 7 places in `sqlite` | `find[T](query, notFound) (*T, error)`, private to the package |
| Milliseconds → UTC RFC 3339 | `inbox`, `messages` (2), `team_output` (2) | `utcTime(milli)`. `remote` shows local time: leave |
| List of hook protocols | `inbox`, `report_session`, `status_line` | `hook_protocol.go` |

## 4. Renames

Names used by more than one area are only listed here: **the lead** renames them, implementations included, at the end of
phase 4. Rows without a mark are ours.

| Old → new | Reason | Who |
|---|---|---|
| `IAgentRepository.FindAll` → `List`; `FindActive` → `ListActive` | lists a set | **lead** |
| `IBoardRepository.FindByIDs` → `ListByIDs` | lists a set | **lead** |
| `IMessageRepository.HasUnreadWaking` → `HasUnreadWakingMessage` | says what is unread | **lead** |
| `AgentWorktree.Cut` → `CreatedForAgent`, `CutWorktreeVo` → `CreatedWorktreeVo` | a yes/no and a value; the stored column stays `cut` | **lead** |
| `AgentProgramDto.Default` → `IsDefault`, `Tried` → `WasTried`, `HookServer` → `HasHookServer`, `TurnReminder` → `ReceivesTurnReminders` | yes/no reads as a question | **lead** |
| `AgentOfToken` → `FindAgentByToken`, late dependencies `UseXxx` → `SetXxx` (called in `registerFeatures`) | naming.md | **lead** |
| `IWorktreeRepository.ListAll` → `List` | one verb | **lead** |
| `IDetachedProcessProxy.Alive` → `IsAlive` | yes/no reads as a question | **lead** |
| `CajexProgram.HookCommand` → `InboxHookCommand` | beside `SessionHookCommand` and `StatusLineCommand` | — |
| `CajexProgram.quoted` → `shellQuoted`, a function on text | also quotes a folder, which is no program | — |
| `daemonclient.mapError` → `attachError`, `inputError` | §5 | — |
| `runFreezeChange` → `runKillSwitch` | the UL-MAP word | — |
| `describeFailure` (session) stays; `reportWorktreeCallError` | gone, see C1 | — |
| `pluralised` → `countOf` | an adjective for a value | — |
| `allFlag` → `all`, `msg` → `created`, `serveCtx` → `serveContext`, `stateDir` → `stateDirectory`, `mu` → `mutex`, `errs` → `failures`, `sqlDB` → `connection` | abbreviations | — |
| `servingDone` → `serveResult` | it carries the result, not a yes/no | — |

`FindCutByWorktreeID` stays: Cut Worktree is a confirmed term in `UL-MAP.md`. `trust`, `drawnBy`, `readOnlyGit`, `withListing`, `stampOf` read well: leave.

## 5. Signatures

A changed signature lands in one commit with its implementation, callers and tests, made by the area that owns the interface
(marked). `core` also changes the call in `cmd/cajex`.

| Signature | Problem | Instead |
|---|---|---|
| `runProjectAction` (7), `runRemoteAction` (6) | parameters, `all` and `nameGiven` switch | actions |
| `startCodexServer` | 5 parameters, 3 results | `codexServer.Start(arguments) (*codexHalf, error)` |
| `newRemoteRuntimeController` (6) | injected dependencies: allowed | leave |
| `NewJSONFile(path, createMissing bool)` | switches | `NewJSONFile(path)` and `.CreatedWhenMissing()` |
| `mapError(err, inputGoesToRunningAgent bool)` | switches | `attachError(err)`; `inputError(err)` checks the failed precondition, then calls it |
| `messagesOutput(…, clearWarning bool)` | switches | `messageListText(response)`; the choice is made in `runMessages` |
| `agentCommand.stop(id, withTeam bool)` | data for the request, not a switch | leave |
| `IBoardRepository.ListByProject(…, includeClosed bool)` | switches | `ListByProject`, `ListOpenByProject` (**agents**) |
| `IPairedDeviceRepository.List(…, includeRevoked bool)` | switches | `List`, `ListActive` (**core**) |
| `daemon.NewGuardrailSettingsDomain` (6 strings) | two swapped arguments compile | `GuardrailSettingsSourcesDto` (**core**), like the program and remote settings |
| `waitingline.release` (bool, channel) | two results, two callers | leave |

## 6. Comments and statements

| Where | What |
|---|---|
| `agent.go`, `board.go`, `freeze.go`, `orchestrator.go`, `worktree.go`, `inbox.go`, `report_session.go` | declared before assigned; goes with C1 and C2 |
| `opencode: Prepare`, `tailscale: Listen` | `var err error`, `var (netListener …)`: assign at once |
| `main.go` | package comment names 5 of 15 commands: say what the program is |
| `git`, `codex` | two different package comments each: keep one |
| `antigravity` | two packages of that name each have their comment: right, leave |
| `pty` | `sort.Strings` → `slices.Sort` |
| `Prepare` of codex and claudecode | comments of over 180 characters on one line: wrap |
| `remote_runtime.go: Disable(_ context.Context)` | the context is ignored; the interface is **core**'s: say so in the comment |
| `registerFeatures`, `serveDaemon` comments | rewrite after the move; the reasons in them stay word for word |

## 7. Names seen from outside (listed, not changed)

| Name | Why it reads badly |
|---|---|
| "cannot reach the daemon" / "cannot reach the cajex daemon" | two wordings for one failure, and some commands say it only for `CodeUnavailable`, others for `*net.OpError` too (D4) |
| "unknown command" (agent, board) / "unknown action" (project, remote) / usage only (worktree, orchestrator) | three answers to one mistake |
| `--large` | the action is "show large files" |
| `--tailscale-addr`, `CAJEX_TAILSCALE_ADDR`, `--tailscale-state-dir`, `CAJEX_TAILSCALE_STATE_DIR`, `agent start --dir` | abbreviations |
| `--worktree-gc-interval` | abbreviation |
| columns `cut`, `access_token_expires_milli`, `refresh_token_expires_milli` | verb form as data; `expires_at_…` elsewhere |
| log key `state_dir` | abbreviation |
| `agent report-session --hook`, `inbox --hook`, `status-line --hook` | the value is a protocol, not a hook |

Fixed after phase 3, by the owner's decision that every problem found is fixed here: the first two rows; and
`worktree`, `project` and `remote`, which printed names, paths and diff text without the control-character filter that
`board list` uses. See "Fixes after phase 3".

Renamed later, by the owner's decision, with the old names kept: the flags, the variables and the log key (DESIGN.md,
"Names seen from outside"). `renamedFlags` lets a flag be given by its old name and keeps that name out of the help;
`hookFlag` does it for `--hook` of `inbox`, whose bare form no other flag has.

## 8. Risks

| Risk | Kept by | Pinned by |
|---|---|---|
| Stop order: jobs, `StopBegins`, stages, UDS, remote, store, listener | `ServeUntil`, then `heldHome.Close` | `TestServeDaemon_StopsItsAgentsBeforeExiting`, `TestServeDaemon_ServesThenStopsCleanly`, `TestStopStages_…`; the order jobs → store: `TestHeldHome_Close_EndsTheJobsBeforeTheStoreCloses` |
| Remote access fails at start: jobs end before the store closes | `heldHome.Close` | `TestNewRunningDaemon_RemoteAccessThatCannotStartLeavesNoJobBehind` |
| Signals are watched before the socket exists | the context is made before `Hold` | **none found** (a race) |
| Snapshots cleared only under the lock | inside `Hold`, after `uds.Listen` | clearing: `TestServeDaemon_Refusals`; that a second Daemon leaves them alone: `TestServeDaemon_ASecondDaemonLeavesTheSnapshotsAlone` |
| Which bad setting is reported first | order in `Settings()` | each error alone: `TestServeDaemon_Refusals`; two at once: **none found** |
| Listener order (agent, orchestrator, shell on unregister) | order within each list | **none found**, test 7 |
| Home and state folders 0700, chosen Worktree Home not restricted | `privateFolder.ownerOnly` | `TestPrepareWorktreeHome`; the Tailscale folder: `remote_test.go` checks its mode |
| Codex: no process left, exit code, 0600 log, `PrivateOption` without a server | `codexHalf` | `TestRunCodexHost`, `TestStartCodexServer_…` |
| Codex `-c` order, `resume` first, hook trust | same statements in the same order | `TestAgentProgramProxy_Prepare` (codex) compares the arguments |
| Antigravity: mark before entry, one lock over the whole start and release | locks stay in the proxy | `TestAgentProgramProxy_Release_SharedAndConcurrent` |
| Claude Code: trust last, token only in the 0600 file | order unchanged | `TestAgentProgramProxy_Prepare`, `_FolderTrust` |
| JSON files: backup once, fsync, rename, mode kept, links followed | `settingsCopy` | `TestJSONFile_Edit` |
| Snapshots: a failed open is not evicted; a later failure is tried once more; the lock order store → snapshot | sketch E | `TestChangeSnapshotStore_Failures`, `_Bounds`, `TestWorktreeProxy_ACancelledGitDoesNotBlockTheNextLook` |
| Hook answers and exit codes | `hookProtocol` | `inbox_test.go`, `orchestrator_test.go`, `report_session_test.go`, acceptance `session_report_test.go`, `agent_wake_test.go` |
| Agent Token never inherited by report commands and the detached Daemon | one filter | `TestReportCommand_Output`, `TestDetachedProcessProxy_Start`: both check the token |
| Two platforms: `process`, `pty` | files with a platform suffix are not touched | CI on Linux, a local run on macOS |

**Tests to write before the move they protect**, each green on today's code:

1. `remote`: every action's text, the unknown action before and after a bad flag, the unreachable Daemon. Today only acceptance tests run it.
2. `project`: `resume a b --name x`, `list --name x`, `add` with and without `--name`.
3. `orchestrator`, `board`, `worktree`: exact text for a wrong count, an unknown action, an unreachable Daemon.
4. `serveDaemon`: remote access that fails at start gives exit 1 and leaves no socket; two bad settings report today's first.
5. A second Daemon on the same home leaves the snapshots folder alone.
6. Jobs end before the store closes (written after phase 3, see below).
7. Listeners on unregister are told in the order agent, orchestrator, shell.
8. `tailscale`: the constructor that turns the node's answer into the status, before it is flattened.

**Found in phase 3:** 7 is written. 6 could not be written from outside: a stop signal also ends the context the jobs run
with, so a Daemon that does not wait for them looks the same. It is written since `heldHome` owns the jobs (below).

## 9. Commits

Each is green alone (`go build`, `go vet`, `golangci-lint`, `go test ./...`; acceptance after 5, 9, 14 and at the end).
In another area's files only the two DTO methods of §3 and §1 are added.

1. `test:` texts and exit codes of the sub-commands (tests 1–3)
2. `test:` start and stop of the Daemon (tests 4–7)
3. `refactor(process):` one exit code, one environment without the token
4. `refactor(cli):` `commandSession` in every command
5. `refactor(cli):` `actionTable`; board and worktree, then orchestrator, then project and remote (three commits)
6. `refactor(cli):` agent, messages, freeze on what is left
7. `refactor(cli):` `hookProtocol`; inbox, then report-session and status-line (two commits)
8. `refactor(cli):` the Codex host's halves
9. `refactor(daemon):` `privateFolder`, then `daemonFlags` (two commits)
10. `refactor(sqlite):` `find`, then `NewRepositories` (two commits)
11. `refactor(daemon):` groups in `registerFeatures`
12. `refactor(daemon):` `daemonPlace`, `heldHome`, `runningDaemon`
13. `refactor(agentprogram):` `settingsfile`, then antigravity, claudecode, codex, `launch` (five commits)
14. `refactor(git):` snapshots, then listing and sizes, then hunks (three commits)
15. `test(tailscale):` with the constructor, `refactor(tailscale):` the flattening, `refactor(daemonclient):`, `refactor(pty):` the small ones
16. `refactor:` renames inside `edges` only
17. `docs:` `architecture/go-package-by-feature.md` and `.sdd/REVIEW.md` where they name `cmd/cajex/daemon.go` for what moved

### Where phase 3 departs from this plan

| Planned | Done | Why |
|---|---|---|
| Test 6 | after phase 3 | see §8 |
| Hook protocol in two commits | one | the three commands share the type |
| `prepareHome` goes into `newDaemonPlace` | stays, on `privateFolder` | three callers |
| `reminderText` stays | `unreadMessages.Reminder()` | the hook protocol became its only caller, and it is not on the owner's list |
| `changeSnapshot.Refresh` gives the tree; `ChangedTooOften(tree)` counts | `Refresh` counts; `HasSeenTooManyTrees()` only answers | a question changes nothing |
| `readBinarySizes`, `listEntries` | `diffSides.Entries`, with the sides' own `Git` and `Diff` | `gitRunner` takes the input of the command, so one type of runner is enough |
| `inputError` asks the result of `attachError` | it asks the Daemon's refusal | attach's own unreachable Daemon is a failed precondition too; a test now pins the difference |
| All repositories and listeners as before | tables are migrated before the token secret is read; listeners are added after the last feature, in the same order within each list | accepted with sketch A |
| Launch options last | first | the other proxies use them |

### Fixes after phase 3

Where they differ from the sections above, they count.

| Problem | Done |
|---|---|
| Terminal sequences shown | `SanitizeLine` on every name and path of `worktree`, `project` and `remote`; `SanitizeLineKeepingTabs` on the text of a diff, piece by piece between the word marks; the Daemon's reasons in `describeFailure` too, as they name files |
| The unreachable Daemon | `describeFailure` asks `rpcerror.FromClient`; `unreachableDaemonVo` is gone. `FromClient` also takes an answer that ends halfway (`io.ErrUnexpectedEOF`) for a lost Daemon, which every command told as a protocol error |
| The unknown action | `refuseUnknownAction`, used by `actionTable`, `agent` and `daemon`; `unknownActionWord` and `parsedWhenUnknown` are gone. `cajex: unknown command` stays: that is a command, not an action |
| "1 agent(s)" | `utilities/plural`, for the commands, the TUI and the Result Report; the line of git's counts is `worktree.DiffStatsDto.Summary()`. No program reads these lines back |
| Messages on a terminal | `messageBody` cleans every line by itself, for `inbox` (also the hooks' answers), `messages` and the last report of `orchestrator look`. Cleaning the whole text at once let a sequence without an end hide all lines after it |
| Remote status and pairing | the values go through `SanitizeLine` |
| A Daemon whose answer broke off | `daemon.ErrDaemonConnectionLost`; only a failed dial is "not running" |
| Test 6 | `heldHome` owns the jobs next to the store: `StartJobs`, `StopJobs`, and `Close`, which ends them first. `ServeUntil` still stops them before the features. A failed start of remote access needs no stop of its own any more |

`attach` keeps "connection to the cajex daemon was lost" for a session that breaks after it began: the agent was reached.

## Rulings of the lead

| # | Ruling |
|---|---|
| D1 | An entry of a real dispatch table (`run<Command>`, one function per action) is an action of its own. A single call behind an `if` is not |
| D2 | One caller is enough for a constructor, and for a method of the type that owns the data when **another** type calls it. A private method only its own type calls, once, goes, unless it frames a lock |
| D3 | Only stateless parsers and formatters that existing tests call directly; listed in §2 for the owner |
| D4 | The commands keep their different ideas of "unreachable"; on the owner's list (§7). Replaced: fixed after phase 3 |
| D5 | A test is no reason to keep a function. `EndpointStatus`: move, test, then flatten |

Also: a goroutine's body is a function literal or a method of the object that owns the state, not a single-use private
method. New shared homes made by `core`: `utilities/keyedmutex`, `utilities/identifier`.
