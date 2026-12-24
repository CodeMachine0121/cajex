package terminals

import (
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	// MinPaneColumns and MinPaneRows are the smallest screen a Terminal of a split may have.
	MinPaneColumns = 20
	MinPaneRows    = 5
	// dividerColumns separate Terminals side by side; stacked ones are separated by the lower one's name line.
	dividerColumns = 1
	nameLineRows   = 1
	dividerMark    = "│"
)

// SplitDirectionVo is which way a Terminal is split.
type SplitDirectionVo int

const (
	// SplitSideBySide halves the area into left and right (v).
	SplitSideBySide SplitDirectionVo = iota + 1
	// SplitStacked halves the area into top and bottom (s).
	SplitStacked
)

// SplitLayoutVo is the TUI copy of a tab's tree: a leaf names one shell; a node halves its area between First (left or
// top) and Second (right or bottom). It is the only code that turns a tree into rectangles.
type SplitLayoutVo struct {
	ShellID   string
	Direction SplitDirectionVo
	First     *SplitLayoutVo
	Second    *SplitLayoutVo
}

// PaneVo is where one Terminal of a tab is drawn: its whole cell, the screen inside it, and whether the cell starts
// with a name line (every Terminal of a split tab has one; a lone Terminal has none).
type PaneVo struct {
	ShellID     string
	Rect        canvas.RectVo
	Screen      canvas.RectVo
	HasNameLine bool
}

// IsLeaf says whether the layout names one shell.
func (l SplitLayoutVo) IsLeaf() bool { return l.First == nil }

// ShellIDs are the shells of the layout, left to right and top to bottom.
func (l SplitLayoutVo) ShellIDs() []string {
	if l.IsLeaf() {
		return []string{l.ShellID}
	}
	return append(l.First.ShellIDs(), l.Second.ShellIDs()...)
}

// Panes are the rectangles of every Terminal of the tab within the area, left to right and top to bottom.
func (l SplitLayoutVo) Panes(area canvas.RectVo) []PaneVo {
	if l.IsLeaf() {
		return []PaneVo{{ShellID: l.ShellID, Rect: area, Screen: area}}
	}
	return l.splitPanes(area)
}

func (l SplitLayoutVo) splitPanes(area canvas.RectVo) []PaneVo {
	if l.IsLeaf() {
		screen := canvas.RectVo{X: area.X, Y: area.Y + nameLineRows, Width: area.Width, Height: max(area.Height-nameLineRows, 0)}
		return []PaneVo{{ShellID: l.ShellID, Rect: area, Screen: screen, HasNameLine: true}}
	}
	first, second := l.Direction.halves(area)
	return append(l.First.splitPanes(first), l.Second.splitPanes(second)...)
}

// View joins what the Terminals of the tab show, by shell, into the rows of an area: every Terminal is cut and padded
// to its cell, with a muted divider in the gap between two side by side. Joining by position, not half by half, is what
// draws an area too narrow for its dividers.
func (l SplitLayoutVo) View(area canvas.RectVo, contents map[string][]string) []string {
	panes := l.Panes(area)
	slices.SortStableFunc(panes, func(a, b PaneVo) int { return a.Rect.X - b.Rect.X })
	rows := make([]string, area.Height)
	for index := range rows {
		column := area.X
		for _, pane := range panes {
			line := index + area.Y - pane.Rect.Y
			if line < 0 || line >= pane.Rect.Height {
				continue
			}
			if pane.Rect.X > column {
				rows[index] += canvas.StyleMuted.Render(strings.Repeat(dividerMark, pane.Rect.X-column))
			}
			text := ""
			if line < len(contents[pane.ShellID]) {
				text = contents[pane.ShellID][line]
			}
			rows[index] += canvas.Fit(text, pane.Rect.Width)
			column = pane.Rect.X + pane.Rect.Width
		}
	}
	return rows
}

// halves splits an area in two: side by side with a divider column between them, or stacked.
func (d SplitDirectionVo) halves(area canvas.RectVo) (canvas.RectVo, canvas.RectVo) {
	if d == SplitStacked {
		top := area.Height / 2
		return canvas.RectVo{X: area.X, Y: area.Y, Width: area.Width, Height: top},
			canvas.RectVo{X: area.X, Y: area.Y + top, Width: area.Width, Height: area.Height - top}
	}
	left := max(area.Width-dividerColumns, 0) / 2
	return canvas.RectVo{X: area.X, Y: area.Y, Width: left, Height: area.Height},
		canvas.RectVo{X: area.X + left + dividerColumns, Y: area.Y, Width: max(area.Width-left-dividerColumns, 0), Height: area.Height}
}

// ScreenOfSplit is the screen the new Terminal would get when the shell's Terminal is split that way, and false when
// either half would be smaller than MinPaneColumns × MinPaneRows of screen (or the shell is not in the tab).
func (l SplitLayoutVo) ScreenOfSplit(shellID string, direction SplitDirectionVo, area canvas.RectVo) (canvas.RectVo, bool) {
	panes := l.Panes(area)
	index := slices.IndexFunc(panes, func(pane PaneVo) bool { return pane.ShellID == shellID })
	if index < 0 {
		return canvas.RectVo{}, false
	}
	kept, added := direction.halves(panes[index].Rect)
	for _, half := range []canvas.RectVo{kept, added} {
		if half.Width < MinPaneColumns || half.Height-nameLineRows < MinPaneRows {
			return canvas.RectVo{}, false
		}
	}
	return canvas.RectVo{X: added.X, Y: added.Y + nameLineRows, Width: added.Width, Height: added.Height - nameLineRows}, true
}

// Split puts a new shell in the second half of the shell it splits; false when that shell is not in the layout.
func (l SplitLayoutVo) Split(ofShellID, newShellID string, direction SplitDirectionVo) (SplitLayoutVo, bool) {
	if l.IsLeaf() {
		if l.ShellID != ofShellID {
			return l, false
		}
		return SplitLayoutVo{Direction: direction, First: &SplitLayoutVo{ShellID: ofShellID}, Second: &SplitLayoutVo{ShellID: newShellID}}, true
	}
	if first, found := l.First.Split(ofShellID, newShellID, direction); found {
		l.First = &first
		return l, true
	}
	second, found := l.Second.Split(ofShellID, newShellID, direction)
	l.Second = &second
	return l, found
}

// Keep drops every leaf whose shell is not kept; the sibling of a dropped leaf takes its parent's place. False when no
// leaf is left.
func (l SplitLayoutVo) Keep(kept func(shellID string) bool) (SplitLayoutVo, bool) {
	if l.IsLeaf() {
		return l, kept(l.ShellID)
	}
	first, firstLeft := l.First.Keep(kept)
	second, secondLeft := l.Second.Keep(kept)
	switch {
	case firstLeft && secondLeft:
		l.First, l.Second = &first, &second
		return l, true
	case firstLeft:
		return first, true
	default:
		return second, secondLeft
	}
}
