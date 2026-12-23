package terminal

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

func TestScreenProxy(t *testing.T) {
	size := agent.TerminalSizeVo{Columns: 20, Rows: 4}
	manyLines := ""
	for number := 1; number <= 1100; number++ {
		manyLines += fmt.Sprintf("line %d\r\n", number)
	}
	tests := []struct {
		name           string
		output         []string
		resizeTo       agent.TerminalSizeVo
		expectedLines  []string
		expectedPastes bool
	}{
		{name: "Success: colours and cursor moves leave plain text", output: []string{"\x1b[31mred\x1b[0m\r\nab\x1b[1Dc"}, expectedLines: []string{"red", "ac", "", ""}},
		{name: "Success: lines that scrolled off come first", output: []string{"1\r\n2\r\n3\r\n4\r\n5"}, expectedLines: []string{"1", "2", "3", "4", "5"}},
		{name: "Success: the alternate screen shows itself alone", output: []string{"1\r\n2\r\n3\r\n4\r\n5", "\x1b[?1049h\x1b[Hmenu"}, expectedLines: []string{"menu", "", "", ""}},
		{name: "Success: a window title is no text", output: []string{"\x1b]0;títle ✳\x07ready"}, expectedLines: []string{"ready", "", "", ""}},
		{name: "Success: wide characters stay whole", output: []string{"完成 ok"}, expectedLines: []string{"完成 ok", "", "", ""}},
		{name: "Success: questions to the terminal do not hold the program up", output: []string{"\x1b[c\x1b[6n\x1b[>q", "\x1b[c", "on"}, expectedLines: []string{"on", "", "", ""}},
		{name: "Success: a program that asks for marked pastes", output: []string{"\x1b[?2004h"}, expectedLines: []string{"", "", "", ""}, expectedPastes: true},
		{name: "Success: a program that no longer wants them", output: []string{"\x1b[?2004h\x1b[?25l", "\x1b[?2004l"}, expectedLines: []string{"", "", "", ""}},
		{name: "Success: a resized screen has the new size", output: []string{"a"}, resizeTo: agent.TerminalSizeVo{Columns: 10, Rows: 2}, expectedLines: []string{"a", ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := NewScreenProxy().Open(size)
			defer screen.Close()

			for _, chunk := range tt.output {
				screen.Write([]byte(chunk))
			}
			if tt.resizeTo != (agent.TerminalSizeVo{}) {
				screen.Resize(tt.resizeTo)
			}

			assert.Equal(t, tt.expectedLines, screen.Lines())
			assert.Equal(t, tt.expectedPastes, screen.TakesPastes())
		})
	}

	t.Run("Success: a thousand lines that scrolled off are kept", func(t *testing.T) {
		screen := NewScreenProxy().Open(size)
		screen.Write([]byte(manyLines))

		lines := screen.Lines()
		screen.Close()

		assert.Len(t, lines, 1004)
		assert.Equal(t, "line 98", lines[0])
	})

	t.Run("Success: what is shown tells a redraw from a change", func(t *testing.T) {
		screen := NewScreenProxy().Open(size)
		defer screen.Close()
		screen.Write([]byte("\x1b[Hworking 1s"))
		before := screen.Shown()

		screen.Write([]byte("\x1b[H\x1b[2Jworking \x1b[1m1s"))
		assert.Equal(t, before, screen.Shown())

		screen.Write([]byte("\x1b[H\x1b[2Jworking 2s"))
		assert.NotEqual(t, before, screen.Shown())
	})
}
