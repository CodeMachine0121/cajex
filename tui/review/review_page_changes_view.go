package review

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// renderChanges is the inside of the changes pane: the file bar, then the rows or a screen.
func (p *ReviewPage) renderChanges(width, height int) []string {
	if p.openPath == "" {
		return p.centred(p.screenLines(), width, height)
	}
	lines := []string{p.renderFileBar(width)}
	if p.fileState == fileStateLines && p.document != nil {
		return append(lines, p.renderRows(width, height-1)...)
	}
	return append(lines, p.centred(p.screenLines(), width, height-1)...)
}

func (p *ReviewPage) renderFileBar(width int) string {
	file := p.openFile
	if listed, found := p.files.Lookup(p.openPath); found {
		file = listed
	}
	letter := file.StatusLetter()
	letterColour := statusColours[letter]
	pathName := file.Path
	if file.Kind == ChangeKindRenamed && file.OldPath != "" {
		pathName = file.OldPath + " → " + file.Path
	}
	left := canvas.OnBar(canvas.StyleText, " ") + paintBold(letter, letterColour, canvas.ColourBar) + canvas.OnBar(canvas.StyleText, " ") + paintBold(sanitizer.SanitizeLine(pathName), canvas.ColourText, canvas.ColourBar)
	if !file.Binary {
		left += canvas.OnBar(canvas.StyleText, " ") + paint(fmt.Sprintf("+%d", file.AddedLines), canvas.ColourEmerald, canvas.ColourBar) +
			canvas.OnBar(canvas.StyleText, " ") + paint(fmt.Sprintf("−%d", file.RemovedLines), canvas.ColourRose, canvas.ColourBar)
	}
	language := p.colourer.Language(file.Path)
	if file.Binary {
		language = plainLanguage
	}
	viewed := paint("□ viewed (v)", canvas.ColourTextSecondary, canvas.ColourBar)
	if file.Viewed {
		viewed = paint("✓", canvas.ColourEmerald, canvas.ColourBar) + paint(" viewed (v)", canvas.ColourTextSecondary, canvas.ColourBar)
	}
	if file.ViewedByAgent != "" {
		viewed = paint(noteViewedBy+sanitizer.SanitizeLine(file.ViewedByAgent)+" · ", canvas.ColourTextMuted, canvas.ColourBar) + viewed
	}
	right := paint(language+" · ", canvas.ColourTextSecondary, canvas.ColourBar) + viewed + canvas.OnBar(canvas.StyleText, " ")
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return padOn(left+canvas.OnBar(canvas.StyleText, strings.Repeat(" ", gap))+right, width, canvas.ColourBar)
}

// centred puts the lines in the middle of the area.
func (p *ReviewPage) centred(content []string, width, height int) []string {
	lines := make([]string, height)
	top := max((height-len(content))/2, 0)
	for index := range lines {
		lines[index] = ""
		if index >= top && index-top < len(content) {
			text := content[index-top]
			lines[index] = strings.Repeat(" ", max((width-ansi.StringWidth(text))/2, 0)) + text
		}
	}
	return lines
}

// screenLines is what the changes area says when there is no document to show.
func (p *ReviewPage) screenLines() []string {
	file := p.openFile
	switch p.fileState {
	case fileStateLoading:
		return []string{paint("loading…", canvas.ColourTextMuted, nil)}
	case fileStateError:
		return []string{paint(sanitizer.SanitizeLine(p.fileMessage), canvas.ColourRose, nil)}
	case fileStateWithheld:
		return []string{
			paintBold(fmt.Sprintf("This file changed %d lines.", file.AddedLines+file.RemovedLines), canvas.ColourText, nil),
			paint("Opening it may take a moment.", canvas.ColourTextSecondary, nil),
			"",
			paintBold(" enter  open anyway ", canvas.ColourOnAmber, canvas.ColourAmber) + "   " + paint(" ]  next file ", canvas.ColourTextSecondary, canvas.ColourBar),
		}
	case fileStateBinary:
		return []string{paint(file.BinaryText(), canvas.ColourTextSecondary, nil)}
	case fileStateRenamed:
		return []string{paint("renamed, content unchanged", canvas.ColourTextSecondary, nil)}
	case fileStateWhitespaceHidden:
		return []string{paint("only whitespace changed · press i to show it", canvas.ColourTextSecondary, nil)}
	}
	return []string{paint("No changes", canvas.ColourTextMuted, nil)}
}

