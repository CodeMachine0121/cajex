package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

const (
	refreshTimeout = 2 * time.Second
	actionTimeout  = 5 * time.Second
	statusLifetime = 5 * time.Second
	streamBuffer   = 64
	defaultProgram = "claude"
)

// Messages handled by Model.Update.
type (
	tickMsg     struct{}
	snapshotMsg struct {
		snapshot WorkspaceSnapshotDto
		messages []MessageDto
	}
	refreshFailedMsg struct{ err error }
	outputMsg        struct {
		generation int
		data       []byte
	}
	streamEndedMsg   struct{ generation int }
	actionDoneMsg    struct{ text string }
	actionFailedMsg  struct{ err error }
	statusExpiredMsg struct{ sequence int }
	attachDoneMsg    struct{ err error }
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

func (s statusVo) render() string {
	switch s.level {
	case levelSuccess:
		return styleEmerald.Render("✓ " + s.text)
	case levelError:
		return styleRose.Render("✗ " + s.text)
	default:
		return styleAmber.Render(s.text)
	}
}

// Model is the Bubble Tea model of the window. It only routes messages: the rules live in the domain structs.
type Model struct {
	cfg       Config
	workspace *WorkspaceDomain
	palette   *PaletteDomain

	paletteInput textinput.Model
	paletteOpen  bool
	form         *FormDomain
	formAction   string

	preview          *PreviewDomain
	streamCancel     context.CancelFunc
	streamChannel    chan []byte
	streamGeneration int
	streamEnded      bool

	// showMessages switches the right-hand pane from the agent preview to the project's messages.
	showMessages bool
	messages     []MessageDto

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
	return tea.Batch(m.refresh(), tea.RequestWindowSize)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.preview != nil {
			m.preview.Resize(m.previewInner())
		}
		return m, nil
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	case tickMsg:
		m.tickPending = false
		return m, m.refresh()
	case snapshotMsg:
		m.refreshing, m.away, m.loaded = false, false, true
		m.workspace.Apply(msg.snapshot)
		m.messages = msg.messages
		return m, tea.Batch(m.afterRefresh(), m.syncPreview())
	case refreshFailedMsg:
		m.refreshing, m.loaded = false, true
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			m.away = true
		} else {
			return m, tea.Batch(m.afterRefresh(), m.setStatus(msg.err.Error(), levelError))
		}
		return m, m.afterRefresh()
	case outputMsg:
		if msg.generation != m.streamGeneration || m.preview == nil {
			return m, nil
		}
		m.preview.Write(msg.data)
		return m, waitForOutput(msg.generation, m.streamChannel)
	case streamEndedMsg:
		if msg.generation == m.streamGeneration {
			m.streamEnded = true
		}
		return m, nil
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
	case attachDoneMsg:
		m.streamEnded = true
		if msg.err != nil {
			return m, tea.Batch(m.setStatus(msg.err.Error(), levelError), m.refresh())
		}
		return m, m.refresh()
	}
	return m, nil
}

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	return view
}

