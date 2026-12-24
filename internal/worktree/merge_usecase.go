package worktree

import (
	"context"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// MergeTargetOf returns the base branch a merge of the worktree writes into (the base a merge would use, re-pointed
// when the recorded one is gone) and the worktree whose branch that is, if any. Branch names are matched regardless
// of letter case, so a branch that some file systems take for another one is never taken for nobody's.
func (u *WorktreeUseCase) MergeTargetOf(ctx context.Context, worktreeID string) (authorization.MergeTargetVo, error) {
	domain, err := u.withLiveBase(ctx, worktreeID)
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

// lockRecorded finds the worktree and locks its repository, which the caller must unlock.
func (u *WorktreeUseCase) lockRecorded(ctx context.Context, worktreeID string) (*lockedRepository, WorktreeDomain, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return nil, WorktreeDomain{}, err
	}
	repository := u.lockRepository(record.RepositoryPath)
	// A removal that held the lock meanwhile may have re-pointed the base: read the record again under the lock.
	if record, err = u.repository.FindByID(ctx, worktreeID); err != nil {
		repository.Unlock()
		return nil, WorktreeDomain{}, err
	}
	return repository, record.ToDomain(), nil
}

// Merge lands the worktree's saved work on its base branch as one change. A conflict is an answer, not a refusal:
// nothing changes and the conflicting files come back.
func (u *WorktreeUseCase) Merge(ctx context.Context, dto MergeWorktreeDto) (MergeResultDto, error) {
	repository, domain, err := u.lockRecorded(ctx, dto.WorktreeID)
	if err != nil {
		return MergeResultDto{}, err
	}
	defer repository.Unlock()
	return repository.Merge(ctx, domain, dto)
}

// MergeAndRemove merges like Merge and removes the worktree once its work has landed. It is refused up front while an
// agent works in the worktree, so nothing is merged then.
func (u *WorktreeUseCase) MergeAndRemove(ctx context.Context, dto MergeWorktreeDto) (MergeResultDto, error) {
	repository, domain, err := u.lockRecorded(ctx, dto.WorktreeID)
	if err != nil {
		return MergeResultDto{}, err
	}
	defer repository.Unlock()
	if err := u.checkNobodyWorksIn(ctx, domain); err != nil {
		return MergeResultDto{}, err
	}
	result, err := repository.Merge(ctx, domain, dto)
	if err != nil || result.Outcome != MergeOutcomeMerged {
		return result, err
	}
	// The merge may have found another base branch than the recorded one.
	if err := repository.Remove(ctx, domain.WithBaseBranch(result.BaseBranch)); err != nil {
		return result, result.NotRemoved(err)
	}
	result.Removed = true
	return result, nil
}

// Diff lists the files the worktree's branch changed since it left its base branch.
func (u *WorktreeUseCase) Diff(ctx context.Context, worktreeID string) ([]FileChangeDto, error) {
	domain, err := u.withLiveBase(ctx, worktreeID)
	if err != nil {
		return nil, err
	}
	return u.proxy.DiffStat(ctx, domain.RepositoryPath(), domain.BaseBranch(), domain.Branch())
}

// DiffStats counts what the worktree changed against its base branch.
func (u *WorktreeUseCase) DiffStats(ctx context.Context, worktreeID string) (DiffStatsDto, error) {
	domain, err := u.withLiveBase(ctx, worktreeID)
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
