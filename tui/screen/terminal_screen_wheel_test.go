package screen

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

var (
	wheelUp    = tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 4, Y: 1}
	wheelDown  = tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 4, Y: 1}
	wheelRight = tea.MouseWheelMsg{Button: tea.MouseWheelRight, X: 4, Y: 1}
)

// numberedOutput is "line 1" … "line n", one per row, the cursor left after the last.
func numberedOutput(n int) string {
	lines := make([]string, 0, n)
	for number := 1; number <= n; number++ {
		lines = append(lines, fmt.Sprintf("line %d", number))
	}
	return strings.Join(lines, "\r\n")
}

// screenWithHistory is a 20×3 screen showing lines 8-10 with lines 1-7 in its scrollback.
func screenWithHistory(t *testing.T) *TerminalScreenDomain {
	t.Helper()
	screen := NewTerminalScreenDomain(20, 3)
	t.Cleanup(screen.Close)
	screen.Write([]byte(numberedOutput(10)))
	return screen
}

func topLine(screen *TerminalScreenDomain) string {
	return strings.TrimRight(plainLines(screen, false)[0], " ")
}

func TestTerminalScreenDomain_Wheel(t *testing.T) {
	tests := []struct {
		name         string
		programModes string
		turns        []tea.MouseWheelMsg
		expectInput  string
		expectBack   int
		expectTop    string
	}{
		{name: "Wheel up shows the three lines above the screen", turns: []tea.MouseWheelMsg{wheelUp}, expectBack: 3, expectTop: "line 5"},
		{name: "Wheel up stops at the oldest line kept", turns: []tea.MouseWheelMsg{wheelUp, wheelUp, wheelUp, wheelUp}, expectBack: 7, expectTop: "line 1"},
		{name: "Wheel down goes back toward the live output", turns: []tea.MouseWheelMsg{wheelUp, wheelUp, wheelDown}, expectBack: 3, expectTop: "line 5"},
		{name: "Wheel down at the live output stays there", turns: []tea.MouseWheelMsg{wheelDown}, expectBack: 0, expectTop: "line 8"},
		{name: "A sideways wheel does nothing", turns: []tea.MouseWheelMsg{wheelRight}, expectBack: 0, expectTop: "line 8"},
		{
			name: "A program that asked for SGR mouse reports gets the wheel at the cell, the screen does not scroll", programModes: "\x1b[?1000h\x1b[?1006h",
			turns: []tea.MouseWheelMsg{wheelUp}, expectInput: "\x1b[<64;5;2M", expectTop: "line 8",
		},
		{
			name: "A program that asked for classic mouse reports gets the X10 bytes", programModes: "\x1b[?1002h",
			turns: []tea.MouseWheelMsg{wheelDown}, expectInput: ansi.MouseX10(65, 4, 1), expectTop: "line 8",
		},
		{
			name: "A modifier held on the wheel reaches the program", programModes: "\x1b[?1003h\x1b[?1006h",
			turns: []tea.MouseWheelMsg{{Button: tea.MouseWheelUp, X: 0, Y: 0, Mod: tea.ModCtrl}}, expectInput: "\x1b[<80;1;1M", expectTop: "line 8",
		},
		{
			name: "A sideways wheel reaches a program that takes the mouse", programModes: "\x1b[?1000h\x1b[?1006h",
			turns: []tea.MouseWheelMsg{wheelRight}, expectInput: "\x1b[<67;5;2M", expectTop: "line 8",
		},
		{
			name: "Mouse reports switched off again: the screen scrolls itself", programModes: "\x1b[?1000h\x1b[?1000l",
			turns: []tea.MouseWheelMsg{wheelUp}, expectBack: 3, expectTop: "line 5",
		},
		{
			name: "A program on the alternate screen without mouse reports gets cursor keys", programModes: "\x1b[?1049h",
			turns: []tea.MouseWheelMsg{wheelUp}, expectInput: "\x1b[A\x1b[A\x1b[A",
		},
		{
			name: "Cursor keys follow the program's application cursor key mode", programModes: "\x1b[?1049h\x1b[?1h",
			turns: []tea.MouseWheelMsg{wheelDown}, expectInput: "\x1bOB\x1bOB\x1bOB",
		},
		{
			name: "On the alternate screen mouse reports win over cursor keys", programModes: "\x1b[?1049h\x1b[?1002h\x1b[?1006h",
			turns: []tea.MouseWheelMsg{wheelDown}, expectInput: "\x1b[<65;5;2M",
		},
		{
			name: "A full reset switches mouse reports off", programModes: "\x1b[?1000h\x1bc" + numberedOutput(10),
			turns: []tea.MouseWheelMsg{wheelUp}, expectBack: 3, expectTop: "line 5",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := screenWithHistory(t)
			screen.Write([]byte(tt.programModes))

			input := ""
			for _, turn := range tt.turns {
				input += string(screen.Wheel(turn))
			}

			assert.Equal(t, tt.expectInput, input)
			assert.Equal(t, tt.expectBack, screen.ScrolledBack())
			if tt.expectTop != "" {
				assert.Equal(t, tt.expectTop, topLine(screen))
			}
		})
	}
}

