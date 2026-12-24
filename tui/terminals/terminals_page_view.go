package terminals

import (
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	typingBadge = "TYPING · ctrl+g to leave"
	emptyHint   = "No terminals · ctrl+t opens one"
)

// View draws exactly width × height cells: the tab row, its underline, a row for a note, then the current tab's
// Terminals with a column of margin on each side (or the empty-state hint), and the chooser or the rename prompt over
// them when one is open.
func (p *TerminalsPage) View(width, height int) string {
	tabRow, note := p.tabRow(width), ""
	focused, _ := p.tabs.Focused()
	if shown, hasScreen := p.live.Screen(focused.ShellID); hasScreen && shown.ScrolledBackNote() != "" {
		note = canvas.Spread("", canvas.StyleAmber.Render(shown.ScrolledBackNote())+" ", width)
	}
	lines := []string{tabRow.Text, tabRow.Underline, canvas.Fit(note, width)}

	area := canvas.RectVo{Width: max(width-shellAreaMarginTotal, 1), Height: max(height-ShellAreaTopRows, 0)}
	if current, hasCurrent := p.tabs.Current(); hasCurrent {
		contents := map[string][]string{}
		for _, pane := range current.Layout.Panes(area) {
			if pane.HasNameLine {
				reminder := ""
				if pane.ShellID == p.live.TypingID() {
					reminder = canvas.StyleAmber.Render(typingBadge) + " "
				}
				contents[pane.ShellID] = []string{p.tabs.NameLine(pane.ShellID, reminder, pane.Rect.Width)}
			}
			shell, _ := p.tabs.Shell(pane.ShellID)
			if shown, hasScreen := p.live.Screen(pane.ShellID); hasScreen {
				contents[pane.ShellID] = append(contents[pane.ShellID], p.mouse.Highlight(pane.ShellID, shown.Lines(shell.Exited))...)
			}
		}
		for _, row := range current.Layout.View(area, contents) {
			lines = append(lines, canvas.Fit(strings.Repeat(" ", shellAreaLeftMargin)+row, width))
		}
	} else {
		hint := make([]string, area.Height+1)
		hint[area.Height/2] = canvas.Centre(canvas.StyleMuted.Render(emptyHint), width)
		for _, row := range hint[:area.Height] {
			lines = append(lines, canvas.Fit(row, width))
		}
	}
	lines = lines[:min(len(lines), height)]
	switch {
	case p.chooser != nil:
		lines = canvas.PlaceOver(lines, p.chooser.View(width), width, height, canvas.Centred)
	case p.prompt != nil:
		lines = canvas.PlaceOver(lines, p.prompt.View(width), width, height, canvas.Centred)
	}
	return strings.Join(lines, "\n")
}

// tabRow is the tab row in a page of this width, with the typing reminder and the Focused Terminal's folder.
func (p *TerminalsPage) tabRow(width int) TabRowVo {
	folder, reminder := "", ""
	if focused, found := p.tabs.Focused(); found {
		folder = canvas.StyleMuted.Render(focused.DisplayFolder(p.userHome))
	}
	if _, typing := p.Typing(); typing {
		reminder = canvas.StyleAmber.Render(typingBadge)
	}
	return NewTabRowVo(p.tabs, reminder, folder, width)
}
