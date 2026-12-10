// Package worktree creates, lists and removes the git worktrees agents work in, keeps them under the Worktree Home, and
// forgets the ones whose folder is gone.
package worktree

import "time"

// Worktree is the stored record of one git worktree.
type Worktree struct {
	ID string `gorm:"primaryKey"`
	// ProjectID is empty for a record made before worktrees knew their Project, until it is adopted.
	ProjectID       string `gorm:"index"`
	RepositoryPath  string `gorm:"index"`
	RepositoryPlace string
	OwnerName       string
	Branch          string
	// BranchOrigin is "started" or "taken_over"; empty (a record made before origins were kept) reads as started.
	BranchOrigin string
	BaseBranch   string
	CheckoutPath string
	CreatedAt    time.Time
}

// ToDomain lifts the stored record into its domain model.
func (w Worktree) ToDomain() WorktreeDomain {
	return WorktreeDomain{
		worktreeID:      w.ID,
		projectID:       w.ProjectID,
		repositoryPath:  w.RepositoryPath,
		repositoryPlace: w.RepositoryPlace,
		ownerName:       w.OwnerName,
		branch:          w.Branch,
		branchOrigin:    BranchOrigin(w.BranchOrigin),
		baseBranch:      w.BaseBranch,
		checkoutPath:    w.CheckoutPath,
	}
}

// ToDto is the shape handed to callers.
func (w Worktree) ToDto() WorktreeDto {
	return w.ToDomain().ToDto()
}
