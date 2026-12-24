package screen

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestMouseSelectionDomain_WheelDuringADrag(t *testing.T) {
	tests := []struct {
		name              string
		button            tea.MouseButton
		expectedLinesBack int
	}{
		{"Success: the wheel up scrolls back", tea.MouseWheelUp, 3},
		{"Edge: a sideways wheel to the left scrolls nothing", tea.MouseWheelLeft, 0},
		{"Edge: a sideways wheel to the right scrolls nothing", tea.MouseWheelRight, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := screenShowing(t, numberedOutput(10))
			mouse := MouseSelectionDomain{}
			mouse.Press(MousePaneVo{ID: "sh-1", Text: screen, Area: wholeScreen, Screen: screen}, tea.MouseClickMsg{Button: tea.MouseLeft, X: 0, Y: 2})
			mouse.Drag(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 5, Y: 2})
			before := mouse.Highlight("sh-1", screen.Lines(false))

			taken := mouse.ScrollSelection(tea.MouseWheelMsg{Button: tt.button, X: 5, Y: 2})

			assert.True(t, taken, "while a selection is dragged the wheel is its own")
			assert.Equal(t, tt.expectedLinesBack, screen.ScrolledBack())
			if tt.expectedLinesBack == 0 {
				assert.Equal(t, before, mouse.Highlight("sh-1", screen.Lines(false)), "the selection keeps its end")
			}
		})
	}
}
