package review

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
)

var sanitizer terminaltext.TerminalTextSanitizer

var statusColours = map[string]color.Color{"M": canvas.ColourAmber, "A": canvas.ColourEmerald, "D": canvas.ColourRose, "R": canvas.ColourCyan, "B": canvas.ColourTextSecondary}

// paint draws text in a foreground and, when given, a background colour.
func paint(text string, foreground, background color.Color) string {
	style := lipgloss.NewStyle().Foreground(foreground)
	if background != nil {
		style = style.Background(background)
	}
	return style.Render(text)
}

func paintBold(text string, foreground, background color.Color) string {
	style := lipgloss.NewStyle().Foreground(foreground).Bold(true)
	if background != nil {
		style = style.Background(background)
	}
	return style.Render(text)
}

// padTo pads a styled line with plain spaces to width columns, or cuts it there.
func padTo(line string, width int) string {
	line = ansi.Truncate(line, width, "")
	return line + strings.Repeat(" ", max(width-ansi.StringWidth(line), 0))
}

// padOn pads a styled line to width columns with spaces on a background.
func padOn(line string, width int, background color.Color) string {
	line = ansi.Truncate(line, width, "")
	return line + paint(strings.Repeat(" ", max(width-ansi.StringWidth(line), 0)), canvas.ColourText, background)
}

// paintStatus draws the letter of what happened to a file in the colour that goes with it.
func paintStatus(letter string, background color.Color) string {
	return paintBold(letter, statusColours[letter], background)
}

// paintCounts draws "+12 −3", each number in its own colour.
func paintCounts(added, removed int, addedColour, removedColour, background color.Color) string {
	return paint(fmt.Sprintf("+%d", added), addedColour, background) + paint(" ", canvas.ColourText, background) +
		paint(fmt.Sprintf("−%d", removed), removedColour, background)
}
