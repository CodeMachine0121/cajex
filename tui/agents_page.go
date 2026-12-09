package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

const (
	streamBuffer     = 64
	sendInputTimeout = 2 * time.Second
	resizeTimeout    = 2 * time.Second
	defaultScreenW   = 80
	defaultScreenH   = 24
)

// Messages of the Agents page.
type (
	screenOutputMsg struct {
		agentID    string
		generation int
		data       []byte
	}
	screenEndedMsg struct {
		agentID    string
		generation int
	}
	countsTickMsg   struct{}
	countsMsg       struct{ counts map[string]ChangeCountsVo }
	resizeResultMsg struct {
		agentID string
		size    [2]int
		failed  bool
	}
)

// agentStream is one agent's screen and the stream of output feeding it.
type agentStream struct {
	screen     *AgentScreenDomain
	cancel     context.CancelFunc
	channel    chan []byte
	generation int
	ended      bool
}

// AgentsPage shows every agent of the current project live in its own tile, arranged by who started whom.
type AgentsPage struct {
	cfg       Config
	workspace *WorkspaceDomain
	layout    *TileLayoutDomain

	width, height int
	visible       bool
	projectID     string
	lastLayout    LayoutVo
	agents        []AgentDto // the agents that have a tile or wait in the strip, oldest first

	streams    map[string]*agentStream
	generation int
	sentSize   map[string][2]int

	mouse MouseSelectionDomain

	focusedID  string
	stripIndex int // -1: no card highlighted
	typingID   string
	closed     map[string]bool
	seenLive   map[string]bool
	openedAt   time.Time

	counts          map[string]ChangeCountsVo
	countsAttempted map[string]bool
	countsTicking   bool
}

// NewAgentsPage creates the page over the window's workspace; the window's clock decides which agents ended before
// the window opened.
func NewAgentsPage(cfg Config, workspace *WorkspaceDomain) *AgentsPage {
	page := &AgentsPage{cfg: cfg, workspace: workspace, layout: NewTileLayoutDomain(), width: defaultWidth, height: defaultHeight - chromeHeight, openedAt: cfg.Clock(), closed: map[string]bool{}, seenLive: map[string]bool{}}
	page.resetForProject("")
	return page
}

func (p *AgentsPage) Title() string { return "Agents" }

// Show makes the page visible and starts the counts refresh.
func (p *AgentsPage) Show(PageTargetVo) tea.Cmd {
	p.visible = true
	if p.countsTicking {
		return nil
	}
	p.countsTicking = true
	return p.countsTick()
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
	case workspaceChangedMsg:
		return p.sync()
	case screenOutputMsg:
		stream := p.streams[msg.agentID]
		if stream == nil || stream.generation != msg.generation {
			return nil
		}
		stream.screen.Write(msg.data)
		return waitForOutput(msg.agentID, msg.generation, stream.channel)
	case screenEndedMsg:
		if stream := p.streams[msg.agentID]; stream != nil && stream.generation == msg.generation {
			stream.ended = true
		}
	case countsTickMsg:
		if !p.visible {
			p.countsTicking = false
			return nil
		}
		return tea.Batch(p.fetchCounts(), p.countsTick())
	case countsMsg:
		for worktreeID, counts := range msg.counts {
			p.counts[worktreeID] = counts
		}
	case selectionScrollMsg:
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
		stream.cancel()
		stream.screen.Close()
	}
	p.projectID = projectID
	p.streams = map[string]*agentStream{}
	p.sentSize = map[string][2]int{}
	p.counts = map[string]ChangeCountsVo{}
	p.countsAttempted = map[string]bool{}
	p.layout = NewTileLayoutDomain()
	p.lastLayout = LayoutVo{}
	p.agents = nil
	p.focusedID, p.typingID, p.stripIndex = "", "", -1
	p.mouse.Reset()
}

// visibleAgents are the current project's agents that get a tile or a strip card: not closed, and not agents that had
// ended before the window opened.
func (p *AgentsPage) visibleAgents() []AgentDto {
	var visible []AgentDto
	for _, agent := range p.workspace.AgentsOfCurrent() {
		if agent.Status != AgentStatusExited {
			p.seenLive[agent.AgentID] = true
		}
		endedBefore := agent.Status == AgentStatusExited && !p.seenLive[agent.AgentID] && agent.ExitedAtUnixMilli < p.openedAt.UnixMilli()
		if !p.closed[agent.AgentID] && !endedBefore {
			visible = append(visible, agent)
		}
	}
	return visible
}

