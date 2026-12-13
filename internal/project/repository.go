package project

import "context"

// IProjectRepository stores registered Projects. Lookups return ErrProjectNotFound when nothing matches.
type IProjectRepository interface {
	Create(ctx context.Context, record Project) error
	FindByID(ctx context.Context, projectID string) (*Project, error)
	FindByName(ctx context.Context, name string) (*Project, error)
	List(ctx context.Context) ([]Project, error)
	Delete(ctx context.Context, projectID string) error
}

// IRepositoryProxy finds folders and the repositories they belong to.
type IRepositoryProxy interface {
	// ResolveFolder returns the absolute folder with links resolved, or ErrFolderMissing when nothing is there or it is
	// not a folder.
	ResolveFolder(ctx context.Context, path string) (string, error)
	// TopLevel returns the repository's top folder with links resolved, or ErrNotARepository.
	TopLevel(ctx context.Context, path string) (string, error)
	// FindRepositories returns the top folders (absolute, links resolved) of the repositories found under the search's
	// start folder by its rules; the start folder itself is not one of them.
	FindRepositories(ctx context.Context, search RepositorySearchVo) ([]string, error)
	// CurrentBranch returns the branch checked out in the repository at path; empty when HEAD is detached.
	CurrentBranch(ctx context.Context, path string) (string, error)
}

// IProjectCloseListener is told when an open Project has been closed, after its context is gone.
type IProjectCloseListener interface {
	ProjectClosed(ctx context.Context, projectID string)
}

// IProjectOpenListener is told when a closed Project has been opened, after its context exists.
type IProjectOpenListener interface {
	ProjectOpened(ctx context.Context, projectID string)
}

// IProjectRegisterListener is told when a Project has been registered, after its record exists.
type IProjectRegisterListener interface {
	ProjectRegistered(ctx context.Context, projectID string)
}

// IProjectUnregisterListener is told when a Project has been forgotten, after its record is gone.
type IProjectUnregisterListener interface {
	ProjectUnregistered(ctx context.Context, projectID string)
}

// IActiveAgentCounter counts a Project's active agents (queued, starting, running or frozen) so a Project with live
// or waiting agents is never forgotten.
type IActiveAgentCounter interface {
	CountActive(ctx context.Context, projectID string) (int, error)
}
