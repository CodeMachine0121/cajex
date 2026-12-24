package tui

import (
	"fmt"
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	// widestAgentSwitcher leaves room for the branch lines before a name and the two notes after it.
	widestAgentSwitcher = 72
	// agentSwitcherFrameRows are the rows of the pop-up that are no list: its border, the query and the blank row below.
	agentSwitcherFrameRows = 4
	// statusColumnWidth holds the usual status words, so the notes before them stand in one column.
	statusColumnWidth = 10
)

// AgentRowVo is one agent of the list as it is drawn.
type AgentRowVo struct {
	window.AgentChoiceDto
	// Branch are the lines that lead from the agent above to this one.
	Branch string
	// IsMatch is false for an agent that is listed only because a match hangs from it; it cannot be highlighted.
	IsMatch bool
}

// View is the row without the bar of the highlight: branch lines, status dot, name and starter, and at the right edge
// where the agent is now and its status word.
func (r AgentRowVo) View(isHighlighted bool, width int) string {
	dot, name, statusStyle := r.Agent.StatusDot(), canvas.RowText(r.Agent.DisplayName(), isHighlighted, true), r.Agent.StatusStyle()
	if !r.IsMatch {
		dot, name, statusStyle = canvas.StyleMuted.Render(ansi.Strip(dot)), canvas.StyleMuted.Render(r.Agent.DisplayName()), canvas.StyleMuted
	}
	left := canvas.StyleMuted.Render(r.Branch) + dot + " " + name
	if r.StartedBy != "" {
		left += "  " + canvas.StyleMuted.Render("by "+r.StartedBy)
	}
	note := ""
	switch {
	case r.IsFocused:
		note = canvas.StyleAmber.Render("current")
	case r.HasTile:
		note = canvas.StyleMuted.Render("on screen")
	}
	status := statusStyle.Render(fmt.Sprintf("%*s", statusColumnWidth, r.Agent.StatusWord()))
	return canvas.Spread(left, note+" "+status+" ", width)
}

// branchLinesVo tells, by depth, whether an agent further down the list hangs from the same agent above. The list is
// walked from the bottom up.
type branchLinesVo []bool

// Next is the lines of the agent above the ones walked so far, and what the agents above it have to know.
func (b branchLinesVo) Next(depth int) (string, branchLinesVo) {
	hasMore := make(branchLinesVo, depth+1)
	copy(hasMore, b)
	lines := ""
	for level := 1; level < depth; level++ {
		if hasMore[level] {
			lines += "│ "
		} else {
			lines += "  "
		}
	}
	switch {
	case depth == 0:
	case hasMore[depth]:
		lines += "├ "
	default:
		lines += "└ "
	}
	hasMore[depth] = true
	return lines, hasMore
}

// AgentSwitcherDomain is the pop-up that lists the agents as a tree of who started whom, finds one by its name or its
// Board's name and goes to it.
type AgentSwitcherDomain struct {
	choices func() []window.AgentChoiceDto
	goTo    func(agentID string) tea.Cmd
	input   textinput.Model
	rows    []AgentRowVo
	// highlighted counts the matches only, not the agents listed above them.
	highlighted int
	hasAgents   bool
}

// NewAgentSwitcherDomain lists the choices with the focused agent highlighted; goTo goes to the chosen one.
func NewAgentSwitcherDomain(choices func() []window.AgentChoiceDto, goTo func(agentID string) tea.Cmd) *AgentSwitcherDomain {
	switcher := &AgentSwitcherDomain{choices: choices, goTo: goTo, input: textinput.New()}
	switcher.input.Prompt = " "
	switcher.input.Placeholder = "find an agent"
	switcher.input.Focus()
	switcher.list()
	switcher.highlighted = max(slices.IndexFunc(switcher.Matches(), func(row AgentRowVo) bool { return row.IsFocused }), 0)
	return switcher
}

func (s *AgentSwitcherDomain) Focus() FocusVo { return FocusAgentSwitcher }

func (s *AgentSwitcherDomain) KeyHints() []page.KeyHintVo { return hintsGoToAgent }

