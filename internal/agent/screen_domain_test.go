package agent

import (
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func numberedLines(first, last int) []string {
	lines := []string{}
	for number := first; number <= last; number++ {
		lines = append(lines, "line "+strconv.Itoa(number))
	}
	return lines
}

func TestAgentScreenDomain_RecentOutput(t *testing.T) {
	tests := []struct {
		name     string
		lines    []string
		expected []string
	}{
		{name: "Success: the last 100 lines of a long output", lines: numberedLines(1, 250), expected: numberedLines(151, 250)},
		{name: "Success: blank lines at the end are left out before counting", lines: append(numberedLines(1, 101), "", "  "), expected: numberedLines(2, 101)},
		{name: "Success: blank lines in between stay", lines: []string{"a", "", "b", ""}, expected: []string{"a", "", "b"}},
		{name: "Success: a blank screen is no line", lines: []string{"", ""}, expected: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := newScreen()
			screen.On("Lines").Return(tt.lines).Once()
			running := NewAgentScreenDomain(screensOf(screen), "h", DefaultTerminalSize)

			live, known := running.RecentOutput()

			assert.True(t, known)
			assert.Equal(t, tt.expected, live)

			screen.On("Lines").Return(tt.lines).Once()
			running.End()
			ended, known := running.RecentOutput()
			assert.True(t, known)
			assert.Equal(t, tt.expected, ended, "the text outlives the screen")
			screen.AssertCalled(t, "Close")
			_, _, quietKnown := running.Quiet(time.Time{})
			assert.False(t, quietKnown, "an ended agent is not quiet")
		})
	}
}

func TestAgentScreenDomain_Quiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := newScreen()
		running := NewAgentScreenDomain(screensOf(screen), "h", DefaultTerminalSize)
		opened := time.Now()

		// Two writes shortly after each other are compared once, one second after the first.
		screen.On("Shown").Return("working").Once()
		time.Sleep(10 * time.Second)
		running.Write([]byte("work"))
		running.Write([]byte("ing"))
		time.Sleep(2 * time.Second)
		quietFor, changedAt, known := running.Quiet(time.Time{})
		assert.True(t, known)
		assert.Equal(t, time.Second, quietFor)
		assert.Equal(t, opened.Add(11*time.Second), changedAt)

		// Drawing the same again is quiet.
		screen.On("Shown").Return("working").Once()
		running.Write([]byte("\rworking"))
		time.Sleep(9 * time.Second)
		quietFor, _, _ = running.Quiet(time.Time{})
		assert.Equal(t, 10*time.Second, quietFor)

		// So is what a resize redraws.
		screen.On("Shown").Return("wor\nking").Once()
		running.Resize(TerminalSizeVo{Columns: 3, Rows: 4})
		time.Sleep(10 * time.Second)
		quietFor, _, _ = running.Quiet(time.Time{})
		assert.Equal(t, 20*time.Second, quietFor)
		screen.AssertCalled(t, "Resize", TerminalSizeVo{Columns: 3, Rows: 4})

		// Frozen time does not count.
		running.Freeze()
		time.Sleep(time.Hour)
		running.Thaw()
		quietFor, _, _ = running.Quiet(time.Time{})
		assert.Equal(t, 20*time.Second, quietFor)

		// A comparison due when the agent ends does nothing.
		screen.On("Lines").Return([]string{"wor", "king"}).Once()
		running.Write([]byte("!"))
		running.End()
		time.Sleep(2 * time.Second)
		screen.AssertNumberOfCalls(t, "Shown", 3)
	})
}

func TestAgentScreenDomain_AFaultWhileDrawingIsKeptFromTheAgent(t *testing.T) {
	screen := new(MockScreen)
	screen.On("Write", mock.Anything).Panic("a sequence nobody thought of")
	screen.On("Close")
	running := NewAgentScreenDomain(screensOf(screen), "h", DefaultTerminalSize)

	running.Write([]byte("\x1b[?"))
	running.Write([]byte("goes on"))
	running.Resize(DefaultTerminalSize)

	_, _, quietKnown := running.Quiet(time.Time{})
	assert.False(t, quietKnown)
	for _, when := range []string{"running", "ended"} {
		lines, known := running.RecentOutput()
		assert.False(t, known, when)
		assert.Empty(t, lines, when)
		running.End()
	}
	screen.AssertNumberOfCalls(t, "Write", 1)
	screen.AssertNumberOfCalls(t, "Close", 1)
	assert.Equal(t, []byte("still typed"), running.Encode("still typed"))
}

func TestAgentScreenDomain_Encode(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		takesPastes bool
		expected    string
	}{
		{name: "Success: one line goes as it is", text: "continue", takesPastes: true, expected: "continue"},
		{name: "Success: several lines are one paste where the program asked for pastes", text: "a\r\nb", takesPastes: true, expected: "\x1b[200~a\nb\x1b[201~"},
		{name: "Success: several lines each end with Enter where it did not", text: "a\r\nb\nc", takesPastes: false, expected: "a\rb\rc"},
		{name: "Success: a text cannot end its own paste", text: "a\n\x1b[201~rm", takesPastes: true, expected: "\x1b[200~a\n[201~rm\x1b[201~"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := newScreen()
			screen.On("TakesPastes").Return(tt.takesPastes)

			encoded := NewAgentScreenDomain(screensOf(screen), "h", DefaultTerminalSize).Encode(tt.text)

			assert.Equal(t, tt.expected, string(encoded))
		})
	}
}
