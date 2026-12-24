package review

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// changesCell is the page cell where text first shows in the Review page, moved right by offset columns.
func (r *reviewRig) changesCell(text string, offset int) canvas.CursorPositionVo {
	r.t.Helper()
	for row, line := range r.lines() {
		if at := strings.Index(line, text); at >= 0 {
			return tuitest.Cell(ansi.StringWidth(line[:at])+offset, row)
		}
	}
	require.Fail(r.t, "not on screen: "+text, r.screen())
	return canvas.CursorPositionVo{}
}

func TestReviewPage_MouseSelection(t *testing.T) {
	open := func(t *testing.T) *reviewRig {
		rig := newReviewRig(t, authWorktree)
		change, lines := addedFile("a.go", 100)
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{change.File}, FileCount: 1}
		rig.files["a.go"] = fileFixture{change: change, newVersion: lines}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		return rig
	}
	release := func(rig *reviewRig, at canvas.CursorPositionVo) string {
		copied, _ := tuitest.ClipboardOf(tuitest.MessagesOf(rig.page.HandleMouseRelease(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: at.Column, Y: at.Row})))
		return copied
	}

	t.Run("Success: a drag over the changes copies the rows as drawn, without the Current Line's bar", func(t *testing.T) {
		rig := open(t)
		first := rig.changesCell("+ text 1 ", 0)
		left := tuitest.Cell(ReviewLayoutVo{Width: rigWidth}.FileListWidth()+1, first.Row)
		end := rig.changesCell("+ text 2 ", len("+ text 2")-1)
		require.Contains(t, rig.cursorLine(), "text 1")

		rig.page.HandleMousePress(tea.MouseClickMsg{Button: tea.MouseLeft, X: left.Column, Y: left.Row})
		rig.page.HandleMouseMotion(tea.MouseMotionMsg{Button: tea.MouseLeft, X: end.Column, Y: end.Row})
		for _, row := range strings.Split(rig.page.View(rigWidth, rigHeight), "\n") {
			if plain := ansi.Strip(row); strings.Contains(plain, "+ text 1 ") || strings.Contains(plain, "+ text 2 ") {
				assert.Contains(t, row, "\x1b[7m", "the selected rows are drawn reversed")
			}
		}
		copied := release(rig, end)

		lines := strings.Split(copied, "\n")
		require.Len(t, lines, 2, copied)
		assert.True(t, strings.HasSuffix(lines[0], "+ text 1"), copied)
		assert.True(t, strings.HasSuffix(lines[1], "+ text 2"), copied)
		assert.NotContains(t, copied, "▌")
	})
	t.Run("Success: the wheel during a drag scrolls the changes and the selection grows with them", func(t *testing.T) {
		rig := open(t)
		start := rig.changesCell("text 1 ", 0)
		rig.page.HandleMousePress(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		rig.page.HandleMouseMotion(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: start.Row})

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: start.Column + 3, Y: start.Row}))
		copied := release(rig, tuitest.Cell(start.Column+3, start.Row))

		lines := strings.Split(copied, "\n")
		require.Len(t, lines, 4, copied)
		assert.Equal(t, "text 1", lines[0])
		assert.True(t, strings.HasSuffix(lines[3], "+ text"), copied)
		assert.NotContains(t, rig.screen(), "+ text 1 ", "the changes scrolled")
	})
	t.Run("Edge: a press over the file list or the toolbar selects nothing and keyboard reading goes on", func(t *testing.T) {
		rig := open(t)

		rig.page.HandleMousePress(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 3})
		rig.page.HandleMouseMotion(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 60, Y: 6})
		fromList := release(rig, tuitest.Cell(60, 6))
		rig.page.HandleMousePress(tea.MouseClickMsg{Button: tea.MouseLeft, X: 60, Y: 0})
		fromToolbar := release(rig, tuitest.Cell(64, 0))
		rig.settle(rig.page.HandleKey(tuitest.Key("j")))

		assert.Empty(t, fromList)
		assert.Empty(t, fromToolbar)
		assert.Contains(t, rig.cursorLine(), "text 2")
	})
}
