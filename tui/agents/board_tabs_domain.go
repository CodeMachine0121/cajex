package agents

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const boardTabRowHeight = 1

var (
	styleBoardTabShown        = lipgloss.NewStyle().Foreground(canvas.ColourOnAmber).Background(canvas.ColourAmber).Bold(true)
	styleBoardTabShownWarning = lipgloss.NewStyle().Foreground(canvas.ColourText).Background(canvas.ColourRose).Bold(true)
)

// BoardTabVo is one Board tab with its live count, warning state and done state.
type BoardTabVo struct {
	BoardID    string
	Name       string
	LiveCount  int
	HasWarning bool
	IsDone     bool
	IsShown    bool
}

// Label is the plain text inside one tab: "name ✓" when every agent ended, else "name N".
func (t BoardTabVo) Label() string {
	if t.IsDone {
		return fmt.Sprintf(" %s ✓ ", t.Name)
	}
	return fmt.Sprintf(" %s %d ", t.Name, t.LiveCount)
}

// View is the label in the tab's colours: amber when shown, rose when an agent on the Board needs a look.
func (t BoardTabVo) View() string {
	style := canvas.StyleSecondary
	switch {
	case t.IsShown && t.HasWarning:
		style = styleBoardTabShownWarning
	case t.IsShown:
		style = styleBoardTabShown
	case t.HasWarning:
		style = canvas.StyleRoseBold
	}
	return style.Render(t.Label())
}

type tabHitRangeVo struct {
	boardID string
	start   int
	end     int
}

// BoardTabsDomain owns the Agents Page's Board tab row: tab order, which Board is shown, right-else-left fallback when
// a shown Board disappears, per-Board summaries, horizontal scrolling and mouse hit testing.
type BoardTabsDomain struct {
	boards       []window.BoardDto
	shownID      string
	hasShown     bool
	scrollOffset int
	ranges       []tabHitRangeVo
}

// NewBoardTabsDomain starts with no Boards.
func NewBoardTabsDomain() *BoardTabsDomain {
	return &BoardTabsDomain{}
}

func (d *BoardTabsDomain) indexOf(boardID string) int {
	return slices.IndexFunc(d.boards, func(board window.BoardDto) bool { return board.ID == boardID })
}

// Apply updates the open Boards list (in opening order). Keeps the shown Board by id; if it was closed,
// moves to its right neighbour, else its left neighbour (same rule as TerminalTabsDomain).
func (d *BoardTabsDomain) Apply(boards []window.BoardDto) {
	previousIndex := -1
	if d.hasShown {
		previousIndex = d.indexOf(d.shownID)
	}
	d.boards = slices.Clone(boards)
	switch {
	case len(d.boards) == 0:
		d.shownID, d.hasShown = "", false
		d.scrollOffset = 0
		d.ranges = nil
	case d.hasShown && d.indexOf(d.shownID) >= 0:
	case previousIndex < 0:
		d.shownID, d.hasShown = d.boards[0].ID, true
	default:
		d.shownID, d.hasShown = d.boards[min(previousIndex, len(d.boards)-1)].ID, true
	}
}

// AddAndShow appends a newly opened Board if not already present and makes it shown.
func (d *BoardTabsDomain) AddAndShow(board window.BoardDto) {
	if index := d.indexOf(board.ID); index >= 0 {
		d.boards[index] = board
	} else {
		d.boards = append(d.boards, board)
	}
	d.shownID, d.hasShown = board.ID, true
}

// Next moves to the next Board, stopping at the last tab.
func (d *BoardTabsDomain) Next() { d.step(1) }

// Previous moves to the previous Board, stopping at the first tab.
func (d *BoardTabsDomain) Previous() { d.step(-1) }

// step shows the Board delta tabs further; the first one when none is shown.
func (d *BoardTabsDomain) step(delta int) {
	if len(d.boards) == 0 {
		return
	}
	next := 0
	if index := d.indexOf(d.shownID); index >= 0 {
		next = min(max(index+delta, 0), len(d.boards)-1)
	}
	d.shownID, d.hasShown = d.boards[next].ID, true
}

// Show makes the Board with boardID shown when it is open; returns whether it was found.
func (d *BoardTabsDomain) Show(boardID string) bool {
	if d.indexOf(boardID) < 0 {
		return false
	}
	d.shownID, d.hasShown = boardID, true
	return true
}

