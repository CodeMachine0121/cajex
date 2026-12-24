package review

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// View draws exactly width × height cells: the toolbar, the file list beside the changes, the search line while a
// search is open, and the picker over them. An area too small for the panes shows the toolbar only.
func (p *ReviewPage) View(width, height int) string {
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	if height == 0 {
		return ""
	}
	lines[0] = p.target.View(width)
	layout := ReviewLayoutVo{Width: width, Height: height, HasSearchLine: p.changes.Search().IsOpen()}
	if !layout.HasRoomForPanes() {
		return strings.Join(lines, "\n")
	}
	switch {
	case p.target.IsChosen():
		if layout.HasSearchLine {
			lines[height-1] = p.changes.Search().View(width)
		}
		listWidth, panesHeight := layout.FileListWidth(), layout.PanesHeight()
		list := canvas.Pane(p.files.Title(), p.files.View(listWidth-2, panesHeight-2), listWidth, panesHeight, p.focusList)
		changes := canvas.Pane("", p.changes.View(width-listWidth-2, panesHeight-2), width-listWidth, panesHeight, !p.focusList)
		for index := range list {
			lines[toolbarHeight+index] = list[index] + changes[index]
		}
	case !p.picker.IsOpen():
		text := paint("Reviewing nothing yet · w pick a worktree", canvas.ColourTextMuted, nil)
		lines[(height+1)/2] = padTo(canvas.Centre(text, width), width)
	}
	if p.picker.IsOpen() {
		project, _ := p.window.CurrentProject()
		box := p.picker.View(width, project.DisplayName())
		lines = canvas.PlaceAt(lines, box, max((width-ansi.StringWidth(box[0]))/2, 0), max((height-len(box))/3, 1))
	}
	for index := range lines {
		lines[index] = padTo(lines[index], width)
	}
	return strings.Join(lines, "\n")
}
