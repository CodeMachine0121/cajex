package terminals

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

const (
	renamePromptTitle = "Rename terminal"
	renamePromptWidth = 48
)

// lineBreaks turn a pasted line break or tab into a space, so a name stays on one line.
var lineBreaks = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ")

// maxTerminalNameLength is the most characters the Daemon keeps in a Developer's Terminal Name.
const maxTerminalNameLength = 64

// The warnings for a name the Daemon would refuse, as the Daemon words them.
var (
	errTerminalNameBlank   = errors.New("a terminal name may not be blank")
	errTerminalNameTooLong = fmt.Errorf("a terminal name may be at most %d characters", maxTerminalNameLength)
)

// RenamePromptDomain is the in-page prompt that asks the Developer for a Terminal's new name, filled with its current
// one.
type RenamePromptDomain struct {
	shellID string
	input   textinput.Model
}

// NewRenamePromptDomain opens the prompt for a Terminal, holding its current name.
func NewRenamePromptDomain(shell ShellDto) *RenamePromptDomain {
	input := textinput.New()
	input.Prompt = ""
	input.SetValue(shell.DisplayName())
	input.CursorEnd()
	input.Focus()
	return &RenamePromptDomain{shellID: shell.ShellID, input: input}
}

// ShellID is the Terminal being renamed.
func (d *RenamePromptDomain) ShellID() string { return d.shellID }

// HandleKey edits the name; enter accepts it, or says why the Daemon would refuse it and keeps the prompt open, esc
// leaves the old one.
func (d *RenamePromptDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "esc":
		return page.PopUpDismissed, nil
	case "enter":
		if _, err := d.Submit(); err != nil {
			return page.PopUpPending, page.StatusCmd(err.Error(), page.LevelWarning)
		}
		return page.PopUpAccepted, nil
	}
	return page.PopUpPending, d.Type(key)
}

// Type edits the name with a key.
func (d *RenamePromptDomain) Type(key tea.KeyPressMsg) tea.Cmd {
	var cmd tea.Cmd
	d.input, cmd = d.input.Update(key)
	return cmd
}

// Paste adds pasted text to the name, on one line.
func (d *RenamePromptDomain) Paste(text string) {
	d.input, _ = d.input.Update(tea.PasteMsg{Content: lineBreaks.Replace(text)})
}

// Submit is the name to give, trimmed, or why the Daemon would refuse it.
func (d *RenamePromptDomain) Submit() (string, error) {
	name := strings.TrimSpace(d.input.Value())
	switch {
	case name == "":
		return "", errTerminalNameBlank
	case utf8.RuneCountInString(name) > maxTerminalNameLength:
		return "", errTerminalNameTooLong
	}
	return name, nil
}

// View draws the prompt as a box like the place chooser, the name on its one line.
func (d *RenamePromptDomain) View(width int) []string {
	boxWidth := min(renamePromptWidth, width-2)
	d.input.SetWidth(max(boxWidth-4, 1))
	lines := []string{"", " " + d.input.View(), ""}
	return canvas.PopUp(renamePromptTitle, lines, boxWidth)
}
