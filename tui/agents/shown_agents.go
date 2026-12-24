package agents

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// ShownAgentsDomain knows which of the current project's agents are open, that is, have a tile when there is room for one,
// and holds those of the shown Board.
type ShownAgentsDomain struct {
	window    *window.WindowDomain
	tabs      *BoardTabsDomain
	openedAt  time.Time
	projectID string
	agents    []window.AgentDto // oldest first

	// These are facts about this window, by agent id: they outlast a change of project. stoppedHere are the agents its
	// Developer stopped.
	closedTiles map[string]bool
	seenLive    map[string]bool
	stoppedHere map[string]bool
}

// NewShownAgentsDomain shows nobody until the first Follow; openedAt is when the window opened.
func NewShownAgentsDomain(window *window.WindowDomain, tabs *BoardTabsDomain, openedAt time.Time) *ShownAgentsDomain {
	return &ShownAgentsDomain{
		window: window, tabs: tabs, openedAt: openedAt,
		closedTiles: map[string]bool{}, seenLive: map[string]bool{}, stoppedHere: map[string]bool{},
	}
}

// Follow takes over the window's current project, its Boards and the shown Board's agents, and reports whether the
// project is another one than before.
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
		if hasBoard && agent.BoardID == board.ID && s.IsOpen(agent) {
			s.agents = append(s.agents, agent)
		}
	}
	return switched
}

// IsOpen reports whether the agent has a tile when there is room for one: not one whose tile was closed, nor one that had
// ended before the window opened, nor one that somebody other than this window's Developer stopped.
func (s *ShownAgentsDomain) IsOpen(agent window.AgentDto) bool {
	if s.closedTiles[agent.AgentID] || s.IsStoppedByOthers(agent.AgentID) {
		return false
	}
	return s.seenLive[agent.AgentID] || !agent.EndedBefore(s.openedAt)
}

// IsStoppedByOthers reports whether somebody other than this window's Developer stopped the agent, which closes its tile.
func (s *ShownAgentsDomain) IsStoppedByOthers(agentID string) bool {
	agent, found := s.window.AgentOfCurrent(agentID)
	return found && agent.WasStopped() && !s.stoppedHere[agentID]
}

// Choices are the open agents of every Board as a tree for each: the shown Board first, then the others in the order of
// their tabs.
func (s *ShownAgentsDomain) Choices(focusedID string, layout LayoutVo) []window.AgentChoiceDto {
	boards, parents := s.tabs.ShownFirst(), parentsVo(s.window.Parents())
	byBoard := map[string][]string{}
	var listed []string
	for _, agent := range s.window.AgentsOfCurrent() {
		hasTab := slices.ContainsFunc(boards, func(board window.BoardDto) bool { return board.ID == agent.BoardID })
		if hasTab && s.IsOpen(agent) {
			byBoard[agent.BoardID] = append(byBoard[agent.BoardID], agent.AgentID)
			listed = append(listed, agent.AgentID)
		}
	}
	choices := make([]window.AgentChoiceDto, 0, len(listed))
	for _, board := range boards {
		for _, branch := range NewAgentTreeDomain(byBoard[board.ID], parents).Branches() {
			agent, _ := s.window.AgentOfCurrent(branch.AgentID)
			choice := window.AgentChoiceDto{
				Agent: agent, Board: board, Depth: branch.Depth,
				IsFocused: agent.AgentID == focusedID, HasTile: layout.IndexOf(agent.AgentID) >= 0,
			}
			if starter, isListed := s.window.AgentOfCurrent(parents.ClosestAmong(listed, agent.AgentID)); isListed && branch.Depth == 0 {
				choice.StartedBy = starter.DisplayName()
			}
			choices = append(choices, choice)
		}
	}
	return choices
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

// NameOf is the agent's name, also once it is not shown any more, or its id when the project has no such agent.
func (s *ShownAgentsDomain) NameOf(agentID string) string {
	if agent, found := s.window.AgentOfCurrent(agentID); found {
		return agent.DisplayName()
	}
	return agentID
}

// RemoveTile stops showing an ended agent from the next Follow on.
func (s *ShownAgentsDomain) RemoveTile(agentID string) { s.closedTiles[agentID] = true }

// RememberStop keeps the agent's tile once it is stopped: this window's Developer asked for that.
func (s *ShownAgentsDomain) RememberStop(agentID string) { s.stoppedHere[agentID] = true }

// ForgetStop takes back RememberStop: the agent could not be stopped.
func (s *ShownAgentsDomain) ForgetStop(agentID string) { delete(s.stoppedHere, agentID) }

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
