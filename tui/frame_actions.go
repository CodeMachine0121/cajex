package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// actionsOnProject need a current project before anything else.
var actionsOnProject = []string{page.ActionCloseProject, page.ActionFreezeProject, page.ActionThawProject, page.ActionClearWarning, page.ActionOpenBoard, page.ActionCloseBoard}

// runAction is the one handler behind every key and every palette entry, so availability checks are shared. Actions on
// what the page has focused go to the page.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.WindowProxy
	project, _ := m.window.CurrentProject()

	if boardID, ok := strings.CutPrefix(id, page.ActionGoToBoardPrefix); ok {
		return m.switchPage(boardsPage, page.TargetVo{BoardID: boardID})
	}

	if slices.Contains(actionsOnProject, id) {
		if err := m.window.CheckProjectChosen(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
	}

	switch id {
	case page.ActionShowPalette:
		palette := NewPaletteDomain(m.scope, m.runAction)
		palette.SetBoards(m.window.BoardsOfCurrent())
		m.popUp = palette
	case page.ActionAddProject:
		m.popUp = NewFormDomain("Add project", []FormFieldVo{
			{Label: "Folder", Placeholder: "path to a git repository"},
			{Label: "Name", Placeholder: "optional"},
		}, func(values []string) (page.PopUpAnswerVo, tea.Cmd) {
			request := window.RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
			return page.PopUpAccepted, page.ActionCmd(page.ActionTimeout, "added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
		})
	case page.ActionSwitchProject:
		m.popUp = NewProjectSwitcherDomain(m.window, SwitcherActionsVo{
			Add:    func() tea.Cmd { return m.runAction(page.ActionAddProject) },
			Choose: func(project window.ProjectDto) tea.Cmd { return m.enterProject(project, resumeWhenConfirmed) },
			Resume: func(project window.ProjectDto) tea.Cmd { return m.enterProject(project, resumeAtOnce) },
			Delete: func(project window.ProjectDto) tea.Cmd {
				name := project.DisplayName()
				form := NewFormDomain("Delete project "+name, []FormFieldVo{
					{Label: "Project name", Placeholder: name, Expected: project.Name, ExpectedNotice: "type " + name + " to confirm"},
				}, func([]string) (page.PopUpAnswerVo, tea.Cmd) {
					return page.PopUpAccepted, page.ActionCmd(page.ActionTimeout, "deleted project "+name, func(ctx context.Context) error { return daemon.UnregisterProject(ctx, project.ProjectID) })
				})
				form.SetDescription("Delete project " + name + "? Its agents and messages are forgotten; its folder and worktrees stay. Type the name to confirm.")
				m.popUp = form
				return nil
			},
		})
	case page.ActionSwitchAgent:
		m.popUp = NewAgentSwitcherDomain(m.pages.AgentChoices, m.goToAgent)
	case page.ActionCloseProject:
		if !project.Open {
			return m.bottomLine.Show("project is already closed", page.LevelWarning)
		}
		return page.ActionCmd(page.ActionTimeout, "closed project "+project.DisplayName(), func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case page.ActionStartAgent:
		if err := m.window.CheckProjectOpen(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		if _, found := m.pages.ShownBoard(); !found {
			return m.bottomLine.Show(window.ErrOpenBoard.Error(), page.LevelWarning)
		}
		return page.ChangeCmd(page.ActionTimeout, func(ctx context.Context) (tea.Msg, error) {
			programs, err := daemon.ListAgentPrograms(ctx)
			return programsLoadedMsg{programs: programs}, err
		})
	case page.ActionStopAgent, page.ActionZoom, page.ActionReviewChanges, page.ActionMergeWorktree:
		cmd, handled := m.pages.Current().RunAction(id)
		if !handled {
			return m.bottomLine.Show("open the Agents page first", page.LevelWarning)
		}
		return cmd
	case page.ActionSwitchFreeze:
		if m.window.IsFrozen(project.ProjectID) {
			return m.runAction(page.ActionThawProject)
		}
		return m.runAction(page.ActionFreezeProject)
	case page.ActionFreezeProject:
		if m.window.IsFrozen(project.ProjectID) {
			return m.bottomLine.Show("project is already frozen", page.LevelWarning)
		}
		return page.ActionCmd(page.ActionTimeout, "froze "+project.DisplayName(), func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
	case page.ActionThawProject:
		if !m.window.IsFrozen(project.ProjectID) {
			return m.bottomLine.Show("project is not frozen", page.LevelWarning)
		}
		return page.ActionCmd(page.ActionTimeout, "thawed "+project.DisplayName(), func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
	case page.ActionClearWarning:
		return page.ActionCmd(page.ActionTimeout, "cleared warning of "+project.DisplayName(), func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
	case page.ActionFreezeAll:
		return page.ActionCmd(page.ActionTimeout, "froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case page.ActionThawAll:
		return page.ActionCmd(page.ActionTimeout, "thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case page.ActionOpenBoard:
		m.popUp = NewFormDomain("Open board", []FormFieldVo{
			{Label: "Name", Placeholder: "e.g. search"},
		}, func(values []string) (page.PopUpAnswerVo, tea.Cmd) {
			current, _ := m.window.CurrentProject()
			return page.PopUpAccepted, page.ChangeCmd(page.ActionTimeout, func(ctx context.Context) (tea.Msg, error) {
				opened, err := daemon.OpenBoard(ctx, current.ProjectID, strings.TrimSpace(values[0]))
				return boardOpenedMsg{board: opened}, err
			})
		})
	case page.ActionCloseBoard:
		board, found := m.pages.ShownBoard()
		if !found {
			return m.bottomLine.Show("there is no board to close", page.LevelWarning)
		}
		question := board.CloseQuestion(m.window.LiveAgentCountOnBoard(board.ID))
		m.popUp = NewConfirmDomain("Close board", question, func() tea.Cmd {
			return page.ActionCmd(closeBoardTimeout, "closed board "+board.DisplayName(), func(ctx context.Context) error {
				return daemon.CloseBoard(ctx, project.ProjectID, board.ID)
			})
		})
	case page.ActionAnswerRemoval:
		if !m.removals.Reopen() {
			return m.bottomLine.Show("no worktree removal waits", page.LevelWarning)
		}
		m.popUp = m.removals
	case page.ActionShowMessages:
		if m.isPopUpOpen(FocusMessages) {
			m.popUp = nil
			return nil
		}
		if err := m.window.CheckProjectChosen(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		m.popUp = NewMessagesDomain(m.window, m.goToAgent)
		return m.refresh()
	case page.ActionShowKeys:
		if m.isPopUpOpen(FocusKeyList) {
			m.popUp = nil
			return nil
		}
		m.popUp = NewKeyListDomain(m.pages.Current(), m.scope)
	case page.ActionRemoteSettings:
		if m.isPopUpOpen(FocusRemoteSettings) {
			m.popUp = nil
			return nil
		}
		remote := NewRemoteSettingsPopUp(m.cfg.RemoteProxy, m.cfg.Clock, m.bottomLine.Show)
		m.popUp = remote
		return tea.Batch(remote.Load(), m.refreshes.ScheduleTick())
	case page.ActionRefresh:
		return m.refresh()
	case page.ActionQuit:
		m.pages.Close()
		return tea.Quit
	}
	return nil
}

// goToAgent shows an agent on the page with the Boards.
func (m *Model) goToAgent(agentID string) tea.Cmd {
	return m.switchPage(boardsPage, page.TargetVo{AgentID: agentID})
}

// resumeIntentVo is how the Developer entered a project.
type resumeIntentVo int

const (
	// resumeWhenConfirmed only offers to resume its agents.
	resumeWhenConfirmed resumeIntentVo = iota
	// resumeAtOnce asked for the resume: without an agent to resume the window says so.
	resumeAtOnce
)

// enterProject makes the project current, opening it first when it is closed, and offers to resume its agents once it is
// open.
func (m *Model) enterProject(project window.ProjectDto, intent resumeIntentVo) tea.Cmd {
	m.window.SetCurrentProject(project.ProjectID)
	changed := m.pages.Broadcast(page.SnapshotChangedMsg{})
	if !project.Open {
		return tea.Batch(changed, page.ChangeCmd(page.ActionTimeout, func(ctx context.Context) (tea.Msg, error) {
			return projectOpenedMsg{project: project, intent: intent}, m.cfg.WindowProxy.OpenProject(ctx, project.ProjectID)
		}))
	}
	if resume := m.offerResume(project, intent); resume != nil {
		return tea.Batch(changed, resume)
	}
	return tea.Batch(changed, m.refresh())
}

// offerResume asks whether to resume the project's agents. When there are none it gives the command that resumes at
// once, if the Developer asked for that, else nil.
func (m *Model) offerResume(project window.ProjectDto, intent resumeIntentVo) tea.Cmd {
	resume := func() tea.Cmd {
		return page.ChangeCmd(resumeTimeout, func(ctx context.Context) (tea.Msg, error) {
			result, err := m.cfg.WindowProxy.ResumeProject(ctx, project.ProjectID)
			return page.ActionDoneMsg{Text: result.Notice()}, err
		})
	}
	if count := m.window.ResumableAgentCount(project.ProjectID); count > 0 {
		m.popUp = NewResumePromptDomain(project, count, resume)
		return nil
	}
	if intent == resumeAtOnce {
		return resume()
	}
	return nil
}
