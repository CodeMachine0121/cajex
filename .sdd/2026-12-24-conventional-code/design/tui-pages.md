# Design — area `tui-pages`

`tui/review`, `tui/terminals`, `tui/screen`, `tui/canvas`. Read line by line on 14610ff. No behaviour, no key, no text and
no byte of a drawn line changes.

**Agreement with `refactor-tui-frame`:** reached on 2026-12-24; it covers S1–S6 below and the cross-area rows of §4.

## 0. Shape

### Shared with `tui-frame`

| # | What | Shape |
|---|---|---|
| S1 | Pages | `IPage` and the optional page interfaces keep their names and signatures |
| S2 | Part of a screen | A struct with its own state, `XxxDomain`, in the package of its page. It draws itself: `View(width, height int) []string`, without `height` when its height is fixed. No base type, no interface. It never talks to the Daemon |
| S3 | Pop-up | A part that takes keys: `HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd)`; `PopUpPending`, `PopUpAccepted`, `PopUpDismissed` (new in `tui/page`, theirs). Ours are fields of their page, which closes them, reads the choice and acts. The frame's ten sit behind its own `IPopUp` and act themselves |
| S4 | Live terminals | `screen.LiveTerminalsDomain` (ours) replaces the streams / sent sizes / typing code both pages carry; they move `AgentsPage` after we landed it. `Follow(shown []LiveTerminalVo, ended func(id string) tea.Cmd) tea.Cmd` does four things: drops what is not shown; starts what has no stream, or an ended one that is not `LiveEnded`; `Fit`; ends typing into a terminal that is gone or ended and asks `ended` for the command that says so. `Fit(shown)` resizes the screens and tells the Daemon a new size of a `LiveRunning` one. `LiveTerminalVo{ID, Area canvas.RectVo, State}` with `LiveRunning`, `LiveQueued`, `LiveEnded`; only the zero `Area` means "not drawn". A start takes the area's size, else the old screen's, else 80×24. An ended one forgets its sent size on both pages (no exited shell runs again under its id). `TerminalsPage` uses `Start` and `Fit` after an open, `Fit` on a window resize: it restarts no ended stream there today. `BeginTyping` scrolls to the bottom before it sets the sink and works without a screen: a later start sets the sink. `Drop` keeps the typing id, `Reset` clears it |
| S5 | A question to the Daemon with a deadline | `page.DaemonCmd(timeout, ask)` (theirs). Used by `TerminalsPage` and `LiveTerminalsDomain`. **Not by `tui/review`:** `client.DaemonProxy` already sets the deadline of every question about Changes (5 s, 10 s for a file) |
| S6 | Box as high as its lines | `canvas.PopUp(title, lines, width) []string` (ours): chooser, prompt, picker, and eight places in the frame |

### New objects

| Object (file) | State | Responsibility |
|---|---|---|
| `screen.LiveTerminalsDomain` (`live_terminals.go`) | `TerminalLinkVo` (Follow, Send, Resize), streams, sent sizes, who is typed into | Keeps one screen and stream per terminal, sends typing to one of them, tells the Daemon a size once |
| `review.ReviewTargetDomain` (`review_target.go`) | project id, Worktree under review, wanted Worktree id, the settings | What is reviewed: answers `Query()`, `FileQuery(path, confirmed)`, `ViewedQuery(path)`; draws the toolbar |
| `review.ChangeReaderDomain` (`change_reader.go`) | `IChangeProxy`, colourer, one `LoadDomain` each for list, file and picker counts | Builds the commands that ask the Daemon |
| `review.LoadDomain` (`load.go`) | generation, running | `Begin() int`, `End(generation) bool`, `Cancel()`, `IsRunning()`: only the latest answer counts. Replaces three hand-kept pairs |
| `review.OpenFileDomain` (`open_file.go`) | path, file, kind when opened, state, message, "left the Changes", remembered n / N, last answer, document | The file being read; draws the file bar and the notice shown instead of lines |
| `review.ChangesPaneDomain` (`changes_pane.go`) | open file, cursor, search, mouse selection, page size, settings | The right pane: rows, moving, folds, search, selection. Becomes the `ISelectableText` instead of the page |
| `review.ReviewLayoutVo` (`layout.go`) | width, height, search line open | The page's geometry in one place: panes height, rows height, file list width, changes area, room for panes |
| `review.CellRowDomain` (`cell_row.go`) | window of columns, column reached, run being drawn, output | Draws cells into a cut-out of a line, one style run at a time, with the ‹ › marks |
| `terminals.TabRowVo` (`tab_row.go`) | drawn row, underline, columns of the clickable parts | The tab row as drawn and `At(column)`; replaces three results and `tabRowHitVo` |

