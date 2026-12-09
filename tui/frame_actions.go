package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/workspace"
)

// runAction is the one handler behind every key and every palette entry, so availability checks are shared. Actions on
// what the page has focused go to the page.
func (m *Model) runAction(id string) tea.Cmd {
	daemon := m.cfg.WorkspaceProxy
	project, _ := m.workspace.CurrentProject()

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
		m.switcher = NewProjectSwitcherDomain(m.workspace.Projects(), project.ProjectID)
	case page.ActionCloseProject:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		if !project.Open {
			return m.setStatus("project is already closed", page.LevelWarning)
		}
		return m.call("closed project "+project.DisplayName(), func(ctx context.Context) error { return daemon.CloseProject(ctx, project.ProjectID) })
	case page.ActionStartAgent:
		if err := m.workspace.CanStartAgent(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		m.formAction = id
		m.overlay = overlayForm
		m.form = NewFormDomain("Start agent", []FormFieldVo{
			{Label: "Folder", Value: project.RootPath},
			{Label: "Program", Value: defaultProgram},
		})
	case page.ActionStopAgent, page.ActionZoom, page.ActionReviewChanges, page.ActionMergeWorktree:
		cmd, handled := m.page().RunAction(id)
		if !handled {
			return m.setStatus("open the Agents page first", page.LevelWarning)
		}
		return cmd
	case page.ActionFreezeProject, page.ActionThawProject, page.ActionClearWarning:
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		switch {
		case id == page.ActionFreezeProject && !m.workspace.IsFrozen(project.ProjectID):
			return m.call("froze "+project.DisplayName(), func(ctx context.Context) error { return daemon.Freeze(ctx, project.ProjectID) })
		case id == page.ActionClearWarning:
			return m.call("cleared warning of "+project.DisplayName(), func(ctx context.Context) error { return daemon.ClearRateLimitWarning(ctx, project.ProjectID) })
		}
		return m.call("thawed "+project.DisplayName(), func(ctx context.Context) error { return daemon.Thaw(ctx, project.ProjectID) })
	case page.ActionFreezeAll:
		return m.call("froze all projects", func(ctx context.Context) error { return daemon.Freeze(ctx, "") })
	case page.ActionThawAll:
		return m.call("thawed all projects", func(ctx context.Context) error { return daemon.Thaw(ctx, "") })
	case page.ActionShowMessages:
		if m.overlay == overlayMessages {
			m.overlay = overlayNone
			return nil
		}
		if err := m.workspace.CanToggleProject(); err != nil {
			return m.setStatus(err.Error(), page.LevelWarning)
		}
		m.overlay = overlayMessages
		m.messages = nil
		return m.refresh()
	case page.ActionShowKeys:
		if m.overlay == overlayKeys {
			m.overlay = overlayNone
			return nil
		}
		m.overlay = overlayKeys
	case page.ActionRefresh:
		return m.refresh()
	case page.ActionQuit:
		return m.quit()
	}
	return nil
}

// chooseProject makes the chosen project current, opening it first when it is closed.
func (m *Model) chooseProject(row SwitcherRowVo) tea.Cmd {
	m.overlay = overlayNone
	if row.IsAdd {
		return m.runAction(page.ActionAddProject)
	}
	m.workspace.SetCurrentProject(row.Project.ProjectID)
	m.messages = nil
	changed := m.broadcast(page.WorkspaceChangedMsg{})
	if row.Project.Open {
		return tea.Batch(changed, m.refresh())
	}
	daemon, project := m.cfg.WorkspaceProxy, row.Project
	return tea.Batch(changed, m.call("opened project "+project.DisplayName(), func(ctx context.Context) error { return daemon.OpenProject(ctx, project.ProjectID) }))
}

// submitForm runs the form's action. The program line of Start agent is split the way a shell splits words, so an
// argument may hold blanks in quotes; a line that cannot be split keeps the form open and says why.
func (m *Model) submitForm() tea.Cmd {
	values, action := m.form.Values(), m.formAction
	daemon := m.cfg.WorkspaceProxy
	if action == page.ActionAddProject {
		m.overlay = overlayNone
		request := workspace.RegisterProjectDto{Path: strings.TrimSpace(values[0]), Name: strings.TrimSpace(values[1])}
		return m.call("added project", func(ctx context.Context) error { return daemon.RegisterProject(ctx, request) })
	}

	commandLine, err := workspace.NewCommandLineVo(values[1])
	if err != nil {
		return m.setStatus(err.Error(), page.LevelWarning)
	}
	m.overlay = overlayNone
	if commandLine.Program == "" {
		commandLine.Program = defaultProgram
	}
	project, _ := m.workspace.CurrentProject()
	request := commandLine.ToStartAgentDto(project.ProjectID, strings.TrimSpace(values[0]))
	return m.call("started agent "+commandLine.Program, func(ctx context.Context) error { return daemon.StartAgent(ctx, request) })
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

// merge merges the worktree through the Daemon and says on the bottom line how it ended: merged as which change, a
// conflict and its files, or the Daemon's reason. The text is made safe to draw when the status line paints it.
func (m *Model) merge(worktreeID string) tea.Cmd {
	daemon, name := m.cfg.WorkspaceProxy, worktreeID
	if worktree, found := m.workspace.WorktreeByID(worktreeID); found {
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
