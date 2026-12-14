package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
)

func TestConfirmDomain(t *testing.T) {
	ran := false
	confirm := NewConfirmDomain("Close board", "Close board search? 1 live agent will be stopped.", func() tea.Cmd {
		ran = true
		return nil
	})

	assert.Equal(t, "Close board", confirm.Title())
	assert.Equal(t, "Close board search? 1 live agent will be stopped.", confirm.Question())
	assert.Equal(t, ConfirmAccepted, confirm.Decide("y"))
	assert.Equal(t, ConfirmAccepted, confirm.Decide("enter"))
	assert.Equal(t, ConfirmDeclined, confirm.Decide("n"))
	assert.Equal(t, ConfirmDeclined, confirm.Decide("esc"))
	assert.Equal(t, ConfirmPending, confirm.Decide("x"))

	confirm.Confirm()
	assert.True(t, ran)
}
