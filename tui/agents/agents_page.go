package agents

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	// countsTimeout is how long one fetch of the lines-changed counts may take.
	countsTimeout    = 2 * time.Second
	sendInputTimeout = 2 * time.Second
	resizeTimeout    = 2 * time.Second
	defaultScreenW   = 80
	defaultScreenH   = 24
)

// Messages of the Agents page.
type (
	// CountsTickMsg asks the page to fetch the lines-changed counts again.
	CountsTickMsg struct{}
	countsMsg     struct {
		counts map[string]window.ChangeCountsVo
	}
	resizeResultMsg struct {
		agentID string
		size    [2]int
		failed  bool
	}
)

// AgentsPage shows every agent of the current project live in its own tile, arranged by who started whom.
type AgentsPage struct {
	proxy          IAgentProxy
	countsInterval time.Duration
	window         *window.WindowDomain
	layout         *TileLayoutDomain
	tabs           *BoardTabsDomain

	width, height int
	visible       bool
	projectID     string
	lastLayout    LayoutVo
	agents        []window.AgentDto // the agents that have a tile or wait in the strip, oldest first

	streams  map[string]*screen.OutputStream
	sentSize map[string][2]int

	mouse screen.MouseSelectionDomain

	focusedID  string
	stripIndex int // -1: no card highlighted
	typingID   string
	closed     map[string]bool
	seenLive   map[string]bool
	openedAt   time.Time

	counts          map[string]window.ChangeCountsVo
	countsAttempted map[string]bool
	countsTicking   bool
}

// NewAgentsPage creates the page over the window's snapshot; the window's clock decides which agents ended before
// the window opened.
func NewAgentsPage(agents IAgentProxy, window *window.WindowDomain, openedAt time.Time, countsInterval time.Duration) *AgentsPage {
	agentsPage := &AgentsPage{
		proxy: agents, countsInterval: countsInterval, window: window, layout: NewTileLayoutDomain(), tabs: NewBoardTabsDomain(),
		width: page.DefaultWidth, height: page.DefaultHeight, openedAt: openedAt, closed: map[string]bool{}, seenLive: map[string]bool{},
	}
	agentsPage.resetForProject("")
	return agentsPage
}

func (p *AgentsPage) Title() string { return "Agents" }

// Show makes the page visible, switches to a targeted Board or agent when asked, and starts the counts refresh.
func (p *AgentsPage) Show(target page.TargetVo) tea.Cmd {
	p.visible = true
	var cmds []tea.Cmd
	if target.AgentID != "" {
		for _, member := range p.window.AgentsOfCurrent() {
			if member.AgentID != target.AgentID {
				continue
			}
			p.tabs.Apply(p.window.BoardsOfCurrent())
			p.tabs.Show(member.BoardID)
			p.focusedID = target.AgentID
			p.stripIndex = -1
			cmd := p.sync()
			if slices.Contains(p.lastLayout.Strip, target.AgentID) && len(p.lastLayout.Tiles) > 0 {
				p.layout.Swap(p.lastLayout.Tiles[0].AgentID, target.AgentID)
				p.focusedID = target.AgentID
				cmd = tea.Batch(cmd, p.sync())
			}
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
			break
		}
	} else if target.SelectBoard {
		if cmd := p.ShowBoard(target.BoardID); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	if !p.countsTicking {
		p.countsTicking = true
		cmds = append(cmds, p.countsTick())
	}
	return tea.Batch(cmds...)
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
	p.stripIndex = -1
	return p.sync()
}

// AddAndShowBoard appends a newly opened Board and shows it at once.
func (p *AgentsPage) AddAndShowBoard(board window.BoardDto) tea.Cmd {
	p.tabs.Apply(p.window.BoardsOfCurrent())
	p.tabs.AddAndShow(board)
	p.stripIndex = -1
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
	p.resetForProject(p.projectID)
}

func (p *AgentsPage) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.width, p.height = msg.Width, msg.Height
		return p.sync()
	case page.SnapshotChangedMsg:
		return p.sync()
	case screen.OutputMsg:
		if stream := p.streams[msg.Stream.ID()]; stream == msg.Stream {
			return stream.Show(msg)
		}
	case screen.OutputEndedMsg:
		if stream := p.streams[msg.Stream.ID()]; stream == msg.Stream {
			stream.End()
		}
	case screen.InputFailedMsg:
		for agentID, stream := range p.streams {
			if stream.Screen() != msg.Screen {
				continue
			}
			name := agentID
			if agent, shown := p.agentByID(agentID); shown {
				name = agent.DisplayName()
			}
			return tea.Batch(page.StatusCmd(msg.Text(name), page.LevelError), msg.Screen.NextInputFailure())
		}
	case CountsTickMsg:
		if !p.visible {
			p.countsTicking = false
			return nil
		}
		return tea.Batch(p.fetchCounts(), p.countsTick())
	case countsMsg:
		for worktreeID, counts := range msg.counts {
			p.counts[worktreeID] = counts
		}
	case screen.SelectionScrollMsg:
		return p.mouse.AutoScroll()
	case resizeResultMsg:
		if msg.failed && p.sentSize[msg.agentID] == msg.size {
			delete(p.sentSize, msg.agentID)
		}
	}
	return nil
}

