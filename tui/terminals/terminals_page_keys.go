package terminals

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

const (
	renameShellTimeout = 5 * time.Second
	noRoomWarning      = "no room to split this terminal"
	exitedWarning      = " has exited"
)

// The hints of the Terminals page, in the order the bottom line shows them.
var (
	hintsTerminals = []page.KeyHintVo{
		{Key: "enter", Label: "type"}, {Key: "[ ]", Label: "switch tab"}, {Key: "v/s", Label: "split"}, {Key: "n", Label: "rename"},
		{Key: "ctrl+t", Label: "new"}, {Key: "ctrl+w", Label: "close"},
	}
	hintsTerminalsEmpty = []page.KeyHintVo{{Key: "ctrl+t", Label: "new"}}
	hintsPlaceChooser   = []page.KeyHintVo{{Key: "enter", Label: "open"}, {Key: "↑↓", Label: "choose"}, {Key: "esc", Label: "cancel"}}
	hintsRenamePrompt   = []page.KeyHintVo{{Key: "enter", Label: "save"}, {Key: "esc", Label: "cancel"}}
	helpTerminals       = []page.KeyHintVo{
		{Key: "enter", Label: "type"}, {Key: "[ ]", Label: "switch tab"}, {Key: "hjkl/←↑↓→", Label: "move"}, {Key: "v", Label: "split side by side"},
		{Key: "s", Label: "split stacked"}, {Key: "n", Label: "rename"}, {Key: "ctrl+t", Label: "new"}, {Key: "ctrl+w", Label: "close tab"},
		page.HintSelectText, page.HintSelectOverMouseProgram,
	}
)

// focusKeys move the focus inside a tab, by the direction they move it.
var focusKeys = map[string]canvas.DirectionVo{
	"h": canvas.DirectionLeft, "left": canvas.DirectionLeft, "l": canvas.DirectionRight, "right": canvas.DirectionRight,
	"k": canvas.DirectionUp, "up": canvas.DirectionUp, "j": canvas.DirectionDown, "down": canvas.DirectionDown,
}

// splitKeys split the Focused Terminal, by the way they split it.
var splitKeys = map[string]SplitDirectionVo{"v": SplitSideBySide, "s": SplitStacked}

// KeyHints are the keys that work right now: the prompt's, the chooser's, the empty page's, or the tabs'.
func (p *TerminalsPage) KeyHints() []page.KeyHintVo {
	switch {
	case p.prompt != nil:
		return hintsRenamePrompt
	case p.chooser != nil:
		return hintsPlaceChooser
	case len(p.tabs.Tabs()) == 0:
		return hintsTerminalsEmpty
	}
	return hintsTerminals
}

// HelpKeys are all keys of the page.
func (p *TerminalsPage) HelpKeys() []page.KeyHintVo { return helpTerminals }

// HandleKey sends every key to the shell while typing; otherwise it drives the prompt, the chooser or the tabs.
func (p *TerminalsPage) HandleKey(key tea.KeyPressMsg) tea.Cmd {
	switch {
	case p.typingID != "":
		if stream := p.streams[p.typingID]; stream != nil {
			stream.Screen().SendKey(key)
		}
		return nil
	case p.prompt != nil:
		return p.handlePromptKey(key)
	case p.chooser != nil:
		return p.handleChooserKey(key)
	}
	if direction, isFocusKey := focusKeys[key.String()]; isFocusKey {
		p.tabs.Neighbour(direction, p.area())
		return nil
	}
	if direction, isSplitKey := splitKeys[key.String()]; isSplitKey {
		return p.split(direction)
	}
	switch key.String() {
	case "[":
		p.tabs.Move(-1)
	case "]":
		p.tabs.Move(1)
	case "ctrl+t":
		return p.openChooser()
	case "ctrl+w":
		if current, found := p.tabs.Current(); found {
			return p.closeTab(current.TabID)
		}
	case "enter":
		if focused, running, cmd := p.runningFocused(); running {
			p.beginTyping(focused.ShellID)
		} else {
			return cmd
		}
	case "n":
		if focused, running, cmd := p.runningFocused(); running {
			p.prompt = NewRenamePromptDomain(focused)
		} else {
			return cmd
		}
	}
	return nil
}

