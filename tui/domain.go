package tui

import (
	"errors"
	"slices"
	"sort"
)

// Focus is the pane that receives movement keys.
type Focus int

// The panes that can take focus; the preview is display-only.
const (
	FocusRail Focus = iota
	FocusMiddle
)

// AgentRowVo is one line of the agent tree.
type AgentRowVo struct {
	Agent AgentDto
	Depth int
}

// The reasons an action is refused, shown verbatim in the status bar.
var (
	ErrSelectProject  = errors.New("select a project first")
	ErrOpenProject    = errors.New("open the project first")
	ErrSelectAgent    = errors.New("select an agent first")
	ErrSelectWorktree = errors.New("select a worktree first")
)

// WorkspaceDomain holds the last snapshot, the selection and the rules about what may run.
type WorkspaceDomain struct {
	snapshot          WorkspaceSnapshotDto
	selectedProjectID string
	selectedItemID    string
	focus             Focus
}

// NewWorkspaceDomain starts empty with the rail focused.
func NewWorkspaceDomain() *WorkspaceDomain {
	return &WorkspaceDomain{focus: FocusRail}
}

// Apply replaces the data, drops worktrees that do not belong to the selected project, and keeps the selection by id, falling back to the first project / first row.
func (w *WorkspaceDomain) Apply(snapshot WorkspaceSnapshotDto) {
	w.snapshot = snapshot
	if _, found := w.SelectedProject(); !found {
		w.selectedProjectID = ""
		if len(snapshot.Projects) > 0 {
			w.selectedProjectID = snapshot.Projects[0].ProjectID
		}
	}
	// Worktrees listed for another project's repository (a refresh that was already in flight) are not shown.
	if project, _ := w.SelectedProject(); snapshot.RepositoryPath != project.RootPath {
		w.snapshot.Worktrees = nil
	}
	if w.selectedRow() < 0 {
		w.selectedItemID = ""
	}
}

func (w *WorkspaceDomain) Projects() []ProjectDto { return w.snapshot.Projects }

func (w *WorkspaceDomain) Worktrees() []WorktreeDto { return w.snapshot.Worktrees }

func (w *WorkspaceDomain) Focus() Focus { return w.focus }

func (w *WorkspaceDomain) ToggleFocus() {
	if w.focus == FocusRail {
		w.focus = FocusMiddle
		return
	}
	w.focus = FocusRail
}

