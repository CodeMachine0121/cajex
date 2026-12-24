package window

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
)

// The reasons an action is refused, shown verbatim on the bottom line.
var (
	ErrSelectProject  = errors.New("select a project first")
	ErrOpenProject    = errors.New("open the project first")
	ErrOpenBoard      = errors.New("open a board first (ctrl+k, Open board)")
	ErrSelectAgent    = errors.New("select an agent first")
	ErrSelectWorktree = errors.New("select a worktree first")
	// ErrNoRepository is the notice for reviewing an agent that works in no repository.
	ErrNoRepository = errors.New("this agent works in no repository")
)

// TileTitleVo is what an agent's tile title says besides its name and status.
type TileTitleVo struct {
	// Repository is the Repository Place of the repository the agent works in; empty for none, and for the repository
	// at the Project Folder itself (the only one there is then).
	Repository string
	// Branch is the branch the agent works on; empty when the agent works in some other folder.
	Branch string
	// Counts are the lines the agent's worktree added and removed; nil for an agent without a worktree or before the
	// first counts arrived.
	Counts *ChangeCountsVo
	// IsRoot is true for an agent nobody started.
	IsRoot bool
}

// View is the title as the tile's top edge shows it: " ● name STATUS · repository · branch +a −r · cannot be woken ".
func (t TileTitleVo) View(agent AgentDto) string {
	nameStyle := canvas.StyleTextBold
	if agent.Status == AgentStatusExited {
		nameStyle = canvas.StyleMuted.Bold(true)
	}
	title := " " + agent.StatusDot() + " " + nameStyle.Render(agent.DisplayName()) + " " + agent.StatusStyle().Render(agent.StatusWord())
	if label := agent.ResumeLabel(); label != "" {
		style := canvas.StyleMuted
		if agent.Resumable {
			style = canvas.StyleEmerald
		}
		title += " " + style.Render("· "+label)
	}
	if t.Repository != "" {
		title += canvas.StyleMuted.Render(" · " + t.DisplayRepository())
	}
	if t.Branch != "" {
		title += canvas.StyleMuted.Render(" · " + t.DisplayBranch())
	}
	if t.Counts != nil {
		title += " " + canvas.StyleEmerald.Render(fmt.Sprintf("+%d", t.Counts.Added)) + " " + canvas.StyleRose.Render(fmt.Sprintf("−%d", t.Counts.Removed))
	}
	if note := agent.Note(); note != "" {
		title += canvas.StyleAmber.Render(" · " + note)
	}
	return title + " "
}

// DisplayRepository is the Repository Place made safe to draw.
func (t TileTitleVo) DisplayRepository() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(t.Repository)
}

// DisplayBranch is the branch made safe to draw: git allows characters in a branch name (C1 controls) that a terminal
// would act on, so they are dropped.
func (t TileTitleVo) DisplayBranch() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(t.Branch)
}

// WindowDomain holds the last snapshot, the current project and the rules about what may run.
type WindowDomain struct {
	snapshot         WindowSnapshotDto
	currentProjectID string
}

// NewWindowDomain starts empty.
func NewWindowDomain() *WindowDomain {
	return &WindowDomain{}
}

// Apply replaces the data and keeps the current project by id. With no current project the first open project (else the
// first registered one) becomes current; when the current project is gone the first project does. Worktrees listed for
// another project (a refresh that was already in flight) are dropped, and so are its repositories.
func (w *WindowDomain) Apply(snapshot WindowSnapshotDto) {
	w.snapshot = snapshot
	if _, found := w.CurrentProject(); !found {
		isFirst := w.currentProjectID == ""
		w.currentProjectID = ""
		if len(snapshot.Projects) > 0 {
			w.currentProjectID = snapshot.Projects[0].ProjectID
		}
		if index := slices.IndexFunc(snapshot.Projects, func(project ProjectDto) bool { return project.Open }); isFirst && index >= 0 {
			w.currentProjectID = snapshot.Projects[index].ProjectID
		}
	}
	if project, _ := w.CurrentProject(); snapshot.ProjectID != project.ProjectID {
		w.forgetProjectLists()
	}
}

