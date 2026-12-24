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

// CheckNotInUse refuses, naming them, while any agent that has not ended works in the worktree.
func (u *WorktreeUseCase) CheckNotInUse(ctx context.Context, worktreeID string) error {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return err
	}
	return u.checkNobodyWorksIn(ctx, record.ToDomain())
}

// PrepareRemoval refuses what Remove would refuse, and otherwise tells which worktree goes and what is lost with it.
// Nothing changes.
func (u *WorktreeUseCase) PrepareRemoval(ctx context.Context, dto RemoveWorktreeDto) (WorktreeDto, RemovalLossVo, error) {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	domain := record.ToDomain()
	repository := u.lockRepository(domain.RepositoryPath())
	defer repository.Unlock()
	if err := u.checkNobodyWorksIn(ctx, domain); err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	loss, err := repository.RemovalLoss(ctx, domain)
	if err != nil {
		return WorktreeDto{}, RemovalLossVo{}, err
	}
	if !dto.Force {
		if err := NewUncommittedFilesDomain(loss.Files()).CheckLoss(); err != nil {
			return WorktreeDto{}, RemovalLossVo{}, err
		}
	}
	return domain.ToDto(), loss, nil
}
