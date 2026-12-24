package worktree

import (
	"context"
	"errors"
)

// ProjectIDOf is the Project a worktree belongs to; empty for an unknown worktree, so a caller cannot tell the two apart.
func (u *WorktreeUseCase) ProjectIDOf(ctx context.Context, worktreeID string) (string, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if errors.Is(err, ErrWorktreeNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return record.ProjectID, nil
}

// RefuseInUse refuses, naming them, while any agent that has not ended works in the worktree.
func (u *WorktreeUseCase) RefuseInUse(ctx context.Context, worktreeID string) error {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return err
	}
	return u.refuseInUse(ctx, record.ToDomain())
}

// PrepareRemoval refuses what Remove would refuse, and otherwise tells which worktree goes and what is lost with it.
// Nothing changes.
func (u *WorktreeUseCase) PrepareRemoval(ctx context.Context, dto RemoveWorktreeDto) (WorktreeDto, RemovalLossVo, error) {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	domain := record.ToDomain()
	defer u.repositoryLocks.Lock(domain.RepositoryPath())()
	if err := u.refuseInUse(ctx, domain); err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	loss, err := u.removalLossLocked(ctx, domain)
	if err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	if !dto.Force {
		if err := NewUncommittedFilesDomain(loss.Files()).RefuseLoss(); err != nil {
			return WorktreeDto{}, RemovalLossVo{}, err
		}
	}
	return domain.ToDto(), loss, nil
}

// removalLossLocked looks at what removing the worktree loses; the caller holds the repository lock. Work counts as
// merged exactly as the clean-up judges it.
func (u *WorktreeUseCase) removalLossLocked(ctx context.Context, domain WorktreeDomain) (RemovalLossVo, error) {
	var files []string
	if u.proxy.PathExists(ctx, domain.CheckoutPath()) {
		uncommitted, err := u.proxy.UncommittedFiles(ctx, domain.CheckoutPath())
		if err != nil {
			return RemovalLossVo{}, err
		}
		files = uncommitted
	}
	if !domain.OwnsBranch() {
		return NewRemovalLossVo(files, "", false), nil
	}
	exists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.Branch())
	if err != nil {
		return RemovalLossVo{}, err
	}
	if !exists {
		return NewRemovalLossVo(files, "", false), nil
	}
	tip, err := u.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.Branch())
	if err != nil {
		return RemovalLossVo{}, err
	}
	if domain, err = u.liveBaseLocked(ctx, domain); err != nil {
		return RemovalLossVo{}, err
	}
	merged, err := u.isMergedLocked(ctx, domain)
	if err != nil {
		return RemovalLossVo{}, err
	}
	return NewRemovalLossVo(files, tip.CommitID(), !merged), nil
}

// isMergedLocked reports whether merging the worktree's branch into its base branch, which must exist, would change
// nothing. The caller holds the repository lock.
func (u *WorktreeUseCase) isMergedLocked(ctx context.Context, domain WorktreeDomain) (bool, error) {
	base, err := u.proxy.BranchTip(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return false, err
	}
	merge, err := u.proxy.MergeTree(ctx, domain.RepositoryPath(), base.CommitID(), domain.Branch())
	if err != nil {
		return false, err
	}
	return !merge.HasConflicts() && base.AlreadyContains(merge), nil
}
