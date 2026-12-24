package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// MessagesDomain is the pop-up with the messages of the current project, oldest first, one of them highlighted.
type MessagesDomain struct {
	window   *window.WindowDomain
	goTo     func(agentID string) tea.Cmd
	messages []window.MessageDto
	// highlighted is the index of the highlighted message; -1 while there is none, so the first ones
	// to arrive highlight the newest.
	highlighted int
}

// NewMessagesDomain starts empty; a refresh brings the messages.
func NewMessagesDomain(current *window.WindowDomain, goTo func(agentID string) tea.Cmd) *MessagesDomain {
	return &MessagesDomain{window: current, goTo: goTo, highlighted: -1}
}

func (m *MessagesDomain) Focus() FocusVo { return FocusMessages }

// Placement leaves only a narrow frame of the page visible.
func (m *MessagesDomain) Placement() canvas.PlacementVo { return canvas.Inset }

func (m *MessagesDomain) KeyHints() []page.KeyHintVo {
	if len(m.messages) > 0 {
		return hintsGoToAgent
	}
	return hintsClose
}

// Follow takes over the messages a refresh brought; the highlight goes to the newest one when it is on none of them.
func (m *MessagesDomain) Follow(_ []window.BoardDto, messages []window.MessageDto) {
	m.messages = messages
	if len(messages) == 0 {
		m.highlighted = -1
	} else if m.highlighted < 0 || m.highlighted >= len(messages) {
		m.highlighted = len(messages) - 1
	}
}

// HandleKey moves the highlight; enter goes to the agent that sent the highlighted message, or to the one it was for.
func (m *MessagesDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "esc", "v":
		return page.PopUpDismissed, nil
	case "up", "k":
		if m.highlighted > 0 {
			m.highlighted--
		}
	case "down", "j":
		if m.highlighted < len(m.messages)-1 {
			m.highlighted++
		}
	case "enter":
		if m.highlighted < 0 || m.highlighted >= len(m.messages) {
			return page.PopUpPending, nil
		}
		agentID := m.messages[m.highlighted].SenderAgentID
		if agentID == "" {
			agentID = m.messages[m.highlighted].RecipientAgentID
		}
		if agentID == "" {
			return page.PopUpDismissed, nil
		}
		return page.PopUpAccepted, m.goTo(agentID)
	}
	return page.PopUpPending, nil
}

// View shows the newest messages, or those around the highlighted one when it is further up.
func (m *MessagesDomain) View(width, height int) []string {
	boxWidth, boxHeight := max(width-4, 3), max(height-2, 3)
	project, _ := m.window.CurrentProject()
	title := fmt.Sprintf("Messages · %s · %d", project.DisplayName(), len(m.messages))
	if len(m.messages) == 0 {
		return canvas.Pane(title, []string{canvas.StyleMuted.Render(" No messages")}, boxWidth, boxHeight, true)
	}
	var lines []string
	highlightStart, highlightEnd := 0, 0
	for index, message := range m.messages {
		isHighlighted := index == m.highlighted
		start := len(lines)
		lines = append(lines, message.Heading(isHighlighted))
		for _, line := range message.BodyLines(boxWidth - 4) {
			lines = append(lines, "  "+line)
		}
		if isHighlighted {
			highlightStart, highlightEnd = start, len(lines)
		}
	}
	visible := max(boxHeight-2, 1)
	start := max(len(lines)-visible, 0)
	if highlightStart < start {
		start = highlightStart
	} else if highlightEnd > start+visible {
		start = max(highlightEnd-visible, 0)
	}
	return canvas.Pane(title, lines[start:min(start+visible, len(lines))], boxWidth, boxHeight, true)
}
