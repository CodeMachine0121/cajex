package tui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const (
	// reviewChangesPane names the changes area as the pane a selection is made in.
	reviewChangesPane    = "changes"
	pickerTitle          = "Pick a worktree to review"
	pickerMinimumWidth   = 58
	pickerColumnGap      = 3
	numberColumnsMinimum = 2
	// prefixPadding is the columns around a line number: the cursor bar, a space, the marker and a space.
	prefixPadding = 4
	// minimumPanesWidth and minimumPanesHeight are the smallest page area that has room for the panes.
	minimumPanesWidth  = 40
	minimumPanesHeight = 5
)

var sanitizer terminaltext.TerminalTextSanitizer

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
	return line + paint(strings.Repeat(" ", max(width-ansi.StringWidth(line), 0)), colourText, background)
}

func (p *ReviewPage) View(width, height int) string {
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	if height == 0 {
		return ""
	}
	lines[0] = p.renderToolbar(width)
	if width < minimumPanesWidth || height < minimumPanesHeight {
		return strings.Join(lines, "\n")
	}
	switch {
	case p.chosen:
		panesHeight := height - 1
		if p.searchOpen && panesHeight > 3 {
			panesHeight--
			lines[height-1] = p.renderSearchLine(width)
		}
		for index, line := range p.renderPanes(width, panesHeight) {
			lines[1+index] = line
		}
	case !p.pickerOpen:
		text := paint("Reviewing nothing yet · w pick a worktree", colourTextMuted, nil)
		lines[(height+1)/2] = padTo(strings.Repeat(" ", max((width-ansi.StringWidth(text))/2, 0))+text, width)
	}
	if p.pickerOpen {
		lines = p.placePicker(lines, width, height)
	}
	for index := range lines {
		lines[index] = padTo(lines[index], width)
	}
	return strings.Join(lines, "\n")
}

// --- toolbar -----------------------------------------------------------------------------------------------------

func (p *ReviewPage) renderToolbar(width int) string {
	if !p.chosen {
		return padTo(" "+paint("Reviewing", colourTextMuted, nil)+" "+paint("nothing yet", colourText, nil), width)
	}
	split := p.settings.IsSplit(width)
	owner := sanitizer.SanitizeLine(p.worktree.OwnerName)
	if owner == "" {
		owner = sanitizer.SanitizeLine(p.worktree.Branch)
	}
	chip := paintBold(" "+owner+" ▾ ", colourText, colourBar)
	branch := paint(" "+sanitizer.SanitizeLine(p.worktree.Branch)+" → "+sanitizer.SanitizeLine(p.worktree.BaseBranch), colourTextMuted, nil)
	var left, right string
	for _, option := range []struct{ branch, labels bool }{{true, true}, {false, true}, {false, false}} {
		left = " " + chip
		if option.branch {
			left += branch
		}
		right = p.toolbarGroups(width, split, option.labels)
		if ansi.StringWidth(left)+ansi.StringWidth(right) <= width {
			break
		}
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 0)
	return padTo(left+strings.Repeat(" ", gap)+right, width)
}

func button(label string, filled bool, fill color.Color) string {
	if filled {
		return paintBold(" "+label+" ", colourOnAmber, fill)
	}
	return paint(" "+label+" ", colourButtonGrey, colourBar)
}

func (p *ReviewPage) toolbarGroups(width int, split, labels bool) string {
	label := func(text string) string {
		if !labels {
			return ""
		}
		return paint(text+" ", colourTextMuted, nil)
	}
	divider := paint("  │  ", colourTextMuted, nil)
	scope := p.settings.Range()
	view := button("Split", split, colourCyan) + " " + button("Unified", !split, colourCyan)
	if width < splitMinimumWidth {
		view = button("Unified", true, colourCyan) + paint(fmt.Sprintf(" auto: terminal is %d cols", width), colourTextMuted, nil)
	}
	hidden := p.settings.IgnoreWhitespace()
	return label("scope") + button("All", scope == ChangeRangeAll, colourAmber) + " " +
		button("Committed", scope == ChangeRangeCommitted, colourAmber) + " " +
		button("Uncommitted", scope == ChangeRangeUncommitted, colourAmber) +
		divider + label("view") + view +
		divider + label("whitespace") + button("Show", !hidden, colourButtonGrey) + " " + button("Hide", hidden, colourButtonGrey) + " "
}

