package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
	overlayWidth  = 56
)

const (
	// pageTabFormat is a page's tab on the top bar: its number and title; pageTabGap separates two tabs.
	pageTabFormat = " %d %s "
	pageTabGap    = " "
)

const (
	paletteTitle   = "Cajex Everywhere"
	paletteNoMatch = "No matching actions"
)

// size is the window size with a sane fallback before the first size message.
func (m *Model) size() (int, int) {
	if m.width <= 0 || m.height <= 0 {
		return defaultWidth, defaultHeight
	}
	return m.width, m.height
}

func (m *Model) render() string {
	width, height := m.size()
	if m.away {
		return m.renderAway(width, height)
	}
	pageHeight := max(height-chromeHeight, 1)
	page := strings.Split(m.page().View(width, pageHeight), "\n")
	for len(page) < pageHeight {
		page = append(page, strings.Repeat(" ", width))
	}
	page = m.renderOverlay(page[:pageHeight], width)
	return strings.Join(append(append([]string{m.renderTopBar(width)}, page...), m.renderBottomLine(width)), "\n")
}

// onBar renders text on the top bar's background; every piece needs it because a style reset ends the background.
func onBar(style lipgloss.Style, text string) string {
	return style.Background(colourBar).Render(text)
}

// topBarLead is the top bar before the page tabs: the name, the current project and whether it is frozen.
func (m *Model) topBarLead() string {
	lead := onBar(styleAmberBold, " cajex") + onBar(styleText, "  ")
	project, found := m.workspace.CurrentProject()
	name := "no project"
	if found {
		name = project.DisplayName()
	}
	lead += onBar(styleTextBold, name+" ▾")
	if found && m.workspace.IsFrozen(project.ProjectID) {
		lead += onBar(styleCyan, " ‖ frozen")
	}
	return lead + onBar(styleText, "    ")
}

