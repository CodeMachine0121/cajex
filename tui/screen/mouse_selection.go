package screen

import (
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
)

// MousePaneVo is one pane of a page the left button can act on: what it shows and where.
type MousePaneVo struct {
	ID   string
	Text ISelectableText
	// Area is the pane's cells on the page.
	Area canvas.RectVo
	// Screen is the terminal screen the pane shows; nil for a pane that is not a terminal (the Review page's changes).
	Screen *TerminalScreenDomain
	// Send carries input to the program on the screen and says when it could not; nil when the program may get none (it
	// ended, it waits).
	Send func([]byte) error
}

// Wheel turns the wheel over the pane's screen, at a cell of the page: the screen scrolls, or its program gets the
// wheel when it takes the mouse or is on its alternate screen.
func (p MousePaneVo) Wheel(wheel tea.MouseWheelMsg) tea.Cmd {
	inside := p.Area.Inside(wheel.X, wheel.Y)
	wheel.X, wheel.Y = inside.Column, inside.Row
	return p.deliver(p.Screen.Wheel(wheel))
}

// deliver sends input to the pane's program and says when it did not arrive; nil without input or without a program.
func (p MousePaneVo) deliver(input []byte) tea.Cmd {
	if len(input) == 0 || p.Send == nil {
		return nil
	}
	return func() tea.Msg {
		if err := p.Send(input); err != nil {
			return page.StatusMsg{Text: "the mouse did not reach the program: " + err.Error(), Level: page.LevelError}
		}
		return nil
	}
}

// MouseSelectionDomain is what the left button does over the panes of one page, from the press to the release: it
// selects text in the pane it went down in (copied on release), or, over a screen whose program asked for mouse
// reports, hands the press, the drag and the release to that program. Shift held at the press selects text even then,
// as terminals do.
type MouseSelectionDomain struct {
	pane      MousePaneVo
	selection *TextSelectionDomain
	// forwarding is true while the press went to the pane's program, so the drag and the release go there too.
	forwarding bool
	// scrolling is true while an edge-scroll tick is on its way.
	scrolling bool
}

// Press starts what the button does over a pane, at a cell of the page.
func (d *MouseSelectionDomain) Press(pane MousePaneVo, press tea.MouseClickMsg) tea.Cmd {
	d.Reset()
	if pane.Screen != nil && pane.Screen.TakesMouse() && !press.Mod.Contains(tea.ModShift) {
		d.pane, d.forwarding = pane, true
		return d.forward(press)
	}
	if press.Button != tea.MouseLeft {
		return nil
	}
	d.pane = pane
	d.selection = NewTextSelectionDomain(pane.Text, pane.Area, press.X, press.Y)
	return nil
}

// Drag follows the pointer during a drag: the program gets it, or the selection's head moves under the pointer, and
// past the pane's top or bottom edge the pane starts scrolling.
func (d *MouseSelectionDomain) Drag(motion tea.MouseMotionMsg) tea.Cmd {
	switch {
	case d.forwarding:
		return d.forward(motion)
	case d.selection == nil:
		return nil
	case d.selection.Drag(motion.X, motion.Y) && !d.scrolling:
		d.scrolling = true
		return selectionScrollTick()
	}
	return nil
}

// Release ends the drag: the program gets the release, or the selected text goes to the clipboard and the selection
// is gone. A click without a drag copies nothing.
func (d *MouseSelectionDomain) Release(release tea.MouseReleaseMsg) tea.Cmd {
	var cmd tea.Cmd
	switch {
	case d.forwarding:
		cmd = d.forward(release)
	case d.selection != nil:
		cmd = d.selection.CopyCmd()
	}
	d.Reset()
	return cmd
}

// ScrollSelection scrolls the pane being selected in and extends the selection with the content; false when no
// selection is being dragged, so the wheel does what it does otherwise.
func (d *MouseSelectionDomain) ScrollSelection(wheel tea.MouseWheelMsg) bool {
	if d.selection == nil {
		return false
	}
	if step := WheelStep(wheel); step != 0 {
		d.selection.Scroll(step * WheelScrollLines)
	}
	return true
}

// AutoScroll scrolls once more while the pointer stays past the pane's edge, and asks for the next tick; nil once it
// is back inside or the drag ended.
func (d *MouseSelectionDomain) AutoScroll() tea.Cmd {
	if d.selection == nil || !d.selection.AutoScroll() {
		d.scrolling = false
		return nil
	}
	return selectionScrollTick()
}

// Highlight paints the selection over the rows of a pane as drawn now; rows of other panes come back unchanged.
func (d *MouseSelectionDomain) Highlight(paneID string, rows []string) []string {
	if d.selection == nil || d.pane.ID != paneID {
		return rows
	}
	return d.selection.Highlight(rows)
}

// Reset forgets the drag: nothing is selected and nothing goes to a program. An edge-scroll tick on its way stays
// counted, so a new drag past an edge does not start a second one.
func (d *MouseSelectionDomain) Reset() {
	d.pane, d.selection, d.forwarding = MousePaneVo{}, nil, false
}

// forward sends a mouse event to the pane's program, at the cell of its screen under the pointer.
func (d *MouseSelectionDomain) forward(event tea.MouseMsg) tea.Cmd {
	mouse := event.Mouse()
	inside := d.pane.Area.Inside(mouse.X, mouse.Y)
	mouse.X, mouse.Y = inside.Column, inside.Row
	switch event.(type) {
	case tea.MouseClickMsg:
		return d.pane.deliver(d.pane.Screen.MouseInput(tea.MouseClickMsg(mouse)))
	case tea.MouseMotionMsg:
		return d.pane.deliver(d.pane.Screen.MouseInput(tea.MouseMotionMsg(mouse)))
	case tea.MouseReleaseMsg:
		return d.pane.deliver(d.pane.Screen.MouseInput(tea.MouseReleaseMsg(mouse)))
	}
	return nil
}
