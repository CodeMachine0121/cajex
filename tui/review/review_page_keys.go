package review

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
)

// The hints of the Review page, as the bottom line shows them.
var (
	hintsReviewPicker = []page.KeyHintVo{{Key: "↑↓", Label: "choose"}, {Key: "enter", Label: "review"}, {Key: "esc", Label: "back"}}
	hintsReviewTyping = []page.KeyHintVo{{Key: "enter", Label: "done"}, {Key: "esc", Label: "close search"}}

	hintsReviewChanges = []page.KeyHintVo{
		{Key: "w", Label: "worktree"}, {Key: "j/k", Label: "scroll"}, {Key: "n/N", Label: "next/prev change"}, {Key: "]/[", Label: "next/prev file"}, {Key: "v", Label: "viewed"},
		{Key: "s", Label: "split/unified"}, {Key: "a/c/u", Label: "scope"}, {Key: "i", Label: "whitespace"}, {Key: "/", Label: "search"}, {Key: "tab", Label: "files ⇄ diff"},
	}
	hintsReviewFiles = []page.KeyHintVo{
		{Key: "w", Label: "worktree"}, {Key: "j/k", Label: "move"}, {Key: "enter", Label: "read"}, {Key: "]/[", Label: "next/prev file"}, {Key: "v", Label: "viewed"},
		{Key: "s", Label: "split/unified"}, {Key: "a/c/u", Label: "scope"}, {Key: "i", Label: "whitespace"}, {Key: "/", Label: "search"}, {Key: "tab", Label: "files ⇄ diff"},
	}
	hintsReviewNothing = []page.KeyHintVo{{Key: "w", Label: "pick a worktree"}}

	hintsReviewHelp = append(append([]page.KeyHintVo{}, hintsReviewChanges...),
		page.KeyHintVo{Key: "g/G", Label: "top/bottom"}, page.KeyHintVo{Key: "ctrl+d/u", Label: "half page"}, page.KeyHintVo{Key: "←/→", Label: "sideways"}, page.KeyHintVo{Key: "enter", Label: "expand"}, page.HintSelectText)
)

// HintPolicy ends the bottom line after the page's own hints when the global ones do not fit, and shows the picker's
// keys alone.
func (p *ReviewPage) HintPolicy() page.HintPolicyVo {
	if p.pickerOpen {
		return page.HintsOnly
	}
	return page.HintsAppendIfFit
}

func (p *ReviewPage) HelpKeys() []page.KeyHintVo { return hintsReviewHelp }

// KeyHints are the keys that work in the part of the page that has the focus.
func (p *ReviewPage) KeyHints() []page.KeyHintVo {
	switch {
	case p.pickerOpen:
		return hintsReviewPicker
	case p.searchTyping:
		return hintsReviewTyping
	case p.searchOpen:
		split := page.KeyHintVo{Key: "s", Label: "split/unified"}
		if !p.settings.HasRoomForSplit(p.width) {
			split = page.KeyHintVo{Key: "s", Label: "split (needs 120 cols)"}
		}
		return []page.KeyHintVo{{Key: "n/N", Label: "next match"}, split, {Key: "esc", Label: "close search"}}
	case !p.target.IsChosen():
		return hintsReviewNothing
	case p.focusList:
		return hintsReviewFiles
	case p.fileState == fileStateWithheld:
		return append([]page.KeyHintVo{{Key: "enter", Label: "open anyway"}}, hintsReviewChanges...)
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
	case !p.target.IsChosen():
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
	rows, height := p.rows(), p.layout().RowsHeight()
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
	p.cursor.Fit(p.rows(), p.layout().RowsHeight())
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
		p.cursor.Fit(p.rows(), p.layout().RowsHeight())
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
		return page.StatusCmd("split needs 120 columns", page.LevelWarning)
	}
	if hadDocument {
		p.cursor.Restore(p.rows(), anchor, p.layout().RowsHeight())
		p.search.Refresh(p.rows())
	}
	return nil
}

// toggleViewed ticks the open file off, or takes the tick back.
func (p *ReviewPage) toggleViewed() tea.Cmd {
	file, listed := p.files.Lookup(p.openPath)
	if !listed {
		if p.deletedNote {
			return page.StatusCmd("deleted while you were reading", page.LevelWarning)
		}
		return nil
	}
	query, changes := p.target.ViewedQuery(file.Path), p.changes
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
	rows, height := p.rows(), p.layout().RowsHeight()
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
		p.showCurrentMatch()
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
		return page.StatusCmd("no more changes", page.LevelWarning)
	}
	return page.StatusCmd("no earlier changes", page.LevelWarning)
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
		p.showCurrentMatch()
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

// showCurrentMatch moves the Current Line to the current match, opening first the fold that hides it. Without a document
// (another file is on its way, or the Changes are gone) the matches are still the previous file's: nothing moves.
func (p *ReviewPage) showCurrentMatch() {
	match, found := p.search.Current()
	if !found || p.document == nil {
		return
	}
	if match.InFold {
		p.document.Expand(p.rows()[match.Row].Fold)
		p.search.Refresh(p.rows())
		match, _ = p.search.Current()
	}
	p.cursor.Goto(p.rows(), match.Row, p.layout().RowsHeight())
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
	p.cursor.Fit(p.rows(), p.layout().RowsHeight())
}
