package tui

import (
	"bytes"
	"io"
	"os"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

// CursorVisibilityOutput is the window's output to the Developer's terminal, keeping the cursor hidden (DECTCEM off)
// while the window says so: the window still moves the cursor to the cell where an input method composes (every cursor
// move goes out untouched), but a program that draws a cursor of its own (Junie) must not get a second one on top.
//
// Bubble Tea shows the cursor whenever a view places one, and only says so when that changes; this output strips the
// show while the cursor has to stay hidden, hides it when it was showing, and shows it again once the cursor may be
// seen and Bubble Tea, believing it already shown, would not. Leaving the alternate screen always gives the
// Developer's shell its cursor back.
type CursorVisibilityOutput struct {
	output io.Writer
	cursor ICursorVisibility

	mu sync.Mutex
	// suppressed is true while this output keeps the cursor hidden that Bubble Tea believes shown.
	suppressed bool
}

// NewCursorVisibilityOutput wraps output; cursor says, at each write, whether the cursor has to stay hidden.
func NewCursorVisibilityOutput(output io.Writer, cursor ICursorVisibility) *CursorVisibilityOutput {
	return &CursorVisibilityOutput{output: output, cursor: cursor}
}

var (
	showCursor           = []byte(ansi.SetModeTextCursorEnable)
	hideCursor           = []byte(ansi.ResetModeTextCursorEnable)
	endSynchronized      = []byte(ansi.ResetModeSynchronizedOutput)
	leaveAlternateScreen = []byte(ansi.ResetModeAltScreenSaveCursor)
)

// Write writes one flush of the program, changed as the cursor's visibility needs, and reports all of data written.
func (o *CursorVisibilityOutput) Write(data []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	written := data
	switch {
	case bytes.Contains(data, leaveAlternateScreen):
		// The program leaves the window: whatever it hid, the shell gets its cursor back.
		if o.suppressed && bytes.LastIndex(data, showCursor) < bytes.LastIndex(data, leaveAlternateScreen) {
			written = append(bytes.Clone(data), showCursor...)
		}
		o.suppressed = false
	case o.cursor.CursorHidden():
		written = bytes.ReplaceAll(data, showCursor, nil)
		if !o.suppressed && !bytes.Contains(written, hideCursor) {
			written = beforeSynchronizedEnd(written, hideCursor)
		}
		o.suppressed = true
	case o.suppressed:
		// Bubble Tea hid the cursor itself (no view cursor) or shows it again; otherwise it believes the cursor still
		// shown and says nothing, so it is shown here.
		if !bytes.Contains(data, hideCursor) && !bytes.Contains(data, showCursor) {
			written = beforeSynchronizedEnd(data, showCursor)
		}
		o.suppressed = false
	}
	if _, err := o.output.Write(written); err != nil {
		return 0, err
	}
	return len(data), nil
}

// beforeSynchronizedEnd puts sequence inside the frame's synchronized update, so it lands with the frame, or at the
// end when the frame has none.
func beforeSynchronizedEnd(data, sequence []byte) []byte {
	end := bytes.LastIndex(data, endSynchronized)
	if end < 0 {
		end = len(data)
	}
	changed := make([]byte, 0, len(data)+len(sequence))
	changed = append(changed, data[:end]...)
	changed = append(changed, sequence...)
	return append(changed, data[end:]...)
}

// TerminalCursorVisibilityOutput is a CursorVisibilityOutput on the Developer's terminal file: it stays a terminal
// file (Fd, Read, Close) so Bubble Tea still finds a terminal, sizes the window and detects its colours.
type TerminalCursorVisibilityOutput struct {
	*os.File
	output *CursorVisibilityOutput
}

// NewTerminalCursorVisibilityOutput wraps the terminal file the window draws on.
func NewTerminalCursorVisibilityOutput(file *os.File, cursor ICursorVisibility) *TerminalCursorVisibilityOutput {
	return &TerminalCursorVisibilityOutput{File: file, output: NewCursorVisibilityOutput(file, cursor)}
}

// Write writes through the CursorVisibilityOutput.
func (o *TerminalCursorVisibilityOutput) Write(data []byte) (int, error) { return o.output.Write(data) }
