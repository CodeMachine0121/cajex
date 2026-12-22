package terminals

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func TestRenamePromptDomain(t *testing.T) {
	backspace := tea.KeyPressMsg{Code: tea.KeyBackspace}
	tests := []struct {
		name        string
		edit        func(d *RenamePromptDomain)
		expected    string
		expectedErr error
	}{
		{name: "Success: untouched, the current name is given back", edit: func(*RenamePromptDomain) {}, expected: "main (2)"},
		{
			name: "Success: the name is replaced and trimmed",
			edit: func(d *RenamePromptDomain) {
				for range len("main (2)") {
					d.Type(backspace)
				}
				for _, letter := range " tests " {
					d.Type(tea.KeyPressMsg{Code: letter, Text: string(letter)})
				}
			},
			expected: "tests",
		},
		{
			name: "Fail: a cleared name is blank",
			edit: func(d *RenamePromptDomain) {
				for range len("main (2)") {
					d.Type(backspace)
				}
			},
			expectedErr: errTerminalNameBlank,
		},
		{
			name:     "Success: 64 characters are kept",
			edit:     func(d *RenamePromptDomain) { d.Paste(strings.Repeat("x", 64-len("main (2)"))) },
			expected: "main (2)" + strings.Repeat("x", 64-len("main (2)")),
		},
		{name: "Fail: over 64 characters is refused", edit: func(d *RenamePromptDomain) { d.Paste(strings.Repeat("x", 57)) }, expectedErr: errTerminalNameTooLong},
		{name: "Success: pasted text joins the name on one line", edit: func(d *RenamePromptDomain) { d.Paste(" x\ny ") }, expected: "main (2) x y"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewRenamePromptDomain(ShellDto{ShellID: "sh-2", Name: "main (2)"})
			tt.edit(d)

			name, err := d.Submit()

			assert.ErrorIs(t, err, tt.expectedErr)
			assert.Equal(t, tt.expected, name)
			assert.Equal(t, "sh-2", d.ShellID())
		})
	}
	t.Run("Success: drawn as a box titled Rename terminal holding the name made safe", func(t *testing.T) {
		d := NewRenamePromptDomain(ShellDto{ShellID: "sh-2", Name: "ma\x1b[2Jin"})

		box := ansi.Strip(strings.Join(d.View(160), "\n"))

		assert.Contains(t, box, "Rename terminal")
		assert.Contains(t, box, "main")
		assert.NotContains(t, d.View(160)[2], "\x1b[2J")
	})
}
