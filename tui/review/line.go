package review

import (
	"fmt"
	"image/color"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	// tabWidth is how many columns a tab fills up to.
	tabWidth = 4
	// replacementText stands for every control character: file content never reaches the terminal as control codes.
	replacementText = "�"
)

// ReviewLineDomain is one side of one row of the changes area.
type ReviewLineDomain struct {
	Kind         LineKindVo
	Number       int
	Text         string
	ChangedWords []WordRangeDto
	Spans        []SyntaxSpanVo
	// Dimmed shows the line muted and without bands: its file is gone from the Changes.
	Dimmed bool
}

// CellMarkVo is a byte range of a line's text a search matched.
type CellMarkVo struct {
	Start int
	End   int
}

// cellVo is one cell of a line: what is drawn and the bytes of the text it came from.
type cellVo struct {
	text  string
	width int
	start int
	end   int
}

// soft is the band under a whole changed line.
func (l *ReviewLineDomain) soft() (color.Color, bool) {
	switch {
	case l.Dimmed:
		return nil, false
	case l.Kind == LineRemoved:
		return canvas.ColourRemovedSoft, true
	case l.Kind == LineAdded:
		return canvas.ColourAddedSoft, true
	}
	return nil, false
}

// strong is the band under a Changed Word.
func (l *ReviewLineDomain) strong() color.Color {
	if l.Kind == LineRemoved {
		return canvas.ColourRemovedStrong
	}
	return canvas.ColourAddedStrong
}

// cells turns the text into cells: tabs fill up to the next multiple of tabWidth, control characters become the
// replacement character, wide characters keep their width.
func (l *ReviewLineDomain) cells() []cellVo {
	var cells []cellVo
	column := 0
	for position := 0; position < len(l.Text); {
		cluster, width := ansi.FirstGraphemeCluster(l.Text[position:], ansi.GraphemeWidth)
		start, end := position, position+len(cluster)
		position = end
		first, _ := utf8.DecodeRuneInString(cluster)
		switch {
		case cluster == "\t":
			for filled := tabWidth - column%tabWidth; filled > 0; filled-- {
				cells = append(cells, cellVo{text: " ", width: 1, start: start, end: end})
				column++
			}
		case unicode.IsControl(first):
			cells = append(cells, cellVo{text: replacementText, width: 1, start: start, end: end})
			column++
		default:
			if width == 0 {
				continue
			}
			cells = append(cells, cellVo{text: cluster, width: width, start: start, end: end})
			column += width
		}
	}
	return cells
}

// Render draws the text of the line into exactly textWidth columns starting offset columns into the line. The
// background of a cell is the current search match, a search match, a Changed Word's strong band, the line's soft
// band or none; the foreground is its syntax colour. A line cut at an edge shows an amber ‹ or › there.
func (l *ReviewLineDomain) Render(textWidth, offset int, matches []CellMarkVo, current *CellMarkVo) string {
	if textWidth <= 0 {
		return ""
	}
	soft, banded := l.soft()
	var out strings.Builder
	run := runVo{}
	flush := func() {
		out.WriteString(run.render())
		run = runVo{}
	}
	draw := func(text string, foreground color.Color, background color.Color) {
		if run.text != "" && (run.foreground != foreground || run.background != background) {
			flush()
		}
		run.foreground, run.background = foreground, background
		run.text += text
	}

	cells := l.cells()
	column, drawn, total, cutLeft := 0, 0, 0, false
	for _, cell := range cells {
		total += cell.width
	}
	for _, cell := range cells {
		cellStart := column
		column += cell.width
		if cellStart < offset {
			cutLeft = true
		}
		if cellStart < offset || cellStart+cell.width > offset+textWidth {
			// A wide character on an edge is not drawn half: its inside columns become spaces.
			inside := min(cellStart+cell.width, offset+textWidth) - max(cellStart, offset)
			for range max(inside, 0) {
				background := l.background(cell, matches, current, soft, banded)
				draw(" ", l.foreground(cell, background), background)
				drawn++
			}
			continue
		}
		background := l.background(cell, matches, current, soft, banded)
		draw(cell.text, l.foreground(cell, background), background)
		drawn += cell.width
	}
	for ; drawn < textWidth; drawn++ {
		draw(" ", canvas.ColourText, bandOrNone(soft, banded))
	}
	flush()
	line := out.String()
	if offset > 0 && cutLeft {
		line = amberAt(ansi.TruncateLeft(line, 1, ""), "‹", soft, banded, true)
	}
	if total > offset+textWidth {
		line = amberAt(ansi.Truncate(line, textWidth-1, ""), "›", soft, banded, false)
	}
	return line + strings.Repeat(" ", max(textWidth-ansi.StringWidth(line), 0))
}

