package tui

import "strings"

// KeyHintVo is one "key label" pair of the bottom line or the key list.
type KeyHintVo struct {
	Key   string
	Label string
}

// The hints of every place, in the order the bottom line shows them.
var (
	hintsTerminals      = []KeyHintVo{{"ctrl+t", "new"}, {"ctrl+w", "close"}, {"ctrl+←→", "switch tab"}}
	hintsTerminalsEmpty = []KeyHintVo{{"ctrl+t", "new"}}
	hintsPlaceChooser   = []KeyHintVo{{"enter", "open"}, {"↑↓", "choose"}, {"esc", "cancel"}}
	helpTerminals       = []KeyHintVo{{"ctrl+t", "new"}, {"ctrl+w", "close"}, {"ctrl+←→", "switch tab"}, {"enter", "type"}, hintsSelectText, hintsSelectOverMouseProgram}
	// hintsSelectText and hintsSelectOverMouseProgram tell how the mouse selects and copies text.
	hintsSelectText             = KeyHintVo{"drag", "select & copy"}
	hintsSelectOverMouseProgram = KeyHintVo{"shift+drag", "select over a mouse app"}

	hintsProjectSwitcher = []KeyHintVo{{"enter", "choose"}, {"esc", "close"}}
	hintsPalette         = []KeyHintVo{{"enter", "run"}, {"esc", "close"}}
	hintsForm            = []KeyHintVo{{"tab", "next field"}, {"enter", "submit"}, {"esc", "cancel"}}
	hintsClose           = []KeyHintVo{{"esc", "close"}}
)

// typingHint is the bottom line while every key goes to an agent.
func typingHint(agentName string) string {
	return "Every key goes to " + agentName + ". " + styleAmberBold.Render("ctrl+g") + styleSecondary.Render(" back to Cajex")
}

// renderHints draws hints as "key label · key label"; page keys are amber, global keys white.
func renderHints(hints []KeyHintVo, accent bool) string {
	keyStyle := styleTextBold
	if accent {
		keyStyle = styleAmberBold
	}
	parts := make([]string, 0, len(hints))
	for _, hint := range hints {
		parts = append(parts, keyStyle.Render(hint.Key)+styleSecondary.Render(" "+hint.Label))
	}
	return strings.Join(parts, styleMuted.Render(" · "))
}
