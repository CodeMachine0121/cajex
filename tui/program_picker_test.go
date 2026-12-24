package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func TestProgramPickerDomain(t *testing.T) {
	t.Run("Moving keeps an offered level and fits one that is not; the level stops at either end", func(t *testing.T) {
		picker := NewProgramPickerDomain(programs("claude-code", "junie"), nil)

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
		picker := NewProgramPickerDomain([]window.AgentProgramDto{}, nil)

		picker.Move(1)
		picker.ChangeLevel(1)
		_, confirmed := picker.Confirm()

		assert.False(t, confirmed)
		assert.Equal(t, "no agent program is installed", picker.Notice())
		assert.Equal(t, "auto", picker.Level())
	})
	t.Run("The chosen level fits each program and comes back on one that offers it", func(t *testing.T) {
		tests := []struct {
			name          string
			act           func(picker *ProgramPickerDomain)
			expectedLevel string
		}{
			{
				name:          "auto comes back on Antigravity after OpenCode and Junie, which do not offer it",
				act:           func(picker *ProgramPickerDomain) { picker.Move(1); picker.Move(1); picker.Move(1); picker.Move(1) },
				expectedLevel: "auto",
			},
			{
				name:          "OpenCode fits auto down to approve edits",
				act:           func(picker *ProgramPickerDomain) { picker.Move(2) },
				expectedLevel: "approve_edits",
			},
			{
				name:          "auto comes back on Antigravity when wrapping up from Claude Code",
				act:           func(picker *ProgramPickerDomain) { picker.Move(-1) },
				expectedLevel: "auto",
			},
			{
				name: "An explicit ask every time stays across Junie, which offers nothing that low",
				act: func(picker *ProgramPickerDomain) {
					picker.ChangeLevel(-2)
					picker.Move(3)
					picker.Move(1)
				},
				expectedLevel: "ask_every_time",
			},
			{
				name: "Junie fits an explicit ask every time up to its lowest level",
				act: func(picker *ProgramPickerDomain) {
					picker.ChangeLevel(-2)
					picker.Move(3)
				},
				expectedLevel: "approve_edits",
			},
			{
				name: "A level changed on OpenCode becomes the preferred one",
				act: func(picker *ProgramPickerDomain) {
					picker.Move(2)
					picker.ChangeLevel(1)
					picker.Move(2)
				},
				expectedLevel: "approve_everything",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				picker := NewProgramPickerDomain(programs("claude-code", "codex", "opencode", "junie", "antigravity"), nil)

				tt.act(picker)

				assert.Equal(t, tt.expectedLevel, picker.Level())
			})
		}
	})
	t.Run("A default program without auto starts on its highest level below it", func(t *testing.T) {
		offered := programs("junie")
		offered[0].IsDefault, offered[3].IsDefault = false, true

		picker := NewProgramPickerDomain(offered, nil)

		assert.Equal(t, 3, picker.Cursor())
		assert.Equal(t, "approve_edits", picker.Level())
	})
}
