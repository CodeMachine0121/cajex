package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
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
	// programsLoadedMsg carries the Agent Programs the picker shows.
	programsLoadedMsg struct {
		programs []window.AgentProgramDto
	}
	boardOpenedMsg struct {
		board window.BoardDto
	}
	projectOpenedMsg struct {
		project window.ProjectDto
		intent  resumeIntentVo
	}
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayPopUp
	overlayRemoteSettings
)

// Model is the window's frame: top bar, the page, the bottom line, overlays and key routing. It only routes: the rules
// live in the domain structs and the pages.
type Model struct {
	cfg    Config
	window *window.WindowDomain
	scope  KeyScopeDomain
	pages  *PagesDomain

	overlay        overlayKind
	popUp          IPopUp
	removals       *RemovalPromptDomain
	remoteSettings *RemoteSettingsDomain
	// remoteSelection is the text the Developer is dragging over in the Remote Settings pop-up.
	remoteSelection *screen.TextSelectionDomain

	width, height int
	refreshes     *RefreshCycleDomain
	bottomLine    BottomLineDomain
	// cursorHidden is what the last view said of the cursor; the output writes frames on another goroutine.
	cursorHidden atomic.Bool
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.refresh(), tea.RequestWindowSize, m.pages.Current().Show(page.TargetVo{}))
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.removals.Resize(msg.Width, msg.Height)
		return m, m.pages.Broadcast(tea.WindowSizeMsg{Width: msg.Width, Height: max(msg.Height-chromeHeight, 1)})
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
		m.refreshes.EndTick()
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
		m.window.Apply(msg.snapshot)
		next := m.afterRefresh(nil)
		// A question opens only while the Developer navigates and no pop-up is open, so no key meant for something else can
		// answer it. The one after an ended question waits for the next look, so one never turns into another under the
		// Developer's eyes.
		owner, ownsPopUps := m.pages.Current().(IPopUpOwner)
		if ended := m.removals.Apply(msg.snapshot.RemovalRequests); ended && m.isPopUpOpen(FocusRemoval) {
			m.overlay = overlayNone
		} else if m.focus() == FocusNavigate && (!ownsPopUps || !owner.PopUpOpen()) && m.removals.ShowNext(m.cfg.Clock()) {
			m.openPopUp(m.removals)
		}
		if follower, follows := m.popUp.(IPopUpFollower); follows {
			follower.Follow(m.window.BoardsOfCurrent(), msg.messages)
		}
		return m, tea.Batch(next, m.pages.Broadcast(page.SnapshotChangedMsg{}))
	case refreshFailedMsg:
		next := m.afterRefresh(msg.err)
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			return m, tea.Batch(next, m.pages.StopTyping())
		}
		return m, tea.Batch(next, m.bottomLine.Show(msg.err.Error(), page.LevelError))
	case programsLoadedMsg:
		m.openPopUp(NewProgramPickerDomain(msg.programs, func(chosen ProgramChoiceVo) tea.Cmd {
			project, _ := m.window.CurrentProject()
			m.openPopUp(NewFormDomain("Start "+chosen.Program.DisplayName+" · "+chosen.LevelText, []FormFieldVo{
				{Label: "Folder", Value: project.RootPath},
				{Label: "Options", Placeholder: "optional, e.g. --model opus"},
			}, func(values []string) (page.PopUpAnswerVo, tea.Cmd) {
				// The options are split the way a shell splits words, so an option may hold blanks in quotes.
				options, err := window.NewProgramOptionsVo(values[1])
				if err != nil {
					return page.PopUpPending, m.bottomLine.Show(err.Error(), page.LevelWarning)
				}
				current, _ := m.window.CurrentProject()
				request := options.ToStartAgentDto(current.ProjectID, strings.TrimSpace(values[0]), chosen.Program.ID, chosen.Level)
				if board, found := m.pages.ShownBoard(); found {
					request.Board = board.Name
				}
				return page.PopUpAccepted, page.ActionCmd(page.ActionTimeout, "started agent "+chosen.Program.DisplayName, func(ctx context.Context) error {
					return m.cfg.WindowProxy.StartAgent(ctx, request)
				})
			}))
			return nil
		}))
		return m, nil
	case boardOpenedMsg:
		m.window.AddBoard(msg.board)
		if palette, isOpen := m.popUp.(*PaletteDomain); isOpen {
			palette.SetBoards(m.window.BoardsOfCurrent())
		}
		var cmds []tea.Cmd
		if !m.pages.ShowsBoards() {
			cmds = append(cmds, m.switchPage(boardsPage, page.TargetVo{}))
		}
		cmds = append(cmds, m.pages.AddAndShowBoard(msg.board), m.bottomLine.Show("opened board "+msg.board.DisplayName(), page.LevelSuccess), m.refresh())
		return m, tea.Batch(cmds...)
	case remoteLoadedMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.Fail(msg.err.Error())
			return m, m.bottomLine.Show(msg.err.Error(), page.LevelError)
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
			return m, m.bottomLine.Show(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyStatus(msg.status)
		if msg.status.Enabled {
			return m, tea.Batch(m.bottomLine.Show("remote access enabled", page.LevelSuccess), m.requestPairingCode())
		}
		return m, m.bottomLine.Show("remote access disabled", page.LevelSuccess)
	case remotePairingCodeMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.FailCodeRequest(msg.err.Error())
			return m, m.bottomLine.Show(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyPairingCode(msg.code)
		return m, nil
	case remoteDevicesUpdatedMsg:
		if m.remoteSettings == nil || m.overlay != overlayRemoteSettings {
			return m, nil
		}
		if msg.err != nil {
			m.remoteSettings.Fail(msg.err.Error())
			return m, m.bottomLine.Show(msg.err.Error(), page.LevelError)
		}
		m.remoteSettings.ApplyDevices(msg.devices)
		return m, m.bottomLine.Show(msg.statusText, page.LevelSuccess)
	case page.ActionDoneMsg:
		return m, tea.Batch(m.bottomLine.Show(msg.Text, page.LevelSuccess), m.refresh())
	case projectOpenedMsg:
		opened := m.bottomLine.Show("opened project "+msg.project.DisplayName(), page.LevelSuccess)
		if resume := m.offerResume(msg.project, msg.intent); resume != nil {
			return m, tea.Batch(resume, m.refresh())
		}
		return m, tea.Batch(opened, m.refresh())
	case page.ActionFailedMsg:
		reason := msg.Err.Error()
		if errors.Is(msg.Err, ErrDaemonUnreachable) {
			reason = ErrDaemonUnreachable.Error()
		}
		return m, tea.Batch(m.bottomLine.Show(reason, page.LevelError), m.refresh())
	case statusExpiredMsg:
		m.bottomLine.Expire(msg.sequence)
		return m, nil
	case page.StatusMsg:
		return m, m.bottomLine.Show(msg.Text, msg.Level)
	case page.TypingEndedMsg:
		return m, m.bottomLine.Show(msg.Name+" "+msg.Reason, page.LevelWarning)
	case page.PageSwitchMsg:
		return m, m.switchPage(msg.Page-1, msg.Target)
	case page.FrameActionMsg:
		return m, m.runAction(msg.ID)
	case page.MergeWorktreeMsg:
		return m, m.merge(msg.WorktreeID)
	}
	return m, m.pages.Broadcast(msg)
}

