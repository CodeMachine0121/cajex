package terminal

import (
	"io"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// screenHistoryLines is how many lines that scrolled off a screen are kept.
const screenHistoryLines = 1000

// ScreenProxy implements agent.IScreenProxy with a terminal emulator.
type ScreenProxy struct{}

// NewScreenProxy creates the proxy.
func NewScreenProxy() *ScreenProxy {
	return &ScreenProxy{}
}

// Open implements agent.IScreenProxy.
func (p *ScreenProxy) Open(size agent.TerminalSizeVo) agent.IScreen {
	screen := &Screen{emulator: cvt.NewEmulator(int(size.Columns), int(size.Rows))}
	screen.emulator.SetScrollbackSize(screenHistoryLines)
	setPastes := func(takesPastes bool) func(ansi.Mode) {
		return func(mode ansi.Mode) {
			if mode == ansi.ModeBracketedPaste {
				screen.takesPastes = takesPastes
			}
		}
	}
	screen.emulator.SetCallbacks(cvt.Callbacks{EnableMode: setPastes(true), DisableMode: setPastes(false)})
	// The emulator answers the program's questions to its terminal, and waits until the answer is read. Whoever shows
	// the agent answers them already, so these are thrown away.
	go func() { _, _ = io.Copy(io.Discard, screen.emulator) }()
	return screen
}

// Screen implements agent.IScreen.
type Screen struct {
	emulator       *cvt.Emulator
	controlStrings terminaltext.ControlStringDomain
	takesPastes    bool
}

// Write implements agent.IScreen.
func (s *Screen) Write(output []byte) {
	_, _ = s.emulator.Write(s.controlStrings.Clean(output))
}

// Resize implements agent.IScreen.
func (s *Screen) Resize(size agent.TerminalSizeVo) {
	s.emulator.Resize(int(size.Columns), int(size.Rows))
}

// Shown implements agent.IScreen.
func (s *Screen) Shown() string {
	return s.emulator.String()
}

// Lines implements agent.IScreen. The alternate screen has no history: what scrolled off before it belongs to the
// screen beneath.
func (s *Screen) Lines() []string {
	lines := []string{}
	if !s.emulator.IsAltScreen() {
		for index := range s.emulator.ScrollbackLen() {
			lines = append(lines, s.emulator.Scrollback().Line(index).String())
		}
	}
	for row := range s.emulator.Height() {
		line := make(uv.Line, s.emulator.Width())
		for column := range line {
			if cell := s.emulator.CellAt(column, row); cell != nil {
				line[column] = *cell
			}
		}
		lines = append(lines, line.String())
	}
	for index, line := range lines {
		lines[index] = strings.TrimRight(line, " ")
	}
	return lines
}

// TakesPastes implements agent.IScreen.
func (s *Screen) TakesPastes() bool {
	return s.takesPastes
}

// Close implements agent.IScreen.
func (s *Screen) Close() {
	_ = s.emulator.Close()
}
