package terminals

import (
	"slices"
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
	dividerMark      = "│"
	chooserTitle     = "New terminal"
	// tabRowLead is the blank column before the first tab; tabGap the blank columns between tabs.
	tabRowLead = 1
	tabGap     = 2
)

// tabSpanVo is where one tab sits on the tab row: its columns and the column of its ×.
type tabSpanVo struct {
	TabID       string
	Start, End  int
	CloseColumn int
}

// tabRowTargetVo is what a click on the tab row reaches: a tab, its × (Close), or "+ new terminal" (New).
type tabRowTargetVo struct {
	TabID string
	Close bool
	New   bool
}

// tabRowHitVo is the columns of the tab row's clickable parts, made by the same code that draws the row so a click and
// the drawing never drift.
type tabRowHitVo struct {
	tabs               []tabSpanVo
	newStart, newEnd   int
	visibleColumnLimit int
}

// At is what a click at the column reaches; false over nothing clickable or past the drawn row.
func (h tabRowHitVo) At(column int) (tabRowTargetVo, bool) {
	if column >= h.visibleColumnLimit {
		return tabRowTargetVo{}, false
	}
	for _, tab := range h.tabs {
		if column >= tab.Start && column < tab.End {
			return tabRowTargetVo{TabID: tab.TabID, Close: column == tab.CloseColumn}, true
		}
	}
	if column >= h.newStart && column < h.newEnd {
		return tabRowTargetVo{New: true}, true
	}
	return tabRowTargetVo{}, false
}

// View draws exactly width × height cells: the tab row, its underline, a blank row, then the current tab's Terminals
// (or the empty-state hint), and the chooser or the rename prompt over them when one is open.
func (p *TerminalsPage) View(width, height int) string {
	blank := strings.Repeat(" ", width)
	lines := make([]string, 0, height)
	tabRow, underline, _ := p.tabRows(width)
	notice := blank
	if focused, found := p.tabs.Focused(); found && p.streams[focused.ShellID] != nil {
		if note := p.streams[focused.ShellID].Screen().ScrolledBackNote(); note != "" {
			notice = canvas.Fit(canvas.Spread("", canvas.StyleAmber.Render(note)+" ", width), width)
		}
	}
	lines = append(lines, tabRow, underline, notice)
	lines = append(lines, p.areaLines(width, max(height-ShellAreaTopRows, 0))...)
	lines = lines[:min(len(lines), height)]
	switch {
	case p.chooser != nil:
		lines = canvas.PlaceOver(lines, p.renderChooser(width), width, height, canvas.Centred)
	case p.prompt != nil:
		lines = canvas.PlaceOver(lines, p.prompt.View(width), width, height, canvas.Centred)
	}
	return strings.Join(lines, "\n")
}

// tabRows draws the tab row and the amber underline of the current tab, and says where each clickable part lies. The
// right end shows the typing reminder and the Focused Terminal's folder; when the row is too narrow the folder goes
// first, then the reminder, then the tab text is cut.
func (p *TerminalsPage) tabRows(width int) (string, string, tabRowHitVo) {
	left, underline := strings.Repeat(" ", tabRowLead), strings.Repeat(" ", tabRowLead)
	hits := tabRowHitVo{visibleColumnLimit: width}
	column := tabRowLead
	current, hasCurrent := p.tabs.Current()
	for _, tab := range p.tabs.Tabs() {
		label := p.tabs.Label(tab)
		cellWidth := ansi.StringWidth(" " + label + "  × ")
		hits.tabs = append(hits.tabs, tabSpanVo{TabID: tab.TabID, Start: column, End: column + cellWidth, CloseColumn: column + 1 + ansi.StringWidth(label) + 2})
		if hasCurrent && tab.TabID == current.TabID {
			left += canvas.StyleTextBold.Render(" "+label+"  ×") + " "
			underline += canvas.StyleAmber.Render(strings.Repeat(underlineMark, cellWidth))
		} else {
			left += canvas.StyleSecondary.Render(" "+label+"  ") + canvas.StyleMuted.Render("×") + " "
			underline += strings.Repeat(" ", cellWidth)
		}
		left += strings.Repeat(" ", tabGap)
		underline += strings.Repeat(" ", tabGap)
		column += cellWidth + tabGap
	}
	left += canvas.StyleAmberBold.Render("+") + canvas.StyleMuted.Render(" "+newTerminalLabel)
	hits.newStart, hits.newEnd = column, column+ansi.StringWidth("+ "+newTerminalLabel)

	folder, badge := "", ""
	if focused, found := p.tabs.Focused(); found {
		folder = canvas.StyleMuted.Render(p.shortFolder(focused.WorkingDirectory))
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
			hits.visibleColumnLimit = ansi.StringWidth(left)
			return canvas.Spread(left, candidate+" ", width), canvas.Fit(underline, width), hits
		}
	}
	hits.visibleColumnLimit = min(ansi.StringWidth(left), width-1)
	return canvas.Fit(left, width), canvas.Fit(underline, width), hits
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