Extended: `ReviewSearchDomain` (open, typing, its line), `FileListDomain` (its view, order before a file left),
`WorktreePickerDomain` (open, its view and keys), `PlaceChooserDomain` (view, keys), `RenamePromptDomain` (keys).

Result: `ReviewPage` goes from 49 private methods to 9 (`clear`, `choose`, `openPicker`, `reload`, `openSelected`,
`openNeighbour`, `stepFile`, `goToChange`, `rereadWithSettings`), `TerminalsPage` from 36 to 11 (`area`, `forgetShells`,
`followProject`, `requestList`, `runningFocused`, `openChooser`, `openShell`, `closeTab`, `paneAt`, `mousePane`,
`shownTerminals`). Each has two callers or more. Both stay above the five that ask for a check; checked: they coordinate parts
and the Daemon, which is the page's own job.

## 1. Moves

A message or key switch counts as one thing (dispatch), and each of its cases counts like a function of its own: at most
five things. A handler used by one case is written in that case, after its rules moved out.

| Case of `Update` | Things it does |
|---|---|
| review `SnapshotChangedMsg` | follow the project; choose the wanted Worktree; start over; reopen an outdated picker; read again (5) |
| review `reviewListMsg` | apply the list; select the open file again; read it again after a setting changed; mark that it left; else open the selected file (5) |
| review `reviewFileMsg` | update the listed data of an equal answer, or show the new one (2; `ChangesPaneDomain.Show`: anchor, state, folds, cursor, search: 5) |
| review picker, viewed, window size | 1, 2, 1 |
| terminals `shellsMsg` | ask again when outdated; apply; close the prompt of a gone Terminal; `live.Follow`, which also ends typing (4) |
| terminals `shellOpenedMsg` | count the answer; add the tab; start the stream; `live.Fit`; begin typing (5) |
| terminals renamed, closed, window size, stream ended | 2, 1, 2, 2 |

So that `shellsMsg` only applies the list, the shells whose close is not answered yet (`closing`) move from the page into
`TerminalTabsDomain`: `Remove` remembers them, `Apply` leaves them out, `CloseAnswered(shellID)` and `Reset` forget them.

### review

