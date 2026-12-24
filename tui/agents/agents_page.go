package agents

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// AgentsPage shows every agent of the current project live in its own tile, arranged by who started whom.
type AgentsPage struct {
	proxy  IAgentProxy
	window *window.WindowDomain
	tabs   *BoardTabsDomain
	shown  *ShownAgentsDomain
	layout *TileLayoutDomain
	live   *screen.LiveTerminalsDomain
	focus  *TileFocusDomain
	counts *LineCountsDomain
	mouse  screen.MouseSelectionDomain
	// pause holds back the keys that were on their way to the focused agent when its tile closed.
	pause *page.KeyPauseDomain

	width, height int
	visible       bool
	lastLayout    LayoutVo
}

// NewAgentsPage creates the page over the window's snapshot; openedAt, by the window's clock, decides which agents ended
// before the window opened. The page begins the pause when the focused tile closes by itself.
func NewAgentsPage(agents IAgentProxy, window *window.WindowDomain, openedAt time.Time, countsInterval time.Duration, pause *page.KeyPauseDomain) *AgentsPage {
	tabs := NewBoardTabsDomain()
	return &AgentsPage{
		proxy: agents, window: window, width: page.DefaultWidth, height: page.DefaultHeight,
		tabs: tabs, shown: NewShownAgentsDomain(window, tabs, openedAt), layout: NewTileLayoutDomain(),
		live:  screen.NewLiveTerminalsDomain(screen.TerminalLinkVo{Follow: agents.StreamOutput, Send: agents.SendInput, Resize: agents.ResizeAgent}),
		focus: NewTileFocusDomain(), counts: NewLineCountsDomain(agents, countsInterval), pause: pause,
	}
}

func (p *AgentsPage) Title() string { return "Agents" }

// Show makes the page visible, goes to a targeted Board or agent when asked, and starts the counts refresh. An agent
// without a tile takes the focused one; a zoomed page stays zoomed.
func (p *AgentsPage) Show(target page.TargetVo) tea.Cmd {
	p.visible = true
	var show tea.Cmd
	if member, found := p.window.AgentOfCurrent(target.AgentID); found {
		p.tabs.Apply(p.window.BoardsOfCurrent())
		p.tabs.Show(member.BoardID)
		p.follow()
		if _, isShown := p.shown.ByID(member.AgentID); isShown {
			p.layout.BringIn(member.AgentID, p.focus.AgentID(), p.shown.TileAgents(), p.window.Parents(), p.tabs.AreaBelow(p.width, p.height))
			p.focus.On(member.AgentID)
		}
		show = p.sync()
	} else if target.AgentID == "" && target.BoardID != "" {
		show = p.ShowBoard(target.BoardID)
	}
	return tea.Batch(show, p.counts.Start())
}

// AgentChoices are the agents the Developer can go to: those of the shown Board first.
func (p *AgentsPage) AgentChoices() []window.AgentChoiceDto {
	return p.shown.Choices(p.focus.AgentID(), p.lastLayout)
}

// ShownBoard returns the Board currently shown on the Agents Page.
func (p *AgentsPage) ShownBoard() (window.BoardDto, bool) {
	return p.tabs.Shown()
}

// ShowBoard switches the Agents Page to the Board with boardID.
func (p *AgentsPage) ShowBoard(boardID string) tea.Cmd {
	p.tabs.Apply(p.window.BoardsOfCurrent())
	if !p.tabs.Show(boardID) {
		return nil
	}
	return p.sync()
}

// AddAndShowBoard appends a newly opened Board and shows it at once.
func (p *AgentsPage) AddAndShowBoard(board window.BoardDto) tea.Cmd {
	p.tabs.Apply(p.window.BoardsOfCurrent())
	p.tabs.AddAndShow(board)
	return p.sync()
}

// Hide ends typing; the screens keep updating so the page is current when it comes back.
func (p *AgentsPage) Hide() tea.Cmd {
	p.visible = false
	p.mouse.Reset()
	return p.StopTyping()
}

// Close stops every stream and releases every screen.
func (p *AgentsPage) Close() {
	p.forgetProject()
}

func (p *AgentsPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		return p.sync()
	case page.SnapshotChangedMsg:
		focusedID, projectID := p.focus.AgentID(), p.shown.ProjectID()
		cmd := p.sync()
		// When a refresh closed the focused tile, another agent has the focus: a key that was on its way must not stop it. A
		// project that is still there was left by the Developer.
		wasProjectLeft := projectID != p.shown.ProjectID() && p.window.HasProject(projectID)
		if p.visible && focusedID != "" && focusedID != p.focus.AgentID() && !wasProjectLeft {
			p.pause.Begin()
		}
		return cmd
	case screen.InputFailedMsg:
		return p.live.ReportInputFailure(msg, p.shown.NameOf)
	case CountsTickMsg:
		if !p.visible {
			p.counts.Stop()
			return nil
		}
		return p.counts.Refresh(p.shown.ProjectID(), p.shown.WorktreeIDs())
	case stopFailedMsg:
		p.shown.ForgetStop(msg.agentID)
		return func() tea.Msg { return page.ActionFailedMsg{Err: msg.err} }
	case countsMsg:
		p.counts.Take(msg.counts)
	case screen.SelectionScrollMsg:
		return p.mouse.AutoScroll()
	}
	return p.live.Update(msg)
}

// forgetProject drops what belongs to the previous project.
func (p *AgentsPage) forgetProject() {
	p.live.Reset()
	p.counts.Forget()
	p.layout = NewTileLayoutDomain()
	p.lastLayout = LayoutVo{}
	p.focus = NewTileFocusDomain()
	p.mouse.Reset()
}

// follow takes over the agents the window shows now.
func (p *AgentsPage) follow() {
	if switched := p.shown.Follow(); switched {
		p.forgetProject()
	}
}

// sync brings the tiles, their terminals, the focus and the counts in line with the window.
func (p *AgentsPage) sync() tea.Cmd {
	p.follow()
	p.lastLayout = p.layout.Arrange(p.shown.TileAgents(), p.window.Parents(), p.tabs.AreaBelow(p.width, p.height), p.focus.AgentID())
	terminals := p.live.Follow(p.shown.Terminals(p.lastLayout), p.shown.TypingEnded)
	p.focus.KeepIn(p.lastLayout)
	return tea.Batch(terminals, p.counts.AskForNew(p.shown.ProjectID(), p.shown.WorktreeIDs()))
}

func (p *AgentsPage) Typing() (string, bool) {
	if p.live.TypingID() == "" {
		return "", false
	}
	return p.shown.NameOf(p.live.TypingID()), true
}

// TextCursor is the cursor of the agent being typed into, placed inside its tile's border.
func (p *AgentsPage) TextCursor() (canvas.TextCursorVo, bool) {
	index := p.lastLayout.IndexOf(p.live.TypingID())
	if index < 0 {
		return canvas.TextCursorVo{}, false
	}
	return p.live.TextCursor(p.lastLayout.Tiles[index].ScreenArea())
}

func (p *AgentsPage) StopTyping() tea.Cmd {
	p.live.EndTyping()
	return nil
}

func (p *AgentsPage) HandlePaste(text string) tea.Cmd {
	p.live.Paste(text)
	return nil
}
