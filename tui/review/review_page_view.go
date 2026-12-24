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
	lines[0] = p.target.View(width)
	layout := ReviewLayoutVo{Width: width, Height: height, HasSearchLine: p.searchOpen}
	if !layout.HasRoomForPanes() {
		return strings.Join(lines, "\n")
	}
	switch {
	case p.target.IsChosen():
		if p.searchOpen {
			lines[height-1] = p.renderSearchLine(width)
		}
		listWidth, panesHeight := layout.FileListWidth(), layout.PanesHeight()
		list := canvas.Pane(p.files.Title(), p.renderFileList(listWidth, panesHeight-2), listWidth, panesHeight, p.focusList)
		changes := canvas.Pane("", p.renderChanges(width-listWidth-2, panesHeight-2), width-listWidth, panesHeight, !p.focusList)
		for index := range list {
			lines[toolbarHeight+index] = list[index] + changes[index]
		}
	case !p.pickerOpen:
		text := paint("Reviewing nothing yet · w pick a worktree", canvas.ColourTextMuted, nil)
		lines[(height+1)/2] = padTo(canvas.Centre(text, width), width)
	}
	if p.pickerOpen {
		lines = p.placePicker(lines, width, height)
	}
	for index := range lines {
		lines[index] = padTo(lines[index], width)
	}
	return strings.Join(lines, "\n")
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
