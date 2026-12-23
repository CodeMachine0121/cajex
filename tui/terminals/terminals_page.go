package terminals

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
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
	shellResizeResultMsg struct {
		shellID string
		size    [2]int
		failed  bool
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
	typingID string
	mouse    screen.MouseSelectionDomain

	streams  map[string]*screen.OutputStream
	sentSize map[string][2]int
	// closing holds the terminals whose close was asked for and not yet answered; their tabs are already gone.
	closing map[string]bool
}

// NewTerminalsPage creates the page over the window's snapshot.
func NewTerminalsPage(shells IShellProxy, window *window.WindowDomain, userHome string) *TerminalsPage {
	return &TerminalsPage{
		shells: shells, userHome: userHome, window: window, tabs: NewTerminalTabsDomain(), width: page.DefaultWidth, height: page.DefaultHeight,
		streams: map[string]*screen.OutputStream{}, sentSize: map[string][2]int{}, closing: map[string]bool{},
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
	case screen.OutputMsg:
		if stream := p.streams[msg.Stream.ID()]; stream == msg.Stream {
			return stream.Show(msg)
		}
	case screen.InputFailedMsg:
		for shellID, stream := range p.streams {
			if shell, shown := p.tabs.Shell(shellID); shown && stream.Screen() == msg.Screen {
				return tea.Batch(page.StatusCmd(msg.Text(shell.DisplayName()), page.LevelError), msg.Screen.NextInputFailure())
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
	typedName, wasTyping := p.typingShellName()
	p.tabs.Apply(slices.DeleteFunc(slices.Clone(msg.shells), func(shell ShellDto) bool { return p.closing[shell.ShellID] }), msg.tabs)
	if _, shown := p.tabs.Shell(p.promptShellID()); p.prompt != nil && !shown {
		p.prompt = nil
	}
	cmds := p.syncStreams()
	cmds = append(cmds, p.syncSizes()...)
	if wasTyping && !p.typingStillPossible() {
		p.endTyping()
		cmds = append(cmds, page.StatusCmd(typedName+" ended", page.LevelWarning))
	}
	return tea.Batch(cmds...)
}

// promptShellID is the Terminal the rename prompt is for; empty with no prompt.
func (p *TerminalsPage) promptShellID() string {
	if p.prompt == nil {
		return ""
	}
	return p.prompt.ShellID()
}

// typingShellName is the name of the terminal being typed into, when there is one.
func (p *TerminalsPage) typingShellName() (string, bool) {
	shell, found := p.tabs.Shell(p.typingID)
	if p.typingID == "" || !found {
		return "", false
	}
	return shell.DisplayName(), true
}

// typingStillPossible is false once the terminal being typed into is gone or has exited.
func (p *TerminalsPage) typingStillPossible() bool {
	shell, found := p.tabs.Shell(p.typingID)
	return found && !shell.Exited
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
	cmds := []tea.Cmd{p.startStream(msg.shell.ShellID)}
	cmds = append(cmds, p.syncSizes()...)
	if p.visible {
		p.beginTyping(msg.shell.ShellID)
	}
	return tea.Batch(cmds...)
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
	delete(p.closing, msg.shellID)
	var refusal *domainerror.Error
	if errors.As(msg.err, &refusal) && refusal.Kind == domainerror.NotFound {
		return nil
	}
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
	if p.prompt != nil {
		p.prompt.Paste(text)
		return nil
	}
	if stream := p.streams[p.typingID]; stream != nil {
		stream.Screen().Paste(text)
	}
	return nil
}

// RunAction: terminals have no command-palette entries yet.
func (p *TerminalsPage) RunAction(string) (tea.Cmd, bool) { return nil, false }
