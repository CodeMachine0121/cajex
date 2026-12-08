package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	defaultWidth  = 80
	defaultHeight = 24
	railWidth     = 20
	overlayWidth  = 56
)

const (
	hintRail       = "tab pane · a add · o open/close · s start · ctrl+k palette · q quit"
	hintMiddle     = "tab pane · enter attach · x stop · m merge · ctrl+k palette · q quit"
	hintGuardrails = "f freeze · F freeze all · v messages"
	hintShort      = "ctrl+k palette · q quit"
	previewEmpty   = "Select an agent to preview its output"
	statusOnline   = "● daemon online · %d projects"
	statusOffline  = "○ daemon offline"
	statusPending  = "connecting…"
	paletteTitle   = "Cajex Everywhere"
	paletteNoMatch = "No matching actions"
)

var statusBadges = map[AgentStatus]string{
	AgentStatusStarting: "START",
	AgentStatusRunning:  "RUN",
	AgentStatusExited:   "EXIT",
	AgentStatusQueued:   "QUEUE",
	AgentStatusFrozen:   "FROZEN",
}

// size is the window size with a sane fallback before the first size message.
func (m *Model) size() (int, int) {
	if m.width <= 0 || m.height <= 0 {
		return defaultWidth, defaultHeight
	}
	return m.width, m.height
}

// paneSizes is the outer width of the three panes and the outer height of all of them (window minus status bar).
func (m *Model) paneSizes() (rail, middle, preview, height int) {
	width, windowHeight := m.size()
	middle = 34
	switch {
	case width < 100:
		middle = 28
	case width < 120:
		middle = 32
	}
	return railWidth, middle, max(width-railWidth-middle, 3), max(windowHeight-1, 3)
}

// previewInner is the emulator size: the preview pane without its border.
func (m *Model) previewInner() (int, int) {
	_, _, preview, height := m.paneSizes()
	return max(preview-2, 1), max(height-2, 1)
}

func (m *Model) render() string {
	width, height := m.size()
	if m.away {
		return m.renderAway(width, height)
	}
	body := m.renderBody(width, height-1)
	switch {
	case m.form != nil:
		body = centre(m.renderForm(), width, height-1)
	case m.paletteOpen:
		body = centre(m.renderPalette(), width, height-1)
	}
	return strings.Join(append(body, m.renderStatusBar(width)), "\n")
}

func (m *Model) renderBody(width, height int) []string {
	railOuter, middleOuter, previewOuter, _ := m.paneSizes()
	rail := pane("Projects", m.railLines(railOuter-2), railOuter, height, m.workspace.Focus() == FocusRail)
	middleTitle := "Agents"
	if project, found := m.workspace.SelectedProject(); found {
		middleTitle += " · " + project.Name
	}
	middle := pane(middleTitle, m.middleLines(middleOuter-2), middleOuter, height, m.workspace.Focus() == FocusMiddle)
	previewTitle, previewLines := m.previewContent()
	if m.showMessages {
		previewTitle, previewLines = m.messagesContent(previewOuter-2, height-2)
	}
	preview := pane(previewTitle, previewLines, previewOuter, height, false)

	lines := make([]string, height)
	for index := range lines {
		lines[index] = rail[index] + middle[index] + preview[index]
	}
	return lines
}

func (m *Model) railLines(width int) []string {
	projects := m.workspace.Projects()
	if len(projects) == 0 {
		return []string{styleSecondary.Render("No projects"), styleMuted.Render("press a to add one")}
	}
	selected, _ := m.workspace.SelectedProject()
	focused := m.workspace.Focus() == FocusRail
	lines := make([]string, 0, len(projects))
	for _, project := range projects {
		marker := styleMuted.Render("○")
		if project.Open {
			marker = styleCyan.Render("●")
		}
		live := m.workspace.LiveAgentCount(project.ProjectID)
		count := styleMuted.Render(fmt.Sprint(live))
		if live > 0 {
			count = styleAmber.Render(fmt.Sprint(live))
		}
		if _, flagged := m.workspace.Warning(project.ProjectID); flagged {
			count = styleRose.Render("!") + " " + count
		}
		if m.workspace.IsFrozen(project.ProjectID) {
			count = styleCyan.Render("‖") + " " + count
		}
		isSelected := project.ProjectID == selected.ProjectID
		lines = append(lines, spread(gutter(isSelected, focused)+marker+" "+rowText(project.Name, isSelected, focused), count+" ", width))
	}
	return lines
}

