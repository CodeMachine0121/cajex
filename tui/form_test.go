package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

func TestFormDomain(t *testing.T) {
	fields := []FormFieldVo{{Label: "Folder", Value: "/repo"}, {Label: "Program", Value: "claude"}, {Label: "Name"}}
	backspace := tea.KeyPressMsg{Code: tea.KeyBackspace}
	left := tea.KeyPressMsg{Code: tea.KeyLeft}

	tests := []struct {
		name     string
		presses  func(*FormDomain)
		expected []string
	}{
		{"Untouched suggestions are kept", func(f *FormDomain) {}, []string{"/repo", "claude", ""}},
		{"Typing replaces a suggestion", func(f *FormDomain) {
			for _, key := range tuitest.Typed("/other") {
				f.Press(key)
			}
		}, []string{"/other", "claude", ""}},
		{"Backspace on a suggestion clears it", func(f *FormDomain) { f.Press(backspace) }, []string{"", "claude", ""}},
		{"Later edits append and backspace deletes", func(f *FormDomain) {
			for _, key := range tuitest.Typed("ab") {
				f.Press(key)
			}
			f.Press(backspace)
			f.Press(tuitest.Typed("c")[0])
		}, []string{"ac", "claude", ""}},
		{"A non-text key keeps the suggestion", func(f *FormDomain) { f.Press(left) }, []string{"/repo", "claude", ""}},
		{"Tab moves to the next field", func(f *FormDomain) {
			f.Next()
			f.Press(backspace)
			for _, key := range tuitest.Typed("sleep 30") {
				f.Press(key)
			}
		}, []string{"/repo", "sleep 30", ""}},
		{"Previous wraps to the last field", func(f *FormDomain) {
			f.Previous()
			for _, key := range tuitest.Typed("x") {
				f.Press(key)
			}
		}, []string{"/repo", "claude", "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := NewFormDomain("Start agent", fields, nil)

			tt.presses(form)

			assert.Equal(t, tt.expected, form.Values())
			assert.Equal(t, "Start agent", form.Title())
			assert.Equal(t, []string{"Folder", "Program", "Name"}, form.Labels())
		})
	}

	t.Run("Focus follows next and previous", func(t *testing.T) {
		form := NewFormDomain("t", fields, nil)

		start := form.Focused()
		form.Next()
		afterNext := form.Focused()
		form.Previous()
		form.Previous()

		assert.Equal(t, 0, start)
		assert.Equal(t, 1, afterNext)
		assert.Equal(t, 2, form.Focused())
		assert.Contains(t, form.Input(1), "claude")
	})
}

func TestFormDomain_Paste(t *testing.T) {
	tests := []struct {
		name     string
		presses  func(*FormDomain)
		expected []string
	}{
		{"Pasting replaces a suggestion", func(f *FormDomain) { f.HandlePaste(tea.PasteMsg{Content: "/pasted"}) }, []string{"/pasted", "claude"}},
		{"Pasting appends to what was typed", func(f *FormDomain) {
			for _, key := range tuitest.Typed("/a") {
				f.Press(key)
			}
			f.HandlePaste(tea.PasteMsg{Content: "/b"})
		}, []string{"/a/b", "claude"}},
		{"Pasting goes to the focused field", func(f *FormDomain) {
			f.Next()
			f.HandlePaste(tea.PasteMsg{Content: "sleep 5"})
		}, []string{"/repo", "sleep 5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			form := NewFormDomain("Start agent", []FormFieldVo{{Label: "Folder", Value: "/repo"}, {Label: "Program", Value: "claude"}}, nil)

			tt.presses(form)

			assert.Equal(t, tt.expected, form.Values())
		})
	}

	t.Run("Description and notice are stored and typing clears the notice", func(t *testing.T) {
		form := NewFormDomain("Delete project shop", []FormFieldVo{{Label: "Project name"}}, nil)
		form.SetDescription("Type the name to confirm.")
		form.SetNotice("type shop to confirm")
		assert.Equal(t, "Type the name to confirm.", form.Description())
		assert.Equal(t, "type shop to confirm", form.Notice())

		form.Press(tuitest.Typed("s")[0])
		assert.Empty(t, form.Notice())

		form.SetNotice("type shop to confirm")
		form.HandlePaste(tea.PasteMsg{Content: "hop"})
		assert.Empty(t, form.Notice())
		assert.Equal(t, []string{"shop"}, form.Values())
	})
}
