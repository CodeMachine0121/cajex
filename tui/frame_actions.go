package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// shownBoard returns the Board currently shown on the Agents Page.
func (m *Model) shownBoard() (window.BoardDto, bool) {
	if len(m.pages) == 0 {
		return window.BoardDto{}, false
	}
	if owner, ok := m.pages[0].(IBoardOwner); ok {
		return owner.ShownBoard()
	}
	return window.BoardDto{}, false
}

// runAction is the one handler behind every key and every palette entry, so availability checks are shared. Actions on
// what the page has focused go to the page.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.WindowProxy
	project, _ := m.window.CurrentProject()

	if boardID, ok := strings.CutPrefix(id, page.ActionGoToBoardPrefix); ok {
		return m.switchPage(0, page.TargetVo{BoardID: boardID, SelectBoard: true})
	}

	switch id {
	case page.ActionAddProject:
		m.formAction = id
		m.overlay = overlayForm
		m.form = NewFormDomain("Add project", []FormFieldVo{
			{Label: "Folder", Placeholder: "path to a git repository"},
			{Label: "Name", Placeholder: "optional"},
		})
	case page.ActionSwitchProject:
		m.overlay = overlaySwitcher
		m.switcherInput = textinput.New()
		m.switcherInput.Prompt = ""
		m.switcherInput.Placeholder = "find a project"
		m.switcherInput.Focus()
		m.switcher = NewProjectSwitcherDomain(m.window.Projects(), project.ProjectID)
	case page.ActionCloseProject:
		if err := m.window.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		if !project.Open {
			return m.setStatus("project is already closed", page.LevelWarning)
		}
		return m.call("closed project "+project.DisplayName(), func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case page.ActionStartAgent:
		if err := m.window.CanStartAgent(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		if _, found := m.shownBoard(); !found {
			return m.setStatus(window.ErrOpenBoard.Error(), page.LevelWarning)
		}
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
			defer cancel()
			programs, err := daemon.ListAgentPrograms(ctx)
			if err != nil {
				return page.ActionFailedMsg{Err: err}
			}
			return programsLoadedMsg{programs: programs}
		}
	case page.ActionStopAgent, page.ActionZoom, page.ActionReviewChanges, page.ActionMergeWorktree:
		cmd, handled := m.page().RunAction(id)
		if !handled {
			return m.setStatus("open the Agents page first", page.LevelWarning)
		}
		return cmd
	case page.ActionFreezeProject, page.ActionThawProject, page.ActionClearWarning:
		if err := m.window.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		switch {
		case id == page.ActionFreezeProject && !m.window.IsFrozen(project.ProjectID):
			return m.call("froze "+project.DisplayName(), func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
		case id == page.ActionClearWarning:
			return m.call("cleared warning of "+project.DisplayName(), func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
		}
		return m.call("thawed "+project.DisplayName(), func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
	case page.ActionFreezeAll:
		return m.call("froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case page.ActionThawAll:
		return m.call("thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case page.ActionOpenBoard:
		if err := m.window.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		m.formAction = id
		m.overlay = overlayForm
		m.form = NewFormDomain("Open board", []FormFieldVo{
			{Label: "Name", Placeholder: "e.g. search"},
		})
	case page.ActionCloseBoard:
		if err := m.window.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		board, found := m.shownBoard()
		if !found {
			return m.setStatus("there is no board to close", page.LevelWarning)
		}
		liveCount := m.window.LiveAgentCountOnBoard(board.ID)
		noun := "live agents"
		if liveCount == 1 {
			noun = "live agent"
		}
		question := fmt.Sprintf("Close board %s? %d %s will be stopped.", board.DisplayName(), liveCount, noun)
		m.overlay = overlayConfirm
		m.confirm = NewConfirmDomain("Close board", question, func() tea.Cmd {
			projectID, boardID, boardName := project.ProjectID, board.ID, board.DisplayName()
			return func() tea.Msg {
				ctx, cancel := context.WithTimeout(context.Background(), closeBoardTimeout)
				defer cancel()
				if err := daemon.CloseBoard(ctx, projectID, boardID); err != nil {
					return page.ActionFailedMsg{Err: err}
				}
				return page.ActionDoneMsg{Text: "closed board " + boardName}
			}
		})
	case page.ActionAnswerRemoval:
		if !m.removals.Reopen() {
			return m.setStatus("no worktree removal waits", page.LevelWarning)
		}
		m.overlay = overlayRemoval
	case page.ActionShowMessages:
		if m.overlay == overlayMessages {
			m.overlay = overlayNone
			return nil
		}
		if err := m.window.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		m.overlay = overlayMessages
		m.messages = nil
		m.messageCursor = -1
		return m.refresh()
	case page.ActionShowKeys:
		if m.overlay == overlayKeys {
			m.overlay = overlayNone
			return nil
		}
		m.overlay = overlayKeys
	case page.ActionRemoteSettings:
		return m.openRemoteSettings()
	case page.ActionRefresh:
		return m.refresh()
	case page.ActionQuit:
		return m.quit()
	}
	return nil
}

// chooseProject makes the chosen project current, opening it first when it is closed, and offers to resume its
// resumable agents once open.
func (m *Model) chooseProject(row SwitcherRowVo) tea.Cmd {
	m.overlay = overlayNone
	if row.IsAdd {
		return m.runAction(page.ActionAddProject)
	}
	changed := m.selectProject(row.Project)
	if row.Project.Open {
		if count := m.window.ResumableAgentCount(row.Project.ProjectID); count > 0 {
			m.openResumeConfirm(row.Project, count)
		}
		return tea.Batch(changed, m.refresh())
	}
	return tea.Batch(changed, m.openProjectForResume(row.Project, false))
}

// requestResumeProject handles ctrl+r on a highlighted Project in the switcher: opens it if closed, then asks to
// confirm when it has resumable agents (or reports the result / "no agent to resume" right away when it has none).
func (m *Model) requestResumeProject(row SwitcherRowVo) tea.Cmd {
	if row.IsAdd {
		return nil
	}
	m.overlay = overlayNone
	changed := m.selectProject(row.Project)
	if !row.Project.Open {
		return tea.Batch(changed, m.openProjectForResume(row.Project, true))
	}
	if count := m.window.ResumableAgentCount(row.Project.ProjectID); count > 0 {
		m.openResumeConfirm(row.Project, count)
		return tea.Batch(changed, m.refresh())
	}
	return tea.Batch(changed, m.resumeProject(row.Project))
}

func (m *Model) selectProject(project window.ProjectDto) tea.Cmd {
	m.window.SetCurrentProject(project.ProjectID)
	m.messages = nil
	return m.broadcast(page.SnapshotChangedMsg{})
}

func (m *Model) openProjectForResume(project window.ProjectDto, explicitResume bool) tea.Cmd {
	daemon := m.cfg.WindowProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		if err := daemon.OpenProject(ctx, project.ProjectID); err != nil {
			return page.ActionFailedMsg{Err: err}
		}
		return projectOpenedMsg{project: project, explicitResume: explicitResume}
	}
}

func (m *Model) openResumeConfirm(project window.ProjectDto, count int) {
	m.overlay = overlayResumeConfirm
	m.resumeTarget = project
	m.resumeCount = count
}

func (m *Model) resumeProject(project window.ProjectDto) tea.Cmd {
	daemon := m.cfg.WindowProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), resumeTimeout)
		defer cancel()
		result, err := daemon.ResumeProject(ctx, project.ProjectID)
		if err != nil {
			return page.ActionFailedMsg{Err: err}
		}
		return page.ActionDoneMsg{Text: result.Notice()}
	}
}

// confirmProgram takes the picker's program and level to the Start agent form; a program that is not installed keeps
// the picker open and says so.
func (m *Model) confirmProgram() {
	chosen, confirmed := m.programPicker.Confirm()
	if !confirmed {
		return
	}
	project, _ := m.window.CurrentProject()
	m.startProgram, m.startLevel = chosen, m.programPicker.Level()
	m.formAction = page.ActionStartAgent
	m.overlay = overlayForm
	m.form = NewFormDomain("Start "+chosen.DisplayName+" · "+m.programPicker.LevelText(), []FormFieldVo{
		{Label: "Folder", Value: project.RootPath},
		{Label: "Options", Placeholder: "optional, e.g. --model opus"},
	})
}

// openDeleteProject opens the typed-name confirmation form for deleting the highlighted Project.
func (m *Model) openDeleteProject(row SwitcherRowVo) tea.Cmd {
	if row.IsAdd {
		return nil
	}
	name := row.Project.DisplayName()
	m.deleteTarget = row.Project
	m.formAction = page.ActionDeleteProject
	m.overlay = overlayForm
	m.form = NewFormDomain("Delete project "+name, []FormFieldVo{
		{Label: "Project name", Placeholder: name},
	})
	m.form.SetDescription("Delete project " + name + "? Its agents and messages are forgotten; its folder and worktrees stay. Type the name to confirm.")
	return nil
}

// submitForm runs the form's action. The options line of Start agent is split the way a shell splits words, so an
// option may hold blanks in quotes; a line that cannot be split keeps the form open and says why.
func (m *Model) submitForm() tea.Cmd {
	values, action := m.form.Values(), m.formAction
	daemon := m.cfg.WindowProxy
	switch action {
	case page.ActionAddProject:
		m.overlay = overlayNone
		request := window.RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
		return m.call("added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
	case page.ActionDeleteProject:
		if values[0] != m.deleteTarget.Name {
			m.form.SetNotice("type " + m.deleteTarget.DisplayName() + " to confirm")
			return nil
		}
		m.overlay = overlayNone
		target := m.deleteTarget
		return m.call("deleted project "+target.DisplayName(), func(ctx context.Context) error { return daemon.UnregisterProject(ctx, target.ProjectID) })
	case page.ActionOpenBoard:
		m.overlay = overlayNone
		project, _ := m.window.CurrentProject()
		boardName := strings.TrimSpace(values[0])
		return func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
			defer cancel()
			opened, err := daemon.OpenBoard(ctx, project.ProjectID, boardName)
			if err != nil {
				return page.ActionFailedMsg{Err: err}
			}
			return boardOpenedMsg{board: opened}
		}
	default:
		options, err := window.NewProgramOptionsVo(values[1])
		if err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		m.overlay = overlayNone
		project, _ := m.window.CurrentProject()
		request := options.ToStartAgentDto(project.ProjectID, strings.TrimSpace(values[0]), m.startProgram.ID, m.startLevel)
		if board, ok := m.shownBoard(); ok {
			request.Board = board.Name
		}
		return m.call("started agent "+m.startProgram.DisplayName, func(ctx context.Context) error { return daemon.StartAgent(ctx, request) })
	}
}

// call runs one Daemon change off the update loop and reports it as a status message.
func (m *Model) call(done string, change func(ctx context.Context) error) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		if err := change(ctx); err != nil {
			return page.ActionFailedMsg{Err: err}
		}
		return page.ActionDoneMsg{Text: done}
	}
}

