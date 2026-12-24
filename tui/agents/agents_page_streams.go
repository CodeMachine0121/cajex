package agents

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// syncStreams gives every agent that has a tile or a card a screen and a stream, reconnects a live agent whose stream
// ended, and drops the screens of agents that are no longer shown.
func (p *AgentsPage) syncStreams() []tea.Cmd {
	var cmds []tea.Cmd
	for agentID, stream := range p.streams {
		if _, shown := p.agentByID(agentID); !shown {
			stream.Close()
			delete(p.streams, agentID)
			delete(p.sentSize, agentID)
		}
	}
	for _, agent := range p.agents {
		stream := p.streams[agent.AgentID]
		reconnect := stream != nil && stream.Ended() && agent.Status != window.AgentStatusExited
		if stream != nil && !reconnect {
			continue
		}
		width, height := defaultScreenW, defaultScreenH
		if stream != nil {
			width, height = stream.Screen().Size()
			stream.Close()
		}
		cmds = append(cmds, p.startStream(agent.AgentID, width, height))
	}
	return cmds
}

func (p *AgentsPage) startStream(agentID string, width, height int) tea.Cmd {
	terminal := screen.NewTerminalScreenDomain(width, height)
	if p.typingID == agentID {
		terminal.SetSink(p.sendInput(agentID))
	}
	agents := p.proxy
	stream, follow := screen.NewOutputStream(agentID, terminal, func(ctx context.Context, onOutput func([]byte)) error {
		return agents.StreamOutput(ctx, agentID, onOutput)
	})
	p.streams[agentID] = stream
	return tea.Batch(follow, terminal.NextInputFailure())
}

// syncSizes resizes every tiled agent's screen, and its terminal at the Daemon, to the inside of its tile.
func (p *AgentsPage) syncSizes() []tea.Cmd {
	var cmds []tea.Cmd
	for _, tile := range p.lastLayout.Tiles {
		stream := p.streams[tile.AgentID]
		if stream == nil {
			continue
		}
		agent, _ := p.agentByID(tile.AgentID)
		size := [2]int{max(tile.Rect.Width-2, 1), max(tile.Rect.Height-2, 1)}
		stream.Screen().Resize(size[0], size[1])
		if agent.Status == window.AgentStatusExited {
			delete(p.sentSize, tile.AgentID)
			continue
		}
		if agent.Status == window.AgentStatusQueued || p.sentSize[tile.AgentID] == size {
			continue
		}
		p.sentSize[tile.AgentID] = size
		daemon, agentID := p.proxy, tile.AgentID
		cmds = append(cmds, page.DaemonCmd(resizeTimeout, func(ctx context.Context) tea.Msg {
			return resizeResultMsg{agentID: agentID, size: size, failed: daemon.ResizeAgent(ctx, agentID, size[0], size[1]) != nil}
		}))
	}
	return cmds
}

func (p *AgentsPage) sendInput(agentID string) func([]byte) error {
	agents := p.proxy
	return func(data []byte) error {
		ctx, cancel := context.WithTimeout(context.Background(), sendInputTimeout)
		defer cancel()
		return agents.SendInput(ctx, agentID, data)
	}
}
