package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
)

const (
	defaultWidth       = 80
	defaultHeight      = 24
	overlayWidth       = 56
	remoteOverlayWidth = 82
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

// topBarLead is the top bar before the page tabs: the name, the current project and whether it is frozen.
func (m *Model) topBarLead() string {
	lead := canvas.OnBar(canvas.StyleAmberBold, " cajex") + canvas.OnBar(canvas.StyleText, "  ")
	project, found := m.window.CurrentProject()
	name := "no project"
	if found {
		name = project.DisplayName()
	}
	lead += canvas.OnBar(canvas.StyleTextBold, name+" ▾")
	if found && m.window.IsFrozen(project.ProjectID) {
		lead += canvas.OnBar(canvas.StyleCyan, " ‖ frozen")
	}
	return lead + canvas.OnBar(canvas.StyleText, "    ")
}

func (m *Model) renderTopBar(width int) string {
	left := m.topBarLead() + m.pages.Tabs()
	project, found := m.window.CurrentProject()
	right := canvas.OnBar(canvas.StyleCyan, fmt.Sprintf("● daemon · %d live ", m.window.LiveAgentCount()))
	if warning, flagged := m.window.Warning(project.ProjectID); found && flagged {
		right = canvas.OnBar(canvas.StyleRose, fmt.Sprintf("! rate limit hit (%d refused) · c clear", warning.RefusedCount)) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	if notice := m.removals.Notice(); notice != "" {
		right = canvas.OnBar(canvas.StyleAmber, notice) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	return ansi.Truncate(left+canvas.OnBar(canvas.StyleText, strings.Repeat(" ", gap))+right, width, "")
}

func (m *Model) renderBottomLine(width int) string {
	hints := BottomHintsVo{Keys: m.pages.Current().KeyHints()}
	switch focus := m.focus(); focus {
	case FocusPalette:
		hints.Keys = hintsPalette
	case FocusProjectSwitcher:
		hints.Keys = hintsProjectSwitcher
	case FocusForm:
		hints.Keys = hintsForm
	case FocusResumeConfirm:
		hints.Keys = hintsResumeConfirm
	case FocusConfirm:
		hints.Keys = hintsConfirm
	case FocusRemoval:
		hints.Keys = hintsRemoval
	case FocusKeyList:
		hints.Keys = hintsClose
	case FocusMessages:
		hints.Keys = hintsClose
		if len(m.messages) > 0 {
			hints.Keys = hintsMessages
		}
	case FocusRemoteSettings:
		hints.Keys = hintsRemoteSettings
	case FocusTyping:
		hints.TypingInto, hints.IsTyping = m.pages.Current().Typing()
	case FocusNavigate, FocusPageInput:
		if policy, hasPolicy := m.pages.Current().(IHintPolicy); hasPolicy {
			hints.Policy = policy.HintPolicy()
		}
		if focus == FocusNavigate {
			hints.Globals = m.scope.GlobalHints()
		}
	}
	return m.bottomLine.View(hints, width)
}

// renderOverlay draws the open overlay over the page lines, leaving the rest of the page visible around it.
func (m *Model) renderOverlay(page []string, width int) []string {
	height := len(page)
	switch m.overlay {
	case overlayPalette:
		return canvas.PlaceOver(page, m.renderPalette(width), width, height, canvas.Centred)
	case overlaySwitcher:
		return canvas.PlaceOver(page, m.renderSwitcher(width), width, height, canvas.Centred)
	case overlayForm:
		return canvas.PlaceOver(page, m.renderForm(width), width, height, canvas.Centred)
	case overlayResumeConfirm:
		return canvas.PlaceOver(page, m.renderResumeConfirm(width), width, height, canvas.Centred)
	case overlayConfirm:
		return canvas.PlaceOver(page, m.renderConfirm(width), width, height, canvas.Centred)
	case overlayRemoval:
		return canvas.PlaceOver(page, m.renderRemoval(width), width, height, canvas.Centred)
	case overlayProgramPicker:
		return canvas.PlaceOver(page, m.renderProgramPicker(width), width, height, canvas.Centred)
	case overlayKeys:
		return canvas.PlaceOver(page, m.renderKeyList(width), width, height, canvas.Centred)
	case overlayMessages:
		return canvas.PlaceOver(page, m.renderMessages(width, height), width, height, canvas.Inset)
	case overlayRemoteSettings:
		pane := m.renderRemoteSettings(width, height)
		x, y := canvas.PlacementOf(pane, width, height, canvas.Centred)
		if m.remoteSelection != nil {
			pane = paintPaneSelection(pane, m.remoteSelection)
		}
		return canvas.PlaceAt(page, pane, x, y)
	}
	return page
}

func (m *Model) renderPalette(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{m.paletteInput.View()}
	matches := m.palette.Matches()
	if len(matches) == 0 {
		lines = append(lines, canvas.StyleMuted.Render(" "+paletteNoMatch))
	}
	group := ""
	for index, action := range matches {
		if action.Group != group {
			group = action.Group
			lines = append(lines, canvas.StyleMuted.Render(group))
		}
		isSelected := index == m.palette.Cursor()
		lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+canvas.RowText(action.Title, isSelected, true), canvas.StyleMuted.Render(action.Key)+" ", boxWidth-2))
	}
	return canvas.Pane(paletteTitle, lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderSwitcher(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{m.switcherInput.View(), ""}
	current, _ := m.window.CurrentProject()
	for index, row := range m.switcher.Rows() {
		isSelected := index == m.switcher.Cursor()
		if row.IsAdd {
			lines = append(lines, canvas.Gutter(isSelected, true)+canvas.RowText("+ Add project", isSelected, true))
			continue
		}
		marker := canvas.StyleMuted.Render("○")
		if row.Project.Open {
			marker = canvas.StyleCyan.Render("●")
		}
		note := ""
		if row.Project.ProjectID == current.ProjectID {
			note = canvas.StyleAmber.Render("current") + " "
		}
		lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+marker+" "+canvas.RowText(row.Project.DisplayName(), isSelected, true), note, boxWidth-2))
	}
	return canvas.Pane("Projects", lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderForm(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	inner := max(boxWidth-2, 1)
	var lines []string
	if description := m.form.Description(); description != "" {
		for _, line := range strings.Split(ansi.Wrap(description, inner, ""), "\n") {
			lines = append(lines, canvas.StyleSecondary.Render(line))
		}
		lines = append(lines, "")
	}
	for index, label := range m.form.Labels() {
		labelStyle := canvas.StyleSecondary
		if index == m.form.Focused() {
			labelStyle = canvas.StyleAmberBold
		}
		lines = append(lines, labelStyle.Render(label), m.form.Input(index), "")
	}
	if notice := m.form.Notice(); notice != "" {
		lines = append(lines, canvas.StyleAmber.Render(notice), "")
	}
	lines = append(lines, renderHints(hintsForm, canvas.StyleTextBold))
	return canvas.Pane(m.form.Title(), lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderResumeConfirm(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	inner := max(boxWidth-2, 1)
	noun := "agents"
	if m.resumeCount == 1 {
		noun = "agent"
	}
	prompt := fmt.Sprintf("Resume %d %s of %s?", m.resumeCount, noun, m.resumeTarget.DisplayName())
	var lines []string
	for _, line := range strings.Split(ansi.Wrap(prompt, inner, ""), "\n") {
		lines = append(lines, canvas.StyleTextBold.Render(line))
	}
	lines = append(lines, "", renderHints(hintsResumeConfirm, canvas.StyleTextBold))
	return canvas.Pane("Resume project", lines, boxWidth, len(lines)+2, true)
}

// renderProgramPicker lists the Agent Programs (installed ones in normal colour with whether their idle agents are
// woken, the others dimmed and marked not
// installed), the Permission Level and what the picker has to say.
func (m *Model) renderProgramPicker(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{}
	for index, program := range m.programPicker.Programs() {
		isSelected := index == m.programPicker.Cursor()
		if program.Installed {
			lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+canvas.RowText(program.DisplayName, isSelected, true),
				canvas.StyleMuted.Render(program.WakeNote())+" ", boxWidth-2))
			continue
		}
		lines = append(lines, canvas.Spread(canvas.Gutter(isSelected, true)+canvas.StyleMuted.Render(program.DisplayName),
			canvas.StyleMuted.Render(pickerNotInstalled)+" ", boxWidth-2))
	}
	lines = append(lines, "", canvas.StyleSecondary.Render("Permission level ")+canvas.StyleAmberBold.Render("‹ "+m.programPicker.LevelText()+" ›"))
	if notice := m.programPicker.Notice(); notice != "" {
		lines = append(lines, canvas.StyleAmber.Render(notice))
	}
	lines = append(lines, "", renderHints(hintsProgramPicker, canvas.StyleTextBold))
	return canvas.Pane("Start agent", lines, boxWidth, len(lines)+2, true)
}

func (m *Model) renderConfirm(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	question := ""
	title := "Confirm"
	if m.confirm != nil {
		title = m.confirm.Title()
		question = m.confirm.Question()
	}
	wrapped := strings.Split(ansi.Wrap(question, max(boxWidth-4, 1), ""), "\n")
	lines := make([]string, 0, len(wrapped)+2)
	for _, line := range wrapped {
		lines = append(lines, " "+canvas.StyleText.Render(line))
	}
	lines = append(lines, "", " "+renderHints(hintsConfirm, canvas.StyleTextBold))
	return canvas.Pane(title, lines, boxWidth, len(lines)+2, true)
}

// renderRemoval asks about one worktree removal: who asks, what is lost and what goes. Every line keeps to its rows, a
// longer one ends in "…".
func (m *Model) renderRemoval(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	inner := max(boxWidth-4, 1)
	var lines []string
	for _, line := range m.removals.Lines() {
		style := canvas.StyleText
		if line.isLoss {
			style = canvas.StyleRose
		}
		for _, row := range strings.Split(ansi.Hardwrap(ansi.Truncate(line.text, inner*line.rows, "…"), inner, true), "\n") {
			lines = append(lines, " "+style.Render(row))
		}
	}
	lines = append(lines, "", " "+renderHints(hintsRemoval, canvas.StyleTextBold))
	return canvas.Pane("Remove worktree?", lines, boxWidth, len(lines)+2, true)
}

// removalFits reports whether the whole question is on screen.
func (m *Model) removalFits() bool {
	return m.width >= overlayWidth && len(m.renderRemoval(m.width)) <= m.height-chromeHeight
}

func (m *Model) renderKeyList(width int) []string {
	boxWidth := min(overlayWidth, width-2)
	lines := []string{canvas.StyleMuted.Render(strings.ToUpper(m.pages.Current().Title()) + " PAGE")}
	for _, hint := range m.pages.Current().HelpKeys() {
		lines = append(lines, " "+canvas.StyleAmberBold.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	lines = append(lines, "", canvas.StyleMuted.Render("EVERYWHERE"))
	for _, hint := range m.scope.HelpGlobalHints() {
		lines = append(lines, " "+canvas.StyleTextBold.Render(hint.Key)+canvas.StyleSecondary.Render(" "+hint.Label))
	}
	return canvas.Pane("Keys", lines, boxWidth, len(lines)+2, true)
}

// renderMessages is the project's messages as a panel over the page, highlighting the selected message.
func (m *Model) renderMessages(width, height int) []string {
	boxWidth, boxHeight := max(width-4, 3), max(height-2, 3)
	project, _ := m.window.CurrentProject()
	title := fmt.Sprintf("Messages · %s · %d", project.DisplayName(), len(m.messages))
	if len(m.messages) == 0 {
		return canvas.Pane(title, []string{canvas.StyleMuted.Render(" No messages")}, boxWidth, boxHeight, true)
	}
	var lines []string
	selectedStart, selectedEnd := 0, 0
	for index, message := range m.messages {
		isSelected := index == m.messageCursor
		startLine := len(lines)
		header := canvas.Gutter(isSelected, true) +
			canvas.StyleMuted.Render(time.UnixMilli(message.SentAtUnixMilli).Format("15:04:05")) + " " +
			canvas.RowText(message.SenderDisplayName()+" → "+message.RecipientDisplayName(), isSelected, true)
		if message.Kind != "" {
			header += " " + canvas.StyleMuted.Render(message.Kind)
		}
		lines = append(lines, header)
		for _, line := range message.BodyLines(boxWidth - 4) {
			lines = append(lines, "  "+line)
		}
		if isSelected {
			selectedStart, selectedEnd = startLine, len(lines)
		}
	}
	visible := max(boxHeight-2, 1)
	start := max(len(lines)-visible, 0)
	if selectedStart < start {
		start = selectedStart
	} else if selectedEnd > start+visible {
		start = max(selectedEnd-visible, 0)
	}
	end := min(start+visible, len(lines))
	return canvas.Pane(title, lines[start:end], boxWidth, boxHeight, true)
}

// renderRemoteSettings draws the pop-up over a page of the given height; the QR code of the pairing URI is part of it
// only when the whole pop-up still fits that height.
func (m *Model) renderRemoteSettings(width, height int) []string {
	boxWidth := min(remoteOverlayWidth, max(width-2, 24))
	inner := max(boxWidth-2, 1)
	rs := m.remoteSettings
	if rs == nil {
		return canvas.Pane("Remote Access", []string{canvas.StyleMuted.Render(" Loading…")}, boxWidth, 4, true)
	}
	now := m.cfg.Clock()
	status := rs.Status()

	var pill string
	switch {
	case rs.Busy():
		pill = canvas.StyleAmberBold.Render("[ " + rs.BusyLabel() + " ]")
	case status.Enabled:
		pill = canvas.StyleEmerald.Bold(true).Render("[ ON ]")
	default:
		pill = canvas.StyleMuted.Render("[ OFF ]")
	}

	lines := []string{
		canvas.Spread(
			canvas.Gutter(rs.OnToggle(), true)+canvas.RowText("Tailscale Remote Access", rs.OnToggle(), true),
			pill+" ",
			inner,
		),
		"",
	}

	qrAt := -1
	if status.Enabled {
		endpoint := status.DisplayEndpoint()
		authURL := status.DisplayAuthURL()
		switch {
		case endpoint != "":
			lines = append(lines, " "+canvas.StyleSecondary.Render("Endpoint  ")+canvas.StyleCyan.Render(endpoint))
		case authURL != "":
			lines = append(lines, " "+canvas.StyleSecondary.Render("Login URL ")+canvas.StyleAmber.Render(authURL))
		default:
			lines = append(lines, " "+canvas.StyleSecondary.Render("Status    ")+canvas.StyleMuted.Render("connecting to tailnet…"))
		}
		if endpoint != "" && authURL != "" {
			lines = append(lines, " "+canvas.StyleSecondary.Render("Login URL ")+canvas.StyleAmber.Render(authURL))
		}

		if code, ok := rs.PairingCode(); ok {
			countdown := rs.CountdownText(now)
			lines = append(lines, " "+canvas.StyleSecondary.Render("Pair Code ")+
				canvas.StyleAmberBold.Render(code.DisplayCode())+"  "+
				canvas.StyleMuted.Render("("+countdown+")"))
		} else {
			lines = append(lines, " "+canvas.StyleSecondary.Render("Pair Code ")+canvas.StyleMuted.Render("generating…"))
		}
		if endpoint != "" {
			qrAt = len(lines)
		}
	} else {
		lines = append(lines, " "+canvas.StyleMuted.Render("Press Space or Enter to turn Tailscale remote access ON."))
	}

	if notice := rs.Notice(); notice != "" {
		var sanitizer terminaltext.TerminalTextSanitizer
		lines = append(lines, "", " "+canvas.StyleRose.Render("✗ "+sanitizer.SanitizeLine(notice)))
	}

	devices := rs.Devices()
	lines = append(lines, "", " "+canvas.StyleMuted.Render(fmt.Sprintf("PAIRED DEVICES (%d)", len(devices))))
	if len(devices) == 0 {
		lines = append(lines, "  "+canvas.StyleMuted.Render("No paired devices"))
	} else {
		for index, device := range devices {
			isSelected := !rs.OnToggle() && index == rs.DeviceCursor()
			left := canvas.Gutter(isSelected, true) + canvas.RowText(device.DisplayName(), isSelected, true)
			if platform := device.DisplayPlatform(); platform != "" {
				left += " " + canvas.StyleMuted.Render("("+platform+")")
			}
			timeLabel := "paired " + rs.FormatDeviceTime(device.PairedAtUnixMilli)
			if device.LastSeenAtUnixMilli > 0 && device.LastSeenAtUnixMilli != device.PairedAtUnixMilli {
				timeLabel = "seen " + rs.FormatDeviceTime(device.LastSeenAtUnixMilli)
			}
			lines = append(lines, canvas.Spread(left, canvas.StyleMuted.Render(timeLabel)+" ", inner))
		}
	}

	lines = append(lines, "", " "+renderHints(hintsRemoteSettings, canvas.StyleTextBold))
	if qrAt >= 0 {
		lines = slices.Insert(lines, qrAt, m.renderPairingQR(rs.PairingURI(), len(lines), inner, height)...)
	}
	return canvas.Pane("Remote Access (Tailscale)", lines, boxWidth, len(lines)+2, true)
}
