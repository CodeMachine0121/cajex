package tui

import (
	"strings"

	"charm.land/lipgloss/v2"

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
	hintsRemoval         = []page.KeyHintVo{{Key: "y", Label: "approve"}, {Key: "n", Label: "refuse"}, {Key: "esc", Label: "not now"}}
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

// renderHints draws hints as "key label · key label"; the style of the keys tells whose they are: amber for the place
// that has focus, white for the ones that work everywhere.
func renderHints(hints []page.KeyHintVo, keyStyle lipgloss.Style) string {
	parts := make([]string, 0, len(hints))
	for _, hint := range hints {
		parts = append(parts, keyStyle.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	return strings.Join(parts, canvas.StyleMuted.Render(" · "))
}
