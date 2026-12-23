package worktree

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// IWorktreeRepository stores worktree records.
type IWorktreeRepository interface {
	Create(ctx context.Context, record *Worktree) error
	// FindByID returns ErrWorktreeNotFound for an unknown identifier.
	FindByID(ctx context.Context, worktreeID string) (*Worktree, error)
	// ListByRepository returns the repository's records oldest first.
	ListByRepository(ctx context.Context, repositoryPath string) ([]Worktree, error)
	// ListByProject returns the Project's records oldest first.
	ListByProject(ctx context.Context, projectID string) ([]Worktree, error)
	ListAll(ctx context.Context) ([]Worktree, error)
	Delete(ctx context.Context, worktreeID string) error
	// UpdateBaseBranch records the branch the worktree now counts its changes from.
	UpdateBaseBranch(ctx context.Context, worktreeID, baseBranch string) error
	// UpdateProject records the Project and Repository Place of a record made before worktrees knew them.
	UpdateProject(ctx context.Context, worktreeID, projectID, repositoryPlace string) error
}

// IWorktreeProxy is every touch of git and of the repository's files.
type IWorktreeProxy interface {
	// RepositoryRoot returns the repository top folder, or ErrNotARepository.
	RepositoryRoot(ctx context.Context, path string) (string, error)
	// CurrentBranch returns the checked-out branch, or ErrNoCurrentBranch when HEAD is detached.
	CurrentBranch(ctx context.Context, repositoryPath string) (string, error)
	BranchExists(ctx context.Context, repositoryPath, branch string) (bool, error)
	// DefaultBranch returns the repository's main line of work (the branch origin/HEAD names, else main or master,
	// else the branch checked out in the repository folder), or ErrBaseBranchNotFound when none of them exists.
	DefaultBranch(ctx context.Context, repositoryPath string) (string, error)
	// IsValidBranchName reports whether git accepts the name as a branch name.
	IsValidBranchName(ctx context.Context, branch string) (bool, error)
	// RemoteBranch returns the one remote-tracking branch of that name (refs/remotes/<remote>/<branch>), preferring
	// origin when several remotes have it; found is false when none has.
	RemoteBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error)
	// AddWorktree creates the folder (and its parents) and checks the branch out in it as the mode says.
	AddWorktree(ctx context.Context, dto AddWorktreeDto) error
	PathExists(ctx context.Context, path string) bool
	// FolderIsTaken reports whether something other than an empty folder is at the path.
	FolderIsTaken(ctx context.Context, path string) bool
	// RemoveEmptyFolders removes the folders in order while each is empty, and stops at the first that is not (or
	// cannot be removed); nothing is reported, an empty folder left behind only costs room.
	RemoveEmptyFolders(ctx context.Context, folders []string)
	// HasUncommittedChanges includes untracked files.
	HasUncommittedChanges(ctx context.Context, checkoutPath string) (bool, error)
	// UncommittedFiles lists the files with uncommitted changes, untracked ones included, relative to the folder.
	UncommittedFiles(ctx context.Context, checkoutPath string) ([]string, error)
	// RemoveWorktree always forces: the use case owns the uncommitted-changes check. A missing folder is pruned instead.
	RemoveWorktree(ctx context.Context, repositoryPath, checkoutPath string) error
	// DeleteBranch deletes the branch; one that is already gone is not an error.
	DeleteBranch(ctx context.Context, repositoryPath, branch string) error

	// BranchTip returns the latest change of the branch and its tree.
	BranchTip(ctx context.Context, repositoryPath, branch string) (BranchTipVo, error)
	// MergeTree merges the branch into the base revision (a branch name or a change id) in memory; no ref, index or
	// file is touched.
	MergeTree(ctx context.Context, repositoryPath, baseRevision, branch string) (MergeTreeVo, error)
	// CommitTree writes one change holding the tree on top of the parent; no ref points at it yet.
	CommitTree(ctx context.Context, dto CommitTreeDto) (string, error)
	// CheckoutOfBranch returns the folder where the branch is the current branch, if there is one.
	CheckoutOfBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error)
	// HasUncommittedTrackedChanges ignores untracked files.
	HasUncommittedTrackedChanges(ctx context.Context, checkoutPath string) (bool, error)
	// FastForwardCheckout moves the folder's branch and files to the change, or returns
	// ErrUntrackedFileWouldBeOverwritten / ErrBaseBranchMoved with nothing changed.
	FastForwardCheckout(ctx context.Context, checkoutPath, commitID string) error
	// UpdateBranch moves the branch only while it still points at oldCommitID, else ErrBaseBranchMoved.
	UpdateBranch(ctx context.Context, repositoryPath, branch, newCommitID, oldCommitID string) error
	// DiffStat lists the files the branch changed since it left the base branch.
	DiffStat(ctx context.Context, repositoryPath, baseBranch, branch string) ([]FileChangeDto, error)
	// DiffStats counts committed, uncommitted and new (not ignored) changes against where the checkout's branch left
	// baseBranch, without touching the checkout's own index. A missing base branch returns ErrBaseBranchNotFound.
	DiffStats(ctx context.Context, checkoutPath, baseBranch string) (DiffStatsDto, error)
}

// IAgentPresenceReader tells which agents still work in a folder.
type IAgentPresenceReader interface {
	// NamesWorkingIn returns the names, oldest first, of the agents that have not ended and start in the folder or in
	// a folder inside it.
	NamesWorkingIn(ctx context.Context, folder string) ([]string, error)
}

// IAgentReader names the agent that asks for a removal.
type IAgentReader interface {
	Get(ctx context.Context, agentID string) (agent.AgentDto, error)
}

// IWorktreeRemovalListener is told that a worktree is gone (removed, merged away or forgotten by clean-up), after its
// record was deleted. It must not call back into the worktree use case: the repository is still locked.
type IWorktreeRemovalListener interface {
	WorktreeRemoved(ctx context.Context, worktreeID string)
}

// IProjectLister lists the registered projects, so worktrees whose Project is unknown can be adopted.
type IProjectLister interface {
	List(ctx context.Context) ([]project.ProjectDto, error)
}

// IProjectReader finds a Project and the Project Repository a place belongs to, for the Developer's own requests.
type IProjectReader interface {
	// Get returns project.ErrProjectNotFound for an unknown identifier or name.
	Get(ctx context.Context, reference string) (project.ProjectDto, error)
	// ContainingProject returns project.ErrProjectNotFound when no Project Folder is or holds the folder.
	ContainingProject(ctx context.Context, folder string) (project.ProjectDto, error)
	Locate(ctx context.Context, dto project.LocatePlaceDto) (project.ProjectPlaceDto, error)
}
