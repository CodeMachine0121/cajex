package review

import (
	"fmt"
	"image/color"
	"slices"

	"charm.land/lipgloss/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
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

// Covers is true for a byte inside the mark.
func (m CellMarkVo) Covers(position int) bool { return position >= m.Start && position < m.End }

// bands are the background under the whole line and the one under its Changed Words; nil for none.
func (l *ReviewLineDomain) bands() (soft, strong color.Color) {
	switch {
	case l.Dimmed:
		return nil, nil
	case l.Kind == LineRemoved:
		return canvas.ColourRemovedSoft, canvas.ColourRemovedStrong
	case l.Kind == LineAdded:
		return canvas.ColourAddedSoft, canvas.ColourAddedStrong
	}
	return nil, nil
}

// Render draws the text of the line into exactly textWidth columns starting offset columns into the line. The
// background of a cell is the current search match, a search match, a Changed Word's strong band, the line's soft
// band or none. Its foreground is its syntax colour, except on a mark or a strong band, where only plain text keeps the
// 4.5:1 contrast. A line cut at an edge shows an amber ‹ or › there.
func (l *ReviewLineDomain) Render(textWidth, offset int, matches []CellMarkVo, current *CellMarkVo) string {
	if textWidth <= 0 {
		return ""
	}
	soft, strong := l.bands()
	row := NewCellRowDomain(offset, textWidth, soft)
	for position := 0; position < len(l.Text); {
		cell := newCellVo(l.Text, position, row.Column())
		position = cell.end
		background := soft
		switch {
		case current != nil && current.Covers(cell.start):
			background = canvas.ColourSearchCurrent
		case slices.ContainsFunc(matches, func(match CellMarkVo) bool { return match.Covers(cell.start) }):
			background = canvas.ColourSearchMatch
		case slices.ContainsFunc(l.ChangedWords, func(word WordRangeDto) bool { return word.Covers(cell.start) }):
			background = strong
		}
		foreground := canvas.ColourText
		if l.Dimmed {
			foreground = canvas.ColourTextMuted
		} else if span := slices.IndexFunc(l.Spans, func(span SyntaxSpanVo) bool { return span.Covers(cell.start) }); span >= 0 && background == soft {
			foreground = l.Spans[span].Colour
		}
		row.Draw(cell, foreground, background)
	}
	return row.Finish()
}

// Prefix is the cursor bar, the line number, the − / + marker and the spacing before the text: numberWidth + 4
// columns on the line's band.
func (l *ReviewLineDomain) Prefix(numberWidth int, isCurrent bool) string {
	base := lipgloss.NewStyle()
	if soft, _ := l.bands(); soft != nil {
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
