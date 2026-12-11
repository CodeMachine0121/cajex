package tui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testShow     = "\x1b[?25h"
	testHide     = "\x1b[?25l"
	testSyncOn   = "\x1b[?2026h"
	testSyncOff  = "\x1b[?2026l"
	testLeaveAlt = "\x1b[?1049l"
)

// outputStep is one write of the program: whether the window wants the cursor hidden then, what is written and what
// reaches the terminal.
type outputStep struct {
	hidden bool
	write  string
	want   string
}

func TestCursorVisibilityOutput_Write(t *testing.T) {
	tests := []struct {
		name  string
		steps []outputStep
	}{
		{
			name: "Hidden: the show is dropped and a hide goes inside the synchronized update; cursor moves stay",
			steps: []outputStep{{hidden: true,
				write: testSyncOn + "\x1b[20;9Habc" + testShow + testSyncOff,
				want:  testSyncOn + "\x1b[20;9Habc" + testHide + testSyncOff}},
		},
		{
			name:  "Hidden without a synchronized update: the hide goes at the end",
			steps: []outputStep{{hidden: true, write: "\x1b[20;9Habc", want: "\x1b[20;9Habc" + testHide}},
		},
		{
			name: "Hidden: a frame that hides the cursor itself gets no second hide",
			steps: []outputStep{{hidden: true,
				write: testHide + "\x1b[20;9Habc" + testShow, want: testHide + "\x1b[20;9Habc"}},
		},
		{
			name: "Hidden on later frames: the show is only dropped",
			steps: []outputStep{
				{hidden: true, write: "a" + testShow, want: "a" + testHide},
				{hidden: true, write: "\x1b[1;2Hb" + testShow, want: "\x1b[1;2Hb"},
				{hidden: true, write: "\x1b[1;3Hc", want: "\x1b[1;3Hc"},
			},
		},
		{
			name: "Visible after hidden: the cursor is shown again inside the synchronized update, once",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{write: testSyncOn + "\x1b[3;4Hb" + testSyncOff, want: testSyncOn + "\x1b[3;4Hb" + testShow + testSyncOff},
				{write: "c", want: "c"},
			},
		},
		{
			name: "Visible after hidden without a synchronized update: the show goes at the end",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{write: "\x1b[3;4Hb", want: "\x1b[3;4Hb" + testShow},
			},
		},
		{
			name: "Visible after hidden, Bubble Tea hiding the cursor itself: passed through and forgotten",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{write: testSyncOn + testHide + "b" + testSyncOff, want: testSyncOn + testHide + "b" + testSyncOff},
				{write: "c", want: "c"},
			},
		},
		{
			name: "Visible after hidden, Bubble Tea showing the cursor itself: passed through",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{write: "b" + testShow, want: "b" + testShow},
				{write: "c", want: "c"},
			},
		},
		{
			name:  "Visible throughout: everything is passed through",
			steps: []outputStep{{write: testShow + "a" + testHide, want: testShow + "a" + testHide}},
		},
		{
			name: "Leaving the alternate screen after hiding gives the shell its cursor back",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{hidden: true, write: "\x1b[24;1H" + testLeaveAlt, want: "\x1b[24;1H" + testLeaveAlt + testShow},
				{write: "c", want: "c"},
			},
		},
		{
			name: "Leaving the alternate screen when Bubble Tea shows the cursor itself is untouched",
			steps: []outputStep{
				{hidden: true, write: "a", want: "a" + testHide},
				{hidden: true, write: testLeaveAlt + testShow, want: testLeaveAlt + testShow},
			},
		},
		{
			name:  "Leaving the alternate screen without having hidden anything is untouched",
			steps: []outputStep{{write: testLeaveAlt, want: testLeaveAlt}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			visibility, terminal := new(MockCursorVisibility), new(bytes.Buffer)
			output := NewCursorVisibilityOutput(terminal, visibility)

			for index, step := range tt.steps {
				if !strings.Contains(step.write, testLeaveAlt) {
					visibility.On("CursorHidden").Return(step.hidden).Once()
				}
				terminal.Reset()

				written, err := output.Write([]byte(step.write))

				require.NoError(t, err)
				assert.Equal(t, len(step.write), written, "step %d reports all of its data written", index)
				assert.Equal(t, step.want, terminal.String(), "step %d", index)
			}
			visibility.AssertExpectations(t)
		})
	}
}

func TestTerminalCursorVisibilityOutput(t *testing.T) {
	t.Run("Success: it stays a terminal file and writes through the cursor visibility", func(t *testing.T) {
		file, err := os.Create(filepath.Join(t.TempDir(), "terminal"))
		require.NoError(t, err)
		t.Cleanup(func() { _ = file.Close() })
		visibility := new(MockCursorVisibility)
		visibility.On("CursorHidden").Return(true).Once()
		output := NewTerminalCursorVisibilityOutput(file, visibility)

		_, err = output.Write([]byte("a" + testShow))

		require.NoError(t, err)
		var terminalFile interface {
			io.ReadWriteCloser
			Fd() uintptr
		} = output
		assert.Equal(t, file.Fd(), terminalFile.Fd())
		content, err := os.ReadFile(file.Name())
		require.NoError(t, err)
		assert.Equal(t, "a"+testHide, string(content))
		visibility.AssertExpectations(t)
	})
	t.Run("Fail: a write the terminal refuses is reported", func(t *testing.T) {
		file, err := os.Create(filepath.Join(t.TempDir(), "terminal"))
		require.NoError(t, err)
		require.NoError(t, file.Close())
		visibility := new(MockCursorVisibility)
		visibility.On("CursorHidden").Return(false).Once()

		written, err := NewTerminalCursorVisibilityOutput(file, visibility).Write([]byte("a"))

		assert.ErrorIs(t, err, os.ErrClosed)
		assert.Zero(t, written)
	})
}
