package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func titlesOf(matches []ActionVo) []string {
	titles := make([]string, len(matches))
	for index, match := range matches {
		titles[index] = match.Title
	}
	return titles
}

func TestPaletteDomain_Filter(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected []string
	}{
		{"Empty query lists everything", "", []string{"Add project", "Switch project", "Close project", "Freeze project", "Thaw project", "Show messages", "Clear rate-limit warning", "Open board", "Close board", "Start agent", "Stop agent", "Switch agent", "Zoom agent", "Review changes", "Merge worktree", "Answer worktree removal", "Freeze all projects", "Thaw all projects", "Remote access", "Show keys", "Refresh", "Quit"}},
		{"Matches remote access", "remote acc", []string{"Remote access"}},
		{"Matches remote access and remote settings", "remote settings", []string{"Remote access"}},
		{"Matches a search word that is not in the title", "settings", []string{"Remote access"}},
		{"A word matches case-insensitively", "STOP", []string{"Stop agent"}},
		{"Every word must match", "switch project", []string{"Switch project"}},
		{"Words may match anywhere in the title", "agent st", []string{"Start agent", "Stop agent"}},
		{"Nothing matches", "zzzz", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			palette := NewPaletteDomain(KeyScopeDomain{}, nil)

			palette.Filter(tt.query)

			assert.Equal(t, tt.expected, titlesOf(palette.Matches()))
		})
	}
}

func TestPaletteDomain_Cursor(t *testing.T) {
	palette := NewPaletteDomain(KeyScopeDomain{}, nil)
	palette.Filter("agent")

	palette.Move(-1)
	first, _ := palette.Chosen()
	palette.Move(1)
	second, _ := palette.Chosen()
	palette.Move(10)
	last, _ := palette.Chosen()
	palette.Filter("zzzz")
	palette.Move(1)
	_, chosen := palette.Chosen()

	assert.Equal(t, page.ActionStartAgent, first.ID)
	assert.Equal(t, page.ActionStopAgent, second.ID)
	assert.Equal(t, page.ActionZoom, last.ID)
	assert.False(t, chosen)
	assert.Equal(t, 0, palette.Cursor())
}

func TestPaletteDomain_SetBoards(t *testing.T) {
	palette := NewPaletteDomain(KeyScopeDomain{}, nil)
	palette.SetBoards([]window.BoardDto{
		{ID: "b0", Name: "lead"},
		{ID: "b1", Name: "billing"},
	})
	palette.Filter("bill")

	matches := palette.Matches()
	assert.Len(t, matches, 1)
	assert.Equal(t, "Go to board: billing", matches[0].Title)
	assert.Equal(t, page.ActionGoToBoardPrefix+"b1", matches[0].ID)
}

func TestPaletteDomain_KeepsHighlight(t *testing.T) {
	boards := []window.BoardDto{{ID: "b0", Name: "lead"}, {ID: "b1", Name: "billing"}}
	tests := []struct {
		name     string
		query    string
		moves    int
		reapply  func(palette *PaletteDomain)
		expected string
	}{
		{"A Board list refresh keeps the highlighted action", "", 3, func(p *PaletteDomain) { p.SetBoards(boards) }, page.ActionFreezeProject},
		{"A refresh keeps the highlight on a filtered list", "board", 1, func(p *PaletteDomain) { p.SetBoards(boards) }, page.ActionCloseBoard},
		{"Re-applying the same query keeps the highlight", "agent", 1, func(p *PaletteDomain) { p.Filter("agent") }, page.ActionStopAgent},
		{"A new query highlights the first match", "agent", 1, func(p *PaletteDomain) { p.Filter("agent s") }, page.ActionStartAgent},
		{"A highlight that no longer matches falls back to the first", "", 1, func(p *PaletteDomain) { p.Filter("quit") }, page.ActionQuit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			palette := NewPaletteDomain(KeyScopeDomain{}, nil)
			palette.SetBoards(boards)
			palette.Filter(tt.query)
			palette.Move(tt.moves)

			tt.reapply(palette)

			chosen, found := palette.Chosen()
			assert.True(t, found)
			assert.Equal(t, tt.expected, chosen.ID)
		})
	}
}
