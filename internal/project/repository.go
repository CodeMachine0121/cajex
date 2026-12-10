package project

import "context"

// IProjectRepository stores registered Projects. Lookups return ErrProjectNotFound when nothing matches.
type IProjectRepository interface {
	Create(ctx context.Context, record Project) error
	FindByID(ctx context.Context, projectID string) (*Project, error)
	FindByName(ctx context.Context, name string) (*Project, error)
	FindByRootPath(ctx context.Context, rootPath string) (*Project, error)
	List(ctx context.Context) ([]Project, error)
	Delete(ctx context.Context, projectID string) error
}

// IRepositoryProxy finds the repository a folder belongs to.
type IRepositoryProxy interface {
	// TopLevel returns the repository's top folder with links resolved, or ErrNotARepository.
	TopLevel(ctx context.Context, path string) (string, error)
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

// IProjectUnregisterListener is told when a Project has been forgotten, after its record is gone.
type IProjectUnregisterListener interface {
	ProjectUnregistered(ctx context.Context, projectID string)
}
