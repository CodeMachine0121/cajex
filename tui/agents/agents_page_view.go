package agents

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// segmentVo is one tile's line placed at a column.
type segmentVo struct {
	x, width int
	text     string
}

// View draws the Board tab row, the tiles, the strip below them, or the empty state.
func (p *AgentsPage) View(width, height int) string {
	hasTabRow := p.tabs.HasBoards() && height > 0
	tabRow := ""
	if hasTabRow {
		tabRow = p.tabs.Line(p.window.AgentsOfCurrent(), width)
	}
	if len(p.lastLayout.Tiles) == 0 {
		if hasTabRow {
			empty := p.renderEmpty(width, max(height-boardTabRowHeight, 0))
			return strings.Join(append([]string{tabRow}, empty...), "\n")
		}
		return strings.Join(p.renderEmpty(width, height), "\n")
	}
	rows := make([][]segmentVo, height)
	for _, tile := range p.lastLayout.Tiles {
		for index, line := range p.renderTile(tile) {
			if row := tile.Rect.Y + index; row < height {
				rows[row] = append(rows[row], segmentVo{x: tile.Rect.X, width: tile.Rect.Width, text: line})
			}
		}
	}
	lines := make([]string, height)
	for row, segments := range rows {
		slices.SortFunc(segments, func(a, b segmentVo) int { return a.x - b.x })
		line, at := "", 0
		for _, segment := range segments {
			line += strings.Repeat(" ", max(segment.x-at, 0)) + segment.text
			at = segment.x + segment.width
		}
		lines[row] = canvas.Fit(line, width)
	}
	if hasTabRow {
		lines[0] = tabRow
	}
	if len(p.lastLayout.Strip) > 0 && height > 0 {
		lines[height-1] = canvas.Fit(p.renderStrip(width), width)
	}
	return strings.Join(lines, "\n")
}

func (p *AgentsPage) renderEmpty(width, height int) []string {
	project, found := p.window.CurrentProject()
	title, hint := "No agents", "press s to start one"
	switch {
	case !found:
		title, hint = "No projects", "press ctrl+p to add one"
	case !project.Open:
		title, hint = project.DisplayName()+" is closed", "press ctrl+p and choose it to open it"
	case !p.tabs.HasBoards():
		title, hint = "No boards", "press ctrl+k and choose Open board"
	}
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	for offset, text := range []string{canvas.StyleSecondary.Render(title), canvas.StyleMuted.Render(hint)} {
		if row := height/2 - 1 + offset; row >= 0 && row < height {
			lines[row] = canvas.Fit(strings.Repeat(" ", max((width-ansi.StringWidth(text))/2, 0))+text, width)
		}
	}
	return lines
}

// tileTitle is " ● name STATUS · repository · branch +a −r · no turn reminder ".
func (p *AgentsPage) tileTitle(agent window.AgentDto) string {
	nameStyle := canvas.StyleTextBold
	if agent.Status == window.AgentStatusExited {
		nameStyle = canvas.StyleMuted.Bold(true)
	}
	title := " " + agent.StatusDot() + " " + nameStyle.Render(agent.DisplayName()) + " " + agent.StatusStyle().Render(agent.StatusWord())
	if label := agent.ResumeLabel(); label != "" {
		style := canvas.StyleMuted
		if agent.Resumable {
			style = canvas.StyleEmerald
		}
		title += " " + style.Render("· "+label)
	}
	detail := p.window.TileTitle(agent, p.counts)
	if detail.Repository != "" {
		title += canvas.StyleMuted.Render(" · " + detail.DisplayRepository())
	}
	if detail.Branch != "" {
		title += canvas.StyleMuted.Render(" · " + detail.DisplayBranch())
	}
	if detail.Counts != nil {
		title += " " + canvas.StyleEmerald.Render(fmt.Sprintf("+%d", detail.Counts.Added)) + " " + canvas.StyleRose.Render(fmt.Sprintf("−%d", detail.Counts.Removed))
	}
	if note := agent.Note(); note != "" {
		title += canvas.StyleAmber.Render(" · " + note)
	}
	return title + " "
}