// resetForProject forgets what belongs to the previous project; the closed tiles and the agents seen live are kept (by agent id) because they are facts about this window.
func (p *AgentsPage) resetForProject(projectID string) {
	for _, stream := range p.streams {
		stream.Close()
	}
	p.projectID = projectID
	p.streams = map[string]*screen.OutputStream{}
	p.sentSize = map[string][2]int{}
	p.counts = map[string]window.ChangeCountsVo{}
	p.countsAttempted = map[string]bool{}
	p.layout = NewTileLayoutDomain()
	p.tabs.Reset()
	p.lastLayout = LayoutVo{}
	p.agents = nil
	p.focusedID, p.typingID, p.stripIndex = "", "", -1
	p.mouse.Reset()
}

// visibleAgents are the shown Board's agents that get a tile or a strip card: not closed, and not agents that had
// ended before the window opened — except agents ended by a Daemon restart or stop (resumable or not), so the
// Developer sees their team after a restart.
func (p *AgentsPage) visibleAgents() []window.AgentDto {
	shownBoard, hasShownBoard := p.tabs.Shown()
	var visible []window.AgentDto
	for _, agent := range p.window.AgentsOfCurrent() {
		if agent.Status != window.AgentStatusExited {
			p.seenLive[agent.AgentID] = true
		}
		if !hasShownBoard || agent.BoardID != shownBoard.ID {
			continue
		}
		endedBefore := agent.Status == window.AgentStatusExited &&
			!p.seenLive[agent.AgentID] &&
			!agent.Resumable &&
			!agent.EndedByRestart() &&
			agent.ExitedAtUnixMilli < p.openedAt.UnixMilli()
		if !p.closed[agent.AgentID] && !endedBefore {
			visible = append(visible, agent)
		}
	}
	return visible
}

func (p *AgentsPage) agentByID(agentID string) (window.AgentDto, bool) {
	index := slices.IndexFunc(p.agents, func(agent window.AgentDto) bool { return agent.AgentID == agentID })
	if index < 0 {
		return window.AgentDto{}, false
	}
	return p.agents[index], true
}

// sync brings the tiles, the streams, the terminal sizes, the focus and the typing in line with the window.
func (p *AgentsPage) sync() tea.Cmd {
	project, _ := p.window.CurrentProject()
	if project.ProjectID != p.projectID {
		p.resetForProject(project.ProjectID)
	}
	p.tabs.Apply(p.window.BoardsOfCurrent())
	p.agents = p.visibleAgents()
	tileAgents := make([]TileAgentVo, 0, len(p.agents))
	for _, agent := range p.agents {
		tileAgents = append(tileAgents, TileAgentVo{AgentID: agent.AgentID, CreatedAtUnixMilli: agent.CreatedAtUnixMilli})
	}
	topRows := 0
	if p.tabs.HasBoards() {
		topRows = boardTabRowHeight
	}
	p.lastLayout = p.layout.Arrange(tileAgents, p.window.Ancestors(), canvas.RectVo{X: 0, Y: topRows, Width: p.width, Height: max(p.height-topRows, 1)})

	var cmds []tea.Cmd
	cmds = append(cmds, p.syncStreams()...)
	cmds = append(cmds, p.syncSizes()...)
	cmds = append(cmds, p.syncFocus()...)
	cmds = append(cmds, p.fetchNewCounts())
	return tea.Batch(cmds...)
}

// syncFocus keeps the focus on the same agent; when it is gone the first tile has it. Typing into an agent that is gone
// or has ended stops.
func (p *AgentsPage) syncFocus() []tea.Cmd {
	if !slices.ContainsFunc(p.lastLayout.Tiles, func(tile TileVo) bool { return tile.AgentID == p.focusedID }) {
		p.focusedID = ""
		if len(p.lastLayout.Tiles) > 0 {
			p.focusedID = p.lastLayout.Tiles[0].AgentID
		}
	}
	if p.stripIndex >= len(p.lastLayout.Strip) {
		p.stripIndex = -1
	}
	if p.typingID == "" {
		return nil
	}
	agent, shown := p.agentByID(p.typingID)
	if shown && agent.Status != window.AgentStatusExited {
		return nil
	}
	name := p.typingID
	if shown {
		name = agent.DisplayName()
	}
	p.endTyping()
	return []tea.Cmd{func() tea.Msg { return page.TypingEndedMsg{Name: name, Reason: "ended"} }}
}

func (p *AgentsPage) Typing() (string, bool) {
	if p.typingID == "" {
		return "", false
	}
	if agent, shown := p.agentByID(p.typingID); shown {
		return agent.DisplayName(), true
	}
	return p.typingID, true
}

// TextCursor is the cursor of the agent being typed into, placed inside its tile's border.
func (p *AgentsPage) TextCursor() (canvas.TextCursorVo, bool) {
	stream := p.streams[p.typingID]
	index := slices.IndexFunc(p.lastLayout.Tiles, func(tile TileVo) bool { return tile.AgentID == p.typingID })
	if stream == nil || index < 0 {
		return canvas.TextCursorVo{}, false
	}
	cursor, active := stream.Screen().Cursor()
	rect := p.lastLayout.Tiles[index].Rect
	position := canvas.CursorPositionVo{Column: rect.X + 1 + cursor.Position.Column, Row: rect.Y + 1 + cursor.Position.Row}
	return canvas.TextCursorVo{Position: position, Hidden: cursor.Hidden}, active
}

func (p *AgentsPage) StopTyping() tea.Cmd {
	p.endTyping()
	return nil
}

func (p *AgentsPage) endTyping() {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.Screen().SetSink(nil)
	}
	p.typingID = ""
}

func (p *AgentsPage) HandlePaste(text string) tea.Cmd {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.Screen().Paste(text)
	}
	return nil
}
