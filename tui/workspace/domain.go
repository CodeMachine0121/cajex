package workspace

import (
	"errors"
	"slices"
	"sort"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// The reasons an action is refused, shown verbatim on the bottom line.
var (
	ErrSelectProject  = errors.New("select a project first")
	ErrOpenProject    = errors.New("open the project first")
	ErrSelectAgent    = errors.New("select an agent first")
	ErrSelectWorktree = errors.New("select a worktree first")
)

// TileTitleVo is what an agent's tile title says besides its name and status.
type TileTitleVo struct {
	// Branch is the branch the agent works on; empty when the agent works in some other folder.
	Branch string
	// Counts are the lines the agent's worktree added and removed; nil for an agent without a worktree or before the
	// first counts arrived.
	Counts *ChangeCountsVo
	// Root is true for an agent nobody started.
	Root bool
}

// DisplayBranch is the branch made safe to draw: git allows characters in a branch name (C1 controls) that a terminal
// would act on, so they are dropped.
func (t TileTitleVo) DisplayBranch() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(t.Branch)
}

// WorkspaceDomain holds the last snapshot, the current project and the rules about what may run.
type WorkspaceDomain struct {
	snapshot         WorkspaceSnapshotDto
	currentProjectID string
}

// NewWorkspaceDomain starts empty.
func NewWorkspaceDomain() *WorkspaceDomain {
	return &WorkspaceDomain{}
}

// Apply replaces the data and keeps the current project by id. With no current project the first open project (else the
// first registered one) becomes current; when the current project is gone the first project does. Worktrees listed for
// another project's repository (a refresh that was already in flight) are dropped.
func (w *WorkspaceDomain) Apply(snapshot WorkspaceSnapshotDto) {
	w.snapshot = snapshot
	if _, found := w.CurrentProject(); !found {
		w.currentProjectID = w.defaultProjectID(w.currentProjectID == "")
	}
	if project, _ := w.CurrentProject(); snapshot.RepositoryPath != project.RootPath {
		w.snapshot.Worktrees = nil
	}
}

func (w *WorkspaceDomain) defaultProjectID(preferOpen bool) string {
	projects := w.snapshot.Projects
	if len(projects) == 0 {
		return ""
	}
	if preferOpen {
		if index := slices.IndexFunc(projects, func(project ProjectDto) bool { return project.Open }); index >= 0 {
			return projects[index].ProjectID
		}
	}
	return projects[0].ProjectID
}

// Projects lists every registered project.
func (w *WorkspaceDomain) Projects() []ProjectDto { return w.snapshot.Projects }

// CurrentProject is the project every page shows.
func (w *WorkspaceDomain) CurrentProject() (ProjectDto, bool) {
	for _, project := range w.snapshot.Projects {
		if project.ProjectID == w.currentProjectID {
			return project, true
		}
	}
	return ProjectDto{}, false
}

// SetCurrentProject makes a registered project current and forgets the old project's worktrees.
func (w *WorkspaceDomain) SetCurrentProject(projectID string) {
	if _, found := w.CurrentProject(); found && w.currentProjectID == projectID {
		return
	}
	for _, project := range w.snapshot.Projects {
		if project.ProjectID == projectID {
			w.currentProjectID = projectID
			w.snapshot.Worktrees = nil
			return
		}
	}
}

// IsFrozen reports whether the project is frozen.
func (w *WorkspaceDomain) IsFrozen(projectID string) bool {
	return slices.Contains(w.snapshot.FrozenProjectIDs, projectID)
}

// Warning is the project's rate-limit warning, if it carries one.
func (w *WorkspaceDomain) Warning(projectID string) (RateLimitWarningDto, bool) {
	for _, warning := range w.snapshot.Warnings {
		if warning.ProjectID == projectID {
			return warning, true
		}
	}
	return RateLimitWarningDto{}, false
}

// RunningCount counts the current project's agents that are starting, running or frozen.
func (w *WorkspaceDomain) RunningCount() int {
	count := 0
	for _, agent := range w.AgentsOfCurrent() {
		if agent.Status == AgentStatusStarting || agent.Status == AgentStatusRunning || agent.Status == AgentStatusFrozen {
			count++
		}
	}
	return count
}

// AgentsOfCurrent lists the current project's agents, oldest first; agents started in the same millisecond keep the
// Daemon's order.
func (w *WorkspaceDomain) AgentsOfCurrent() []AgentDto {
	var agents []AgentDto
	for _, agent := range w.snapshot.Agents {
		if agent.ProjectID == w.currentProjectID {
			agents = append(agents, agent)
		}
	}
	sort.SliceStable(agents, func(i, j int) bool { return agents[i].CreatedAtUnixMilli < agents[j].CreatedAtUnixMilli })
	return agents
}

// WorktreesOfCurrent lists the current project's worktrees in the order the Daemon gave them.
func (w *WorkspaceDomain) WorktreesOfCurrent() []WorktreeDto { return w.snapshot.Worktrees }

// Ancestors maps every agent of the current project to the agent that started it.
func (w *WorkspaceDomain) Ancestors() map[string]string {
	ancestors := map[string]string{}
	for _, agent := range w.AgentsOfCurrent() {
		ancestors[agent.AgentID] = agent.ParentAgentID
	}
	return ancestors
}

// Worktrees lists the current project's worktrees, in the Daemon's order.
func (w *WorkspaceDomain) Worktrees() []WorktreeDto { return w.snapshot.Worktrees }

// WorktreeByID finds one of the current project's worktrees.
func (w *WorkspaceDomain) WorktreeByID(worktreeID string) (WorktreeDto, bool) {
	index := slices.IndexFunc(w.snapshot.Worktrees, func(worktree WorktreeDto) bool { return worktree.WorktreeID == worktreeID })
	if index < 0 {
		return WorktreeDto{}, false
	}
	return w.snapshot.Worktrees[index], true
}

// WorktreeOf is the worktree the agent works in, if it works in one.
func (w *WorkspaceDomain) WorktreeOf(agent AgentDto) (WorktreeDto, bool) {
	for _, worktree := range w.snapshot.Worktrees {
		if worktree.CheckoutPath != "" && worktree.CheckoutPath == agent.WorkingDirectory {
			return worktree, true
		}
	}
	return WorktreeDto{}, false
}

// TileTitle says which branch and which counts the agent's tile title shows: a worktree's branch and counts, the project
// folder's current branch, or nothing for any other folder.
func (w *WorkspaceDomain) TileTitle(agent AgentDto, counts map[string]ChangeCountsVo) TileTitleVo {
	title := TileTitleVo{Root: agent.ParentAgentID == ""}
	if worktree, found := w.WorktreeOf(agent); found {
		title.Branch = worktree.Branch
		if total, fetched := counts[worktree.WorktreeID]; fetched {
			title.Counts = &total
		}
		return title
	}
	if project, found := w.CurrentProject(); found && agent.WorkingDirectory == project.RootPath {
		title.Branch = project.CurrentBranch
	}
	return title
}

// CanStartAgent refuses while there is no current project or it is closed.
func (w *WorkspaceDomain) CanStartAgent() error {
	project, found := w.CurrentProject()
	if !found {
		return ErrSelectProject
	}
	if !project.Open {
		return ErrOpenProject
	}
	return nil
}

// CanToggleProject refuses while there is no current project.
func (w *WorkspaceDomain) CanToggleProject() error {
	if _, found := w.CurrentProject(); !found {
		return ErrSelectProject
	}
	return nil
}