| Function | Steps today | Where they go |
|---|---|---|
| `review_page.go: snapshotChanged` | project switched; wanted Worktree arrived; Worktree gone; picker outdated; read again | "clear, then picker if visible" is written twice: one condition. Picker test → `WorktreePickerDomain.Lists(worktrees)`. Sketch A |
| `review_page.go: Update` | dispatch | cases hold the shrunk `resize`, `listLoaded`, `fileLoaded`, `snapshotChanged` |
| `review_page.go: clear` | resets 5 groups of fields | each part's own `Reset` / `Cancel` |
| `review_page_keys.go: HandleKey`, `commonKey`, `pickerKey`, `searchKey`, `changesKey` | one dispatch in five functions | picker → `WorktreePickerDomain.HandleKey`; search → `ChangesPaneDomain.HandleSearchKey`; moving → `ChangesPaneDomain.HandleKey(text) bool`; the rest inline in `HandleKey` |
| `review_page_keys.go: nextChange` | remember while loading; next match; next change in file; neighbour file; say there is none | `OpenFileDomain.RememberStep`, `ChangesPaneDomain.GoToMatch / GoToChange`, one neighbour call instead of two. Sketch B |
| `review_page_load.go: listLoaded` | drop stale; show failure; apply; still listed; left the Changes; open selected | stale → `LoadDomain.End`; left → `ChangesPaneDomain.MarkLeft()` and `FileListDomain.Deselect()` |
| `review_page_load.go: openSelected` | nothing selected; reset 8 fields; load | `OpenFileDomain.Close()` / `Open(path, jump)` |
| `review_page_load.go: loadFile` | read change; read new version; compare; build; notes | `ChangeReaderDomain.ReadFile`; `FileChangeDto.HasLines()`, `FileAnswerVo.Equals`, `FileAnswerVo.Document(colourer, openedKind)` |
| `review_page_load.go: fileLoaded` + `place` | drop stale; ignore after leaving; failure; unchanged; choose state; restore folds; place cursor; search again | drop / ignore / failure in the case; state → `OpenFileDomain.Show(answer)`; the rest → `ChangesPaneDomain.Show`. Sketch C |
| `review_page_load.go: neighbour` | next in list; else next in the former order | `FileListDomain.Neighbour(path, step)`, which keeps the former order itself |
| `review_page_mouse.go: HandleWheel` | drag; direction; bounds; picker; list; changes | direction → `screen.WheelStep`, bounds → `ReviewLayoutVo` |
| `review_page_view.go: View`, `renderPanes` | blank page; toolbar; panes or hint; picker; pad | stays, `renderPanes` inline, parts draw themselves |
| `review_page_view.go: renderToolbar`, `toolbarGroups` | chip; branch; three button groups; widest form that fits; join | `ReviewTargetDomain.View(width)`; groups → `ReviewSettingsDomain.Buttons(width)` as labelled groups, the target joins them with or without labels (no `labels bool`) |
| `review_page_view.go: renderFileList`, `fileListLine` (23 statements) | find selection; scroll; per row: folder, note, mark, tick, letter, name, counts, join | `FileListDomain.View(width, height)`; row → `FileListRowVo.View(width, selected)`; letter and counts → `paintStatus`, `paintCounts` (§3) |
| `review_page_changes_view.go: renderFileBar` (16) | which file; name side; counts; viewed mark; join | `OpenFileDomain.View(width)`; name → `ChangedFileDto.DisplayPath()` |
| `review_page_changes_view.go: renderChanges`, `renderRows`, `renderRow`, `renderSide` | bar; notice or rows | `ChangesPaneDomain.View`; `renderRow(index, width)` and `renderSide(index, side, line, width)` stay private there (rows and `PlainLine`; three calls) |
| `review_picker_view.go: placePicker`, `pickerLine` | column widths; rows and headings; box width; bar; draw; place | `WorktreePickerDomain.View(width, projectName)`, `PickerRowVo.View`; placing stays in the page (its minimum row is 1, `canvas.PlaceOver` has 0) |
| `line.go: Render` (16), `cells`, `background`, `foreground`, `amberAt`, `runVo` | cells; colours; clip; runs; fill; two marks; pad | `CellRowDomain`; a tab becomes one cell of n columns. Sketch D |
| `document.go: NewFileDocumentDomain` (depth 4), `versionTexts`, `countChanges` | rebuild texts; colour; gaps; sections; tail | `FileChangeDto.VersionTexts(newVersion)`; `ChangedSectionDto.Runs()` groups lines into unchanged runs and changes, which also numbers them; colours held once, not per segment |
| `document.go: Rows`, `gapRows`, `sectionRows`, `changeRows` | notes; folds; group; unified or split | `Rows(view)` over the runs. Sketch E |
| `search.go: find` (depth 4) | fold lines; row lines; matches | `ReviewRowVo.SearchedLines()` says what a row holds, `searchedLineVo.MatchesOf(query)` finds; `find` keeps two callers |
| `cursor.go: Restore` | find line or nearest; place | search → `ReviewRowsVo.IndexNear(anchor)`; `ReviewRowsVo` (named slice) also gets `FirstRowsOfChanges`, `NewNumberNear`, the row gets `NewNumber()` |
| `file_list.go: displayOrder` | order of files | `ChangeListDto.FilesByFolder()` |
| `picker.go: summaryOf` | text | `ChangeListDto.Summary()` |

### terminals

