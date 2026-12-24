package agents

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// StripVo is the row of the agents that have no tile.
type StripVo struct {
	Agents []window.AgentDto
	// Highlighted is the index of the highlighted card; negative for none.
	Highlighted int
}

// View is "+N more" and a card per waiting agent, with the key hint at the right edge.
func (s StripVo) View(width int) string {
	line := " " + canvas.StyleAmberBold.Render(fmt.Sprintf("+%d more", len(s.Agents)))
	for index, agent := range s.Agents {
		status := agent.StatusWord()
		if label := agent.ResumeLabel(); label != "" {
			status += " · " + label
		}
		style := canvas.StyleSecondary
		if index == s.Highlighted {
			style = canvas.StyleAmberBold
		}
		line += "  " + style.Render(fmt.Sprintf("[ %s %s %s ]", ansi.Strip(agent.StatusDot()), agent.DisplayName(), status))
	}
	hint := canvas.StyleMuted.Render("tab to cycle · enter to swap in ")
	if ansi.StringWidth(line)+ansi.StringWidth(hint)+2 > width {
		return ansi.Truncate(line, width, "…")
	}
	return line + strings.Repeat(" ", width-ansi.StringWidth(line)-ansi.StringWidth(hint)) + hint
}
