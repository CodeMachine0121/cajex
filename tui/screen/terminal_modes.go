package screen

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// mouseReportingModes are the modes in which a program asks its terminal to report mouse buttons, the wheel among them.
var mouseReportingModes = []ansi.Mode{
	ansi.ModeMouseX10, ansi.ModeMouseNormal, ansi.ModeMouseHighlight, ansi.ModeMouseButtonEvent, ansi.ModeMouseAnyEvent,
}

// TerminalModesDomain is the set of terminal modes the program inside a screen has switched on, as far as the mouse
// wheel cares: whether the program wants mouse reports and in which encoding, and how it wants its cursor keys.
type TerminalModesDomain struct {
	set map[ansi.Mode]bool
}

// Enable records that the program switched a mode on.
func (t *TerminalModesDomain) Enable(mode ansi.Mode) {
	if t.set == nil {
		t.set = map[ansi.Mode]bool{}
	}
	t.set[mode] = true
}

// Disable records that the program switched a mode off.
func (t *TerminalModesDomain) Disable(mode ansi.Mode) {
	delete(t.set, mode)
}

// ReportsMouse is true while the program asked for mouse reports in any of the tracking modes.
func (t *TerminalModesDomain) ReportsMouse() bool {
	for _, mode := range mouseReportingModes {
		if t.set[mode] {
			return true
		}
	}
	return false
}

// WheelInput is the mouse report of a wheel turn at a cell of the screen, in the encoding the program asked for (SGR,
// else the classic X10 bytes); empty when the program asked for no mouse reports.
func (t *TerminalModesDomain) WheelInput(wheel tea.MouseWheelMsg) []byte {
	if !t.ReportsMouse() {
		return nil
	}
	return t.encode(wheel)
}

// MouseInput is the mouse report of a button pressed, dragged or released at a cell of the screen, in the encoding the
// program asked for; empty when the program asked for no reports of that kind: X10 tracking reports presses only, and
// a drag is reported only to a program that asked for button-event or any-event tracking.
func (t *TerminalModesDomain) MouseInput(event tea.MouseMsg) []byte {
	if !t.ReportsMouse() {
		return nil
	}
	switch event.(type) {
	case tea.MouseMotionMsg:
		if !t.set[ansi.ModeMouseButtonEvent] && !t.set[ansi.ModeMouseAnyEvent] {
			return nil
		}
	case tea.MouseReleaseMsg:
		if !t.set[ansi.ModeMouseNormal] && !t.set[ansi.ModeMouseHighlight] && !t.set[ansi.ModeMouseButtonEvent] && !t.set[ansi.ModeMouseAnyEvent] {
			return nil
		}
	}
	return t.encode(event)
}

// encode is one mouse report: SGR when the program asked for it, else the classic X10 bytes, where a release names no
// button.
func (t *TerminalModesDomain) encode(event tea.MouseMsg) []byte {
	mouse := event.Mouse()
	_, motion := event.(tea.MouseMotionMsg)
	_, release := event.(tea.MouseReleaseMsg)
	button := mouse.Button
	sgr := t.set[ansi.ModeMouseExtSgr]
	if release && !sgr {
		button = ansi.MouseRelease
	}
	code := ansi.EncodeMouseButton(button, motion, mouse.Mod.Contains(tea.ModShift), mouse.Mod.Contains(tea.ModAlt), mouse.Mod.Contains(tea.ModCtrl))
	column, row := max(mouse.X, 0), max(mouse.Y, 0)
	if sgr {
		return []byte(ansi.MouseSgr(code, column, row, release))
	}
	return []byte(ansi.MouseX10(code, column, row))
}

// CursorKeysInput is count presses of the cursor key up, or down for any other direction, in the form the program's
// cursor key mode expects: what a terminal sends for the wheel on the alternate screen of a program that asked for no
// mouse reports.
func (t *TerminalModesDomain) CursorKeysInput(direction canvas.DirectionVo, count int) []byte {
	final := "B"
	if direction == canvas.DirectionUp {
		final = "A"
	}
	introducer := "\x1b["
	if t.set[ansi.ModeCursorKeys] {
		introducer = "\x1bO"
	}
	return []byte(strings.Repeat(introducer+final, max(count, 0)))
}
