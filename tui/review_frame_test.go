package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/review"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

var alphaWorktree = window.WorktreeDto{WorktreeID: "wt-1", OwnerName: "auth-worker", Branch: "cajex/auth-worker", BaseBranch: "main", CheckoutPath: "/alpha/.worktrees/wt-1"}

// loginChange is one changed file: line 15 of login.go rewritten, with two unchanged lines around it.
func loginChange() (review.FileChangeDto, []review.DiffLineDto) {
	file := review.ChangedFileDto{Path: "internal/auth/login.go", Kind: review.ChangeKindModified, AddedLines: 4, RemovedLines: 3}
	lines := []review.DiffLineDto{
		{Kind: review.LineUnchanged, OldNumber: 14, NewNumber: 14, Text: "\tif err != nil {"},
		{Kind: review.LineRemoved, OldNumber: 15, Text: "\t\treturn errors.New(\"login failed\")"},
		{Kind: review.LineAdded, NewNumber: 15, Text: "\t\treturn ErrUnknownEmail"},
		{Kind: review.LineUnchanged, OldNumber: 16, NewNumber: 16, Text: "\t}"},
	}
	newVersion := make([]review.DiffLineDto, 0, 16)
	for number := 1; number <= 13; number++ {
		newVersion = append(newVersion, review.DiffLineDto{Kind: review.LineUnchanged, OldNumber: number, NewNumber: number, Text: "line"})
	}
	newVersion = append(newVersion, lines[0], lines[2], lines[3])
	return review.FileChangeDto{File: file, Sections: []review.ChangedSectionDto{{Lines: lines}}}, newVersion
}

func reviewHarness(t *testing.T) harness {
	t.Helper()
	h := newHarness(t)
	login, newVersion := loginChange()
	unsetCalls(&h.changes.Mock, anyCall)
	h.changes.On("ListChanges", mock.Anything, mock.Anything).Return(review.ChangeListDto{Files: []review.ChangedFileDto{login.File}, FileCount: 1, AddedLines: 4, RemovedLines: 3}, nil).Maybe()
	h.changes.On("GetFileChange", mock.Anything, mock.Anything).Return(login, nil).Maybe()
	h.changes.On("GetNewVersion", mock.Anything, mock.Anything).Return(newVersion, nil).Maybe()
	snapshot := alphaWith(liveAgent("r", "", 1))
	snapshot.Worktrees = []window.WorktreeDto{alphaWorktree}
	h.show(snapshot)
	return h
}

func TestReviewPage_InTheFrame(t *testing.T) {
	t.Run("alt+3 shows the picker and the bottom line lists its keys alone", func(t *testing.T) {
		h := reviewHarness(t)

		h.press("alt+3")

		assert.Contains(t, h.screen(), "Pick a worktree to review")
		assert.Equal(t, " ↑↓ choose · enter review · esc close", h.bottomLine())
		assert.Contains(t, h.raw(), lipglossOnAmber(" 3 Review "))
	})
	t.Run("At 160 columns the page's own hints fill the bottom line and the global ones are left out", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter")

		assert.Equal(t, " w worktree · j/k scroll · n/N next/prev change · ]/[ next/prev file · v viewed · s split/unified · a/c/u range · i whitespace · / search · tab files ⇄ changes", h.bottomLine())
	})
	t.Run("When everything fits the global hints follow", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter", "/")
		h.typeText("x")
		h.press("enter")

		assert.Equal(t, " n/N next/prev match · s split/unified · esc close search · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("A line that is too long is cut after the page's hints, not in the middle of the global ones", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter")
		h.resize(120, 30)

		line := h.bottomLine()

		assert.NotContains(t, line, "ctrl+p")
		assert.NotContains(t, line, "ctrl+k")
	})
	t.Run("A bottom line that does not fit loses whole hints from its end and never ends with an ellipsis", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter")

		for _, width := range []int{112, 100, 60, 30} {
			h.resize(width, 30)
			line := h.bottomLine()
			assert.NotContains(t, line, "…", "%d columns", width)
			hints := " w worktree · j/k scroll · n/N next/prev change"
			cutShort := strings.HasPrefix(hints, line)
			assert.True(t, cutShort || strings.HasPrefix(line, " w worktree"), line)
			assert.LessOrEqual(t, ansi.StringWidth(line), width)
		}
		h.resize(112, 30)
		assert.Equal(t, " w worktree · j/k scroll · n/N next/prev change · ]/[ next/prev file · v viewed · s split/unified · a/c/u range", h.bottomLine())
	})
	t.Run("While the search line is typed keys are letters, q does not quit and the bottom line shows its hints", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter", "/")

		_, cmd := h.model.Update(tuitest.Key("q"))
		for _, msg := range tuitest.MessagesOf(cmd) {
			assert.NotEqual(t, tea.Quit(), msg)
		}
		h.typeText("?")

		assert.Contains(t, h.screen(), "/q?▏")
		assert.Equal(t, " enter done · esc close search", h.bottomLine())
		assert.NotContains(t, h.screen(), "Keys")
	})
	t.Run("alt+1 leaves the page while the search is typed and ctrl+c still quits", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter", "/")

		_, cmd := h.model.Update(tuitest.Key("ctrl+c"))
		quit := false
		for _, msg := range tuitest.MessagesOf(cmd) {
			if msg == tea.Quit() {
				quit = true
			}
		}
		h.press("alt+1")

		assert.True(t, quit)
		assert.Contains(t, h.raw(), lipglossOnAmber(" 1 Agents "))
	})
	t.Run("A paste goes into the search line", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter", "/")

		_, cmd := h.model.Update(tea.PasteMsg{Content: "pasted"})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "/pasted▏")
	})
	t.Run("The review keeps its place while another page is shown", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter", "j", "alt+1", "alt+3")

		assert.Contains(t, h.screen(), "M internal/auth/login.go")
	})
	t.Run("ctrl+k review actions refuse on the Review page like everywhere but the Agents page", func(t *testing.T) {
		h := reviewHarness(t)
		h.press("alt+3", "enter")

		h.press("ctrl+k")
		h.typeText("review")
		press(h.model, tuitest.Key("enter"))

		assert.Contains(t, h.bottomLine(), "open the Agents page first")
	})
}
