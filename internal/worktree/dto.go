package worktree

// CreateWorktreeDto is what a caller gives to create a worktree of a Project Repository. Branch may be empty: Cajex
// makes one up for the owner. BaseBranch may be empty: the branch the repository is on is used.
type CreateWorktreeDto struct {
	ProjectID       string
	ProjectName     string
	RepositoryPath  string
	RepositoryPlace string
	OwnerName       string
	Branch          string
	BaseBranch      string
}

// CreateAtPlaceDto is what the Developer gives to cut a worktree at a folder inside a Project. Branch and BaseBranch
// may be empty, as for CreateWorktreeDto.
type CreateAtPlaceDto struct {
	Folder     string
	OwnerName  string
	Branch     string
	BaseBranch string
}

// RemoveWorktreeDto is what a caller gives to remove a worktree. Force discards unsaved edits.
type RemoveWorktreeDto struct {
	WorktreeID string
	Force      bool
}

// WorktreeDto is a worktree as callers see it.
type WorktreeDto struct {
	WorktreeID      string
	ProjectID       string
	RepositoryPath  string
	RepositoryPlace string
	OwnerName       string
	Branch          string
	// BranchOrigin is "started" or "taken_over".
	BranchOrigin string
	BaseBranch   string
	CheckoutPath string
}

// AddWorktreeDto is what the proxy needs to cut a new worktree: start Branch from BaseBranch, check out the existing
// Branch, or make Branch follow RemoteRef, as Mode says.
type AddWorktreeDto struct {
	RepositoryPath string
	CheckoutPath   string
	Branch         string
	Mode           AddWorktreeMode
	BaseBranch     string
	RemoteRef      string
}

// GarbageCollectionDto reports one clean-up pass: the worktrees forgotten and the branches no worktree owned that were
// deleted.
type GarbageCollectionDto struct {
	ForgottenCount       int
	ReclaimedBranchCount int
}

// MergeWorktreeDto is what a caller gives to merge a worktree. Message may be empty; Remove drops the worktree after.
type MergeWorktreeDto struct {
	WorktreeID string
	Message    string
	Remove     bool
	// ApprovedBaseBranch, when set, is the only base branch the merge may write into: the one the caller was allowed
	// to write into when it was checked. Empty for the Developer.
	ApprovedBaseBranch string
}

// MergeOutcome tells how a merge ended.
type MergeOutcome int

const (
	// MergeOutcomeMerged means the base branch received the merged change.
	MergeOutcomeMerged MergeOutcome = iota + 1
	// MergeOutcomeConflict means nothing changed because files conflict.
	MergeOutcomeConflict
)

// MergeResultDto is the answer of a merge.
type MergeResultDto struct {
	Outcome          MergeOutcome
	BaseBranch       string
	MergedCommitID   string
	ConflictingPaths []string
	Removed          bool
}

// CommitTreeDto is what the proxy needs to make one change from a tree on top of a parent change.
type CommitTreeDto struct {
	RepositoryPath string
	TreeID         string
	ParentCommitID string
	Message        string
}

// FileChangeDto is one file of a diff summary. Binary files count as zero lines.
type FileChangeDto struct {
	Path         string
	AddedLines   int
	RemovedLines int
	Binary       bool
}

// DiffStatsDto counts what a worktree changed against the point where its branch left the base branch.
type DiffStatsDto struct {
	// BaseBranch is the branch the counts were taken against.
	BaseBranch   string
	FilesChanged int
	Insertions   int
	Deletions    int
}
