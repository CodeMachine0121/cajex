// Package worktree creates, lists and removes the git worktrees agents work in, and forgets the ones whose folder is gone.
package worktree

import "time"

// Worktree is the stored record of one git worktree.
type Worktree struct {
	ID             string `gorm:"primaryKey"`
	RepositoryPath string `gorm:"index"`
	OwnerName      string
	Branch         string
	BaseBranch     string
	CheckoutPath   string
	CreatedAt      time.Time
}

// ToDomain lifts the stored record into its domain model.
func (w Worktree) ToDomain() WorktreeDomain {
	return WorktreeDomain{
		worktreeID:     w.ID,
		repositoryPath: w.RepositoryPath,
		ownerName:      w.OwnerName,
		branch:         w.Branch,
		baseBranch:     w.BaseBranch,
		checkoutPath:   w.CheckoutPath,
	}
}

// ToDto is the shape handed to callers.
func (w Worktree) ToDto() WorktreeDto {
	return w.ToDomain().ToDto()
}
