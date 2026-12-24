package screen

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// mockTerminalLink is a testify mock of the calls behind a TerminalLinkVo.
type mockTerminalLink struct {
	mock.Mock
}

func (m *mockTerminalLink) Follow(ctx context.Context, id string, onOutput func([]byte)) error {
	return m.Called(ctx, id, onOutput).Error(0)
}

func (m *mockTerminalLink) Send(ctx context.Context, id string, data []byte) error {
	return m.Called(ctx, id, string(data)).Error(0)
}

func (m *mockTerminalLink) Resize(ctx context.Context, id string, columns, rows int) error {
	return m.Called(ctx, id, columns, rows).Error(0)
}

// liveTerminals are the terminals of a page over a mocked Daemon.
func liveTerminals(t *testing.T) (*LiveTerminalsDomain, *mockTerminalLink) {
	t.Helper()
	link := new(mockTerminalLink)
	terminals := NewLiveTerminalsDomain(TerminalLinkVo{Follow: link.Follow, Send: link.Send, Resize: link.Resize})
	t.Cleanup(terminals.Reset)
	return terminals, link
}

// resizeAnswers runs the resizes in a command and returns the Daemon's answers.
func resizeAnswers(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, isBatch := msg.(tea.BatchMsg)
	if !isBatch {
		return []tea.Msg{msg}
	}
	var answers []tea.Msg
	for _, inner := range batch {
		answers = append(answers, resizeAnswers(inner)...)
	}
	return answers
}

func noneEnded(string) tea.Cmd { return nil }

func sizeOf(t *testing.T, terminals *LiveTerminalsDomain, id string) TerminalSizeVo {
	t.Helper()
	shown, found := terminals.Screen(id)
	require.True(t, found, id)
	columns, rows := shown.Size()
	return TerminalSizeVo{Columns: columns, Rows: rows}
}

func TestLiveTerminalsDomain_StartSize(t *testing.T) {
	drawn := canvas.RectVo{X: 1, Y: 3, Width: 60, Height: 12}
	tests := []struct {
		name     string
		before   []LiveTerminalVo
		terminal LiveTerminalVo
		expected TerminalSizeVo
	}{
		{"A drawn terminal starts in the size of its area", nil, LiveTerminalVo{ID: "a", Area: drawn}, TerminalSizeVo{60, 12}},
		{"An area without room gives one cell", nil, LiveTerminalVo{ID: "a", Area: canvas.RectVo{X: 1, Y: 3}}, TerminalSizeVo{1, 1}},
		{"One that was never drawn starts in 80 by 24", nil, LiveTerminalVo{ID: "a"}, TerminalSizeVo{80, 24}},
		{"One that is not drawn now keeps the size it had", []LiveTerminalVo{{ID: "a", Area: drawn}}, LiveTerminalVo{ID: "a"}, TerminalSizeVo{60, 12}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminals, _ := liveTerminals(t)
			for _, before := range tt.before {
				terminals.Start(before)
			}

			terminals.Start(tt.terminal)

			assert.Equal(t, tt.expected, sizeOf(t, terminals, "a"))
		})
	}
}

