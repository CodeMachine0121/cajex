package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func TestProgramPickerDomain(t *testing.T) {
	t.Run("Moving keeps an offered level and fits one that is not; the level stops at either end", func(t *testing.T) {
		picker := NewProgramPickerDomain(programs("claude-code", "junie"))

		picker.ChangeLevel(1)
		picker.ChangeLevel(1)
		assert.Equal(t, "approve_everything", picker.Level())
		picker.Move(3)
		assert.Equal(t, "approve_everything", picker.Level(), "Junie offers it too")
		picker.ChangeLevel(-1)
		picker.ChangeLevel(-1)
		assert.Equal(t, "approve_edits", picker.Level(), "Junie offers nothing lower")
		picker.Move(-3)
		picker.Move(-1)
		assert.Equal(t, 4, picker.Cursor(), "moving wraps around")
		assert.Equal(t, "approve edits", picker.LevelText())
	})
	t.Run("An empty list offers nothing and moves nowhere", func(t *testing.T) {
		picker := NewProgramPickerDomain([]window.AgentProgramDto{})

		picker.Move(1)
		picker.ChangeLevel(1)
		_, confirmed := picker.Confirm()

		assert.False(t, confirmed)
		assert.Equal(t, "no agent program is installed", picker.Notice())
		assert.Equal(t, "auto", picker.Level())
	})
}
