package tui

// AgentStatus is the lifecycle state of an agent as the window shows it.
type AgentStatus string

// The lifecycle states an agent moves through.
const (
	AgentStatusStarting AgentStatus = "starting"
	AgentStatusRunning  AgentStatus = "running"
	AgentStatusExited   AgentStatus = "exited"
)

// ProjectDto is one registered project.
type ProjectDto struct {
	ProjectID string
	Name      string
	RootPath  string
	Open      bool
}

// AgentDto is one agent. ParentAgentID is empty while the Daemon does not record who started an agent.
type AgentDto struct {
	AgentID            string
	ProjectID          string
	ParentAgentID      string
	Name               string
	Status             AgentStatus
	ExitCode           *int
	CreatedAtUnixMilli int64
}

// WorktreeDto is one worktree of the selected project.
type WorktreeDto struct {
	WorktreeID string
	Branch     string
}

// WorkspaceSnapshotDto is everything one refresh learns from the Daemon.
type WorkspaceSnapshotDto struct {
	// RepositoryPath is the repository the worktrees were listed for ("" when none were asked for).
	RepositoryPath string
	Projects       []ProjectDto
	Agents         []AgentDto
	Worktrees      []WorktreeDto
}

// RegisterProjectDto is the input of adding a project.
type RegisterProjectDto struct {
	Path string
	Name string
}

// StartAgentDto is the input of starting an agent.
type StartAgentDto struct {
	ProjectID        string
	WorkingDirectory string
	Command          string
	Args             []string
}

// MergeResultDto is the outcome of merging a worktree.
type MergeResultDto struct {
	Succeeded bool
	Message   string
}
