package tui

import tea "charm.land/bubbletea/v2"

// ConfirmChoiceVo is the decision a key produces in a confirmation overlay.
type ConfirmChoiceVo int

const (
	// ConfirmPending means the key did not answer the question.
	ConfirmPending ConfirmChoiceVo = iota
	// ConfirmAccepted means the Developer confirmed (y / enter).
	ConfirmAccepted
	// ConfirmDeclined means the Developer declined (n / esc).
	ConfirmDeclined
)

// ConfirmDomain is one yes/no confirmation question and the action to run when confirmed.
type ConfirmDomain struct {
	title    string
	question string
	onYes    func() tea.Cmd
}

// NewConfirmDomain creates a confirmation prompt with its title, question and confirm action.
func NewConfirmDomain(title, question string, onYes func() tea.Cmd) *ConfirmDomain {
	return &ConfirmDomain{title: title, question: question, onYes: onYes}
}

// Title is the confirmation overlay's heading.
func (c *ConfirmDomain) Title() string { return c.title }

// Question is the prompt shown inside the overlay.
func (c *ConfirmDomain) Question() string { return c.question }

// Decide maps a key press to confirm, decline, or pending.
func (c *ConfirmDomain) Decide(key string) ConfirmChoiceVo {
	switch key {
	case "y", "Y", "enter":
		return ConfirmAccepted
	case "n", "N", "esc":
		return ConfirmDeclined
	default:
		return ConfirmPending
	}
}

// Confirm runs the confirmed action, or returns nil if none was supplied.
func (c *ConfirmDomain) Confirm() tea.Cmd {
	if c.onYes == nil {
		return nil
	}
	return c.onYes()
}
