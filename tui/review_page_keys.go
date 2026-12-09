package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// The hints of the Review page, as the bottom line shows them.
var (
	hintsReviewPicker = []KeyHintVo{{"↑↓", "choose"}, {"enter", "review"}, {"esc", "back"}}
	hintsReviewTyping = []KeyHintVo{{"enter", "done"}, {"esc", "close search"}}

	hintsReviewChanges = []KeyHintVo{
		{"w", "worktree"}, {"j/k", "scroll"}, {"n/N", "next/prev change"}, {"]/[", "next/prev file"}, {"v", "viewed"},
		{"s", "split/unified"}, {"a/c/u", "scope"}, {"i", "whitespace"}, {"/", "search"}, {"tab", "files ⇄ diff"},
	}
	hintsReviewFiles = []KeyHintVo{
		{"w", "worktree"}, {"j/k", "move"}, {"enter", "read"}, {"]/[", "next/prev file"}, {"v", "viewed"},
		{"s", "split/unified"}, {"a/c/u", "scope"}, {"i", "whitespace"}, {"/", "search"}, {"tab", "files ⇄ diff"},
	}
	hintsReviewNothing = []KeyHintVo{{"w", "pick a worktree"}}

	hintsReviewHelp = append(append([]KeyHintVo{}, hintsReviewChanges...),
		KeyHintVo{"g/G", "top/bottom"}, KeyHintVo{"ctrl+d/u", "half page"}, KeyHintVo{"←/→", "sideways"}, KeyHintVo{"enter", "expand"}, hintsSelectText)
)

// HintPolicy ends the bottom line after the page's own hints when the global ones do not fit, and shows the picker's
// keys alone.
func (p *ReviewPage) HintPolicy() HintPolicyVo {
	if p.pickerOpen {
		return HintsOnly
	}
	return HintsAppendIfFit
}

func (p *ReviewPage) HelpKeys() []KeyHintVo { return hintsReviewHelp }

// KeyHints are the keys that work in the part of the page that has the focus.
func (p *ReviewPage) KeyHints() []KeyHintVo {
	switch {
	case p.pickerOpen:
		return hintsReviewPicker
	case p.searchTyping:
		return hintsReviewTyping
	case p.searchOpen:
		split := KeyHintVo{"s", "split/unified"}
		if !p.settings.IsSplit(p.width) && p.width < splitMinimumWidth {
			split = KeyHintVo{"s", "split (needs 120 cols)"}
		}
		return []KeyHintVo{{"n/N", "next match"}, split, {"esc", "close search"}}
	case !p.chosen:
		return hintsReviewNothing
	case p.focusList:
		return hintsReviewFiles
	case p.fileState == fileStateWithheld:
		return append([]KeyHintVo{{"enter", "open anyway"}}, hintsReviewChanges...)
	}
	return hintsReviewChanges
}

func (p *ReviewPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	text := key.String()
	switch {
	case p.pickerOpen:
		return p.pickerKey(text)
	case p.searchTyping:
		return p.searchKey(key)
	case !p.chosen:
		if text == "w" {
			return p.openPicker()
		}
		return nil
	}
	if p.focusList {
		switch text {
		case "j", "down":
			return p.openAfter(p.files.Next())
		case "k", "up":
			return p.openAfter(p.files.Prev())
		case "enter":
			p.focusList = false
			return nil
		}
	} else if cmd, handled := p.changesKey(text); handled {
		return cmd
	}
	return p.commonKey(text)
}

// HandleWheel scrolls what is under the pointer: the picker's list, the file list (one file per turn, opening it as j/k
// do), or the changes area (the view scrolls and the Current Line stays on screen).
func (p *ReviewPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	delta := 0
	switch wheel.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	default:
		return nil
	}
	panesHeight := p.height - 1
	if p.searchOpen && panesHeight > 3 {
		panesHeight--
	}
	switch {
	case p.pickerOpen:
		p.picker.Move(delta)
		return nil
	case !p.chosen || p.width < minimumPanesWidth || p.height < minimumPanesHeight || wheel.Y < 1 || wheel.Y > panesHeight:
		return nil
	case wheel.X < p.settings.FileListWidth(p.width):
		if delta > 0 {
			return p.openAfter(p.files.Next())
		}
		return p.openAfter(p.files.Prev())
	}
	p.cursor.Scroll(p.rows(), delta*wheelScrollLines, p.viewHeight())
	return nil
}

