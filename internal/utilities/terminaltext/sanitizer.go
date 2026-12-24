// Package terminaltext makes text that agents wrote safe to show on the Developer's terminal.
package terminaltext

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// TerminalTextSanitizer removes everything a terminal would act on instead of print: escape sequences (cursor moves,
// screen erases, clipboard writes), carriage returns and every other control character. It holds no state.
type TerminalTextSanitizer struct{}

// Sanitize keeps the printable text and its line breaks; a tab becomes a space.
func (TerminalTextSanitizer) Sanitize(text string) string {
	return strings.Map(func(character rune) rune {
		switch {
		case character == '\n':
			return character
		case character == '\t':
			return ' '
		case unicode.IsControl(character):
			return -1
		}
		return character
	}, ansi.Strip(text))
}

// SanitizeLine is Sanitize for a text that must stay on one line, such as a name: line breaks become spaces.
func (s TerminalTextSanitizer) SanitizeLine(text string) string {
	return strings.NewReplacer("\n", " ", "\u2028", " ", "\u2029", " ").Replace(s.Sanitize(text))
}

// SanitizeLineKeepingTabs is SanitizeLine for a line of a file, whose tabs are part of what it says.
func (s TerminalTextSanitizer) SanitizeLineKeepingTabs(text string) string {
	parts := strings.Split(text, "\t")
	for index, part := range parts {
		parts[index] = s.SanitizeLine(part)
	}
	return strings.Join(parts, "\t")
}
