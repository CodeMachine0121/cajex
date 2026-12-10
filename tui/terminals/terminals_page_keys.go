package terminals

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
)

// The hints of the Terminals page, in the order the bottom line shows them.
var (
	hintsTerminals      = []page.KeyHintVo{{Key: "ctrl+t", Label: "new"}, {Key: "ctrl+w", Label: "close"}, {Key: "ctrl+←→", Label: "switch tab"}}
	hintsTerminalsEmpty = []page.KeyHintVo{{Key: "ctrl+t", Label: "new"}}
	hintsPlaceChooser   = []page.KeyHintVo{{Key: "enter", Label: "open"}, {Key: "↑↓", Label: "choose"}, {Key: "esc", Label: "cancel"}}
	helpTerminals       = []page.KeyHintVo{{Key: "ctrl+t", Label: "new"}, {Key: "ctrl+w", Label: "close"}, {Key: "ctrl+←→", Label: "switch tab"}, {Key: "alt+←→", Label: "switch tab"}, {Key: "enter", Label: "type"}, page.HintSelectText, page.HintSelectOverMouseProgram}
)

// tabSteps are the keys that move between tabs, by the step they move. Bubble Tea names a key the same in every encoding
// a terminal sends it in (xterm `CSI 1;5D`, rxvt `ESC Od`, the kitty keyboard protocol, with or without the lock
// modifiers), so ctrl+←/→ needs one entry each. Alt+←/→ and alt+b/f are the same move for terminals whose ctrl+arrows
// are taken by the system (macOS Mission Control) or that send ESC b / ESC f for option+arrows (macOS Terminal).
var tabSteps = map[string]int{"ctrl+left": -1, "alt+left": -1, "alt+b": -1, "ctrl+right": 1, "alt+right": 1, "alt+f": 1}

// KeyHints are the keys that work right now: the chooser's, the empty page's, or the tabs'.
func (p *TerminalsPage) KeyHints() []page.KeyHintVo {
	switch {
	case p.chooser != nil:
		return hintsPlaceChooser
	case len(p.tabs.Tabs()) == 0:
		return hintsTerminalsEmpty
	}
	return hintsTerminals
}

// HelpKeys are all keys of the page.
func (p *TerminalsPage) HelpKeys() []page.KeyHintVo { return helpTerminals }

// HandleKey sends every key to the shell while typing; otherwise it drives the chooser or the tabs.
func (p *TerminalsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	if p.typingID != "" {
		if stream := p.streams[p.typingID]; stream != nil {
			stream.Screen().SendKey(key)
		}
		return nil
	}
	if p.chooser != nil {
		return p.handleChooserKey(key)
	}
	if step, isTabKey := tabSteps[key.String()]; isTabKey {
		p.tabs.Move(step)
		return nil
	}
	switch key.String() {
	case "ctrl+t":
		// A terminal needs a current project that is open: the same rule as starting an agent.
		if err := p.window.CanStartAgent(); err != nil {
			return page.StatusCmd(err.Error(), page.LevelWarning)
		}
		project, _ := p.window.CurrentProject()
		p.chooser = NewPlaceChooserDomain(project, p.window.Repositories(), p.window.WorktreesOfCurrent())
	case "ctrl+w":
		if current, found := p.tabs.Current(); found {
			return p.closeShell(current.ShellID)
		}
	case "enter":
		if current, found := p.tabs.Current(); found {
			if current.Exited {
				return page.StatusCmd(current.DisplayName()+" has exited", page.LevelWarning)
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
	proxy, request := p.shells, OpenShellDto{
		ProjectID: p.projectID, WorktreeID: row.WorktreeID, RepositoryPlace: row.RepositoryPlace, Columns: columns, Rows: rows,
	}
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
	proxy := p.shells
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), closeShellTimeout)
		defer cancel()
		return shellClosedMsg{shellID: shellID, err: proxy.CloseShell(ctx, shellID)}
	}
}