// HandleMousePress starts selecting text in the changes area; elsewhere the press does nothing.
func (p *ReviewPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	area, shown := p.changesArea()
	if !shown || !area.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(MousePaneVo{ID: reviewChangesPane, Text: p, Area: area}, press)
}

// HandleMouseMotion follows a drag that started in the changes area.
func (p *ReviewPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *ReviewPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}

// openAfter opens the selected file when the selection moved.
func (p *ReviewPage) openAfter(moved bool) tea.Cmd {
	if !moved {
		return nil
	}
	return p.openSelected(jumpNone)
}

// pickerKey handles the keys of the picker.
func (p *ReviewPage) pickerKey(text string) tea.Cmd {
	switch text {
	case "up", "k":
		p.picker.Move(-1)
	case "down", "j":
		p.picker.Move(1)
	case "esc":
		p.pickerOpen = false
	case "enter":
		if worktree, selected := p.picker.Selected(); selected {
			return p.choose(worktree)
		}
		p.pickerOpen = false
	}
	return nil
}

// changesKey handles the keys of the changes area.
func (p *ReviewPage) changesKey(text string) (tea.Cmd, bool) {
	rows, height := p.rows(), p.viewHeight()
	switch text {
	case "j", "down":
		p.cursor.Move(rows, 1, height)
	case "k", "up":
		p.cursor.Move(rows, -1, height)
	case "ctrl+d":
		p.cursor.Page(rows, 1, height)
	case "ctrl+u":
		p.cursor.Page(rows, -1, height)
	case "g":
		p.cursor.Goto(rows, 0, height)
	case "G":
		p.cursor.Goto(rows, len(rows)-1, height)
	case "left":
		p.cursor.Sideways(-sidewaysStep)
	case "right":
		p.cursor.Sideways(sidewaysStep)
	case "enter":
		return p.enter(rows), true
	default:
		return nil, false
	}
	return nil, true
}

// enter expands the fold under the Current Line, or opens a large file anyway.
func (p *ReviewPage) enter(rows []ReviewRowVo) tea.Cmd {
	if p.fileState == fileStateWithheld {
		p.files.Confirm(p.openPath)
		p.fileState = fileStateLoading
		return p.loadFile(p.openPath)
	}
	if p.document == nil || p.cursor.Index() >= len(rows) || rows[p.cursor.Index()].Kind != RowFold {
		return nil
	}
	p.document.Expand(rows[p.cursor.Index()].Fold)
	p.cursor.Fit(p.rows(), p.viewHeight())
	p.search.Refresh(p.rows())
	return nil
}

// commonKey handles the keys that work with either part focused.
func (p *ReviewPage) commonKey(text string) tea.Cmd {
	switch text {
	case "tab":
		p.focusList = !p.focusList
	case "w":
		return p.openPicker()
	case "]":
		cmd, _ := p.openNeighbour(1, jumpNone)
		return cmd
	case "[":
		cmd, _ := p.openNeighbour(-1, jumpNone)
		return cmd
	case "n":
		return p.nextChange(1)
	case "N":
		return p.nextChange(-1)
	case "v":
		return p.toggleViewed()
	case "s":
		return p.toggleView()
	case "a":
		return p.chooseRange(ChangeRangeAll)
	case "c":
		return p.chooseRange(ChangeRangeCommitted)
	case "u":
		return p.chooseRange(ChangeRangeUncommitted)
	case "i":
		p.settings.ToggleWhitespace()
		return p.settingsReload()
	case "/":
		p.searchOpen, p.searchTyping = true, true
		p.search.Set("", p.rows())
		p.cursor.Fit(p.rows(), p.viewHeight())
	case "esc":
		p.closeSearch()
	}
	return nil
}

