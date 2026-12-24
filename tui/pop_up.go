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
