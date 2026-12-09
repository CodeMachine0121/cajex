package review

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/screen"
)

// HandleWheel scrolls what is under the pointer: the picker's list, the file list (one file per turn, opening it as j/k
// do), or the changes area (the view scrolls and the Current Line stays on screen).
func (p *ReviewPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.mouse.Wheel(wheel) {
		return nil
	}
	delta := 0
	switch wheel.Button {
	case tea.MouseWheelUp:
		delta = -1
	case tea.MouseWheelDown:
		delta = 1
	default:
		return nil
	}
	panesHeight := p.height - 1
	if p.searchOpen && panesHeight > 3 {
		panesHeight--
	}
	switch {
	case p.pickerOpen:
		p.picker.Move(delta)
		return nil
	case !p.chosen || p.width < minimumPanesWidth || p.height < minimumPanesHeight || wheel.Y < 1 || wheel.Y > panesHeight:
		return nil
	case wheel.X < p.settings.FileListWidth(p.width):
		if delta > 0 {
			return p.openAfter(p.files.Next())
		}
		return p.openAfter(p.files.Prev())
	}
	p.cursor.Scroll(p.rows(), delta*screen.WheelScrollLines, p.viewHeight())
	return nil
}

// HandleMousePress starts selecting text in the changes area; elsewhere the press does nothing.
func (p *ReviewPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	area, shown := p.changesArea()
	if !shown || !area.Contains(press.X, press.Y) {
		p.mouse.Reset()
		return nil
	}
	return p.mouse.Press(screen.MousePaneVo{ID: reviewChangesPane, Text: p, Area: area}, press)
}

// HandleMouseMotion follows a drag that started in the changes area.
func (p *ReviewPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.mouse.Motion(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *ReviewPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.mouse.Release(release)
}
