package terminals

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
)

// TextCursor is the cursor of the shell being typed into, placed where its screen is drawn below the tab row.
func (p *TerminalsPage) TextCursor() (canvas.TextCursorVo, bool) {
	stream := p.streams[p.typingID]
	if stream == nil || p.chooser != nil {
		return canvas.TextCursorVo{}, false
	}
	cursor, active := stream.Screen().Cursor()
	position := canvas.CursorPositionVo{Column: shellAreaLeftMargin + cursor.Position.Column, Row: ShellAreaTopRows + cursor.Position.Row}
	return canvas.TextCursorVo{Position: position, Hidden: cursor.Hidden}, active
}

// currentPane is the current terminal's screen where it is drawn below the tab row; false with no terminal or while the
// chooser covers it.
func (p *TerminalsPage) currentPane() (screen.MousePaneVo, bool) {
	current, found := p.tabs.Current()
	if !found || p.chooser != nil {
		return screen.MousePaneVo{}, false
	}
	stream := p.streams[current.ShellID]
	if stream == nil {
		return screen.MousePaneVo{}, false
	}
	columns, rows := stream.Screen().Size()
	pane := screen.MousePaneVo{
		ID: current.ShellID, Text: stream.Screen(), Screen: stream.Screen(),
		Area: canvas.RectVo{X: shellAreaLeftMargin, Y: ShellAreaTopRows, Width: columns, Height: rows},
	}
	if !current.Exited {
		pane.Send = p.sendInput(current.ShellID)
	}
	return pane, true
}

// HandleWheel scrolls the current terminal when the wheel turns over its screen, or hands the wheel to its shell when the
// program running there takes the mouse or is on its alternate screen. While a selection is dragged, the wheel scrolls
// the terminal and the selection grows with it.
func (p *TerminalsPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	pane, found := p.currentPane()
	if !found || wheel.Y < pane.Area.Y {
		return nil
	}
	inside := pane.Area.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	input := pane.Screen.Wheel(wheel)
	if len(input) == 0 || pane.Send == nil {
		return nil
	}
	return func() tea.Msg {
		if err := pane.Send(input); err != nil {
			return page.StatusMsg{Text: "the mouse did not reach the program: " + err.Error(), Level: page.LevelError}
		}
		return nil
	}
}

// HandleMousePress starts selecting text in the current terminal's screen, or hands the press to the program running
// there when it takes the mouse and Shift is not held.
func (p *TerminalsPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	pane, found := p.currentPane()
	if !found || !pane.Area.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(pane, press)
}

// HandleMouseMotion follows a drag that started in the terminal.
func (p *TerminalsPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *TerminalsPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}
