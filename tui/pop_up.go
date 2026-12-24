package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// widestPopUp is the width of a pop-up in a window that has room for it.
const widestPopUp = 56

// popUpWidth is the width of a pop-up in a window of the given width.
func popUpWidth(windowWidth int) int { return min(widestPopUp, windowWidth-2) }

// wrapStyled wraps a text at words and styles every line of it.
func wrapStyled(text string, width int, style lipgloss.Style) []string {
	lines := strings.Split(ansi.Wrap(text, max(width, 1), ""), "\n")
	for index, line := range lines {
		lines[index] = style.Render(line)
	}
	return lines
}

// containsEveryWord reports whether the text contains every word of the query, ignoring case.
func containsEveryWord(text, query string) bool {
	text = strings.ToLower(text)
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}
