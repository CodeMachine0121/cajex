package screen

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// WheelScrollLines is how many lines one turn of the mouse wheel scrolls, as most terminals do.
const WheelScrollLines = 3

// WheelStep is the way a turn of the wheel goes: -1 up, 1 down, 0 for a sideways one.
func WheelStep(wheel tea.MouseWheelMsg) int {
	switch wheel.Button {
	case tea.MouseWheelUp:
		return -1
	case tea.MouseWheelDown:
		return 1
	}
	return 0
}

// TerminalScreenDomain is a terminal screen as the window keeps it, an agent's or a shell's: the program's output goes
// through an emulator, and the keys the Developer types come back out of it encoded the way the program's terminal
// expects them.
type TerminalScreenDomain struct {
	emulator       *cvt.Emulator
	controlStrings terminaltext.ControlStringDomain
	modes          TerminalModesDomain
	// scrolledBack is how many lines of scrollback the screen shows above the live screen; 0 follows the live output.
	scrolledBack int
	input        *inputDelivery
}

// NewTerminalScreenDomain creates the emulator and the goroutines that carry what the emulator says back (answers to
// the program's terminal queries, typed keys, pastes) to the sink. Until a sink is set they are discarded, so that a
// terminal attached elsewhere answers the program's queries instead.
func NewTerminalScreenDomain(width, height int) *TerminalScreenDomain {
	screen := &TerminalScreenDomain{emulator: cvt.NewEmulator(max(width, 1), max(height, 1)), input: newInputDelivery()}
	screen.emulator.SetCallbacks(cvt.Callbacks{EnableMode: screen.modes.Enable, DisableMode: screen.modes.Disable})
	screen.input.start(screen.emulator, screen)
	return screen
}

// SetSink changes where the emulator's input goes: sink sends it to the program and says when it could not; nil
// discards it. The input is sent in order, the input already waiting in one call.
func (s *TerminalScreenDomain) SetSink(sink func([]byte) error) {
	if sink == nil {
		s.input.sink.Store(nil)
		return
	}
	s.input.sink.Store(&sink)
}

// NextInputFailure waits until input did not reach the program and says so with an InputFailedMsg; the page asks again
// after each one. It ends with nothing once the screen is closed.
func (s *TerminalScreenDomain) NextInputFailure() tea.Cmd { return s.input.nextFailure }

// Write feeds the program's output to the emulator, with the non-ASCII text of its control strings (window titles, …)
// made safe for the emulator's parser, which would otherwise print part of a title on the screen. New output does not
// bring a scrolled-back screen to the bottom: the view stays on the lines the Developer reads while the output that
// pushes more lines into the scrollback moves them further up, as a terminal does.
func (s *TerminalScreenDomain) Write(data []byte) {
	before := s.emulator.ScrollbackLen()
	_, _ = s.emulator.Write(s.controlStrings.Clean(data))
	if s.scrolledBack == 0 {
		return
	}
	after := s.emulator.ScrollbackLen()
	s.scrolledBack = min(s.scrolledBack+max(after-before, 0), after)
	if s.emulator.IsAltScreen() {
		s.scrolledBack = 0
	}
}

// Wheel handles a turn of the mouse wheel at a cell of the screen and returns what has to be sent to the program, as a
// terminal does: a program that asked for mouse reports gets the wheel encoded for its mouse mode; a program on the
// alternate screen (a pager, an editor) gets cursor keys; otherwise the screen scrolls through its own scrollback and
// nothing is sent.
func (s *TerminalScreenDomain) Wheel(wheel tea.MouseWheelMsg) []byte {
	step := WheelStep(wheel)
	switch {
	case s.modes.ReportsMouse():
		return s.modes.WheelInput(wheel)
	case step == 0:
		return nil
	case s.emulator.IsAltScreen() && step < 0:
		return s.modes.CursorKeysInput(canvas.DirectionUp, WheelScrollLines)
	case s.emulator.IsAltScreen():
		return s.modes.CursorKeysInput(canvas.DirectionDown, WheelScrollLines)
	}
	s.ScrollView(step * WheelScrollLines)
	return nil
}

// TakesMouse is true while the program on the screen asked for mouse reports: a press and a drag over the screen are
// its own, unless the Developer holds Shift to select text instead.
func (s *TerminalScreenDomain) TakesMouse() bool { return s.modes.ReportsMouse() }

// MouseInput is what has to be sent to the program for a press, a drag or a release of a button at a cell of the
// screen; empty when the program asked for no report of it.
func (s *TerminalScreenDomain) MouseInput(event tea.MouseMsg) []byte {
	return s.modes.MouseInput(event)
}

// historyLen is how many scrollback lines lie above the live screen as the screen shows it: none on the alternate
// screen, which keeps no scrollback.
func (s *TerminalScreenDomain) historyLen() int {
	if s.emulator.IsAltScreen() {
		return 0
	}
	return s.emulator.ScrollbackLen()
}

// ViewTop is the content line on the screen's first row, the scrollback's oldest line being line 0.
func (s *TerminalScreenDomain) ViewTop() int { return max(s.historyLen()-s.scrolledBack, 0) }

// LineCount is the scrollback's lines and the live screen's rows.
func (s *TerminalScreenDomain) LineCount() int {
	_, height := s.Size()
	return s.historyLen() + height
}