// View draws the page on screen between the top bar and the bottom line, with what is open over it.
func (m *Model) View() tea.View {
	view := tea.NewView("")
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	width, height := m.size()
	if m.refreshes.IsAway() {
		view.SetContent(AwayScreenVo{SocketPath: m.cfg.SocketPath, RetryInterval: m.cfg.RetryInterval}.View(width, height))
		m.cursorHidden.Store(false)
		return view
	}
	pageHeight := max(height-chromeHeight, 1)
	lines := strings.Split(m.pages.Current().View(width, pageHeight), "\n")
	for len(lines) < pageHeight {
		lines = append(lines, strings.Repeat(" ", width))
	}
	lines = m.renderOverlay(lines[:pageHeight], width)
	view.SetContent(strings.Join(slices.Concat([]string{m.renderTopBar(width)}, lines, []string{m.renderBottomLine(width)}), "\n"))

	hidden := false
	if typist, typesIntoTerminal := m.pages.Current().(ITextCursor); typesIntoTerminal && m.overlay == overlayNone {
		if cursor, active := typist.TextCursor(); active {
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

// refresh asks the Daemon for what the window shows now: the current project, and its messages while they are open.
func (m *Model) refresh() tea.Cmd {
	projectID, messagesOf := "", ""
	if project, found := m.window.CurrentProject(); found {
		projectID = project.ProjectID
		if m.isPopUpOpen(FocusMessages) {
			messagesOf = project.ProjectID
		}
	}
	return m.refreshes.Ask(projectID, messagesOf)
}

// afterRefresh ends the refresh that answered; it runs the one that waited at once, otherwise it makes sure that the next
// tick comes.
func (m *Model) afterRefresh(err error) tea.Cmd {
	m.refreshes.End(err)
	if m.refreshes.TakeQueued() {
		return m.refresh()
	}
	return m.refreshes.ScheduleTick()
}

// focus is the one place that gets the next key.
func (m *Model) focus() FocusVo {
	switch {
	case m.refreshes.IsAway():
		return FocusAway
	case m.overlay == overlayPopUp:
		return m.popUp.Focus()
	case m.overlay == overlayRemoteSettings:
		return FocusRemoteSettings
	}
	if _, typing := m.pages.Current().Typing(); typing {
		return FocusTyping
	}
	if capturing, isCapturing := m.pages.Current().(IInputCapture); isCapturing && capturing.CapturesInput() {
		return FocusPageInput
	}
	return FocusNavigate
}

// openPopUp opens a pop-up in place of the one that is open.
func (m *Model) openPopUp(popUp IPopUp) { m.overlay, m.popUp = overlayPopUp, popUp }

// isPopUpOpen reports whether the pop-up with this focus is open.
func (m *Model) isPopUpOpen(focus FocusVo) bool {
	return m.overlay == overlayPopUp && m.popUp.Focus() == focus
}

// switchPage shows another page; an open overlay closes, typing ends (the agent keeps running).
func (m *Model) switchPage(index int, target page.TargetVo) tea.Cmd {
	m.overlay = overlayNone
	m.remoteSelection = nil
	return m.pages.Switch(index, target)
}

// quit releases what the pages hold and ends the program.
func (m *Model) quit() tea.Cmd {
	m.pages.Close()
	return tea.Quit
}
