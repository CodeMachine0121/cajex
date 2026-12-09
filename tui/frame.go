package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	refreshTimeout = 2 * time.Second
	actionTimeout  = 5 * time.Second
	statusLifetime = 5 * time.Second
	defaultProgram = "claude"
	// chromeHeight is the top bar and the bottom line: everything of the window that is not the page.
	chromeHeight = 2
	// topBarHeight is the rows above the page.
	topBarHeight = 1
)

// Messages handled by Model.Update. Pages talk upwards to the frame only through the last five.
type (
	tickMsg     struct{}
	snapshotMsg struct {
		snapshot WorkspaceSnapshotDto
		messages []MessageDto
	}
	refreshFailedMsg    struct{ err error }
	actionDoneMsg       struct{ text string }
	actionFailedMsg     struct{ err error }
	statusExpiredMsg    struct{ sequence int }
	workspaceChangedMsg struct{}
	pageSwitchMsg       struct {
		page   int // 1-based
		target PageTargetVo
	}
	frameActionMsg struct{ id string }
	statusMsg      struct {
		text  string
		level statusLevel
	}
	typingEndedMsg   struct{ name, reason string }
	mergeWorktreeMsg struct{ worktreeID string }
)

type statusLevel int

const (
	levelSuccess statusLevel = iota
	levelWarning
	levelError
)

type statusVo struct {
	text  string
	level statusLevel
}

// render paints the status as one line. The text can carry file names from git and error text from the Daemon, so
// everything a terminal would act on (clipboard writes, cursor moves, line breaks) is removed first.
func (s statusVo) render() string {
	text := sanitizer.SanitizeLine(s.text)
	switch s.level {
	case levelSuccess:
		return styleEmerald.Render("✓ " + text)
	case levelError:
		return styleRose.Render("✗ " + text)
	default:
		return styleAmber.Render(text)
	}
}

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayPalette
	overlaySwitcher
	overlayForm
	overlayKeys
	overlayMessages
)

// Model is the window's frame: top bar, the page, the bottom line, overlays and key routing. It only routes: the rules
// live in the domain structs and the pages.
type Model struct {
	cfg       Config
	workspace *WorkspaceDomain
	scope     KeyScopeDomain
	palette   *PaletteDomain
	pages     []IPage
	current   int

	overlay       overlayKind
	paletteInput  textinput.Model
	switcher      *ProjectSwitcherDomain
	switcherInput textinput.Model
	form          *FormDomain
	formAction    string
	messages      []MessageDto

	width, height int
	loaded        bool
	away          bool
	refreshing    bool
	refreshQueued bool
	tickPending   bool
	status        statusVo
	statusSeq     int
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.refresh(), tea.RequestWindowSize, m.page().Show(PageTargetVo{}))
}

func (m *Model) page() IPage { return m.pages[m.current] }

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, m.broadcast(tea.WindowSizeMsg{Width: msg.Width, Height: max(msg.Height-chromeHeight, 1)})
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	case tea.PasteMsg:
		return m, m.handlePaste(msg)
	case tea.MouseClickMsg:
		return m, m.handleClick(msg)
	case tea.MouseWheelMsg:
		return m, m.handleWheel(msg)
	case tea.MouseMotionMsg:
		return m, m.handleMotion(msg)
	case tea.MouseReleaseMsg:
		return m, m.handleRelease(msg)
	case tickMsg:
		m.tickPending = false
		return m, m.refresh()
	case snapshotMsg:
		m.refreshing, m.away, m.loaded = false, false, true
		m.workspace.Apply(msg.snapshot)
		m.messages = msg.messages
		return m, tea.Batch(m.afterRefresh(), m.broadcast(workspaceChangedMsg{}))
	case refreshFailedMsg:
		m.refreshing, m.loaded = false, true
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			m.away = true
			return m, tea.Batch(m.afterRefresh(), m.stopTyping())
		}
		return m, tea.Batch(m.afterRefresh(), m.setStatus(msg.err.Error(), levelError))
	case actionDoneMsg:
		return m, tea.Batch(m.setStatus(msg.text, levelSuccess), m.refresh())
	case actionFailedMsg:
		reason := msg.err.Error()
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			reason = ErrDaemonUnreachable.Error()
		}
		return m, tea.Batch(m.setStatus(reason, levelError), m.refresh())
	case statusExpiredMsg:
		if msg.sequence == m.statusSeq {
			m.status = statusVo{}
		}
		return m, nil
	case statusMsg:
		return m, m.setStatus(msg.text, msg.level)
	case typingEndedMsg:
		return m, m.setStatus(msg.name+" "+msg.reason, levelWarning)
	case pageSwitchMsg:
		return m, m.switchPage(msg.page-1, msg.target)
	case frameActionMsg:
		return m, m.runAction(msg.id)
	case mergeWorktreeMsg:
		return m, m.merge(msg.worktreeID)
	}
	return m, m.broadcast(msg)
}

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	if page, typesIntoTerminal := m.page().(ITextCursor); typesIntoTerminal && m.overlay == overlayNone && !m.away {
		if position, shown := page.TextCursor(); shown {
			view.Cursor = tea.NewCursor(position.Column, position.Row+topBarHeight)
		}
	}
	return view
}

