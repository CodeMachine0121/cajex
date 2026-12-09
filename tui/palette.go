package tui

import "strings"

// ActionVo is one entry of the action catalogue.
type ActionVo struct {
	ID    string
	Title string
	Group string
	Key   string
}

// The action ids; keys and the palette both dispatch through them.
const (
	ActionAddProject    = "add-project"
	ActionSwitchProject = "switch-project"
	ActionCloseProject  = "close-project"
	ActionStartAgent    = "start-agent"
	ActionStopAgent     = "stop-agent"
	ActionZoom          = "zoom"
	ActionReviewChanges = "review-changes"
	ActionMergeWorktree = "merge-worktree"
	ActionFreezeProject = "freeze-project"
	ActionThawProject   = "thaw-project"
	ActionFreezeAll     = "freeze-all"
	ActionThawAll       = "thaw-all"
	ActionShowMessages  = "show-messages"
	ActionClearWarning  = "clear-warning"
	ActionShowKeys      = "show-keys"
	ActionRefresh       = "refresh"
	ActionQuit          = "quit"
)

var actionCatalogue = []ActionVo{
	{ID: ActionAddProject, Title: "Add project", Group: "PROJECT", Key: "—"},
	{ID: ActionSwitchProject, Title: "Switch project", Group: "PROJECT", Key: "ctrl+p"},
	{ID: ActionCloseProject, Title: "Close project", Group: "PROJECT", Key: "—"},
	{ID: ActionFreezeProject, Title: "Freeze project", Group: "PROJECT", Key: "f"},
	{ID: ActionThawProject, Title: "Thaw project", Group: "PROJECT", Key: "f"},
	{ID: ActionShowMessages, Title: "Show messages", Group: "PROJECT", Key: "v"},
	{ID: ActionClearWarning, Title: "Clear rate-limit warning", Group: "PROJECT", Key: "c"},
	{ID: ActionStartAgent, Title: "Start agent", Group: "AGENT", Key: "s"},
	{ID: ActionStopAgent, Title: "Stop agent", Group: "AGENT", Key: "x"},
	{ID: ActionZoom, Title: "Zoom agent", Group: "AGENT", Key: "z"},
	{ID: ActionReviewChanges, Title: "Review changes", Group: "AGENT", Key: "d"},
	{ID: ActionMergeWorktree, Title: "Merge worktree", Group: "AGENT", Key: "—"},
	{ID: ActionFreezeAll, Title: "Freeze all projects", Group: "APP", Key: "F"},
	{ID: ActionThawAll, Title: "Thaw all projects", Group: "APP", Key: "—"},
	{ID: ActionShowKeys, Title: "Show keys", Group: "APP", Key: "?"},
	{ID: ActionRefresh, Title: "Refresh", Group: "APP", Key: "—"},
	{ID: ActionQuit, Title: "Quit", Group: "APP", Key: "q"},
}

// PaletteDomain filters the action catalogue and tracks the highlighted match.
type PaletteDomain struct {
	matches []ActionVo
	cursor  int
}

// NewPaletteDomain starts with every action listed.
func NewPaletteDomain() *PaletteDomain {
	palette := &PaletteDomain{}
	palette.Filter("")
	return palette
}

// Filter keeps the actions whose title contains every word of the query, ignoring case, and highlights the first.
func (p *PaletteDomain) Filter(query string) {
	words := strings.Fields(strings.ToLower(query))
	p.matches = nil
	p.cursor = 0
	for _, action := range actionCatalogue {
		title := strings.ToLower(action.Title)
		matched := true
		for _, word := range words {
			matched = matched && strings.Contains(title, word)
		}
		if matched {
			p.matches = append(p.matches, action)
		}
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
