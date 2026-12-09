package terminals

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/screen"
)

func (p *TerminalsPage) dropStream(shellID string) {
	if stream := p.streams[shellID]; stream != nil {
		stream.Close()
	}
	delete(p.streams, shellID)
	delete(p.sentSize, shellID)
}

// syncStreams gives every tab a screen and a stream, reconnects a running shell whose stream ended, and drops the
// screens of terminals that no longer have a tab.
func (p *TerminalsPage) syncStreams() []tea.Cmd {
	for shellID := range p.streams {
		if !slices.ContainsFunc(p.tabs.Tabs(), func(tab ShellDto) bool { return tab.ShellID == shellID }) {
			p.dropStream(shellID)
		}
	}
	var cmds []tea.Cmd
	for _, tab := range p.tabs.Tabs() {
		stream := p.streams[tab.ShellID]
		if stream != nil && (!stream.Ended() || tab.Exited) {
			continue
		}
		cmds = append(cmds, p.startStream(tab.ShellID))
	}
	return cmds
}

// startStream gives the terminal a fresh screen at the shell size and starts following its output.
func (p *TerminalsPage) startStream(shellID string) tea.Cmd {
	columns, rows := p.shellSize()
	if previous := p.streams[shellID]; previous != nil {
		columns, rows = previous.Screen().Size()
		previous.Close()
	}
	terminal := screen.NewTerminalScreenDomain(columns, rows)
	if p.typingID == shellID {
		terminal.SetSink(p.sendInput(shellID))
	}
	shells := p.shells
	stream, follow := screen.NewOutputStream(shellID, terminal, func(ctx context.Context, onOutput func([]byte)) error {
		return shells.StreamShellOutput(ctx, shellID, onOutput)
	})
	p.streams[shellID] = stream
	return tea.Batch(follow, terminal.NextInputFailure())
}

// syncSizes gives every screen, and every running shell at the Daemon, the size of the shell area.
func (p *TerminalsPage) syncSizes() []tea.Cmd {
	columns, rows := p.shellSize()
	size := [2]int{columns, rows}
	var cmds []tea.Cmd
	for _, tab := range p.tabs.Tabs() {
		p.streams[tab.ShellID].Screen().Resize(columns, rows)
		if tab.Exited || p.sentSize[tab.ShellID] == size {
			continue
		}
		p.sentSize[tab.ShellID] = size
		proxy, shellID := p.shells, tab.ShellID
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), resizeTimeout)
			defer cancel()
			return shellResizeResultMsg{shellID: shellID, size: size, failed: proxy.ResizeShell(ctx, shellID, size[0], size[1]) != nil}
		})
	}
	return cmds
}

func (p *TerminalsPage) sendInput(shellID string) func([]byte) error {
	shells := p.shells
	return func(data []byte) error {
		ctx, cancel := context.WithTimeout(context.Background(), sendInputTimeout)
		defer cancel()
		return shells.SendShellInput(ctx, shellID, data)
	}
}
