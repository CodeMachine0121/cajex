package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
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

// The size of the window until it says its own.
const (
	defaultWidth  = 80
	defaultHeight = 24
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

// Model is the window's frame: top bar, the page, the bottom line, pop-ups and key routing. It only routes: the rules
// live in the domain structs and the pages.
type Model struct {
	cfg    Config
	window *window.WindowDomain
	scope  KeyScopeDomain
	pages  *PagesDomain

	// popUp is open over the page; nil while none is.
	popUp    IPopUp
	removals *RemovalPromptDomain
	// pause holds back every key that was on its way to the focused agent when its tile closed.
	pause *page.KeyPauseDomain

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
		if m.pause.IsRunning() {
			m.pause.Begin()
			return m, nil
		}
		target := m.scope.Resolve(m.focus(), msg)
		switch target.Kind {
		case TargetPage:
			return m, m.switchPage(target.Page-1, page.TargetVo{})
		case TargetLeave:
			return m, m.pages.Current().StopTyping()
		case TargetGlobal:
			return m, m.runAction(target.Action)
		case TargetPopUp:
			open := m.popUp
			answer, cmd := open.HandleKey(msg)
			if answer != page.PopUpPending && m.popUp == open { // it may have opened the next one
				m.popUp = nil
			}
			return m, cmd
		case TargetPageKey, TargetForwardToAgent:
			return m, m.pages.Current().HandleKey(msg)
		}
		return m, nil
	case tea.PasteMsg:
		if focus := m.focus(); (focus == FocusTyping || focus == FocusPageInput) && m.popUp == nil && !m.refreshes.IsAway() {
			return m, m.pages.Current().HandlePaste(msg.Content)
		}
		if paster, takesText := m.popUp.(IPopUpPaste); takesText {
			return m, paster.HandlePaste(msg)
		}
		return m, nil
	case tea.MouseClickMsg:
		if m.focus() == FocusAway {
			return m, nil
		}
		if msg.Y < topBarHeight {
			// A click on a page's tab does what alt+1-3 does.
			index, onTab := m.pages.TabAt(msg.X - ansi.StringWidth(m.topBarLead()))
			if msg.Button != tea.MouseLeft || !onTab {
				return m, nil
			}
			return m, m.switchPage(index, page.TargetVo{})
		}
		msg.Y -= topBarHeight
		if pointer, points := m.popUp.(IPopUpPointer); points {
			width, height := m.size()
			return m, pointer.HandleMousePress(msg, width, max(height-chromeHeight, 1))
		}
		if pointer, points := m.pages.Current().(IMousePointer); points && m.popUp == nil && msg.Y < max(m.height-chromeHeight, 1) {
			return m, pointer.HandleMousePress(msg)
		}
		return m, nil
	case tea.MouseWheelMsg:
		// The wheel does nothing over the two bars, while a pop-up is open, or while the Daemon is away.
		msg.Y -= topBarHeight
		shown, scrolls := m.pages.Current().(IMouseWheel)
		if !scrolls || m.popUp != nil || m.focus() == FocusAway || msg.Y < 0 || msg.Y >= max(m.height-chromeHeight, 1) {
			return m, nil
		}
		return m, shown.HandleWheel(msg)
	case tea.MouseMotionMsg:
		// A drag goes on wherever the pointer is: past the page's edges a selection keeps scrolling.
		msg.Y -= topBarHeight
		if pointer, points := m.popUp.(IPopUpPointer); points {
			return m, pointer.HandleMouseMotion(msg)
		}
		if pointer, points := m.pages.Current().(IMousePointer); points {
			return m, pointer.HandleMouseMotion(msg)
		}
		return m, nil
	case tea.MouseReleaseMsg:
		msg.Y -= topBarHeight
		if pointer, points := m.popUp.(IPopUpPointer); points {
			return m, pointer.HandleMouseRelease(msg)
		}
		if pointer, points := m.pages.Current().(IMousePointer); points {
			return m, pointer.HandleMouseRelease(msg)
		}
		return m, nil
	case tickMsg:
		m.refreshes.EndTick()
		cmds := []tea.Cmd{m.refresh()}
		if remote, isOpen := m.popUp.(*RemoteSettingsPopUp); isOpen {
			cmds = append(cmds, remote.Refresh())
		}
		return m, tea.Batch(cmds...)
	case snapshotMsg:
		m.window.Apply(msg.snapshot)
		next := m.afterRefresh(nil)
		// A question opens at once, also while the Developer types, but never over another pop-up. The one after an ended
		// question waits for the next look, so one never turns into another under the Developer's eyes.
		if ended := m.removals.Follow(msg.snapshot.RemovalRequests); ended && m.isPopUpOpen(FocusRemoval) {
			m.popUp = nil
		} else if m.popUp == nil && !m.isPageAsking() && m.removals.ShowNext(m.focus() != FocusNavigate) {
			m.popUp = m.removals
		}
		// The pages first: a pop-up may list what a page shows.
		changed := m.pages.Broadcast(page.SnapshotChangedMsg{})
		if follower, follows := m.popUp.(IPopUpFollower); follows {
			follower.Follow(m.window.BoardsOfCurrent(), msg.messages)
		}
		return m, tea.Batch(next, changed)
	case refreshFailedMsg:
		next := m.afterRefresh(msg.err)
		if errors.Is(msg.err, ErrDaemonUnreachable) {
			return m, tea.Batch(next, m.pages.StopTyping())
		}
		return m, tea.Batch(next, m.bottomLine.Show(msg.err.Error(), page.LevelError))
	case programsLoadedMsg:
		m.popUp = NewProgramPickerDomain(msg.programs, func(chosen ProgramChoiceVo) tea.Cmd {
			project, _ := m.window.CurrentProject()
			m.popUp = NewFormDomain("Start "+chosen.Program.DisplayName+" · "+chosen.LevelText, []FormFieldVo{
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
			})
			return nil
		})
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
	case remoteLoadedMsg, remoteToggledMsg, remotePairingCodeMsg, remoteDevicesUpdatedMsg, remoteFailedMsg, remotePairingCodeFailedMsg:
		if remote, isOpen := m.popUp.(*RemoteSettingsPopUp); isOpen {
			return m, remote.Update(msg)
		}
		return m, nil
	case page.ActionDoneMsg:
		return m, tea.Batch(m.bottomLine.Show(msg.Text, page.LevelSuccess), m.refresh())
	case projectOpenedMsg:
		opened := m.bottomLine.Show("opened project "+msg.project.DisplayName(), page.LevelSuccess)
		return m, tea.Batch(opened, m.offerResume(msg.project, msg.intent), m.refresh())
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
		name := msg.WorktreeID
		if worktree, found := m.window.WorktreeByID(msg.WorktreeID); found {
			name = worktree.Branch
		}
		return m, page.ChangeCmd(mergeTimeout, func(ctx context.Context) (tea.Msg, error) {
			outcome, err := m.cfg.WindowProxy.MergeWorktree(ctx, msg.WorktreeID)
			if err != nil {
				return nil, fmt.Errorf("cannot merge %s: %w", name, err)
			}
			if !outcome.Merged {
				return nil, errors.New(outcome.Summary(name))
			}
			return page.ActionDoneMsg{Text: outcome.Summary(name)}, nil
		})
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
	lines = lines[:pageHeight]
	if m.popUp != nil {
		placement := canvas.Centred
		if placed, isPlaced := m.popUp.(IPopUpPlacement); isPlaced {
			placement = placed.Placement()
		}
		lines = canvas.PlaceOver(lines, m.popUp.View(width, pageHeight), width, pageHeight, placement)
	}

	left := m.topBarLead() + m.pages.Tabs()
	project, found := m.window.CurrentProject()
	right := canvas.OnBar(canvas.StyleCyan, fmt.Sprintf("● daemon · %d live ", m.window.LiveAgentCount()))
	if warning, flagged := m.window.WarningOf(project.ProjectID); found && flagged {
		right = canvas.OnBar(canvas.StyleRose, fmt.Sprintf("! rate limit hit (%d refused) · c clear", warning.RefusedCount)) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	if notice := m.removals.Notice(); notice != "" {
		right = canvas.OnBar(canvas.StyleAmber, notice) + canvas.OnBar(canvas.StyleText, "  ") + right
	}
	gap := max(width-ansi.StringWidth(left)-ansi.StringWidth(right), 1)
	topBar := ansi.Truncate(left+canvas.OnBar(canvas.StyleText, strings.Repeat(" ", gap))+right, width, "")

	hints := BottomHintsVo{Keys: m.pages.Current().KeyHints()}
	if m.popUp != nil {
		hints.Keys = m.popUp.KeyHints()
	}
	switch focus := m.focus(); focus {
	case FocusTyping:
		hints.TypingInto, hints.IsTyping = m.pages.Current().Typing()
	case FocusNavigate, FocusPagePopUp, FocusPageInput:
		if policy, hasPolicy := m.pages.Current().(IHintPolicy); hasPolicy {
			hints.Policy = policy.HintPolicy()
		}
		if focus != FocusPageInput {
			hints.Globals = m.scope.GlobalHints(focus)
		}
	}
	view.SetContent(strings.Join(slices.Concat([]string{topBar}, lines, []string{m.bottomLine.View(hints, width)}), "\n"))

	hidden := false
	if typist, typesIntoTerminal := m.pages.Current().(ITextCursor); typesIntoTerminal && m.popUp == nil {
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
	case m.popUp != nil:
		return m.popUp.Focus()
	}
	if _, typing := m.pages.Current().Typing(); typing {
		return FocusTyping
	}
	if capturing, isCapturing := m.pages.Current().(IInputCapture); isCapturing && capturing.CapturesInput() {
		return FocusPageInput
	}
	if m.isPageAsking() {
		return FocusPagePopUp
	}
	return FocusNavigate
}

// isPageAsking reports whether the page on screen shows a pop-up of its own. It may be typing at the same time: a Terminal
// that opened late is typed into at once.
func (m *Model) isPageAsking() bool {
	owner, ownsPopUps := m.pages.Current().(IPopUpOwner)
	return ownsPopUps && owner.HasPopUpOpen()
}

// isPopUpOpen reports whether the pop-up with this focus is open.
func (m *Model) isPopUpOpen(focus FocusVo) bool {
	return m.popUp != nil && m.popUp.Focus() == focus
}

// switchPage shows another page; an open pop-up closes, typing ends (the agent keeps running).
func (m *Model) switchPage(index int, target page.TargetVo) tea.Cmd {
	m.popUp = nil
	return m.pages.Switch(index, target)
}
