package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const (
	chooserWidth     = 72
	typingBadge      = "TYPING · ctrl+g to leave"
	newTerminalLabel = "new terminal"
	emptyHint        = "No terminals · ctrl+t opens one"
	underlineMark    = "▔"
	chooserTitle     = "New terminal"
)

// View draws exactly width × height cells: the tab row, its underline, a blank row, then the current shell's screen
// (or the empty-state hint), and the chooser over it when it is open.
func (p *TerminalsPage) View(width, height int) string {
	blank := strings.Repeat(" ", width)
	lines := make([]string, 0, height)
	tabRow, underline := p.tabRows(width)
	notice := blank
	if current, found := p.tabs.Current(); found && p.streams[current.ShellID] != nil {
		if note := p.streams[current.ShellID].screen.ScrolledBackNote(); note != "" {
			notice = fit(spread("", styleAmber.Render(note)+" ", width), width)
		}
	}
	lines = append(lines, tabRow, underline, notice)
	lines = append(lines, p.areaLines(width, max(height-shellAreaTopRows, 0))...)
	lines = lines[:min(len(lines), height)]
	if p.chooser != nil {
		lines = placeOver(lines, p.renderChooser(width), width, height, centred)
	}
	return strings.Join(lines, "\n")
}

// tabRows draws the tab row and the amber underline of the current tab. The right end shows the typing reminder and the
// current tab's folder; when the row is too narrow the folder goes first, then the reminder, then the tab text is cut.
func (p *TerminalsPage) tabRows(width int) (string, string) {
	left, underline := " ", " "
	current, hasCurrent := p.tabs.Current()
	for _, tab := range p.tabs.Tabs() {
		label := " " + tab.TabLabel() + "  × "
		cellWidth := ansi.StringWidth(label)
		if hasCurrent && tab.ShellID == current.ShellID {
			left += styleTextBold.Render(" "+tab.TabLabel()+"  ×") + " "
			underline += styleAmber.Render(strings.Repeat(underlineMark, cellWidth))
		} else {
			left += styleSecondary.Render(" "+tab.TabLabel()+"  ") + styleMuted.Render("×") + " "
			underline += strings.Repeat(" ", cellWidth)
		}
		left += "  "
		underline += "  "
	}
	left += styleAmberBold.Render("+") + styleMuted.Render(" "+newTerminalLabel)

	folder, badge := "", ""
	if hasCurrent {
		folder = styleMuted.Render(p.shortFolder(current.WorkingDirectory))
	}
	if _, typing := p.Typing(); typing {
		badge = styleAmber.Render(typingBadge)
	}
	right := badge
	if badge != "" && folder != "" {
		right += "  "
	}
	right += folder
	for _, candidate := range []string{right, badge} {
		if ansi.StringWidth(left)+ansi.StringWidth(candidate)+2 <= width {
			return spread(left, candidate+" ", width), fit(underline, width)
		}
	}
	return fit(left, width), fit(underline, width)
}

// shortFolder is the folder made safe to draw, with the home folder shortened to ~.
func (p *TerminalsPage) shortFolder(folder string) string {
	var sanitizer terminaltext.TerminalTextSanitizer
	folder = sanitizer.SanitizeLine(folder)
	home := p.cfg.UserHome
	switch {
	case home == "":
		return folder
	case folder == home:
		return "~"
	case strings.HasPrefix(folder, strings.TrimSuffix(home, "/")+"/"):
		return "~" + strings.TrimPrefix(folder, strings.TrimSuffix(home, "/"))
	}
	return folder
}

// areaLines is the area under the blank row: the current shell's screen with a column of margin on each side, or the
// empty-state hint in the middle.
func (p *TerminalsPage) areaLines(width, height int) []string {
	current, hasCurrent := p.tabs.Current()
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	if !hasCurrent {
		if height > 0 {
			text := styleMuted.Render(emptyHint)
			pad := max((width-ansi.StringWidth(text))/2, 0)
			lines[height/2] = fit(strings.Repeat(" ", pad)+text, width)
		}
		return lines
	}
	for index, row := range p.mouse.Highlight(current.ShellID, p.streams[current.ShellID].screen.Lines(current.Exited)) {
		if index >= height {
			break
		}
		lines[index] = fit(strings.Repeat(" ", shellAreaLeftMargin)+row, width)
	}
	return lines
}

// renderChooser draws the place chooser: the project folder first, then each worktree, the highlighted row amber.
func (p *TerminalsPage) renderChooser(width int) []string {
	boxWidth := min(chooserWidth, width-2)
	labelWidth := 0
	for _, row := range p.chooser.Rows() {
		labelWidth = max(labelWidth, ansi.StringWidth(row.Label))
	}
	lines := []string{""}
	for index, row := range p.chooser.Rows() {
		label := row.Label + strings.Repeat(" ", labelWidth-ansi.StringWidth(row.Label))
		if index == p.chooser.Index() {
			lines = append(lines, gutter(true, true)+styleAmberBold.Render(label+"  "+row.Folder))
			continue
		}
		lines = append(lines, gutter(false, true)+styleSecondary.Render(label)+"  "+styleMuted.Render(row.Folder))
	}
	return pane(chooserTitle, lines, boxWidth, len(lines)+2, true)
}