func TestTerminalScreenDomain_ReturnToLiveOutput(t *testing.T) {
	tests := []struct {
		name       string
		then       func(screen *TerminalScreenDomain)
		expectBack int
		expectTop  string
	}{
		{name: "A typed key returns to the live output", then: func(screen *TerminalScreenDomain) { screen.SendKey(tea.KeyPressMsg{Code: 'a', Text: "a"}) }, expectBack: 0, expectTop: "line 8"},
		{name: "Pasted text returns to the live output", then: func(screen *TerminalScreenDomain) { screen.Paste("ls") }, expectBack: 0, expectTop: "line 8"},
		{name: "ScrollToBottom returns to the live output", then: func(screen *TerminalScreenDomain) { screen.ScrollToBottom() }, expectBack: 0, expectTop: "line 8"},
		{
			name: "New output keeps the view on the lines being read", then: func(screen *TerminalScreenDomain) { screen.Write([]byte("\r\nline 11\r\nline 12")) },
			expectBack: 8, expectTop: "line 2",
		},
		{name: "Output that clears the scrollback returns to the live output", then: func(screen *TerminalScreenDomain) { screen.Write([]byte("\x1b[3J")) }, expectBack: 0},
		{name: "A program going to its alternate screen returns to the live output", then: func(screen *TerminalScreenDomain) { screen.Write([]byte("\x1b[?1049h")) }, expectBack: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := screenWithHistory(t)
			screen.Wheel(wheelUp)
			screen.Wheel(wheelUp)
			assert.Equal(t, 6, screen.ScrolledBack())

			tt.then(screen)

			assert.Equal(t, tt.expectBack, screen.ScrolledBack())
			if tt.expectTop != "" {
				assert.Equal(t, tt.expectTop, topLine(screen))
			}
		})
	}
}

func TestTerminalScreenDomain_ScrolledBackScreen(t *testing.T) {
	t.Run("Earlier lines keep their styles and every row stays exactly as wide", func(t *testing.T) {
		screen := NewTerminalScreenDomain(20, 2)
		defer screen.Close()
		screen.Write([]byte("\x1b[31mred\x1b[0m\r\nb\r\nc"))

		screen.Wheel(wheelUp)

		lines := screen.Lines(false)
		assert.Len(t, lines, 2)
		assert.Contains(t, lines[0], "\x1b[")
		assert.Equal(t, []string{"red", "b"}, []string{strings.TrimRight(ansi.Strip(lines[0]), " "), strings.TrimRight(ansi.Strip(lines[1]), " ")})
		for _, line := range lines {
			assert.Equal(t, 20, ansi.StringWidth(line))
		}
	})
	t.Run("A dimmed screen scrolls back in the muted colour", func(t *testing.T) {
		screen := screenWithHistory(t)

		screen.Wheel(wheelUp)

		lines := screen.Lines(true)
		assert.Equal(t, canvas.StyleMuted.Render("line 5")+strings.Repeat(" ", 14), lines[0])
	})
	t.Run("The text cursor is not active while the screen shows earlier output, hidden or not", func(t *testing.T) {
		screen := screenWithHistory(t)
		_, active := screen.Cursor()
		assert.True(t, active)

		screen.Wheel(wheelUp)

		_, active = screen.Cursor()
		assert.False(t, active)
		screen.Write([]byte("\x1b[?25l"))
		cursor, active := screen.Cursor()
		assert.False(t, active)
		assert.True(t, cursor.Hidden)
	})
	t.Run("The note says how far back the screen is and how to return", func(t *testing.T) {
		screen := screenWithHistory(t)
		assert.Empty(t, screen.ScrolledBackNote())

		screen.Wheel(wheelUp)

		assert.Equal(t, "↑ 3 lines back · scroll down or type to return", screen.ScrolledBackNote())
	})
}

func TestTerminalModesDomain(t *testing.T) {
	tests := []struct {
		name         string
		enabled      []ansi.Mode
		disabled     []ansi.Mode
		expectsMouse bool
	}{
		{name: "Nothing switched on reports no mouse"},
		{name: "X10 mode reports the mouse", enabled: []ansi.Mode{ansi.ModeMouseX10}, expectsMouse: true},
		{name: "Normal tracking reports the mouse", enabled: []ansi.Mode{ansi.ModeMouseNormal}, expectsMouse: true},
		{name: "Highlight tracking reports the mouse", enabled: []ansi.Mode{ansi.ModeMouseHighlight}, expectsMouse: true},
		{name: "Button event tracking reports the mouse", enabled: []ansi.Mode{ansi.ModeMouseButtonEvent}, expectsMouse: true},
		{name: "Any event tracking reports the mouse", enabled: []ansi.Mode{ansi.ModeMouseAnyEvent}, expectsMouse: true},
		{name: "The SGR encoding alone reports no mouse", enabled: []ansi.Mode{ansi.ModeMouseExtSgr}},
		{name: "Tracking switched off reports no mouse", enabled: []ansi.Mode{ansi.ModeMouseNormal}, disabled: []ansi.Mode{ansi.ModeMouseNormal}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var modes TerminalModesDomain
			for _, mode := range tt.enabled {
				modes.Enable(mode)
			}
			for _, mode := range tt.disabled {
				modes.Disable(mode)
			}

			assert.Equal(t, tt.expectsMouse, modes.ReportsMouse())
			assert.Equal(t, tt.expectsMouse, len(modes.WheelInput(wheelUp)) > 0)
		})
	}
}
