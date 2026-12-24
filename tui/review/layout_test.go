package review

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func TestReviewLayoutVo(t *testing.T) {
	tests := []struct {
		name                string
		layout              ReviewLayoutVo
		expectedRoom        bool
		expectedPanesHeight int
		expectedChanges     canvas.RectVo
	}{
		{"A usual window", ReviewLayoutVo{Width: 160, Height: 44}, true, 43, canvas.RectVo{X: 41, Y: 3, Width: 118, Height: 40}},
		{"The search line takes a row from the panes", ReviewLayoutVo{Width: 160, Height: 44, HasSearchLine: true}, true, 42, canvas.RectVo{X: 41, Y: 3, Width: 118, Height: 39}},
		{"The smallest window with panes keeps one row", ReviewLayoutVo{Width: 40, Height: 5, HasSearchLine: true}, true, 3, canvas.RectVo{X: 27, Y: 3, Width: 12, Height: 1}},
		{"One column less shows the toolbar only", ReviewLayoutVo{Width: 39, Height: 44}, false, 43, canvas.RectVo{X: 27, Y: 3, Width: 11, Height: 40}},
		{"One row less shows the toolbar only", ReviewLayoutVo{Width: 160, Height: 4}, false, 3, canvas.RectVo{X: 41, Y: 3, Width: 118, Height: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedRoom, tt.layout.HasRoomForPanes())
			assert.Equal(t, tt.expectedPanesHeight, tt.layout.PanesHeight())
			assert.Equal(t, tt.expectedChanges, tt.layout.ChangesArea())
		})
	}
}

func TestLoadDomain(t *testing.T) {
	load := LoadDomain{}
	first := load.Begin()
	second := load.Begin()

	assert.False(t, load.End(first), "an answer to an earlier question does not count")
	assert.True(t, load.IsRunning())
	assert.True(t, load.End(second))
	assert.False(t, load.IsRunning())

	third := load.Begin()
	load.Cancel()
	assert.False(t, load.IsRunning())
	assert.False(t, load.End(third), "nor does the answer to a question that was given up")
}
