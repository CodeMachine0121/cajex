package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/screen"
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

// paintPaneSelection draws the selection over the rows inside a pane and leaves its borders as they are.
func paintPaneSelection(pane []string, selection *screen.TextSelectionDomain) []string {
	if len(pane) < 3 {
		return pane
	}
	width := ansi.StringWidth(pane[0])
	painted := slices.Clone(pane)
	for index, row := range selection.Highlight(paneInnerRows(pane)) {
		line := pane[index+1]
		painted[index+1] = ansi.Cut(line, 0, 1) + row + ansi.Cut(line, width-1, width)
	}
	return painted
}

// remotePane is the Remote Settings pop-up as drawn now and the cells of the page inside its borders.
func (m *Model) remotePane() ([]string, canvas.RectVo) {
	width, height := m.size()
	pageHeight := max(height-chromeHeight, 1)
	pane := m.renderRemoteSettings(width, pageHeight)
	x, y := canvas.PlacementOf(pane, width, pageHeight, canvas.Centred)
	return pane, canvas.RectVo{X: x + 1, Y: y + 1, Width: max(ansi.StringWidth(pane[0])-2, 0), Height: max(len(pane)-2, 0)}
}

// pressRemoteSettings starts selecting text in the pop-up when the left button goes down inside it; a press anywhere
// else selects nothing. The page under the pop-up never gets the press.
func (m *Model) pressRemoteSettings(click tea.MouseClickMsg) tea.Cmd {
	m.remoteSelection = nil
	if click.Button != tea.MouseLeft {
		return nil
	}
	pane, area := m.remotePane()
	column, row := click.X, click.Y-topBarHeight
	if !area.Contains(column, row) {
		return nil
	}
	m.remoteSelection = screen.NewTextSelectionDomain(NewPaneTextVo(pane), area, column, row)
	return nil
}

// dragRemoteSettings moves the head of the selection under the pointer.
func (m *Model) dragRemoteSettings(motion tea.MouseMotionMsg) {
	if m.remoteSelection != nil {
		m.remoteSelection.Drag(motion.X, motion.Y-topBarHeight)
	}
}

// releaseRemoteSettings ends the drag: the selected text goes to the clipboard, and the selection is gone.
func (m *Model) releaseRemoteSettings() tea.Cmd {
	selection := m.remoteSelection
	m.remoteSelection = nil
	if selection == nil {
		return nil
	}
	return selection.CopyCmd()
}
