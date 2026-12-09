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
	return line + paint(strings.Repeat(" ", max(width-ansi.StringWidth(line), 0)), canvas.ColourText, background)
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
		text := paint("Reviewing nothing yet · w pick a worktree", canvas.ColourTextMuted, nil)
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
		return padTo(" "+paint("Reviewing", canvas.ColourTextMuted, nil)+" "+paint("nothing yet", canvas.ColourText, nil), width)
	}
	split := p.settings.IsSplit(width)
	owner := sanitizer.SanitizeLine(p.worktree.OwnerName)
	if owner == "" {
		owner = sanitizer.SanitizeLine(p.worktree.Branch)
	}
	chip := paintBold(" "+owner+" ▾ ", canvas.ColourText, canvas.ColourBar)
	branch := paint(" "+sanitizer.SanitizeLine(p.worktree.Branch)+" → "+sanitizer.SanitizeLine(p.worktree.BaseBranch), canvas.ColourTextMuted, nil)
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
		return paintBold(" "+label+" ", canvas.ColourOnAmber, fill)
	}
	return paint(" "+label+" ", canvas.ColourButtonGrey, canvas.ColourBar)
}

func (p *ReviewPage) toolbarGroups(width int, split, labels bool) string {
	label := func(text string) string {
		if !labels {
			return ""
		}
		return paint(text+" ", canvas.ColourTextMuted, nil)
	}
	divider := paint("  │  ", canvas.ColourTextMuted, nil)
	scope := p.settings.Range()
	view := button("Split", split, canvas.ColourCyan) + " " + button("Unified", !split, canvas.ColourCyan)
	if width < splitMinimumWidth {
		view = button("Unified", true, canvas.ColourCyan) + paint(fmt.Sprintf(" auto: terminal is %d cols", width), canvas.ColourTextMuted, nil)
	}
	hidden := p.settings.IgnoreWhitespace()
	return label("scope") + button("All", scope == ChangeRangeAll, canvas.ColourAmber) + " " +
		button("Committed", scope == ChangeRangeCommitted, canvas.ColourAmber) + " " +
		button("Uncommitted", scope == ChangeRangeUncommitted, canvas.ColourAmber) +
		divider + label("view") + view +
		divider + label("whitespace") + button("Show", !hidden, canvas.ColourButtonGrey) + " " + button("Hide", hidden, canvas.ColourButtonGrey) + " "
}

func (p *ReviewPage) renderSearchLine(width int) string {
	line := canvas.OnBar(canvas.StyleAmber, " /"+sanitizer.SanitizeLine(p.search.Query()))
	if p.searchTyping {
		line += canvas.OnBar(canvas.StyleAmber, "▏")
	}
	if p.search.Query() != "" {
		status := p.search.Status()
		if len(p.search.Matches()) > 0 {
			status += " · n next · N previous · esc close"
		}
		line += canvas.OnBar(canvas.StyleText, "  ") + canvas.OnBar(canvas.StyleSecondary, status)
	}
	return padOn(line, width, canvas.ColourBar)
}

// --- panes -------------------------------------------------------------------------------------------------------

func (p *ReviewPage) renderPanes(width, height int) []string {
	listWidth := p.settings.FileListWidth(width)
	list := canvas.Pane(p.files.Title(), p.renderFileList(listWidth, height-2), listWidth, height, p.focusList)
	changes := canvas.Pane("", p.renderChanges(width-listWidth-2, height-2), width-listWidth, height, !p.focusList)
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

var statusColours = map[string]color.Color{"M": canvas.ColourAmber, "A": canvas.ColourEmerald, "D": canvas.ColourRose, "R": canvas.ColourCyan, "B": canvas.ColourTextSecondary}

func (p *ReviewPage) fileListLine(row FileListRowVo, selected bool, width int) string {
	var background color.Color
	if selected {
		background = canvas.ColourBar
	}
	space := paint(" ", canvas.ColourText, background)
	switch row.Kind {
	case FileListFolder:
		return padOn(strings.Repeat(" ", 2)+paint("▾", canvas.ColourTextSecondary, nil)+" "+paint(sanitizer.SanitizeLine(row.Folder)+"/", canvas.ColourTextSecondary, nil), width, nil)
	case FileListNote:
		colour := canvas.ColourTextMuted
		if row.NoteAmber {
			colour = canvas.ColourAmber
		}
		return padOn(strings.Repeat(" ", 6)+paint(row.Note, colour, nil), width, nil)
	}
	file := row.File
	gutterMark := space
	if selected {
		gutterMark = paint("▌", canvas.ColourAmber, background)
	}
	tick := space
	if file.Viewed {
		tick = paint("✓", canvas.ColourEmerald, background)
	}
	letter := file.StatusLetter()
	letterColour := statusColours[letter]
	nameColour := canvas.ColourText
	if file.Viewed {
		nameColour = canvas.ColourTextMuted
	}
	counts := paint("binary", canvas.ColourTextSecondary, background)
	if file.Binary && file.Viewed {
		counts = paint("binary", canvas.ColourTextMuted, background)
	}
	if !file.Binary {
		added, removed := canvas.ColourEmerald, canvas.ColourRose
		if file.Viewed {
			added, removed = canvas.ColourTextMuted, canvas.ColourTextMuted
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
	return padOn(left+paint(strings.Repeat(" ", gap), canvas.ColourText, background)+counts, width, background)
}

// --- changes -----------------------------------------------------------------------------------------------------

// --- picker ------------------------------------------------------------------------------------------------------
