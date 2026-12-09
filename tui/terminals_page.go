package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	openShellTimeout  = 10 * time.Second
	closeShellTimeout = 10 * time.Second
	listShellsTimeout = 3 * time.Second
	// The shell area sits under the tab row, its underline row and one blank row, with one column of margin each side.
	shellAreaTopRows     = 3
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
	shellOutputMsg struct {
		shellID    string
		generation int
		data       []byte
	}
	shellEndedMsg struct {
		shellID    string
		generation int
	}
	shellResizeResultMsg struct {
		shellID string
		size    [2]int
		failed  bool
	}
)

// shellStream is one terminal's screen and the stream of output feeding it.
type shellStream struct {
	screen     *AgentScreenDomain
	cancel     context.CancelFunc
	channel    chan []byte
	generation int
	ended      bool
}

// TerminalsPage shows the Developer's own shells of the current project, one tab each, and types into the current one.
type TerminalsPage struct {
	cfg       Config
	workspace *WorkspaceDomain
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
	mouse    MouseSelectionDomain

	streams    map[string]*shellStream
	generation int
	sentSize   map[string][2]int
	// closing holds the terminals whose close was asked for and not yet answered; their tabs are already gone.
	closing map[string]bool
}

// NewTerminalsPage creates the page over the window's workspace.
func NewTerminalsPage(cfg Config, workspace *WorkspaceDomain) *TerminalsPage {
	return &TerminalsPage{
		cfg: cfg, workspace: workspace, tabs: NewTerminalTabsDomain(), width: defaultWidth, height: defaultHeight - chromeHeight,
		streams: map[string]*shellStream{}, sentSize: map[string][2]int{}, closing: map[string]bool{},
	}
}

func (p *TerminalsPage) Title() string { return "Terminals" }

// shellSize is the size of the shell's screen: the page without the tab row, its underline, a blank row and the margins.
func (p *TerminalsPage) shellSize() (columns, rows int) {
	return max(p.width-shellAreaMarginTotal, 1), max(p.height-shellAreaTopRows, 1)
}

// Show makes the page visible; when the current terminal is running, typing starts at once.
func (p *TerminalsPage) Show(PageTargetVo) tea.Cmd {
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
		stream.cancel()
		stream.screen.Close()
	}
	p.streams = map[string]*shellStream{}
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
	case workspaceChangedMsg:
		return p.followProject()
	case shellsMsg:
		return p.handleShells(msg)
	case shellOpenedMsg:
		return p.handleOpened(msg)
	case shellClosedMsg:
		return p.handleClosed(msg)
	case shellOutputMsg:
		stream := p.streams[msg.shellID]
		if stream == nil || stream.generation != msg.generation {
			return nil
		}
		stream.screen.Write(msg.data)
		return waitForShellOutput(msg.shellID, msg.generation, stream.channel)
	case shellEndedMsg:
		stream := p.streams[msg.shellID]
		if stream == nil || stream.generation != msg.generation {
			return nil
		}
		stream.ended = true
		return p.requestList()
	case selectionScrollMsg:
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
	proxy, projectID := p.cfg.ShellProxy, p.projectID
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
		cmds = append(cmds, statusCmd(typedName+" ended", levelWarning))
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
		return statusCmd(msg.err.Error(), levelError)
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
		return statusCmd(msg.err.Error(), levelError)
	}
	return nil
}

func (p *TerminalsPage) dropStream(shellID string) {
	if stream := p.streams[shellID]; stream != nil {
		stream.cancel()
		stream.screen.Close()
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
		if stream != nil && (!stream.ended || tab.Exited) {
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
		columns, rows = previous.screen.Size()
		previous.cancel()
		previous.screen.Close()
	}
	p.generation++
	generation := p.generation
	ctx, cancel := context.WithCancel(context.Background())
	channel := make(chan []byte, streamBuffer)
	screen := NewAgentScreenDomain(shellID, columns, rows, nil)
	if p.typingID == shellID {
		screen.SetSink(p.sendInput(shellID))
	}
	p.streams[shellID] = &shellStream{screen: screen, cancel: cancel, channel: channel, generation: generation}
	proxy := p.cfg.ShellProxy
	return func() tea.Msg {
		go pumpShellOutput(ctx, proxy, shellID, channel)
		return waitForShellOutput(shellID, generation, channel)()
	}
}

// syncSizes gives every screen, and every running shell at the Daemon, the size of the shell area.
func (p *TerminalsPage) syncSizes() []tea.Cmd {
	columns, rows := p.shellSize()
	size := [2]int{columns, rows}
	var cmds []tea.Cmd
	for _, tab := range p.tabs.Tabs() {
		p.streams[tab.ShellID].screen.Resize(columns, rows)
		if tab.Exited || p.sentSize[tab.ShellID] == size {
			continue
		}
		p.sentSize[tab.ShellID] = size
		proxy, shellID := p.cfg.ShellProxy, tab.ShellID
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), resizeTimeout)
			defer cancel()
			return shellResizeResultMsg{shellID: shellID, size: size, failed: proxy.ResizeShell(ctx, shellID, size[0], size[1]) != nil}
		})
	}
	return cmds
}