func (m *Model) middleLines(width int) []string {
	focused := m.workspace.Focus() == FocusMiddle
	cursor := m.workspace.SelectedRow()
	rows := m.workspace.AgentRows()

	var lines []string
	if len(rows) == 0 {
		hint := "press s to start one"
		if project, found := m.workspace.SelectedProject(); found && !project.Open {
			hint = "open the project to start agents"
		}
		lines = append(lines, styleSecondary.Render("No agents"), styleMuted.Render(hint))
	}
	for index, row := range rows {
		isSelected := index == cursor
		badge, right := agentBadge(row.Agent)
		indent := ""
		if row.Depth > 0 {
			indent = strings.Repeat("  ", row.Depth-1) + " └ "
		}
		lines = append(lines, spread(gutter(isSelected, focused)+indent+badge+" "+rowText(row.Agent.Name, isSelected, focused), right, width))
	}

	lines = append(lines, "", styleMuted.Render(" Worktrees"))
	worktrees := m.workspace.Worktrees()
	if len(worktrees) == 0 {
		lines = append(lines, styleMuted.Render(" none"))
	}
	for index, worktree := range worktrees {
		isSelected := len(rows)+index == cursor
		lines = append(lines, gutter(isSelected, focused)+styleMuted.Render(worktree.WorktreeID)+" "+rowText(worktree.Branch, isSelected, focused))
	}
	return lines
}

// previewContent is the preview pane's title and the emulated screen, which is as tall as the pane.
func (m *Model) previewContent() (string, []string) {
	agent, found := m.workspace.SelectedAgent()
	if !found || m.preview == nil {
		return "Preview", []string{styleMuted.Render(" " + previewEmpty)}
	}
	return fmt.Sprintf("Preview · %s · %s", agent.Name, statusBadges[agent.Status]), m.preview.Lines()
}

// messagesContent is the messages pane: the selected project's messages with the newest at the bottom.
func (m *Model) messagesContent(width, height int) (string, []string) {
	project, _ := m.workspace.SelectedProject()
	title := fmt.Sprintf("Messages · %s · %d", project.Name, len(m.messages))
	if len(m.messages) == 0 {
		return title, []string{styleMuted.Render(" No messages")}
	}
	var lines []string
	for _, message := range m.messages {
		header := styleMuted.Render(time.UnixMilli(message.SentAtUnixMilli).Format("15:04:05")) + " " +
			styleSecondary.Render(message.SenderName+" → "+message.RecipientName)
		if message.IsReport {
			header += " " + styleMuted.Render("report")
		}
		lines = append(lines, header)
		for _, line := range message.BodyLines(width - 2) {
			lines = append(lines, "  "+line)
		}
	}
	return title, lines[max(len(lines)-height, 0):]
}

// warningText is the persistent rate-limit notice of the status bar, empty while no project is flagged.
func (m *Model) warningText() string {
	warnings := m.workspace.Warnings()
	if len(warnings) == 0 {
		return ""
	}
	name := warnings[0].ProjectID
	for _, project := range m.workspace.Projects() {
		if project.ProjectID == name {
			name = project.Name
		}
	}
	if len(warnings) > 1 {
		return styleRose.Render(fmt.Sprintf("! rate limit hit in %s and %d more", name, len(warnings)-1))
	}
	return styleRose.Render(fmt.Sprintf("! rate limit hit in %s (%d refused) · c clear", name, warnings[0].RefusedCount))
}

