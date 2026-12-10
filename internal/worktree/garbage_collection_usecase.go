package worktree

import (
	"context"
	"errors"
	"slices"
)

// CollectGarbage cleans up after worktrees whose folder is gone, repository by repository under its lock, from the
// worktrees as they are recorded once the lock is held (a removal or a cut just before is never missed). A failing
// worktree stays for the next round and does not stop the others; the failures come back joined. Every repository with
// a recorded worktree is visited; one that cannot be reached is skipped.
//
// A worktree whose folder is gone and whose branch was taken over is forgotten; the branch is kept. One on a branch
// Cajex started is forgotten, with its branch, unless the branch holds work its base branch does not contain. Work
// counts as merged exactly as Merge judges "nothing to merge" (Cajex lands work as one new change, so the branch's own
// changes never become ancestors of the base): merging the branch into the base's tip would change nothing. A conflict
// is unmerged work; a branch that is already gone holds none. The base falls back like a merge's. No branch without a
// worktree is ever deleted: removing a worktree deletes its started branch before its record, and keeps the record
// when that fails, so the next round retries.
func (u *WorktreeUseCase) CollectGarbage(ctx context.Context) (GarbageCollectionDto, error) {
	records, err := u.repository.ListAll(ctx)
	if err != nil {
		return GarbageCollectionDto{}, err
	}
	repositoryOrder := make([]string, 0, len(records))
	for _, record := range records {
		repositoryOrder = append(repositoryOrder, record.RepositoryPath)
	}
	// Each repository once, in the order first named.
	seen := map[string]bool{}
	repositoryOrder = slices.DeleteFunc(repositoryOrder, func(repositoryPath string) bool {
		visited := seen[repositoryPath]
		seen[repositoryPath] = true
		return visited
	})

	result := GarbageCollectionDto{}
	var failures error
	for _, repositoryPath := range repositoryOrder {
		unlock := u.lock(repositoryPath)
		if !u.proxy.PathExists(ctx, repositoryPath) {
			unlock()
			continue
		}
		current, err := u.repository.ListByRepository(ctx, repositoryPath)
		if err != nil {
			failures = errors.Join(failures, err)
			unlock()
			continue
		}

		// Forget the worktrees whose folder is gone.
		forget := func(domain WorktreeDomain) (bool, error) {
			if !domain.OwnsBranch() {
				// The branch is kept whatever it holds, so forgetting the worktree loses nothing.
				return true, u.removeLocked(ctx, domain)
			}
			domain, err := u.liveBaseLocked(ctx, domain)
			if err != nil {
				return false, err
			}
			branchExists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.Branch())
			if err != nil {
				return false, err
			}
			if branchExists {
				tip, err := u.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.BaseBranch())
				if err != nil {
					return false, err
				}
				merge, err := u.proxy.MergeTree(ctx, domain.RepositoryPath(), tip.CommitID(), domain.Branch())
				if err != nil || merge.HasConflicts() || !tip.AlreadyContains(merge) {
					return false, err
				}
			}
			return true, u.removeLocked(ctx, domain)
		}
		for _, record := range current {
			if u.proxy.PathExists(ctx, record.CheckoutPath) {
				continue
			}
			removed, err := forget(record.ToDomain())
			failures = errors.Join(failures, err)
			if removed && err == nil {
				result.ForgottenCount++
			}
		}
		unlock()
	}
	return result, failures
}
