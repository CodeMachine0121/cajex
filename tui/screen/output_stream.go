package screen

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
)

// outputBuffer is how many chunks of output may wait for the window before the stream waits for it.
const outputBuffer = 64

// Messages of an output stream; a page tells its own streams from others' (and from streams it replaced) by comparing
// the stream with the one it keeps.
type (
	// OutputMsg is a burst of a terminal's output.
	OutputMsg struct {
		Stream *OutputStream
		Data   []byte
	}
	// OutputEndedMsg says the terminal's output stream ended: the program exited, the Daemon went away, or it was closed.
	OutputEndedMsg struct {
		Stream *OutputStream
	}
)

// OutputStream follows one terminal's output (an agent's or a shell's) into its screen. The output is read off the
// update loop and handed to it in bursts, so a chatty program never floods the window with messages.
type OutputStream struct {
	id      string
	screen  *TerminalScreenDomain
	cancel  context.CancelFunc
	channel chan []byte
	ended   bool
}

// NewOutputStream starts following a terminal into the screen. follow streams the output, calling onOutput for every
// chunk, until it ends or its context is cancelled. The command waits for the first burst.
func NewOutputStream(id string, screen *TerminalScreenDomain, follow func(ctx context.Context, onOutput func([]byte)) error) (*OutputStream, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	stream := &OutputStream{id: id, screen: screen, cancel: cancel, channel: make(chan []byte, outputBuffer)}
	return stream, func() tea.Msg {
		go stream.pump(ctx, follow)
		return stream.next()
	}
}

// ID is the terminal the stream follows.
func (s *OutputStream) ID() string { return s.id }

// Screen is the screen the output goes to.
func (s *OutputStream) Screen() *TerminalScreenDomain { return s.screen }

// Ended is true once the stream ended; the screen keeps the last output.
func (s *OutputStream) Ended() bool { return s.ended }

// Show writes a burst to the screen and waits for the next one.
func (s *OutputStream) Show(msg OutputMsg) tea.Cmd {
	s.screen.Write(msg.Data)
	return s.next
}

// End records that the stream ended.
func (s *OutputStream) End() { s.ended = true }

// Close stops following and releases the screen.
func (s *OutputStream) Close() {
	s.cancel()
	s.screen.Close()
}

// pump copies the output into the channel until the stream ends or is cancelled, then closes the channel.
func (s *OutputStream) pump(ctx context.Context, follow func(ctx context.Context, onOutput func([]byte)) error) {
	defer close(s.channel)
	_ = follow(ctx, func(data []byte) {
		select {
		case s.channel <- slices.Clone(data):
		case <-ctx.Done():
		}
	})
}

// next blocks for the next chunk, then takes everything already queued so a burst is one message. Output queued before
// the end of the stream comes before the end.
func (s *OutputStream) next() tea.Msg {
	data, open := <-s.channel
	if !open {
		return OutputEndedMsg{Stream: s}
	}
	for {
		select {
		case more, stillOpen := <-s.channel:
			if !stillOpen {
				return OutputMsg{Stream: s, Data: data}
			}
			data = append(data, more...)
		default:
			return OutputMsg{Stream: s, Data: data}
		}
	}
}