// renderTile draws one tile: a single-line border with the title in the top edge and the agent's screen inside.
func (p *AgentsPage) renderTile(tile TileVo) []string {
	agent, _ := p.agentByID(tile.AgentID)
	exited := agent.Status == window.AgentStatusExited
	border := canvas.StyleBorder
	if tile.AgentID == p.focusedID {
		border = canvas.StyleAmber
	}
	width, height := tile.Rect.Width, tile.Rect.Height
	inner := max(width-2, 1)

	right := ""
	switch {
	case tile.AgentID == p.typingID:
		right = lipgloss.NewStyle().Foreground(canvas.ColourOnAmber).Background(canvas.ColourAmber).Bold(true).Render(" TYPING · ctrl+g to leave ")
	case agent.ParentAgentID == "":
		right = canvas.StyleMuted.Render(" root ")
	}
	title := ansi.Truncate(p.tileTitle(agent), max(inner-ansi.StringWidth(right)-2, 1), "…")
	fill := max(inner-1-ansi.StringWidth(title)-ansi.StringWidth(right)-1, 0)
	top := border.Render("┌─") + title + border.Render(strings.Repeat("─", fill)) + right + border.Render("─┐")

	bottomText := ""
	switch stream := p.streams[tile.AgentID]; {
	case stream != nil && stream.Screen().ScrolledBack() > 0:
		bottomText = canvas.StyleAmber.Render(" " + stream.Screen().ScrolledBackNote() + " ")
	case p.lastLayout.Zoomed:
		others := len(p.agents) - 1
		noun := "agents"
		if others == 1 {
			noun = "agent"
		}
		bottomText = canvas.StyleAmber.Render(fmt.Sprintf(" ZOOMED · %d more %s · z to restore ", others, noun))
	case exited && tile.AgentID == p.focusedID:
		bottomText = canvas.StyleMuted.Render(" x close ")
	}
	bottomText = ansi.Truncate(bottomText, max(inner-1, 0), "…")
	bottom := border.Render("└"+strings.Repeat("─", max(inner-1-ansi.StringWidth(bottomText), 0))) + bottomText + border.Render("─┘")

	body := p.renderBody(agent, inner, max(height-2, 0))
	block := make([]string, 0, height)
	block = append(block, top)
	for _, line := range body {
		block = append(block, border.Render("│")+canvas.Fit(line, inner)+border.Render("│"))
	}
	return append(block, bottom)
}

func (p *AgentsPage) renderBody(agent window.AgentDto, width, height int) []string {
	lines := make([]string, height)
	switch stream := p.streams[agent.AgentID]; {
	case agent.Status == window.AgentStatusQueued:
		text := canvas.StyleMuted.Render(fmt.Sprintf("waiting in the spawn queue (#%d)", agent.QueuePosition))
		if height > 0 {
			lines[height/2] = strings.Repeat(" ", max((width-ansi.StringWidth(text))/2, 0)) + text
		}
	case stream != nil:
		copy(lines, p.mouse.Highlight(agent.AgentID, stream.Screen().Lines(agent.Status == window.AgentStatusExited)))
	}
	return lines
}

// renderStrip is "+N more" and a card per waiting agent, with the key hint at the right edge.
func (p *AgentsPage) renderStrip(width int) string {
	line := " " + canvas.StyleAmberBold.Render(fmt.Sprintf("+%d more", len(p.lastLayout.Strip)))
	for index, agentID := range p.lastLayout.Strip {
		agent, _ := p.agentByID(agentID)
		status := agent.StatusWord()
		if label := agent.ResumeLabel(); label != "" {
			status += " · " + label
		}
		card := fmt.Sprintf("[ %s %s %s ]", ansi.Strip(agent.StatusDot()), agent.DisplayName(), status)
		style := canvas.StyleSecondary
		if index == p.stripIndex {
			style = canvas.StyleAmberBold
		}
		line += "  " + style.Render(card)
	}
	hint := canvas.StyleMuted.Render("tab to cycle · enter to swap in ")
	if ansi.StringWidth(line)+ansi.StringWidth(hint)+2 > width {
		return ansi.Truncate(line, width, "…")
	}
	return line + strings.Repeat(" ", width-ansi.StringWidth(line)-ansi.StringWidth(hint)) + hint
}