// broadcast hands a message to every page: the one on screen and the ones that keep their state while hidden.
func (m *Model) broadcast(msg tea.Msg) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.pages))
	for _, page := range m.pages {
		cmds = append(cmds, page.Update(msg))
	}
	return tea.Batch(cmds...)
}

func (m *Model) stopTyping() tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(m.pages))
	for _, page := range m.pages {
		cmds = append(cmds, page.StopTyping())
	}
	return tea.Batch(cmds...)
}

// refresh asks the Daemon for a snapshot; while one is in flight the next one is queued instead.
func (m *Model) refresh() tea.Cmd {
	if m.refreshing {
		m.refreshQueued = true
		return nil
	}
	m.refreshing = true
	project, found := m.workspace.CurrentProject()
	repositoryPath, messagesOf := "", ""
	if found {
		repositoryPath = project.RootPath
		if m.overlay == overlayMessages {
			messagesOf = project.ProjectID
		}
	}
	daemon := m.cfg.DaemonProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		defer cancel()
		snapshot, err := daemon.Snapshot(ctx, repositoryPath)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		if messagesOf == "" {
			return snapshotMsg{snapshot: snapshot}
		}
		messages, err := daemon.ListMessages(ctx, messagesOf)
		if err != nil {
			return refreshFailedMsg{err: err}
		}
		return snapshotMsg{snapshot: snapshot, messages: messages}
	}
}

