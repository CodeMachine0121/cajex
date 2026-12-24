package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

func TestConfirmDomain(t *testing.T) {
	tests := []struct {
		key      string
		expected page.PopUpAnswerVo
		ran      bool
	}{
		{key: "y", expected: page.PopUpAccepted, ran: true},
		{key: "enter", expected: page.PopUpAccepted, ran: true},
		{key: "n", expected: page.PopUpDismissed},
		{key: "esc", expected: page.PopUpDismissed},
		{key: "x", expected: page.PopUpPending},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			ran := false
			confirm := NewConfirmDomain("Close board", "Close board search? 1 live agent will be stopped.", func() tea.Cmd {
				ran = true
				return nil
			})

			answer, _ := confirm.HandleKey(tuitest.Key(tt.key))

			assert.Equal(t, tt.expected, answer)
			assert.Equal(t, tt.ran, ran)
			drawn := ansi.Strip(strings.Join(confirm.View(80, 22), "\n"))
			assert.Contains(t, drawn, "Close board")
			assert.Contains(t, drawn, "Close board search? 1 live agent will be stopped.")
		})
	}
}