func (p *AgentsPage) agentByID(agentID string) (AgentDto, bool) {
	index := slices.IndexFunc(p.agents, func(agent AgentDto) bool { return agent.AgentID == agentID })
	if index < 0 {
		return AgentDto{}, false
	}
	return p.agents[index], true
}

// sync brings the tiles, the streams, the terminal sizes, the focus and the typing in line with the workspace.
func (p *AgentsPage) sync() tea.Cmd {
	project, _ := p.workspace.CurrentProject()
	if project.ProjectID != p.projectID {
		p.resetForProject(project.ProjectID)
	}
	p.agents = p.visibleAgents()
	tileAgents := make([]TileAgentVo, 0, len(p.agents))
	for _, agent := range p.agents {
		tileAgents = append(tileAgents, TileAgentVo{AgentID: agent.AgentID, CreatedAtUnixMilli: agent.CreatedAtUnixMilli})
	}
	p.lastLayout = p.layout.Arrange(tileAgents, p.workspace.Ancestors(), RectVo{Width: p.width, Height: p.height})

	var cmds []tea.Cmd
	cmds = append(cmds, p.syncStreams()...)
	cmds = append(cmds, p.syncSizes()...)
	cmds = append(cmds, p.syncFocus()...)
	cmds = append(cmds, p.fetchNewCounts())
	return tea.Batch(cmds...)
}

// syncStreams gives every agent that has a tile or a card a screen and a stream, reconnects a live agent whose stream
// ended, and drops the screens of agents that are no longer shown.
func (p *AgentsPage) syncStreams() []tea.Cmd {
	var cmds []tea.Cmd
	for agentID, stream := range p.streams {
		if _, shown := p.agentByID(agentID); !shown {
			stream.cancel()
			stream.screen.Close()
			delete(p.streams, agentID)
			delete(p.sentSize, agentID)
		}
	}
	for _, agent := range p.agents {
		stream := p.streams[agent.AgentID]
		reconnect := stream != nil && stream.ended && agent.Status != AgentStatusExited
		if stream != nil && !reconnect {
			continue
		}
		width, height := defaultScreenW, defaultScreenH
		if stream != nil {
			width, height = stream.screen.Size()
			stream.screen.Close()
		}
		cmds = append(cmds, p.startStream(agent.AgentID, width, height))
	}
	return cmds
}

func (p *AgentsPage) startStream(agentID string, width, height int) tea.Cmd {
	p.generation++
	generation := p.generation
	ctx, cancel := context.WithCancel(context.Background())
	channel := make(chan []byte, streamBuffer)
	screen := NewAgentScreenDomain(agentID, width, height, nil)
	if p.typingID == agentID {
		screen.SetSink(p.sendInput(agentID))
	}
	if previous := p.streams[agentID]; previous != nil {
		previous.cancel()
	}
	p.streams[agentID] = &agentStream{screen: screen, cancel: cancel, channel: channel, generation: generation}
	daemon := p.cfg.DaemonProxy
	return func() tea.Msg {
		go pumpOutput(ctx, daemon, agentID, channel)
		return waitForOutput(agentID, generation, channel)()
	}
}

// syncSizes resizes every tiled agent's screen, and its terminal at the Daemon, to the inside of its tile.
func (p *AgentsPage) syncSizes() []tea.Cmd {
	var cmds []tea.Cmd
	for _, tile := range p.lastLayout.Tiles {
		stream := p.streams[tile.AgentID]
		if stream == nil {
			continue
		}
		agent, _ := p.agentByID(tile.AgentID)
		size := [2]int{max(tile.Rect.Width-2, 1), max(tile.Rect.Height-2, 1)}
		stream.screen.Resize(size[0], size[1])
		if agent.Status == AgentStatusExited || agent.Status == AgentStatusQueued || p.sentSize[tile.AgentID] == size {
			continue
		}
		p.sentSize[tile.AgentID] = size
		daemon, agentID := p.cfg.DaemonProxy, tile.AgentID
		cmds = append(cmds, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), resizeTimeout)
			defer cancel()
			return resizeResultMsg{agentID: agentID, size: size, failed: daemon.ResizeAgent(ctx, agentID, size[0], size[1]) != nil}
		})
	}
	return cmds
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
	if shown && agent.Status != AgentStatusExited {
		return nil
	}
	name := p.typingID
	if shown {
		name = agent.DisplayName()
	}
	p.endTyping()
	return []tea.Cmd{func() tea.Msg { return typingEndedMsg{name: name, reason: "ended"} }}
}