// refresh asks the Daemon for a snapshot; while one is in flight the next one is queued instead.
func (m *Model) refresh() tea.Cmd {
	if m.refreshing {
		m.refreshQueued = true
		return nil
	}
	m.refreshing = true
	repositoryPath := ""
	if project, found := m.workspace.SelectedProject(); found {
		repositoryPath = project.RootPath
	}
	daemon := m.cfg.DaemonProxy
	messagesOf := ""
	if project, found := m.workspace.SelectedProject(); found && m.showMessages {
		messagesOf = project.ProjectID
	}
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

// syncPreview points the preview at the selected agent, starting a fresh stream when the agent changed or the
// stream of a live agent ended.
func (m *Model) syncPreview() tea.Cmd {
	agent, found := m.workspace.SelectedAgent()
	if !found {
		m.stopStream()
		return nil
	}
	if m.preview != nil && m.preview.AgentID() == agent.AgentID && (!m.streamEnded || agent.Status == AgentStatusExited) {
		return nil
	}
	m.stopStream()
	width, height := m.previewInner()
	m.preview = NewPreviewDomain(agent.AgentID, width, height)
	m.streamGeneration++
	m.streamEnded = false
	ctx, cancel := context.WithCancel(context.Background())
	m.streamCancel = cancel
	channel := make(chan []byte, streamBuffer)
	m.streamChannel = channel
	generation, daemon := m.streamGeneration, m.cfg.DaemonProxy
	return func() tea.Msg {
		go pumpOutput(ctx, daemon, agent.AgentID, channel)
		return waitForOutput(generation, channel)()
	}
}

func (m *Model) stopStream() {
	if m.streamCancel != nil {
		m.streamCancel()
		m.streamCancel = nil
	}
	if m.preview != nil {
		m.preview.Close()
		m.preview = nil
	}
}

// pumpOutput copies one agent's output into the channel until the stream ends or ctx is cancelled, then closes it.
func pumpOutput(ctx context.Context, daemon IDaemonProxy, agentID string, channel chan<- []byte) {
	defer close(channel)
	_ = daemon.StreamOutput(ctx, agentID, func(data []byte) {
		select {
		case channel <- slices.Clone(data):
		case <-ctx.Done():
		}
	})
}

// waitForOutput blocks for the next chunk, then takes everything already queued so a burst is one message.
func waitForOutput(generation int, channel chan []byte) tea.Cmd {
	return func() tea.Msg {
		data, open := <-channel
		if !open {
			return streamEndedMsg{generation: generation}
		}
		for {
			select {
			case more, stillOpen := <-channel:
				if !stillOpen {
					return outputMsg{generation: generation, data: data}
				}
				data = append(data, more...)
			default:
				return outputMsg{generation: generation, data: data}
			}
		}
	}
}

func (m *Model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	switch {
	case key == "ctrl+c":
		return m.quit()
	case m.away:
		switch key {
		case "r":
			return m.refresh()
		case "q":
			return m.quit()
		}
		return nil
	case m.form != nil:
		return m.handleFormKey(msg)
	case m.paletteOpen:
		return m.handlePaletteKey(msg)
	}

	switch key {
	case "tab", "shift+tab":
		m.workspace.ToggleFocus()
	case "up", "k":
		return m.move(-1)
	case "down", "j":
		return m.move(1)
	case "ctrl+k":
		m.paletteOpen = true
		m.paletteInput = textinput.New()
		m.paletteInput.Focus()
		m.palette.Filter("")
	case "a":
		return m.runAction(ActionAddProject)
	case "o":
		if project, found := m.workspace.SelectedProject(); found && project.Open {
			return m.runAction(ActionCloseProject)
		}
		return m.runAction(ActionOpenProject)
	case "s":
		return m.runAction(ActionStartAgent)
	case "x":
		return m.runAction(ActionStopAgent)
	case "enter", "m":
		if m.workspace.Focus() != FocusMiddle {
			return nil
		}
		if key == "enter" {
			return m.runAction(ActionAttachAgent)
		}
		return m.runAction(ActionMergeWorktree)
	case "f":
		if project, found := m.workspace.SelectedProject(); found && m.workspace.IsFrozen(project.ProjectID) {
			return m.runAction(ActionThawProject)
		}
		return m.runAction(ActionFreezeProject)
	case "F", "shift+f":
		return m.runAction(ActionFreezeAll)
	case "v":
		return m.runAction(ActionShowMessages)
	case "c":
		return m.runAction(ActionClearWarning)
	case "r":
		return m.runAction(ActionRefresh)
	case "q":
		return m.runAction(ActionQuit)
	}
	return nil
}

func (m *Model) move(delta int) tea.Cmd {
	if m.workspace.Focus() == FocusRail {
		m.workspace.MoveProject(delta)
		m.messages = nil
		return tea.Batch(m.refresh(), m.syncPreview())
	}
	m.workspace.MoveRow(delta)
	return m.syncPreview()
}

func (m *Model) handlePaletteKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.paletteOpen = false
	case "up":
		m.palette.Move(-1)
	case "down":
		m.palette.Move(1)
	case "enter":
		action, chosen := m.palette.Chosen()
		m.paletteOpen = false
		if chosen {
			return m.runAction(action.ID)
		}
	default:
		m.paletteInput, _ = m.paletteInput.Update(msg)
		m.palette.Filter(m.paletteInput.Value())
	}
	return nil
}