| Function | Steps today | Where they go |
|---|---|---|
| `terminals_page.go: Update` + `handleShells`, `handleOpened`, `handleRenamed`, `handleClosed` | dispatch | cases; streams, sizes and typing → `LiveTerminalsDomain`, `closing` → `TerminalTabsDomain` |
| `terminals_page.go: handleShells` | drop stale; ask again; apply; close the prompt; streams; sizes; say that typing ended | `live.Follow(p.shownTerminals(), ended)`; `ended` holds the name read before the list is applied |
| `terminals_page_keys.go: HandleKey`, `handlePromptKey`, `handleChooserKey` | dispatch | pop-ups answer by S3, the page acts on Accepted |
| `terminals_page_keys.go: split` | focused; room; ask | `TerminalTabsDomain.SplitRequest(direction, area) (OpenShellDto, bool)`, rest inline |
| `terminals_page_keys.go: closeTab` | remove; end typing; drop screens; ask; sizes | five: stays, with `live.Drop` |
| `terminals_page_mouse.go: HandleWheel` | drag; find pane; into its cells; encode; send | last three → `screen.MousePaneVo.Wheel(wheel) tea.Cmd` |
| `terminals_page_mouse.go: HandleMousePress`, `pressTabRow` | tab row; pane; typing; focus; select | `pressTabRow` inline over `TabRowVo.At` |
| `terminals_page_streams.go: syncStreams`, `startStream`, `syncSizes`, `dropStream`, `sendInput` | stream upkeep | `LiveTerminalsDomain`; the walk over the panes becomes `shownTerminals` |
| `terminals_page_view.go: View`, `areaLines` | tab row; notice; panes or hint; pop-up | stays, `areaLines` and `paneLines` inline |
| `terminals_page_view.go: areaRow` | clone, filter, sort, join panes per row | `SplitLayoutVo.View(area, contents) []string`, recursive: leaf fits its lines, stacked appends, side by side joins with the divider. No sorting |
| `terminals_page_view.go: tabRows` (16) | cells; button; right end; fit | `NewTabRowVo(tabs, folder, badge, width)` |
| `terminals_page_view.go: nameLine`, `shortFolder`, `renderChooser` | text | `TerminalTabsDomain.NameLine(shellID, badge, width)`, `ShellDto.DisplayFolder(userHome)`, `PlaceChooserDomain.View(width)` |

### screen, canvas

| Function | Where |
|---|---|
| `input_delivery.go: start`, `deliver` | `deliver` a function literal, the second goroutine of `start`; `enqueue` returns false when the input did not fit and frames its lock with `defer`; the reader then calls `fail` outside that lock, as today |
| `mouse_selection.go: forward` | sending → private `MousePaneVo.deliver(input)`, shared with `MousePaneVo.Wheel` |
| `terminal_modes.go: encode` | takes the event, reads motion and release from its type |
| `output_stream.go: pump` | a function literal in the goroutine that runs it |
| `canvas` | no function to move |

### Sketches

```go
// A — case page.SnapshotChangedMsg
project, _ := p.window.CurrentProject()
switched := p.target.Follow(project.ProjectID) // false for the first project
if worktree, arrived := p.window.WorktreeByID(p.target.WantedID()); arrived && !switched {
	return p.choose(worktree)
}
if switched || p.target.IsGoneFrom(p.window) {
	p.clear()
	if p.visible {
		return p.openPicker()
	}
	return nil
}
if !p.visible { return nil }
if p.picker.IsOpen() && !p.picker.Lists(p.window.Worktrees()) { return p.openPicker() }
// … then the list, and the open file unless it is being read

// B
func (p *ReviewPage) goToChange(step int) tea.Cmd {
	switch {
	case p.changes.File().IsLoading():
		p.changes.File().RememberStep(step)
		return nil
	case p.changes.IsSearching():
		p.changes.GoToMatch(step)
		return nil
	case p.changes.GoToChange(step):
		return nil
	}
	jump, warning := jumpFirstChange, "no more changes"
	if step < 0 {
		jump, warning = jumpLastChange, "no earlier changes"
	}
	if cmd, opened := p.openNeighbour(step, jump); opened {
		return cmd
	}
	return page.StatusCmd(warning, page.LevelWarning)
}

// C — the path is compared first: an answer for another path leaves the load running, as today
case reviewFileMsg:
	file := p.changes.File()
	if msg.path != file.Path() || !p.reader.EndFile(msg.generation) || file.KeepsDocumentOver(msg) {
		return nil // stale; or the file left the Changes; or a reload failed
	}
	switch {
	case msg.err != nil:
		file.Fail(msg.err)
	case msg.unchanged && file.HasDocument():
		file.Update(msg.answer.Change.File)
	default:
		p.changes.Show(msg.answer, msg.document) // anchor, state, folds, cursor, search
	}

// D
func (l *ReviewLineDomain) Render(textWidth, offset int, matches []CellMarkVo, current *CellMarkVo) string {
	if textWidth <= 0 {
		return ""
	}
	band := l.band() // nil: none
	row := NewCellRowDomain(offset, textWidth, band)
	for position := 0; position < len(l.Text); {
		cell := newCellVo(l.Text, position, row.Column())
		position = cell.end
		background := band
		switch { /* current match, match, Changed Word */ }
		foreground := canvas.ColourText
		/* dimmed: muted; plain text on strong bands; else the syntax span */
		row.Draw(cell, foreground, background)
	}
	return row.Finish() // fills the band, sets ‹ and ›, pads
}

// E
for _, run := range d.runs {
	oldSide, newSide := slices.Concat(run.Unchanged, run.Removed), slices.Concat(run.Unchanged, run.Added)
	switch {
	case d.isFolded(run): // the fold row
	case view == ViewUnified: // the removed lines, then newSide, all on Left
	default: // index by index: oldSide on Left, newSide on Right
	}
}
```

