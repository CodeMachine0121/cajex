package screen

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// autoScrollInterval is how often a pane scrolls by one line while the Developer holds a selection past its top or
// bottom edge.
const autoScrollInterval = 60 * time.Millisecond

// SelectionScrollMsg asks the page that owns a selection to scroll it once more past the edge its pointer is beyond.
type SelectionScrollMsg struct{}

// selectionScrollTick schedules the next edge scroll of a selection.
func selectionScrollTick() tea.Cmd {
	return tea.Tick(autoScrollInterval, func(time.Time) tea.Msg { return SelectionScrollMsg{} })
}

// ContentPointVo is a cell of a pane's content: the line counted from the content's first line (the oldest scrollback
// line of a screen, the first row of a document), and the column on that line. It stays on the same text while the
// view scrolls.
type ContentPointVo struct{ Line, Column int }

// CellRangeVo is the cells From up to, not including, To of a line.
type CellRangeVo struct{ From, To int }

// graphemeSpanVo is one grapheme of a line and the cells it covers.
type graphemeSpanVo struct {
	text     string
	from, to int
}

// graphemesOf splits a plain line into its graphemes, a wide character covering two cells.
func graphemesOf(plain string) []graphemeSpanVo {
	var spans []graphemeSpanVo
	column := 0
	for position := 0; position < len(plain); {
		cluster, width := ansi.FirstGraphemeCluster(plain[position:], ansi.GraphemeWidth)
		if cluster == "" {
			break
		}
		spans = append(spans, graphemeSpanVo{text: cluster, from: column, to: column + max(width, 1)})
		position += len(cluster)
		column += max(width, 1)
	}
	return spans
}

// Cut is the text of the graphemes of a plain line that lie in the range, a wide character counting when either of its
// cells does.
func (r CellRangeVo) Cut(plain string) string {
	var cut strings.Builder
	for _, span := range graphemesOf(plain) {
		if span.from < r.To && span.to > r.From {
			cut.WriteString(span.text)
		}
	}
	return cut.String()
}

// Paint draws the cells of the range of a styled line in the selection style, widened to whole wide characters; the
// rest of the line keeps its styles.
func (r CellRangeVo) Paint(styled string) string {
	width := ansi.StringWidth(styled)
	from, to := max(r.From, 0), min(r.To, width)
	for _, span := range graphemesOf(ansi.Strip(styled)) {
		if span.from < from && span.to > from {
			from = span.from
		}
		if span.from < to && span.to > to {
			to = span.to
		}
	}
	if from >= to {
		return styled
	}
	return ansi.Cut(styled, 0, from) + canvas.StyleSelection.Render(ansi.Strip(ansi.Cut(styled, from, to))) + ansi.Cut(styled, to, width)
}

// TextSelectionDomain is a selection the Developer drags with the mouse over one pane: the anchor where the button went
// down and the head under the pointer, both in content space so they stay on their text while the pane scrolls. Across
// lines it selects as a terminal does: from the anchor to the end of its line, whole lines between, and the start of
// the last line up to the head.
type TextSelectionDomain struct {
	text   ISelectableText
	area   canvas.RectVo
	anchor ContentPointVo
	head   ContentPointVo
	// pointer is the last cell the pointer was on, counted from the area's top left corner; it may lie past an edge.
	pointer canvas.CursorPositionVo
}

// NewTextSelectionDomain starts a selection where the button went down, a cell of the page inside the pane's area.
func NewTextSelectionDomain(text ISelectableText, area canvas.RectVo, column, row int) *TextSelectionDomain {
	selection := &TextSelectionDomain{text: text, area: area}
	selection.pointer = canvas.CursorPositionVo{Column: column - area.X, Row: row - area.Y}
	selection.anchor = selection.underPointer()
	selection.head = selection.anchor
	return selection
}

// underPointer is the content cell under the pointer, held inside the pane and inside the content.
func (s *TextSelectionDomain) underPointer() ContentPointVo {
	inside := canvas.RectVo{Width: s.area.Width, Height: s.area.Height}.Inside(s.pointer.Column, s.pointer.Row)
	line := s.text.ViewTop() + inside.Row
	return ContentPointVo{Line: max(min(line, s.text.LineCount()-1), 0), Column: inside.Column}
}

