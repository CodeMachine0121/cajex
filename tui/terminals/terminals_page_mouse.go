package terminals

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
)

// tabRowY is the page row of the tab row.
const tabRowY = 0

// TextCursor is the cursor of the shell being typed into, placed where its screen is drawn in the current tab.
func (p *TerminalsPage) TextCursor() (canvas.TextCursorVo, bool) {
	pane, found := p.paneOf(p.typingID)
	stream := p.streams[p.typingID]
	if !found || stream == nil || p.chooser != nil || p.prompt != nil {
		return canvas.TextCursorVo{}, false
	}
	cursor, active := stream.Screen().Cursor()
	position := canvas.CursorPositionVo{Column: pane.Screen.X + cursor.Position.Column, Row: pane.Screen.Y + cursor.Position.Row}
	return canvas.TextCursorVo{Position: position, Hidden: cursor.Hidden}, active
}

// paneOf is where a Terminal of the current tab is drawn on the page.
func (p *TerminalsPage) paneOf(shellID string) (PaneVo, bool) {
	current, found := p.tabs.Current()
	if !found {
		return PaneVo{}, false
	}
	panes := current.Layout.Panes(p.area())
	index := slices.IndexFunc(panes, func(pane PaneVo) bool { return pane.ShellID == shellID })
	if index < 0 {
		return PaneVo{}, false
	}
	return panes[index], true
}

// paneAt is the Terminal of the current tab whose cell holds a page cell; false over none or while the chooser or the
// prompt covers the tab.
func (p *TerminalsPage) paneAt(column, row int) (PaneVo, bool) {
	current, found := p.tabs.Current()
	if !found || p.chooser != nil || p.prompt != nil {
		return PaneVo{}, false
	}
	panes := current.Layout.Panes(p.area())
	index := slices.IndexFunc(panes, func(pane PaneVo) bool { return pane.Rect.Contains(column, row) })
	if index < 0 {
		return PaneVo{}, false
	}
	return panes[index], true
}

// mousePane is a Terminal's screen as the mouse sees it; false when it has no screen yet.
func (p *TerminalsPage) mousePane(pane PaneVo) (screen.MousePaneVo, bool) {
	stream := p.streams[pane.ShellID]
	if stream == nil {
		return screen.MousePaneVo{}, false
	}
	mousePane := screen.MousePaneVo{ID: pane.ShellID, Text: stream.Screen(), Screen: stream.Screen(), Area: pane.Screen}
	if shell, _ := p.tabs.Shell(pane.ShellID); !shell.Exited {
		mousePane.Send = p.sendInput(pane.ShellID)
	}
	return mousePane, true
}

// HandleWheel scrolls the Terminal under the pointer when the wheel turns over its screen, or hands the wheel to its
// shell when the program running there takes the mouse or is on its alternate screen. While a selection is dragged, the
// wheel scrolls the terminal and the selection grows with it.
func (p *TerminalsPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	pane, found := p.paneAt(wheel.X, wheel.Y)
	if !found || !pane.Screen.Contains(wheel.X, wheel.Y) {
		return nil
	}
	mousePane, found := p.mousePane(pane)
	if !found {
		return nil
	}
	inside := mousePane.Area.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	input := mousePane.Screen.Wheel(wheel)
	if len(input) == 0 || mousePane.Send == nil {
		return nil
	}
	return func() tea.Msg {
		if err := mousePane.Send(input); err != nil {
			return page.StatusMsg{Text: "the mouse did not reach the program: " + err.Error(), Level: page.LevelError}
		}
		return nil
	}
}

// HandleMousePress picks a tab, closes it or opens the place chooser on a click on the tab row; inside the current tab
// it focuses the Terminal under the pointer (typing into another one ends) and starts selecting text in its screen, or
// hands the press to the program running there when it takes the mouse and Shift is not held.
func (p *TerminalsPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	if press.Y == tabRowY {
		p.mouse.Reset()
		return p.pressTabRow(press)
	}
	pane, found := p.paneAt(press.X, press.Y)
	if !found {
		p.mouse.Reset()
		return nil
	}
	if p.typingID != "" && p.typingID != pane.ShellID {
		p.endTyping()
	}
	p.tabs.Focus(pane.ShellID)
	mousePane, hasScreen := p.mousePane(pane)
	if !hasScreen || !pane.Screen.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(mousePane, press)
}

// pressTabRow makes a clicked tab current (in navigation), closes the tab whose × was clicked, or opens the place
// chooser from "+ new terminal".
func (p *TerminalsPage) pressTabRow(press tea.MouseClickMsg) tea.Cmd {
	_, _, hits := p.tabRows(p.width)
	target, hit := hits.At(press.X)
	if !hit || press.Button != tea.MouseLeft || p.prompt != nil {
		return nil
	}
	switch {
	case target.New:
		p.endTyping()
		return p.openChooser()
	case target.Close:
		return p.closeTab(target.TabID)
	}
	p.endTyping()
	p.chooser = nil
	p.tabs.Select(target.TabID)
	return nil
}

// HandleMouseMotion follows a drag that started in a terminal.
func (p *TerminalsPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *TerminalsPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}