func TestLiveTerminalsDomain_Follow(t *testing.T) {
	area := canvas.RectVo{Width: 60, Height: 12}
	t.Run("One that is not shown any more loses its screen", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Follow([]LiveTerminalVo{{ID: "a", Area: area}, {ID: "b", Area: area}}, noneEnded)

		terminals.Follow([]LiveTerminalVo{{ID: "b", Area: area}}, noneEnded)

		_, hasA := terminals.Screen("a")
		_, hasB := terminals.Screen("b")
		assert.False(t, hasA)
		assert.True(t, hasB)
	})

	restarts := []struct {
		name      string
		ended     bool
		state     LiveStateVo
		restarted bool
	}{
		{"A running one whose stream goes on keeps its screen", false, LiveRunning, false},
		{"A running one whose stream ended starts again", true, LiveRunning, true},
		{"A queued one whose stream ended starts again", true, LiveQueued, true},
		{"One that ended itself keeps its last output", true, LiveEnded, false},
	}
	for _, tt := range restarts {
		t.Run(tt.name, func(t *testing.T) {
			terminals, _ := liveTerminals(t)
			terminals.Follow([]LiveTerminalVo{{ID: "a", Area: area}}, noneEnded)
			before, _ := terminals.Screen("a")
			if tt.ended {
				terminals.Update(OutputEndedMsg{Stream: terminals.streams["a"]})
			}

			terminals.Follow([]LiveTerminalVo{{ID: "a", Area: area, State: tt.state}}, noneEnded)

			after, _ := terminals.Screen("a")
			assert.Equal(t, tt.restarted, before != after)
		})
	}

	typing := []struct {
		name     string
		shown    []LiveTerminalVo
		expected string
		said     []string
	}{
		{"Typing goes on while the terminal runs", []LiveTerminalVo{{ID: "a", Area: area}}, "a", nil},
		{"Typing goes on while the terminal waits", []LiveTerminalVo{{ID: "a", Area: area, State: LiveQueued}}, "a", nil},
		{"Typing stops when the terminal ended", []LiveTerminalVo{{ID: "a", Area: area, State: LiveEnded}}, "", []string{"a"}},
		{"Typing stops when the terminal is gone", nil, "", []string{"a"}},
	}
	for _, tt := range typing {
		t.Run(tt.name, func(t *testing.T) {
			terminals, _ := liveTerminals(t)
			terminals.Follow([]LiveTerminalVo{{ID: "a", Area: area}}, noneEnded)
			terminals.BeginTyping("a")
			var said []string

			terminals.Follow(tt.shown, func(id string) tea.Cmd { said = append(said, id); return nil })

			assert.Equal(t, tt.expected, terminals.TypingID())
			assert.Equal(t, tt.said, said)
		})
	}
}

func TestLiveTerminalsDomain_Fit(t *testing.T) {
	small, large := canvas.RectVo{Width: 60, Height: 12}, canvas.RectVo{Width: 90, Height: 30}
	t.Run("The Daemon hears of a size once", func(t *testing.T) {
		terminals, link := liveTerminals(t)
		link.On("Resize", mock.Anything, "a", 90, 30).Return(nil).Once()
		terminals.Start(LiveTerminalVo{ID: "a", Area: small})

		first := resizeAnswers(terminals.Fit([]LiveTerminalVo{{ID: "a", Area: large}}))
		second := resizeAnswers(terminals.Fit([]LiveTerminalVo{{ID: "a", Area: large}}))

		assert.Len(t, first, 1)
		assert.Empty(t, second)
		assert.Equal(t, TerminalSizeVo{90, 30}, sizeOf(t, terminals, "a"))
		link.AssertExpectations(t)
	})
	for name, state := range map[string]LiveStateVo{"queued": LiveQueued, "ended": LiveEnded} {
		t.Run("Only the screen of a "+name+" terminal gets the size", func(t *testing.T) {
			terminals, _ := liveTerminals(t)
			terminals.Start(LiveTerminalVo{ID: "a", Area: small})

			answers := resizeAnswers(terminals.Fit([]LiveTerminalVo{{ID: "a", Area: large, State: state}}))

			assert.Empty(t, answers)
			assert.Equal(t, TerminalSizeVo{90, 30}, sizeOf(t, terminals, "a"))
		})
	}
	t.Run("One that is not drawn keeps its size", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: small})

		answers := resizeAnswers(terminals.Fit([]LiveTerminalVo{{ID: "a"}}))

		assert.Empty(t, answers)
		assert.Equal(t, TerminalSizeVo{60, 12}, sizeOf(t, terminals, "a"))
	})
	t.Run("A refused size is told again, whatever another page's terminals hear", func(t *testing.T) {
		terminals, link := liveTerminals(t)
		others, _ := liveTerminals(t)
		link.On("Resize", mock.Anything, "a", 60, 12).Return(errors.New("busy")).Twice()
		shown := []LiveTerminalVo{{ID: "a", Area: small}}
		terminals.Start(shown[0])
		others.Start(shown[0])
		others.sent["a"] = shown[0].Size()

		for _, answer := range resizeAnswers(terminals.Fit(shown)) {
			terminals.Update(answer)
			others.Update(answer)
		}

		assert.Len(t, resizeAnswers(terminals.Fit(shown)), 1)
		assert.Empty(t, resizeAnswers(others.Fit(shown)), "its own size was not refused")
		link.AssertExpectations(t)
	})
}

