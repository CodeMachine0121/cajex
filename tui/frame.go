package tui

import (
	"errors"
	"sync/atomic"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	refreshTimeout = 2 * time.Second
	statusLifetime = 5 * time.Second
	// mergeTimeout is how long a merge may take: git rewrites the base branch, which can take a while in a big repository.
	mergeTimeout = 25 * time.Second
	// closeBoardTimeout allows stopping stubborn agents in parallel (stopGracePeriod + drain) without timing out early.
	closeBoardTimeout = 15 * time.Second
	// remoteToggleTimeout bounds starting/stopping the embedded Tailscale node at runtime.
	remoteToggleTimeout = 15 * time.Second
	// resumeTimeout bounds resuming all interrupted agents of a project.
	resumeTimeout = 15 * time.Second
	// chromeHeight is the top bar and the bottom line: everything of the window that is not the page.
	chromeHeight = 2
	// topBarHeight is the rows above the page.
	topBarHeight = 1
)

// Messages the frame sends itself; pages talk upwards to the frame through the messages of package page.
type (
	tickMsg struct{}
	// programsLoadedMsg carries the Agent Programs the picker shows.
	programsLoadedMsg struct {
		programs []window.AgentProgramDto
	}
	boardOpenedMsg struct {
		board window.BoardDto
	}
	snapshotMsg struct {
		snapshot window.WindowSnapshotDto
		messages []window.MessageDto
	}
	refreshFailedMsg struct{ err error }
	statusExpiredMsg struct{ sequence int }
	projectOpenedMsg struct {
		project        window.ProjectDto
		explicitResume bool
	}
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayPalette
	overlaySwitcher
	overlayForm
	overlayResumeConfirm
	overlayConfirm
	overlayRemoval
	overlayKeys
	overlayMessages
	overlayProgramPicker
	overlayRemoteSettings
)

