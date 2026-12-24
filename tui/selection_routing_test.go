package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/terminals"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// clipboardOf is the text a command's messages put on the system clipboard, and whether one did.
// drag presses the left button at the first cell of the window, moves it through the others and releases it at the
// last; it returns what the release produced, after handing that back to the window. What a move produces is run (input
// for a program) but not handed back, so no edge scrolling goes on by itself.
func (h harness) drag(mod tea.KeyMod, cells ...canvas.CursorPositionVo) []tea.Msg {
	h.t.Helper()
	first, last := cells[0], cells[len(cells)-1]
	_, cmd := h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: first.Column, Y: first.Row, Mod: mod})
	settle(h.model, cmd)
	for _, at := range cells[1:] {
		_, moved := h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: at.Column, Y: at.Row, Mod: mod})
		tuitest.MessagesOf(moved)
	}
	_, cmd = h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: last.Column, Y: last.Row, Mod: mod})
	msgs := tuitest.MessagesOf(cmd)
	for _, msg := range msgs {
		_, next := h.model.Update(msg)
		settle(h.model, next)
	}
	return msgs
}

// at is the window cell where text first shows, moved right by offset columns.
func (h harness) at(text string, offset int) canvas.CursorPositionVo {
	h.t.Helper()
	row, column, found := h.where(text)
	require.True(h.t, found, h.screen())
	return tuitest.Cell(column+offset, row)
}

func TestAgentsPage_MouseSelection(t *testing.T) {
	t.Run("Success: a drag along a line copies it and the bottom line says how much", func(t *testing.T) {
		h := agentsWindow(t, "hello world\r\nsecond line", "beta output")
		start := h.at("hello world", 0)

		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})
		assert.Contains(t, h.raw(), canvas.StyleSelection.Render("hello"), "the selection is drawn while dragging")
		_, cmd := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})
		msgs := tuitest.MessagesOf(cmd)
		for _, msg := range msgs {
			h.model.Update(msg)
		}

		copied, found := tuitest.ClipboardOf(msgs)
		assert.True(t, found)
		assert.Equal(t, "hello", copied)
		assert.Contains(t, h.bottomLine(), "copied 5 characters")
		assert.NotContains(t, h.raw(), canvas.StyleSelection.Render("hello"), "the selection is gone after the copy")
	})
	t.Run("Success: across lines the copy is the rest of the first line and the start of the last", func(t *testing.T) {
		h := agentsWindow(t, "hello world\r\nsecond line", "beta output")
		start, end := h.at("world", 0), h.at("second", 5)

		copied, _ := tuitest.ClipboardOf(h.drag(0, start, end))

		assert.Equal(t, "world\nsecond", copied)
	})
	t.Run("Success: the selection stays inside the tile it started in", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		start, other := h.at("hello", 0), h.at("beta output", 0)
		require.Greater(t, other.Column, start.Column+20, "the tiles stand side by side")

		copied, _ := tuitest.ClipboardOf(h.drag(0, start, tuitest.Cell(other.Column+4, start.Row)))

		assert.Equal(t, "hello world", copied)
	})
	t.Run("Success: the wheel during a drag scrolls the tile and the selection grows with it", func(t *testing.T) {
		h := agentsWindow(t, taggedOutput("alpha", 80), taggedOutput("beta", 80))
		top := h.visibleOf("alpha")[0]
		start := h.at(top, 0)
		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: start.Row})

		h.wheel(tea.MouseWheelUp, start.Column+3, start.Row)
		_, cmd := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: start.Row})

		copied, _ := tuitest.ClipboardOf(tuitest.MessagesOf(cmd))
		lines := strings.Split(copied, "\n")
		require.Len(t, lines, 4, copied)
		assert.Equal(t, top[:1], lines[3], "the pressed cell ends the selection")
		assert.Equal(t, 1, strings.Count(h.screen(), "↑ 3 lines back"), "the tile scrolled three lines")
	})
	t.Run("Edge: a click without a drag copies nothing", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		start := h.at("hello", 2)

		msgs := h.drag(0, start)

		_, found := tuitest.ClipboardOf(msgs)
		assert.False(t, found)
		assert.NotContains(t, h.bottomLine(), "copied")
	})
	t.Run("Edge: selecting while typing into the agent sends it nothing and typing goes on", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		h.press("enter")
		require.True(t, h.isTyping())

		copied, _ := tuitest.ClipboardOf(h.drag(0, h.at("hello", 0), h.at("hello", 4)))
		h.typeText("x")

		assert.Equal(t, "hello", copied)
		assert.True(t, h.isTyping())
		assert.Eventually(t, func() bool { return h.input.of("a1") == "x" }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Edge: a press over an open pop-up or the bottom line selects nothing", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		start := h.at("hello", 0)
		h.press("ctrl+k")

		_, found := tuitest.ClipboardOf(h.drag(0, start, tuitest.Cell(start.Column+4, start.Row)))
		h.press("esc")
		_, fromBottom := tuitest.ClipboardOf(h.drag(0, tuitest.Cell(start.Column, len(h.lines())-1), tuitest.Cell(start.Column+4, start.Row)))

		assert.False(t, found)
		assert.False(t, fromBottom)
	})
}

