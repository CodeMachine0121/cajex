package tui

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt" //nolint:staticcheck // the design pins x/vt, the same emulator the acceptance tests read the screen with
)

// replyBuffer is how many encoded keys may wait for the agent before further ones are dropped.
const replyBuffer = 256

// wheelScrollLines is how many lines one turn of the mouse wheel scrolls, as most terminals do.
const wheelScrollLines = 3

// AgentScreenDomain is one agent's terminal screen as the window keeps it: the agent's output goes through an
// emulator, and the keys the Developer types come back out of it encoded the way the agent's terminal expects them.
type AgentScreenDomain struct {
	agentID        string
	emulator       *vt.Emulator
	controlStrings ControlStringDomain
	modes          TerminalModesDomain
	// scrolledBack is how many lines of scrollback the screen shows above the live screen; 0 follows the live output.
	scrolledBack int
	sink         atomic.Pointer[func([]byte)]
}

// NewAgentScreenDomain creates the emulator and the goroutines that carry what the emulator says back (answers to the
// agent's terminal queries, and typed keys). sink gets those bytes in order; with a nil sink they are discarded, so
// that a terminal attached elsewhere answers the agent's queries instead.
func NewAgentScreenDomain(agentID string, width, height int, sink func([]byte)) *AgentScreenDomain {
	screen := &AgentScreenDomain{agentID: agentID, emulator: vt.NewEmulator(max(width, 1), max(height, 1))}
	screen.emulator.SetCallbacks(vt.Callbacks{EnableMode: screen.modes.Enable, DisableMode: screen.modes.Disable})
	screen.SetSink(sink)
	replies := make(chan []byte, replyBuffer)
	go func() {
		defer close(replies)
		buffer := make([]byte, 4096)
		for {
			count, err := screen.emulator.Read(buffer)
			if count > 0 {
				select {
				case replies <- slices.Clone(buffer[:count]):
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		for reply := range replies {
			if send := screen.sink.Load(); send != nil {
				(*send)(reply)
			}
		}
	}()
	return screen
}

// AgentID is the agent this screen shows.
func (s *AgentScreenDomain) AgentID() string { return s.agentID }

// SetSink changes where the emulator's replies go; nil discards them.
func (s *AgentScreenDomain) SetSink(sink func([]byte)) {
	if sink == nil {
		s.sink.Store(nil)
		return
	}
	s.sink.Store(&sink)
}

// Write feeds the agent's output to the emulator, with the non-ASCII text of its control strings (window titles, …)
// made safe for the emulator's parser, which would otherwise print part of a title on the screen. New output does not
// bring a scrolled-back screen to the bottom: the view stays on the lines the Developer reads while the output that
// pushes more lines into the scrollback moves them further up, as a terminal does.
func (s *AgentScreenDomain) Write(data []byte) {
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
func (s *AgentScreenDomain) Wheel(wheel tea.MouseWheelMsg) []byte {
	up, vertical := wheel.Button == tea.MouseWheelUp, wheel.Button == tea.MouseWheelUp || wheel.Button == tea.MouseWheelDown
	switch {
	case s.modes.ReportsMouse():
		return s.modes.WheelInput(wheel)
	case !vertical:
		return nil
	case s.emulator.IsAltScreen():
		return s.modes.CursorKeysInput(up, wheelScrollLines)
	case up:
		s.scrolledBack = min(s.scrolledBack+wheelScrollLines, s.emulator.ScrollbackLen())
	default:
		s.scrolledBack = max(s.scrolledBack-wheelScrollLines, 0)
	}
	return nil
}

// ScrolledBack is how many lines above the live output the screen shows; 0 when it follows the live output.
func (s *AgentScreenDomain) ScrolledBack() int { return s.scrolledBack }

// ScrolledBackNote tells that the screen shows earlier output and how to get back to the live output; empty while it
// follows the live output.
func (s *AgentScreenDomain) ScrolledBackNote() string {
	switch s.scrolledBack {
	case 0:
		return ""
	case 1:
		return "↑ 1 line back · scroll down or type to return"
	}
	return fmt.Sprintf("↑ %d lines back · scroll down or type to return", s.scrolledBack)
}

// ScrollToBottom makes the screen follow the live output again.
func (s *AgentScreenDomain) ScrollToBottom() { s.scrolledBack = 0 }

// Resize gives the emulator a new size, never smaller than one cell.
func (s *AgentScreenDomain) Resize(width, height int) {
	s.emulator.Resize(max(width, 1), max(height, 1))
}

// Size is the emulator's size.
func (s *AgentScreenDomain) Size() (int, int) { return s.emulator.Width(), s.emulator.Height() }

// Cursor is where the agent left its text cursor on its screen, and whether the agent shows it there. The window puts
// its own cursor on that cell while the Developer types, so an input method draws its composition where the agent
// expects the text.
func (s *AgentScreenDomain) Cursor() (CursorPositionVo, bool) {
	position := s.emulator.CursorPosition()
	width, height := s.Size()
	inside := position.X >= 0 && position.X < width && position.Y >= 0 && position.Y < height
	return CursorPositionVo{Column: position.X, Row: position.Y}, inside && !s.emulator.CursorHidden() && s.scrolledBack == 0
}

// lockModifiers are the modifiers a key carries from the keyboard's lock state, not from what the Developer pressed.
const lockModifiers = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// SendKey encodes a typed key for the agent's current terminal modes (application cursor keys, …). The lock modifiers
// are dropped, since the emulator has no encoding for them and would send nothing for a key that carries one.
// Shift+Enter goes out as Alt+Enter (ESC CR), the newline an agent's prompt takes: the emulator has no encoding of its
// own for Shift+Enter and would send a plain CR, which submits the prompt. A typed key brings a scrolled-back screen
// back to the live output.
func (s *AgentScreenDomain) SendKey(key tea.KeyPressMsg) {
	s.scrolledBack = 0
	key.Mod &^= lockModifiers
	if key.Code == tea.KeyEnter && key.Mod == tea.ModShift {
		key.Mod = key.Mod&^tea.ModShift | tea.ModAlt
	}
	s.emulator.SendKey(vt.KeyPressEvent(key))
}

// Paste sends pasted text, bracketed when the agent asked for that, and brings the screen back to the live output.
func (s *AgentScreenDomain) Paste(text string) {
	s.scrolledBack = 0
	s.emulator.Paste(text)
}

// Lines is the screen as exactly height rows of width cells: the live screen, or, while scrolled back, the lines of the
// scrollback above it. Live screens keep the styles the emulator produced from its cells, never the agent's raw bytes;
// dimmed screens (a finished agent) are plain text in the muted colour.
func (s *AgentScreenDomain) Lines(dimmed bool) []string {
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
			row = styleMuted.Render(strings.TrimRight(row, " "))
		}
		lines[index] = row + strings.Repeat(" ", max(width-ansi.StringWidth(row), 0))
	}
	return lines
}

// Close releases the emulator and stops the goroutines.
func (s *AgentScreenDomain) Close() {
	_ = s.emulator.Close()
}
