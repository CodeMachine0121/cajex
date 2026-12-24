package agents

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// AgentTileVo is one tile as it is drawn: a single-line border with the title in the top edge, a note in the bottom edge
// and the agent's screen inside.
type AgentTileVo struct {
	Agent window.AgentDto
	Title window.TileTitleVo
	// ScreenLines are the rows of the agent's screen; ScrolledBackNote says how far it is scrolled back, empty at the end.
	ScreenLines      []string
	ScrolledBackNote string
	IsFocused        bool
	IsTyping         bool
	IsZoomed         bool
	// OtherAgents is how many agents a zoomed tile hides.
	OtherAgents int
}

// View draws the tile width x height cells large.
func (t AgentTileVo) View(width, height int) []string {
	border := canvas.StyleBorder
	if t.IsFocused {
		border = canvas.StyleAmber
	}
	inner := max(width-2, 1)

	right := ""
	switch {
	case t.IsTyping:
		right = lipgloss.NewStyle().Foreground(canvas.ColourOnAmber).Background(canvas.ColourAmber).Bold(true).Render(" TYPING · ctrl+g to leave ")
	case t.Agent.ParentAgentID == "":
		right = canvas.StyleMuted.Render(" root ")
	}
	title := ansi.Truncate(t.Title.View(t.Agent), max(inner-ansi.StringWidth(right)-2, 1), "…")
	fill := max(inner-1-ansi.StringWidth(title)-ansi.StringWidth(right)-1, 0)
	block := []string{border.Render("┌─") + title + border.Render(strings.Repeat("─", fill)) + right + border.Render("─┐")}

	body := make([]string, max(height-2, 0))
	if t.Agent.Status != window.AgentStatusQueued {
		copy(body, t.ScreenLines)
	} else if len(body) > 0 {
		body[len(body)/2] = canvas.Centre(canvas.StyleMuted.Render(fmt.Sprintf("waiting in the spawn queue (#%d)", t.Agent.QueuePosition)), inner)
	}
	for _, line := range body {
		block = append(block, border.Render("│")+canvas.Fit(line, inner)+border.Render("│"))
	}

	note := ""
	switch {
	case t.ScrolledBackNote != "":
		note = canvas.StyleAmber.Render(" " + t.ScrolledBackNote + " ")
	case t.IsZoomed:
		noun := "agents"
		if t.OtherAgents == 1 {
			noun = "agent"
		}
		note = canvas.StyleAmber.Render(fmt.Sprintf(" ZOOMED · %d more %s · z to restore ", t.OtherAgents, noun))
	case t.IsFocused && t.Agent.Status == window.AgentStatusExited:
		note = canvas.StyleMuted.Render(" x close ")
	}
	note = ansi.Truncate(note, max(inner-1, 0), "…")
	return append(block, border.Render("└"+strings.Repeat("─", max(inner-1-ansi.StringWidth(note), 0)))+note+border.Render("─┘"))
}