func (m *Model) renderTopBar(width int) string {
	left := m.topBarLead()
	project, found := m.workspace.CurrentProject()
	for index, page := range m.pages {
		label := fmt.Sprintf(pageTabFormat, index+1, page.Title())
		if index == m.current {
			left += lipgloss.NewStyle().Foreground(colourOnAmber).Background(colourAmber).Bold(true).Render(label)
		} else {
			left += onBar(styleSecondary, label)
		}
		left += onBar(styleText, pageTabGap)
	}

	right := onBar(styleCyan, fmt.Sprintf("● daemon · %d running ", m.workspace.RunningCount()))
	if warning, flagged := m.workspace.Warning(project.ProjectID); found && flagged {
		right = onBar(styleRose, fmt.Sprintf("! rate limit hit (%d refused) · c clear", warning.RefusedCount)) + onBar(styleText, "  ") + right
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return ansi.Truncate(left+onBar(styleText, strings.Repeat(" ", gap))+right, width, "")
}

func (m *Model) renderBottomLine(width int) string {
	var hints string
	switch m.focus() {
	case FocusPalette:
		hints = renderHints(hintsPalette, true)
	case FocusProjectSwitcher:
		hints = renderHints(hintsProjectSwitcher, true)
	case FocusForm:
		hints = renderHints(hintsForm, true)
	case FocusKeyList, FocusMessages:
		hints = renderHints(hintsClose, true)
	case FocusTyping:
		name, _ := m.page().Typing()
		hints = typingHint(name)
	case FocusPageInput:
		hints = renderHints(m.page().KeyHints(), true)
	default:
		hints = renderHints(m.page().KeyHints(), true)
	}
	line := func(hints string) string {
		if m.status.text != "" {
			return " " + m.status.render() + styleMuted.Render(" · ") + hints
		}
		return " " + hints
	}
	if focus := m.focus(); (focus == FocusNavigate || focus == FocusPageInput) && m.hintPolicy() != HintsTruncate {
		// A line that is too long loses whole hints from its end instead of being cut in the middle of one.
		pageHints := m.page().KeyHints()
		for len(pageHints) > 1 && ansi.StringWidth(line(renderHints(pageHints, true))) > width {
			pageHints = pageHints[:len(pageHints)-1]
		}
		hints = renderHints(pageHints, true)
	}
	if m.focus() == FocusNavigate && m.hintPolicy() != HintsOnly {
		withGlobals := hints
		if hints != "" {
			withGlobals += styleMuted.Render(" · ")
		}
		withGlobals += renderHints(m.scope.GlobalHints(), false)
		if m.hintPolicy() == HintsTruncate || ansi.StringWidth(line(withGlobals)) <= width {
			hints = withGlobals
		}
	}
	return ansi.Truncate(line(hints), width, "…")
}

// hintPolicy is how the page wants the global hints on the bottom line.
func (m *Model) hintPolicy() HintPolicyVo {
	if policy, hasPolicy := m.page().(IHintPolicy); hasPolicy {
		return policy.HintPolicy()
	}
	return HintsTruncate
}

func (m *Model) renderAway(width, height int) string {
	lines := []string{
		styleRoseBold.Render("✗ Cannot reach the Cajex daemon"),
		"",
		"looked for: " + m.cfg.SocketPath,
		"start it with:  cajex daemon",
		"",
		styleMuted.Render(fmt.Sprintf("retrying every %s · r retry now · q quit", m.cfg.RetryInterval)),
	}
	widest := 0
	for _, line := range lines {
		widest = max(widest, ansi.StringWidth(line))
	}
	indent := strings.Repeat(" ", max((width-widest)/2, 0))
	top := max((height-len(lines))/2, 0)
	screen := make([]string, 0, height)
	for index := 0; index < height; index++ {
		line := ""
		if index >= top && index < top+len(lines) {
			line = ansi.Truncate(indent+lines[index-top], width, "…")
		}
		screen = append(screen, line)
	}
	return strings.Join(screen, "\n")
}

// renderOverlay draws the open overlay over the page lines, leaving the rest of the page visible around it.
func (m *Model) renderOverlay(page []string, width int) []string {
	height := len(page)
	switch m.overlay {
	case overlayPalette:
		return placeOver(page, m.renderPalette(width), width, height, centred)
	case overlaySwitcher:
		return placeOver(page, m.renderSwitcher(width), width, height, centred)
	case overlayForm:
		return placeOver(page, m.renderForm(width), width, height, centred)
	case overlayKeys:
		return placeOver(page, m.renderKeyList(width), width, height, centred)
	case overlayMessages:
		return placeOver(page, m.renderMessages(width, height), width, height, inset)
	}
	return page
}

func (m *Model) renderPalette(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{m.paletteInput.View()}
	matches := m.palette.Matches()
	if len(matches) == 0 {
		lines = append(lines, styleMuted.Render(" "+paletteNoMatch))
	}
	group := ""
	for index, action := range matches {
		if action.Group != group {
			group = action.Group
			lines = append(lines, styleMuted.Render(group))
		}
		isSelected := index == m.palette.Cursor()
		lines = append(lines, spread(gutter(isSelected, true)+rowText(action.Title, isSelected, true), styleMuted.Render(action.Key)+" ", boxWidth-2))
	}
	return pane(paletteTitle, lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderSwitcher(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{m.switcherInput.View(), ""}
	current, _ := m.workspace.CurrentProject()
	for index, row := range m.switcher.Rows() {
		isSelected := index == m.switcher.Cursor()
		if row.IsAdd {
			lines = append(lines, gutter(isSelected, true)+rowText("+ Add project", isSelected, true))
			continue
		}
		marker := styleMuted.Render("○")
		if row.Project.Open {
			marker = styleCyan.Render("●")
		}
		note := ""
		if row.Project.ProjectID == current.ProjectID {
			note = styleAmber.Render("current") + " "
		}
		lines = append(lines, spread(gutter(isSelected, true)+marker+" "+rowText(row.Project.DisplayName(), isSelected, true), note, boxWidth-2))
	}
	return pane("Projects", lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderForm(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	var lines []string
	for index, label := range m.form.Labels() {
		labelStyle := styleSecondary
		if index == m.form.Focused() {
			labelStyle = styleAmberBold
		}
		lines = append(lines, labelStyle.Render(label), m.form.Input(index), "")
	}
	lines = append(lines, renderHints(hintsForm, false))
	return pane(m.form.Title(), lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderKeyList(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{styleMuted.Render(strings.ToUpper(m.page().Title()) + " PAGE")}
	for _, hint := range m.page().HelpKeys() {
		lines = append(lines, " "+styleAmberBold.Render(hint.Key)+styleSecondary.Render(" "+hint.Label))
	}
	lines = append(lines, "", styleMuted.Render("EVERYWHERE"))
	for _, hint := range m.scope.HelpGlobalHints() {
		lines = append(lines, " "+styleTextBold.Render(hint.Key)+styleSecondary.Render(" "+hint.Label))
	}
	return pane("Keys", lines, boxWidth, len(lines)+2, true)
}

// renderMessages is the project's messages as a panel over the page, the newest at the bottom.
func (m *Model) renderMessages(width, height int) []string {
	boxWidth, boxHeight := max(width-4, 3), max(height-2, 3)
	project, _ := m.workspace.CurrentProject()
	title := fmt.Sprintf("Messages · %s · %d", project.DisplayName(), len(m.messages))
	if len(m.messages) == 0 {
		return pane(title, []string{styleMuted.Render(" No messages")}, boxWidth, boxHeight, true)
	}
	var lines []string
	for _, message := range m.messages {
		header := styleMuted.Render(time.UnixMilli(message.SentAtUnixMilli).Format("15:04:05")) + " " +
			styleSecondary.Render(message.SenderDisplayName()+" → "+message.RecipientDisplayName())
		if message.IsReport {
			header += " " + styleMuted.Render("report")
		}
		lines = append(lines, header)
		for _, line := range message.BodyLines(boxWidth - 4) {
			lines = append(lines, "  "+line)
		}
	}
	return pane(title, lines[max(len(lines)-(boxHeight-2), 0):], boxWidth, boxHeight, true)
}

type placement int

const (
	centred placement = iota
	inset
)

// placeOver draws block over the page lines, centred or inset by 2 columns and 1 row; what is left and right of the
// block stays visible.
func placeOver(page, block []string, width, height int, how placement) []string {
	blockWidth := 0
	for _, line := range block {
		blockWidth = max(blockWidth, ansi.StringWidth(line))
	}
	x, y := max((width-blockWidth)/2, 0), max((height-len(block))/3, 0)
	if how == inset {
		x, y = 2, 1
	}
	return placeAt(page, block, x, y)
}

// placeAt draws block over the page lines with its top left corner at column x and row y.
func placeAt(page, block []string, x, y int) []string {
	result := make([]string, len(page))
	copy(result, page)
	for index, line := range block {
		row := y + index
		if row >= len(result) {
			break
		}
		base := result[row]
		left := ansi.Truncate(base, x, "")
		left += strings.Repeat(" ", max(x-ansi.StringWidth(left), 0))
		right := ansi.TruncateLeft(base, x+ansi.StringWidth(line), "")
		result[row] = left + line + right
	}
	return result
}

// pane draws a single-line box with its title in the top border; lines are padded or truncated to the inner width.
func pane(title string, lines []string, width, height int, focused bool) []string {
	border, titleStyle := styleBorder, styleSecondary
	if focused {
		border, titleStyle = styleAmber, styleAmberBold
	}
	inner := max(width-2, 1)
	heading := ansi.Truncate(" "+title+" ", max(inner-1, 1), "…")
	if title == "" {
		heading = ""
	}
	fill := max(inner-1-ansi.StringWidth(heading), 0)

	block := make([]string, 0, height)
	block = append(block, border.Render("┌─")+titleStyle.Render(heading)+border.Render(strings.Repeat("─", fill)+"┐"))
	for index := 0; index < height-2; index++ {
		line := ""
		if index < len(lines) {
			line = lines[index]
		}
		block = append(block, border.Render("│")+fit(line, inner)+border.Render("│"))
	}
	return append(block, border.Render("└"+strings.Repeat("─", inner)+"┘"))
}

// fit truncates a styled line with an ellipsis and pads it to exactly width columns.
func fit(line string, width int) string {
	line = ansi.Truncate(line, width, "…")
	return line + strings.Repeat(" ", max(width-ansi.StringWidth(line), 0))
}

// spread puts right at the right edge of a width-column line, truncating left to make room.
func spread(left, right string, width int) string {
	left = ansi.Truncate(left, max(width-ansi.StringWidth(right)-1, 1), "…")
	return left + strings.Repeat(" ", max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)) + right
}

func gutter(selected, focused bool) string {
	if selected && focused {
		return styleAmber.Render("▌")
	}
	return " "
}

func rowText(text string, selected, focused bool) string {
	switch {
	case selected && focused:
		return styleTextBold.Render(text)
	case selected:
		return styleText.Render(text)
	default:
		return styleSecondary.Render(text)
	}
}