func TestAgentsPage_MouseOfAProgramThatTakesIt(t *testing.T) {
	// mouseProgram asked for button-event tracking in SGR encoding, as vim does with mouse=a.
	const mouseProgram = "hello world\x1b[?1002h\x1b[?1006h"

	t.Run("Success: the press, the drag and the release go to the program, nothing is copied", func(t *testing.T) {
		h := agentsWindow(t, mouseProgram, "beta output")
		start := h.at("hello", 0)

		msgs := h.drag(0, start, tuitest.Cell(start.Column+2, start.Row))

		_, found := tuitest.ClipboardOf(msgs)
		assert.False(t, found)
		assert.Eventually(t, func() bool { return h.input.of("a1") == "\x1b[<0;1;1M\x1b[<32;3;1M\x1b[<0;3;1m" }, 5*time.Second, 5*time.Millisecond)
		assert.Empty(t, h.input.of("a2"))
	})
	t.Run("Success: holding Shift selects text instead, and the program gets nothing", func(t *testing.T) {
		h := agentsWindow(t, mouseProgram, "beta output")
		start := h.at("hello", 0)

		copied, _ := tuitest.ClipboardOf(h.drag(tea.ModShift, start, tuitest.Cell(start.Column+4, start.Row)))

		assert.Equal(t, "hello", copied)
		assert.Empty(t, h.input.of("a1"), "a forwarded press would have been sent by the drag's own commands")
	})
}

func TestTerminalsPage_MouseSelection(t *testing.T) {
	// shellTop is the window row of the shell screen's first row: under the top bar, the tab row, its underline and a blank row.
	const shellTop = topBarHeight + terminals.ShellAreaTopRows

	t.Run("Success: a drag over the shell copies its text", func(t *testing.T) {
		h := terminalsWindowWith(t, "$ ls\r\nREADME.md  go.mod")

		copied, _ := tuitest.ClipboardOf(h.drag(0, h.at("README", 0), h.at("go.mod", 5)))

		assert.Equal(t, "README.md  go.mod", copied)
	})
	t.Run("Success: dragging above the top edge keeps scrolling back while the button is held", func(t *testing.T) {
		h := terminalsWindowWith(t, taggedOutput("out", 120))
		top := h.visibleOf("out")[0]
		start := h.at(top, 0)
		require.Equal(t, shellTop, start.Row)
		_, cmd := h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		require.Nil(t, cmd)

		_, tick := h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: topBarHeight})
		require.NotNil(t, tick, "past the edge the page asks for a scroll tick")
		for range 2 {
			_, tick = h.model.Update(screen.SelectionScrollMsg{})
			require.NotNil(t, tick)
		}
		_, inside := h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: start.Row})
		_, stopped := h.model.Update(screen.SelectionScrollMsg{})
		_, cmd = h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 3, Y: start.Row})

		assert.Nil(t, inside)
		assert.Nil(t, stopped, "back inside the scrolling stops")
		assert.Contains(t, h.screen(), "↑ 2 lines back")
		copied, _ := tuitest.ClipboardOf(tuitest.MessagesOf(cmd))
		lines := strings.Split(copied, "\n")
		require.Len(t, lines, 3, copied)
		assert.True(t, strings.HasPrefix(lines[1], "out-"), copied)
		assert.Equal(t, "o", lines[2])
	})
	t.Run("Success: dragging below the bottom edge scrolls toward the live output", func(t *testing.T) {
		h := terminalsWindowWith(t, taggedOutput("out", 120))
		h.wheel(tea.MouseWheelUp, 10, shellTop+2)
		require.Contains(t, h.screen(), "↑ 3 lines back")
		start := h.at(h.visibleOf("out")[0], 0)
		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})

		_, tick := h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column, Y: len(h.lines()) + 2})
		h.model.Update(screen.SelectionScrollMsg{})
		h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column, Y: len(h.lines()) + 2})

		assert.NotNil(t, tick)
		assert.Contains(t, h.screen(), "↑ 2 lines back")
	})
	t.Run("Edge: a press on the tab row still selects nothing", func(t *testing.T) {
		h := terminalsWindowWith(t, "$ ls\r\nREADME.md  go.mod")

		_, found := tuitest.ClipboardOf(h.drag(0, tuitest.Cell(2, topBarHeight), h.at("go.mod", 5)))

		assert.False(t, found)
	})
}
