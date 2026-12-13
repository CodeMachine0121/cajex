package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/page"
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
		{"Empty query lists everything", "", []string{"Add project", "Switch project", "Close project", "Freeze project", "Thaw project", "Show messages", "Clear rate-limit warning", "Start agent", "Stop agent", "Resume agent", "Zoom agent", "Review changes", "Merge worktree", "Freeze all projects", "Thaw all projects", "Remote access settings", "Show keys", "Refresh", "Quit"}},
		{"Matches remote access and remote settings", "remote settings", []string{"Remote access settings"}},
		{"A word matches case-insensitively", "STOP", []string{"Stop agent"}},
		{"Every word must match", "switch project", []string{"Switch project"}},
		{"Words may match anywhere in the title", "agent st", []string{"Start agent", "Stop agent"}},
		{"Nothing matches", "zzzz", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			palette := NewPaletteDomain()

			palette.Filter(tt.query)

			assert.Equal(t, tt.expected, titlesOf(palette.Matches()))
		})
	}
}

func TestPaletteDomain_Cursor(t *testing.T) {
	palette := NewPaletteDomain()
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
