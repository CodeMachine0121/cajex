package tui

import (
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// collector is a sink that records what it receives.
type collector struct {
	mutex sync.Mutex
	data  []byte
}

func (c *collector) sink(data []byte) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.data = append(c.data, data...)
}

func (c *collector) received() string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return string(c.data)
}

func plainLines(screen *AgentScreenDomain, dimmed bool) []string {
	lines := screen.Lines(dimmed)
	for index, line := range lines {
		lines[index] = ansi.Strip(line)
	}
	return lines
}

func TestAgentScreenDomain_Lines(t *testing.T) {
	t.Run("Output is shown at the size of the screen, every row exactly as wide", func(t *testing.T) {
		screen := NewAgentScreenDomain("a1", 20, 4, nil)
		defer screen.Close()

		screen.Write([]byte("hello\r\nworld"))

		lines := screen.Lines(false)
		require.Len(t, lines, 4)
		for _, line := range lines {
			assert.Equal(t, 20, ansi.StringWidth(line))
		}
		assert.Equal(t, "hello", strings.TrimRight(plainLines(screen, false)[0], " "))
		assert.Equal(t, "world", strings.TrimRight(plainLines(screen, false)[1], " "))
	})
	t.Run("A live screen keeps the styles the agent's cells have", func(t *testing.T) {
		screen := NewAgentScreenDomain("a1", 20, 2, nil)
		defer screen.Close()

		screen.Write([]byte("\x1b[31mred\x1b[0m"))

		assert.Contains(t, screen.Lines(false)[0], "\x1b[")
		assert.NotEqual(t, "red", strings.TrimRight(screen.Lines(false)[0], " "))
	})
	t.Run("A dimmed screen is the same text in the muted colour", func(t *testing.T) {
		screen := NewAgentScreenDomain("a1", 20, 2, nil)
		defer screen.Close()
		screen.Write([]byte("\x1b[31mall done\x1b[0m"))

		lines := screen.Lines(true)

		assert.Equal(t, "all done", strings.TrimRight(ansi.Strip(lines[0]), " "))
		assert.Equal(t, styleMuted.Render("all done")+strings.Repeat(" ", 12), lines[0])
	})
	t.Run("Text wider than the screen is cut, and escape sequences cannot move the cursor out of it", func(t *testing.T) {
		screen := NewAgentScreenDomain("a1", 10, 2, nil)
		defer screen.Close()

		screen.Write([]byte("0123456789ABCDEF\x1b[2J\x1b[5;50Hfar"))

		for _, line := range screen.Lines(false) {
			assert.Equal(t, 10, ansi.StringWidth(line))
		}
	})
	t.Run("A terminal query does not block the screen", func(t *testing.T) {
		screen := NewAgentScreenDomain("a1", 20, 2, nil)
		defer screen.Close()
		done := make(chan struct{})

		go func() {
			screen.Write([]byte("\x1b[c\x1b[6nafter"))
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("writing a terminal query blocked")
		}
		assert.Equal(t, "after", strings.TrimRight(plainLines(screen, false)[0], " "))
	})
}

func TestAgentScreenDomain_WindowTitle(t *testing.T) {
	tests := []struct {
		name     string
		writes   []string
		expected string
	}{
		{name: "A title whose symbol holds the byte 0x9C stays off the screen", writes: []string{"❯ \x1b]0;✳ TUI 輸入框 Shift+Enter 斷行\x07"}, expected: "❯"},
		{name: "A title ended by ESC \\ stays off the screen", writes: []string{"\x1b]2;✳ Fix login\x1b\\done"}, expected: "done"},
		{name: "A title split across writes stays off the screen", writes: []string{"\x1b]0;\xe2", "\x9c", "\xb3 Fix login\x07after"}, expected: "after"},
		{name: "Text after a title is printed as usual", writes: []string{"\x1b]0;✳ title\x07輸入框 ✳ ok"}, expected: "輸入框 ✳ ok"},
		{name: "A title ended by a lone 8-bit String Terminator stays off the screen", writes: []string{"\x1b]0;title\x9cafter"}, expected: "after"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := NewAgentScreenDomain("a1", 40, 2, nil)
			defer screen.Close()

			for _, write := range tt.writes {
				screen.Write([]byte(write))
			}

			assert.Equal(t, tt.expected, strings.TrimRight(plainLines(screen, false)[0], " "))
		})
	}
}

