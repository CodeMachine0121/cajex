package terminals

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// tabRowY is the page row of the tab row.
const tabRowY = 0

// TextCursor is the cursor of the shell being typed into, placed where its screen is drawn in the current tab.
func (p *TerminalsPage) TextCursor() (canvas.TextCursorVo, bool) {
	pane, found := p.tabs.PaneOf(p.live.TypingID(), p.area())
	if !found || p.chooser != nil || p.prompt != nil {
		return canvas.TextCursorVo{}, false
	}
	return p.live.TextCursor(pane.Screen)
}

// paneAt is the Terminal of the current tab whose cell holds a page cell; false over none or while the chooser or the
// prompt covers the tab.
func (p *TerminalsPage) paneAt(column, row int) (PaneVo, bool) {
	if p.chooser != nil || p.prompt != nil {
		return PaneVo{}, false
	}
	return p.tabs.PaneAt(column, row, p.area())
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
	mousePane, hasScreen := p.live.Pane(p.liveTerminal(pane))
	if !hasScreen {
		return nil
	}
	return mousePane.Wheel(wheel)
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
	if p.live.TypingID() != pane.ShellID {
		p.live.EndTyping()
	}
	p.tabs.Focus(pane.ShellID)
	mousePane, hasScreen := p.live.Pane(p.liveTerminal(pane))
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
		p.live.EndTyping()
		return p.openChooser()
	case target.Close:
		return p.closeTab(target.TabID)
	}
	p.live.EndTyping()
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
