package terminals

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	newTerminalLabel = "new terminal"
	underlineMark    = "▔"
	// tabRowLead is the blank column before the first tab; tabGap the blank columns between tabs.
	tabRowLead = 1
	tabGap     = 2
)

// tabRowTargetVo is what a click on the tab row reaches: a tab, its ×, or "+ new terminal".
type tabRowTargetVo struct {
	TabID         string
	IsCloseMark   bool
	IsNewTerminal bool
}

// tabRowPartVo is the columns of one clickable part of the row, from Start up to End.
type tabRowPartVo struct {
	Start, End int
	Target     tabRowTargetVo
}

// TabRowVo is the tab row as drawn: its text, the amber underline of the current tab under it, and where its clickable
// parts lie, made together so a click and the drawing never drift.
type TabRowVo struct {
	Text      string
	Underline string
	parts     []tabRowPartVo
	// drawnEnd is the column the tabs and the button are drawn up to; what lies past it is cut off.
	drawnEnd int
}

// NewTabRowVo draws the tabs and the button for a new terminal, with the reminder and the folder (both styled, either
// may be empty) at the right end. When the row is too narrow the folder goes first, then the reminder, then the tab
// text is cut.
func NewTabRowVo(tabs *TerminalTabsDomain, reminder, folder string, width int) TabRowVo {
	row := TabRowVo{}
	text, underline, column := strings.Repeat(" ", tabRowLead), strings.Repeat(" ", tabRowLead), tabRowLead
	current, _ := tabs.Current()
	for _, tab := range tabs.Tabs() {
		label := tabs.Label(tab)
		closeColumn := column + ansi.StringWidth(" "+label+"  ")
		end := closeColumn + ansi.StringWidth("× ")
		row.parts = append(row.parts,
			tabRowPartVo{Start: closeColumn, End: closeColumn + 1, Target: tabRowTargetVo{TabID: tab.TabID, IsCloseMark: true}},
			tabRowPartVo{Start: column, End: end, Target: tabRowTargetVo{TabID: tab.TabID}})
		if tab.TabID == current.TabID {
			text += canvas.StyleTextBold.Render(" "+label+"  ×") + " "
			underline += canvas.StyleAmber.Render(strings.Repeat(underlineMark, end-column))
		} else {
			text += canvas.StyleSecondary.Render(" "+label+"  ") + canvas.StyleMuted.Render("×") + " "
			underline += strings.Repeat(" ", end-column)
		}
		text += strings.Repeat(" ", tabGap)
		underline += strings.Repeat(" ", tabGap)
		column = end + tabGap
	}
	text += canvas.StyleAmberBold.Render("+") + canvas.StyleMuted.Render(" "+newTerminalLabel)
	drawnEnd := ansi.StringWidth(text)
	row.parts = append(row.parts, tabRowPartVo{Start: column, End: drawnEnd, Target: tabRowTargetVo{IsNewTerminal: true}})
	row.Underline = canvas.Fit(underline, width)

	both := reminder + folder
	if reminder != "" && folder != "" {
		both = reminder + "  " + folder
	}
	for _, right := range []string{both, reminder} {
		if drawnEnd+ansi.StringWidth(right)+2 <= width {
			row.Text, row.drawnEnd = canvas.Spread(text, right+" ", width), drawnEnd
			return row
		}
	}
	row.Text, row.drawnEnd = canvas.Fit(text, width), min(drawnEnd, width-1)
	return row
}

// At is what a click at the column reaches; false over nothing clickable or past the drawn row.
func (r TabRowVo) At(column int) (tabRowTargetVo, bool) {
	index := slices.IndexFunc(r.parts, func(part tabRowPartVo) bool { return column >= part.Start && column < part.End })
	if index < 0 || column >= r.drawnEnd {
		return tabRowTargetVo{}, false
	}
	return r.parts[index].Target, true
}
