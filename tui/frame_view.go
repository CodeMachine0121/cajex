package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
)

// size is the window size with a sane fallback before the first size message.
func (m *Model) size() (int, int) {
	if m.width <= 0 || m.height <= 0 {
		return defaultWidth, defaultHeight
	}
	return m.width, m.height
}

// topBarLead is the top bar before the page tabs: the name, the current project and whether it is frozen.
func (m *Model) topBarLead() string {
	lead := canvas.OnBar(canvas.StyleAmberBold, " cajex") + canvas.OnBar(canvas.StyleText, "  ")
	project, found := m.window.CurrentProject()
	name := "no project"
	if found {
		name = project.DisplayName()
	}
	lead += canvas.OnBar(canvas.StyleTextBold, name+" ▾")
	if found && m.window.IsFrozen(project.ProjectID) {
		lead += canvas.OnBar(canvas.StyleCyan, " ‖ frozen")
	}
	return lead + canvas.OnBar(canvas.StyleText, "    ")
}

func (m *Model) renderTopBar(width int) string {
	left := m.topBarLead() + m.pages.Tabs()
	project, found := m.window.CurrentProject()
	right := canvas.OnBar(canvas.StyleCyan, fmt.Sprintf("● daemon · %d live ", m.window.LiveAgentCount()))
	if warning, flagged := m.window.Warning(project.ProjectID); found && flagged {
		right = canvas.OnBar(canvas.StyleRose, fmt.Sprintf("! rate limit hit (%d refused) · c clear", warning.RefusedCount)) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	if notice := m.removals.Notice(); notice != "" {
		right = canvas.OnBar(canvas.StyleAmber, notice) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return ansi.Truncate(left+canvas.OnBar(canvas.StyleText, strings.Repeat(" ", gap))+right, width, "")
}

func (m *Model) renderBottomLine(width int) string {
	hints := BottomHintsVo{Keys: m.pages.Current().KeyHints()}
	if m.popUp != nil {
		hints.Keys = m.popUp.KeyHints()
	}
	switch focus := m.focus(); focus {
	case FocusTyping:
		hints.TypingInto, hints.IsTyping = m.pages.Current().Typing()
	case FocusNavigate, FocusPageInput:
		if policy, hasPolicy := m.pages.Current().(IHintPolicy); hasPolicy {
			hints.Policy = policy.HintPolicy()
		}
		if focus == FocusNavigate {
			hints.Globals = m.scope.GlobalHints()
		}
	}
	return m.bottomLine.View(hints, width)
}
