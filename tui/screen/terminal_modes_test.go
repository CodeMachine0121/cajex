package screen

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestTerminalModesDomain_MouseInput(t *testing.T) {
	at := tea.Mouse{Button: tea.MouseLeft, X: 4, Y: 1}
	tests := []struct {
		name        string
		modes       []ansi.Mode
		event       tea.MouseMsg
		expectInput string
	}{
		{name: "No mouse reports asked for: nothing is sent", event: tea.MouseClickMsg(at), expectInput: ""},
		{name: "A press in SGR encoding", modes: []ansi.Mode{ansi.ModeMouseNormal, ansi.ModeMouseExtSgr}, event: tea.MouseClickMsg(at), expectInput: "\x1b[<0;5;2M"},
		{name: "A release in SGR encoding names its button", modes: []ansi.Mode{ansi.ModeMouseNormal, ansi.ModeMouseExtSgr}, event: tea.MouseReleaseMsg(at), expectInput: "\x1b[<0;5;2m"},
		{name: "A release in the classic encoding names no button", modes: []ansi.Mode{ansi.ModeMouseNormal}, event: tea.MouseReleaseMsg(at), expectInput: ansi.MouseX10(3, 4, 1)},
		{name: "X10 tracking reports presses only", modes: []ansi.Mode{ansi.ModeMouseX10}, event: tea.MouseReleaseMsg(at), expectInput: ""},
		{name: "Normal tracking does not report a drag", modes: []ansi.Mode{ansi.ModeMouseNormal, ansi.ModeMouseExtSgr}, event: tea.MouseMotionMsg(at), expectInput: ""},
		{name: "Button-event tracking reports a drag", modes: []ansi.Mode{ansi.ModeMouseButtonEvent, ansi.ModeMouseExtSgr}, event: tea.MouseMotionMsg(at), expectInput: "\x1b[<32;5;2M"},
		{name: "Any-event tracking reports a drag", modes: []ansi.Mode{ansi.ModeMouseAnyEvent, ansi.ModeMouseExtSgr}, event: tea.MouseMotionMsg(at), expectInput: "\x1b[<32;5;2M"},
		{
			name: "A modifier held on the press reaches the program", modes: []ansi.Mode{ansi.ModeMouseNormal, ansi.ModeMouseExtSgr},
			event: tea.MouseClickMsg{Button: tea.MouseLeft, X: 0, Y: 0, Mod: tea.ModCtrl}, expectInput: "\x1b[<16;1;1M",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var modes TerminalModesDomain
			for _, mode := range tt.modes {
				modes.Enable(mode)
			}

			input := modes.MouseInput(tt.event)

			assert.Equal(t, tt.expectInput, string(input))
		})
	}
}
