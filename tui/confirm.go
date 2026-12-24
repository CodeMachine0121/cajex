package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// ConfirmDomain is the pop-up of one yes/no question and the action to run when confirmed.
type ConfirmDomain struct {
	title    string
	question string
	onYes    func() tea.Cmd
}

// NewConfirmDomain creates a confirmation prompt with its title, question and confirm action.
func NewConfirmDomain(title, question string, onYes func() tea.Cmd) *ConfirmDomain {
	return &ConfirmDomain{title: title, question: question, onYes: onYes}
}

func (c *ConfirmDomain) Focus() FocusVo { return FocusConfirm }

func (c *ConfirmDomain) KeyHints() []page.KeyHintVo { return hintsConfirm }

// HandleKey confirms with y or enter and declines with n or esc.
func (c *ConfirmDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "y", "Y", "enter":
		return page.PopUpAccepted, c.onYes()
	case "n", "N", "esc":
		return page.PopUpDismissed, nil
	}
	return page.PopUpPending, nil
}

func (c *ConfirmDomain) View(width, _ int) []string {
	boxWidth := popUpWidth(width)
	var lines []string
	for _, line := range wrapStyled(c.question, boxWidth-4, canvas.StyleText) {
		lines = append(lines, " "+line)
	}
	lines = append(lines, "", " "+renderHints(hintsConfirm, canvas.StyleTextBold))
	return canvas.PopUp(c.title, lines, boxWidth)
}
