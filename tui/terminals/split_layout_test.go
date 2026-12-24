package terminals

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func TestSplitLayoutVo_Panes(t *testing.T) {
	area := canvas.RectVo{X: 1, Y: 3, Width: 101, Height: 40}
	tests := []struct {
		name     string
		layout   *SplitLayoutVo
		expected []PaneVo
	}{
		{
			name:     "Success: a lone Terminal fills the area with no name line",
			layout:   leafOf("sh-a"),
			expected: []PaneVo{{ShellID: "sh-a", Rect: area, Screen: area}},
		},
		{
			name:   "Success: side by side, a divider column between the halves, each under its name line",
			layout: splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")),
			expected: []PaneVo{
				{ShellID: "sh-a", Rect: canvas.RectVo{X: 1, Y: 3, Width: 50, Height: 40}, Screen: canvas.RectVo{X: 1, Y: 4, Width: 50, Height: 39}, HasNameLine: true},
				{ShellID: "sh-b", Rect: canvas.RectVo{X: 52, Y: 3, Width: 50, Height: 40}, Screen: canvas.RectVo{X: 52, Y: 4, Width: 50, Height: 39}, HasNameLine: true},
			},
		},
		{
			name:   "Success: stacked, the lower one's name line separates them",
			layout: splitOf(SplitStacked, leafOf("sh-a"), leafOf("sh-b")),
			expected: []PaneVo{
				{ShellID: "sh-a", Rect: canvas.RectVo{X: 1, Y: 3, Width: 101, Height: 20}, Screen: canvas.RectVo{X: 1, Y: 4, Width: 101, Height: 19}, HasNameLine: true},
				{ShellID: "sh-b", Rect: canvas.RectVo{X: 1, Y: 23, Width: 101, Height: 20}, Screen: canvas.RectVo{X: 1, Y: 24, Width: 101, Height: 19}, HasNameLine: true},
			},
		},
		{
			name:   "Success: nested, one on the left and two stacked on the right",
			layout: splitOf(SplitSideBySide, leafOf("sh-a"), splitOf(SplitStacked, leafOf("sh-b"), leafOf("sh-c"))),
			expected: []PaneVo{
				{ShellID: "sh-a", Rect: canvas.RectVo{X: 1, Y: 3, Width: 50, Height: 40}, Screen: canvas.RectVo{X: 1, Y: 4, Width: 50, Height: 39}, HasNameLine: true},
				{ShellID: "sh-b", Rect: canvas.RectVo{X: 52, Y: 3, Width: 50, Height: 20}, Screen: canvas.RectVo{X: 52, Y: 4, Width: 50, Height: 19}, HasNameLine: true},
				{ShellID: "sh-c", Rect: canvas.RectVo{X: 52, Y: 23, Width: 50, Height: 20}, Screen: canvas.RectVo{X: 52, Y: 24, Width: 50, Height: 19}, HasNameLine: true},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.layout.Panes(area))
		})
	}
}

func TestSplitLayoutVo_CanSplit(t *testing.T) {
	tests := []struct {
		name      string
		layout    *SplitLayoutVo
		shellID   string
		direction SplitDirectionVo
		area      canvas.RectVo
		expected  canvas.RectVo
		fits      bool
	}{
		{
			name: "Success: a Terminal 41 columns wide splits into two of 20", layout: leafOf("sh-a"), shellID: "sh-a", direction: SplitSideBySide,
			area: canvas.RectVo{X: 1, Y: 3, Width: 41, Height: 20}, expected: canvas.RectVo{X: 22, Y: 4, Width: 20, Height: 19}, fits: true,
		},
		{
			name: "Fail: a Terminal narrower than 41 columns is not split side by side", layout: leafOf("sh-a"), shellID: "sh-a", direction: SplitSideBySide,
			area: canvas.RectVo{X: 1, Y: 3, Width: 40, Height: 20},
		},
		{
			name: "Success: 12 rows stack into two Terminals of 5 rows of screen", layout: leafOf("sh-a"), shellID: "sh-a", direction: SplitStacked,
			area: canvas.RectVo{X: 1, Y: 3, Width: 40, Height: 12}, expected: canvas.RectVo{X: 1, Y: 10, Width: 40, Height: 5}, fits: true,
		},
		{
			name: "Fail: 11 rows are too few to stack", layout: leafOf("sh-a"), shellID: "sh-a", direction: SplitStacked,
			area: canvas.RectVo{X: 1, Y: 3, Width: 40, Height: 11},
		},
		{
			name: "Fail: a Terminal too narrow to stack is refused", layout: leafOf("sh-a"), shellID: "sh-a", direction: SplitStacked,
			area: canvas.RectVo{X: 1, Y: 3, Width: 19, Height: 40},
		},
		{
			name: "Success: only the Focused Terminal's half counts", layout: splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")), shellID: "sh-b",
			direction: SplitStacked, area: canvas.RectVo{X: 1, Y: 3, Width: 101, Height: 40},
			expected: canvas.RectVo{X: 52, Y: 24, Width: 50, Height: 19}, fits: true,
		},
		{
			name: "Fail: a shell not in the tab is not split", layout: leafOf("sh-a"), shellID: "sh-zzz", direction: SplitStacked,
			area: canvas.RectVo{X: 1, Y: 3, Width: 158, Height: 41},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen, fits := tt.layout.ScreenOfSplit(tt.shellID, tt.direction, tt.area)

			assert.Equal(t, tt.fits, fits)
			assert.Equal(t, tt.expected, screen)
		})
	}
}

func TestSplitLayoutVo_SplitAndKeep(t *testing.T) {
	nested := splitOf(SplitSideBySide, leafOf("sh-a"), splitOf(SplitStacked, leafOf("sh-b"), leafOf("sh-c")))
	t.Run("Success: a split nests in the half of the Terminal it splits", func(t *testing.T) {
		split, found := splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-b")).Split("sh-b", "sh-c", SplitStacked)

		assert.True(t, found)
		assert.Equal(t, *nested, split)
		assert.Equal(t, []string{"sh-a", "sh-b", "sh-c"}, split.ShellIDs())
	})
	t.Run("Fail: a shell not in the layout is not split", func(t *testing.T) {
		split, found := nested.Split("sh-zzz", "sh-d", SplitStacked)

		assert.False(t, found)
		assert.Equal(t, *nested, split)
	})
	keeps := []struct {
		name     string
		kept     []string
		expected *SplitLayoutVo
		left     bool
	}{
		{name: "Success: every Terminal kept keeps the layout", kept: []string{"sh-a", "sh-b", "sh-c"}, expected: nested, left: true},
		{name: "Success: the sibling of a dropped Terminal takes its half", kept: []string{"sh-a", "sh-c"}, expected: splitOf(SplitSideBySide, leafOf("sh-a"), leafOf("sh-c")), left: true},
		{name: "Success: the left half dropped leaves the right one", kept: []string{"sh-b", "sh-c"}, expected: splitOf(SplitStacked, leafOf("sh-b"), leafOf("sh-c")), left: true},
		{name: "Success: nothing kept leaves nothing", kept: nil, left: false},
	}
	for _, tt := range keeps {
		t.Run(tt.name, func(t *testing.T) {
			kept, left := nested.Keep(func(shellID string) bool {
				for _, candidate := range tt.kept {
					if candidate == shellID {
						return true
					}
				}
				return false
			})

			assert.Equal(t, tt.left, left)
			if tt.left {
				assert.Equal(t, *tt.expected, kept)
			}
		})
	}
}