## 2. Single-use private methods and functions

| Where | Function | Verdict |
|---|---|---|
| review/`ReviewPage` | `resize`, `snapshotChanged`, `listLoaded`, `fileLoaded` | inline in `Update`, rules moved (§1) |
| | `pickerKey`, `searchKey`, `changesKey` | move to picker / changes pane |
| | `commonKey`, `enter`, `toggleView`, `toggleViewed` | inline in `HandleKey`; keeping the place → `ChangesPaneDomain`, the mark command → `ChangeReaderDomain` |
| | `place`, `neighbour` | move: changes pane, file list |
| | `renderToolbar`, `toolbarGroups`, `renderSearchLine`, `renderFileList`, `fileListLine`, `renderFileBar`, `placePicker`, `pickerLine` | move to the part that has the state |
| | `renderPanes`, `renderChanges`, `renderRows` | inline |
| review, others | `versionTexts`, `countChanges`, `displayOrder`, `summaryOf` | move to the DTO they read |
| | `neighbourNewNumber` | move to `ReviewRowsVo` (a test calls it) |
| | `gapRows`, `sectionRows`, `changeRows`, `abs`, `marked`, `changedWord`, `strong`, `foreground`, `background`, `cells`, `runVo.render` | gone: inline or replaced by the runs and `CellRowDomain` |
| | `syntaxColourOf` | inline: its switch is a table from token to colour |
| terminals/`TerminalsPage` | `handleShells`, `handleOpened`, `handleRenamed`, `handleClosed`, `promptShellID`, `typingStillPossible` | inline in `Update` |
| | `typingShellName` | inline in `Typing`; the other caller asks `Typing` |
| | `handlePromptKey`, `handleChooserKey`, `split`, `pressTabRow` | inline over the parts |
| | `syncStreams` | inline over `LiveTerminalsDomain` |
| | `shortFolder`, `areaLines`, `areaRow`, `paneLines`, `nameLine`, `renderChooser` | §1 |
| terminals/`TerminalTabsDomain` | `indexOfSplit` | inline in `Add` |
| screen/`inputDelivery` | `enqueue`, `take`, `drop` | keep: each frames `pendingLock` |
| | `deliver` | inline |
| | `start`, `nextFailure`, `close`, `newInputDelivery` | keep: they are what the unexported type offers to `TerminalScreenDomain` |
| screen, others | `pump`, `ContentPointVo.before` | inline |

## 3. Duplicated code

| Places | Home |
|---|---|
| `TerminalsPage` and `AgentsPage`: start, drop, resize, send, end typing, key, paste, text cursor, output and resize messages | `screen.LiveTerminalsDomain` |
| `HandleWheel` of both pages; the "mouse did not reach the program" command there and in `forward` | `MousePaneVo.Wheel`, `MousePaneVo.deliver` |
| Wheel button → −1 / 1 in `ReviewPage`, `MouseSelectionDomain`, `TerminalScreenDomain` | `screen.WheelStep(wheel) int` |
| Panes height in `View`, `HandleWheel`, `viewHeight` (two formulas; equal for every height, checked 0–59) | `ReviewLayoutVo` |
| "Room for panes" test in `View`, `HandleWheel`, `changesArea` | `ReviewLayoutVo.HasRoomForPanes()` |
| Generation + loading flag, three times | `LoadDomain` |
| "Anchor, change, restore, search again" in `resize` and `toggleView` | private `ChangesPaneDomain.keepPlace(change func())` |
| Status letter with its colour: file list, file bar | `paintStatus(letter, background)` |
| `+n −m`: file bar, picker | `paintCounts(added, removed, background)`; the file list passes through its muted colours and stays |
| `runVo.render`, `amberAt`, `paint`: the same style; `bandOrNone` + `banded` | `paint`; a nil band means none |
| Byte lies in a range, four times in `line.go` | `Covers(position)` on the range types |
| `canvas.Pane(title, lines, width, len(lines)+2, true)`: chooser, prompt, picker, frame | `canvas.PopUp` |
| Command with a deadline: list, open, rename, close, resize in `tui/terminals` | `page.DaemonCmd` |
| Centring a line: `View`, `centred`, `areaLines` | `canvas.Centre(text, width)`, left padding only |
| Counting changes and grouping them in `document.go` | `ChangedSectionDto.Runs()` |

