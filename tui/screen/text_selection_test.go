package screen

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
)

// screenShowing is a 20×3 screen that the output was written to.
func screenShowing(t *testing.T, output string) *TerminalScreenDomain {
	t.Helper()
	screen := NewTerminalScreenDomain(20, 3)
	t.Cleanup(screen.Close)
	screen.Write([]byte(output))
	return screen
}

// wholeScreen is the area of a 20×3 screen drawn at the page's top left corner.
var wholeScreen = canvas.RectVo{Width: 20, Height: 3}

func TestTextSelectionDomain_Copied(t *testing.T) {
	tests := []struct {
		name         string
		output       string
		press        canvas.CursorPositionVo
		act          func(selection *TextSelectionDomain)
		expectCopied string
	}{
		{
			name: "A drag along one line selects the cells from the press to the pointer", output: "hello world",
			press: canvas.CursorPositionVo{Column: 0, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(4, 0) },
			expectCopied: "hello",
		},
		{
			name: "Across lines: the rest of the first line, the lines between, the last line up to the pointer", output: "alpha one\r\nbeta two\r\ngamma three",
			press: canvas.CursorPositionVo{Column: 6, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(4, 2) },
			expectCopied: "one\nbeta two\ngamma",
		},
		{
			name: "A drag upward selects the same text as the drag downward", output: "alpha one\r\nbeta two\r\ngamma three",
			press: canvas.CursorPositionVo{Column: 4, Row: 2}, act: func(s *TextSelectionDomain) { s.Drag(6, 0) },
			expectCopied: "one\nbeta two\ngamma",
		},
		{
			name: "A wide character counts when the press is on its right half", output: "日本語abc",
			press: canvas.CursorPositionVo{Column: 1, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(2, 0) },
			expectCopied: "日本",
		},
		{
			name: "Wide and narrow characters mix by cell", output: "日本語abc",
			press: canvas.CursorPositionVo{Column: 3, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(6, 0) },
			expectCopied: "本語a",
		},
		{
			name: "The spaces that end a line are not copied", output: "a   \r\nb",
			press: canvas.CursorPositionVo{Column: 0, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(0, 1) },
			expectCopied: "a\nb",
		},
		{
			name: "Spaces up to the pointer inside a line are trimmed too", output: "x    y",
			press: canvas.CursorPositionVo{Column: 0, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(3, 0) },
			expectCopied: "x",
		},
		{
			name: "A click without a drag selects nothing", output: "hello world",
			press: canvas.CursorPositionVo{Column: 2, Row: 0}, act: func(s *TextSelectionDomain) {},
			expectCopied: "",
		},
		{
			name: "A drag that comes back to the pressed cell selects nothing", output: "hello world",
			press: canvas.CursorPositionVo{Column: 2, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(6, 0); s.Drag(2, 0) },
			expectCopied: "",
		},
		{
			name: "A drag past the right edge selects to the end of the line", output: "hello world",
			press: canvas.CursorPositionVo{Column: 6, Row: 0}, act: func(s *TextSelectionDomain) { s.Drag(40, 0) },
			expectCopied: "world",
		},
		{
			name: "The wheel during a drag scrolls the view and the selection grows with the content", output: numberedOutput(10),
			press: canvas.CursorPositionVo{Column: 0, Row: 2}, act: func(s *TextSelectionDomain) { s.Drag(5, 0); s.Scroll(-WheelScrollLines) },
			expectCopied: "5\nline 6\nline 7\nline 8\nline 9\nl",
		},
		{
			name: "Past the top edge the view scrolls one line per tick and the selection grows", output: numberedOutput(10),
			press: canvas.CursorPositionVo{Column: 0, Row: 2}, act: func(s *TextSelectionDomain) { s.Drag(3, -1); s.AutoScroll(); s.AutoScroll() },
			expectCopied: "e 6\nline 7\nline 8\nline 9\nl",
		},
		{
			name: "Past the bottom edge the view scrolls toward the live output", output: numberedOutput(10),
			press: canvas.CursorPositionVo{Column: 0, Row: 0}, act: func(s *TextSelectionDomain) {
				s.Scroll(-6)
				s.Drag(3, 5)
				s.AutoScroll()
			},
			// Pressed on line 8, scrolled back to line 2 at the top, dragged below the bottom at column 3: line 5
			// scrolls in onto the bottom row, under the pointer.
			expectCopied: "e 5\nline 6\nline 7\nl",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := screenShowing(t, tt.output)
			selection := NewTextSelectionDomain(screen, wholeScreen, tt.press.Column, tt.press.Row)

			tt.act(selection)

			assert.Equal(t, tt.expectCopied, selection.Text())
			assert.Equal(t, tt.expectCopied != "", selection.HasSelection())
		})
	}
}

