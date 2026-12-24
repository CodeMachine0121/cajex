package tui

import (
	"github.com/charmbracelet/x/ansi"
)

// PaneTextVo is the rows inside a bordered pane as the mouse selects them: it never scrolls, and the border is not part
// of the text.
type PaneTextVo struct {
	rows []string
}

// NewPaneTextVo takes the rows between the top and the bottom border of a pane, without the side borders.
func NewPaneTextVo(pane []string) PaneTextVo {
	return PaneTextVo{rows: paneInnerRows(pane)}
}

// ViewTop is always the first row: a pane does not scroll.
func (p PaneTextVo) ViewTop() int { return 0 }

// LineCount is how many rows the pane shows.
func (p PaneTextVo) LineCount() int { return len(p.rows) }

// ScrollView does nothing: a pane does not scroll.
func (p PaneTextVo) ScrollView(int) {}

// PlainLine is a row without styles.
func (p PaneTextVo) PlainLine(index int) string {
	if index < 0 || index >= len(p.rows) {
		return ""
	}
	return ansi.Strip(p.rows[index])
}

// paneInnerRows cuts the side borders off the rows between a pane's top and bottom border.
func paneInnerRows(pane []string) []string {
	if len(pane) < 3 {
		return nil
	}
	width := ansi.StringWidth(pane[0])
	rows := make([]string, 0, len(pane)-2)
	for _, row := range pane[1 : len(pane)-1] {
		rows = append(rows, ansi.Cut(row, 1, width-1))
	}
	return rows
}
