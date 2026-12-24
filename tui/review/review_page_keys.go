package review

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
)

// rangeKeys choose which Changes are reviewed.
var rangeKeys = map[string]ChangeRangeVo{"a": ChangeRangeAll, "c": ChangeRangeCommitted, "u": ChangeRangeUncommitted}

// The hints of the Review page, as the bottom line shows them.
var (
	hintsReviewPicker = []page.KeyHintVo{{Key: "↑↓", Label: "choose"}, {Key: "enter", Label: "review"}, {Key: "esc", Label: "close"}}
	hintsReviewTyping = []page.KeyHintVo{{Key: "enter", Label: "done"}, {Key: "esc", Label: "close search"}}

	hintsReviewChanges = []page.KeyHintVo{
		{Key: "w", Label: "worktree"}, {Key: "j/k", Label: "scroll"}, {Key: "n/N", Label: "next/prev change"}, {Key: "]/[", Label: "next/prev file"}, {Key: "v", Label: "viewed"},
		{Key: "s", Label: "split/unified"}, {Key: "a/c/u", Label: "range"}, {Key: "i", Label: "whitespace"}, {Key: "/", Label: "search"}, {Key: "tab", Label: "files ⇄ changes"},
	}
	hintsReviewFiles = []page.KeyHintVo{
		{Key: "w", Label: "worktree"}, {Key: "j/k", Label: "move"}, {Key: "enter", Label: "read"}, {Key: "]/[", Label: "next/prev file"}, {Key: "v", Label: "viewed"},
		{Key: "s", Label: "split/unified"}, {Key: "a/c/u", Label: "range"}, {Key: "i", Label: "whitespace"}, {Key: "/", Label: "search"}, {Key: "tab", Label: "files ⇄ changes"},
	}
	hintsReviewNothing = []page.KeyHintVo{{Key: "w", Label: "pick a worktree"}}

	hintsReviewHelp = append(append([]page.KeyHintVo{}, hintsReviewChanges...),
		page.KeyHintVo{Key: "g/G", Label: "top/bottom"}, page.KeyHintVo{Key: "ctrl+d/u", Label: "half page"}, page.KeyHintVo{Key: "←/→", Label: "sideways"}, page.KeyHintVo{Key: "enter", Label: "expand"}, page.HintSelectText)
)

// HintPolicy ends the bottom line after the page's own hints when the global ones do not fit, and shows the picker's
// keys alone.
func (p *ReviewPage) HintPolicy() page.HintPolicyVo {
	if p.picker.IsOpen() {
		return page.HintsOnly
	}
	return page.HintsAppendIfFit
}

func (p *ReviewPage) HelpKeys() []page.KeyHintVo { return hintsReviewHelp }

// KeyHints are the keys that work in the part of the page that has the focus.
func (p *ReviewPage) KeyHints() []page.KeyHintVo {
	switch {
	case p.picker.IsOpen():
		return hintsReviewPicker
	case p.changes.Search().IsTyping():
		return hintsReviewTyping
	case p.changes.Search().IsOpen():
		split := page.KeyHintVo{Key: "s", Label: "split/unified"}
		if !p.settings.HasRoomForSplit(p.changes.Layout().Width) {
			split = page.KeyHintVo{Key: "s", Label: "split (needs 120 columns)"}
		}
		return []page.KeyHintVo{{Key: "n/N", Label: "next/prev match"}, split, {Key: "esc", Label: "close search"}}
	case !p.target.IsChosen():
		return hintsReviewNothing
	case p.focusList:
		return hintsReviewFiles
	case p.changes.File().IsWithheld():
		return append([]page.KeyHintVo{{Key: "enter", Label: "open anyway"}}, hintsReviewChanges...)
	}
	return hintsReviewChanges
}

// HandleKey drives the picker or the search line while one is open, else the part that has the focus, else the page.
func (p *ReviewPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	text := key.String()
	switch {
	case p.picker.IsOpen():
		answer := p.picker.HandleKey(key)
		if answer != page.PopUpPending {
			p.picker.Close()
		}
		if worktree, _ := p.picker.Selected(); answer == page.PopUpAccepted {
			return p.choose(worktree)
		}
		return nil
	case p.changes.Search().IsTyping():
		p.changes.HandleSearchKey(key)
		return nil
	case text == "w":
		return p.openPicker()
	case !p.target.IsChosen():
		return nil
	case p.focusList:
		switch text {
		case "j", "down":
			return p.stepFile(1)
		case "k", "up":
			return p.stepFile(-1)
		case "enter":
			p.focusList = false
			return nil
		}
	case text == "enter" && p.changes.File().IsWithheld():
		p.files.Confirm(p.changes.File().Path())
		p.changes.File().ReadAnyway()
		return p.readOpenFile()
	case p.changes.HandleKey(text):
		return nil
	}
	if chosenRange, isRangeKey := rangeKeys[text]; isRangeKey {
		p.settings.ChooseRange(chosenRange)
		return p.rereadWithSettings()
	}
	switch text {
	case "tab":
		p.focusList = !p.focusList
	case "]":
		cmd, _ := p.openNeighbour(1, jumpNone)
		return cmd
	case "[":
		cmd, _ := p.openNeighbour(-1, jumpNone)
		return cmd
	case "n":
		return p.goToChange(1)
	case "N":
		return p.goToChange(-1)
	case "v":
		path := p.changes.File().Path()
		if file, listed := p.files.Lookup(path); listed {
			return p.reader.ToggleViewed(file, p.target.ViewedQuery(path))
		}
		if p.changes.File().HasLeft() {
			return page.StatusCmd("deleted while you were reading", page.LevelWarning)
		}
	case "s":
		if !p.changes.ToggleView() {
			return page.StatusCmd(noteSplitNeedsWidth, page.LevelWarning)
		}
	case "i":
		p.settings.ToggleWhitespace()
		return p.rereadWithSettings()
	case "/":
		p.changes.OpenSearch()
	case "esc":
		p.changes.CloseSearch()
	}
	return nil
}

// goToChange moves to the next (1) or previous (-1) match of a kept search, else change; after the last change of a
// file it continues into the next file. A file that is on its way remembers the step until it arrives.
func (p *ReviewPage) goToChange(step int) tea.Cmd {
	switch {
	case p.changes.File().IsLoading():
		p.changes.File().RememberStep(step)
		return nil
	case p.changes.Search().IsOpen():
		p.changes.GoToMatch(step)
		return nil
	case p.changes.GoToChange(step):
		return nil
	}
	jump, warning := jumpFirstChange, "no later changes"
	if step < 0 {
		jump, warning = jumpLastChange, "no earlier changes"
	}
	if cmd, opened := p.openNeighbour(step, jump); opened {
		return cmd
	}
	return page.StatusCmd(warning, page.LevelWarning)
}
