package agents

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// paneAt is the screen of the tile under a cell of the page, drawn inside the tile's border; false over no screen.
func (p *AgentsPage) paneAt(column, row int) (screen.MousePaneVo, bool) {
	index := slices.IndexFunc(p.lastLayout.Tiles, func(tile TileVo) bool { return tile.Rect.Contains(column, row) })
	if index < 0 {
		return screen.MousePaneVo{}, false
	}
	tile := p.lastLayout.Tiles[index]
	stream := p.streams[tile.AgentID]
	if stream == nil {
		return screen.MousePaneVo{}, false
	}
	pane := screen.MousePaneVo{
		ID: tile.AgentID, Text: stream.Screen(), Screen: stream.Screen(),
		Area: canvas.RectVo{X: tile.Rect.X + 1, Y: tile.Rect.Y + 1, Width: max(tile.Rect.Width-2, 1), Height: max(tile.Rect.Height-2, 1)},
	}
	if agent, _ := p.agentByID(tile.AgentID); agent.Status != window.AgentStatusExited && agent.Status != window.AgentStatusQueued {
		pane.Send = p.sendInput(tile.AgentID)
	}
	return pane, true
}

// HandleWheel scrolls the tile under the pointer, or hands the wheel to its agent when the agent's program takes the
// mouse or is on its alternate screen. The focus stays where it is. While a selection is dragged, the wheel scrolls
// the tile being selected in and the selection grows with it.
func (p *AgentsPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	pane, found := p.paneAt(wheel.X, wheel.Y)
	if !found {
		return nil
	}
	inside := pane.Area.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	input := pane.Screen.Wheel(wheel)
	if len(input) == 0 || pane.Send == nil {
		return nil
	}
	return func() tea.Msg {
		if err := pane.Send(input); err != nil {
			return page.StatusMsg{Text: "the mouse did not reach the program: " + err.Error(), Level: page.LevelError}
		}
		return nil
	}
}

// HandleMousePress switches Board on a click on the tab row, starts selecting text in the tile's screen under the
// pointer, or hands the press to its agent's program when that program takes the mouse and Shift is not held.
func (p *AgentsPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	if p.tabs.HasBoards() && press.Y == 0 {
		p.mouse.Reset()
		if press.Button == tea.MouseLeft {
			if boardID, hit := p.tabs.At(press.X); hit {
				return p.ShowBoard(boardID)
			}
		}
		return nil
	}
	pane, found := p.paneAt(press.X, press.Y)
	if !found || !pane.Area.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(pane, press)
}

// HandleMouseMotion follows a drag that started in a tile.
func (p *AgentsPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *AgentsPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}
