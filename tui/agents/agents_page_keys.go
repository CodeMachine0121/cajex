package agents

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

var (
	hintsStrip   = []page.KeyHintVo{{Key: "enter", Label: "swap in"}, {Key: "tab", Label: "next"}, {Key: "esc", Label: "back"}}
	hintsMove    = page.KeyHintVo{Key: "←↑↓→", Label: "move"}
	hintsStart   = []page.KeyHintVo{{Key: "s", Label: "start"}}
	hintsHelpAll = []page.KeyHintVo{
		{Key: "enter", Label: "type"}, {Key: "z", Label: "zoom"}, {Key: "r", Label: "resume"}, {Key: "x", Label: "stop"}, {Key: "s", Label: "start"}, {Key: "d", Label: "review changes"}, {Key: "f", Label: "freeze project"},
		{Key: "F", Label: "freeze all"}, {Key: "v", Label: "messages"}, {Key: "c", Label: "clear warning"}, {Key: "tab", Label: "strip"}, hintsMove,
		page.HintSelectText, page.HintSelectOverMouseProgram,
	}
)

// HandleKey handles the keys of the Agents page while navigating, and sends every key to the agent while typing.
func (p *AgentsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	if p.typingID != "" {
		if stream := p.streams[p.typingID]; stream != nil {
			stream.Screen().SendKey(key)
		}
		return nil
	}
	switch key.String() {
	case "left", "h":
		return p.move(canvas.DirectionLeft)
	case "right", "l":
		return p.move(canvas.DirectionRight)
	case "up", "k":
		return p.move(canvas.DirectionUp)
	case "down", "j":
		return p.move(canvas.DirectionDown)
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
	case "r":
		return p.resume()
	case "x":
		return p.stop()
	case "d":
		return p.review()
	case "s":
		return page.FrameCmd(page.ActionStartAgent)
	case "f":
		return page.FrameCmd(page.ActionFreezeProject)
	case "F", "shift+f":
		return page.FrameCmd(page.ActionFreezeAll)
	case "v":
		return page.FrameCmd(page.ActionShowMessages)
	case "c":
		return page.FrameCmd(page.ActionClearWarning)
	}
	return nil
}

// RunAction runs the palette entries that act on the focused tile.
func (p *AgentsPage) RunAction(id string) (tea.Cmd, bool) {
	switch id {
	case page.ActionStopAgent:
		return p.stop(), true
	case page.ActionResumeAgent:
		return p.resume(), true
	case page.ActionZoom:
		return p.zoom(), true
	case page.ActionReviewChanges:
		return p.review(), true
	case page.ActionMergeWorktree:
		return p.merge(), true
	}
	return nil, false
}

func (p *AgentsPage) move(direction canvas.DirectionVo) tea.Cmd {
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
	case window.AgentStatusExited:
		return page.StatusCmd(agent.DisplayName()+" has ended", page.LevelWarning)
	case window.AgentStatusQueued:
		return page.StatusCmd(agent.DisplayName()+" is waiting in the spawn queue", page.LevelWarning)
	case window.AgentStatusFrozen:
		return page.StatusCmd(agent.DisplayName()+" is frozen", page.LevelWarning)
	case window.AgentStatusStarting:
		return page.StatusCmd(agent.DisplayName()+" is still starting", page.LevelWarning)
	}
	p.typingID = agent.AgentID
	if stream := p.streams[agent.AgentID]; stream != nil {
		stream.Screen().ScrollToBottom()
		stream.Screen().SetSink(p.sendInput(agent.AgentID))
	}
	return nil
}

// zoom makes the focused tile fill the page, or restores the layout.
func (p *AgentsPage) zoom() tea.Cmd {
	if p.focusedID == "" {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	p.layout.ToggleZoom(p.focusedID)
	p.stripIndex = -1
	return p.sync()
}

// stop closes a finished tile, or stops a running agent whose tile then stays as a finished one.
func (p *AgentsPage) stop() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	if agent.Status == window.AgentStatusExited {
		p.closed[agent.AgentID] = true
		return p.sync()
	}
	daemon := p.proxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		if err := daemon.StopAgent(ctx, agent.AgentID); err != nil {
			return page.ActionFailedMsg{Err: err}
		}
		return page.ActionDoneMsg{Text: "stopped agent " + agent.DisplayName()}
	}
}

// resume relaunches a focused resumable agent, or shows why the focused agent cannot be resumed.
func (p *AgentsPage) resume() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	if !agent.Resumable {
		return page.StatusCmd(agent.DisplayName()+" cannot be resumed", page.LevelWarning)
	}
	daemon := p.proxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		if err := daemon.ResumeAgent(ctx, agent.AgentID); err != nil {
			return page.ActionFailedMsg{Err: err}
		}
		return page.ActionDoneMsg{Text: "resumed agent " + agent.DisplayName()}
	}
}

// review opens the Review page aimed at the focused agent's worktree.
func (p *AgentsPage) review() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	worktree, hasWorktree := p.window.WorktreeOf(agent)
	if !hasWorktree {
		if p.window.WorksInNoRepository(agent.WorkingDirectory) {
			return page.StatusCmd(window.ErrNoRepository.Error(), page.LevelWarning)
		}
		return page.StatusCmd(agent.DisplayName()+" has no worktree to review", page.LevelWarning)
	}
	target := page.TargetVo{WorktreeID: worktree.WorktreeID, AgentID: agent.AgentID}
	return func() tea.Msg { return page.PageSwitchMsg{Page: 3, Target: target} }
}

func (p *AgentsPage) merge() tea.Cmd {
	agent, found := p.agentByID(p.focusedID)
	if !found {
		return page.StatusCmd(window.ErrSelectWorktree.Error(), page.LevelWarning)
	}
	worktree, hasWorktree := p.window.WorktreeOf(agent)
	if !hasWorktree {
		return page.StatusCmd(window.ErrSelectWorktree.Error(), page.LevelWarning)
	}
	return func() tea.Msg { return page.MergeWorktreeMsg{WorktreeID: worktree.WorktreeID} }
}

// KeyHints are the keys that work on the page right now.
func (p *AgentsPage) KeyHints() []page.KeyHintVo {
	project, _ := p.window.CurrentProject()
	switch agent, focused := p.agentByID(p.focusedID); {
	case p.stripIndex >= 0:
		return hintsStrip
	case !focused:
		return hintsStart
	case agent.Status == window.AgentStatusExited:
		hints := []page.KeyHintVo{}
		if agent.Resumable {
			hints = append(hints, page.KeyHintVo{Key: "r", Label: "resume"})
		}
		return append(hints, page.KeyHintVo{Key: "x", Label: "close"}, page.KeyHintVo{Key: "d", Label: "review changes"}, hintsMove)
	case p.lastLayout.Zoomed:
		return []page.KeyHintVo{{Key: "z", Label: "restore"}, {Key: "enter", Label: "type"}, {Key: "x", Label: "stop"}}
	default:
		hints := []page.KeyHintVo{{Key: "enter", Label: "type"}, {Key: "z", Label: "zoom"}, {Key: "d", Label: "review changes"}, {Key: "x", Label: "stop"}, hintsMove}
		if _, flagged := p.window.Warning(project.ProjectID); flagged {
			hints = append(hints, page.KeyHintVo{Key: "c", Label: "clear warning"})
		}
		return hints
	}
}

// HelpKeys are all keys of the page.
func (p *AgentsPage) HelpKeys() []page.KeyHintVo { return hintsHelpAll }
