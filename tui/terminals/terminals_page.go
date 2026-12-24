package terminals

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	openShellTimeout  = 10 * time.Second
	closeShellTimeout = 10 * time.Second
	listShellsTimeout = 3 * time.Second
	// The shell area sits under the tab row, its underline row and one blank row, with one column of margin each side.
	ShellAreaTopRows     = 3
	shellAreaMarginTotal = 2
	shellAreaLeftMargin  = 1
)

// Messages of the Terminals page.
type (
	shellsMsg struct {
		projectID string
		// answered is how many terminals this page had opened or renamed when the list was asked for.
		answered int
		shells   []ShellDto
		tabs     []TerminalTabVo
		err      error
	}
	shellOpenedMsg struct {
		projectID string
		shell     ShellDto
		splitOf   *ShellSplitDto
		err       error
	}
	shellRenamedMsg struct {
		shell ShellDto
		err   error
	}
	shellClosedMsg struct {
		shellID string
		err     error
	}
)

// TerminalsPage shows the Developer's own shells of the current project in tabs, a tab split into several Terminals,
// and types into the Focused Terminal of the current tab.
type TerminalsPage struct {
	shells   IShellProxy
	userHome string
	window   *window.WindowDomain
	tabs     *TerminalTabsDomain
	chooser  *PlaceChooserDomain
	prompt   *RenamePromptDomain

	width, height int
	visible       bool
	projectID     string
	listing       bool
	// answered counts the opens and renames the Daemon answered; a list asked for before the latest one may not carry it
	// yet, so it is asked for again instead of shown.
	answered int
	live     *screen.LiveTerminalsDomain
	mouse    screen.MouseSelectionDomain
}

// NewTerminalsPage creates the page over the window's snapshot.
func NewTerminalsPage(shells IShellProxy, window *window.WindowDomain, userHome string) *TerminalsPage {
	return &TerminalsPage{
		shells: shells, userHome: userHome, window: window, tabs: NewTerminalTabsDomain(), width: page.DefaultWidth, height: page.DefaultHeight,
		live: screen.NewLiveTerminalsDomain(screen.TerminalLinkVo{Follow: shells.StreamShellOutput, Send: shells.SendShellInput, Resize: shells.ResizeShell}),
	}
}

func (p *TerminalsPage) Title() string { return "Terminals" }

// area is where a tab's Terminals are drawn: the page without the tab row, its underline, a blank row and the margins.
func (p *TerminalsPage) area() canvas.RectVo {
	return canvas.RectVo{
		X: shellAreaLeftMargin, Y: ShellAreaTopRows, Width: max(p.width-shellAreaMarginTotal, 1), Height: max(p.height-ShellAreaTopRows, 1),
	}
}

// Show makes the page visible, in navigation: typing starts on enter.
func (p *TerminalsPage) Show(page.TargetVo) tea.Cmd {
	p.visible = true
	return p.followProject()
}

// CapturesInput is true while the rename prompt is open: every key goes to it.
func (p *TerminalsPage) CapturesInput() bool { return p.prompt != nil }

// PopUpOpen is true while the page asks where a new terminal opens.
func (p *TerminalsPage) PopUpOpen() bool { return p.chooser != nil }

// Hide ends typing and closes the chooser and the prompt; the shells keep running in the Daemon.
func (p *TerminalsPage) Hide() tea.Cmd {
	p.visible = false
	p.chooser = nil
	p.prompt = nil
	p.mouse.Reset()
	return p.StopTyping()
}

// Close stops every stream and releases every screen; the shells keep running in the Daemon.
func (p *TerminalsPage) Close() {
	p.forgetShells()
}

// forgetShells drops every tab with its screen and stream; tabs and streams only ever change together.
func (p *TerminalsPage) forgetShells() {
	p.live.Reset()
	p.tabs.Reset()
	p.mouse.Reset()
}

func (p *TerminalsPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		return p.live.Fit(p.shownTerminals())
	case page.SnapshotChangedMsg:
		return p.followProject()
	case shellsMsg:
		return p.handleShells(msg)
	case shellOpenedMsg:
		return p.handleOpened(msg)
	case shellClosedMsg:
		return p.handleClosed(msg)
	case shellRenamedMsg:
		return p.handleRenamed(msg)
	case screen.InputFailedMsg:
		return p.live.ReportInputFailure(msg, func(shellID string) string {
			shell, _ := p.tabs.Shell(shellID)
			return shell.DisplayName()
		})
	case screen.OutputEndedMsg:
		if p.live.Follows(msg.Stream) {
			p.live.Update(msg)
			return p.requestList()
		}
	case screen.SelectionScrollMsg:
		return p.mouse.AutoScroll()
	}
	return p.live.Update(msg)
}

// followProject forgets the old project's terminals when the current project changed, then asks for the list.
func (p *TerminalsPage) followProject() tea.Cmd {
	project, _ := p.window.CurrentProject()
	if project.ProjectID != p.projectID {
		p.forgetShells()
		p.chooser = nil
		p.prompt = nil
		p.listing = false
		p.projectID = project.ProjectID
	}
	if p.chooser != nil {
		p.chooser.Refresh(project, p.window.Repositories(), p.window.WorktreesOfCurrent())
	}
	return p.requestList()
}

