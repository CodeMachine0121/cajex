package review

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

func (p *ReviewPage) View(width, height int) string {
	lines := make([]string, height)
	for index := range lines {
		lines[index] = strings.Repeat(" ", width)
	}
	if height == 0 {
		return ""
	}
	lines[0] = p.target.View(width)
	layout := ReviewLayoutVo{Width: width, Height: height, HasSearchLine: p.searchOpen}
	if !layout.HasRoomForPanes() {
		return strings.Join(lines, "\n")
	}
	switch {
	case p.target.IsChosen():
		if p.searchOpen {
			lines[height-1] = p.renderSearchLine(width)
		}
		listWidth, panesHeight := layout.FileListWidth(), layout.PanesHeight()
		list := canvas.Pane(p.files.Title(), p.files.View(listWidth-2, panesHeight-2), listWidth, panesHeight, p.focusList)
		changes := canvas.Pane("", p.renderChanges(width-listWidth-2, panesHeight-2), width-listWidth, panesHeight, !p.focusList)
		for index := range list {
			lines[toolbarHeight+index] = list[index] + changes[index]
		}
	case !p.pickerOpen:
		text := paint("Reviewing nothing yet · w pick a worktree", canvas.ColourTextMuted, nil)
		lines[(height+1)/2] = padTo(canvas.Centre(text, width), width)
	}
	if p.pickerOpen {
		project, _ := p.window.CurrentProject()
		box := p.picker.View(width, project.DisplayName())
		lines = canvas.PlaceAt(lines, box, max((width-ansi.StringWidth(box[0]))/2, 0), max((height-len(box))/3, 1))
	}
	for index := range lines {
		lines[index] = padTo(lines[index], width)
	}
	return strings.Join(lines, "\n")
}

func (p *ReviewPage) renderSearchLine(width int) string {
	line := canvas.OnBar(canvas.StyleAmber, " /"+sanitizer.SanitizeLine(p.search.Query()))
	if p.searchTyping {
		line += canvas.OnBar(canvas.StyleAmber, "▏")
	}
	if p.search.Query() != "" {
		status := p.search.Status()
		if len(p.search.Matches()) > 0 {
			status += " · n next · N previous · esc close"
		}
		line += canvas.OnBar(canvas.StyleText, "  ") + canvas.OnBar(canvas.StyleSecondary, status)
	}
	return padOn(line, width, canvas.ColourBar)
}