// renderRows draws the document rows from the cursor's top, with the text the Developer is selecting marked.
func (p *ReviewPage) renderRows(width, height int) []string {
	rows := p.rows()
	numberWidth := p.numberWidth()
	split := p.settings.IsSplit(p.width)
	lines := make([]string, 0, height)
	for index := p.cursor.Top(); index < len(rows) && len(lines) < height; index++ {
		lines = append(lines, p.renderRow(index, rows[index], width, numberWidth, split))
	}
	return p.mouse.Highlight(reviewChangesPane, lines)
}

// numberWidth is the columns of the line numbers: wide enough for the document's widest number.
func (p *ReviewPage) numberWidth() int {
	return max(len(fmt.Sprint(p.document.MaxNumber())), numberColumnsMinimum)
}

// changesArea is where the document rows are drawn on the page: inside the changes pane's border, under the file bar;
// false while no document is shown.
func (p *ReviewPage) changesArea() (canvas.RectVo, bool) {
	if !p.chosen || p.pickerOpen || p.fileState != fileStateLines || p.document == nil || p.width < minimumPanesWidth || p.height < minimumPanesHeight {
		return canvas.RectVo{}, false
	}
	listWidth := p.settings.FileListWidth(p.width)
	// The toolbar, the pane's top border and the file bar lie above the rows.
	return canvas.RectVo{X: listWidth + 1, Y: 3, Width: max(p.width-listWidth-2, 1), Height: p.viewHeight()}, true
}

// ViewTop is the document row on the changes area's first row.
func (p *ReviewPage) ViewTop() int { return p.cursor.Top() }

// LineCount is how many rows the document has in the current view.
func (p *ReviewPage) LineCount() int { return len(p.rows()) }

// ScrollView scrolls the changes area as the wheel does: the Current Line stays on screen.
func (p *ReviewPage) ScrollView(lines int) { p.cursor.Scroll(p.rows(), lines, p.viewHeight()) }

// PlainLine is a document row as the changes area draws it, without styles and without the Current Line's bar.
func (p *ReviewPage) PlainLine(index int) string {
	rows := p.rows()
	area, shown := p.changesArea()
	if !shown || index < 0 || index >= len(rows) {
		return ""
	}
	plain := ansi.Strip(p.renderRow(index, rows[index], area.Width, p.numberWidth(), p.settings.IsSplit(p.width)))
	return strings.Replace(plain, "▌", " ", 1)
}

func (p *ReviewPage) renderRow(index int, row ReviewRowVo, width, numberWidth int, split bool) string {
	isCurrent := index == p.cursor.Index()
	bar := " "
	if isCurrent {
		bar = paint("▌", canvas.ColourAmber, nil)
	}
	switch row.Kind {
	case RowNote:
		return padTo(bar+paint(sanitizer.SanitizeLine(row.Note), canvas.ColourAmber, nil), width)
	case RowFold:
		if isCurrent {
			bar = paint("▌", canvas.ColourAmber, canvas.ColourFold)
		} else {
			bar = paint(" ", canvas.ColourText, canvas.ColourFold)
		}
		text := paint(fmt.Sprintf("⋯ %d unchanged lines · enter to expand", row.Fold.Count), canvas.ColourTextSecondary, canvas.ColourFold)
		return padOn(bar+text, width, canvas.ColourFold)
	}
	if !split {
		return p.renderSide(index, row.Left, 0, width, numberWidth, isCurrent)
	}
	leftWidth := (width - 1) / 2
	left := p.renderSide(index, row.Left, sideLeft, leftWidth, numberWidth, isCurrent)
	right := p.renderSide(index, row.Right, sideRight, width-1-leftWidth, numberWidth, false)
	return left + paint("│", canvas.ColourBorder, nil) + right
}

// renderSide is one side of a row in exactly width columns: its prefix, then the text; a missing side is blank.
func (p *ReviewPage) renderSide(index int, line *ReviewLineDomain, side, width, numberWidth int, isCurrent bool) string {
	if line == nil {
		if isCurrent {
			return paint("▌", canvas.ColourAmber, nil) + strings.Repeat(" ", max(width-1, 0))
		}
		return strings.Repeat(" ", width)
	}
	marks, current := p.search.MarksOf(index, side)
	textWidth := max(width-numberWidth-prefixPadding, 1)
	return padTo(line.Prefix(numberWidth, isCurrent)+line.Render(textWidth, p.cursor.Offset(), marks, current), width)
}
