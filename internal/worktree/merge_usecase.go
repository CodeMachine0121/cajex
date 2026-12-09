package worktree

import (
	"context"
	"errors"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// MergeTargetOf returns the base branch a merge of the worktree writes into (the base a merge would use, re-pointed
// when the recorded one is gone) and the worktree whose branch that is, if any. Branch names are matched regardless
// of letter case, so a branch that some file systems take for another one is never taken for nobody's.
func (u *WorktreeUseCase) MergeTargetOf(ctx context.Context, worktreeID string) (authorization.MergeTargetVo, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return authorization.MergeTargetVo{}, err
	}
	domain, err := u.liveBase(ctx, record)
	if err != nil {
		return authorization.MergeTargetVo{}, err
	}
	records, err := u.repository.ListByRepository(ctx, domain.RepositoryPath())
	if err != nil {
		return authorization.MergeTargetVo{}, err
	}
	target := authorization.MergeTargetVo{BaseBranch: domain.BaseBranch()}
	for _, candidate := range records {
		if candidate.ID != worktreeID && strings.EqualFold(candidate.Branch, domain.BaseBranch()) {
			target.WorktreeID = candidate.ID
			break
		}
	}
	return target, nil
}

// Merge lands the worktree's saved work on its base branch as one change. A conflict is an answer, not a refusal:
// nothing changes and the conflicting files come back. A merge that would also remove the worktree is refused up
// front while an agent works in it, so nothing is merged.
func (u *WorktreeUseCase) Merge(ctx context.Context, dto MergeWorktreeDto) (MergeResultDto, error) {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return MergeResultDto{}, err
	}
	defer u.lock(record.RepositoryPath)()
	// A removal that held the lock meanwhile may have re-pointed the base: read the record again under the lock.
	if record, err = u.repository.FindByID(ctx, dto.WorktreeID); err != nil {
		return MergeResultDto{}, err
	}
	domain := record.ToDomain()

	if dto.Remove {
		if err := u.refuseInUse(ctx, domain); err != nil {
			return MergeResultDto{}, err
		}
	}

	if u.proxy.PathExists(ctx, domain.CheckoutPath()) {
		dirty, err := u.proxy.HasUncommittedChanges(ctx, domain.CheckoutPath())
		if err != nil {
			return MergeResultDto{}, err
		}
		if dirty {
			return MergeResultDto{}, ErrWorktreeHasUncommittedChanges
		}
	}
	if domain, err = u.liveBaseLocked(ctx, domain); err != nil {
		return MergeResultDto{}, err
	}
	if dto.ApprovedBaseBranch != "" && domain.BaseBranch() != dto.ApprovedBaseBranch {
		return MergeResultDto{}, ErrMergeBaseChanged.WithDetail(domain.BaseBranch())
	}

	// Read the tip first and merge against that exact change, so the tree, the parent and the compare-and-swap value
	// all come from the same commit even when someone commits on the base branch meanwhile.
	tip, err := u.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return MergeResultDto{}, err
	}
	merge, err := u.proxy.MergeTree(ctx, domain.RepositoryPath(), tip.CommitID(), domain.Branch())
	if err != nil {
		return MergeResultDto{}, err
	}
	if merge.HasConflicts() {
		return MergeResultDto{Outcome: MergeOutcomeConflict, BaseBranch: domain.BaseBranch(), ConflictingPaths: merge.ConflictingPaths()}, nil
	}
	if tip.AlreadyContains(merge) {
		return MergeResultDto{}, ErrNothingToMerge
	}
	folder, open, err := u.proxy.CheckoutOfBranch(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return MergeResultDto{}, err
	}
	if open {
		dirty, err := u.proxy.HasUncommittedTrackedChanges(ctx, folder)
		if err != nil {
			return MergeResultDto{}, err
		}
		if dirty {
			return MergeResultDto{}, ErrBaseCheckoutHasUncommittedChanges.WithDetail(folder)
		}
	}

	commitID, err := u.proxy.CommitTree(ctx, CommitTreeDto{
		RepositoryPath: domain.RepositoryPath(),
		TreeID:         merge.TreeID(),
		ParentCommitID: tip.CommitID(),
		Message:        domain.MergeMessage(dto.Message),
	})
	if err != nil {
		return MergeResultDto{}, err
	}
	if open {
		err = u.proxy.FastForwardCheckout(ctx, folder, commitID)
	} else {
		err = u.proxy.UpdateBranch(ctx, domain.RepositoryPath(), domain.BaseBranch(), commitID, tip.CommitID())
	}
	if err != nil {
		return MergeResultDto{}, err
	}

	result := MergeResultDto{Outcome: MergeOutcomeMerged, BaseBranch: domain.BaseBranch(), MergedCommitID: commitID}
	if dto.Remove {
		if err := u.removeLocked(ctx, domain); err != nil {
			return result, errors.Join(ErrMergedButNotRemoved.WithDetail(commitID[:min(len(commitID), mergedCommitDisplayLength)]), err)
		}
		result.Removed = true
	}
	return result, nil
}

// Diff lists the files the worktree's branch changed since it left its base branch.
func (u *WorktreeUseCase) Diff(ctx context.Context, worktreeID string) ([]FileChangeDto, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return nil, err
	}
	domain, err := u.liveBase(ctx, record)
	if err != nil {
		return nil, err
	}
	return u.proxy.DiffStat(ctx, domain.RepositoryPath(), domain.BaseBranch(), domain.Branch())
}

// DiffStats counts what the worktree changed against its base branch.
func (u *WorktreeUseCase) DiffStats(ctx context.Context, worktreeID string) (DiffStatsDto, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return DiffStatsDto{}, err
	}
	domain, err := u.liveBase(ctx, record)
	if err != nil {
		return DiffStatsDto{}, err
	}
	stats, err := u.proxy.DiffStats(ctx, domain.CheckoutPath(), domain.BaseBranch())
	if err != nil {
		return DiffStatsDto{}, err
	}
	stats.BaseBranch = domain.BaseBranch()
	return stats, nil
}
