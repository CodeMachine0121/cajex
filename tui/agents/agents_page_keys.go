package agents

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// stopTimeout is longer than the Daemon waits for a program that ignores the polite request, so that such an agent does
// not count as one that could not be stopped.
const stopTimeout = 15 * time.Second

// stopFailedMsg tells the page that the Daemon did not stop an agent.
type stopFailedMsg struct {
	agentID string
	err     error
}

var (
	hintsMove    = page.KeyHintVo{Key: "←↑↓→", Label: "move"}
	hintsBoard   = page.KeyHintVo{Key: "[ ]", Label: "board"}
	hintsStart   = []page.KeyHintVo{{Key: "s", Label: "start"}, hintsBoard}
	hintsHelpAll = []page.KeyHintVo{
		{Key: "enter", Label: "type"}, {Key: "z", Label: "zoom"}, {Key: "x", Label: "stop"}, {Key: "s", Label: "start"}, hintsBoard, {Key: "d", Label: "review changes"}, {Key: "f", Label: "freeze project, again to thaw"},
		{Key: "F", Label: "freeze all"}, {Key: "v", Label: "messages"}, {Key: "c", Label: "clear warning"}, hintsMove,
		page.HintSelectText, page.HintSelectOverMouseProgram,
	}
)

// HandleKey handles the keys of the Agents page while navigating, and sends every key to the agent while typing.
func (p *AgentsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	if p.live.TypingID() != "" {
		p.live.SendKey(key)
		return nil
	}
	switch key.String() {
	case "left", "h":
		p.focus.Move(p.lastLayout, canvas.DirectionLeft)
	case "right", "l":
		p.focus.Move(p.lastLayout, canvas.DirectionRight)
	case "up", "k":
		p.focus.Move(p.lastLayout, canvas.DirectionUp)
	case "down", "j":
		p.focus.Move(p.lastLayout, canvas.DirectionDown)
	case "enter":
		agent, focused := p.shown.ByID(p.focus.AgentID())
		if !focused {
			return nil
		}
		if refusal := agent.TypingRefusal(); refusal != "" {
			return page.StatusCmd(refusal, page.LevelWarning)
		}
		p.live.BeginTyping(agent.AgentID)
	case "z":
		return p.zoom()
	case "x":
		return p.stop()
	case "d":
		return p.review()
	case "s":
		return page.FrameCmd(page.ActionStartAgent)
	case "[":
		p.tabs.Previous()
		return p.sync()
	case "]":
		p.tabs.Next()
		return p.sync()
	case "f":
		return page.FrameCmd(page.ActionSwitchFreeze)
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
	case page.ActionZoom:
		return p.zoom(), true
	case page.ActionReviewChanges:
		return p.review(), true
	case page.ActionMergeWorktree:
		if agent, focused := p.shown.ByID(p.focus.AgentID()); focused {
			if worktree, hasWorktree := p.window.WorktreeOf(agent); hasWorktree {
				return func() tea.Msg { return page.MergeWorktreeMsg{WorktreeID: worktree.WorktreeID} }, true
			}
		}
		return page.StatusCmd(window.ErrSelectWorktree.Error(), page.LevelWarning), true
	}
	return nil, false
}

// zoom makes the focused tile fill the page, or restores the layout.
func (p *AgentsPage) zoom() tea.Cmd {
	if p.focus.AgentID() == "" {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	p.layout.ToggleZoom(p.focus.AgentID())
	return p.sync()
}

// stop closes a finished tile, or stops a running agent whose tile then stays as a finished one.
func (p *AgentsPage) stop() tea.Cmd {
	agent, found := p.shown.ByID(p.focus.AgentID())
	if !found {
		return page.StatusCmd(window.ErrSelectAgent.Error(), page.LevelWarning)
	}
	if agent.Status == window.AgentStatusExited {
		p.shown.RemoveTile(agent.AgentID)
		return p.sync()
	}
	// Remembered before the Daemon answers: a refresh that arrives first already shows the agent as stopped.
	p.shown.RememberStop(agent.AgentID)
	daemon := p.proxy
	return page.DaemonCmd(stopTimeout, func(ctx context.Context) tea.Msg {
		if err := daemon.StopAgent(ctx, agent.AgentID); err != nil {
			return stopFailedMsg{agentID: agent.AgentID, err: err}
		}
		return page.ActionDoneMsg{Text: "stopped agent " + agent.DisplayName()}
	})
}

// review opens the Review page aimed at the focused agent's worktree.
func (p *AgentsPage) review() tea.Cmd {
	agent, found := p.shown.ByID(p.focus.AgentID())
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

// KeyHints are the keys that work on the page right now.
func (p *AgentsPage) KeyHints() []page.KeyHintVo {
	project, _ := p.window.CurrentProject()
	switch agent, focused := p.shown.ByID(p.focus.AgentID()); {
	case !focused:
		return hintsStart
	case agent.Status == window.AgentStatusExited:
		return []page.KeyHintVo{{Key: "x", Label: "close"}, {Key: "d", Label: "review changes"}, hintsBoard, hintsMove}
	case p.lastLayout.IsZoomed:
		return []page.KeyHintVo{{Key: "z", Label: "restore"}, {Key: "enter", Label: "type"}, {Key: "x", Label: "stop"}}
	default:
		hints := []page.KeyHintVo{{Key: "enter", Label: "type"}, {Key: "z", Label: "zoom"}, {Key: "d", Label: "review changes"}, {Key: "x", Label: "stop"}, hintsBoard, hintsMove}
		if _, flagged := p.window.WarningOf(project.ProjectID); flagged {
			hints = append(hints, page.KeyHintVo{Key: "c", Label: "clear warning"})
		}
		return hints
	}
}

// HelpKeys are all keys of the page.
func (p *AgentsPage) HelpKeys() []page.KeyHintVo { return hintsHelpAll }