// HandleKey moves the highlight, goes to the highlighted agent, and types everything else into the query.
func (s *AgentSwitcherDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "esc":
		return page.PopUpDismissed, nil
	case "up":
		s.highlighted = max(s.highlighted-1, 0)
	case "down":
		s.highlighted = max(min(s.highlighted+1, len(s.Matches())-1), 0)
	case "enter":
		if chosen, found := s.Highlighted(); found {
			return page.PopUpAccepted, s.goTo(chosen.Agent.AgentID)
		}
	default:
		s.edit(key)
	}
	return page.PopUpPending, nil
}

// HandlePaste adds pasted text to the query.
func (s *AgentSwitcherDomain) HandlePaste(paste tea.PasteMsg) tea.Cmd { return s.edit(paste) }

// Follow lists the agents a refresh brought. The highlight stays on its agent; when that one is gone it goes to the agent
// now at its place, or to the last one.
func (s *AgentSwitcherDomain) Follow([]window.BoardDto, []window.MessageDto) {
	before, _ := s.Highlighted()
	s.list()
	matches := s.Matches()
	index := slices.IndexFunc(matches, func(row AgentRowVo) bool { return row.Agent.AgentID == before.Agent.AgentID })
	if index < 0 {
		index = max(min(s.highlighted, len(matches)-1), 0)
	}
	s.highlighted = index
}

// Matches are the listed agents that can be highlighted, from top to bottom.
func (s *AgentSwitcherDomain) Matches() []AgentRowVo {
	return slices.DeleteFunc(slices.Clone(s.rows), func(row AgentRowVo) bool { return !row.IsMatch })
}

// Highlighted is the agent enter goes to; false when none is listed.
func (s *AgentSwitcherDomain) Highlighted() (AgentRowVo, bool) {
	matches := s.Matches()
	if s.highlighted >= len(matches) {
		return AgentRowVo{}, false
	}
	return matches[s.highlighted], true
}

// View draws the query and as much of the list around the highlighted agent as the page has room for.
func (s *AgentSwitcherDomain) View(width, height int) []string {
	boxWidth := min(widestAgentSwitcher, width-2)
	highlighted, isAny := s.Highlighted()
	var list []string
	board, highlightedLine := "", 0
	for _, row := range s.rows {
		if row.Board.ID != board {
			board = row.Board.ID
			list = append(list, " "+canvas.StyleMuted.Render(row.Board.DisplayName()))
		}
		isHighlighted := isAny && row.Agent.AgentID == highlighted.Agent.AgentID
		if isHighlighted {
			highlightedLine = len(list)
		}
		list = append(list, canvas.Gutter(isHighlighted, true)+" "+row.View(isHighlighted, boxWidth-4))
	}
	switch {
	case !s.hasAgents:
		list = []string{canvas.StyleMuted.Render(" No agents")}
	case !isAny:
		list = []string{canvas.StyleMuted.Render(" No matching agents")}
	}
	visible := min(max(height-agentSwitcherFrameRows, 1), len(list))
	first := min(max(highlightedLine-visible/2, 0), len(list)-visible)
	return canvas.PopUp("Agents", slices.Concat([]string{s.input.View(), ""}, list[first:first+visible]), boxWidth)
}

// edit changes the query; another query highlights its first match.
func (s *AgentSwitcherDomain) edit(msg tea.Msg) tea.Cmd {
	before := s.input.Value()
	input, cmd := s.input.Update(msg)
	s.input = input
	if s.input.Value() != before {
		s.list()
		s.highlighted = 0
	}
	return cmd
}

// list takes the choices that match the query and every agent these hang from. It walks them from the bottom up, because
// an agent stands above everything it started.
func (s *AgentSwitcherDomain) list() {
	choices := s.choices()
	s.hasAgents, s.rows = len(choices) > 0, nil
	// The agents above the last listed one are those with a smaller depth than it.
	depth, lines := 0, branchLinesVo(nil)
	for _, choice := range slices.Backward(choices) {
		isMatch := containsEveryWord(choice.Agent.DisplayName()+" "+choice.Board.DisplayName(), s.input.Value())
		if !isMatch && choice.Depth >= depth {
			continue
		}
		depth = choice.Depth
		row := AgentRowVo{AgentChoiceDto: choice, IsMatch: isMatch}
		row.Branch, lines = lines.Next(depth)
		s.rows = append(s.rows, row)
	}
	slices.Reverse(s.rows)
}
