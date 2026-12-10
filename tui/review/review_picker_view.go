package review

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// placePicker draws the picker box over the page.
func (p *ReviewPage) placePicker(page []string, width, height int) []string {
	project, _ := p.window.CurrentProject()
	rows := p.picker.Rows()
	var content []string
	boxWidth := min(width-4, pickerMinimumWidth)
	selectedRow := -1
	if len(rows) == 0 {
		content = []string{"", " " + paint(sanitizer.SanitizeLine("No worktrees in "+project.DisplayName()+" yet."), canvas.ColourTextMuted, nil)}
	} else {
		ownerWidth, branchWidth := 0, 0
		for _, row := range rows {
			ownerWidth = max(ownerWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Owner)))
			branchWidth = max(branchWidth, ansi.StringWidth(sanitizer.SanitizeLine(row.Branch)))
		}
		content = []string{""}
		widest := 0
		for index, row := range rows {
			if heading, shown := p.picker.HeadingBefore(index); shown {
				content = append(content, " "+paintBold(sanitizer.SanitizeLine(heading), canvas.ColourTextMuted, nil))
			}
			if index == p.picker.SelectedIndex() {
				selectedRow = len(content)
			}
			line := p.pickerLine(row, index == p.picker.SelectedIndex(), ownerWidth, branchWidth)
			widest = max(widest, ansi.StringWidth(line))
			content = append(content, line, "")
		}
		boxWidth = min(width-4, max(pickerMinimumWidth, widest+6))
		content = append(content, "", " "+paint(sanitizer.SanitizeLine("Only worktrees of "+project.DisplayName()+" are listed."), canvas.ColourTextMuted, nil))
	}
	for index := range content {
		if index == selectedRow && len(rows) > 0 {
			content[index] = padOn(content[index], boxWidth-2, canvas.ColourBar)
		}
	}
	boxHeight := len(content) + 2
	block := canvas.Pane(pickerTitle, content, boxWidth, boxHeight, true)
	x, y := max((width-boxWidth)/2, 0), max(1, (height-boxHeight)/3)
	return canvas.PlaceAt(page, block, x, y)
}

func (p *ReviewPage) pickerLine(row PickerRowVo, selected bool, ownerWidth, branchWidth int) string {
	var background color.Color
	if selected {
		background = canvas.ColourBar
	}
	gutterMark := paint(" ", canvas.ColourText, background)
	if selected {
		gutterMark = paint("▌", canvas.ColourAmber, background)
	}
	owner := sanitizer.SanitizeLine(row.Owner)
	ownerText := paint(owner, canvas.ColourText, background)
	if selected {
		ownerText = paintBold(owner, canvas.ColourText, background)
	}
	branch := sanitizer.SanitizeLine(row.Branch)
	line := gutterMark + paint(" ", canvas.ColourText, background) + ownerText +
		paint(strings.Repeat(" ", ownerWidth-ansi.StringWidth(owner)+pickerColumnGap), canvas.ColourText, background) +
		paint(branch, canvas.ColourTextMuted, background) +
		paint(strings.Repeat(" ", branchWidth-ansi.StringWidth(branch)+pickerColumnGap), canvas.ColourText, background)
	if !row.HasCounts {
		return line + paint(row.Summary, canvas.ColourText, background)
	}
	if row.Summary == "no changes" {
		return line + paint(row.Summary, canvas.ColourTextMuted, background)
	}
	return line + paint(row.Summary, canvas.ColourText, background) + paint("  ", canvas.ColourText, background) +
		paint(fmt.Sprintf("+%d", row.Added), canvas.ColourEmerald, background) + paint(" ", canvas.ColourText, background) +
		paint(fmt.Sprintf("−%d", row.Removed), canvas.ColourRose, background)
}
