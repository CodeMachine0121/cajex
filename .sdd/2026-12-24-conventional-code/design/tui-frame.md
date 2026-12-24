# Design — area `tui-frame`

`tui` itself, `tui/client`, `tui/window`, `tui/agents`, `tui/page`, `tui/tuitest`. Every production file read line by line on
14610ff. No key, no text and no byte of a drawn line changes.

**Agreement with `refactor-tui-pages`:** reached on 2026-12-24. Their `design/tui-pages.md` §0, S1–S6, is the shared part; this file uses the same names.

## 0. Shape

### Pop-ups

```go
// tui/page
type PopUpAnswerVo int // PopUpPending, PopUpAccepted, PopUpDismissed

// tui/repository.go: what the frame needs of whatever is open over the page
type IPopUp interface {
	Focus() FocusVo // which keys are global while it is open (KeyScopeDomain)
	KeyHints() []page.KeyHintVo
	HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd)
	View(width, height int) []string
}

// optional, like the optional page interfaces of today
type IPopUpPaste interface{ HandlePaste(paste tea.PasteMsg) tea.Cmd }   // palette, switcher, form
type IPopUpPlacement interface{ Placement() canvas.PlacementVo }        // messages (Inset); all others are centred
type IPopUpFollower interface {                                         // palette, messages: what a refresh brought
	Follow(boards []window.BoardDto, messages []window.MessageDto)
}
type IPopUpPointer interface {                                          // remote settings
	HandleMousePress(press tea.MouseClickMsg, width, height int) tea.Cmd
	HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd
	HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd
}
```

`Model.popUp IPopUp` (nil: none) replaces `overlayKind` and 17 other fields. A pop-up gets what it does as functions when it
is built, as `ConfirmDomain.onYes` does today. They run **inside the same update**; sending a `FrameActionMsg` instead
would leave one frame without the pop-up, in which a key goes to the page.

| Pop-up | Object | New in it |
|---|---|---|
| Palette | `PaletteDomain` | text input, `run func(actionID string) tea.Cmd` |
| Project switcher | `ProjectSwitcherDomain` | text input, the `WindowDomain` ("current" is read when drawn, as today), `SwitcherActionsVo{Choose, Resume, Delete}` |
| Add project, Open board, Start agent, Delete project | `FormDomain` | `submit func(values []string) (page.PopUpAnswerVo, tea.Cmd)`; `FormFieldVo.Expected` and `.ExpectedNotice` for the typed name |
| Resume offer | **new** `ResumePromptDomain` | project, count, `resume func() tea.Cmd`. Not a `ConfirmDomain`: other keys, other text style |
| Close board | `ConfirmDomain` | — |
| Worktree removal | `RemovalPromptDomain` | window size and clock, `answer func(request, verdict) tea.Cmd`. The frame keeps it for its whole life and shows it by putting it in `popUp` |
| Keys | **new** `KeyListDomain` | the page and the `KeyScopeDomain` |
| Messages | **new** `MessagesDomain` | messages, highlighted one, the `WindowDomain`, `goTo func(agentID string) tea.Cmd` |
| Program picker | `ProgramPickerDomain` | `choose func(program, level) tea.Cmd` |
| Remote settings | **new** `RemoteSettingsPopUp` over `RemoteSettingsDomain` | `IRemoteProxy`, clock, text selection. The only one that asks the Daemon and takes messages, so it is to its Domain what a page is to its Domains |

### Other new objects

| Object (file) | State | Responsibility |
|---|---|---|
| `PagesDomain` (`pages.go`) | the pages, the shown one | `Current`, `Switch(index, target)`, `Broadcast(msg)`, `StopTyping`, `Close`, `Tabs()`, `TabAt(column)`, `ShownBoard`, `AddAndShowBoard(board)` |
| `BottomLineDomain` (`bottom_line.go`) | status, its sequence | `Show(text, level) tea.Cmd`, `Expire(sequence)`, `View(hints BottomHintsVo, width) string` |
| `RefreshCycleDomain` (`refresh_cycle.go`) | proxy, two intervals; running, queued, tick pending, away | `Ask(projectID, messagesOf)`, `End(err)`, `TakeQueued() bool`, `ScheduleTick()`, `IsAway()` |
| `agents.ShownAgentsDomain` (`shown_agents.go`) | the `WindowDomain`, project id, the `BoardTabsDomain`, opening time, closed tiles, agents seen live, the shown agents | who is shown: `Follow() bool` (says whether the project changed), `ByID`, `RemoveTile(agentID)`, `Reset()`, `WorktreeIDs()`, `TileAgents()`, `Terminals(layout) []screen.LiveTerminalVo`, `TypingEnded(agentID) tea.Cmd` |
| `agents.TileFocusDomain` (`tile_focus.go`) | focused agent, highlighted strip card | `KeepIn(layout)`, `Move(layout, direction)`, `On(agentID)`, `CycleStrip(layout)`, `LeaveStrip()`, `WaitingCard(layout)` |
| `agents.LineCountsDomain` (`line_counts.go`) | proxy, interval, counts, what was asked for, ticking | asks for the lines changed: on a tick, and at once for a new worktree |
| `agents.AgentTreeDomain` (`agent_tree.go`) | agents in start order, children of each | `Groups() []groupVo` |
| `client.repositoriesMemoDomain` (`repositories_memo.go`) | mutex, clock, last search | `Fresh(projectID)`, `LastOf(projectID)`, `Remember(projectID, repositories)` |