// areaLines is the area under the blank row: the current tab's Terminals with a column of margin on each side, a split
// one each under its name line with a muted divider between side-by-side ones, or the empty-state hint in the middle.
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
	area := canvas.RectVo{X: shellAreaLeftMargin, Y: 0, Width: max(width-shellAreaMarginTotal, 1), Height: height}
	panes := current.Layout.Panes(area)
	contents := map[string][]string{}
	for _, pane := range panes {
		contents[pane.ShellID] = p.paneLines(pane)
	}
	for row := range lines {
		lines[row] = canvas.Fit(strings.Repeat(" ", shellAreaLeftMargin)+p.areaRow(panes, contents, row, area), width)
	}
	return lines
}

// areaRow is one row of the area: the row of every pane it crosses, left to right, with the divider in the gaps.
func (p *TerminalsPage) areaRow(panes []PaneVo, contents map[string][]string, row int, area canvas.RectVo) string {
	crossing := slices.DeleteFunc(slices.Clone(panes), func(pane PaneVo) bool { return row < pane.Rect.Y || row >= pane.Rect.Y+pane.Rect.Height })
	slices.SortFunc(crossing, func(a, b PaneVo) int { return a.Rect.X - b.Rect.X })
	text, column := "", area.X
	for _, pane := range crossing {
		if pane.Rect.X > column {
			text += canvas.StyleMuted.Render(strings.Repeat(dividerMark, pane.Rect.X-column))
		}
		line := ""
		if index := row - pane.Rect.Y; index < len(contents[pane.ShellID]) {
			line = contents[pane.ShellID][index]
		}
		text += canvas.Fit(line, pane.Rect.Width)
		column = pane.Rect.X + pane.Rect.Width
	}
	return text
}

// paneLines are the rows of one Terminal's cell: its name line when the tab is split, then its screen.
func (p *TerminalsPage) paneLines(pane PaneVo) []string {
	var lines []string
	shell, _ := p.tabs.Shell(pane.ShellID)
	if pane.NameLine {
		lines = append(lines, p.nameLine(shell, pane.Rect.Width))
	}
	if stream := p.streams[pane.ShellID]; stream != nil {
		lines = append(lines, p.mouse.Highlight(pane.ShellID, stream.Screen().Lines(shell.Exited))...)
	}
	return lines
}

// nameLine is the top line of a Terminal of a split tab: its name, amber when focused, and the typing reminder while it
// is typed into.
func (p *TerminalsPage) nameLine(shell ShellDto, width int) string {
	focused, _ := p.tabs.Focused()
	if shell.ShellID != focused.ShellID {
		return canvas.StyleSecondary.Render(" " + shell.TabLabel())
	}
	badge := ""
	if shell.ShellID == p.typingID {
		badge = canvas.StyleAmber.Render(typingBadge) + " "
	}
	return canvas.Spread(canvas.StyleAmberBold.Render(" "+shell.TabLabel()), badge, width)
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