// countsTick schedules the next refresh of the lines-changed counts.
func (p *AgentsPage) countsTick() tea.Cmd {
	return tea.Tick(p.cfg.CountsInterval, func(time.Time) tea.Msg { return countsTickMsg{} })
}

func (p *AgentsPage) worktreeIDs() []string {
	var ids []string
	for _, agent := range p.agents {
		if worktree, found := p.workspace.WorktreeOf(agent); found && !slices.Contains(ids, worktree.WorktreeID) {
			ids = append(ids, worktree.WorktreeID)
		}
	}
	return ids
}

func (p *AgentsPage) fetchCounts() tea.Cmd {
	ids := p.worktreeIDs()
	if len(ids) == 0 {
		return nil
	}
	daemon := p.cfg.DaemonProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()
		counts, err := daemon.ChangeCounts(ctx, ids)
		if err != nil {
			return nil
		}
		return countsMsg{counts: counts}
	}
}

// fetchNewCounts asks at once for the worktrees whose counts were never asked for, so a new tile does not wait for the
// next tick.
func (p *AgentsPage) fetchNewCounts() tea.Cmd {
	fresh := false
	for _, id := range p.worktreeIDs() {
		if !p.countsAttempted[id] {
			p.countsAttempted[id] = true
			fresh = true
		}
	}
	if !fresh {
		return nil
	}
	return p.fetchCounts()
}

func (p *AgentsPage) sendInput(agentID string) func([]byte) {
	daemon := p.cfg.DaemonProxy
	return func(data []byte) {
		ctx, cancel := context.WithTimeout(context.Background(), sendInputTimeout)
		defer cancel()
		_ = daemon.SendInput(ctx, agentID, data)
	}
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
func (p *AgentsPage) TextCursor() (CursorPositionVo, bool) {
	stream := p.streams[p.typingID]
	index := slices.IndexFunc(p.lastLayout.Tiles, func(tile TileVo) bool { return tile.AgentID == p.typingID })
	if stream == nil || index < 0 {
		return CursorPositionVo{}, false
	}
	position, shown := stream.screen.Cursor()
	rect := p.lastLayout.Tiles[index].Rect
	return CursorPositionVo{Column: rect.X + 1 + position.Column, Row: rect.Y + 1 + position.Row}, shown
}

func (p *AgentsPage) StopTyping() tea.Cmd {
	p.endTyping()
	return nil
}

func (p *AgentsPage) endTyping() {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.screen.SetSink(nil)
	}
	p.typingID = ""
}

func (p *AgentsPage) HandlePaste(text string) tea.Cmd {
	if stream := p.streams[p.typingID]; stream != nil {
		stream.screen.Paste(text)
	}
	return nil
}

// pumpOutput copies one agent's output into the channel until the stream ends or ctx is cancelled, then closes it.
func pumpOutput(ctx context.Context, daemon IDaemonProxy, agentID string, channel chan<- []byte) {
	defer close(channel)
	_ = daemon.StreamOutput(ctx, agentID, func(data []byte) {
		select {
		case channel <- slices.Clone(data):
		case <-ctx.Done():
		}
	})
}

// waitForOutput blocks for the next chunk, then takes everything already queued so a burst is one message.
func waitForOutput(agentID string, generation int, channel chan []byte) tea.Cmd {
	return func() tea.Msg {
		data, open := <-channel
		if !open {
			return screenEndedMsg{agentID: agentID, generation: generation}
		}
		for {
			select {
			case more, stillOpen := <-channel:
				if !stillOpen {
					return screenOutputMsg{agentID: agentID, generation: generation, data: data}
				}
				data = append(data, more...)
			default:
				return screenOutputMsg{agentID: agentID, generation: generation, data: data}
			}
		}
	}
}