// ScrollView moves the view through the scrollback by lines, negative toward older output, never past the oldest line
// kept nor below the live output. The alternate screen does not scroll.
func (s *TerminalScreenDomain) ScrollView(lines int) {
	s.scrolledBack = max(min(s.scrolledBack-lines, s.historyLen()), 0)
}

// PlainLine is a content line without styles: a scrollback line, or a row of the live screen.
func (s *TerminalScreenDomain) PlainLine(index int) string {
	history := s.historyLen()
	if index < 0 || index >= s.LineCount() {
		return ""
	}
	if index < history {
		return s.emulator.Scrollback().Line(index).String()
	}
	width, _ := s.Size()
	row := make(uv.Line, width)
	for column := range row {
		if cell := s.emulator.CellAt(column, index-history); cell != nil {
			row[column] = *cell
		}
	}
	return row.String()
}

// ScrolledBack is how many lines above the live output the screen shows; 0 when it follows the live output.
func (s *TerminalScreenDomain) ScrolledBack() int { return s.scrolledBack }

// ScrolledBackNote tells that the screen shows earlier output and how to get back to the live output; empty while it
// follows the live output.
func (s *TerminalScreenDomain) ScrolledBackNote() string {
	switch s.scrolledBack {
	case 0:
		return ""
	case 1:
		return "↑ 1 line back · scroll down or type to return"
	}
	return fmt.Sprintf("↑ %d lines back · scroll down or type to return", s.scrolledBack)
}

// ScrollToBottom makes the screen follow the live output again.
func (s *TerminalScreenDomain) ScrollToBottom() { s.scrolledBack = 0 }

// Resize gives the emulator a new size, never smaller than one cell.
func (s *TerminalScreenDomain) Resize(width, height int) {
	s.emulator.Resize(max(width, 1), max(height, 1))
}

// Size is the emulator's size.
func (s *TerminalScreenDomain) Size() (int, int) { return s.emulator.Width(), s.emulator.Height() }

// Cursor is where the program left its text cursor on its screen and whether it hid it, and false when there is no cell
// to put a cursor on: the cursor lies outside the screen, or the screen shows earlier output. The window puts its own
// cursor on that cell while the Developer types, so an input method draws its composition where the program expects the
// text; a program that hid its cursor to draw one of its own (Junie) gets the cell but no second visible cursor.
func (s *TerminalScreenDomain) Cursor() (canvas.TextCursorVo, bool) {
	position := s.emulator.CursorPosition()
	width, height := s.Size()
	inside := position.X >= 0 && position.X < width && position.Y >= 0 && position.Y < height
	cursor := canvas.TextCursorVo{Position: canvas.CursorPositionVo{Column: position.X, Row: position.Y}, Hidden: s.emulator.CursorHidden()}
	return cursor, inside && s.scrolledBack == 0
}

// LockModifiers are the modifiers a key carries from the keyboard's lock state, not from what the Developer pressed.
const LockModifiers = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// SendKey encodes a typed key for the program's current terminal modes (application cursor keys, …). The lock modifiers
// are dropped, since the emulator has no encoding for them and would send nothing for a key that carries one.
// Shift+Enter goes out as Alt+Enter (ESC CR), the newline an agent's prompt takes: the emulator has no encoding of its
// own for Shift+Enter and would send a plain CR, which submits the prompt. A typed key brings a scrolled-back screen
// back to the live output.
func (s *TerminalScreenDomain) SendKey(key tea.KeyPressMsg) {
	s.scrolledBack = 0
	key.Mod &^= LockModifiers
	if key.Code == tea.KeyEnter && key.Mod == tea.ModShift {
		key.Mod = key.Mod&^tea.ModShift | tea.ModAlt
	}
	s.emulator.SendKey(cvt.KeyPressEvent(key))
}

// Paste sends pasted text, bracketed when the program asked for that, and brings the screen back to the live output.
func (s *TerminalScreenDomain) Paste(text string) {
	s.scrolledBack = 0
	s.emulator.Paste(text)
}

// Lines is the screen as exactly height rows of width cells: the live screen, or, while scrolled back, the lines of the
// scrollback above it. Live screens keep the styles the emulator produced from its cells, never the program's raw bytes;
// dimmed screens (a finished agent or shell) are plain text in the muted colour.
func (s *TerminalScreenDomain) Lines(dimmed bool) []string {
	width, height := s.Size()
	source := s.emulator.Render()
	if dimmed {
		source = s.emulator.String()
	}
	rows := strings.Split(source, "\n")
	if s.scrolledBack > 0 {
		history := s.emulator.Scrollback()
		earlier := make([]string, 0, height)
		for index := history.Len() - s.scrolledBack; index < history.Len() && len(earlier) < height; index++ {
			if dimmed {
				earlier = append(earlier, history.Line(index).String())
			} else {
				earlier = append(earlier, history.Line(index).Render())
			}
		}
		rows = append(earlier, rows...)
	}
	lines := make([]string, height)
	for index := range lines {
		row := ""
		if index < len(rows) {
			row = ansi.Truncate(rows[index], width, "")
		}
		if dimmed {
			row = canvas.StyleMuted.Render(strings.TrimRight(row, " "))
		}
		lines[index] = row + strings.Repeat(" ", max(width-ansi.StringWidth(row), 0))
	}
	return lines
}

// Close releases the emulator and stops the goroutines.
func (s *TerminalScreenDomain) Close() {
	s.SetSink(nil)
	_ = s.emulator.Close()
	s.input.close()
}