Drawn data: `AwayScreenVo`, `agents.AgentTileVo`, `agents.StripVo`, each with a `View`. `screen.LiveTerminalsDomain` (theirs)
takes the streams, sizes and typing of `AgentsPage`: `Follow(shown, ended)` drops, starts and restarts, resizes and reports,
then ends the typing into an agent that is gone or has ended and asks `ended` for the command that says so. An agent is
`LiveRunning`, `LiveQueued` (resized on screen only) or `LiveEnded` (its size is forgotten); a strip card has the zero `Area`.

| Private methods | Now | Then |
|---|---|---|
| `Model` | 64 | 11: `size`, `topBarLead`, `focus`, `switchPage`, `refresh`, `afterRefresh`, `runAction`, `enterProject`, `offerResume`, `resumeProject`, `quit` |
| `AgentsPage` | 26 | 7: `forgetProject`, `sync`, `move`, `zoom`, `stop`, `review`, `paneAt` |

Each has two places that use it. Both types stay above the five that ask for a check. Checked: what is left coordinates
pages, pop-up and Daemon, which is the frame's own job.

## 1. Moves

A switch over messages, keys or action ids counts as one thing (dispatch). A handler used by one case is written in that
case, after its rules moved out.

### Root

| Function | Steps today | Where they go |
|---|---|---|
| `frame.go: Update` (146 lines) | dispatch; refresh upkeep; follow snapshot; four Remote answers, each "still open? failed?"; opened board; opened project | refresh → `RefreshCycleDomain`; the four Remote messages → `RemoteSettingsPopUp.Update`, reached by one case that asks once whether it is open; opened project → `offerResume`; status → `BottomLineDomain` |
| `frame.go: View` + `render`, `renderOverlay`, `renderTopBar` | away; page; pop-up; two bars; cursor | five steps in `View`. Sketch A |
| `frame.go: focus` | 10 kinds of pop-up, away, page | `popUp.Focus()`; the rest stays |
| `frame_input.go: handleKey`, `runGlobal` | who gets the key; hand over | case of `Update`. `runGlobal` is a second dispatch from global id to action id: the `Global…` constants become the action ids (plus `page.ActionShowPalette`) and `runAction` takes them. Sketch B |
| `frame_input.go: handlePaste` | typing or page input; pop-up | case of `Update`, `IPopUpPaste` |
| `frame_input.go: handleClick` | away; Remote pop-up; page; tab | case of `Update`; tab → `PagesDomain.TabAt(column)` |
| `frame_input.go: handleMotion`, `handleRelease`, `handleWheel` | pop-up; page, in its cells | cases of `Update` |
| `frame_input.go: handleOverlayKey` (126 lines, depth 5) | one dispatch in ten | each pop-up's `HandleKey` |
| `frame_actions.go: runAction` (135 lines) | dispatch, with "is a project chosen" 5 times | stays the one dispatch. The check for close, freeze, thaw, clear, open and close board is asked once before it (`actionsOnProject`). Messages keep their own: their pop-up closes without it. Close-board question → `BoardDto.CloseQuestion(liveCount)`; commands → `page.ActionCmd` |
| `frame_actions.go: chooseProject`, `requestResumeProject`, `selectProject`, `openProjectForResume`, `openResumeConfirm` | make current; tell pages; open; offer or resume; refresh | `enterProject(project, intent)` and `offerResume(project, intent)`. Sketch C |
| `frame_actions.go: submitForm` | four forms in one switch over `formAction` | a `submit` function per form, next to where that form is opened. `formAction`, `deleteTarget`, `startProgram`, `startLevel` go |
| `frame_actions.go: answerRemoval` | waits? fits? read long enough? settle; ask | `RemovalPromptDomain.HandleKey`. Sketch D |
| `frame_actions.go: applyRemovals` | close the ended question; may one open? open | case `snapshotMsg` |
| `frame_actions.go: merge` | name; ask; how it ended | case `page.MergeWorktreeMsg`; the outcome → `MergeOutcomeDto.ToMessage(name)`, which reads only its own data |
| `frame_refresh.go: refresh` | queue; which project; which messages; ask twice | first and last → `RefreshCycleDomain.Ask`; `refresh` says which project and messages. `Ask` runs one command under the one deadline: `Overview`, then `ProjectDetails` when there is a project, then the messages when asked for; the first failure ends it with `refreshFailedMsg`, else one `snapshotMsg` |
| `frame_remote.go` (7 methods) | open; keys; five questions | `RemoteSettingsPopUp`; both revokes → `changeDevices(label, change)`; one deadline helper |
| `frame_view.go: renderBottomLine` (59 lines) | hints of the focus; status; drop hints; add global ones; cut | which hints → the pop-up's or the page's `KeyHints`; the rest → `BottomLineDomain.View`. Sketch E |
| `frame_view.go: renderAway` | text; widest; centre | `AwayScreenVo{SocketPath, RetryInterval}.View(width, height)` |
| `frame_view.go: renderPalette` … `renderKeyList` (8) | lines; box | `View` of the pop-up, over `canvas.PopUp` |
| `frame_view.go: renderMessages` | title; lines per message; keep the highlighted one in view; box | `MessagesDomain.View`; header line → `MessageDto.Heading(isSelected)` |
| `frame_view.go: renderRemoteSettings` (90 lines) | switch and pill; address; code; notice; devices; hints; QR code | `RemoteSettingsPopUp.View` joins four parts: `RemoteSettingsDomain.SwitchLine(width)`, `.AddressLines(now)`, `.DeviceLines(width)`, `QRCodeVo.PopUpLines(…)`. Sketch F |
| `palette.go: Filter` | which highlight; all actions; matching; highlight again | five or fewer: stays, matching → §3 |
| `remote_settings.go: ApplySnapshot` | compares a label with `"loading…"` to know what is running | a named `remoteBusyVo` (`busyNot`, `busyLoading`, `busyStarting`, `busyStopping`, `busyRevoking`, `busyRevokingAll`) with `Label()` |
| `config.go: New` | composition root | stays |
| `key_scope.go: Resolve` | one table | stays: a dispatch |
| `cursor_visibility_output.go: Write` | five | stays |
| `removal_prompt.go: Lines` | who; what is lost; what goes | stays; its local `safe` and `lose` are used 5 and 4 times |

