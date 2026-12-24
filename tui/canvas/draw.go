package canvas

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// OnBar renders text on the top bar's background; every piece needs it because a style reset ends the background.
func OnBar(style lipgloss.Style, text string) string {
	return style.Background(ColourBar).Render(text)
}

type PlacementVo int

const (
	Centred PlacementVo = iota
	Inset
)

// PlaceOver draws block over the page lines, centred or inset by 2 columns and 1 row; what is left and right of the
// block stays visible.
func PlaceOver(page, block []string, width, height int, how PlacementVo) []string {
	x, y := PlacementOf(block, width, height, how)
	return PlaceAt(page, block, x, y)
}

// PlacementOf is the column and row of the top left corner of block when PlaceOver draws it over a width x height page.
func PlacementOf(block []string, width, height int, how PlacementVo) (int, int) {
	blockWidth := 0
	for _, line := range block {
		blockWidth = max(blockWidth, ansi.StringWidth(line))
	}
	if how == Inset {
		return 2, 1
	}
	return max((width-blockWidth)/2, 0), max((height-len(block))/3, 0)
}

// PlaceAt draws block over the page lines with its top left corner at column x and row y.
func PlaceAt(page, block []string, x, y int) []string {
	result := make([]string, len(page))
	copy(result, page)
	for index, line := range block {
		row := y + index
		if row >= len(result) {
			break
		}
		base := result[row]
		left := ansi.Truncate(base, x, "")
		left += strings.Repeat(" ", max(x-ansi.StringWidth(left), 0))
		right := ansi.TruncateLeft(base, x+ansi.StringWidth(line), "")
		result[row] = left + line + right
	}
	return result
}

// Pane draws a single-line box with its title in the top border; lines are padded or truncated to the inner width.
func Pane(title string, lines []string, width, height int, focused bool) []string {
	border, titleStyle := StyleBorder, StyleSecondary
	if focused {
		border, titleStyle = StyleAmber, StyleAmberBold
	}
	inner := max(width-2, 1)
	heading := ansi.Truncate(" "+title+" ", max(inner-1, 1), "…")
	if title == "" {
		heading = ""
	}
	fill := max(inner-1-ansi.StringWidth(heading), 0)

	block := make([]string, 0, height)
	block = append(block, border.Render("┌─")+titleStyle.Render(heading)+border.Render(strings.Repeat("─", fill)+"┐"))
	for index := 0; index < height-2; index++ {
		line := ""
		if index < len(lines) {
			line = lines[index]
		}
		block = append(block, border.Render("│")+Fit(line, inner)+border.Render("│"))
	}
	return append(block, border.Render("└"+strings.Repeat("─", inner)+"┘"))
}

// PopUp draws a focused box that is as high as its lines.
func PopUp(title string, lines []string, width int) []string {
	return Pane(title, lines, width, len(lines)+2, true)
}

// Centre puts a styled line in the middle of width columns with spaces on its left; what follows it is left to the
// caller, and a line wider than that stays as it is.
func Centre(line string, width int) string {
	return strings.Repeat(" ", max((width-ansi.StringWidth(line))/2, 0)) + line
}

// Fit truncates a styled line with an ellipsis and pads it to exactly width columns.
func Fit(line string, width int) string {
	line = ansi.Truncate(line, width, "…")
	return line + strings.Repeat(" ", max(width-ansi.StringWidth(line), 0))
}

// Spread puts right at the right edge of a width-column line, truncating left to make room.
func Spread(left, right string, width int) string {
	left = ansi.Truncate(left, max(width-ansi.StringWidth(right)-1, 1), "…")
	return left + strings.Repeat(" ", max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)) + right
}

// Gutter is the bar in front of the selected row of a list that has the focus, a space in front of any other.
func Gutter(selected, focused bool) string {
	if selected && focused {
		return StyleAmber.Render("▌")
	}
	return " "
}

// RowText draws the text of a list row: bold when selected in a list that has the focus, plain when selected in another,
// grey when not.
func RowText(text string, selected, focused bool) string {
	switch {
	case selected && focused:
		return StyleTextBold.Render(text)
	case selected:
		return StyleText.Render(text)
	default:
		return StyleSecondary.Render(text)
	}
}
