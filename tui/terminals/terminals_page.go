package terminals

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

const (
	sendInputTimeout  = 2 * time.Second
	resizeTimeout     = 2 * time.Second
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
		shells    []ShellDto
		err       error
	}
	shellOpenedMsg struct {
		projectID string
		shell     ShellDto
		err       error
	}
	shellClosedMsg struct {
		shellID string
		err     error
	}
	shellResizeResultMsg struct {
		shellID string
		size    [2]int
		failed  bool
	}
)

// TerminalsPage shows the Developer's own shells of the current project, one tab each, and types into the current one.
type TerminalsPage struct {
	shells    IShellProxy
	userHome  string
	workspace *workspace.WorkspaceDomain
	tabs      *TerminalTabsDomain
	chooser   *PlaceChooserDomain

	width, height int
	visible       bool
	projectID     string
	listing       bool
	// arriving is true from Show until the first list of terminals came back, so a page opened before the tabs were
	// known still starts typing into the current shell.
	arriving bool
	typingID string
	mouse    screen.MouseSelectionDomain

	streams  map[string]*screen.OutputStream
	sentSize map[string][2]int
	// closing holds the terminals whose close was asked for and not yet answered; their tabs are already gone.
	closing map[string]bool
}

// NewTerminalsPage creates the page over the window's workspace.
func NewTerminalsPage(shells IShellProxy, workspace *workspace.WorkspaceDomain, userHome string) *TerminalsPage {
	return &TerminalsPage{
		shells: shells, userHome: userHome, workspace: workspace, tabs: NewTerminalTabsDomain(), width: page.DefaultWidth, height: page.DefaultHeight,
		streams: map[string]*screen.OutputStream{}, sentSize: map[string][2]int{}, closing: map[string]bool{},
	}
}

func (p *TerminalsPage) Title() string { return "Terminals" }

// shellSize is the size of the shell's screen: the page without the tab row, its underline, a blank row and the margins.
func (p *TerminalsPage) shellSize() (columns, rows int) {
	return max(p.width-shellAreaMarginTotal, 1), max(p.height-ShellAreaTopRows, 1)
}

// Show makes the page visible; when the current terminal is running, typing starts at once.
func (p *TerminalsPage) Show(page.TargetVo) tea.Cmd {
	p.visible = true
	cmd := p.followProject()
	if current, found := p.tabs.Current(); found && !current.Exited {
		p.beginTyping(current.ShellID)
	} else if !found {
		p.arriving = true
	}
	return cmd
}

// Hide ends typing and closes the chooser; the shells keep running in the Daemon.
func (p *TerminalsPage) Hide() tea.Cmd {
	p.visible = false
	p.arriving = false
	p.chooser = nil
	p.mouse.Reset()
	return p.StopTyping()
}

// Close stops every stream and releases every screen; the shells keep running in the Daemon.
func (p *TerminalsPage) Close() {
	p.forgetShells()
}

// forgetShells drops every tab with its screen and stream; tabs and streams only ever change together.
func (p *TerminalsPage) forgetShells() {
	for _, stream := range p.streams {
		stream.Close()
	}
	p.streams = map[string]*screen.OutputStream{}
	p.sentSize = map[string][2]int{}
	p.closing = map[string]bool{}
	p.tabs.Reset()
	p.typingID = ""
	p.mouse.Reset()
}

func (p *TerminalsPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		return tea.Batch(p.syncSizes()...)
	case page.WorkspaceChangedMsg:
		return p.followProject()
	case shellsMsg:
		return p.handleShells(msg)
	case shellOpenedMsg:
		return p.handleOpened(msg)
	case shellClosedMsg:
		return p.handleClosed(msg)
	case screen.OutputMsg:
		if stream := p.streams[msg.Stream.ID()]; stream == msg.Stream {
			return stream.Show(msg)
		}
	case screen.InputFailedMsg:
		for _, tab := range p.tabs.Tabs() {
			if stream := p.streams[tab.ShellID]; stream != nil && stream.Screen() == msg.Screen {
				return tea.Batch(page.StatusCmd(msg.Text(tab.DisplayName()), page.LevelError), msg.Screen.NextInputFailure())
			}
		}
	case screen.OutputEndedMsg:
		if stream := p.streams[msg.Stream.ID()]; stream == msg.Stream {
			stream.End()
			return p.requestList()
		}
	case screen.SelectionScrollMsg:
		return p.mouse.AutoScroll()
	case shellResizeResultMsg:
		if msg.failed && p.sentSize[msg.shellID] == msg.size {
			delete(p.sentSize, msg.shellID)
		}
	}
	return nil
}