### agents

| Function | Steps today | Where they go |
|---|---|---|
| `agents_page.go: Show` (depth 4) | visible; find the agent; its Board; bring it in from the strip; Board; counts tick | `WindowDomain.AgentOfCurrent(agentID)` removes loop and nesting; tick → `LineCountsDomain.Start()` |
| `agents_page.go: Update` | dispatch | terminal messages → `LiveTerminalsDomain.Update`; counts → `LineCountsDomain` |
| `agents_page.go: sync` + `syncStreams`, `syncSizes`, `syncFocus` | project; Boards; agents; layout; streams; sizes; focus; typing; counts | Sketch G |
| `agents_page.go: visibleAgents` | also notes who was seen live | `ShownAgentsDomain.Follow`; the test → `AgentDto.EndedBefore(moment)` |
| `agents_page_keys.go: enter` | card in; why not typed into; type | reason → `AgentDto.TypingRefusal() string` |
| `agents_page_view.go: View` | tab row; tiles row by row; strip; empty | `LayoutVo.Draw(tiles, width, height)`; `renderEmpty` inline, called once |
| `agents_page_view.go: tileTitle` | dot, name, status, resume, repository, branch, counts, note | `TileTitleVo.View(agent)` in `tui/window` |
| `agents_page_view.go: renderTile`, `renderBody` | right label; top edge; bottom note; bottom edge; body | `AgentTileVo.View()`; the page says what it holds. The zoom note needs only a number |
| `agents_page_view.go: renderStrip` | cards; hint | `StripVo{Agents, Highlighted}.View(width)` |
| `board_tabs_domain.go: Line` (71 lines) | summaries; labels; scroll; marks; draw with hit ranges | label → `BoardTabVo.View()` (its own data); the rest is four steps and stays. `shownIdx` → `shownIndex` |
| `board_tabs_domain.go: Tabs` | one loop | stays |
| `tile_layout.go: Arrange` | order; drop what is gone; zoom; parents; groups; place; swaps | parents and groups → `AgentTreeDomain`; dropping inline; swaps → `LayoutVo.Swap(swap)`. Five left |
| `tile_layout.go: placeGroup` (45 lines) | root's part; columns; how many; tiles | `groupVo.PlaceIn(area, shape)`: its parameter is the group |

### client, window, page, tuitest

| Function | Steps today | Where they go |
|---|---|---|
| `client: Snapshot` (94 lines) | seven questions, each turned into DTOs | two capabilities of `IWindowProxy`. `Overview(ctx) (window.WindowOverviewDto, error)`, **four things**: projects, agents, warnings, removals. `ProjectDetails(ctx, projectID) (window.ProjectDetailsDto, error)`, **three things**: Boards, Worktrees, repositories (`projectRepositories` inline over the memo). `overview.ToSnapshot(details)` gives today's `WindowSnapshotDto`, so `WindowDomain` stays as it is |
| `client: ChangeCounts` | limit; ask; collect | stays: three steps around a lock |
| `window: Apply`, `SetCurrentProject` | — | "forget the old project's lists" → §3 |
| `window: ResumeProjectDto.Notice` (36 lines) | count; words | two steps: stays |
| `window: TileTitle` | worktree; project folder; repository | stays |
| `page`, `tuitest` | — | nothing to move |

### Sketches

