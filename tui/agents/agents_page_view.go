package agents

import (
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// View draws the Board tab row, the tiles, the strip below them, or the empty state.
func (p *AgentsPage) View(width, height int) string {
	blocks := make([][]string, 0, len(p.lastLayout.Tiles))
	for _, tile := range p.lastLayout.Tiles {
		agent, _ := p.shown.ByID(tile.AgentID)
		drawn := AgentTileVo{
			Agent: agent, Title: p.window.TileTitle(agent, p.counts.ByWorktree()),
			IsFocused: tile.AgentID == p.focus.AgentID(), IsTyping: tile.AgentID == p.live.TypingID(),
			IsZoomed: p.lastLayout.IsZoomed, OtherAgents: p.shown.Count() - 1,
		}
		if shown, hasScreen := p.live.Screen(tile.AgentID); hasScreen {
			drawn.ScreenLines = p.mouse.Highlight(tile.AgentID, shown.Lines(agent.Status == window.AgentStatusExited))
			drawn.ScrolledBackNote = shown.ScrolledBackNote()
		}
		blocks = append(blocks, drawn.View(tile.Rect.Width, tile.Rect.Height))
	}
	lines := p.lastLayout.Draw(blocks, width, height)

	if len(blocks) == 0 {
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
		area := p.tabs.AreaBelow(width, height)
		for offset, text := range []string{canvas.StyleSecondary.Render(title), canvas.StyleMuted.Render(hint)} {
			if row := area.Y + area.Height/2 - 1 + offset; row >= area.Y && row < height {
				lines[row] = canvas.Fit(canvas.Centre(text, width), width)
			}
		}
	}
	if len(p.lastLayout.Strip) > 0 && height > 0 {
		strip := StripVo{Highlighted: p.focus.Card()}
		for _, agentID := range p.lastLayout.Strip {
			agent, _ := p.shown.ByID(agentID)
			strip.Agents = append(strip.Agents, agent)
		}
		lines[height-1] = canvas.Fit(strip.View(width), width)
	}
	if p.tabs.HasBoards() && height > 0 {
		lines[0] = p.tabs.Line(p.window.AgentsOfCurrent(), width)
	}
	return strings.Join(lines, "\n")
}
