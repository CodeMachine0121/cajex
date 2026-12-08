package worktree

// CreateWorktreeDto is what a caller gives to create a worktree. BaseBranch may be empty: the current branch is used.
type CreateWorktreeDto struct {
	RepositoryPath string
	OwnerName      string
	BaseBranch     string
}

// RemoveWorktreeDto is what a caller gives to remove a worktree. Force discards unsaved edits.
type RemoveWorktreeDto struct {
	WorktreeID string
	Force      bool
}

// WorktreeDto is a worktree as callers see it.
type WorktreeDto struct {
	WorktreeID     string
	RepositoryPath string
	OwnerName      string
	Branch         string
	BaseBranch     string
	CheckoutPath   string
}

// AddWorktreeDto is what the proxy needs to cut a new worktree and branch.
type AddWorktreeDto struct {
	RepositoryPath string
	CheckoutPath   string
	Branch         string
	BaseBranch     string
}

// GarbageCollectionDto reports one clean-up pass.
type GarbageCollectionDto struct {
	ForgottenCount int
}