```go
// A
func (m *Model) View() tea.View {
	width, height := m.size()
	if m.refreshes.IsAway() {
		content := AwayScreenVo{SocketPath: m.cfg.SocketPath, RetryInterval: m.cfg.RetryInterval}.View(width, height)
		// no bars, no cursor
	}
	lines := /* the page, filled up to pageHeight */
	if m.popUp != nil {
		lines = canvas.PlaceOver(lines, m.popUp.View(width, pageHeight), width, pageHeight, placementOf)
	}
	content := /* the top bar, the lines, m.bottomLine.View(hints, width) */
	// cursor: as today, only without a pop-up
}

// B — case tea.KeyPressMsg
target := m.scope.Resolve(m.focus(), msg)
switch target.Kind {
case TargetPage:
	return m, m.switchPage(target.Page-1, page.TargetVo{})
case TargetLeave:
	return m, m.pages.Current().StopTyping()
case TargetGlobal:
	return m, m.runAction(target.Action)
case TargetPopUp:
	open := m.popUp
	answer, cmd := open.HandleKey(msg)
	if answer != page.PopUpPending && m.popUp == open { // it may have opened the next one
		m.popUp = nil
	}
	return m, cmd
case TargetPageKey, TargetForwardToAgent:
	return m, m.pages.Current().HandleKey(msg)
}

// C — resumeIntentVo: offerResume (enter), resumeAtOnce (ctrl+r)
func (m *Model) enterProject(project window.ProjectDto, intent resumeIntentVo) tea.Cmd {
	m.window.SetCurrentProject(project.ProjectID)
	changed := m.pages.Broadcast(page.SnapshotChangedMsg{})
	if project.Open {
		return tea.Batch(changed, m.offerResume(project, intent))
	}
	return tea.Batch(changed, /* open it, then projectOpenedMsg{project, intent} */)
}

func (m *Model) offerResume(project window.ProjectDto, intent resumeIntentVo) tea.Cmd {
	count := m.window.ResumableAgentCount(project.ProjectID)
	if count == 0 && intent == resumeAtOnce {
		return m.resumeProject(project) // no refresh here: projectOpenedMsg adds its own, as today
	}
	if count > 0 {
		m.popUp = NewResumePromptDomain(project, count, func() tea.Cmd { return m.resumeProject(project) })
	}
	return m.refresh()
}

// D
func (p *RemovalPromptDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	request, waits := p.Shown()
	if !waits {
		return page.PopUpDismissed, nil
	}
	switch key.String() {
	case "y", "Y":
		if !p.fitsWindow() { // inline: raw window size, not the 80×24 fallback
			return page.PopUpPending, p.say(tooSmall)
		}
		if !p.CanApprove(p.clock()) {
			return page.PopUpPending, nil
		}
		p.Settle()
		return page.PopUpAccepted, p.answer(request, removalApproved)
	case "n", "N":
		p.Settle()
		return page.PopUpAccepted, p.answer(request, removalRefused)
	case "esc":
		p.Settle()
		return page.PopUpDismissed, nil
	}
	return page.PopUpPending, nil
}

// E — BottomHintsVo{Keys, Globals, Policy, TypingInto}: a pop-up sends only Keys, typing only TypingInto
func (b *BottomLineDomain) View(hints BottomHintsVo, width int) string {
	line := func(hints string) string { /* status · hints, as today */ }
	keys := hints.Keys
	for hints.Policy != page.HintsTruncate && len(keys) > 1 && ansi.StringWidth(line(renderHints(keys, accent))) > width {
		keys = keys[:len(keys)-1]
	}
	// then the global ones when there are any and the policy is HintsTruncate or they fit; then cut
}

// F
lines := slices.Concat(r.settings.SwitchLine(inner), r.settings.AddressLines(now), r.settings.NoticeLines(), r.settings.DeviceLines(inner), hints)
if at, shown := r.settings.QRCodeRow(); shown {
	lines = slices.Insert(lines, at, NewQRCodeVo(…).PopUpLines(len(lines), inner, height)...)
}

// G — five things: who is shown, where, their terminals, the focus, the counts
func (p *AgentsPage) sync() tea.Cmd {
	if switched := p.shown.Follow(); switched { // project, its Boards, the shown Board's agents
		p.forgetProject()
	}
	p.lastLayout = p.layout.Arrange(p.shown.TileAgents(), p.window.Parents(), p.shown.AreaBelowTabs(p.width, p.height))
	terminals := p.live.Follow(p.shown.Terminals(p.lastLayout), p.shown.TypingEnded)
	p.focus.KeepIn(p.lastLayout) // after the sizes, as today
	return tea.Batch(terminals, p.counts.AskForNew(p.shown.WorktreeIDs()))
}

// H — case snapshotMsg
m.window.Apply(msg.snapshot)
next := m.afterRefresh(nil) // no longer running, not away; the queued refresh or the next tick
if follower, follows := m.popUp.(IPopUpFollower); follows {
	follower.Follow(m.window.BoardsOfCurrent(), msg.messages)
}
/* removals: Follow; close the ended question, or open the next one while the Developer navigates */
return m, tea.Batch(next, m.pages.Broadcast(page.SnapshotChangedMsg{}))
```

Sketches show the shape; names of small locals may change.

### Cases of `Update`, counted like functions of their own

| Case | Things |
|---|---|
| `snapshotMsg` | 5: apply; end the refresh; the pop-up follows; the removals; tell the pages. Sketch H. Ending the refresh moves before the pop-up and the removals: it reads the project (applied by then) and whether the messages are open (which neither changes) |
| `refreshFailedMsg` | 2: end the refresh; end typing or say why |
| key | 3: who gets it; hand it over; close the pop-up it answered. Sketch B |
| click | 4: ignored while away; the pop-up; the page; the tab |
| motion, release, wheel | 2 each: the pop-up; the page |
| paste | 2: the page; the pop-up |
| window size | 3: keep it; tell the removal question; tell the pages |
| tick | 3: the tick is no longer pending; refresh; the Remote pop-up asks |
| `boardOpenedMsg` | 5: add it; tell an open palette; show it on the Agents page; say so; refresh |
| `projectOpenedMsg` | 3: say so; offer or resume; refresh |
| `MergeWorktreeMsg` | 3: its name; merge; how it ended |
| the others | 1 or 2 |

