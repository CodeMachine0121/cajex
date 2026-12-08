package worktree

import "context"

// IWorktreeRepository stores worktree records.
type IWorktreeRepository interface {
	Create(ctx context.Context, record *Worktree) error
	// FindByID returns ErrWorktreeNotFound for an unknown identifier.
	FindByID(ctx context.Context, worktreeID string) (*Worktree, error)
	// ListByRepository returns the repository's records oldest first.
	ListByRepository(ctx context.Context, repositoryPath string) ([]Worktree, error)
	ListAll(ctx context.Context) ([]Worktree, error)
	Delete(ctx context.Context, worktreeID string) error
}

// IWorktreeProxy is every touch of git and of the repository's files.
type IWorktreeProxy interface {
	// RepositoryRoot returns the repository top folder, or ErrNotARepository.
	RepositoryRoot(ctx context.Context, path string) (string, error)
	// CurrentBranch returns the checked-out branch, or ErrNoCurrentBranch when HEAD is detached.
	CurrentBranch(ctx context.Context, repositoryPath string) (string, error)
	BranchExists(ctx context.Context, repositoryPath, branch string) (bool, error)
	// ReadExcludeList returns the private ignore list, "" when it does not exist.
	ReadExcludeList(ctx context.Context, repositoryPath string) (string, error)
	WriteExcludeList(ctx context.Context, repositoryPath, content string) error
	AddWorktree(ctx context.Context, dto AddWorktreeDto) error
	PathExists(ctx context.Context, path string) bool
	// HasUncommittedChanges includes untracked files.
	HasUncommittedChanges(ctx context.Context, checkoutPath string) (bool, error)
	// RemoveWorktree always forces: the use case owns the uncommitted-changes check. A missing folder is pruned instead.
	RemoveWorktree(ctx context.Context, repositoryPath, checkoutPath string) error
	// DeleteBranch deletes the branch; one that is already gone is not an error.
	DeleteBranch(ctx context.Context, repositoryPath, branch string) error
	Prune(ctx context.Context, repositoryPath string) error
}
