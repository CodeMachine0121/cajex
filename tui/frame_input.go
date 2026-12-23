package tui

import (
	"fmt"

	"charm.land/bubbles/v2/textinput"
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
		return m.page().StopTyping()
	case TargetGlobal:
		return m.runGlobal(target.Action)
	case TargetOverlay:
		return m.handleOverlayKey(msg)
	case TargetPageKey, TargetForwardToAgent:
		return m.page().HandleKey(msg)
	}
	return nil
}

func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	if focus := m.focus(); (focus == FocusTyping || focus == FocusPageInput) && m.overlay == overlayNone && !m.away {
		return m.page().HandlePaste(msg.Content)
	}
	switch m.overlay {
	case overlayPalette:
		var cmd tea.Cmd
		m.paletteInput, cmd = m.paletteInput.Update(msg)
		m.palette.Filter(m.paletteInput.Value())
		return cmd
	case overlaySwitcher:
		var cmd tea.Cmd
		m.switcherInput, cmd = m.switcherInput.Update(msg)
		m.switcher.Filter(m.switcherInput.Value())
		return cmd
	case overlayForm:
		m.form.Paste(msg)
	}
	return nil
}

// handleClick switches to the page whose tab on the top bar was clicked, as alt+1-3 would; a press over the page goes to
// the page (selecting text, or a program in a pane that takes the mouse).
func (m *Model) handleClick(click tea.MouseClickMsg) tea.Cmd {
	if m.focus() == FocusAway {
		return nil
	}
	if click.Y >= topBarHeight && m.overlay == overlayRemoteSettings {
		return m.pressRemoteSettings(click)
	}
	if click.Y >= topBarHeight {
		page, points := m.page().(IMousePointer)
		if !points || m.overlay != overlayNone || click.Y >= topBarHeight+max(m.height-chromeHeight, 1) {
			return nil
		}
		click.Y -= topBarHeight
		return page.HandleMousePress(click)
	}
	if click.Button != tea.MouseLeft {
		return nil
	}
	column := ansi.StringWidth(m.topBarLead())
	for index, tab := range m.pages {
		width := ansi.StringWidth(fmt.Sprintf(pageTabFormat, index+1, tab.Title()))
		if click.X >= column && click.X < column+width {
			return m.switchPage(index, page.TargetVo{})
		}
		column += width + len(pageTabGap)
	}
	return nil
}

// handleMotion hands a drag to the page wherever the pointer is, in the page's own cells: past the page's edges a
// selection keeps scrolling.
func (m *Model) handleMotion(motion tea.MouseMotionMsg) tea.Cmd {
	if m.overlay == overlayRemoteSettings {
		m.dragRemoteSettings(motion)
		return nil
	}
	page, points := m.page().(IMousePointer)
	if !points {
		return nil
	}
	motion.Y -= topBarHeight
	return page.HandleMouseMotion(motion)
}

// handleRelease hands a released button to the page, wherever the pointer is, so a drag always ends.
func (m *Model) handleRelease(release tea.MouseReleaseMsg) tea.Cmd {
	if m.overlay == overlayRemoteSettings {
		return m.releaseRemoteSettings()
	}
	page, points := m.page().(IMousePointer)
	if !points {
		return nil
	}
	release.Y -= topBarHeight
	return page.HandleMouseRelease(release)
}

// handleWheel hands a wheel turn over the page to the page, in the page's own cells. The wheel does nothing over the top
// bar and the bottom line, while an overlay is open, or while the Daemon is away.
func (m *Model) handleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	page, scrolls := m.page().(IMouseWheel)
	pageHeight := max(m.height-chromeHeight, 1)
	if !scrolls || m.overlay != overlayNone || m.focus() == FocusAway || wheel.Y < topBarHeight || wheel.Y >= topBarHeight+pageHeight {
		return nil
	}
	wheel.Y -= topBarHeight
	return page.HandleWheel(wheel)
}

func (m *Model) runGlobal(action string) tea.Cmd {
	switch action {
	case GlobalPalette:
		m.overlay = overlayPalette
		m.paletteInput = textinput.New()
		m.paletteInput.Focus()
		m.palette = NewPaletteDomain()
		m.palette.SetBoards(m.window.BoardsOfCurrent())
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

func (m *Model) handleOverlayKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch m.overlay {
	case overlayPalette:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "up":
			m.palette.Move(-1)
		case "down":
			m.palette.Move(1)
		case "enter":
			action, chosen := m.palette.Chosen()
			m.overlay = overlayNone
			if chosen {
				return m.runAction(action.ID)
			}
		default:
			m.paletteInput, _ = m.paletteInput.Update(msg)
			m.palette.Filter(m.paletteInput.Value())
		}
	case overlaySwitcher:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "up":
			m.switcher.Move(-1)
		case "down":
			m.switcher.Move(1)
		case "enter":
			return m.chooseProject(m.switcher.Chosen())
		case "ctrl+r":
			return m.requestResumeProject(m.switcher.Chosen())
		case "ctrl+d":
			return m.openDeleteProject(m.switcher.Chosen())
		default:
			m.switcherInput, _ = m.switcherInput.Update(msg)
			m.switcher.Filter(m.switcherInput.Value())
		}
	case overlayForm:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "tab":
			m.form.Next()
		case "shift+tab":
			m.form.Previous()
		case "enter":
			return m.submitForm()
		default:
			m.form.Press(msg)
		}
	case overlayResumeConfirm:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "enter":
			m.overlay = overlayNone
			return m.resumeProject(m.resumeTarget)
		}
	case overlayProgramPicker:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "up":
			m.programPicker.Move(-1)
		case "down":
			m.programPicker.Move(1)
		case "left":
			m.programPicker.ChangeLevel(-1)
		case "right":
			m.programPicker.ChangeLevel(1)
		case "enter":
			m.confirmProgram()
		}
	case overlayConfirm:
		if m.confirm == nil {
			m.overlay = overlayNone
			return nil
		}
		switch m.confirm.Decide(key) {
		case ConfirmAccepted:
			confirm := m.confirm
			m.overlay = overlayNone
			m.confirm = nil
			return confirm.Confirm()
		case ConfirmDeclined:
			m.overlay = overlayNone
			m.confirm = nil
		}
	case overlayRemoval:
		return m.answerRemoval(key)
	case overlayKeys:
		if key == "esc" {
			m.overlay = overlayNone
		}
	case overlayMessages:
		switch key {
		case "esc", "v":
			m.overlay = overlayNone
		case "up", "k":
			if m.messageCursor > 0 {
				m.messageCursor--
			}
		case "down", "j":
			if m.messageCursor < len(m.messages)-1 {
				m.messageCursor++
			}
		case "enter":
			if m.messageCursor >= 0 && m.messageCursor < len(m.messages) {
				chosen := m.messages[m.messageCursor]
				targetAgentID := chosen.SenderAgentID
				if targetAgentID == "" {
					targetAgentID = chosen.RecipientAgentID
				}
				m.overlay = overlayNone
				if targetAgentID != "" {
					return m.switchPage(0, page.TargetVo{AgentID: targetAgentID})
				}
			}
		}
	case overlayRemoteSettings:
		return m.handleRemoteSettingsKey(key)
	}
	return nil
}