func (p *ReviewPage) renderSearchLine(width int) string {
	line := onBar(styleAmber, " /"+sanitizer.SanitizeLine(p.search.Query()))
	if p.searchTyping {
		line += onBar(styleAmber, "▏")
	}
	if p.search.Query() != "" {
		status := p.search.Status()
		if len(p.search.Matches()) > 0 {
			status += " · n next · N previous · esc close"
		}
		line += onBar(styleText, "  ") + onBar(styleSecondary, status)
	}
	return padOn(line, width, colourBar)
}

// --- panes -------------------------------------------------------------------------------------------------------

func (p *ReviewPage) renderPanes(width, height int) []string {
	listWidth := p.settings.FileListWidth(width)
	list := pane(p.files.Title(), p.renderFileList(listWidth, height-2), listWidth, height, p.focusList)
	changes := pane("", p.renderChanges(width-listWidth-2, height-2), width-listWidth, height, !p.focusList)
	lines := make([]string, height)
	for index := range lines {
		lines[index] = list[index] + changes[index]
	}
	return lines
}

func (p *ReviewPage) renderFileList(width, height int) []string {
	rows := p.files.Rows()
	selectedRow := -1
	selected, _ := p.files.Selected()
	for index, row := range rows {
		if row.Kind == FileListFile && row.File.Path == selected.Path {
			selectedRow = index
		}
	}
	top := max(selectedRow-height+1, 0)
	lines := make([]string, 0, height)
	for index := top; index < len(rows) && len(lines) < height; index++ {
		lines = append(lines, p.fileListLine(rows[index], index == selectedRow && rows[index].Kind == FileListFile, width-2))
	}
	return lines
}

var statusColours = map[string]color.Color{"M": colourAmber, "A": colourEmerald, "D": colourRose, "R": colourCyan, "B": colourTextSecondary}

func (p *ReviewPage) fileListLine(row FileListRowVo, selected bool, width int) string {
	var background color.Color
	if selected {
		background = colourBar
	}
	space := paint(" ", colourText, background)
	switch row.Kind {
	case FileListFolder:
		return padOn(strings.Repeat(" ", 2)+paint("▾", colourTextSecondary, nil)+" "+paint(sanitizer.SanitizeLine(row.Folder)+"/", colourTextSecondary, nil), width, nil)
	case FileListNote:
		colour := color.Color(colourTextMuted)
		if row.NoteAmber {
			colour = colourAmber
		}
		return padOn(strings.Repeat(" ", 6)+paint(row.Note, colour, nil), width, nil)
	}
	file := row.File
	gutterMark := space
	if selected {
		gutterMark = paint("▌", colourAmber, background)
	}
	tick := space
	if file.Viewed {
		tick = paint("✓", colourEmerald, background)
	}
	letter := file.StatusLetter()
	letterColour := statusColours[letter]
	nameColour := color.Color(colourText)
	if file.Viewed {
		nameColour = colourTextMuted
	}
	counts := paint("binary", colourTextSecondary, background)
	if file.Binary && file.Viewed {
		counts = paint("binary", colourTextMuted, background)
	}
	if !file.Binary {
		added, removed := color.Color(colourEmerald), color.Color(colourRose)
		if file.Viewed {
			added, removed = colourTextMuted, colourTextMuted
		}
		counts = paint(fmt.Sprintf("+%d", file.AddedLines), added, background) + space + paint(fmt.Sprintf("−%d", file.RemovedLines), removed, background)
	}
	nameWidth := max(width-6-ansi.StringWidth(counts)-2, 1)
	name := ansi.Truncate(sanitizer.SanitizeLine(row.Name), nameWidth, "…")
	nameText := paint(name, nameColour, background)
	if selected {
		nameText = paintBold(name, nameColour, background)
	}
	left := gutterMark + space + tick + space + paintBold(letter, letterColour, background) + space + nameText
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(counts)-1, 1)
	return padOn(left+paint(strings.Repeat(" ", gap), colourText, background)+counts, width, background)
}

