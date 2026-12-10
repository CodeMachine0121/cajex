package terminals

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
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
		if note := p.streams[current.ShellID].Screen().ScrolledBackNote(); note != "" {
			notice = canvas.Fit(canvas.Spread("", canvas.StyleAmber.Render(note)+" ", width), width)
		}
	}
	lines = append(lines, tabRow, underline, notice)
	lines = append(lines, p.areaLines(width, max(height-ShellAreaTopRows, 0))...)
	lines = lines[:min(len(lines), height)]
	if p.chooser != nil {
		lines = canvas.PlaceOver(lines, p.renderChooser(width), width, height, canvas.Centred)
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
			left += canvas.StyleTextBold.Render(" "+tab.TabLabel()+"  ×") + " "
			underline += canvas.StyleAmber.Render(strings.Repeat(underlineMark, cellWidth))
		} else {
			left += canvas.StyleSecondary.Render(" "+tab.TabLabel()+"  ") + canvas.StyleMuted.Render("×") + " "
			underline += strings.Repeat(" ", cellWidth)
		}
		left += "  "
		underline += "  "
	}
	left += canvas.StyleAmberBold.Render("+") + canvas.StyleMuted.Render(" "+newTerminalLabel)

	folder, badge := "", ""
	if hasCurrent {
		folder = canvas.StyleMuted.Render(p.shortFolder(current.WorkingDirectory))
	}
	if _, typing := p.Typing(); typing {
		badge = canvas.StyleAmber.Render(typingBadge)
	}
	right := badge
	if badge != "" && folder != "" {
		right += "  "
	}
	right += folder
	for _, candidate := range []string{right, badge} {
		if ansi.StringWidth(left)+ansi.StringWidth(candidate)+2 <= width {
			return canvas.Spread(left, candidate+" ", width), canvas.Fit(underline, width)
		}
	}
	return canvas.Fit(left, width), canvas.Fit(underline, width)
}

// shortFolder is the folder made safe to draw, with the home folder shortened to ~.
func (p *TerminalsPage) shortFolder(folder string) string {
	var sanitizer terminaltext.TerminalTextSanitizer
	folder = sanitizer.SanitizeLine(folder)
	home := p.userHome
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
			text := canvas.StyleMuted.Render(emptyHint)
			pad := max((width-ansi.StringWidth(text))/2, 0)
			lines[height/2] = canvas.Fit(strings.Repeat(" ", pad)+text, width)
		}
		return lines
	}
	for index, row := range p.mouse.Highlight(current.ShellID, p.streams[current.ShellID].Screen().Lines(current.Exited)) {
		if index >= height {
			break
		}
		lines[index] = canvas.Fit(strings.Repeat(" ", shellAreaLeftMargin)+row, width)
	}
	return lines
}

// renderChooser draws the place chooser: the project folder first, then each repository's folder with its worktrees
// under it, the highlighted row amber.
func (p *TerminalsPage) renderChooser(width int) []string {
	boxWidth := min(chooserWidth, width-2)
	labelWidth := 0
	for _, row := range p.chooser.Rows() {
		labelWidth = max(labelWidth, ansi.StringWidth(row.DisplayLabel()))
	}
	lines := []string{""}
	for index, row := range p.chooser.Rows() {
		label := row.DisplayLabel() + strings.Repeat(" ", labelWidth-ansi.StringWidth(row.DisplayLabel()))
		if index == p.chooser.Index() {
			lines = append(lines, canvas.Gutter(true, true)+canvas.StyleAmberBold.Render(label+"  "+row.Folder))
			continue
		}
		lines = append(lines, canvas.Gutter(false, true)+canvas.StyleSecondary.Render(label)+"  "+canvas.StyleMuted.Render(row.Folder))
	}
	return canvas.Pane(chooserTitle, lines, boxWidth, len(lines)+2, true)
}