// Model is the window's frame: top bar, the page, the bottom line, overlays and key routing. It only routes: the rules
// live in the domain structs and the pages.
type Model struct {
	cfg     Config
	window  *window.WindowDomain
	scope   KeyScopeDomain
	palette *PaletteDomain
	pages   []IPage
	current int

	overlay        overlayKind
	paletteInput   textinput.Model
	switcher       *ProjectSwitcherDomain
	switcherInput  textinput.Model
	form           *FormDomain
	formAction     string
	deleteTarget   window.ProjectDto
	resumeTarget   window.ProjectDto
	resumeCount    int
	confirm        *ConfirmDomain
	removals       *RemovalPromptDomain
	programPicker  *ProgramPickerDomain
	remoteSettings *RemoteSettingsDomain
	// remoteSelection is the text the Developer is dragging over in the Remote Settings pop-up.
	remoteSelection *screen.TextSelectionDomain
	// startProgram and startLevel are the picker's choice the Start agent form starts.
	startProgram  window.AgentProgramDto
	startLevel    string
	messages      []window.MessageDto
	messageCursor int

	width, height int
	loaded        bool
	away          bool
	refreshing    bool
	refreshQueued bool
	tickPending   bool
	status        statusVo
	statusSeq     int
	// cursorHidden is what the last view said of the cursor; the output writes frames on another goroutine.
	cursorHidden atomic.Bool
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.refresh(), tea.RequestWindowSize, m.page().Show(page.TargetVo{}))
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
		cmds := []tea.Cmd{m.refresh()}
		if m.overlay == overlayRemoteSettings && m.remoteSettings != nil {
			if !m.remoteSettings.Busy() {
				cmds = append(cmds, m.loadRemoteSettings())
			}
			if m.remoteSettings.NeedsCode(m.cfg.Clock()) {
				cmds = append(cmds, m.requestPairingCode())
			}
		}
		return m, tea.Batch(cmds...)
	case snapshotMsg:
		m.refreshing, m.away, m.loaded = false, false, true
		m.window.Apply(msg.snapshot)
		m.palette.SetBoards(m.window.BoardsOfCurrent())
		m.applyRemovals(msg.snapshot.RemovalRequests)
		m.messages = msg.messages
		if len(m.messages) == 0 {
			m.messageCursor = 0
		} else if m.messageCursor < 0 || m.messageCursor >= len(m.messages) {
			m.messageCursor = len(m.messages) - 1
		}
		return m, tea.Batch(m.afterRefresh(), m.broadcast(page.SnapshotChangedMsg{}))
	case refreshFailedMsg:
		m.refreshing, m.loaded = false, true
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			m.away = true
			return m, tea.Batch(m.afterRefresh(), m.stopTyping())
		}
		return m, tea.Batch(m.afterRefresh(), m.setStatus(msg.err.Error(), page.LevelError))
	case programsLoadedMsg:
		m.overlay = overlayProgramPicker
		m.programPicker = NewProgramPickerDomain(msg.programs)
		return m, nil
	case boardOpenedMsg:
		m.window.AddBoard(msg.board)
		m.palette.SetBoards(m.window.BoardsOfCurrent())
		var cmds []tea.Cmd
		if m.current != 0 {
			cmds = append(cmds, m.switchPage(0, page.TargetVo{}))
		}
		if owner, ok := m.pages[0].(IBoardOwner); ok {
			cmds = append(cmds, owner.AddAndShowBoard(msg.board))
		}
		cmds = append(cmds, m.setStatus("opened board "+msg.board.DisplayName(), page.LevelSuccess), m.refresh())
		return m, tea.Batch(cmds...)
	case remoteLoadedMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.Fail(msg.err.Error())
			return m, m.setStatus(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplySnapshot(msg.status, msg.devices)
		if m.remoteSettings.NeedsCode(m.cfg.Clock()) {
			return m, m.requestPairingCode()
		}
		return m, nil
	case remoteToggledMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.Fail(msg.err.Error())
			return m, m.setStatus(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyStatus(msg.status)
		if msg.status.Enabled {
			return m, tea.Batch(m.setStatus("remote access enabled", page.LevelSuccess), m.requestPairingCode())
		}
		return m, m.setStatus("remote access disabled", page.LevelSuccess)
	case remotePairingCodeMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.FailCodeRequest(msg.err.Error())
			return m, m.setStatus(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyPairingCode(msg.code)
		return m, nil
	case remoteDevicesUpdatedMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.Fail(msg.err.Error())
			return m, m.setStatus(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyDevices(msg.devices)
		return m, m.setStatus(msg.statusText, page.LevelSuccess)
	case page.ActionDoneMsg:
		return m, tea.Batch(m.setStatus(msg.Text, page.LevelSuccess), m.refresh())
	case projectOpenedMsg:
		opened := m.setStatus("opened project "+msg.project.DisplayName(), page.LevelSuccess)
		if count := m.window.ResumableAgentCount(msg.project.ProjectID); count > 0 {
			m.openResumeConfirm(msg.project, count)
			return m, tea.Batch(opened, m.refresh())
		}
		if msg.explicitResume {
			return m, tea.Batch(m.resumeProject(msg.project), m.refresh())
		}
		return m, tea.Batch(opened, m.refresh())
	case page.ActionFailedMsg:
		reason := msg.Err.Error()
		if errors.Is(msg.Err, ErrDaemonUnreachable) {
			reason = ErrDaemonUnreachable.Error()
		}
		return m, tea.Batch(m.setStatus(reason, page.LevelError), m.refresh())
	case statusExpiredMsg:
		if msg.sequence == m.statusSeq {
			m.status = statusVo{}
		}
		return m, nil
	case page.StatusMsg:
		return m, m.setStatus(msg.Text, msg.Level)
	case page.TypingEndedMsg:
		return m, m.setStatus(msg.Name+" "+msg.Reason, page.LevelWarning)
	case page.PageSwitchMsg:
		return m, m.switchPage(msg.Page-1, msg.Target)
	case page.FrameActionMsg:
		return m, m.runAction(msg.ID)
	case page.MergeWorktreeMsg:
		return m, m.merge(msg.WorktreeID)
	}
	return m, m.broadcast(msg)
}

func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	hidden := false
	if page, typesIntoTerminal := m.page().(ITextCursor); typesIntoTerminal && m.overlay == overlayNone && !m.away {
		if cursor, active := page.TextCursor(); active {
			// The cursor is placed even when the terminal hid its own: the host terminal draws an input method's
			// composition at its cursor, wherever it is. CursorHidden keeps it hidden then.
			view.Cursor = tea.NewCursor(cursor.Position.Column, cursor.Position.Row+topBarHeight)
			hidden = cursor.Hidden
		}
	}
	m.cursorHidden.Store(hidden)
	return view
}

// CursorHidden is true when the last view placed the cursor on a terminal that hid its own: the cursor marks where an
// input method composes, but the program draws the cursor the Developer sees. It is safe to call while the program
// renders, from the goroutine that writes the frames.
func (m *Model) CursorHidden() bool { return m.cursorHidden.Load() }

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

// focus is the one place that gets the next key.
func (m *Model) focus() FocusVo {
	switch {
	case m.away:
		return FocusAway
	case m.overlay == overlayPalette:
		return FocusPalette
	case m.overlay == overlaySwitcher:
		return FocusProjectSwitcher
	case m.overlay == overlayForm, m.overlay == overlayProgramPicker:
		return FocusForm
	case m.overlay == overlayResumeConfirm:
		return FocusResumeConfirm
	case m.overlay == overlayConfirm:
		return FocusConfirm
	case m.overlay == overlayRemoval:
		return FocusRemoval
	case m.overlay == overlayKeys:
		return FocusKeyList
	case m.overlay == overlayMessages:
		return FocusMessages
	case m.overlay == overlayRemoteSettings:
		return FocusRemoteSettings
	}
	if _, typing := m.page().Typing(); typing {
		return FocusTyping
	}
	if capturing, isCapturing := m.page().(IInputCapture); isCapturing && capturing.CapturesInput() {
		return FocusPageInput
	}
	return FocusNavigate
}

// switchPage shows another page; an open overlay closes, typing ends (the agent keeps running).
func (m *Model) switchPage(index int, target page.TargetVo) tea.Cmd {
	if index < 0 || index >= len(m.pages) {
		return nil
	}
	m.overlay = overlayNone
	m.remoteSelection = nil
	hide := m.page().Hide()
	m.current = index
	return tea.Batch(hide, m.page().Show(target))
}

// quit releases what the pages hold (streams, emulators) and ends the program.
func (m *Model) quit() tea.Cmd {
	for _, page := range m.pages {
		if closer, ok := page.(IClosable); ok {
			closer.Close()
		}
	}
	return tea.Quit
}