The largest cases of `runAction`: start agent 3, close board 4, messages 4. A function literal in a case is counted on its own.

## 2. Single-use private methods and functions

60 of them: 40 on `Model`, 12 on `AgentsPage`, 8 elsewhere. The last row is about new code.

| Where | Function | Verdict |
|---|---|---|
| `Model` | `handleKey`, `handlePaste`, `handleClick`, `handleMotion`, `handleRelease`, `handleWheel`, `applyRemovals`, `merge` | inline in `Update`, rules moved (§1) |
| | `runGlobal` | gone: global keys carry action ids |
| | `handleOverlayKey`, `handleRemoteSettingsKey`, `answerRemoval`, `submitForm`, `confirmProgram` | move to the pop-up |
| | `renderPalette`, `renderSwitcher`, `renderForm`, `renderResumeConfirm`, `renderProgramPicker`, `renderConfirm`, `renderKeyList`, `renderMessages`, `removalFits` | move to the pop-up |
| | `renderOverlay`, `renderTopBar`, `renderBottomLine`, `renderAway` | §1 |
| | `stopTyping` | move: `PagesDomain` |
| | `chooseProject`, `requestResumeProject`, `openDeleteProject`, `openRemoteSettings` | inline where the switcher or the action is built, over `enterProject` |
| | `toggleRemote`, `revokePairedDevice`, `revokeAllPairedDevices`, `remotePane`, `pressRemoteSettings`, `dragRemoteSettings`, `releaseRemoteSettings` | move: `RemoteSettingsPopUp`, inline in its keys and mouse methods |
| | `renderPairingQR` | move: `QRCodeVo` (never used `Model`) |
| root, functions | `typingHint`, `paintPaneSelection` | inline in `BottomLineDomain.View`; method of `PaneTextVo`, which has the rows |
| `AgentsPage` | `visibleAgents`, `fetchNewCounts`, `syncFocus` | move: §0; the typing half of `syncFocus` → `LiveTerminalsDomain.Follow` |
| | `syncStreams`, `startStream`, `syncSizes` | `LiveTerminalsDomain.Follow` |
| | `enter`, `merge` | inline |
| | `tileTitle`, `renderTile`, `renderBody`, `renderStrip` | move: §1 |
| `TileLayoutDomain` | `dropStaleState`, `applySwaps`, `placeGroup` | inline; `LayoutVo.Swap`; `groupVo.PlaceIn` |
| `WindowDomain` | `defaultProjectID` | inline in `Apply` |
| `client` | `projectRepositories`, `toPairedDeviceDto` | inline |
| `client` | new: the memo's `Fresh`, `Remember` | *keep*: each frames the lock |

## 3. Duplicated code

| Places | Home |
|---|---|
| Command with a deadline, most with failed + done, 13 times in `tui`, 4 in `tui/agents` | `page.DaemonCmd(timeout, ask func(ctx) tea.Msg)`; `page.ChangeCmd(timeout, change func(ctx) (tea.Msg, error))`; `page.ActionCmd(timeout, done, change func(ctx) error)` over it |
| "The Remote pop-up is still open" and "it failed", 4 times each | one case in `Update`; the failure once in `RemoteSettingsPopUp.Update` |
| Box as high as its lines, 9 times | `canvas.PopUp` (theirs); the width `min(overlayWidth, width-2)` → `popUpWidth(width)` |
| Wrap a text and style each line: form, resume, confirm | `wrapStyled(text, width, style)`, function with three callers |
| "Contains every word of the query": palette, switcher | `containsEveryWord(text, query)`, function with two callers |
| up / down / esc / typing into the search line: palette, switcher | left alone: 6 lines, different after the first |
| Forget Boards, Worktrees, Repositories: `Apply`, `SetCurrentProject` | private `WindowDomain.forgetProjectLists()` |
| `WorktreesOfCurrent()` and `Worktrees()` | `Worktrees()` |
| Turned-off remote forgets its code: `ApplySnapshot`, `ApplyStatus` | private `RemoteSettingsDomain.takeStatus(status)` |
| `BoardTabsDomain.Next`, `Previous` | private `step(delta)` |
| Inside of a tile's border: sizes, pointer, cursor | `TileVo.ScreenArea()` |
| Tile of an agent: focus, cursor, swap, neighbour | `LayoutVo.IndexOf(agentID)` |
| Streams, sizes, typing on both terminal pages | `screen.LiveTerminalsDomain` (theirs) |
| `HandleWheel` on both pages | `screen.MousePaneVo.Wheel` (theirs) |

Left alone: the two-line `Display…` methods (each names what is made safe), the three counts of agents in `WindowDomain`,
`if err != nil { return X{}, rpcerror.FromClient(err) }`, the `make` + `append` conversions in `client`.

