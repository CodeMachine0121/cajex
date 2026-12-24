package worktree

import (
	"context"
)

// lockedRepository is one repository while its lock is held: nothing else works on it, and it cannot be locked again.
// It must be unlocked by whoever got it from WorktreeUseCase.lockRepository.
type lockedRepository struct {
	unlock    func()
	records   IWorktreeRepository
	proxy     IWorktreeProxy
	home      WorktreeHomeDomain
	listeners *removalListeners
}

// Unlock lets the next piece of work on the repository begin.
func (r *lockedRepository) Unlock() {
	r.unlock()
}

// LiveBase keeps the recorded base branch while it exists. Once it is gone the worktree falls back to the branch
// that one was cut from, up the recorded chain, and finally to the repository's default branch; the new base is
// stored.
func (r *lockedRepository) LiveBase(ctx context.Context, domain WorktreeDomain) (WorktreeDomain, error) {
	baseExists, err := r.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil || baseExists {
		return domain, err
	}
	records, err := r.records.ListByRepository(ctx, domain.RepositoryPath())
	if err != nil {
		return WorktreeDomain{}, err
	}
	recorded := make([]WorktreeDomain, 0, len(records))
	for _, record := range records {
		recorded = append(recorded, record.ToDomain())
	}
	base := ""
	for _, candidate := range NewBaseLineageDomain(recorded).Candidates(domain.BaseBranch()) {
		// The recorded base itself is known to be gone.
		if candidate == domain.BaseBranch() {
			continue
		}
		exists, err := r.proxy.BranchExists(ctx, domain.RepositoryPath(), candidate)
		if err != nil {
			return WorktreeDomain{}, err
		}
		if exists {
			base = candidate
			break
		}
	}
	if base == "" {
		if base, err = r.proxy.DefaultBranch(ctx, domain.RepositoryPath()); err != nil {
			return WorktreeDomain{}, err
		}
	}
	if err := r.records.UpdateBaseBranch(ctx, domain.WorktreeID(), base); err != nil {
		return WorktreeDomain{}, err
	}
	return domain.WithBaseBranch(base), nil
}

// RemovalLoss looks at what removing the worktree loses. Work counts as merged exactly as the clean-up judges it.
func (r *lockedRepository) RemovalLoss(ctx context.Context, domain WorktreeDomain) (RemovalLossVo, error) {
	var files []string
	if r.proxy.PathExists(ctx, domain.CheckoutPath()) {
		uncommitted, err := r.proxy.UncommittedFiles(ctx, domain.CheckoutPath())
		if err != nil {
			return RemovalLossVo{}, err
		}
		files = uncommitted
	}
	if !domain.OwnsBranch() {
		return NewRemovalLossVo(files, "", false), nil
	}
	exists, err := r.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.Branch())
	if err != nil {
		return RemovalLossVo{}, err
	}
	if !exists {
		return NewRemovalLossVo(files, "", false), nil
	}
	tip, err := r.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.Branch())
	if err != nil {
		return RemovalLossVo{}, err
	}
	if domain, err = r.LiveBase(ctx, domain); err != nil {
		return RemovalLossVo{}, err
	}
	merged, err := r.isMerged(ctx, domain)
	if err != nil {
		return RemovalLossVo{}, err
	}
	return NewRemovalLossVo(files, tip.CommitID(), !merged), nil
}

// Remove removes the folder, the branch when Cajex started it, and the record. A branch that was taken over is never
// deleted.
func (r *lockedRepository) Remove(ctx context.Context, domain WorktreeDomain) error {
	if err := r.proxy.RemoveWorktree(ctx, domain.RepositoryPath(), domain.CheckoutPath()); err != nil {
		return err
	}
	r.proxy.RemoveEmptyFolders(ctx, r.home.FoldersAbove(domain.CheckoutPath()))
	if domain.OwnsBranch() {
		if err := r.proxy.DeleteBranch(ctx, domain.RepositoryPath(), domain.Branch()); err != nil {
			return err
		}
	}
	// Worktrees cut from this branch are re-pointed while this record still exists, so a failure here leaves the
	// lineage intact for the next base lookup to walk.
	records, err := r.records.ListByRepository(ctx, domain.RepositoryPath())
	if err != nil {
		return err
	}
	for _, record := range records {
		if repointed, moved := record.ToDomain().RepointedPast(domain); moved {
			if err := r.records.UpdateBaseBranch(ctx, repointed.WorktreeID(), repointed.BaseBranch()); err != nil {
				return err
			}
		}
	}
	if err := r.records.Delete(ctx, domain.WorktreeID()); err != nil {
		return err
	}
	r.listeners.TellRemoved(ctx, domain.WorktreeID())
	return nil
}