func (p *TerminalsPage) sendInput(shellID string) func([]byte) {
	proxy := p.cfg.ShellProxy
	return func(data []byte) {
		ctx, cancel := context.WithTimeout(context.Background(), sendInputTimeout)
		defer cancel()
		_ = proxy.SendShellInput(ctx, shellID, data)
	}
}

// beginTyping sends every key to the terminal's shell.
func (p *TerminalsPage) beginTyping(shellID string) {
	p.endTyping()
	if stream := p.streams[shellID]; stream != nil {
		stream.screen.ScrollToBottom()
		stream.screen.SetSink(p.sendInput(shellID))
	}
	p.typingID = shellID
}

func (p *TerminalsPage) endTyping() {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.screen.SetSink(nil)
	}
	p.typingID = ""
}

func (p *TerminalsPage) Typing() (string, bool) { return p.typingShellName() }

// TextCursor is the cursor of the shell being typed into, placed where its screen is drawn below the tab row.
func (p *TerminalsPage) TextCursor() (CursorPositionVo, bool) {
	stream := p.streams[p.typingID]
	if stream == nil || p.chooser != nil {
		return CursorPositionVo{}, false
	}
	position, shown := stream.screen.Cursor()
	return CursorPositionVo{Column: shellAreaLeftMargin + position.Column, Row: shellAreaTopRows + position.Row}, shown
}

// currentPane is the current terminal's screen where it is drawn below the tab row; false with no terminal or while the
// chooser covers it.
func (p *TerminalsPage) currentPane() (MousePaneVo, bool) {
	current, found := p.tabs.Current()
	if !found || p.chooser != nil {
		return MousePaneVo{}, false
	}
	stream := p.streams[current.ShellID]
	if stream == nil {
		return MousePaneVo{}, false
	}
	columns, rows := stream.screen.Size()
	pane := MousePaneVo{
		ID: current.ShellID, Text: stream.screen, Screen: stream.screen,
		Area: RectVo{X: shellAreaLeftMargin, Y: shellAreaTopRows, Width: columns, Height: rows},
	}
	if !current.Exited {
		pane.Send = p.sendInput(current.ShellID)
	}
	return pane, true
}

// HandleWheel scrolls the current terminal when the wheel turns over its screen, or hands the wheel to its shell when the
// program running there takes the mouse or is on its alternate screen. While a selection is dragged, the wheel scrolls
// the terminal and the selection grows with it.
func (p *TerminalsPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	pane, found := p.currentPane()
	if !found || wheel.Y < pane.Area.Y {
		return nil
	}
	inside := pane.Area.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	input := pane.Screen.Wheel(wheel)
	if len(input) == 0 || pane.Send == nil {
		return nil
	}
	return func() tea.Msg {
		pane.Send(input)
		return nil
	}
}

// HandleMousePress starts selecting text in the current terminal's screen, or hands the press to the program running
// there when it takes the mouse and Shift is not held.
func (p *TerminalsPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	pane, found := p.currentPane()
	if !found || !pane.Area.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(pane, press)
}

// HandleMouseMotion follows a drag that started in the terminal.
func (p *TerminalsPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *TerminalsPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}

func (p *TerminalsPage) StopTyping() tea.Cmd {
	p.endTyping()
	return nil
}

func (p *TerminalsPage) HandlePaste(text string) tea.Cmd {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.screen.Paste(text)
	}
	return nil
}

// RunAction: terminals have no command-palette entries yet.
func (p *TerminalsPage) RunAction(string) (tea.Cmd, bool) { return nil, false }

// pumpShellOutput copies one shell's output into the channel until the stream ends or ctx is cancelled, then closes it.
func pumpShellOutput(ctx context.Context, proxy IShellProxy, shellID string, channel chan<- []byte) {
	defer close(channel)
	_ = proxy.StreamShellOutput(ctx, shellID, func(data []byte) {
		select {
		case channel <- slices.Clone(data):
		case <-ctx.Done():
		}
	})
}

// waitForShellOutput blocks for the next chunk, then takes everything already queued so a burst is one message.
func waitForShellOutput(shellID string, generation int, channel chan []byte) tea.Cmd {
	return func() tea.Msg {
		data, open := <-channel
		if !open {
			return shellEndedMsg{shellID: shellID, generation: generation}
		}
		for {
			select {
			case more, stillOpen := <-channel:
				if !stillOpen {
					return shellOutputMsg{shellID: shellID, generation: generation, data: data}
				}
				data = append(data, more...)
			default:
				return shellOutputMsg{shellID: shellID, generation: generation, data: data}
			}
		}
	}
}
