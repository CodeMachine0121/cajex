package screen

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingSink records every call it gets; fail decides, per call number (1-based), whether that call is refused.
type recordingSink struct {
	mutex    sync.Mutex
	calls    []int
	received strings.Builder
	fail     func(call int) error
}

func (r *recordingSink) send(data []byte) error {
	r.mutex.Lock()
	call := len(r.calls) + 1
	r.calls = append(r.calls, len(data))
	r.mutex.Unlock()
	if r.fail != nil {
		if err := r.fail(call); err != nil {
			return err
		}
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.received.Write(data)
	return nil
}

func (r *recordingSink) text() string {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return r.received.String()
}

func (r *recordingSink) callSizes() []int {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return append([]int(nil), r.calls...)
}

// pasted is a text of n bytes whose every line says where it starts, so a missing or doubled piece shows.
func pasted(n int) string {
	var text strings.Builder
	for line := 0; text.Len() < n; line++ {
		fmt.Fprintf(&text, "%09d\n", line)
	}
	return text.String()[:n]
}

func TestTerminalScreenDomain_InputDelivery(t *testing.T) {
	t.Run("Success: a paste never waits for a stuck sink, and reaches it whole and in order once it moves", func(t *testing.T) {
		release := make(chan struct{})
		sink := &recordingSink{fail: func(int) error { <-release; return nil }}
		screen := NewTerminalScreenDomain(20, 2)
		defer screen.Close()
		screen.SetSink(sink.send)
		text := pasted(3*1024*1024 + 123)

		pasting := make(chan struct{})
		go func() {
			screen.Paste(text)
			close(pasting)
		}()
		select {
		case <-pasting:
		case <-time.After(10 * time.Second):
			t.Fatal("the paste waited for the sink: the window would freeze")
		}
		close(release)

		require.Eventually(t, func() bool { return len(sink.text()) == len(text) }, 30*time.Second, time.Millisecond)
		assert.Equal(t, text, sink.text())
		for _, size := range sink.callSizes() {
			assert.LessOrEqual(t, size, inputBatchLimit+inputReadSize)
		}
		assert.Less(t, len(sink.callSizes()), len(text)/inputReadSize, "input already waiting is sent together")
	})
	t.Run("Fail: refused input and the input waiting behind it are counted, never lost silently", func(t *testing.T) {
		release := make(chan struct{})
		refusal := errors.New("agent is not running")
		sink := &recordingSink{fail: func(call int) error {
			if call == 1 {
				<-release
				return refusal
			}
			return nil
		}}
		screen := NewTerminalScreenDomain(20, 2)
		defer screen.Close()
		screen.SetSink(sink.send)
		text := pasted(10_000)

		screen.Paste(text)
		close(release)
		msg := screen.NextInputFailure()()

		failure, isFailure := msg.(InputFailedMsg)
		require.True(t, isFailure, "%#v", msg)
		assert.Same(t, screen, failure.Screen)
		assert.ErrorIs(t, failure.Err, refusal)
		assert.Positive(t, failure.Unsent)
		require.Eventually(t, func() bool { return failure.Unsent+len(sink.text()) == len(text) }, 5*time.Second, time.Millisecond,
			"every byte is either sent or counted as not sent")
		assert.True(t, strings.HasSuffix(text, sink.text()), "what is sent after the failure is the end of the paste, not a piece from its middle")
	})
	t.Run("Success: typing goes on after a failure", func(t *testing.T) {
		sink := &recordingSink{fail: func(call int) error {
			if call == 1 {
				return errors.New("busy")
			}
			return nil
		}}
		screen := NewTerminalScreenDomain(20, 2)
		defer screen.Close()
		screen.SetSink(sink.send)

		screen.SendKey(tea.KeyPressMsg{Code: 'a', Text: "a"})
		failure := screen.NextInputFailure()()
		screen.SendKey(tea.KeyPressMsg{Code: 'b', Text: "b"})

		assert.Equal(t, InputFailedMsg{Screen: screen, Err: errors.New("busy"), Unsent: 1}, failure)
		assert.Eventually(t, func() bool { return sink.text() == "b" }, 5*time.Second, time.Millisecond)
	})
	t.Run("Success: waiting for a failure ends with nothing once the screen is closed", func(t *testing.T) {
		screen := NewTerminalScreenDomain(20, 2)
		wait := screen.NextInputFailure()

		screen.Close()

		assert.Nil(t, wait())
	})
}

func TestTerminalScreenDomain_InputOverflow(t *testing.T) {
	release := make(chan struct{})
	sink := &recordingSink{fail: func(int) error { <-release; return nil }}
	screen := NewTerminalScreenDomain(20, 2)
	defer screen.Close()
	screen.SetSink(sink.send)

	text := pasted(inputPendingLimit + 2*inputBatchLimit)
	screen.Paste(text)
	msg := screen.NextInputFailure()()
	close(release)

	failure, isFailure := msg.(InputFailedMsg)
	require.True(t, isFailure, "%#v", msg)
	assert.ErrorIs(t, failure.Err, errInputOverflow)
	// Paste returns once the last piece has been read, which can be just before that piece is counted: a count that
	// comes after the first failure was taken is reported as a further failure, so every report is added up.
	reported := make(chan int, 16)
	go func() {
		defer close(reported)
		for {
			later, isLater := screen.NextInputFailure()().(InputFailedMsg)
			if !isLater {
				return
			}
			reported <- later.Unsent
		}
	}()
	unsent := failure.Unsent
	require.Eventually(t, func() bool {
		for drained := false; !drained; {
			select {
			case count, open := <-reported:
				unsent += count
				drained = !open
			default:
				drained = true
			}
		}
		return unsent+len(sink.text()) == len(text)
	}, 30*time.Second, time.Millisecond, "every byte is either sent or counted")
	assert.True(t, strings.HasPrefix(text, sink.text()), "what is sent is the paste's beginning without a gap")
}

func TestInputFailedMsg_Text(t *testing.T) {
	tests := []struct {
		name     string
		unsent   int
		expected string
	}{
		{name: "Success: bytes are counted", unsent: 4096, expected: "auth-worker did not get 4096 bytes of input: cannot reach the cajex daemon"},
		{name: "Success: one byte is one byte", unsent: 1, expected: "auth-worker did not get 1 byte of input: cannot reach the cajex daemon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			failure := InputFailedMsg{Err: errors.New("cannot reach the cajex daemon"), Unsent: tt.unsent}

			assert.Equal(t, tt.expected, failure.Text("auth-worker"))
		})
	}
}
