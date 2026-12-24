package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// runAction is the one handler behind every key and every palette entry, so availability checks are shared. Actions on
// what the page has focused go to the page.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.WindowProxy
	project, _ := m.window.CurrentProject()

	if boardID, ok := strings.CutPrefix(id, page.ActionGoToBoardPrefix); ok {
		return m.switchPage(boardsPage, page.TargetVo{BoardID: boardID, SelectBoard: true})
	}

	switch id {
	case page.ActionAddProject:
		m.openPopUp(NewFormDomain("Add project", []FormFieldVo{
			{Label: "Folder", Placeholder: "path to a git repository"},
			{Label: "Name", Placeholder: "optional"},
		}, func(values []string) (page.PopUpAnswerVo, tea.Cmd) {
			request := window.RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
			return page.PopUpAccepted, page.ActionCmd(page.ActionTimeout, "added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
		}))
	case page.ActionSwitchProject:
		m.openPopUp(NewProjectSwitcherDomain(m.window, SwitcherActionsVo{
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
				m.openPopUp(form)
				return nil
			},
		}))
	case page.ActionCloseProject:
		if err := m.window.CanToggleProject(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		if !project.Open {
			return m.bottomLine.Show("project is already closed", page.LevelWarning)
		}
		return page.ActionCmd(page.ActionTimeout, "closed project "+project.DisplayName(), func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case page.ActionStartAgent:
		if err := m.window.CanStartAgent(); err != nil {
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
	case page.ActionFreezeProject, page.ActionThawProject, page.ActionClearWarning:
		if err := m.window.CanToggleProject(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		switch {
		case id == page.ActionFreezeProject && !m.window.IsFrozen(project.ProjectID):
			return page.ActionCmd(page.ActionTimeout, "froze "+project.DisplayName(), func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
		case id == page.ActionClearWarning:
			return page.ActionCmd(page.ActionTimeout, "cleared warning of "+project.DisplayName(), func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
		}
		return page.ActionCmd(page.ActionTimeout, "thawed "+project.DisplayName(), func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
	case page.ActionFreezeAll:
		return page.ActionCmd(page.ActionTimeout, "froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case page.ActionThawAll:
		return page.ActionCmd(page.ActionTimeout, "thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case page.ActionOpenBoard:
		if err := m.window.CanToggleProject(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		m.openPopUp(NewFormDomain("Open board", []FormFieldVo{
			{Label: "Name", Placeholder: "e.g. search"},
		}, func(values []string) (page.PopUpAnswerVo, tea.Cmd) {
			current, _ := m.window.CurrentProject()
			return page.PopUpAccepted, page.ChangeCmd(page.ActionTimeout, func(ctx context.Context) (tea.Msg, error) {
				opened, err := daemon.OpenBoard(ctx, current.ProjectID, strings.TrimSpace(values[0]))
				return boardOpenedMsg{board: opened}, err
			})
		}))
	case page.ActionCloseBoard:
		if err := m.window.CanToggleProject(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		board, found := m.pages.ShownBoard()
		if !found {
			return m.bottomLine.Show("there is no board to close", page.LevelWarning)
		}
		liveCount := m.window.LiveAgentCountOnBoard(board.ID)
		noun := "live agents"
		if liveCount == 1 {
			noun = "live agent"
		}
		question := fmt.Sprintf("Close board %s? %d %s will be stopped.", board.DisplayName(), liveCount, noun)
		m.openPopUp(NewConfirmDomain("Close board", question, func() tea.Cmd {
			return page.ActionCmd(closeBoardTimeout, "closed board "+board.DisplayName(), func(ctx context.Context) error {
				return daemon.CloseBoard(ctx, project.ProjectID, board.ID)
			})
		}))
	case page.ActionAnswerRemoval:
		if !m.removals.Reopen() {
			return m.bottomLine.Show("no worktree removal waits", page.LevelWarning)
		}
		m.overlay = overlayRemoval
	case page.ActionShowMessages:
		if m.isPopUpOpen(FocusMessages) {
			m.overlay = overlayNone
			return nil
		}
		if err := m.window.CanToggleProject(); err != nil {
			return m.bottomLine.Show(err.Error(), page.LevelWarning)
		}
		m.openPopUp(NewMessagesDomain(m.window, func(agentID string) tea.Cmd {
			return m.switchPage(boardsPage, page.TargetVo{AgentID: agentID})
		}))
		return m.refresh()
	case page.ActionShowKeys:
		if m.isPopUpOpen(FocusKeyList) {
			m.overlay = overlayNone
			return nil
		}
		m.openPopUp(NewKeyListDomain(m.pages.Current(), m.scope))
	case page.ActionRemoteSettings:
		return m.openRemoteSettings()
	case page.ActionRefresh:
		return m.refresh()
	case page.ActionQuit:
		return m.quit()
	}
	return nil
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
	if count := m.window.ResumableAgentCount(project.ProjectID); count > 0 {
		m.openPopUp(NewResumePromptDomain(project, count, func() tea.Cmd { return m.resumeProject(project) }))
		return nil
	}
	if intent == resumeAtOnce {
		return m.resumeProject(project)
	}
	return nil
}

func (m *Model) resumeProject(project window.ProjectDto) tea.Cmd {
	daemon := m.cfg.WindowProxy
	return page.ChangeCmd(resumeTimeout, func(ctx context.Context) (tea.Msg, error) {
		result, err := daemon.ResumeProject(ctx, project.ProjectID)
		return page.ActionDoneMsg{Text: result.Notice()}, err
	})
}

// applyRemovals takes over the waiting worktree removals. It asks about the next one only while the Developer
// navigates and no pop-up is open, so no key meant for something else can answer it, and closes the question once it no longer waits.
func (m *Model) applyRemovals(waiting []window.RemovalRequestDto) {
	if ended := m.removals.Apply(waiting); ended && m.overlay == overlayRemoval {
		// The next question waits for the next look, so one never turns into another under the Developer's eyes.
		m.overlay = overlayNone
		return
	}
	owner, ownsPopUps := m.pages.Current().(IPopUpOwner)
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
			return m.bottomLine.Show("the window is too small to show what is removed", page.LevelWarning)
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
	return page.ActionCmd(page.ActionTimeout, done+request.Branch, func(ctx context.Context) error { return daemon.AnswerRemoval(ctx, request.RequestID, approved) })
}

// merge merges the worktree through the Daemon and says on the bottom line how it ended: merged as which change, a
// conflict and its files, or the Daemon's reason. The text is made safe to draw when the status line paints it.
func (m *Model) merge(worktreeID string) tea.Cmd {
	daemon, name := m.cfg.WindowProxy, worktreeID
	if worktree, found := m.window.WorktreeByID(worktreeID); found {
		name = worktree.Branch
	}
	return page.ChangeCmd(mergeTimeout, func(ctx context.Context) (tea.Msg, error) {
		outcome, err := daemon.MergeWorktree(ctx, worktreeID)
		switch {
		case err != nil:
			return nil, fmt.Errorf("cannot merge %s: %w", name, err)
		case !outcome.Merged:
			return nil, errors.New(outcome.Summary(name))
		}
		return page.ActionDoneMsg{Text: outcome.Summary(name)}, nil
	})
}
