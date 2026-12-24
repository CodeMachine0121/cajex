package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	// pageTabFormat is a page's tab on the top bar: its number and title; pageTabGap separates two tabs.
	pageTabFormat = " %d %s "
	pageTabGap    = " "
	// boardsPage is the index of the page that shows the Boards.
	boardsPage = 0
)

// PagesDomain holds the pages of the window and which one is on screen; the others keep their state while hidden.
type PagesDomain struct {
	boards IBoardPage
	pages  []IPage
	shown  int
}

// NewPagesDomain starts with the Boards' page on screen; the others follow it in the order of their tabs.
func NewPagesDomain(boards IBoardPage, others ...IPage) *PagesDomain {
	return &PagesDomain{boards: boards, pages: append([]IPage{boards}, others...)}
}

// Current is the page on screen.
func (p *PagesDomain) Current() IPage { return p.pages[p.shown] }

// ShowsBoards reports whether the page on screen is the one with the Boards.
func (p *PagesDomain) ShowsBoards() bool { return p.shown == boardsPage }

// Switch shows another page for a target; typing on the page left behind ends.
func (p *PagesDomain) Switch(index int, target page.TargetVo) tea.Cmd {
	hide := p.Current().Hide()
	p.shown = index
	return tea.Batch(hide, p.Current().Show(target))
}

// Broadcast hands a message to every page: the one on screen and the hidden ones.
func (p *PagesDomain) Broadcast(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(p.pages))
	for _, each := range p.pages {
		cmds = append(cmds, each.Update(msg))
	}
	return tea.Batch(cmds...)
}

// StopTyping ends typing on every page.
func (p *PagesDomain) StopTyping() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(p.pages))
	for _, each := range p.pages {
		cmds = append(cmds, each.StopTyping())
	}
	return tea.Batch(cmds...)
}

// Close releases what the pages hold: streams and emulators.
func (p *PagesDomain) Close() {
	for _, each := range p.pages {
		if closer, holds := each.(IClosable); holds {
			closer.Close()
		}
	}
}

// Tabs draws the pages' tabs, the one on screen highlighted.
func (p *PagesDomain) Tabs() string {
	tabs := ""
	for index, each := range p.pages {
		label := fmt.Sprintf(pageTabFormat, index+1, each.Title())
		if index == p.shown {
			tabs += lipgloss.NewStyle().Foreground(canvas.ColourOnAmber).Background(canvas.ColourAmber).Bold(true).Render(label)
		} else {
			tabs += canvas.OnBar(canvas.StyleSecondary, label)
		}
		tabs += canvas.OnBar(canvas.StyleText, pageTabGap)
	}
	return tabs
}

// TabAt is the page whose tab covers a column, counted from where the tabs begin; false between and beside the tabs.
func (p *PagesDomain) TabAt(column int) (int, bool) {
	start := 0
	for index, each := range p.pages {
		width := ansi.StringWidth(fmt.Sprintf(pageTabFormat, index+1, each.Title()))
		if column >= start && column < start+width {
			return index, true
		}
		start += width + len(pageTabGap)
	}
	return 0, false
}

// ShownBoard is the Board the Boards' page shows; false when it shows none.
func (p *PagesDomain) ShownBoard() (window.BoardDto, bool) { return p.boards.ShownBoard() }

// AgentChoices are the agents the Developer can go to on the Boards' page.
func (p *PagesDomain) AgentChoices() []window.AgentChoiceDto { return p.boards.AgentChoices() }

// AddAndShowBoard shows a new Board on the Boards' page.
func (p *PagesDomain) AddAndShowBoard(board window.BoardDto) tea.Cmd {
	return p.boards.AddAndShowBoard(board)
}
