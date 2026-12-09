package screen

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// streamOf starts a stream whose source sends the chunks, then waits until released before it ends.
func streamOf(t *testing.T, chunks []string, release <-chan struct{}) (*OutputStream, func() any) {
	t.Helper()
	terminal := NewTerminalScreenDomain(20, 3)
	stream, first := NewOutputStream("sh-1", terminal, func(_ context.Context, onOutput func([]byte)) error {
		for _, chunk := range chunks {
			onOutput([]byte(chunk))
		}
		<-release
		return nil
	})
	t.Cleanup(stream.Close)
	return stream, func() any { return first() }
}

func TestOutputStream(t *testing.T) {
	t.Run("Success: output already queued arrives as one burst and is shown on the screen", func(t *testing.T) {
		stream, _ := NewOutputStream("sh-1", NewTerminalScreenDomain(20, 3), nil)
		t.Cleanup(stream.Close)
		stream.channel <- []byte("a")
		stream.channel <- []byte("b")

		msg := stream.next()

		require.Equal(t, OutputMsg{Stream: stream, Data: []byte("ab")}, msg)
		stream.Show(msg.(OutputMsg))
		assert.Contains(t, stream.Screen().PlainLine(0), "ab")
	})
	t.Run("Success: output sent before the end comes before the end", func(t *testing.T) {
		release := make(chan struct{})
		close(release)
		stream, first := streamOf(t, []string{"last words"}, release)

		burst := first()
		ended := stream.next()

		assert.Equal(t, OutputMsg{Stream: stream, Data: []byte("last words")}, burst)
		assert.Equal(t, OutputEndedMsg{Stream: stream}, ended)
		assert.False(t, stream.Ended(), "a page decides when it hears the end")
		stream.End()
		assert.True(t, stream.Ended())
		assert.Equal(t, "sh-1", stream.ID())
	})
	t.Run("Success: closing lets go of a source that is still sending", func(t *testing.T) {
		finished := make(chan struct{})
		terminal := NewTerminalScreenDomain(20, 3)
		stream, first := NewOutputStream("sh-1", terminal, func(ctx context.Context, onOutput func([]byte)) error {
			defer close(finished)
			for range 500 {
				onOutput([]byte("x"))
			}
			return ctx.Err()
		})
		go first()

		stream.Close()

		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Fatal("the source is still stuck after the stream let go of it")
		}
	})
}