## 4. Renames

| Old → new | Why | Outside my area? |
|---|---|---|
| `WindowDomain.CanStartAgent` → `CheckProjectOpen` | returns an error: `CheckXxx`; not only for agents | **yes** `tui/terminals` |
| `WindowDomain.CanToggleProject` → `CheckProjectChosen` | same; asked for seven actions | no |
| `WindowDomain.WorktreesOfCurrent` → `Worktrees` | same method twice | **yes** `tui/terminals` |
| `IPopUpOwner.PopUpOpen` → `HasPopUpOpen` | reads as a question | **yes** `tui/terminals`, `tui/review` |
| `WindowDomain.Ancestors` → `Parents`, parameter of `Arrange` too | an agent's parent, not all ancestors | no |
| `WindowDomain.Warning` → `WarningOf`; `LiveAgentCountOnBoard` stays | of what? | no |
| `RemoteSettingsDomain.OnToggle` → `IsOnSwitch`, `Busy` → `IsBusy`, `CodePending` → `IsCodePending`, `NeedsCode` stays | questions; "on toggle" reads as an event | no |
| `ActiveURL` → `AddressToCopy` | says what for; may be the login URL | no |
| `RemovalPromptDomain.Settle` → `SettleShown`; `Apply` → `Follow` | which one; also reports whether the shown one ended | no |
| `overlay…`, `TargetOverlay`, `overlayWidth` → `popUp…`, `TargetPopUp` | UL-MAP and the package say pop-up | no |
| `Model.call` → `page.ActionCmd` | says nothing | no |
| `statusSeq`, `shownIdx`, `rs` | abbreviations | no |
| `defaultScreenW`, `defaultScreenH` → `…Columns`, `…Rows` | abbreviation; the unit | no |
| `AgentsPage.closed`, `seenLive` → `closedTiles`, `seenLive` in `ShownAgentsDomain` | the tile was closed, not the agent | no |
| `window.AgentProgramDto.Woken` → `WakesIdleAgents`, `.Default` → `IsDefault`, `.WakeTried` → `WasWakeTried`, `window.AgentDto.NoTurnReminder` → `LacksTurnReminders` | subject; a bool that starts with "No"; same words as the lead's `IsDefault`, `WasTried`, `ReceivesTurnReminders` | no: the window's own DTOs |
| `sendInput(agentID)` → goes with `LiveTerminalsDomain` | returned a function instead of sending | no |
| `TileVo.Root`, `TileTitleVo.Root` → `IsRoot`; `LayoutVo.Zoomed` → `IsZoomed`; `BoardTabVo.Warning`, `Done`, `Shown` → `HasWarning`, `IsDone`, `IsShown` | bools that read as things | no |
| Theirs, called here: `Motion` → `Drag`, `Wheel` → `ScrollSelection`, `CopyCmd` → `Copy`, `ScrolledBack` → `LinesBack` | see `tui-pages.md` §4 | theirs |

Kept: `StatusCmd`, `FrameCmd` (`…Cmd` is how Bubble Tea names a function that gives a `tea.Cmd`; used everywhere),
`Enabled`, `Installed`, `Open`, `Frozen`, `Resumable` (they describe the thing itself).

## 5. Signatures

| Now | Then |
|---|---|
| `renderHints(hints, accent bool)` | `renderHints(hints, keyStyle lipgloss.Style)` |
| `openProjectForResume(project, explicitResume bool)`, `projectOpenedMsg.explicitResume` | `resumeIntentVo` |
| `toggleRemote(enable bool)` | written in the key: what to ask and which label, chosen once |
| `defaultProjectID(preferOpen bool)` | inline |
| `placeGroup(…, alone bool)` | `PlaceIn(area, shape GroupShapeVo)`: `rootOnTop`, `rootBeside` |
| `renderPairingQR(payload, paneLines, inner, pageHeight)` | method of `QRCodeVo`, 3 parameters |
| `TargetVo.SelectBoard bool` next to `BoardID` | gone: a `BoardID` is the wish (only one place sets both) |
| `[2]int` for a size | `screen.TerminalSizeVo` (theirs) |
| `NewAgentsPage(…4)`, `ListShells` (3 results) | kept: within the limits |
| `IWindowProxy.AnswerRemoval(…, approved bool)` | kept: data the Daemon asks for |

## 6. Unconventional or hard to read

| Where | What |
|---|---|
| `frame.go` | `loaded` is written and never read: remove |
| `repository.go` | `IBoardOwner.ShowBoard` is never called through the interface: remove from it |
| `window` | `RemoteStatusDto.DisplayHostname`, `AgentDto.BoardName`: nobody reads them: remove |
| `remote_settings.go` | `Loaded()` has no caller; `copyCode := code` copies a copy |
| `frame_view.go`, `frame_input.go` | `rs == nil`, `confirm == nil`, `remoteSettings == nil` cannot happen: gone with `popUp` |
| `frame.go`, `frame_view.go`, `key_scope.go` | variables `page`, `screen`, `window` hide the imported package |
| `renderProgramPicker` | comment wrapped in the middle of a sentence |
| `agents_page.go` | `resetForProject` comment longer than a line; "closed" explained there, not at the field |
| `Model` | comment "It only routes" is not true today; true afterwards |
| `tile_layout.go`, `domain.go` | `sort.SliceStable` next to `slices` |
| `dto.go` | `DisplayName` methods far from their type: next to it |
| `daemon_proxy_remote.go` | blank line after every statement, unlike the rest of the package |
| `StatusLevelVo` | the zero value is "success": left, a change would touch every page |

