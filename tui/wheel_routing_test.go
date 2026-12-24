package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/terminals"
)

// taggedOutput is "tag-01." … "tag-NN." one per row, so no line's text is part of another's.
func taggedOutput(tag string, n int) string {
	lines := make([]string, 0, n)
	for number := 1; number <= n; number++ {
		lines = append(lines, fmt.Sprintf("%s-%02d.", tag, number))
	}
	return strings.Join(lines, "\r\n")
}

// visibleOf lists the tagged lines of one tag on the window, top to bottom.
func (h harness) visibleOf(tag string) []string {
	var found []string
	for _, line := range h.lines() {
		for _, field := range strings.Fields(strings.ReplaceAll(line, "│", " ")) {
			if strings.HasPrefix(field, tag+"-") {
				found = append(found, field)
			}
		}
	}
	return found
}

// wheel turns the wheel at a cell of the window.
func (h harness) wheel(button tea.MouseButton, column, row int) {
	_, cmd := h.model.Update(tea.MouseWheelMsg{Button: button, X: column, Y: row})
	settle(h.model, cmd)
}

// agentsWindow shows two running agents; alpha's program and beta's program wrote 80 lines each.
func agentsWindow(t *testing.T, alphaOutput, betaOutput string) harness {
	t.Helper()
	h := newHarness(t)
	h.expectStream("a1", alphaOutput)
	h.expectStream("a2", betaOutput)
	h.show(alphaWith(liveAgent("a1", "", 1), liveAgent("a2", "", 2)))
	return h
}

// insideTile is a cell a few rows into the tile whose title names the agent.
func (h harness) insideTile(agentID string) (column, row int) {
	row, column, found := h.where(agentID + " RUN")
	require.True(h.t, found, h.screen())
	return column, row + 3
}

func TestAgentsPage_Wheel(t *testing.T) {
	t.Run("Success: the wheel scrolls the tile under the pointer and only that one", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		alphaBefore, betaBefore := h.visibleOf("alpha"), h.visibleOf("beta")
		require.NotEmpty(t, betaBefore)
		column, row := h.insideTile("a2")

		h.wheel(tea.MouseWheelUp, column, row)

		assert.Equal(t, alphaBefore, h.visibleOf("alpha"))
		betaAfter := h.visibleOf("beta")
		require.NotEmpty(t, betaAfter)
		assert.NotEqual(t, betaBefore, betaAfter)
		assert.Equal(t, 1, strings.Count(h.screen(), "↑ 3 lines back · scroll down or type to return"))
		noteRow, noteColumn, _ := h.where("↑ 3 lines back")
		titleRow, titleColumn, _ := h.where("a2 RUN")
		assert.Greater(t, noteRow, titleRow)
		assert.Equal(t, titleColumn > 40, noteColumn > 40, "the note is on the bottom edge of the scrolled tile")

		h.wheel(tea.MouseWheelDown, column, row)

		assert.Equal(t, betaBefore, h.visibleOf("beta"))
		assert.NotContains(t, h.screen(), "lines back")
	})
	t.Run("Success: starting to type into a scrolled tile returns it to the live output", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		before := h.visibleOf("alpha")
		column, row := h.insideTile("a1")
		h.wheel(tea.MouseWheelUp, column, row)
		require.Contains(t, h.screen(), "lines back")

		h.press("enter")

		assert.NotContains(t, h.screen(), "lines back")
		assert.Equal(t, before, h.visibleOf("alpha"))
	})
	t.Run("Success: a typed key returns a scrolled tile to the live output", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		h.press("enter")
		column, row := h.insideTile("a1")
		h.wheel(tea.MouseWheelUp, column, row)
		require.Contains(t, h.screen(), "lines back")
		_, shown := h.model.pages.Current().(ITextCursor).TextCursor()
		assert.False(t, shown, "no text cursor over earlier output")

		h.typeText("x")

		assert.NotContains(t, h.screen(), "lines back")
		assert.Eventually(t, func() bool { return h.input.of("a1") == "x" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Success: an agent whose program takes the mouse gets the wheel, even while not typed into", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80)+"\x1b[?1000h\x1b[?1006h", taggedOutput("beta", 80))
		before := h.visibleOf("alpha")
		column, row := h.insideTile("a1")

		h.wheel(tea.MouseWheelDown, column, row)

		assert.Eventually(t, func() bool { return strings.HasPrefix(h.input.of("a1"), "\x1b[<65;") }, 5*time.Second, 5*time.Millisecond)
		assert.Empty(t, h.input.of("a2"))
		assert.Equal(t, before, h.visibleOf("alpha"))
		assert.NotContains(t, h.screen(), "lines back")
	})
	t.Run("Success: an agent on its alternate screen gets cursor keys for the wheel", func(t *testing.T) {
		h := agentsWindow(t, "\x1b[?1049hpager", taggedOutput("beta", 80))
		column, row := h.insideTile("a1")

		h.wheel(tea.MouseWheelUp, column, row)

		assert.Eventually(t, func() bool { return h.input.of("a1") == "\x1b[A\x1b[A\x1b[A" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Edge: the wheel does nothing over the top bar, the bottom line or an open overlay", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		column, row := h.insideTile("a1")

		h.wheel(tea.MouseWheelUp, column, 0)
		h.wheel(tea.MouseWheelUp, column, len(h.lines())-1)
		h.press("ctrl+k")
		h.wheel(tea.MouseWheelUp, column, row)
		h.press("esc")

		assert.NotContains(t, h.screen(), "lines back")
	})
	t.Run("Edge: a page tab click still switches pages", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		_, column, found := h.where("Terminals")
		require.True(t, found)

		_, cmd := h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: column, Y: 0})
		settle(h.model, cmd)

		assert.Equal(t, "Terminals", h.model.pages.Current().Title())
	})
}

// terminalsWindowWith opens the Terminals page on one running shell that already wrote output.
func terminalsWindowWith(t *testing.T, output string) terminalsHarness {
	t.Helper()
	h := newHarness(t)
	typed := &inputLog{typed: map[string]string{}}
	h.shells.On("SendShellInput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		typed.add(args.String(1), args.Get(2).([]byte))
	}).Return(nil).Maybe()
	h.runningStream("sh-1", output)
	h.listShells("p1", mainShell())
	h.show(alphaWith())
	h.press("alt+2")
	return terminalsHarness{harness: h, typed: typed}
}

