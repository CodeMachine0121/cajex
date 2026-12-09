package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
)

// KeyHints are the keys that work right now: the chooser's, the empty page's, or the tabs'.
func (p *TerminalsPage) KeyHints() []KeyHintVo {
	switch {
	case p.chooser != nil:
		return hintsPlaceChooser
	case len(p.tabs.Tabs()) == 0:
		return hintsTerminalsEmpty
	}
	return hintsTerminals
}

// HelpKeys are all keys of the page.
func (p *TerminalsPage) HelpKeys() []KeyHintVo { return helpTerminals }

// HandleKey sends every key to the shell while typing; otherwise it drives the chooser or the tabs.
func (p *TerminalsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	if p.typingID != "" {
		if stream := p.streams[p.typingID]; stream != nil {
			stream.screen.SendKey(key)
		}
		return nil
	}
	if p.chooser != nil {
		return p.handleChooserKey(key)
	}
	switch key.String() {
	case "ctrl+t":
		// A terminal needs a current project that is open: the same rule as starting an agent.
		if err := p.workspace.CanStartAgent(); err != nil {
			return statusCmd(err.Error(), levelWarning)
		}
		project, _ := p.workspace.CurrentProject()
		p.chooser = NewPlaceChooserDomain(project, p.workspace.WorktreesOfCurrent())
	case "ctrl+w":
		if current, found := p.tabs.Current(); found {
			return p.closeShell(current.ShellID)
		}
	case "ctrl+left":
		p.tabs.Move(-1)
	case "ctrl+right":
		p.tabs.Move(1)
	case "enter":
		if current, found := p.tabs.Current(); found {
			if current.Exited {
				return statusCmd(current.DisplayName()+" has exited", levelWarning)
			}
			p.beginTyping(current.ShellID)
		}
	}
	return nil
}

func (p *TerminalsPage) handleChooserKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "up", "k":
		p.chooser.Move(-1)
	case "down", "j":
		p.chooser.Move(1)
	case "esc":
		p.chooser = nil
	case "enter":
		row := p.chooser.Selected()
		p.chooser = nil
		return p.openShell(row)
	}
	return nil
}

func (p *TerminalsPage) openShell(row PlaceRowVo) tea.Cmd {
	columns, rows := p.shellSize()
	proxy, request := p.cfg.ShellProxy, OpenShellDto{ProjectID: p.projectID, WorktreeID: row.WorktreeID, Columns: columns, Rows: rows}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), openShellTimeout)
		defer cancel()
		shell, err := proxy.OpenShell(ctx, request)
		return shellOpenedMsg{projectID: request.ProjectID, shell: shell, err: err}
	}
}

// closeShell takes the tab away at once and asks the Daemon to end the shell. Until the Daemon answers, lists that still
// carry the terminal do not bring its tab back, so a second ctrl+w can only ever reach another tab.
func (p *TerminalsPage) closeShell(shellID string) tea.Cmd {
	p.closing[shellID] = true
	p.tabs.Remove(shellID)
	p.dropStream(shellID)
	proxy := p.cfg.ShellProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), closeShellTimeout)
		defer cancel()
		return shellClosedMsg{shellID: shellID, err: proxy.CloseShell(ctx, shellID)}
	}
}