// Merge lands the worktree's saved work on its base branch as one change, or answers the files that conflict. The
// result names the base branch the work was meant for, which may be another one than the recorded.
func (r *lockedRepository) Merge(ctx context.Context, domain WorktreeDomain, dto MergeWorktreeDto) (MergeResultDto, error) {
	if r.proxy.PathExists(ctx, domain.CheckoutPath()) {
		dirty, err := r.proxy.HasUncommittedChanges(ctx, domain.CheckoutPath())
		if err != nil {
			return MergeResultDto{}, err
		}
		if dirty {
			return MergeResultDto{}, ErrWorktreeHasUncommittedChanges
		}
	}
	domain, err := r.LiveBase(ctx, domain)
	if err != nil {
		return MergeResultDto{}, err
	}
	if dto.ApprovedBaseBranch != "" && domain.BaseBranch() != dto.ApprovedBaseBranch {
		return MergeResultDto{}, ErrMergeBaseChanged.WithDetail(domain.BaseBranch())
	}

	trial, err := r.tryMerge(ctx, domain)
	if err != nil {
		return MergeResultDto{}, err
	}
	if trial.merge.HasConflicts() {
		return MergeResultDto{Outcome: MergeOutcomeConflict, BaseBranch: domain.BaseBranch(), ConflictingPaths: trial.merge.ConflictingPaths()}, nil
	}
	if trial.ChangesNothing() {
		return MergeResultDto{}, ErrNothingToMerge
	}
	folder, open, err := r.proxy.CheckoutOfBranch(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return MergeResultDto{}, err
	}
	if open {
		dirty, err := r.proxy.HasUncommittedTrackedChanges(ctx, folder)
		if err != nil {
			return MergeResultDto{}, err
		}
		if dirty {
			return MergeResultDto{}, ErrBaseCheckoutHasUncommittedChanges.WithDetail(folder)
		}
	}

	commitID, err := r.proxy.CommitTree(ctx, domain.ToCommitTree(trial, dto.Message))
	if err != nil {
		return MergeResultDto{}, err
	}
	if open {
		err = r.proxy.FastForwardCheckout(ctx, folder, commitID)
	} else {
		err = r.proxy.UpdateBranch(ctx, domain.RepositoryPath(), domain.BaseBranch(), commitID, trial.base.CommitID())
	}
	if err != nil {
		return MergeResultDto{}, err
	}

	return MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: domain.BaseBranch(), MergedCommitID: commitID}, nil
}

// tryMerge merges the worktree's branch into its base branch, which must exist, without touching anything. The tip is
// read first and the merge made against that exact change, so the tree, the parent and the compare-and-swap value all
// come from the same commit even when someone commits on the base branch meanwhile.
func (r *lockedRepository) tryMerge(ctx context.Context, domain WorktreeDomain) (mergeTrialVo, error) {
	base, err := r.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return mergeTrialVo{}, err
	}
	merge, err := r.proxy.MergeTree(ctx, domain.RepositoryPath(), base.CommitID(), domain.Branch())
	if err != nil {
		return mergeTrialVo{}, err
	}
	return mergeTrialVo{base: base, merge: merge}, nil
}

// isMerged reports whether merging the worktree's branch into its base branch, which must exist, would change nothing.
func (r *lockedRepository) isMerged(ctx context.Context, domain WorktreeDomain) (bool, error) {
	trial, err := r.tryMerge(ctx, domain)
	if err != nil {
		return false, err
	}
	return trial.ChangesNothing(), nil
}