// SelectedProject is the project the middle column shows.
func (w *WorkspaceDomain) SelectedProject() (ProjectDto, bool) {
	for _, project := range w.snapshot.Projects {
		if project.ProjectID == w.selectedProjectID {
			return project, true
		}
	}
	return ProjectDto{}, false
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

// Warnings lists every flagged project's warning.
func (w *WorkspaceDomain) Warnings() []RateLimitWarningDto { return w.snapshot.Warnings }

// LiveAgentCount counts the project's agents that have not exited and are not waiting in the Spawn Queue.
func (w *WorkspaceDomain) LiveAgentCount(projectID string) int {
	count := 0
	for _, agent := range w.snapshot.Agents {
		if agent.ProjectID == projectID && agent.Status != AgentStatusExited && agent.Status != AgentStatusQueued {
			count++
		}
	}
	return count
}

// AgentRows lists the selected project's agents as a tree: roots have no parent in the project, children sit under
// their parent, siblings are ordered by creation.
func (w *WorkspaceDomain) AgentRows() []AgentRowVo {
	inProject := map[string]bool{}
	var agents []AgentDto
	for _, agent := range w.snapshot.Agents {
		if agent.ProjectID == w.selectedProjectID {
			agents = append(agents, agent)
			inProject[agent.AgentID] = true
		}
	}
	// Stable on the timestamp only: agents started in the same millisecond keep the Daemon's creation order.
	sort.SliceStable(agents, func(i, j int) bool { return agents[i].CreatedAtUnixMilli < agents[j].CreatedAtUnixMilli })

	children := map[string][]AgentDto{}
	var roots []AgentDto
	for _, agent := range agents {
		if agent.ParentAgentID == "" || !inProject[agent.ParentAgentID] {
			roots = append(roots, agent)
			continue
		}
		children[agent.ParentAgentID] = append(children[agent.ParentAgentID], agent)
	}

	var rows []AgentRowVo
	pending := make([]AgentRowVo, 0, len(agents))
	for i := len(roots) - 1; i >= 0; i-- {
		pending = append(pending, AgentRowVo{Agent: roots[i]})
	}
	for len(pending) > 0 {
		row := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		rows = append(rows, row)
		kids := children[row.Agent.AgentID]
		for i := len(kids) - 1; i >= 0; i-- {
			pending = append(pending, AgentRowVo{Agent: kids[i], Depth: row.Depth + 1})
		}
	}
	return rows
}

// SelectedRow is the cursor position across the agent rows followed by the worktree rows.
func (w *WorkspaceDomain) SelectedRow() int {
	return max(w.selectedRow(), 0)
}

func (w *WorkspaceDomain) SelectedAgent() (AgentDto, bool) {
	rows := w.AgentRows()
	if index := w.SelectedRow(); index < len(rows) {
		return rows[index].Agent, true
	}
	return AgentDto{}, false
}

func (w *WorkspaceDomain) SelectedWorktree() (WorktreeDto, bool) {
	index := w.SelectedRow() - len(w.AgentRows())
	if index >= 0 && index < len(w.snapshot.Worktrees) {
		return w.snapshot.Worktrees[index], true
	}
	return WorktreeDto{}, false
}

// MoveProject moves the project selection; a different project resets the row and forgets the old worktrees.
func (w *WorkspaceDomain) MoveProject(delta int) {
	projects := w.snapshot.Projects
	if len(projects) == 0 {
		return
	}
	current := 0
	for index, project := range projects {
		if project.ProjectID == w.selectedProjectID {
			current = index
		}
	}
	target := min(max(current+delta, 0), len(projects)-1)
	if target == current {
		return
	}
	w.selectedProjectID = projects[target].ProjectID
	w.selectedItemID = ""
	w.snapshot.Worktrees = nil
}

// MoveRow moves the cursor across agents then worktrees, clamped at both ends.
func (w *WorkspaceDomain) MoveRow(delta int) {
	ids := w.itemIDs()
	if len(ids) == 0 {
		return
	}
	w.selectedItemID = ids[min(max(w.SelectedRow()+delta, 0), len(ids)-1)]
}

func (w *WorkspaceDomain) CanStartAgent() error {
	project, found := w.SelectedProject()
	if !found {
		return ErrSelectProject
	}
	if !project.Open {
		return ErrOpenProject
	}
	return nil
}

func (w *WorkspaceDomain) CanStopAgent() error {
	if _, found := w.SelectedAgent(); !found {
		return ErrSelectAgent
	}
	return nil
}

func (w *WorkspaceDomain) CanAttach() error { return w.CanStopAgent() }

func (w *WorkspaceDomain) CanMerge() error {
	if _, found := w.SelectedWorktree(); !found {
		return ErrSelectWorktree
	}
	return nil
}

func (w *WorkspaceDomain) CanToggleProject() error {
	if _, found := w.SelectedProject(); !found {
		return ErrSelectProject
	}
	return nil
}

func (w *WorkspaceDomain) itemIDs() []string {
	var ids []string
	for _, row := range w.AgentRows() {
		ids = append(ids, row.Agent.AgentID)
	}
	for _, worktree := range w.snapshot.Worktrees {
		ids = append(ids, worktree.WorktreeID)
	}
	return ids
}

// selectedRow is the index of the selected item, -1 when it is gone; no selection means the first row.
func (w *WorkspaceDomain) selectedRow() int {
	if w.selectedItemID == "" {
		return 0
	}
	for index, id := range w.itemIDs() {
		if id == w.selectedItemID {
			return index
		}
	}
	return -1
}