func TestTerminalsPage_Wheel(t *testing.T) {
	// shellRow is the third row of the shell's screen, which starts under the top bar, the tab row, its underline and a blank row.
	const shellRow = topBarHeight + terminals.ShellAreaTopRows + 2

	t.Run("Success: the wheel scrolls the shell back and says so above it", func(t *testing.T) {
		h := terminalsWindowWith(t, taggedOutput("out", 120))
		before := h.visibleOf("out")

		h.wheel(tea.MouseWheelUp, 10, shellRow)

		after := h.visibleOf("out")
		require.NotEmpty(t, after)
		assert.NotEqual(t, before, after)
		assert.Contains(t, h.lines()[topBarHeight+2], "↑ 3 lines back · scroll down or type to return")
	})
	t.Run("Success: typing returns the shell to the live output", func(t *testing.T) {
		h := terminalsWindowWith(t, taggedOutput("out", 120))
		h.press("enter")
		before := h.visibleOf("out")
		h.wheel(tea.MouseWheelUp, 10, shellRow)
		h.wheel(tea.MouseWheelUp, 10, shellRow)

		h.typeText("l")

		assert.Equal(t, before, h.visibleOf("out"))
		assert.NotContains(t, h.screen(), "lines back")
		assert.Eventually(t, func() bool { return h.typed.of("sh-1") == "l" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Success: a program on its alternate screen gets cursor keys", func(t *testing.T) {
		h := terminalsWindowWith(t, "\x1b[?1049hless")

		h.wheel(tea.MouseWheelDown, 10, shellRow)

		assert.Eventually(t, func() bool { return h.typed.of("sh-1") == "\x1b[B\x1b[B\x1b[B" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Success: a program that takes the mouse gets the wheel at its own cell", func(t *testing.T) {
		h := terminalsWindowWith(t, "\x1b[?1002h\x1b[?1006h")

		h.wheel(tea.MouseWheelUp, 10, shellRow)

		// Column 10 of the window is column 9 of the screen (one column of margin), and the pointer is on its third row.
		assert.Eventually(t, func() bool { return h.typed.of("sh-1") == "\x1b[<64;10;3M" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Edge: the wheel over the tab row does nothing", func(t *testing.T) {
		h := terminalsWindowWith(t, taggedOutput("out", 120))
		before := h.visibleOf("out")

		h.wheel(tea.MouseWheelUp, 10, topBarHeight)

		assert.Equal(t, before, h.visibleOf("out"))
	})
}

// addedFile is a new file of n lines.