// runningFocused is the Focused Terminal when it is running; an exited one is refused with a warning.
func (p *TerminalsPage) runningFocused() (ShellDto, bool, tea.Cmd) {
	focused, found := p.tabs.Focused()
	switch {
	case !found:
		return ShellDto{}, false, nil
	case focused.Exited:
		return ShellDto{}, false, page.StatusCmd(focused.DisplayName()+exitedWarning, page.LevelWarning)
	}
	return focused, true, nil
}

// openChooser opens the place chooser; a terminal needs a current project that is open, the same rule as starting an
// agent.
func (p *TerminalsPage) openChooser() tea.Cmd {
	if err := p.window.CanStartAgent(); err != nil {
		return page.StatusCmd(err.Error(), page.LevelWarning)
	}
	project, _ := p.window.CurrentProject()
	p.chooser = NewPlaceChooserDomain(project, p.window.Repositories(), p.window.WorktreesOfCurrent())
	return nil
}

// split opens a new Terminal in the Focused Terminal's place, in the half of its area the direction splits off; a split
// that leaves either half too small is refused.
func (p *TerminalsPage) split(direction SplitDirectionVo) tea.Cmd {
	focused, running, cmd := p.runningFocused()
	if !running {
		return cmd
	}
	current, _ := p.tabs.Current()
	screen, fits := current.Layout.CanSplit(focused.ShellID, direction, p.area())
	if !fits {
		return page.StatusCmd(noRoomWarning, page.LevelWarning)
	}
	return p.openShell(OpenShellDto{
		ProjectID: p.projectID, Columns: screen.Width, Rows: screen.Height, SplitOf: &ShellSplitDto{ShellID: focused.ShellID, Direction: direction},
	})
}

func (p *TerminalsPage) handlePromptKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "esc":
		p.prompt = nil
	case "enter":
		name, err := p.prompt.Submit()
		if err != nil {
			return page.StatusCmd(err.Error(), page.LevelWarning)
		}
		proxy, shellID := p.shells, p.prompt.ShellID()
		p.prompt = nil
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), renameShellTimeout)
			defer cancel()
			renamed, err := proxy.RenameShell(ctx, shellID, name)
			return shellRenamedMsg{shell: renamed, err: err}
		}
	default:
		return p.prompt.Type(key)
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
		area := p.area()
		return p.openShell(OpenShellDto{
			ProjectID: p.projectID, WorktreeID: row.WorktreeID, RepositoryPlace: row.RepositoryPlace, Columns: area.Width, Rows: area.Height,
		})
	}
	return nil
}

func (p *TerminalsPage) openShell(request OpenShellDto) tea.Cmd {
	proxy := p.shells
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), openShellTimeout)
		defer cancel()
		shell, err := proxy.OpenShell(ctx, request)
		return shellOpenedMsg{projectID: request.ProjectID, shell: shell, splitOf: request.SplitOf, err: err}
	}
}

// closeTab takes the tab away at once and asks the Daemon to end every Terminal in it. Until the Daemon answers, lists
// that still carry a terminal do not bring it back, so a second ctrl+w can only ever reach another tab.
func (p *TerminalsPage) closeTab(tabID string) tea.Cmd {
	index := slices.IndexFunc(p.tabs.Tabs(), func(tab TerminalTabVo) bool { return tab.TabID == tabID })
	if index < 0 {
		return nil
	}
	shellIDs := p.tabs.Tabs()[index].Layout.ShellIDs()
	if slices.Contains(shellIDs, p.typingID) {
		p.endTyping()
	}
	p.tabs.Remove(tabID)
	proxy := p.shells
	cmds := make([]tea.Cmd, 0, len(shellIDs))
	for _, shellID := range shellIDs {
		p.closing[shellID] = true
		p.dropStream(shellID)
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), closeShellTimeout)
			defer cancel()
			return shellClosedMsg{shellID: shellID, err: proxy.CloseShell(ctx, shellID)}
		})
	}
	return tea.Batch(append(cmds, p.syncSizes()...)...)
}
