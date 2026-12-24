package review

import (
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	// tabWidth is how many columns a tab fills up to.
	tabWidth = 4
	// replacementText stands for every control character: file content never reaches the terminal as control codes.
	replacementText = "�"
)

// cellVo is one character of a line as it is drawn, and the bytes of the text it came from.
type cellVo struct {
	text  string
	width int
	start int
	end   int
}

// newCellVo is the character at a byte of the text, drawn from a column on: a tab fills up to the next multiple of
// tabWidth, a control character becomes the replacement character, a wide character keeps its width.
func newCellVo(text string, start, column int) cellVo {
	cluster, width := ansi.FirstGraphemeCluster(text[start:], ansi.GraphemeWidth)
	cell := cellVo{text: cluster, width: width, start: start, end: start + len(cluster)}
	first, _ := utf8.DecodeRuneInString(cluster)
	switch {
	case cluster == "\t":
		cell.width = tabWidth - column%tabWidth
		cell.text = strings.Repeat(" ", cell.width)
	case unicode.IsControl(first):
		cell.text, cell.width = replacementText, 1
	}
	return cell
}

// CellRowDomain draws the cells of one line into a window of width columns that starts offset columns into the line.
// Neighbouring cells that share their colours are drawn as one run.
type CellRowDomain struct {
	offset int
	width  int
	// band is the background where the line has ended, nil for none.
	band color.Color
	// column is where the next cell starts, counted from the start of the line.
	column int
	drawn  strings.Builder
	run    string
	// foreground and background are the colours of the run.
	foreground color.Color
	background color.Color
}

// NewCellRowDomain starts at the first column of the line.
func NewCellRowDomain(offset, width int, band color.Color) *CellRowDomain {
	return &CellRowDomain{offset: offset, width: width, band: band}
}

// Column is where the next cell starts, counted from the start of the line.
func (r *CellRowDomain) Column() int { return r.column }

// Draw adds the next cell of the line. A cell on an edge of the window is not drawn half: its columns inside the window
// become spaces.
func (r *CellRowDomain) Draw(cell cellVo, foreground, background color.Color) {
	inside := max(min(r.column+cell.width, r.offset+r.width)-max(r.column, r.offset), 0)
	r.column += cell.width
	if inside == 0 {
		return
	}
	if inside < cell.width {
		cell.text = strings.Repeat(" ", inside)
	}
	r.add(cell.text, foreground, background)
}

// add puts text into the run, after drawing the run so far when its colours differ.
func (r *CellRowDomain) add(text string, foreground, background color.Color) {
	if r.run != "" && (r.foreground != foreground || r.background != background) {
		r.drawn.WriteString(paint(r.run, r.foreground, r.background))
		r.run = ""
	}
	r.run += text
	r.foreground, r.background = foreground, background
}

// Finish is the row in exactly width columns: the band fills what the line leaves free, and an amber ‹ or › stands at
// an edge the line goes on past.
func (r *CellRowDomain) Finish() string {
	if free := r.offset + r.width - max(r.column, r.offset); free > 0 {
		r.add(strings.Repeat(" ", free), canvas.ColourText, r.band)
	}
	line := r.drawn.String() + paint(r.run, r.foreground, r.background)
	if r.offset > 0 && r.column > 0 {
		line = paint("‹", canvas.ColourAmber, r.band) + ansi.TruncateLeft(line, 1, "")
	}
	if r.column > r.offset+r.width {
		line = ansi.Truncate(line, r.width-1, "") + paint("›", canvas.ColourAmber, r.band)
	}
	return line + strings.Repeat(" ", max(r.width-ansi.StringWidth(line), 0))
}