Left alone: `TerminalTabsDomain.PaneOf` / `PaneAt` (four short lines each), `FirstChange` / `LastChange`, the two grapheme
loops (`line.go` counts tabs and control characters, `text_selection.go` does not).

## 4. Renames

| Old → new | Why | Outside? |
|---|---|---|
| `MouseSelectionDomain.Motion` → `Drag`, `.Wheel` → `ScrollSelection` | nouns used as actions | **yes** `tui/agents` |
| `TextSelectionDomain.Copied` → `Text`, `.CopyCmd` → `Copy` | nothing is copied yet; type in the name | **yes** `tui/remote_selection.go` (`CopyCmd`) |
| `TextSelectionDomain.Wheel` → `Scroll`, `.Selected` → `HasSelection` | noun as action; unclear subject | no |
| `TerminalScreenDomain.ScrolledBack` → `LinesBack` | reads as yes / no, is a number | **yes** `tui/agents` |
| `PopUpOpen` → `HasPopUpOpen` on both pages | reads as a question | **yes** `IPopUpOwner` |
| `WindowDomain.CanStartAgent` → `CheckProjectOpen`; `WorktreesOfCurrent` → `Worktrees` (theirs, called here) | returns an error; same method twice | **yes** `tui/window` |
| `SplitLayoutVo.CanSplit` → `ScreenOfSplit` | returns the new screen, not only yes / no | no |
| `TerminalTabsDomain.Neighbour` → `FocusNeighbour` | noun as action | no |
| `ReviewSettingsDomain.SetRange` → `ChooseRange`, `rangeChosen` → `chosenRange` | word order | no |
| `FileDocumentDomain.WithNote`, `WithWhitespaceNote` → `AddNote`, `AddWhitespaceNote` | change the document, are not a copy | no |
| `FileDocumentDomain.Expanded` → `ExpandedFolds`, `.Restore` → `RestoreFolds` | of what? | no |
| `ReviewCursorDomain.Page` → `MoveHalfViews`, `.Sideways` → `ScrollSideways`, `.Goto` → `GoTo` | noun, adverb as action | no |
| `WorktreePickerDomain.worktree` → `worktrees`; `FileListDomain.none` → `deselected`, `find` → `indexOf` | a list; unclear; returns an index | no |
| `PaneVo.NameLine` → `HasNameLine`; `tabRowTargetVo.Close`, `New` → `IsCloseMark`, `IsNewTerminal` | bools that read as things or commands | no |
| `TerminalsPage.answered` → `answeredCount`, `listing` → `isListRequested`, `shells` → `proxy` | number; which list; it is the proxy | no |
| `ReviewPage.deletedNote` → `OpenFileDomain.hasLeft`; `openAfter` → `stepFile` | says the fact, not the note | no |
| Tests `TestAgentScreenDomain_*` → `TestTerminalScreenDomain_*` | the type's old name | no |

Renames marked **yes** touch only the two `tui` areas and are done by the two of us, not by the lead.

## 5. Signatures

| Now | Then |
|---|---|
| `renderSide` 6 parameters, `renderRow` 5 with `split bool` | 4 and 2; the pane knows cursor, numbers and view |
| `ReviewLineDomain.background` 5, `amberAt` 5 with 2 bools | gone |
| `changeRows` 5, `split bool` in four functions, `Rows(split bool)` | `Rows(view RowViewVo)` with `ViewUnified`, `ViewSplit` |
| `toolbarGroups(width, split, labels bool)`, `button(label, filled bool, fill)` | `ButtonVo{Label, IsChosen, Fill}` data, no switch |
| `openAfter(moved bool)` | `stepFile(step int)` |
| `encode(mouse, motion, release bool)` | `encode(event tea.MouseMsg)` |
| `CursorKeysInput(up bool, count)` | `CursorKeysInput(direction canvas.DirectionVo, count)` |
| `forward(event, column, row)` | `forward(event)`: the cell is in the event |
| `tabRows` 3 results | `TabRowVo` |
| `CellRangeVo.spans` never uses its receiver | function `graphemesOf(plain)`, two callers |
| `[2]int` for a size | `TerminalSizeVo{Columns, Rows}` |
| Kept: `Lines(dimmed bool)`, `Pane(… focused bool)`, `Gutter`, `RowText`, `Prefix(isCurrent)` | plain data about what is drawn |

