package change

import (
	"context"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// IWorktreeProxy is every touch of git and of a Worktree folder the change feature needs.
type IWorktreeProxy interface {
	PathExists(ctx context.Context, path string) bool
	// ListChangedFiles lists the Range's changed files, sorted by path, each with counts in both whitespace modes.
	// A missing base branch (Ranges All and Committed) returns worktree.ErrBaseBranchNotFound.
	ListChangedFiles(ctx context.Context, query GitChangeQueryDto) ([]ChangedFileDto, error)
	// ReadFileDiff returns one listed file (matched by its listed path) with its hunks, and the new version's content
	// when asked. A path the Range did not change returns ErrFileNotChanged.
	ReadFileDiff(ctx context.Context, query GitFileQueryDto) (FileDiffDto, error)
	// Fingerprints returns, per relative path, a fingerprint of the file in the folder ("absent" when missing).
	// Links are never followed.
	Fingerprints(ctx context.Context, checkoutPath string, paths []string) (map[string]string, error)
}

// IViewedMarkRepository stores Viewed Marks.
type IViewedMarkRepository interface {
	// Save inserts the mark or replaces the one of the same Worktree and path.
	Save(ctx context.Context, mark *ViewedMark) error
	// Delete removes the mark; having none is fine.
	Delete(ctx context.Context, worktreeID, path string) error
	ListByWorktree(ctx context.Context, worktreeID string) ([]ViewedMark, error)
}

// IWorktreeReader finds a Worktree by identifier.
type IWorktreeReader interface {
	// Get returns worktree.ErrWorktreeNotFound for an unknown identifier.
	Get(ctx context.Context, worktreeID string) (worktree.WorktreeDto, error)
}

// IAgentReader finds an agent by identifier.
type IAgentReader interface {
	// Get returns agent.ErrAgentNotFound for an unknown identifier.
	Get(ctx context.Context, agentID string) (agent.AgentDto, error)
}

// IProjectReader finds a Project by identifier or Display Name.
type IProjectReader interface {
	// Get returns project.ErrProjectNotFound for an unknown reference.
	Get(ctx context.Context, reference string) (project.ProjectDto, error)
}