// forgetProjectLists drops what was listed for another project than the current one.
func (w *WindowDomain) forgetProjectLists() {
	w.snapshot.Boards = nil
	w.snapshot.Worktrees = nil
	w.snapshot.Repositories, w.snapshot.RepositoriesKnown = nil, false
}

// Projects lists every registered project.
func (w *WindowDomain) Projects() []ProjectDto { return w.snapshot.Projects }

// HasProject reports whether the Daemon still knows the project.
func (w *WindowDomain) HasProject(projectID string) bool {
	return slices.ContainsFunc(w.snapshot.Projects, func(project ProjectDto) bool { return project.ProjectID == projectID })
}

// CurrentProject is the project every page shows.
func (w *WindowDomain) CurrentProject() (ProjectDto, bool) {
	for _, project := range w.snapshot.Projects {
		if project.ProjectID == w.currentProjectID {
			return project, true
		}
	}
	return ProjectDto{}, false
}

// SetCurrentProject makes a registered project current and forgets the old project's worktrees.
func (w *WindowDomain) SetCurrentProject(projectID string) {
	if _, found := w.CurrentProject(); found && w.currentProjectID == projectID {
		return
	}
	for _, project := range w.snapshot.Projects {
		if project.ProjectID == projectID {
			w.currentProjectID = projectID
			w.forgetProjectLists()
			return
		}
	}
}

// IsFrozen reports whether the project is frozen.
func (w *WindowDomain) IsFrozen(projectID string) bool {
	return slices.Contains(w.snapshot.FrozenProjectIDs, projectID)
}

// WarningOf is the project's rate-limit warning, if it carries one.
func (w *WindowDomain) WarningOf(projectID string) (RateLimitWarningDto, bool) {
	for _, warning := range w.snapshot.Warnings {
		if warning.ProjectID == projectID {
			return warning, true
		}
	}
	return RateLimitWarningDto{}, false
}

// LiveAgentCount counts the current project's Live Agents: starting, running or frozen.
func (w *WindowDomain) LiveAgentCount() int {
	count := 0
	for _, agent := range w.AgentsOfCurrent() {
		if agent.IsLive() {
			count++
		}
	}
	return count
}

// ResumableAgentCount counts how many agents of the given project are currently resumable.
func (w *WindowDomain) ResumableAgentCount(projectID string) int {
	count := 0
	for _, agent := range w.snapshot.Agents {
		if agent.ProjectID == projectID && agent.Resumable {
			count++
		}
	}
	return count
}

// LiveAgentCountOnBoard counts the current project's Live Agents on the named Board id.
func (w *WindowDomain) LiveAgentCountOnBoard(boardID string) int {
	count := 0
	for _, agent := range w.AgentsOfCurrent() {
		if agent.BoardID == boardID && agent.IsLive() {
			count++
		}
	}
	return count
}

// BoardsOfCurrent lists the current project's open Boards in the order they were opened; returns nil when no project
// is current. A project may have no Board.
func (w *WindowDomain) BoardsOfCurrent() []BoardDto {
	if _, found := w.CurrentProject(); !found {
		return nil
	}
	return w.snapshot.Boards
}

// AddBoard appends a newly opened Board to the current snapshot so the UI reflects it before the next refresh.
func (w *WindowDomain) AddBoard(board BoardDto) {
	if _, found := w.CurrentProject(); !found {
		return
	}
	if slices.ContainsFunc(w.snapshot.Boards, func(existing BoardDto) bool { return existing.ID == board.ID }) {
		return
	}
	w.snapshot.Boards = append(w.snapshot.Boards, board)
}

// AgentsOfCurrent lists the current project's agents, oldest first; agents started in the same millisecond keep the
// Daemon's order.
func (w *WindowDomain) AgentsOfCurrent() []AgentDto {
	var agents []AgentDto
	for _, agent := range w.snapshot.Agents {
		if agent.ProjectID == w.currentProjectID {
			agents = append(agents, agent)
		}
	}
	slices.SortStableFunc(agents, func(a, b AgentDto) int { return cmp.Compare(a.CreatedAtUnixMilli, b.CreatedAtUnixMilli) })
	return agents
}