func (m *Model) renderStatusBar(width int) string {
	left := styleCyan.Render(fmt.Sprintf(statusOnline, len(m.workspace.Projects())))
	if !m.loaded {
		left = styleMuted.Render(statusPending)
	}
	message := ""
	switch warning := m.warningText(); {
	case m.status.text != "":
		message = " │ " + m.status.render()
	case warning != "":
		message = " │ " + warning
	}
	bar := " " + left + message

	hints := []string{hintMiddle, hintGuardrails, hintShort}
	if m.workspace.Focus() == FocusRail {
		hints[0] = hintRail
	}
	for _, hint := range hints {
		if ansi.StringWidth(bar)+ansi.StringWidth(hint)+2 <= width {
			gap := width - ansi.StringWidth(bar) - ansi.StringWidth(hint) - 1
			return bar + strings.Repeat(" ", gap) + styleMuted.Render(hint)
		}
	}
	return ansi.Truncate(bar, width, "…")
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

func (m *Model) renderPalette() []string {
	width, _ := m.size()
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

func (m *Model) renderForm() []string {
	width, _ := m.size()
	boxWidth := min(overlayWidth, width-2)
	var lines []string
	for index, label := range m.form.Labels() {
		labelStyle := styleSecondary
		if index == m.form.Focused() {
			labelStyle = styleAmberBold
		}
		lines = append(lines, labelStyle.Render(label), m.form.Input(index), "")
	}
	lines = append(lines, styleMuted.Render("tab next field · enter submit · esc cancel"))
	return pane(m.form.Title(), lines, boxWidth, len(lines)+2, true)
}

// pane draws a rounded box with its title in the top border; lines are padded or truncated to the inner width.
func pane(title string, lines []string, width, height int, focused bool) []string {
	border, titleStyle := styleMuted, styleSecondary
	if focused {
		border, titleStyle = styleAmber, styleAmberBold
	}
	inner := max(width-2, 1)
	heading := ansi.Truncate(" "+title+" ", max(inner-1, 1), "…")
	fill := max(inner-1-ansi.StringWidth(heading), 0)

	block := make([]string, 0, height)
	block = append(block, border.Render("╭─")+titleStyle.Render(heading)+border.Render(strings.Repeat("─", fill)+"╮"))
	for index := 0; index < height-2; index++ {
		line := ""
		if index < len(lines) {
			line = lines[index]
		}
		block = append(block, border.Render("│")+fit(line, inner)+border.Render("│"))
	}
	return append(block, border.Render("╰"+strings.Repeat("─", inner)+"╯"))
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

// centre places a block in the middle of a width × height area.
func centre(block []string, width, height int) []string {
	indent := 0
	for _, line := range block {
		indent = max((width-ansi.StringWidth(line))/2, indent)
	}
	top := max((height-len(block))/2, 0)
	area := make([]string, height)
	for index := range area {
		if index >= top && index-top < len(block) {
			area[index] = strings.Repeat(" ", indent) + block[index-top]
		}
	}
	return area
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

// agentBadge is the status word and, for an exited agent, the right-aligned exit code.
func agentBadge(agent AgentDto) (badge, right string) {
	word := fmt.Sprintf("%-6s", statusBadges[agent.Status])
	badge = styleMuted.Render(word)
	switch agent.Status {
	case AgentStatusRunning:
		badge = styleEmerald.Render(word)
	case AgentStatusStarting:
		badge = styleAmber.Render(word)
	case AgentStatusQueued:
		badge = styleAmber.Render(word)
		right = styleMuted.Render(fmt.Sprintf("#%d", agent.QueuePosition)) + " "
	case AgentStatusFrozen:
		badge = styleCyan.Render(word)
	}
	if agent.ExitCode != nil {
		codeStyle := styleMuted
		if *agent.ExitCode != 0 {
			codeStyle = styleRose
		}
		right = codeStyle.Render(fmt.Sprint(*agent.ExitCode)) + " "
	}
	return badge, right
}