func TestTextSelectionDomain_StaysOnItsText(t *testing.T) {
	t.Run("Success: new output scrolls the view, the anchor stays on the line it was pressed on", func(t *testing.T) {
		screen := screenShowing(t, numberedOutput(10))
		selection := NewTextSelectionDomain(screen, wholeScreen, 0, 1) // "line 9"

		screen.Write([]byte("\r\nline 11"))
		selection.Drag(5, 0) // "line 9" is now the top row

		assert.Equal(t, "line 9", selection.Text())
	})
	t.Run("Success: the selection is in the pane's own cells, wherever the pane is drawn", func(t *testing.T) {
		screen := screenShowing(t, "hello world")
		selection := NewTextSelectionDomain(screen, canvas.RectVo{X: 10, Y: 5, Width: 20, Height: 3}, 16, 5)

		selection.Drag(20, 5)

		assert.Equal(t, "world", selection.Text())
	})
	t.Run("Edge: the pointer back inside the pane stops the edge scrolling", func(t *testing.T) {
		screen := screenShowing(t, numberedOutput(10))
		selection := NewTextSelectionDomain(screen, wholeScreen, 0, 2)

		require.True(t, selection.Drag(0, -1))
		require.True(t, selection.AutoScroll())
		assert.False(t, selection.Drag(0, 1))
		assert.False(t, selection.AutoScroll())
		assert.Equal(t, 1, screen.LinesBack())
	})
	t.Run("Edge: the edge scrolling stops at the oldest line kept", func(t *testing.T) {
		screen := screenShowing(t, numberedOutput(4))
		selection := NewTextSelectionDomain(screen, wholeScreen, 0, 2)

		selection.Drag(0, -3)
		for range 5 {
			selection.AutoScroll()
		}

		assert.Equal(t, 1, screen.LinesBack())
		assert.Equal(t, "line 1\nline 2\nline 3\nl", selection.Text())
	})
}

func TestTextSelectionDomain_Highlight(t *testing.T) {
	t.Run("Success: the selected cells of the rows on screen are drawn reversed", func(t *testing.T) {
		screen := screenShowing(t, "alpha one\r\nbeta two\r\ngamma three")
		selection := NewTextSelectionDomain(screen, wholeScreen, 6, 0)
		selection.Drag(4, 1)

		rows := selection.Highlight(screen.Lines(false))

		assert.Contains(t, rows[0], canvas.StyleSelection.Render("one"+strings.Repeat(" ", 11)))
		assert.Contains(t, rows[1], canvas.StyleSelection.Render("beta "))
		assert.Equal(t, screen.Lines(false)[2], rows[2])
		for index, row := range rows {
			assert.Equal(t, ansi.Strip(screen.Lines(false)[index]), ansi.Strip(row), "the text itself does not change")
		}
	})
	t.Run("Success: the highlight follows the content when the view scrolls", func(t *testing.T) {
		screen := screenShowing(t, numberedOutput(10))
		selection := NewTextSelectionDomain(screen, wholeScreen, 0, 0) // "line 8"
		selection.Drag(3, 0)

		screen.ScrollView(-1)
		rows := selection.Highlight(screen.Lines(false))

		assert.NotContains(t, rows[0], canvas.StyleSelection.Render("line"), "line 7 is on the top row now")
		assert.Contains(t, rows[1], canvas.StyleSelection.Render("line"))
	})
	t.Run("Edge: a click without a drag highlights nothing", func(t *testing.T) {
		screen := screenShowing(t, "hello")
		selection := NewTextSelectionDomain(screen, wholeScreen, 1, 0)

		assert.Equal(t, screen.Lines(false), selection.Highlight(screen.Lines(false)))
	})
}

func TestCellRangeVo_Paint(t *testing.T) {
	tests := []struct {
		name         string
		line         string
		cells        CellRangeVo
		expectMarked string
	}{
		{name: "The cells of the range are reversed", line: "hello world", cells: CellRangeVo{From: 6, To: 11}, expectMarked: "world"},
		{name: "A range that ends past the line stops at its end", line: "hello", cells: CellRangeVo{From: 3, To: 99}, expectMarked: "lo"},
		{name: "A range that cuts a wide character takes the whole character", line: "日本語", cells: CellRangeVo{From: 1, To: 3}, expectMarked: "日本"},
		{name: "Styled text is marked as plain text", line: canvas.StyleRose.Render("red") + " plain", cells: CellRangeVo{From: 0, To: 3}, expectMarked: "red"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			painted := tt.cells.Paint(tt.line)

			assert.Contains(t, painted, canvas.StyleSelection.Render(tt.expectMarked))
			assert.Equal(t, ansi.Strip(tt.line), ansi.Strip(painted))
		})
	}
	t.Run("Edge: the styles after the range are kept", func(t *testing.T) {
		painted := CellRangeVo{From: 0, To: 2}.Paint("ab" + canvas.StyleRose.Render("cd"))

		assert.Contains(t, painted, canvas.StyleRose.Render("cd"))
	})
}

func TestTextSelectionDomain_CopySaysHowMuch(t *testing.T) {
	tests := []struct {
		name     string
		shown    string
		expected string
	}{
		{name: "Success: one character", shown: "h", expected: "copied 1 character"},
		{name: "Success: several characters", shown: "hello", expected: "copied 5 characters"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selection := NewTextSelectionDomain(screenShowing(t, tt.shown), wholeScreen, 0, 0)

			selection.Drag(10, 0)

			assert.Contains(t, tuitest.MessagesOf(selection.Copy()), page.StatusMsg{Text: tt.expected, Level: page.LevelSuccess})
		})
	}
}