// requestList asks the Daemon for the project's terminals, one request at a time.
func (p *TerminalsPage) requestList() tea.Cmd {
	if p.listing || p.projectID == "" {
		return nil
	}
	p.listing = true
	proxy, projectID, answered := p.shells, p.projectID, p.answered
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), listShellsTimeout)
		defer cancel()
		shells, tabs, err := proxy.ListShells(ctx, projectID)
		return shellsMsg{projectID: projectID, answered: answered, shells: shells, tabs: tabs, err: err}
	}
}

func (p *TerminalsPage) handleShells(msg shellsMsg) tea.Cmd {
	p.listing = false
	if msg.projectID != p.projectID || msg.err != nil {
		return nil
	}
	if msg.answered != p.answered {
		// The list was asked for before an open or a rename came back, and could drop or rename what it did.
		return p.requestList()
	}
	typedName, _ := p.Typing()
	p.tabs.Apply(msg.shells, msg.tabs)
	if _, shown := p.tabs.Shell(p.promptShellID()); p.prompt != nil && !shown {
		p.prompt = nil
	}
	return p.live.Follow(p.shownTerminals(), func(string) tea.Cmd { return page.StatusCmd(typedName+" ended", page.LevelWarning) })
}

// promptShellID is the Terminal the rename prompt is for; empty with no prompt.
func (p *TerminalsPage) promptShellID() string {
	if p.prompt == nil {
		return ""
	}
	return p.prompt.ShellID()
}

// handleOpened shows a new Terminal, in its own tab or in the half of the one it split, and types into it.
func (p *TerminalsPage) handleOpened(msg shellOpenedMsg) tea.Cmd {
	if msg.err != nil {
		return page.StatusCmd(msg.err.Error(), page.LevelError)
	}
	if msg.projectID != p.projectID {
		return nil
	}
	p.answered++
	p.tabs.Add(msg.shell, msg.splitOf)
	opened, _ := p.tabs.PaneOf(msg.shell.ShellID, p.area())
	cmd := tea.Batch(p.live.Start(p.liveTerminal(opened)), p.live.Fit(p.shownTerminals()))
	if p.visible {
		p.live.BeginTyping(msg.shell.ShellID)
	}
	return cmd
}

// handleRenamed shows the Terminal's new name, or why the Daemon refused it (the old name stays).
func (p *TerminalsPage) handleRenamed(msg shellRenamedMsg) tea.Cmd {
	if msg.err != nil {
		return page.StatusCmd(msg.err.Error(), page.LevelError)
	}
	p.answered++
	p.tabs.Update(msg.shell)
	return nil
}

// handleClosed hears the Daemon's answer to a close; the tab went at once, so only a refusal needs saying (the next list
// brings the tab back when the terminal is still there). A terminal the Daemon no longer has (it ended by itself in a
// split meanwhile) is closed as asked.
func (p *TerminalsPage) handleClosed(msg shellClosedMsg) tea.Cmd {
	p.tabs.CloseAnswered(msg.shellID)
	var refusal *domainerror.Error
	if errors.As(msg.err, &refusal) && refusal.Kind == domainerror.NotFound {
		return nil
	}
	if msg.err != nil {
		return page.StatusCmd(msg.err.Error(), page.LevelError)
	}
	return nil
}

// Typing is the name of the Terminal being typed into, when there is one.
func (p *TerminalsPage) Typing() (string, bool) {
	shell, found := p.tabs.Shell(p.live.TypingID())
	return shell.DisplayName(), found
}

func (p *TerminalsPage) StopTyping() tea.Cmd {
	p.live.EndTyping()
	return nil
}

func (p *TerminalsPage) HandlePaste(text string) tea.Cmd {
	if p.prompt != nil {
		p.prompt.Paste(text)
		return nil
	}
	p.live.Paste(text)
	return nil
}

// shownTerminals are the Terminals of every tab, each in the area its own tab draws it in.
func (p *TerminalsPage) shownTerminals() []screen.LiveTerminalVo {
	var shown []screen.LiveTerminalVo
	for _, tab := range p.tabs.Tabs() {
		for _, pane := range tab.Layout.Panes(p.area()) {
			shown = append(shown, p.liveTerminal(pane))
		}
	}
	return shown
}

// liveTerminal is the Terminal of a pane, in the pane's screen area.
func (p *TerminalsPage) liveTerminal(pane PaneVo) screen.LiveTerminalVo {
	terminal := screen.LiveTerminalVo{ID: pane.ShellID, Area: pane.Screen, State: screen.LiveRunning}
	if shell, _ := p.tabs.Shell(pane.ShellID); shell.Exited {
		terminal.State = screen.LiveEnded
	}
	return terminal
}

// RunAction: terminals have no command-palette entries yet.
func (p *TerminalsPage) RunAction(string) (tea.Cmd, bool) { return nil, false }