## 6. Unconventional or hard to read

| Where | What |
|---|---|
| `canvas/draw.go`, `styles.go`, `text_selection.go`, `terminal_screen.go` | comments start with the old lower-case name (`onBar`, `placeOver`, `placeAt`, `pane`, `fit`, `spread`, `styleSelection`, `selectionScrollMsg`, `lockModifiers`); `Gutter`, `RowText`, `PlacementVo` have none |
| `screen/terminal_screen.go`, `terminal_modes.go` | "the agent's" where it may be a shell |
| `review_page_view.go` | section banners, two with nothing under them |
| `review_page.go` | `pickerCounts` is written and never read: remove. `cellVo.end` the same today |
| `terminals_page_keys.go: split`, `review_picker_view.go`, both `New…Page` | variables `screen`, `page`, `window` hide the imported package |
| `line.go: Prefix`, `terminal_tabs.go: settle` | empty `case`, without a word why |
| `file_list.go` | `sort.SliceStable` next to `slices` everywhere else |
| `document.go` | `rowsCache = map…{}` four times: `clear(d.rowsCache)` |

## 7. Visible outside

The owner decided on 2026-12-24 that these are fixed too. The keys themselves stay.

| Before | After | Why |
|---|---|---|
| `scope` in the toolbar and the key hint | `range` | the term is Range; the flag `--scope` of the command line stays |
| `files ⇄ diff` | `files ⇄ changes` | the page says "changes" everywhere else |
| `split (needs 120 cols)`; toolbar `auto: terminal is N cols` | `split (needs 120 columns)`; toolbar `split needs 120 columns`, as the bottom line | three wordings for one rule |
| `no more changes` | `no later changes` | the pair of `no earlier changes` |
| worktree picker `esc back` | `esc close` | agreed with `tui-frame`: cancel gives up an entry, close puts away a view, not now leaves a question open, back moves the focus |
| `1 lines left` | `1 line left` | real plurals |
| search hint `n/N next match` | `n/N next/prev match` | the other hints say next/prev |
| `copied N chars` | `copied N characters`, `copied 1 character` | the rename prompt says "characters" |
| `only whitespace changed · press i to show it` / `… to hide it` | unchanged | the two agree with each other |

## 8. Risks

| Risk | Pinned by | Before the move |
|---|---|---|
| **Bytes.** lipgloss draws an empty text as two escape sequences (checked), so `paint("")` ≠ `""`, and one run ≠ two runs. `padOn` does this on every full row | almost nothing: most tests strip styles; `line_test.go` checks single runs | **T1:** golden files, fixed size and colour profile, no time, home folder or user name, rewritten one documented way (`-update`), of the raw `View` of both pages: split / unified, fold, search, dimmed, each notice, picker, narrow toolbar, 0–5 rows, tabs, nested splits, chooser, prompt, exited |
| `Render` rewritten (tab as one cell, wide character on an edge) | `line_test.go` | T2: old and new side by side over many texts, offsets and widths; not committed |
| `SplitLayoutVo.View` instead of sort and join | `terminals_split_rename_test.go`, stripped | T1, and T2 for nested layouts and tiny areas |
| Answers out of order | `An answer that is no longer the latest is dropped`, `A reload is not started while one is in flight`, `TestTerminalsPage_LateAnswers`, `AListAskedForBeforeAnOpen…` | — |
| Reader's place: anchor taken before the document is swapped, search refreshed after the cursor is placed | `TestReviewPage_ReaderMovesWhileAReloadIsOnItsWay`, `TestReviewPage_StaysCurrent…` | — |
| Closing the search changes the rows' height before the cursor is fitted | `The search line narrows the changes area by one row` | — |
| Ended while typed into: name read before the list is applied | `a shell that exits while typed into…`, `a tab closed in another window…` | `Drop` must not end typing: `Follow` says "ended" as its last step |
| The frame sends page messages to every page. A resize answer carries only an id today | nothing | T3: it carries its `LiveTerminalsDomain`, and another one ignores it |
| Refused size is sent again; exited shells are not resized at the Daemon | `a resize the Daemon refused is sent again…`; second half nothing | T4 |
| A closed Terminal stays away while stale lists still carry it (`closing` moves) | `the tab goes at once, before the Daemon has answered…`, `the Daemon cannot close the terminal…` | — |
| Edge scroll never ticks twice; a sideways wheel during a drag leaves the head alone | first `selection_routing_test.go`; second nothing | T5 |
| A terminal starts in its final size instead of being resized before any output | nothing | T7, with `LiveTerminalsDomain` |
| Input order and overflow, locks | `input_delivery_test.go`, run with `-race` | — |
| `ctrl+v` in the rename prompt: its command must still be returned | nothing | T6 |