// --- changes -----------------------------------------------------------------------------------------------------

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
	left := onBar(styleText, " ") + paintBold(letter, letterColour, colourBar) + onBar(styleText, " ") + paintBold(sanitizer.SanitizeLine(pathName), colourText, colourBar)
	if !file.Binary {
		left += onBar(styleText, " ") + paint(fmt.Sprintf("+%d", file.AddedLines), colourEmerald, colourBar) +
			onBar(styleText, " ") + paint(fmt.Sprintf("−%d", file.RemovedLines), colourRose, colourBar)
	}
	language := p.colourer.Language(file.Path)
	if file.Binary {
		language = plainLanguage
	}
	viewed := paint("□ viewed (v)", colourTextSecondary, colourBar)
	if file.Viewed {
		viewed = paint("✓", colourEmerald, colourBar) + paint(" viewed (v)", colourTextSecondary, colourBar)
	}
	right := paint(language+" · ", colourTextSecondary, colourBar) + viewed + onBar(styleText, " ")
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return padOn(left+onBar(styleText, strings.Repeat(" ", gap))+right, width, colourBar)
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
		return []string{paint("loading…", colourTextMuted, nil)}
	case fileStateError:
		return []string{paint(sanitizer.SanitizeLine(p.fileMessage), colourRose, nil)}
	case fileStateWithheld:
		return []string{
			paintBold(fmt.Sprintf("This file changed %d lines.", file.AddedLines+file.RemovedLines), colourText, nil),
			paint("Opening it may take a moment.", colourTextSecondary, nil),
			"",
			paintBold(" enter  open anyway ", colourOnAmber, colourAmber) + "   " + paint(" ]  next file ", colourTextSecondary, colourBar),
		}
	case fileStateBinary:
		return []string{paint(file.BinaryText(), colourTextSecondary, nil)}
	case fileStateRenamed:
		return []string{paint("renamed, content unchanged", colourTextSecondary, nil)}
	case fileStateWhitespaceHidden:
		return []string{paint("only whitespace changed · press i to show it", colourTextSecondary, nil)}
	}
	return []string{paint("No changes", colourTextMuted, nil)}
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
func (p *ReviewPage) changesArea() (RectVo, bool) {
	if !p.chosen || p.pickerOpen || p.fileState != fileStateLines || p.document == nil || p.width < minimumPanesWidth || p.height < minimumPanesHeight {
		return RectVo{}, false
	}
	listWidth := p.settings.FileListWidth(p.width)
	// The toolbar, the pane's top border and the file bar lie above the rows.
	return RectVo{X: listWidth + 1, Y: 3, Width: max(p.width-listWidth-2, 1), Height: p.viewHeight()}, true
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
		bar = paint("▌", colourAmber, nil)
	}
	switch row.Kind {
	case RowNote:
		return padTo(bar+paint(sanitizer.SanitizeLine(row.Note), colourAmber, nil), width)
	case RowFold:
		if isCurrent {
			bar = paint("▌", colourAmber, colourFold)
		} else {
			bar = paint(" ", colourText, colourFold)
		}
		text := paint(fmt.Sprintf("⋯ %d unchanged lines · enter to expand", row.Fold.Count), colourTextSecondary, colourFold)
		return padOn(bar+text, width, colourFold)
	}
	if !split {
		return p.renderSide(index, row.Left, 0, width, numberWidth, isCurrent)
	}
	leftWidth := (width - 1) / 2
	left := p.renderSide(index, row.Left, sideLeft, leftWidth, numberWidth, isCurrent)
	right := p.renderSide(index, row.Right, sideRight, width-1-leftWidth, numberWidth, false)
	return left + paint("│", colourBorder, nil) + right
}

