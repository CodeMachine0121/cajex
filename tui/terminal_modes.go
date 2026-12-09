package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
	button := ansi.EncodeMouseButton(ansi.MouseButton(wheel.Button), false,
		wheel.Mod.Contains(tea.ModShift), wheel.Mod.Contains(tea.ModAlt), wheel.Mod.Contains(tea.ModCtrl))
	column, row := max(wheel.X, 0), max(wheel.Y, 0)
	if t.set[ansi.ModeMouseExtSgr] {
		return []byte(ansi.MouseSgr(button, column, row, false))
	}
	return []byte(ansi.MouseX10(button, column, row))
}

// CursorKeysInput is count presses of the up (or down) cursor key, in the form the program's cursor key mode expects:
// what a terminal sends for the wheel on the alternate screen of a program that asked for no mouse reports.
func (t *TerminalModesDomain) CursorKeysInput(up bool, count int) []byte {
	final := "B"
	if up {
		final = "A"
	}
	introducer := "\x1b["
	if t.set[ansi.ModeCursorKeys] {
		introducer = "\x1bO"
	}
	return []byte(strings.Repeat(introducer+final, max(count, 0)))
}