Baseline on 14610ff: all five `tui` packages pass; statement coverage 99.3 % review, 61.9 % terminals (the rest is driven from
`tui`), 81.5 % screen, 91.0 % canvas. About 30 test lines read private fields of `ReviewPage` or call `listLoaded`: they
get the new path to the same value, no expected value changes.

## 9. Commits

Each one builds, lints and passes on its own.

| # | Commit |
|---|---|
| 1 | `test(tui)`: T1, T3–T6 against today's code (T3 and T7 with commit 3) |
| 2 | `refactor(canvas)`: `Centre`, `PopUp`; comments |
| 3 | `refactor(screen)`: `MousePaneVo.Wheel`, `WheelStep`, `encode(event)`; then `LiveTerminalsDomain` with its tests (needs `page.DaemonCmd`) |
| 4 | `refactor(screen)`: input delivery and output stream |
| 5 | `refactor(terminals)`: use `LiveTerminalsDomain` (after it, `tui-frame` can move `AgentsPage`) |
| 6 | `refactor(terminals)`: chooser and prompt answer keys and draw themselves (needs `page.PopUpAnswerVo`) |
| 7 | `refactor(terminals)`: `TabRowVo`; `SplitLayoutVo.View`; message cases |
| 8 | `refactor(review)`: DTO moves, `ReviewRowsVo`, search |
| 9 | `refactor(review)`: `CellRowDomain`; document runs and `RowViewVo` |
| 10 | `refactor(review)`: `LoadDomain`, `ReviewLayoutVo`, `ReviewTargetDomain` with the toolbar |
| 11 | `refactor(review)`: file list and picker draw themselves |
| 12 | `refactor(review)`: `OpenFileDomain`, `ChangesPaneDomain`, `ChangeReaderDomain`; message and key cases |
| 13 | renames inside the area, one commit per package; test names |
| 14 | cross-area renames of §4, together with `tui-frame` |
| 15 | `docs`: `ARCH.md` §11 of `tui`, UL-MAP code names |

## 10. Decided by the lead

| Question | Answer |
|---|---|
| A handler used by one case is written in the case | yes, at most five things per case |
| `XxxDomain` in `tui` draws itself with `View` | yes |
| Golden files stay | yes, independent of the machine (CI is Linux), one documented way to rewrite them |
| Tests that read private fields get the new path | yes, expected values untouched; read the drawn page instead where that is as easy |
| Order | `tui-frame` lands `page.DaemonCmd` and `page.PopUpAnswerVo`; we land commits 1–5; then it moves `AgentsPage` |
| Exchange between areas | a green commit others need is reported to the lead, who puts it on `refactor/conventional-code`; the others rebase on it. Nobody takes commits from another area's branch |

## 11. Where the code differs from this design

| Design | Code | Why |
|---|---|---|
| `SplitLayoutVo.View` is recursive, without sorting | it joins the panes of each row by their position, as `areaRow` did | in an area narrower than its dividers (a window of a few columns) joining half by half draws something else |
| `PlaceChooserDomain.HandleKey` returns an answer and a command | the answer only | it never has a command |
| `ReviewPage` keeps 9 private methods | 10: `readOpenFile` as well | four callers ask for the open file again with the same query and the same known document |
| `TerminalsPage` keeps 11 private methods, `mousePane` among them | 12: `tabRow` and `liveTerminal` instead of `mousePane` | the view and the mouse need the same tab row, and four places the same Terminal of a pane |
| the page asks `ChangesPaneDomain.IsSearching()` | it asks the search itself: `changes.Search().IsOpen()` | the pane would only pass the question on |
| `OpenFileDomain.Update` | `Refresh` | `Update` is the name for a Bubble Tea message |

## 12. Left for later

- One home for deadlines: `client.DaemonProxy` sets them for Changes, the page for terminals. `TestTerminalsPage_GivesUpOnADaemonThatDoesNotAnswer`
  pins the page's.