## 7. Visible outside, listed only

| Text or key | Remark |
|---|---|
| "Thaw project" shows key `f` | `f` only freezes: `ActionFreezeProject` on a frozen project thaws it, `ActionThawProject` has no key |
| "Switch project" / "Projects" / "find a project"; "Cajex Everywhere" / "commands" | two names for one pop-up |
| `agent asks to remove…  y remove` / status "approved the removal of" | remove, approve |
| `PAIRED DEVICES (1)`, `revoked 1 paired device(s)`, `in 1 file(s)` | "(s)", while agents have a real plural |
| `esc not now` / `esc later` / `esc cancel` / `esc close` | four words, three meanings |
| Start agent program picker: the bottom line shows the form's keys (`tab next field`), the box shows its own | reads like a mistake; kept byte for byte (Q4) |
| `Remote access settings` / `Remote Access (Tailscale)` / `Tailscale Remote Access` | three spellings |

No log keys in this area.

## 8. Risks

### Order and timing

| Risk | Pinned by | Before the move |
|---|---|---|
| **Bytes.** An empty lipgloss text still draws escape sequences; most tests strip styles | nothing for raw bytes | **T1:** golden files of the raw `View().Content` for every pop-up, each status, each focus, frozen, warning, removal notice, away, 80×24, 60×15 and 160×50; plus agents: tile states, strip, tab row scrolled, zoom, empty states |
| A pop-up closes in the same update in which its action runs; the next pop-up replaces it | `TestModel_ProjectSwitcher`, palette and form tests | — |
| The pop-up is closed only when it is still the open one | nothing | T2: palette → Show keys, switcher → Add project, Delete project |
| Refresh: one in flight, one queued; messages asked for only while their pop-up is open **when asked** | refresh tests in `frame_test.go` | — |
| Messages: a snapshot without messages puts the highlight on row 0, so the first one, not the newest, is highlighted when a refresh was on its way | nothing | T3, as it is today (Q4) |
| Answers of an earlier Remote pop-up reach the one open now; none reaches a closed one | nothing (`frame.go:186`, `:199` never run) | T4 |
| Remote tick: refresh, then load unless busy, then code | `remote_settings_ux_test.go` | — |
| Removal question opens only while navigating, no page pop-up open, one snapshot after the last ended | `removal_prompt_test.go` | — |
| Removal "fits" uses the raw window size, 0×0 before the first one | `Long names never push what is lost off a small window` | T5: before any size `y` is refused |
| ctrl+r on a closed project without resumable agents: the expiry of "opened project …" is dropped (`frame.go:233-240`) | nothing | T6, as it is today. **No lasting effect:** the answer to the resume always replaces that status, by its notice (never empty: "no agent to resume") or by the failure, at the latest after `resumeTimeout` (15 s), and both have their own expiry. What can be seen: the first status stays longer than its lifetime only while the Daemon takes longer to answer |
| A Developer's drag continues on the page when a pop-up opens over it | nothing | T7 |
| `ctrl+v` in palette and switcher: the command of the text input is dropped for a key, kept for a paste | nothing | T8 |
| The two halves of a refresh: one command, one deadline, one message; a failure ends it where it does today; without a project the second is not asked | `TestDaemonProxy_Snapshot` for each half, refresh tests | T12: a failing `ProjectDetails` fails the whole refresh and `ListMessages` is not asked |
| `Overview` has no project id, so a mock can no longer give p1 and p2 different projects and agents by argument, as about 35 set-ups do | — | one helper `h.answerRefresh(projectID, snapshot, err)` splits the snapshot into both expectations; the few tests whose lists differ per project register the second answer when they switch. Without a project it expects no `ProjectDetails`, so asking fails the test |
| Agents: streams, sizes, focus, typing ended, counts, in this order. The terminals follow in one call; the name is looked up by the id typing ended for | `agents_page_test.go` (typing, streams, sizes) | — |
| Agents: a reconnected stream starts in the old size; a queued one is resized on screen only | `agents_page_test.go` for the first | T9 for the second. A tiled agent's first screen is created in the size of its tile instead of 80×24 and resized before any output: T9 compares the drawn screen |
| `CursorHidden` is read from another goroutine | `cursor_visibility_output_test.go`, `-race` | — |

### Behaviour no test runs today

Baseline on 14610ff: all `tui` packages pass; statement coverage 94.1 % `tui`, 94.3 % `agents` (driven from `tui`), 93.4 %
`client`, 74.9 % `window` (its own tests alone).

| Behaviour | Test |
|---|---|
| Messages: `up`/`down`/`j`/`k`, enter on a message without a sender, scrolling to the highlighted one, `v` twice | T10 |
| Program picker: `up`, `left`, `esc`; form: `shift+tab` | T10 |
| `?` and `R` twice from the palette or a message (toggle) | T10 |
| Switcher: enter on an open project with resumable agents, ctrl+r on an open one without | T11 |
| Failures: list programs, close board, open board, resume, load / code / revoke at the remote | T11 |
| A board opened while another page is shown | T11 |
| Remote: "connecting…", endpoint and login URL together, "generating…" | T1 |