func (p *ReviewPage) chooseRange(rangeChosen ChangeRangeVo) tea.Cmd {
	p.settings.SetRange(rangeChosen)
	return p.settingsReload()
}

// settingsReload reads everything again after the Range or the whitespace setting changed.
func (p *ReviewPage) settingsReload() tea.Cmd {
	p.settingsChanged = true
	return p.loadList()
}

// toggleView switches between split and unified, keeping the reader's line; a window below 120 columns refuses.
func (p *ReviewPage) toggleView() tea.Cmd {
	anchor, hadDocument := p.anchor()
	if !p.settings.ToggleView(p.width) {
		return statusCmd("split needs 120 columns", levelWarning)
	}
	if hadDocument {
		p.cursor.Restore(p.rows(), anchor, p.viewHeight())
		p.search.Refresh(p.rows())
	}
	return nil
}

// toggleViewed ticks the open file off, or takes the tick back.
func (p *ReviewPage) toggleViewed() tea.Cmd {
	file, listed := p.files.Lookup(p.openPath)
	if !listed {
		if p.deletedNote {
			return statusCmd("deleted while you were reading", levelWarning)
		}
		return nil
	}
	query, changes := ViewedQueryDto{ProjectID: p.projectID, WorktreeID: p.worktree.WorktreeID, Path: file.Path}, p.changes
	return func() tea.Msg {
		if file.Viewed {
			return reviewViewedMsg{err: changes.UnmarkViewed(context.Background(), query)}
		}
		return reviewViewedMsg{err: changes.MarkViewed(context.Background(), query)}
	}
}

// nextChange moves to the next (delta 1) or previous (delta -1) match of a kept search, else change; after the last
// change of a file it continues into the next file.
func (p *ReviewPage) nextChange(delta int) tea.Cmd {
	rows, height := p.rows(), p.viewHeight()
	if p.fileState == fileStateLoading {
		// The file being opened has no rows yet: remember what the Developer asked for and act when it arrives.
		switch {
		case delta > 0 && p.pendingJump == jumpNone:
			p.pendingJump = jumpFirstChange
		case delta > 0 && p.pendingJump == jumpFirstChange:
			p.pendingNext++
		case delta < 0 && p.pendingJump == jumpNone:
			p.pendingJump = jumpLastChange
		}
		return nil
	}
	if p.searchOpen {
		if delta > 0 {
			p.search.Next()
		} else {
			p.search.Prev()
		}
		if match, found := p.search.Current(); found {
			p.cursor.Goto(rows, match.Row, height)
		}
		return nil
	}
	if delta > 0 && p.cursor.NextChange(rows, height) || delta < 0 && p.cursor.PrevChange(rows, height) {
		return nil
	}
	if delta > 0 {
		if cmd, opened := p.openNeighbour(1, jumpFirstChange); opened {
			return cmd
		}
	}
	if delta < 0 {
		if cmd, opened := p.openNeighbour(-1, jumpLastChange); opened {
			return cmd
		}
	}
	if delta > 0 {
		return statusCmd("no more changes", levelWarning)
	}
	return statusCmd("no earlier changes", levelWarning)
}

// searchKey types into the search line.
func (p *ReviewPage) searchKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "esc":
		p.closeSearch()
	case "enter":
		p.searchTyping = false
		if p.search.Query() == "" {
			p.closeSearch()
			return nil
		}
		if match, found := p.search.Current(); found {
			p.cursor.Goto(p.rows(), match.Row, p.viewHeight())
		}
	case "backspace":
		if query := []rune(p.search.Query()); len(query) > 0 {
			p.typeSearch(string(query[:len(query)-1]))
		}
	default:
		if key.Text != "" {
			p.typeSearch(p.search.Query() + key.Text)
		}
	}
	return nil
}

func (p *ReviewPage) typeSearch(query string) {
	p.search.Set(strings.ReplaceAll(query, "\n", " "), p.rows())
}

func (p *ReviewPage) closeSearch() {
	if !p.searchOpen {
		return
	}
	p.searchOpen, p.searchTyping = false, false
	p.search.Clear()
	p.cursor.Fit(p.rows(), p.viewHeight())
}
