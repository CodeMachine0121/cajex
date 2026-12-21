package shell

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// IShellRepository remembers the Terminals the Developer left open.
type IShellRepository interface {
	// Save remembers the Terminal, replacing what was remembered under its identifier.
	Save(ctx context.Context, record Shell) error
	// Delete forgets the Terminal; forgetting one that is not remembered is not an error.
	Delete(ctx context.Context, shellID string) error
	// ListByProject returns the Project's remembered Terminals, oldest opening first, then by identifier.
	ListByProject(ctx context.Context, projectID string) ([]Shell, error)
	DeleteByProject(ctx context.Context, projectID string) error
}

// IShellTabRepository remembers the tabs of the Terminals the Developer left open and how they are split.
type IShellTabRepository interface {
	// Save remembers the tab, replacing what was remembered under its identifier.
	Save(ctx context.Context, record ShellTab) error
	// Delete forgets the tab; forgetting one that is not remembered is not an error.
	Delete(ctx context.Context, tabID string) error
	// ListByProject returns the Project's remembered tabs by position.
	ListByProject(ctx context.Context, projectID string) ([]ShellTab, error)
	DeleteByProject(ctx context.Context, projectID string) error
}

// IShellProcessProxy starts a shell program in its own terminal and session.
type IShellProcessProxy interface {
	// Start returns agent.ErrWorkingDirectoryMissing when the folder is missing and a wrapped agent.ErrCannotStart otherwise.
	Start(spec agent.ProcessSpecDto) (agent.IRunningProcess, error)
}

// IProjectReader finds a project by identifier or name, says whether it is open, and finds its repositories.
type IProjectReader interface {
	// Get returns project.ErrProjectNotFound for an unknown reference.
	Get(ctx context.Context, reference string) (project.ProjectDto, error)
	Repositories(ctx context.Context, reference string) ([]project.ProjectRepositoryDto, error)
}

// IWorktreeLister lists the worktrees of a Project.
type IWorktreeLister interface {
	ListByProject(ctx context.Context, projectID string) ([]worktree.WorktreeDto, error)
}