func TestLiveTerminalsDomain_Typing(t *testing.T) {
	area := canvas.RectVo{X: 5, Y: 7, Width: 60, Height: 12}
	received := func(link *mockTerminalLink, id string) <-chan string {
		texts := make(chan string, 8)
		link.On("Send", mock.Anything, id, mock.Anything).Run(func(args mock.Arguments) { texts <- args.String(2) }).Return(nil)
		return texts
	}
	next := func(t *testing.T, texts <-chan string) string {
		t.Helper()
		select {
		case text := <-texts:
			return text
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was typed into the terminal")
			return ""
		}
	}
	t.Run("Keys and pastes go to the terminal typed into only", func(t *testing.T) {
		terminals, link := liveTerminals(t)
		texts := received(link, "a")
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		terminals.Start(LiveTerminalVo{ID: "b", Area: area})
		terminals.BeginTyping("b")

		terminals.BeginTyping("a")
		terminals.SendKey(tea.KeyPressMsg{Code: 'x', Text: "x"})
		assert.Equal(t, "x", next(t, texts))
		terminals.Paste("pasted")

		assert.Equal(t, "pasted", next(t, texts))
	})
	t.Run("A terminal without a screen gets them once it is started", func(t *testing.T) {
		terminals, link := liveTerminals(t)
		texts := received(link, "a")
		terminals.BeginTyping("a")

		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		terminals.Paste("late")

		assert.Equal(t, "late", next(t, texts))
	})
	t.Run("A dropped terminal stays the one typed into until typing ends", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		terminals.BeginTyping("a")

		terminals.Drop("a")
		assert.Equal(t, "a", terminals.TypingID())
		terminals.EndTyping()

		assert.Empty(t, terminals.TypingID())
	})
	t.Run("The text cursor lies in the area the screen is drawn in", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		_, before := terminals.TextCursor(area)
		terminals.BeginTyping("a")
		terminals.Update(OutputMsg{Stream: terminals.streams["a"], Data: []byte("one\r\nab")})

		cursor, active := terminals.TextCursor(area)

		assert.False(t, before, "nothing is typed into")
		assert.True(t, active)
		assert.Equal(t, canvas.CursorPositionVo{Column: 7, Row: 8}, cursor.Position)
	})
}

func TestLiveTerminalsDomain_Messages(t *testing.T) {
	area := canvas.RectVo{Width: 60, Height: 12}
	t.Run("Output of a stream that was replaced is not shown", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		replaced := terminals.streams["a"]
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})

		cmd := terminals.Update(OutputMsg{Stream: replaced, Data: []byte("late")})
		terminals.Update(OutputMsg{Stream: terminals.streams["a"], Data: []byte("fresh")})

		shown, _ := terminals.Screen("a")
		assert.Nil(t, cmd)
		assert.False(t, terminals.Follows(replaced))
		assert.Contains(t, ansi.Strip(shown.Lines(false)[0]), "fresh")
	})
	t.Run("Lost input is reported by the terminal's name", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		shown, _ := terminals.Screen("a")
		nameOf := func(id string) string { return "agent " + id }

		cmd := terminals.ReportInputFailure(InputFailedMsg{Screen: shown, Err: errors.New("gone"), Unsent: 2}, nameOf)
		stray := terminals.ReportInputFailure(InputFailedMsg{Screen: nil, Err: errors.New("gone")}, nameOf)

		require.NotNil(t, cmd)
		first := cmd().(tea.BatchMsg)[0]()
		assert.Equal(t, page.StatusMsg{Text: "agent a did not get 2 bytes of input: gone", Level: page.LevelError}, first)
		assert.Nil(t, stray)
	})
	t.Run("Only a running terminal's pane takes input", func(t *testing.T) {
		terminals, _ := liveTerminals(t)
		terminals.Start(LiveTerminalVo{ID: "a", Area: area})
		for state, takesInput := range map[LiveStateVo]bool{LiveRunning: true, LiveQueued: false, LiveEnded: false} {
			pane, found := terminals.Pane(LiveTerminalVo{ID: "a", Area: area, State: state})

			assert.True(t, found)
			assert.Equal(t, takesInput, pane.Send != nil)
		}
		_, found := terminals.Pane(LiveTerminalVo{ID: "none", Area: area})
		assert.False(t, found)
	})
}