// amberAt replaces the first or last column of a rendered line with an amber mark on the line's band.
func amberAt(rest, mark string, soft color.Color, banded bool, first bool) string {
	style := lipgloss.NewStyle().Foreground(canvas.ColourAmber)
	if banded {
		style = style.Background(soft)
	}
	if first {
		return style.Render(mark) + rest
	}
	return rest + style.Render(mark)
}

func bandOrNone(soft color.Color, banded bool) color.Color {
	if banded {
		return soft
	}
	return nil
}

// foreground is the text colour of a cell: its syntax colour, except on the strong bands and search marks, where only
// plain text keeps the 4.5:1 contrast.
func (l *ReviewLineDomain) foreground(cell cellVo, background color.Color) color.Color {
	if l.Dimmed {
		return canvas.ColourTextMuted
	}
	switch background {
	case canvas.ColourSearchCurrent, canvas.ColourSearchMatch, canvas.ColourRemovedStrong, canvas.ColourAddedStrong:
		return canvas.ColourText
	}
	for _, span := range l.Spans {
		if cell.start >= span.Start && cell.start < span.End {
			return span.Colour
		}
	}
	return canvas.ColourText
}

func (l *ReviewLineDomain) background(cell cellVo, matches []CellMarkVo, current *CellMarkVo, soft color.Color, banded bool) color.Color {
	switch {
	case current != nil && cell.start >= current.Start && cell.start < current.End:
		return canvas.ColourSearchCurrent
	case marked(cell, matches):
		return canvas.ColourSearchMatch
	case !l.Dimmed && l.changedWord(cell):
		return l.strong()
	}
	return bandOrNone(soft, banded)
}

func marked(cell cellVo, matches []CellMarkVo) bool {
	for _, match := range matches {
		if cell.start >= match.Start && cell.start < match.End {
			return true
		}
	}
	return false
}

func (l *ReviewLineDomain) changedWord(cell cellVo) bool {
	for _, word := range l.ChangedWords {
		if cell.start >= word.Start && cell.start < word.End {
			return true
		}
	}
	return false
}

// Prefix is the cursor bar, the line number, the − / + marker and the spacing before the text: numberWidth + 4
// columns on the line's band.
func (l *ReviewLineDomain) Prefix(numberWidth int, isCurrent bool) string {
	soft, banded := l.soft()
	base := lipgloss.NewStyle()
	if banded {
		base = base.Background(soft)
	}
	bar := base.Render(" ")
	if isCurrent {
		bar = base.Foreground(canvas.ColourAmber).Render("▌")
	}
	marker := base.Render(" ")
	switch {
	case l.Dimmed:
	case l.Kind == LineRemoved:
		marker = base.Foreground(canvas.ColourRose).Render("−")
	case l.Kind == LineAdded:
		marker = base.Foreground(canvas.ColourEmerald).Render("+")
	}
	return bar + base.Foreground(canvas.ColourTextSecondary).Render(fmt.Sprintf("%*d", numberWidth, l.Number)) + base.Render(" ") + marker + base.Render(" ")
}

// runVo is a stretch of cells that share their colours, drawn with one style.
type runVo struct {
	text       string
	foreground color.Color
	background color.Color
}

func (r *runVo) render() string {
	style := lipgloss.NewStyle().Foreground(r.foreground)
	if r.background != nil {
		style = style.Background(r.background)
	}
	return style.Render(r.text)
}
