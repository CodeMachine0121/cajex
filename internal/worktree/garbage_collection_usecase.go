package worktree

import (
	"context"
	"errors"
	"slices"
)

// CollectGarbage cleans up after worktrees whose folder is gone, repository by repository under its lock, from the
// worktrees as they are recorded once the lock is held (a removal or a cut just before is never missed). A failing
// worktree or branch stays for the next round and does not stop the others; the failures come back joined. Every
// repository with a worktree and every Project Repository is visited; one that cannot be reached is skipped.
//
//  1. A worktree whose folder is gone and whose branch was taken over is forgotten; the branch is kept.
//     A worktree whose folder is gone is forgotten, with its branch, unless the branch holds work its base branch does
//     not contain. Work counts as merged exactly as Merge judges "nothing to merge" (Cajex lands work as one new
//     change, so the branch's own changes never become ancestors of the base): merging the branch into the base's tip
//     would change nothing. A conflict is unmerged work; a branch that is already gone holds none. The base falls back
//     like a merge's.
//  2. A worktree branch that no worktree owns any more (left behind by clean-ups of older versions), that is checked
//     out nowhere, and whose content the repository's default branch already holds (judged the same way) is deleted.
//     A repository without a default branch keeps every branch.
func (u *WorktreeUseCase) CollectGarbage(ctx context.Context) (GarbageCollectionDto, error) {
	records, err := u.repository.ListAll(ctx)
	if err != nil {
		return GarbageCollectionDto{}, err
	}
	projects, err := u.projects.List(ctx)
	if err != nil {
		return GarbageCollectionDto{}, err
	}
	repositoryOrder := make([]string, 0, len(records)+len(projects))
	for _, record := range records {
		repositoryOrder = append(repositoryOrder, record.RepositoryPath)
	}
	for _, registered := range projects {
		repositories, err := u.projects.Repositories(ctx, registered.ProjectID)
		if err != nil {
			// A Project whose folder cannot be read has no repository to visit this round.
			continue
		}
		for _, repository := range repositories {
			repositoryOrder = append(repositoryOrder, repository.Folder)
		}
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

		// 1. Forget the worktrees whose folder is gone.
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
		forgotten := map[string]bool{}
		for _, record := range current {
			if u.proxy.PathExists(ctx, record.CheckoutPath) {
				continue
			}
			domain := record.ToDomain()
			removed, err := forget(domain)
			failures = errors.Join(failures, err)
			if removed && err == nil {
				// Only a branch Cajex started may be reclaimed below.
				forgotten[record.Branch] = domain.OwnsBranch()
				result.ForgottenCount++
			}
		}

		// 2. Reclaim the branches no worktree owns.
		reclaim := func() (int, error) {
			branches, err := u.proxy.BranchesWithPrefix(ctx, repositoryPath, branchPrefix)
			if err != nil || len(branches) == 0 {
				return 0, err
			}
			branches = slices.DeleteFunc(branches, func(branch string) bool {
				return slices.ContainsFunc(current, func(record Worktree) bool { return record.Branch == branch && !forgotten[branch] })
			})
			if len(branches) == 0 {
				return 0, nil
			}
			baseBranch, err := u.proxy.DefaultBranch(ctx, repositoryPath)
			if errors.Is(err, ErrBaseBranchNotFound) {
				return 0, nil
			}
			if err != nil {
				return 0, err
			}
			tip, err := u.proxy.BranchTip(ctx, repositoryPath, baseBranch)
			if err != nil {
				return 0, err
			}
			reclaimed := 0
			var branchFailures error
			for _, branch := range branches {
				if branch == baseBranch {
					continue
				}
				_, checkedOut, err := u.proxy.CheckoutOfBranch(ctx, repositoryPath, branch)
				if err != nil || checkedOut {
					branchFailures = errors.Join(branchFailures, err)
					continue
				}
				merge, err := u.proxy.MergeTree(ctx, repositoryPath, tip.CommitID(), branch)
				if err != nil || merge.HasConflicts() || !tip.AlreadyContains(merge) {
					branchFailures = errors.Join(branchFailures, err)
					continue
				}
				if err := u.proxy.DeleteBranch(ctx, repositoryPath, branch); err != nil {
					branchFailures = errors.Join(branchFailures, err)
					continue
				}
				reclaimed++
			}
			return reclaimed, branchFailures
		}
		reclaimed, err := reclaim()
		failures = errors.Join(failures, err)
		result.ReclaimedBranchCount += reclaimed
		unlock()
	}
	return result, failures
}