// applyRemovals takes over the waiting worktree removals. It asks about the next one only while the Developer
// navigates and no pop-up is open, so no key meant for something else can answer it, and closes the question once it no longer waits.
func (m *Model) applyRemovals(waiting []window.RemovalRequestDto) {
	if ended := m.removals.Apply(waiting); ended && m.overlay == overlayRemoval {
		// The next question waits for the next look, so one never turns into another under the Developer's eyes.
		m.overlay = overlayNone
		return
	}
	owner, ownsPopUps := m.page().(IPopUpOwner)
	if m.focus() == FocusNavigate && (!ownsPopUps || !owner.PopUpOpen()) && m.removals.ShowNext(m.cfg.Clock()) {
		m.overlay = overlayRemoval
	}
}

// answerRemoval answers the shown removal with y or n, or puts it off with esc. Enter is no answer: it is pressed too
// easily.
func (m *Model) answerRemoval(key string) tea.Cmd {
	request, waits := m.removals.Shown()
	if !waits {
		m.overlay = overlayNone
		return nil
	}
	approved, done := false, "refused the removal of "
	switch key {
	case "y", "Y":
		if !m.removalFits() {
			return m.setStatus("the window is too small to show what is removed", page.LevelWarning)
		}
		if !m.removals.CanApprove(m.cfg.Clock()) {
			return nil
		}
		approved, done = true, "approved the removal of "
	case "n", "N":
	case "esc":
		m.removals.Settle()
		m.overlay = overlayNone
		return nil
	default:
		return nil
	}
	m.removals.Settle()
	m.overlay = overlayNone
	daemon := m.cfg.WindowProxy
	return m.call(done+request.Branch, func(ctx context.Context) error { return daemon.AnswerRemoval(ctx, request.RequestID, approved) })
}

// merge merges the worktree through the Daemon and says on the bottom line how it ended: merged as which change, a
// conflict and its files, or the Daemon's reason. The text is made safe to draw when the status line paints it.
func (m *Model) merge(worktreeID string) tea.Cmd {
	daemon, name := m.cfg.WindowProxy, worktreeID
	if worktree, found := m.window.WorktreeByID(worktreeID); found {
		name = worktree.Branch
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), mergeTimeout)
		defer cancel()
		outcome, err := daemon.MergeWorktree(ctx, worktreeID)
		switch {
		case err != nil:
			return page.ActionFailedMsg{Err: fmt.Errorf("cannot merge %s: %w", name, err)}
		case !outcome.Merged:
			return page.ActionFailedMsg{Err: errors.New(outcome.Summary(name))}
		}
		return page.ActionDoneMsg{Text: outcome.Summary(name)}
	}
}
