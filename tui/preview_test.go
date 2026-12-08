package tui

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPreviewDomain(t *testing.T) {
	t.Run("Written output shows up as plain lines", func(t *testing.T) {
		preview := NewPreviewDomain("a1", 20, 5)
		defer preview.Close()

		preview.Write([]byte("tick 1\r\n\x1b[31mred\x1b[0m"))

		assert.Equal(t, "a1", preview.AgentID())
		assert.Equal(t, "tick 1", preview.Lines()[0])
		assert.Equal(t, "red", preview.Lines()[1])
	})

	t.Run("A terminal query does not block the writer", func(t *testing.T) {
		preview := NewPreviewDomain("a1", 20, 5)
		defer preview.Close()
		done := make(chan struct{})

		go func() {
			for range 50 {
				preview.Write([]byte("\x1b[c\x1b[6n"))
			}
			preview.Write([]byte("after"))
			close(done)
		}()

		select {
		case <-done:
			assert.Equal(t, "after", preview.Lines()[0])
		case <-time.After(3 * time.Second):
			t.Fatal("writing a device attribute query blocked")
		}
	})

	t.Run("Resizing keeps the output readable", func(t *testing.T) {
		preview := NewPreviewDomain("a1", 20, 5)
		defer preview.Close()
		preview.Write([]byte("hello"))

		preview.Resize(40, 10)

		assert.Equal(t, "hello", preview.Lines()[0])
	})

	t.Run("A zero size is clamped instead of panicking", func(t *testing.T) {
		preview := NewPreviewDomain("a1", 0, 0)
		defer preview.Close()

		preview.Resize(0, 0)

		assert.NotPanics(t, func() { preview.Write([]byte("x")) })
	})
}
