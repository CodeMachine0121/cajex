package tuitest

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestMessagesOf(t *testing.T) {
	forever := make(chan tea.Msg)
	works := func() tea.Msg {
		for started := time.Now(); time.Since(started) < 3*patience; {
		}
		return "worked"
	}
	tests := []struct {
		name     string
		cmd      tea.Cmd
		expected []tea.Msg
	}{
		{"No command", nil, nil},
		{"An answer at once", func() tea.Msg { return "now" }, []tea.Msg{"now"}},
		{"A command that works for longer than the patience is waited for", works, []tea.Msg{"worked"}},
		{"A tick is dropped", tea.Tick(time.Hour, func(time.Time) tea.Msg { return "tick" }), nil},
		{"An open channel is dropped", func() tea.Msg { return <-forever }, nil},
		{"A batch keeps the one that works and drops the one that waits", tea.Batch(works, func() tea.Msg { return <-forever }), []tea.Msg{"worked"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { assert.Equal(t, tt.expected, MessagesOf(tt.cmd)) })
	}
}

func TestMessagesNowOrLater(t *testing.T) {
	release, late := make(chan tea.Msg), make(chan tea.Msg, 1)

	now := MessagesNowOrLater(func() tea.Msg { return <-release }, late)
	release <- "late"

	assert.Empty(t, now)
	assert.Equal(t, "late", <-late)
}