// Drag moves the head under the pointer, a cell of the page; true when the pointer is past the pane's top or bottom
// edge, where the pane keeps scrolling while the button is held (see AutoScroll).
func (s *TextSelectionDomain) Drag(column, row int) bool {
	s.pointer = canvas.CursorPositionVo{Column: column - s.area.X, Row: row - s.area.Y}
	s.head = s.underPointer()
	return s.pastEdge() != 0
}

// pastEdge is -1 above the pane's top edge, 1 below its bottom edge, 0 inside.
func (s *TextSelectionDomain) pastEdge() int {
	switch {
	case s.pointer.Row < 0:
		return -1
	case s.pointer.Row >= s.area.Height:
		return 1
	}
	return 0
}

// Scroll scrolls the pane by lines (negative toward the start) and carries the head along under the pointer, so the
// selection grows with the content that comes into view.
func (s *TextSelectionDomain) Scroll(lines int) {
	s.text.ScrollView(lines)
	s.head = s.underPointer()
}

// AutoScroll scrolls the pane one line toward the edge the pointer is past and moves the head along; false when the
// pointer is inside the pane, so the scrolling stops.
func (s *TextSelectionDomain) AutoScroll() bool {
	edge := s.pastEdge()
	if edge == 0 {
		return false
	}
	s.Scroll(edge)
	return true
}

// HasSelection is true once the head left the anchor's cell: a click without a drag selects nothing.
func (s *TextSelectionDomain) HasSelection() bool { return s.anchor != s.head }

// ordered is the selection's first and last cell in reading order.
func (s *TextSelectionDomain) ordered() (ContentPointVo, ContentPointVo) {
	if s.head.Line < s.anchor.Line || (s.head.Line == s.anchor.Line && s.head.Column < s.anchor.Column) {
		return s.head, s.anchor
	}
	return s.anchor, s.head
}

// RangeOn is the cells the selection covers on a content line; false when it covers none.
func (s *TextSelectionDomain) RangeOn(line int) (CellRangeVo, bool) {
	if !s.HasSelection() {
		return CellRangeVo{}, false
	}
	start, end := s.ordered()
	if line < start.Line || line > end.Line {
		return CellRangeVo{}, false
	}
	cells := CellRangeVo{From: 0, To: math.MaxInt}
	if line == start.Line {
		cells.From = start.Column
	}
	if line == end.Line {
		cells.To = end.Column + 1
	}
	return cells, true
}

// Text is the selected text: each line's cells without the spaces that end it, the lines joined by newlines, no
// styles. Empty when nothing is selected.
func (s *TextSelectionDomain) Text() string {
	if !s.HasSelection() {
		return ""
	}
	start, end := s.ordered()
	lines := make([]string, 0, end.Line-start.Line+1)
	for line := start.Line; line <= end.Line; line++ {
		cells, _ := s.RangeOn(line)
		lines = append(lines, strings.TrimRight(cells.Cut(s.text.PlainLine(line)), " "))
	}
	return strings.Join(lines, "\n")
}

// Highlight paints the selected cells of the pane's rows as drawn now, the first row being the view's top line.
func (s *TextSelectionDomain) Highlight(rows []string) []string {
	top := s.text.ViewTop()
	painted := make([]string, len(rows))
	for index, row := range rows {
		painted[index] = row
		if cells, covered := s.RangeOn(top + index); covered {
			painted[index] = cells.Paint(row)
		}
	}
	return painted
}

// Copy puts the selected text on the system clipboard (OSC 52) and tells how much was copied; nil when nothing is
// selected.
func (s *TextSelectionDomain) Copy() tea.Cmd {
	text := s.Text()
	if text == "" {
		return nil
	}
	count := len([]rune(text))
	noun := "characters"
	if count == 1 {
		noun = "character"
	}
	return tea.Batch(tea.SetClipboard(text), page.StatusCmd(fmt.Sprintf("copied %d %s", count, noun), page.LevelSuccess))
}