func TestAgentScreenDomain_Resize(t *testing.T) {
	screen := NewAgentScreenDomain("a1", 20, 4, nil)
	defer screen.Close()

	screen.Resize(30, 6)
	width, height := screen.Size()
	screen.Resize(0, 0)
	minimumWidth, minimumHeight := screen.Size()

	assert.Equal(t, [2]int{30, 6}, [2]int{width, height})
	assert.Equal(t, [2]int{1, 1}, [2]int{minimumWidth, minimumHeight}, "a screen is never smaller than one cell")
	assert.Equal(t, "a1", screen.AgentID())
}

func TestAgentScreenDomain_Sink(t *testing.T) {
	typedKey := func(text string) tea.KeyPressMsg { return tea.KeyPressMsg{Code: rune(text[0]), Text: text} }

	t.Run("Typed keys reach the sink in order", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
		defer screen.Close()

		screen.SendKey(typedKey("h"))
		screen.SendKey(typedKey("i"))
		screen.SendKey(tea.KeyPressMsg{Code: tea.KeyEnter})

		assert.Eventually(t, func() bool { return received.received() == "hi\r" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Newline keys break the agent's prompt line, a plain enter submits it", func(t *testing.T) {
		tests := []struct {
			name     string
			key      tea.KeyPressMsg
			expected string
		}{
			{name: "Enter submits", key: tea.KeyPressMsg{Code: tea.KeyEnter}, expected: "\r"},
			{name: "Shift+Enter is a newline", key: tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}, expected: "\x1b\r"},
			{name: "Shift+Enter with Caps Lock on is a newline", key: tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift | tea.ModCapsLock}, expected: "\x1b\r"},
			{name: "Enter with Caps Lock on submits", key: tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCapsLock}, expected: "\r"},
			{name: "Alt+Enter is a newline", key: tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}, expected: "\x1b\r"},
			{name: "Ctrl+J is a line feed", key: tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl}, expected: "\n"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				received := &collector{}
				screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
				defer screen.Close()

				screen.SendKey(tt.key)

				assert.Eventually(t, func() bool { return received.received() == tt.expected }, 2*time.Second, 5*time.Millisecond)
			})
		}
	})
	t.Run("Keys are encoded for the agent's terminal modes", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
		defer screen.Close()

		screen.SendKey(tea.KeyPressMsg{Code: tea.KeyUp})
		screen.Write([]byte("\x1b[?1h")) // application cursor keys
		screen.SendKey(tea.KeyPressMsg{Code: tea.KeyUp})

		assert.Eventually(t, func() bool { return received.received() == "\x1b[A\x1bOA" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Pasted text is bracketed only when the agent asked for it", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
		defer screen.Close()

		screen.Paste("one")
		screen.Write([]byte("\x1b[?2004h"))
		screen.Paste("two")

		assert.Eventually(t, func() bool { return received.received() == "one\x1b[200~two\x1b[201~" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Answers to the agent's terminal queries go to the sink", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
		defer screen.Close()

		screen.Write([]byte("\x1b[6n"))

		assert.Eventually(t, func() bool { return strings.HasSuffix(received.received(), "R") }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Without a sink everything is discarded and later keys still go through once a sink is set", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, nil)
		defer screen.Close()

		screen.SendKey(typedKey("x"))
		time.Sleep(50 * time.Millisecond)
		screen.SetSink(received.sink)
		screen.SendKey(typedKey("y"))

		assert.Eventually(t, func() bool { return received.received() == "y" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Taking the sink away discards what comes next", func(t *testing.T) {
		received := &collector{}
		screen := NewAgentScreenDomain("a1", 20, 2, received.sink)
		defer screen.Close()
		screen.SendKey(typedKey("a"))
		assert.Eventually(t, func() bool { return received.received() == "a" }, 2*time.Second, 5*time.Millisecond)

		screen.SetSink(nil)
		screen.SendKey(typedKey("b"))
		time.Sleep(50 * time.Millisecond)

		assert.Equal(t, "a", received.received())
	})
}
