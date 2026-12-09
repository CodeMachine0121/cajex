package tui

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
)

var (
	hintsStrip   = []KeyHintVo{{"enter", "swap in"}, {"tab", "next"}, {"esc", "back"}}
	hintsMove    = KeyHintVo{"←↑↓→", "move"}
	hintsStart   = []KeyHintVo{{"s", "start"}}
	hintsHelpAll = []KeyHintVo{
		{"enter", "type"}, {"z", "zoom"}, {"x", "stop"}, {"s", "start"}, {"d", "review changes"}, {"f", "freeze project"},
		{"F", "freeze all"}, {"v", "messages"}, {"c", "clear warning"}, {"tab", "strip"}, hintsMove,
	}
)

// statusCmd tells the frame to show a message on the bottom line.
func statusCmd(text string, level statusLevel) tea.Cmd {
	return func() tea.Msg { return statusMsg{text: text, level: level} }
}

// frameCmd asks the frame to run one of its actions.
func frameCmd(id string) tea.Cmd {
	return func() tea.Msg { return frameActionMsg{id: id} }
}

// HandleKey handles the keys of the Agents page while navigating, and sends every key to the agent while typing.
func (p *AgentsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	if p.typingID != "" {
		if stream := p.streams[p.typingID]; stream != nil {
			stream.screen.SendKey(key)
		}
		return nil
	}
	switch key.String() {
	case "left", "h":
		return p.move(DirectionLeft)
	case "right", "l":
		return p.move(DirectionRight)
	case "up", "k":
		return p.move(DirectionUp)
	case "down", "j":
		return p.move(DirectionDown)
	case "enter":
		return p.enter()
	case "tab":
		if len(p.lastLayout.Strip) > 0 {
			p.stripIndex = (p.stripIndex + 1) % len(p.lastLayout.Strip)
		}
	case "esc":
		p.stripIndex = -1
	case "z":
		return p.zoom()
	case "x":
		return p.stop()
	case "d":
		return p.review()
	case "s":
		return frameCmd(ActionStartAgent)
	case "f":
		return frameCmd(ActionFreezeProject)
	case "F", "shift+f":
		return frameCmd(ActionFreezeAll)
	case "v":
		return frameCmd(ActionShowMessages)
	case "c":
		return frameCmd(ActionClearWarning)
	}
	return nil
}

// RunAction runs the palette entries that act on the focused tile.
func (p *AgentsPage) RunAction(id string) (tea.Cmd, bool) {
	switch id {
	case ActionStopAgent:
		return p.stop(), true
	case ActionZoom:
		return p.zoom(), true
	case ActionReviewChanges:
		return p.review(), true
	case ActionMergeWorktree:
		return p.merge(), true
	}
	return nil, false
}

func (p *AgentsPage) move(direction DirectionVo) tea.Cmd {
	if p.lastLayout.Zoomed {
		return nil
	}
	p.stripIndex = -1
	if neighbour, found := p.layout.Neighbour(p.lastLayout, p.focusedID, direction); found {
		p.focusedID = neighbour
	}
	return nil
}

// enter swaps the highlighted strip card in, or starts typing into the focused agent.
func (p *AgentsPage) enter() tea.Cmd {
	if p.focusedID == "" {
		return nil
	}
	if p.stripIndex >= 0 && p.stripIndex < len(p.lastLayout.Strip) {
		waiting := p.lastLayout.Strip[p.stripIndex]
		p.layout.Swap(p.focusedID, waiting)
		p.focusedID, p.stripIndex = waiting, -1
		return p.sync()
	}
	agent, _ := p.agentByID(p.focusedID)
	switch agent.Status {
	case AgentStatusExited:
		return statusCmd(agent.DisplayName()+" has ended", levelWarning)
	case AgentStatusQueued:
		return statusCmd(agent.DisplayName()+" is waiting in the spawn queue", levelWarning)
	case AgentStatusFrozen:
		return statusCmd(agent.DisplayName()+" is frozen", levelWarning)
	case AgentStatusStarting:
		return statusCmd(agent.DisplayName()+" is still starting", levelWarning)
	}
	p.typingID = agent.AgentID
	if stream := p.streams[agent.AgentID]; stream != nil {
		stream.screen.ScrollToBottom()
		stream.screen.SetSink(p.sendInput(agent.AgentID))
	}
	return nil
}