// followProject forgets the old project's terminals when the current project changed, then asks for the list.
func (p *TerminalsPage) followProject() tea.Cmd {
	project, _ := p.workspace.CurrentProject()
	if project.ProjectID != p.projectID {
		p.forgetShells()
		p.chooser = nil
		p.listing = false
		p.projectID = project.ProjectID
	}
	if p.chooser != nil {
		p.chooser.Refresh(project, p.workspace.WorktreesOfCurrent())
	}
	return p.requestList()
}

// requestList asks the Daemon for the project's terminals, one request at a time.
func (p *TerminalsPage) requestList() tea.Cmd {
	if p.listing || p.projectID == "" {
		return nil
	}
	p.listing = true
	proxy, projectID := p.shells, p.projectID
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), listShellsTimeout)
		defer cancel()
		shells, err := proxy.ListShells(ctx, projectID)
		return shellsMsg{projectID: projectID, shells: shells, err: err}
	}
}

func (p *TerminalsPage) handleShells(msg shellsMsg) tea.Cmd {
	p.listing = false
	if msg.projectID != p.projectID || msg.err != nil {
		return nil
	}
	typedName, wasTyping := p.typingShellName()
	p.tabs.Apply(slices.DeleteFunc(slices.Clone(msg.shells), func(shell ShellDto) bool { return p.closing[shell.ShellID] }))
	cmds := p.syncStreams()
	cmds = append(cmds, p.syncSizes()...)
	if p.arriving && p.visible {
		p.arriving = false
		if current, found := p.tabs.Current(); found && !current.Exited {
			p.beginTyping(current.ShellID)
		}
	}
	if wasTyping && !p.typingStillPossible() {
		p.endTyping()
		cmds = append(cmds, page.StatusCmd(typedName+" ended", page.LevelWarning))
	}
	return tea.Batch(cmds...)
}

// typingShellName is the name of the terminal being typed into, when there is one.
func (p *TerminalsPage) typingShellName() (string, bool) {
	index := slices.IndexFunc(p.tabs.Tabs(), func(tab ShellDto) bool { return tab.ShellID == p.typingID })
	if index < 0 {
		return "", false
	}
	return p.tabs.Tabs()[index].DisplayName(), true
}

// typingStillPossible is false once the terminal being typed into is gone or has exited.
func (p *TerminalsPage) typingStillPossible() bool {
	index := slices.IndexFunc(p.tabs.Tabs(), func(tab ShellDto) bool { return tab.ShellID == p.typingID })
	return index >= 0 && !p.tabs.Tabs()[index].Exited
}

func (p *TerminalsPage) handleOpened(msg shellOpenedMsg) tea.Cmd {
	if msg.err != nil {
		return page.StatusCmd(msg.err.Error(), page.LevelError)
	}
	if msg.projectID != p.projectID {
		return nil
	}
	p.tabs.Add(msg.shell)
	cmd := p.startStream(msg.shell.ShellID)
	columns, rows := p.shellSize()
	p.sentSize[msg.shell.ShellID] = [2]int{columns, rows}
	if p.visible {
		p.beginTyping(msg.shell.ShellID)
	}
	return cmd
}

// handleClosed hears the Daemon's answer to a close; the tab went at once, so only a refusal needs saying (the next list
// brings the tab back when the terminal is still there).
func (p *TerminalsPage) handleClosed(msg shellClosedMsg) tea.Cmd {
	delete(p.closing, msg.shellID)
	if msg.err != nil {
		return page.StatusCmd(msg.err.Error(), page.LevelError)
	}
	return nil
}

// beginTyping sends every key to the terminal's shell.
func (p *TerminalsPage) beginTyping(shellID string) {
	p.endTyping()
	if stream := p.streams[shellID]; stream != nil {
		stream.Screen().ScrollToBottom()
		stream.Screen().SetSink(p.sendInput(shellID))
	}
	p.typingID = shellID
}

func (p *TerminalsPage) endTyping() {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.Screen().SetSink(nil)
	}
	p.typingID = ""
}

func (p *TerminalsPage) Typing() (string, bool) { return p.typingShellName() }

func (p *TerminalsPage) StopTyping() tea.Cmd {
	p.endTyping()
	return nil
}

func (p *TerminalsPage) HandlePaste(text string) tea.Cmd {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.Screen().Paste(text)
	}
	return nil
}

// RunAction: terminals have no command-palette entries yet.
func (p *TerminalsPage) RunAction(string) (tea.Cmd, bool) { return nil, false }