Test lines that read private fields or call private methods (`model.page()`, `model.pages`, `model.remoteSettings`,
`model.removals`, `tt.status.render()`, constructors that get a new argument, about 40 lines) are pointed at the new place.
No expected value changes.

## 9. Commits

Each one builds, lints and passes on its own. "after theirs" means the numbered commit of `tui-pages.md` §9.

| # | Commit |
|---|---|
| 1 | `test(tui)`: T1–T11 (T12 with commit 16) against today's code |
| 2 | `refactor(tui)`: `page.DaemonCmd`, `ChangeCmd`, `ActionCmd`, `PopUpAnswerVo`; used by frame and agents. **`tui-pages` waits for this one** |
| 3 | `refactor(tui)`: remove what nobody reads (§6) |
| 4 | `refactor(tui)`: `PagesDomain`, `BottomLineDomain`, `AwayScreenVo` |
| 5 | `refactor(tui)`: `RefreshCycleDomain` |
| 6 | `refactor(tui)`: `IPopUp` and `Model.popUp`; confirm, resume prompt, key list, messages (needs `canvas.PopUp`, after theirs 2) |
| 7 | `refactor(tui)`: palette, switcher, forms, program picker; `enterProject` |
| 8 | `refactor(tui)`: removal question |
| 9 | `refactor(tui)`: `RemoteSettingsPopUp`; the old kinds and fields go |
| 10 | `refactor(tui)`: message, key and mouse cases; global keys carry action ids |
| 11 | `refactor(window)`: lists forgotten in one place, `TileTitleVo.View`, `AgentDto` questions |
| 12 | `refactor(agents)`: `AgentTreeDomain`, `PlaceIn`, `LayoutVo` questions, Board tabs |
| 13 | `refactor(agents)`: `ShownAgentsDomain`, `TileFocusDomain`, `LineCountsDomain` |
| 14 | `refactor(agents)`: `LiveTerminalsDomain` (after theirs 3–5) |
| 15 | `refactor(agents)`: tiles and strip draw themselves |
| 16 | `test(tui)`: `answerRefresh` in the harness, still over `Snapshot`; then `refactor(client)`: repositories memo, `Overview` and `ProjectDetails` |
| 17 | renames inside the area, one commit per package; test names |
| 18 | cross-area renames of §4, together with `tui-pages`; the two of us do them, not the lead |
| 19 | `docs`: `ARCH.md` §11 of `tui`, UL-MAP code names (`overlay…`, `RemoteSettingsPopUp`) |

## 10. Decisions of the lead (2026-12-24)

| # | Question | Decision |
|---|---|---|
| Q1 | Handler of one case written in the case; a Domain draws itself; golden files kept; tests pointed at the new place | yes; each case holds at most five things (table in §1) |
| Q2 | `RemoteSettingsPopUp` | yes, and into UL-MAP |
| Q3 | `DaemonProxy.Snapshot` as one thing | no: `Overview` and `ProjectDetails` (§1) |
| Q4 | Three things that look like mistakes: the program picker's bottom line; the first message highlighted when a refresh was already on its way; the dropped expiry after ctrl+r | kept as they are, on the owner's list |
| Q5 | Pop-ups stay in package `tui` | yes |

## 11. Deviations found while implementing

| Commit | Design | Done instead, and why |
|---|---|---|
| 7 | `SwitcherActionsVo{Choose, Resume, Delete}` | also `Add`: the "+ Add project" row has no project to choose |
| 9 | `QRCodeRow()` | the QR code goes between the address and the notice, so `RemoteSettingsPopUp` joins what is above and below it and needs no row number |
| 9 | painting the selection as a method of `PaneTextVo` | inline in `RemoteSettingsPopUp.View`, its only caller |
| 10 | `MergeOutcomeDto.ToMessage(name)` | `Summary(name)` already is that text; the case picks done or failed |
| 13, 14 | 13 before 14 | 14 first: `ShownAgentsDomain` hands its terminals to `LiveTerminalsDomain` |
| 12 | `AgentTreeDomain.Groups()` | the groups are made in the constructor; `PlaceIn(area)` is all a caller needs |
| 13 | `ShownAgentsDomain.Reset()`, `AreaBelowTabs`; `AgentsPage.move` | `Follow` resets on a project change; `BoardTabsDomain.AreaBelow`; the neighbour is a question to `LayoutVo`; also `TerminalOf`, `NameOf`, `Count`, `ProjectID` |
| 16 | the memo holds the clock | the proxy does and passes the time in, so a search still counts from when it began |
| 16 | tests keep their steps | `Init asks for a snapshot…` ran on Boards that no Daemon sends before a project is known; it now also gets the next tick. What it expects is unchanged |
| 17 | private `Model.quit` | inline in `runAction`, its only production caller; tests close the pages |
| 10 | private `Model.resumeProject` | inline in `offerResume`, its only caller; new private `isPopUpOpen(focus)` with five callers. 11 private methods, 10 after commit 17 |