func (m *Model) handleFormKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case "esc":
		m.form = nil
	case "tab":
		m.form.Next()
	case "shift+tab":
		m.form.Previous()
	case "enter":
		return m.submitForm()
	default:
		m.form.Press(msg)
	}
	return nil
}

func (m *Model) submitForm() tea.Cmd {
	values, action := m.form.Values(), m.formAction
	m.form = nil
	daemon := m.cfg.DaemonProxy
	if action == ActionAddProject {
		request := RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
		return m.call("added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
	}

	program := strings.Fields(values[1])
	if len(program) == 0 {
		program = []string{defaultProgram}
	}
	project, _ := m.workspace.SelectedProject()
	request := StartAgentDto{ProjectID: project.ProjectID, WorkingDirectory: strings.TrimSpace(values[0]), Command: program[0], Args: program[1:]}
	return m.call("started agent "+program[0], func(ctx context.Context) error { return daemon.StartAgent(ctx, request) })
}

// runAction is the one handler behind every key and every palette entry, so availability checks are shared.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.DaemonProxy
	project, _ := m.workspace.SelectedProject()
	agent, _ := m.workspace.SelectedAgent()
	worktree, _ := m.workspace.SelectedWorktree()

	switch id {
	case ActionAddProject:
		m.formAction = id
		m.form = NewFormDomain("Add project", []FormFieldVo{
			{Label: "Folder", Placeholder: "path to a git repository"},
			{Label: "Name", Placeholder: "optional"},
		})
	case ActionOpenProject, ActionCloseProject:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		if opening := id == ActionOpenProject; project.Open == opening {
			state := map[bool]string{true: "open", false: "closed"}[opening]
			return m.setStatus("project is already "+state, levelWarning)
		}
		if id == ActionOpenProject {
			return m.call("opened project "+project.Name, func(ctx context.Context) error { return daemon.OpenProject(ctx, project.ProjectID) })
		}
		return m.call("closed project "+project.Name, func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case ActionStartAgent:
		if err := m.workspace.CanStartAgent(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		m.formAction = id
		m.form = NewFormDomain("Start agent", []FormFieldVo{
			{Label: "Folder", Value: project.RootPath},
			{Label: "Program", Value: defaultProgram},
		})
	case ActionStopAgent:
		if err := m.workspace.CanStopAgent(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		return m.call("stopped agent "+agent.Name, func(ctx context.Context) error { return daemon.StopAgent(ctx, agent.AgentID) })
	case ActionAttachAgent:
		if err := m.workspace.CanAttach(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		if !m.cfg.AttachEnabled {
			return m.setStatus("attach is not available yet", levelWarning)
		}
		return tea.ExecProcess(m.cfg.CommandProxy.AttachCommand(agent.AgentID), func(err error) tea.Msg { return attachDoneMsg{err: err} })
	case ActionMergeWorktree:
		if err := m.workspace.CanMerge(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		if !m.cfg.MergeEnabled {
			return m.setStatus("merge is not available yet", levelWarning)
		}
		return m.merge(worktree.WorktreeID)
	case ActionFreezeProject, ActionThawProject, ActionClearWarning:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		switch id {
		case ActionFreezeProject:
			return m.call("froze "+project.Name, func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
		case ActionThawProject:
			return m.call("thawed "+project.Name, func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
		}
		return m.call("cleared warning of "+project.Name, func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
	case ActionFreezeAll:
		return m.call("froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case ActionThawAll:
		return m.call("thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case ActionShowMessages:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), levelWarning)
		}
		m.showMessages = !m.showMessages
		m.messages = nil
		return m.refresh()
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

func (m *Model) quit() tea.Cmd {
	m.stopStream()
	return tea.Quit
}
