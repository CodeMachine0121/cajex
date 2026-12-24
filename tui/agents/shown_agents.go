package agents

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ShownAgentsDomain are the agents that have a tile or wait in the strip: those of the current project's shown Board.
type ShownAgentsDomain struct {
	window    *window.WindowDomain
	tabs      *BoardTabsDomain
	openedAt  time.Time
	projectID string
	agents    []window.AgentDto // oldest first

	// closedTiles and seenLive are facts about this window, by agent id: they outlast a change of project.
	closedTiles map[string]bool
	seenLive    map[string]bool
}

// NewShownAgentsDomain shows nobody until the first Follow; openedAt is when the window opened.
func NewShownAgentsDomain(window *window.WindowDomain, tabs *BoardTabsDomain, openedAt time.Time) *ShownAgentsDomain {
	return &ShownAgentsDomain{window: window, tabs: tabs, openedAt: openedAt, closedTiles: map[string]bool{}, seenLive: map[string]bool{}}
}

// Follow takes over the window's current project, its Boards and the shown Board's agents, and reports whether the
// project is another one than before. An agent whose tile was closed is not shown, nor one that had ended before the
// window opened.
func (s *ShownAgentsDomain) Follow() bool {
	project, _ := s.window.CurrentProject()
	switched := project.ProjectID != s.projectID
	if switched {
		s.projectID = project.ProjectID
		s.tabs.Reset()
	}
	s.tabs.Apply(s.window.BoardsOfCurrent())
	board, hasBoard := s.tabs.Shown()
	s.agents = nil
	for _, agent := range s.window.AgentsOfCurrent() {
		if agent.Status != window.AgentStatusExited {
			s.seenLive[agent.AgentID] = true
		}
		isOnBoard := hasBoard && agent.BoardID == board.ID
		if isOnBoard && !s.closedTiles[agent.AgentID] && (s.seenLive[agent.AgentID] || !agent.EndedBefore(s.openedAt)) {
			s.agents = append(s.agents, agent)
		}
	}
	return switched
}

// ProjectID is the project whose agents are shown; empty for none.
func (s *ShownAgentsDomain) ProjectID() string { return s.projectID }

// Count is how many agents are shown.
func (s *ShownAgentsDomain) Count() int { return len(s.agents) }

// ByID finds a shown agent.
func (s *ShownAgentsDomain) ByID(agentID string) (window.AgentDto, bool) {
	index := slices.IndexFunc(s.agents, func(agent window.AgentDto) bool { return agent.AgentID == agentID })
	if index < 0 {
		return window.AgentDto{}, false
	}
	return s.agents[index], true
}

// NameOf is the agent's name, or its id once it is not shown any more.
func (s *ShownAgentsDomain) NameOf(agentID string) string {
	if agent, found := s.ByID(agentID); found {
		return agent.DisplayName()
	}
	return agentID
}

// RemoveTile stops showing an ended agent from the next Follow on.
func (s *ShownAgentsDomain) RemoveTile(agentID string) { s.closedTiles[agentID] = true }

// TileAgents are the shown agents as the layout places them.
func (s *ShownAgentsDomain) TileAgents() []TileAgentVo {
	placed := make([]TileAgentVo, 0, len(s.agents))
	for _, agent := range s.agents {
		placed = append(placed, TileAgentVo{AgentID: agent.AgentID, CreatedAtUnixMilli: agent.CreatedAtUnixMilli})
	}
	return placed
}

// WorktreeIDs are the worktrees the shown agents work in, each once.
func (s *ShownAgentsDomain) WorktreeIDs() []string {
	var ids []string
	for _, agent := range s.agents {
		if worktree, found := s.window.WorktreeOf(agent); found && !slices.Contains(ids, worktree.WorktreeID) {
			ids = append(ids, worktree.WorktreeID)
		}
	}
	return ids
}

// Terminals are the terminals of the shown agents.
func (s *ShownAgentsDomain) Terminals(layout LayoutVo) []screen.LiveTerminalVo {
	terminals := make([]screen.LiveTerminalVo, 0, len(s.agents))
	for _, agent := range s.agents {
		terminals = append(terminals, s.TerminalOf(agent.AgentID, layout))
	}
	return terminals
}

// TerminalOf is a shown agent's terminal, drawn inside its tile when it has one.
func (s *ShownAgentsDomain) TerminalOf(agentID string, layout LayoutVo) screen.LiveTerminalVo {
	terminal := screen.LiveTerminalVo{ID: agentID}
	if index := layout.IndexOf(agentID); index >= 0 {
		terminal.Area = layout.Tiles[index].ScreenArea()
	}
	switch agent, _ := s.ByID(agentID); agent.Status {
	case window.AgentStatusExited:
		terminal.State = screen.LiveEnded
	case window.AgentStatusQueued:
		terminal.State = screen.LiveQueued
	}
	return terminal
}

// TypingEnded tells the window that the agent typed into is gone or has ended.
func (s *ShownAgentsDomain) TypingEnded(agentID string) tea.Cmd {
	ended := page.TypingEndedMsg{Name: s.NameOf(agentID), Reason: "ended"}
	return func() tea.Msg { return ended }
}
