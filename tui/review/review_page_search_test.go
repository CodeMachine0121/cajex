package review

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// searchIntoAFold keeps a search open on util/a.go, whose current match lies in a line its fold hides; util/b.go, the
// next file, cannot be read.
func searchIntoAFold(t *testing.T) *reviewRig {
	t.Helper()
	rig := newReviewRig(t, authWorktree)
	rig.reviewSample()
	folded, all := gapFile(5, 0, 30)
	folded.File.Path = "util/a.go"
	rig.files["util/a.go"] = fileFixture{change: folded, newVersion: all}
	rig.files["util/b.go"] = fileFixture{err: errors.New("file is not readable")}
	rig.answer()
	rig.settle(rig.page.Show(page.TargetVo{WorktreeID: "wt-auth"}))
	rig.press("/")
	rig.typeText("line 10")
	rig.press("enter", "]")
	require.Contains(t, rig.screen(), "unchanged lines · enter to expand")
	require.Contains(t, rig.lines()[rigHeight-1], "match 1 of 1")
	return rig
}

func TestReviewPage_SearchWithoutADocument(t *testing.T) {
	for _, step := range []string{"n", "N"} {
		t.Run(step+" in a file that could not be read finds no matches", func(t *testing.T) {
			rig := searchIntoAFold(t)
			rig.press("]")
			require.Contains(t, rig.screen(), "file is not readable")

			assert.NotPanics(t, func() { rig.press(step) })

			assert.Contains(t, rig.lines()[rigHeight-1], "no matches")
			assert.Contains(t, rig.screen(), "file is not readable")
		})
		t.Run(step+" in a range without Changes moves nowhere", func(t *testing.T) {
			rig := searchIntoAFold(t)
			rig.press("c")
			require.Contains(t, rig.screen(), "No changes")

			assert.NotPanics(t, func() { rig.press(step) })

			assert.Contains(t, rig.screen(), "No changes")
		})
	}
	t.Run("a range without Changes has no matches, and they come back with a range that has some", func(t *testing.T) {
		rig := searchIntoAFold(t)

		rig.press("c")

		require.Contains(t, rig.screen(), "No changes")
		assert.Contains(t, rig.lines()[rigHeight-1], "no matches")

		rig.press("a", "]")

		require.Contains(t, rig.screen(), "unchanged lines · enter to expand")
		assert.Contains(t, rig.lines()[rigHeight-1], "match 1 of 1")
		rig.press("n")
		assert.Contains(t, rig.screen(), "line 10")
	})
	t.Run("enter in the search line while the wheel opens another file waits for its lines", func(t *testing.T) {
		rig := newReviewRig(t, authWorktree)
		rig.open()
		rig.press("/")
		rig.typeText("line 7")
		load := rig.page.HandleWheel(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: 5})
		require.Contains(t, rig.screen(), "loading…")

		assert.NotPanics(t, func() { rig.page.HandleKey(tuitest.Key("enter")) })
		rig.settle(load)

		assert.NotContains(t, rig.screen(), "loading…")
		assert.Contains(t, rig.lines()[rigHeight-1], "/line 7")
	})
}