// AgentOfCurrent finds one of the current project's agents.
func (w *WindowDomain) AgentOfCurrent(agentID string) (AgentDto, bool) {
	for _, agent := range w.snapshot.Agents {
		if agent.AgentID == agentID && agent.ProjectID == w.currentProjectID {
			return agent, true
		}
	}
	return AgentDto{}, false
}

// Parents maps every agent of the current project to the agent that started it.
func (w *WindowDomain) Parents() map[string]string {
	parents := map[string]string{}
	for _, agent := range w.AgentsOfCurrent() {
		parents[agent.AgentID] = agent.ParentAgentID
	}
	return parents
}

// Worktrees lists the current project's worktrees, in the Daemon's order.
func (w *WindowDomain) Worktrees() []WorktreeDto { return w.snapshot.Worktrees }

// Repositories lists the current project's repositories, ordered by place.
func (w *WindowDomain) Repositories() []RepositoryDto { return w.snapshot.Repositories }

// WorksInNoRepository reports whether the folder is known to be in none of the current project's repositories; false
// while the repositories are not known yet.
func (w *WindowDomain) WorksInNoRepository(folder string) bool {
	_, found := w.RepositoryOf(folder)
	return w.snapshot.RepositoriesKnown && !found
}

// RepositoryOf is the place of the repository holding the folder: the repository whose folder is the folder or holds
// it. found is false for a folder in no repository of the current project.
func (w *WindowDomain) RepositoryOf(folder string) (string, bool) {
	for _, repository := range w.snapshot.Repositories {
		if folder == repository.Folder || strings.HasPrefix(folder, filepath.Clean(repository.Folder)+string(filepath.Separator)) {
			return repository.Place, true
		}
	}
	return "", false
}

// WorktreeByID finds one of the current project's worktrees.
func (w *WindowDomain) WorktreeByID(worktreeID string) (WorktreeDto, bool) {
	index := slices.IndexFunc(w.snapshot.Worktrees, func(worktree WorktreeDto) bool { return worktree.WorktreeID == worktreeID })
	if index < 0 {
		return WorktreeDto{}, false
	}
	return w.snapshot.Worktrees[index], true
}

// WorktreeOf is the worktree the agent works in, if it works in one.
func (w *WindowDomain) WorktreeOf(agent AgentDto) (WorktreeDto, bool) {
	for _, worktree := range w.snapshot.Worktrees {
		if worktree.CheckoutPath != "" && worktree.CheckoutPath == agent.WorkingDirectory {
			return worktree, true
		}
	}
	return WorktreeDto{}, false
}

// TileTitle says which repository, branch and counts the agent's tile title shows: a worktree's repository, branch and
// counts; the project folder's current branch; the repository holding the agent's folder; or nothing for a folder in no
// repository. The repository at the Project Folder itself is not named.
func (w *WindowDomain) TileTitle(agent AgentDto, counts map[string]ChangeCountsVo) TileTitleVo {
	title := TileTitleVo{IsRoot: agent.ParentAgentID == ""}
	if worktree, found := w.WorktreeOf(agent); found {
		title.Branch = worktree.Branch
		if worktree.RepositoryPlace != "." {
			title.Repository = worktree.RepositoryPlace
		}
		if total, fetched := counts[worktree.WorktreeID]; fetched {
			title.Counts = &total
		}
		return title
	}
	if project, found := w.CurrentProject(); found && agent.WorkingDirectory == project.RootPath {
		title.Branch = project.CurrentBranch
	}
	if place, found := w.RepositoryOf(agent.WorkingDirectory); found && place != "." {
		title.Repository = place
	}
	return title
}

// CheckProjectOpen refuses while there is no current project or it is closed.
func (w *WindowDomain) CheckProjectOpen() error {
	project, found := w.CurrentProject()
	if !found {
		return ErrSelectProject
	}
	if !project.Open {
		return ErrOpenProject
	}
	return nil
}

// CheckProjectChosen refuses while there is no current project.
func (w *WindowDomain) CheckProjectChosen() error {
	if _, found := w.CurrentProject(); !found {
		return ErrSelectProject
	}
	return nil
}
