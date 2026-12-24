package tui

import (
	"slices"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	paletteTitle   = "Cajex Everywhere"
	paletteNoMatch = "No matching actions"
)

// ActionVo is one entry of the action catalogue.
type ActionVo struct {
	ID    string
	Title string
	Group string
	Key   string
	// SearchWords also find the action, next to its title.
	SearchWords string
}

var actionCatalogue = []ActionVo{
	{ID: page.ActionAddProject, Title: "Add project", Group: "PROJECT", Key: "—"},
	{ID: page.ActionSwitchProject, Title: "Switch project", Group: "PROJECT", Key: "ctrl+p"},
	{ID: page.ActionCloseProject, Title: "Close project", Group: "PROJECT", Key: "—"},
	{ID: page.ActionFreezeProject, Title: "Freeze project", Group: "PROJECT", Key: "f"},
	{ID: page.ActionThawProject, Title: "Thaw project", Group: "PROJECT", Key: "f"},
	{ID: page.ActionShowMessages, Title: "Show messages", Group: "PROJECT", Key: "v"},
	{ID: page.ActionClearWarning, Title: "Clear rate-limit warning", Group: "PROJECT", Key: "c"},
	{ID: page.ActionOpenBoard, Title: "Open board", Group: "BOARD", Key: "—"},
	{ID: page.ActionCloseBoard, Title: "Close board", Group: "BOARD", Key: "—"},
	{ID: page.ActionStartAgent, Title: "Start agent", Group: "AGENT", Key: "s"},
	{ID: page.ActionStopAgent, Title: "Stop agent", Group: "AGENT", Key: "x"},
	{ID: page.ActionSwitchAgent, Title: "Switch agent", Group: "AGENT", Key: "alt+0"},
	{ID: page.ActionZoom, Title: "Zoom agent", Group: "AGENT", Key: "z"},
	{ID: page.ActionReviewChanges, Title: "Review changes", Group: "AGENT", Key: "d"},
	{ID: page.ActionMergeWorktree, Title: "Merge worktree", Group: "AGENT", Key: "—"},
	{ID: page.ActionAnswerRemoval, Title: "Answer worktree removal", Group: "AGENT", Key: "—"},
	{ID: page.ActionFreezeAll, Title: "Freeze all projects", Group: "APP", Key: "F"},
	{ID: page.ActionThawAll, Title: "Thaw all projects", Group: "APP", Key: "—"},
	{ID: page.ActionRemoteSettings, Title: "Remote access", Group: "APP", Key: "R", SearchWords: "settings"},
	{ID: page.ActionShowKeys, Title: "Show keys", Group: "APP", Key: "?"},
	{ID: page.ActionRefresh, Title: "Refresh", Group: "APP", Key: "—"},
	{ID: page.ActionQuit, Title: "Quit", Group: "APP", Key: "q"},
}

// PaletteDomain is the pop-up that finds an action of the catalogue by its title or search words and runs it.
type PaletteDomain struct {
	input   textinput.Model
	scope   KeyScopeDomain
	run     func(actionID string) tea.Cmd
	boards  []window.BoardDto
	query   string
	matches []ActionVo
	cursor  int
}

// NewPaletteDomain starts with every action listed; the scope labels their keys, run runs the chosen one.
func NewPaletteDomain(scope KeyScopeDomain, run func(actionID string) tea.Cmd) *PaletteDomain {
	palette := &PaletteDomain{input: textinput.New(), scope: scope, run: run}
	palette.input.Focus()
	palette.Filter("")
	return palette
}

func (p *PaletteDomain) Focus() FocusVo { return FocusPalette }

func (p *PaletteDomain) KeyHints() []page.KeyHintVo { return hintsPalette }

// HandleKey moves the highlight, runs the highlighted action with enter, and types everything else into the query.
func (p *PaletteDomain) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch key.String() {
	case "esc":
		return page.PopUpDismissed, nil
	case "up":
		p.Move(-1)
	case "down":
		p.Move(1)
	case "enter":
		if action, chosen := p.Chosen(); chosen {
			return page.PopUpAccepted, p.run(action.ID)
		}
		return page.PopUpDismissed, nil
	default:
		p.input, _ = p.input.Update(key)
		p.Filter(p.input.Value())
	}
	return page.PopUpPending, nil
}

// HandlePaste adds pasted text to the query.
func (p *PaletteDomain) HandlePaste(paste tea.PasteMsg) tea.Cmd {
	input, cmd := p.input.Update(paste)
	p.input = input
	p.Filter(p.input.Value())
	return cmd
}

// Follow takes over the Boards a refresh brought.
func (p *PaletteDomain) Follow(boards []window.BoardDto, _ []window.MessageDto) { p.SetBoards(boards) }

func (p *PaletteDomain) View(width, _ int) []string {
	boxWidth := popUpWidth(width)
	lines := []string{p.input.View()}
	matches := p.Matches()
	if len(matches) == 0 {
		lines = append(lines, canvas.StyleMuted.Render(" "+paletteNoMatch))
	}
	group := ""
	for index, action := range matches {
		if action.Group != group {
			group = action.Group
			lines = append(lines, canvas.StyleMuted.Render(group))
		}
		isSelected := index == p.Cursor()
		lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+canvas.RowText(action.Title, isSelected, true), canvas.StyleMuted.Render(p.scope.KeyLabel(action.Key))+" ", boxWidth-2))
	}
	return canvas.PopUp(paletteTitle, lines, boxWidth)
}

// SetBoards updates the dynamic "Go to board: <name>" entries and re-applies the active filter.
func (p *PaletteDomain) SetBoards(boards []window.BoardDto) {
	p.boards = slices.Clone(boards)
	p.Filter(p.query)
}

// Filter keeps the actions whose title and search words contain every word of the query, ignoring case. A new query
// highlights the first match; re-applying the same query (a key that does not edit it, or a Board list refresh) keeps the
// highlighted action while it still matches, so a background refresh never moves the highlight.
func (p *PaletteDomain) Filter(query string) {
	highlighted, hasHighlight := p.Chosen()
	keepHighlight := hasHighlight && query == p.query
	p.query = query
	p.matches = nil
	p.cursor = 0
	all := make([]ActionVo, 0, len(actionCatalogue)+len(p.boards))
	for _, action := range actionCatalogue {
		all = append(all, action)
		if action.ID == page.ActionCloseBoard {
			for _, board := range p.boards {
				all = append(all, ActionVo{
					ID:    page.ActionGoToBoardPrefix + board.ID,
					Title: "Go to board: " + board.DisplayName(),
					Group: "BOARD",
					Key:   "—",
				})
			}
		}
	}
	for _, action := range all {
		if containsEveryWord(action.Title+" "+action.SearchWords, query) {
			p.matches = append(p.matches, action)
		}
	}
	if keepHighlight {
		p.cursor = max(slices.IndexFunc(p.matches, func(match ActionVo) bool { return match.ID == highlighted.ID }), 0)
	}
}

func (p *PaletteDomain) Matches() []ActionVo { return p.matches }

func (p *PaletteDomain) Cursor() int { return p.cursor }

func (p *PaletteDomain) Move(delta int) {
	if len(p.matches) == 0 {
		return
	}
	p.cursor = min(max(p.cursor+delta, 0), len(p.matches)-1)
}

func (p *PaletteDomain) Chosen() (ActionVo, bool) {
	if p.cursor < len(p.matches) {
		return p.matches[p.cursor], true
	}
	return ActionVo{}, false
}