// afterRefresh runs a queued refresh at once, otherwise makes sure the next tick is scheduled.
func (m *Model) afterRefresh() tea.Cmd {
	if m.refreshQueued {
		m.refreshQueued = false
		return m.refresh()
	}
	if m.tickPending {
		return nil
	}
	m.tickPending = true
	interval := m.cfg.RefreshInterval
	if m.away {
		interval = m.cfg.RetryInterval
	}
	return tea.Tick(interval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *Model) setStatus(text string, level statusLevel) tea.Cmd {
	m.statusSeq++
	m.status = statusVo{text: text, level: level}
	sequence := m.statusSeq
	return tea.Tick(statusLifetime, func(time.Time) tea.Msg { return statusExpiredMsg{sequence: sequence} })
}

// focus is the one place that gets the next key.
func (m *Model) focus() FocusVo {
	switch {
	case m.away:
		return FocusAway
	case m.overlay == overlayPalette:
		return FocusPalette
	case m.overlay == overlaySwitcher:
		return FocusProjectSwitcher
	case m.overlay == overlayForm:
		return FocusForm
	case m.overlay == overlayKeys:
		return FocusKeyList
	case m.overlay == overlayMessages:
		return FocusMessages
	}
	if _, typing := m.page().Typing(); typing {
		return FocusTyping
	}
	if capturing, isCapturing := m.page().(IInputCapture); isCapturing && capturing.CapturesInput() {
		return FocusPageInput
	}
	return FocusNavigate
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	target := m.scope.Resolve(m.focus(), msg)
	switch target.Kind {
	case TargetPage:
		return m.switchPage(target.Page-1, PageTargetVo{})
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
	for index, page := range m.pages {
		width := ansi.StringWidth(fmt.Sprintf(pageTabFormat, index+1, page.Title()))
		if click.X >= column && click.X < column+width {
			return m.switchPage(index, PageTargetVo{})
		}
		column += width + len(pageTabGap)
	}
	return nil
}

// handleMotion hands a drag to the page wherever the pointer is, in the page's own cells: past the page's edges a
// selection keeps scrolling.
func (m *Model) handleMotion(motion tea.MouseMotionMsg) tea.Cmd {
	page, points := m.page().(IMousePointer)
	if !points {
		return nil
	}
	motion.Y -= topBarHeight
	return page.HandleMouseMotion(motion)
}

// handleRelease hands a released button to the page, wherever the pointer is, so a drag always ends.
func (m *Model) handleRelease(release tea.MouseReleaseMsg) tea.Cmd {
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

// switchPage shows another page; an open overlay closes, typing ends (the agent keeps running).
func (m *Model) switchPage(index int, target PageTargetVo) tea.Cmd {
	if index < 0 || index >= len(m.pages) {
		return nil
	}
	m.overlay = overlayNone
	hide := m.page().Hide()
	m.current = index
	return tea.Batch(hide, m.page().Show(target))
}

func (m *Model) runGlobal(action string) tea.Cmd {
	switch action {
	case GlobalPalette:
		m.overlay = overlayPalette
		m.paletteInput = textinput.New()
		m.paletteInput.Focus()
		m.palette.Filter("")
	case GlobalProjects:
		return m.runAction(ActionSwitchProject)
	case GlobalKeys:
		return m.runAction(ActionShowKeys)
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
	case overlayKeys:
		if key == "esc" {
			m.overlay = overlayNone
		}
	case overlayMessages:
		if key == "esc" || key == "v" {
			m.overlay = overlayNone
		}
	}
	return nil
}

// chooseProject makes the chosen project current, opening it first when it is closed.
func (m *Model) chooseProject(row SwitcherRowVo) tea.Cmd {
	m.overlay = overlayNone
	if row.IsAdd {
		return m.runAction(ActionAddProject)
	}
	m.workspace.SetCurrentProject(row.Project.ProjectID)
	m.messages = nil
	changed := m.broadcast(workspaceChangedMsg{})
	if row.Project.Open {
		return tea.Batch(changed, m.refresh())
	}
	daemon, project := m.cfg.DaemonProxy, row.Project
	return tea.Batch(changed, m.call("opened project "+project.DisplayName(), func(ctx context.Context) error { return daemon.OpenProject(ctx, project.ProjectID) }))
}

func (m *Model) submitForm() tea.Cmd {
	values, action := m.form.Values(), m.formAction
	m.overlay = overlayNone
	daemon := m.cfg.DaemonProxy
	if action == ActionAddProject {
		request := RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
		return m.call("added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
	}

	program := strings.Fields(values[1])
	if len(program) == 0 {
		program = []string{defaultProgram}
	}
	project, _ := m.workspace.CurrentProject()
	request := StartAgentDto{ProjectID: project.ProjectID, WorkingDirectory: strings.TrimSpace(values[0]), Command: program[0], Args: program[1:]}
	return m.call("started agent "+program[0], func(ctx context.Context) error { return daemon.StartAgent(ctx, request) })
}

// runAction is the one handler behind every key and every palette entry, so availability checks are shared. Actions on
// what the page has focused go to the page.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.DaemonProxy
	project, _ := m.workspace.CurrentProject()

	switch id {
	case ActionAddProject:
		m.formAction = id
		m.overlay = overlayForm
		m.form = NewFormDomain("Add project", []FormFieldVo{
			{Label: "Folder", Placeholder: "path to a git repository"},
			{Label: "Name", Placeholder: "optional"},
		})
	case ActionSwitchProject:
		m.overlay = overlaySwitcher
		m.switcherInput = textinput.New()
		m.switcherInput.Prompt = ""
		m.switcherInput.Placeholder = "find a project"
		m.switcherInput.Focus()
		m.switcher = NewProjectSwitcherDomain(m.workspace.Projects(), project.ProjectID)
	case ActionCloseProject:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		if !project.Open {
			return m.setStatus("project is already closed", levelWarning)
		}
		return m.call("closed project "+project.DisplayName(), func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case ActionStartAgent:
		if err := m.workspace.CanStartAgent(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		m.formAction = id
		m.overlay = overlayForm
		m.form = NewFormDomain("Start agent", []FormFieldVo{
			{Label: "Folder", Value: project.RootPath},
			{Label: "Program", Value: defaultProgram},
		})
	case ActionStopAgent, ActionZoom, ActionReviewChanges, ActionMergeWorktree:
		cmd, handled := m.page().RunAction(id)
		if !handled {
			return m.setStatus("open the Agents page first", levelWarning)
		}
		return cmd
	case ActionFreezeProject, ActionThawProject, ActionClearWarning:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		switch {
		case id == ActionFreezeProject && !m.workspace.IsFrozen(project.ProjectID):
			return m.call("froze "+project.DisplayName(), func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
		case id == ActionClearWarning:
			return m.call("cleared warning of "+project.DisplayName(), func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
		}
		return m.call("thawed "+project.DisplayName(), func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
	case ActionFreezeAll:
		return m.call("froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case ActionThawAll:
		return m.call("thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case ActionShowMessages:
		if m.overlay == overlayMessages {
			m.overlay = overlayNone
			return nil
		}
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		m.overlay = overlayMessages
		m.messages = nil
		return m.refresh()
	case ActionShowKeys:
		if m.overlay == overlayKeys {
			m.overlay = overlayNone
			return nil
		}
		m.overlay = overlayKeys
	case ActionRefresh:
		return m.refresh()
	case ActionQuit:
		return m.quit()
	}
	return nil
}

// call runs one Daemon change off the update loop and reports it as a status message.
func (m *Model) call(done string, change func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()
		if err := change(ctx); err != nil {
			return actionFailedMsg{err: err}
		}
		return actionDoneMsg{text: done}
	}
}

func (m *Model) merge(worktreeID string) tea.Cmd {
	if !m.cfg.MergeEnabled {
		return m.setStatus("merge is not available yet", levelWarning)
	}
	commands := m.cfg.CommandProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*actionTimeout)
		defer cancel()
		result, err := commands.Merge(ctx, worktreeID)
		if err != nil {
			return actionFailedMsg{err: fmt.Errorf("merge %s failed: %w", worktreeID, err)}
		}
		if !result.Succeeded {
			return actionFailedMsg{err: fmt.Errorf("merge %s failed: %s", worktreeID, result.Message)}
		}
		text := "merge " + worktreeID + " succeeded"
		if result.Message != "" {
			text += ": " + result.Message
		}
		return actionDoneMsg{text: text}
	}
}

// quit releases what the pages hold (streams, emulators) and ends the program.
func (m *Model) quit() tea.Cmd {
	for _, page := range m.pages {
		if closer, ok := page.(interface{ Close() }); ok {
			closer.Close()
		}
	}
	return tea.Quit
}