// renderSide is one side of a row in exactly width columns: its prefix, then the text; a missing side is blank.
func (p *ReviewPage) renderSide(index int, line *ReviewLineDomain, side, width, numberWidth int, isCurrent bool) string {
	if line == nil {
		if isCurrent {
			return paint("▌", colourAmber, nil) + strings.Repeat(" ", max(width-1, 0))
		}
		return strings.Repeat(" ", width)
	}
	marks, current := p.search.MarksOf(index, side)
	textWidth := max(width-numberWidth-prefixPadding, 1)
	return padTo(line.Prefix(numberWidth, isCurrent)+line.Render(textWidth, p.cursor.Offset(), marks, current), width)
}

// --- picker ------------------------------------------------------------------------------------------------------

// placePicker draws the picker box over the page.
func (p *ReviewPage) placePicker(page []string, width, height int) []string {
	project, _ := p.workspace.CurrentProject()
	rows := p.picker.Rows()
	var content []string
	boxWidth := min(width-4, pickerMinimumWidth)
	if len(rows) == 0 {
		content = []string{"", " " + paint(sanitizer.SanitizeLine("No worktrees in "+project.DisplayName()+" yet."), colourTextMuted, nil)}
	} else {
		ownerWidth, branchWidth := 0, 0
		for _, row := range rows {
			ownerWidth = max(ownerWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Owner)))
			branchWidth = max(branchWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Branch)))
		}
		content = []string{""}
		widest := 0
		for index, row := range rows {
			line := p.pickerLine(row, index == p.picker.SelectedIndex(), ownerWidth, branchWidth)
			widest = max(widest, ansi.StringWidth(line))
			content = append(content, line, "")
		}
		boxWidth = min(width-4, max(pickerMinimumWidth, widest+6))
		content = append(content, "", " "+paint(sanitizer.SanitizeLine("Only worktrees of "+project.DisplayName()+" are listed."), colourTextMuted, nil))
	}
	selectedRow := p.picker.SelectedIndex()*2 + 1
	for index := range content {
		if index == selectedRow && len(rows) > 0 {
			content[index] = padOn(content[index], boxWidth-2, colourBar)
		}
	}
	boxHeight := len(content) + 2
	block := pane(pickerTitle, content, boxWidth, boxHeight, true)
	x, y := max((width-boxWidth)/2, 0), max(1, (height-boxHeight)/3)
	return placeAt(page, block, x, y)
}

func (p *ReviewPage) pickerLine(row PickerRowVo, selected bool, ownerWidth, branchWidth int) string {
	var background color.Color
	if selected {
		background = colourBar
	}
	gutterMark := paint(" ", colourText, background)
	if selected {
		gutterMark = paint("▌", colourAmber, background)
	}
	owner := sanitizer.SanitizeLine(row.Owner)
	ownerText := paint(owner, colourText, background)
	if selected {
		ownerText = paintBold(owner, colourText, background)
	}
	branch := sanitizer.SanitizeLine(row.Branch)
	line := gutterMark + paint(" ", colourText, background) + ownerText +
		paint(strings.Repeat(" ", ownerWidth-ansi.StringWidth(owner)+pickerColumnGap), colourText, background) +
		paint(branch, colourTextMuted, background) +
		paint(strings.Repeat(" ", branchWidth-ansi.StringWidth(branch)+pickerColumnGap), colourText, background)
	if !row.HasCounts {
		return line + paint(row.Summary, colourText, background)
	}
	if row.Summary == "no changes" {
		return line + paint(row.Summary, colourTextMuted, background)
	}
	return line + paint(row.Summary, colourText, background) + paint("  ", colourText, background) +
		paint(fmt.Sprintf("+%d", row.Added), colourEmerald, background) + paint(" ", colourText, background) +
		paint(fmt.Sprintf("−%d", row.Removed), colourRose, background)
}
