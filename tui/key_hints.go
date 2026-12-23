package tui

import (
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// The hints of every place, in the order the bottom line shows them.
var (
	hintsProjectSwitcher = []page.KeyHintVo{{Key: "enter", Label: "choose"}, {Key: "ctrl+r", Label: "resume"}, {Key: "ctrl+d", Label: "delete"}, {Key: "esc", Label: "close"}}
	hintsResumeConfirm   = []page.KeyHintVo{{Key: "enter", Label: "resume"}, {Key: "esc", Label: "not now"}}
	hintsPalette         = []page.KeyHintVo{{Key: "enter", Label: "run"}, {Key: "esc", Label: "close"}}
	hintsForm            = []page.KeyHintVo{{Key: "tab", Label: "next field"}, {Key: "enter", Label: "submit"}, {Key: "esc", Label: "cancel"}}
	hintsConfirm         = []page.KeyHintVo{{Key: "y/enter", Label: "confirm"}, {Key: "n/esc", Label: "cancel"}}
	hintsRemoval         = []page.KeyHintVo{{Key: "y", Label: "remove"}, {Key: "n", Label: "refuse"}, {Key: "esc", Label: "later"}}
	hintsMessages        = []page.KeyHintVo{{Key: "↑↓", Label: "select"}, {Key: "enter", Label: "go to agent"}, {Key: "esc", Label: "close"}}
	hintsClose           = []page.KeyHintVo{{Key: "esc", Label: "close"}}
	hintsProgramPicker   = []page.KeyHintVo{{Key: "↑↓", Label: "program"}, {Key: "←→", Label: "level"}, {Key: "enter", Label: "choose"}, {Key: "esc", Label: "cancel"}}
	hintsRemoteSettings  = []page.KeyHintVo{
		{Key: "space/enter", Label: "toggle"},
		{Key: "g/r", Label: "code"},
		{Key: "c", Label: "copy url"},
		{Key: "↑↓/jk", Label: "select"},
		{Key: "d/x", Label: "revoke"},
		{Key: "D", Label: "revoke all"},
		{Key: "esc", Label: "close"},
	}
)

// typingHint is the bottom line while every key goes to an agent.
func typingHint(agentName string) string {
	return "Every key goes to " + agentName + ". " + canvas.StyleAmberBold.Render("ctrl+g") + canvas.StyleSecondary.Render(" back to Cajex")
}

// renderHints draws hints as "key label · key label"; page keys are amber, global keys white.
func renderHints(hints []page.KeyHintVo, accent bool) string {
	keyStyle := canvas.StyleTextBold
	if accent {
		keyStyle = canvas.StyleAmberBold
	}
	parts := make([]string, 0, len(hints))
	for _, hint := range hints {
		parts = append(parts, keyStyle.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	return strings.Join(parts, canvas.StyleMuted.Render(" · "))
}
