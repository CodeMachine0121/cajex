package terminals

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/screen"
)

func (p *TerminalsPage) dropStream(shellID string) {
	if stream := p.streams[shellID]; stream != nil {
		stream.Close()
	}
	delete(p.streams, shellID)
	delete(p.sentSize, shellID)
}

// screens are the screen areas of every Terminal of every tab, by shell, as each tab draws them in the page's area.
func (p *TerminalsPage) screens() map[string]canvas.RectVo {
	screens := map[string]canvas.RectVo{}
	for _, tab := range p.tabs.Tabs() {
		for _, pane := range tab.Layout.Panes(p.area()) {
			screens[pane.ShellID] = pane.Screen
		}
	}
	return screens
}

// syncStreams gives every Terminal of a tab a screen and a stream, reconnects a running shell whose stream ended, and
// drops the screens of terminals that no longer have a tab.
func (p *TerminalsPage) syncStreams() []tea.Cmd {
	for shellID := range p.streams {
		if _, shown := p.tabs.Shell(shellID); !shown {
			p.dropStream(shellID)
		}
	}
	var cmds []tea.Cmd
	for shellID := range p.screens() {
		shell, _ := p.tabs.Shell(shellID)
		stream := p.streams[shellID]
		if stream != nil && (!stream.Ended() || shell.Exited) {
			continue
		}
		cmds = append(cmds, p.startStream(shellID))
	}
	return cmds
}

// startStream gives the terminal a fresh screen at its pane's size and starts following its output.
func (p *TerminalsPage) startStream(shellID string) tea.Cmd {
	area := p.screens()[shellID]
	columns, rows := max(area.Width, 1), max(area.Height, 1)
	if previous := p.streams[shellID]; previous != nil {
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

// syncSizes gives every screen, and every running shell at the Daemon, the size of its pane.
func (p *TerminalsPage) syncSizes() []tea.Cmd {
	var cmds []tea.Cmd
	for shellID, area := range p.screens() {
		size := [2]int{max(area.Width, 1), max(area.Height, 1)}
		stream := p.streams[shellID]
		if stream == nil {
			continue
		}
		stream.Screen().Resize(size[0], size[1])
		if shell, _ := p.tabs.Shell(shellID); shell.Exited || p.sentSize[shellID] == size {
			continue
		}
		p.sentSize[shellID] = size
		proxy := p.shells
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