// Shown returns the currently shown Board.
func (d *BoardTabsDomain) Shown() (window.BoardDto, bool) {
	if !d.hasShown {
		return window.BoardDto{}, false
	}
	index := d.indexOf(d.shownID)
	if index < 0 {
		return window.BoardDto{}, false
	}
	return d.boards[index], true
}

// ShownFirst lists the shown Board, then the others in the order of their tabs.
func (d *BoardTabsDomain) ShownFirst() []window.BoardDto {
	shown, hasShown := d.Shown()
	if !hasShown {
		return nil
	}
	others := slices.DeleteFunc(slices.Clone(d.boards), func(board window.BoardDto) bool { return board.ID == shown.ID })
	return slices.Concat([]window.BoardDto{shown}, others)
}

// HasBoards reports whether any Board tab is present.
func (d *BoardTabsDomain) HasBoards() bool { return len(d.boards) > 0 }

// AreaBelow is what the tab row leaves of a page for the tiles.
func (d *BoardTabsDomain) AreaBelow(width, height int) canvas.RectVo {
	topRows := 0
	if d.HasBoards() {
		topRows = boardTabRowHeight
	}
	return canvas.RectVo{Y: topRows, Width: width, Height: max(height-topRows, 1)}
}

// Reset forgets every Board; used when the current project changes.
func (d *BoardTabsDomain) Reset() {
	d.boards = nil
	d.shownID, d.hasShown = "", false
	d.scrollOffset = 0
	d.ranges = nil
}

// Tabs computes the summary of every open Board from all agents of the current project.
func (d *BoardTabsDomain) Tabs(agents []window.AgentDto) []BoardTabVo {
	tabs := make([]BoardTabVo, 0, len(d.boards))
	for _, board := range d.boards {
		total, live, exited := 0, 0, 0
		warning := false
		for _, member := range agents {
			if member.BoardID != board.ID {
				continue
			}
			total++
			if member.IsLive() {
				live++
			}
			if member.Status == window.AgentStatusExited {
				exited++
			}
			if member.HasBoardWarning() {
				warning = true
			}
		}
		tabs = append(tabs, BoardTabVo{
			BoardID:    board.ID,
			Name:       board.DisplayName(),
			LiveCount:  live,
			HasWarning: warning,
			IsDone:     total > 0 && exited == total,
			IsShown:    d.hasShown && board.ID == d.shownID,
		})
	}
	return tabs
}

// Line renders the one-line tab row for width, scrolling to keep the shown tab visible, and records hit ranges for
// clicks via At.
func (d *BoardTabsDomain) Line(agents []window.AgentDto, width int) string {
	tabs := d.Tabs(agents)
	d.ranges = nil
	if len(tabs) == 0 || width <= 0 {
		return strings.Repeat(" ", max(width, 0))
	}

	rendered := make([]string, len(tabs))
	widths := make([]int, len(tabs))
	shownIndex := 0
	for index, tab := range tabs {
		rendered[index] = tab.View()
		widths[index] = ansi.StringWidth(rendered[index])
		if tab.IsShown {
			shownIndex = index
		}
	}

	start := min(max(d.scrollOffset, 0), len(tabs)-1)
	if shownIndex < start {
		start = shownIndex
	}
	for start < shownIndex {
		used := 1 // leading space
		if start > 0 {
			used += 2 // "‹ "
		}
		for index := start; index <= shownIndex; index++ {
			used += widths[index]
		}
		if shownIndex < len(tabs)-1 {
			used += 2 // " ›"
		}
		if used <= width {
			break
		}
		start++
	}
	d.scrollOffset = start

	line := " "
	column := 1
	if start > 0 {
		line += canvas.StyleMuted.Render("‹ ")
		column += 2
	}
	for index := start; index < len(tabs); index++ {
		reserveRight := 0
		if index < len(tabs)-1 {
			reserveRight = 2 // room for " ›" if more tabs remain
		}
		if index > start && column+widths[index]+reserveRight > width {
			line += canvas.StyleMuted.Render(" ›")
			break
		}
		d.ranges = append(d.ranges, tabHitRangeVo{boardID: tabs[index].BoardID, start: column, end: column + widths[index]})
		line += rendered[index]
		column += widths[index]
	}
	return canvas.Fit(line, width)
}

// At returns the Board id under the given column of the tab row, or false when no tab lies there.
func (d *BoardTabsDomain) At(column int) (string, bool) {
	for _, hit := range d.ranges {
		if column >= hit.start && column < hit.end {
			return hit.boardID, true
		}
	}
	return "", false
}
