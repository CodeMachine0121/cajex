package review

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/screen"
)

// HandleWheel scrolls what is under the pointer: the picker's list, the file list (one file per turn, opening it as j/k
// do), or the changes area (the view scrolls and the Current Line stays on screen).
func (p *ReviewPage) HandleWheel(wheel tea.MouseWheelMsg) tea.Cmd {
	if p.changes.Selection().ScrollSelection(wheel) {
		return nil
	}
	step, layout := screen.WheelStep(wheel), p.changes.Layout()
	switch {
	case step == 0:
	case p.picker.IsOpen():
		p.picker.Move(step)
	case !p.target.IsChosen() || !layout.HasRoomForPanes() || wheel.Y < toolbarHeight || wheel.Y > layout.PanesHeight():
	case wheel.X < layout.FileListWidth():
		return p.stepFile(step)
	default:
		p.changes.ScrollView(step * screen.WheelScrollLines)
	}
	return nil
}

// HandleMousePress starts selecting text in the changes area; elsewhere the press does nothing.
func (p *ReviewPage) HandleMousePress(press tea.MouseClickMsg) tea.Cmd {
	return p.changes.HandleMousePress(press)
}

// HandleMouseMotion follows a drag that started in the changes area.
func (p *ReviewPage) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	return p.changes.Selection().Drag(motion)
}

// HandleMouseRelease ends a drag: the selected text is copied.
func (p *ReviewPage) HandleMouseRelease(release tea.MouseReleaseMsg) tea.Cmd {
	return p.changes.Selection().Release(release)
}
