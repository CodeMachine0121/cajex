package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/page"
)

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	target := m.scope.Resolve(m.focus(), msg)
	switch target.Kind {
	case TargetPage:
		return m.switchPage(target.Page-1, page.TargetVo{})
	case TargetLeave:
		return m.pages.Current().StopTyping()
	case TargetGlobal:
		return m.runGlobal(target.Action)
	case TargetOverlay:
		open := m.popUp
		answer, cmd := open.HandleKey(msg)
		if answer != page.PopUpPending && m.popUp == open { // it may have opened the next one
			m.popUp = nil
		}
		return cmd
	case TargetPageKey, TargetForwardToAgent:
		return m.pages.Current().HandleKey(msg)
	}
	return nil
}

func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	if focus := m.focus(); (focus == FocusTyping || focus == FocusPageInput) && m.popUp == nil && !m.refreshes.IsAway() {
		return m.pages.Current().HandlePaste(msg.Content)
	}
	if paster, takesText := m.popUp.(IPopUpPaste); takesText {
		return paster.HandlePaste(msg)
	}
	return nil
}

// handleClick switches to the page whose tab on the top bar was clicked, as alt+1-3 would; a press over the page goes to
// the page (selecting text, or a program in a pane that takes the mouse).
func (m *Model) handleClick(click tea.MouseClickMsg) tea.Cmd {
	if m.focus() == FocusAway {
		return nil
	}
	if pointer, points := m.popUp.(IPopUpPointer); points && click.Y >= topBarHeight {
		width, height := m.size()
		click.Y -= topBarHeight
		return pointer.HandleMousePress(click, width, max(height-chromeHeight, 1))
	}
	if click.Y >= topBarHeight {
		shown, points := m.pages.Current().(IMousePointer)
		if !points || m.popUp != nil || click.Y >= topBarHeight+max(m.height-chromeHeight, 1) {
			return nil
		}
		click.Y -= topBarHeight
		return shown.HandleMousePress(click)
	}
	if click.Button != tea.MouseLeft {
		return nil
	}
	if index, onTab := m.pages.TabAt(click.X - ansi.StringWidth(m.topBarLead())); onTab {
		return m.switchPage(index, page.TargetVo{})
	}
	return nil
}

// handleMotion hands a drag to the page wherever the pointer is, in the page's own cells: past the page's edges a
// selection keeps scrolling.
func (m *Model) handleMotion(motion tea.MouseMotionMsg) tea.Cmd {
	if pointer, points := m.popUp.(IPopUpPointer); points {
		motion.Y -= topBarHeight
		return pointer.HandleMouseMotion(motion)
	}
	shown, points := m.pages.Current().(IMousePointer)
	if !points {
		return nil
	}
	motion.Y -= topBarHeight
	return shown.HandleMouseMotion(motion)
}

// handleRelease hands a released button to the page, wherever the pointer is, so a drag always ends.
func (m *Model) handleRelease(release tea.MouseReleaseMsg) tea.Cmd {
	if pointer, points := m.popUp.(IPopUpPointer); points {
		release.Y -= topBarHeight
		return pointer.HandleMouseRelease(release)
	}
	shown, points := m.pages.Current().(IMousePointer)
	if !points {
		return nil
	}
	release.Y -= topBarHeight
	return shown.HandleMouseRelease(release)
}

// handleWheel hands a wheel turn over the page to the page, in the page's own cells. The wheel does nothing over the top
// bar and the bottom line, while an overlay is open, or while the Daemon is away.
func (m *Model) handleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	shown, scrolls := m.pages.Current().(IMouseWheel)
	pageHeight := max(m.height-chromeHeight, 1)
	if !scrolls || m.popUp != nil || m.focus() == FocusAway || wheel.Y < topBarHeight || wheel.Y >= topBarHeight+pageHeight {
		return nil
	}
	wheel.Y -= topBarHeight
	return shown.HandleWheel(wheel)
}

func (m *Model) runGlobal(action string) tea.Cmd {
	switch action {
	case GlobalPalette:
		palette := NewPaletteDomain(m.runAction)
		palette.SetBoards(m.window.BoardsOfCurrent())
		m.popUp = palette
	case GlobalProjects:
		return m.runAction(page.ActionSwitchProject)
	case GlobalKeys:
		return m.runAction(page.ActionShowKeys)
	case GlobalRemote:
		return m.runAction(page.ActionRemoteSettings)
	case GlobalRefresh:
		return m.refresh()
	case GlobalQuit:
		return m.quit()
	}
	return nil
}
