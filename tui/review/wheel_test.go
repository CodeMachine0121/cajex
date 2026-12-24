package review

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
)

func addedFile(path string, n int) (FileChangeDto, []DiffLineDto) {
	lines := make([]DiffLineDto, 0, n)
	for number := 1; number <= n; number++ {
		lines = append(lines, DiffLineDto{Kind: LineAdded, NewNumber: number, Text: fmt.Sprintf("text %d", number)})
	}
	file := ChangedFileDto{Path: path, Kind: ChangeKindAdded, AddedLines: n}
	return FileChangeDto{File: file, Sections: []ChangedSectionDto{{Lines: lines}}}, lines
}

func TestReviewPage_Wheel(t *testing.T) {
	openTwoFiles := func(t *testing.T) *reviewRig {
		rig := newReviewRig(t, authWorktree)
		first, firstLines := addedFile("a.go", 100)
		second, secondLines := addedFile("b.go", 5)
		rig.lists["wt-auth"] = ChangeListDto{Files: []ChangedFileDto{first.File, second.File}, FileCount: 2}
		rig.files["a.go"] = fileFixture{change: first, newVersion: firstLines}
		rig.files["b.go"] = fileFixture{change: second, newVersion: secondLines}
		rig.answer()
		rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
		return rig
	}
	changesColumn := func(rig *reviewRig) int { return ReviewLayoutVo{Width: rigWidth}.FileListWidth() + 10 }

	t.Run("Success: the wheel over the changes scrolls the document three lines a turn", func(t *testing.T) {
		rig := openTwoFiles(t)
		require.Contains(t, rig.screen(), " 1 + text 1")

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: changesColumn(rig), Y: 5}))

		assert.NotContains(t, rig.screen(), " 1 + text 1")
		assert.Less(t, rig.rowOf(" 4 + text 4"), rig.rowOf(" 5 + text 5"))
		assert.Contains(t, rig.cursorLine(), "text 4", "the Current Line comes along to stay on screen")

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: changesColumn(rig), Y: 5}))

		assert.Contains(t, rig.screen(), " 1 + text 1")
	})
	t.Run("Success: the wheel over the file list moves to the next file and opens it, as j does", func(t *testing.T) {
		rig := openTwoFiles(t)

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 2, Y: 3}))

		assert.Contains(t, rig.screen(), "A b.go")
		assert.NotContains(t, rig.screen(), "text 100")

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 2, Y: 3}))

		assert.Contains(t, rig.screen(), " 1 + text 1")
	})
	t.Run("Edge: the wheel over the toolbar or a sideways wheel does nothing", func(t *testing.T) {
		rig := openTwoFiles(t)

		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: changesColumn(rig), Y: 0}))
		rig.settle(rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelRight, X: changesColumn(rig), Y: 5}))

		assert.Contains(t, rig.screen(), " 1 + text 1")
	})
}