// HandleWheel scrolls the tile under the pointer, or hands the wheel to its agent when the agent's program takes the
// mouse or is on its alternate screen. The focus stays where it is.
func (p *AgentsPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	index := slices.IndexFunc(p.lastLayout.Tiles, func(tile TileVo) bool { return tile.Rect.Contains(wheel.X, wheel.Y) })
	if index < 0 {
		return nil
	}
	tile := p.lastLayout.Tiles[index]
	stream := p.streams[tile.AgentID]
	if stream == nil {
		return nil
	}
	// The screen sits inside the tile's border.
	inside := RectVo{X: tile.Rect.X + 1, Y: tile.Rect.Y + 1, Width: max(tile.Rect.Width-2, 1), Height: max(tile.Rect.Height-2, 1)}.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	input := stream.screen.Wheel(wheel)
	agent, _ := p.agentByID(tile.AgentID)
	if len(input) == 0 || agent.Status == AgentStatusExited || agent.Status == AgentStatusQueued {
		return nil
	}
	send := p.sendInput(tile.AgentID)
	return func() tea.Msg {
		send(input)
		return nil
	}
}

// zoom makes the focused tile fill the page, or restores the layout.
func (p *AgentsPage) zoom() tea.Cmd {
	if p.focusedID == "" {
		return statusCmd(ErrSelectAgent.Error(), levelWarning)
	}
	p.layout.ToggleZoom(p.focusedID)
	p.stripIndex = -1
	return p.sync()
}

// stop closes a finished tile, or stops a running agent whose tile then stays as a finished one.
func (p *AgentsPage) stop() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return statusCmd(ErrSelectAgent.Error(), levelWarning)
	}
	if agent.Status == AgentStatusExited {
		p.closed[agent.AgentID] = true
		return p.sync()
	}
	daemon := p.cfg.DaemonProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		if err := daemon.StopAgent(ctx, agent.AgentID); err != nil {
			return actionFailedMsg{err: err}
		}
		return actionDoneMsg{text: "stopped agent " + agent.DisplayName()}
	}
}

// review opens the Review page aimed at the focused agent's worktree.
func (p *AgentsPage) review() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return statusCmd(ErrSelectAgent.Error(), levelWarning)
	}
	worktree, hasWorktree := p.workspace.WorktreeOf(agent)
	if !hasWorktree {
		return statusCmd(agent.DisplayName()+" has no worktree to review", levelWarning)
	}
	target := PageTargetVo{WorktreeID: worktree.WorktreeID, AgentID: agent.AgentID}
	return func() tea.Msg { return pageSwitchMsg{page: 3, target: target} }
}

func (p *AgentsPage) merge() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return statusCmd(ErrSelectWorktree.Error(), levelWarning)
	}
	worktree, hasWorktree := p.workspace.WorktreeOf(agent)
	if !hasWorktree {
		return statusCmd(ErrSelectWorktree.Error(), levelWarning)
	}
	return func() tea.Msg { return mergeWorktreeMsg{worktreeID: worktree.WorktreeID} }
}

// KeyHints are the keys that work on the page right now.
func (p *AgentsPage) KeyHints() []KeyHintVo {
	project, _ := p.workspace.CurrentProject()
	switch agent, focused := p.agentByID(p.focusedID); {
	case p.stripIndex >= 0:
		return hintsStrip
	case !focused:
		return hintsStart
	case agent.Status == AgentStatusExited:
		return []KeyHintVo{{"x", "close"}, {"d", "review changes"}, hintsMove}
	case p.lastLayout.Zoomed:
		return []KeyHintVo{{"z", "restore"}, {"enter", "type"}, {"x", "stop"}}
	default:
		hints := []KeyHintVo{{"enter", "type"}, {"z", "zoom"}, {"d", "review changes"}, {"x", "stop"}, hintsMove}
		if _, flagged := p.workspace.Warning(project.ProjectID); flagged {
			hints = append(hints, KeyHintVo{"c", "clear warning"})
		}
		return hints
	}
}

// HelpKeys are all keys of the page.
func (p *AgentsPage) HelpKeys() []KeyHintVo { return hintsHelpAll }
