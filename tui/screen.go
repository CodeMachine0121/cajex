package tui

import (
	"slices"
	"strings"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt" //nolint:staticcheck // the design pins x/vt, the same emulator the acceptance tests read the screen with
)

// replyBuffer is how many encoded keys may wait for the agent before further ones are dropped.
const replyBuffer = 256

// AgentScreenDomain is one agent's terminal screen as the window keeps it: the agent's output goes through an
// emulator, and the keys the Developer types come back out of it encoded the way the agent's terminal expects them.
type AgentScreenDomain struct {
	agentID        string
	emulator       *vt.Emulator
	controlStrings ControlStringDomain
	sink           atomic.Pointer[func([]byte)]
}

// NewAgentScreenDomain creates the emulator and the goroutines that carry what the emulator says back (answers to the
// agent's terminal queries, and typed keys). sink gets those bytes in order; with a nil sink they are discarded, so
// that a terminal attached elsewhere answers the agent's queries instead.
func NewAgentScreenDomain(agentID string, width, height int, sink func([]byte)) *AgentScreenDomain {
	screen := &AgentScreenDomain{agentID: agentID, emulator: vt.NewEmulator(max(width, 1), max(height, 1))}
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
// made safe for the emulator's parser, which would otherwise print part of a title on the screen.
func (s *AgentScreenDomain) Write(data []byte) {
	_, _ = s.emulator.Write(s.controlStrings.Clean(data))
}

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
	return CursorPositionVo{Column: position.X, Row: position.Y}, inside && !s.emulator.CursorHidden()
}

// lockModifiers are the modifiers a key carries from the keyboard's lock state, not from what the Developer pressed.
const lockModifiers = tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock

// SendKey encodes a typed key for the agent's current terminal modes (application cursor keys, …). The lock modifiers
// are dropped, since the emulator has no encoding for them and would send nothing for a key that carries one.
// Shift+Enter goes out as Alt+Enter (ESC CR), the newline an agent's prompt takes: the emulator has no encoding of its
// own for Shift+Enter and would send a plain CR, which submits the prompt.
func (s *AgentScreenDomain) SendKey(key tea.KeyPressMsg) {
	key.Mod &^= lockModifiers
	if key.Code == tea.KeyEnter && key.Mod == tea.ModShift {
		key.Mod = key.Mod&^tea.ModShift | tea.ModAlt
	}
	s.emulator.SendKey(vt.KeyPressEvent(key))
}

// Paste sends pasted text, bracketed when the agent asked for that.
func (s *AgentScreenDomain) Paste(text string) {
	s.emulator.Paste(text)
}

// Lines is the screen as exactly height rows of width cells. Live screens keep the styles the emulator produced from its
// cells, never the agent's raw bytes; dimmed screens (a finished agent) are plain text in the muted colour.
func (s *AgentScreenDomain) Lines(dimmed bool) []string {
	width, height := s.Size()
	source := s.emulator.Render()
	if dimmed {
		source = s.emulator.String()
	}
	rows := strings.Split(source, "\n")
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
