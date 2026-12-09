package worktree

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
)

const (
	worktreeIDPrefix          = "wt-"
	mergedCommitDisplayLength = 12
)

// WorktreeUseCase sequences worktree creation, listing, removal and clean-up. Work on one repository never overlaps.
type WorktreeUseCase struct {
	repository IWorktreeRepository
	proxy      IWorktreeProxy

	locksMutex sync.Mutex
	locks      map[string]*sync.Mutex
}

// NewWorktreeUseCase creates the use case around its two outside dependencies.
func NewWorktreeUseCase(repository IWorktreeRepository, proxy IWorktreeProxy) *WorktreeUseCase {
	return &WorktreeUseCase{repository: repository, proxy: proxy, locks: map[string]*sync.Mutex{}}
}

// lock takes the repository's mutex and returns the function that releases it.
func (u *WorktreeUseCase) lock(repositoryPath string) func() {
	u.locksMutex.Lock()
	repositoryLock, found := u.locks[repositoryPath]
	if !found {
		repositoryLock = &sync.Mutex{}
		u.locks[repositoryPath] = repositoryLock
	}
	u.locksMutex.Unlock()
	repositoryLock.Lock()
	return repositoryLock.Unlock
}

// Create cuts a new worktree and branch for the owner inside the repository and records it.
func (u *WorktreeUseCase) Create(ctx context.Context, dto CreateWorktreeDto) (WorktreeDto, error) {
	if !filepath.IsAbs(dto.RepositoryPath) {
		return WorktreeDto{}, ErrRepositoryPathNotAbsolute
	}
	identifier := make([]byte, 4)
	if _, err := rand.Read(identifier); err != nil {
		return WorktreeDto{}, fmt.Errorf("generate worktree id: %w", err)
	}
	worktreeID := worktreeIDPrefix + hex.EncodeToString(identifier)
	if _, err := NewWorktreeDomain(worktreeID, dto.RepositoryPath, dto.OwnerName, dto.BaseBranch); err != nil {
		return WorktreeDto{}, err
	}

	root, err := u.proxy.RepositoryRoot(ctx, dto.RepositoryPath)
	if err != nil {
		return WorktreeDto{}, err
	}
	defer u.lock(root)()

	baseBranch := dto.BaseBranch
	if baseBranch == "" {
		baseBranch, err = u.proxy.CurrentBranch(ctx, root)
		if err != nil {
			return WorktreeDto{}, err
		}
	} else {
		baseExists, err := u.proxy.BranchExists(ctx, root, baseBranch)
		if err != nil {
			return WorktreeDto{}, err
		}
		if !baseExists {
			return WorktreeDto{}, ErrBaseBranchNotFound
		}
	}

	domain, err := NewWorktreeDomain(worktreeID, root, dto.OwnerName, baseBranch)
	if err != nil {
		return WorktreeDto{}, err
	}
	branchTaken, err := u.proxy.BranchExists(ctx, root, domain.Branch())
	if err != nil {
		return WorktreeDto{}, err
	}
	if branchTaken {
		return WorktreeDto{}, ErrWorktreeBranchExists
	}

	excludeContent, err := u.proxy.ReadExcludeList(ctx, root)
	if err != nil {
		return WorktreeDto{}, err
	}
	if updated, changed := NewExcludeListDomain(excludeContent).WithLine(excludeLine); changed {
		if err := u.proxy.WriteExcludeList(ctx, root, updated); err != nil {
			return WorktreeDto{}, err
		}
	}

	if err := u.proxy.AddWorktree(ctx, AddWorktreeDto{
		RepositoryPath: root,
		CheckoutPath:   domain.CheckoutPath(),
		Branch:         domain.Branch(),
		BaseBranch:     baseBranch,
	}); err != nil {
		return WorktreeDto{}, err
	}
	// The worktree now exists on disk: a client that goes away from here on must not leave it without a record.
	persistContext := context.WithoutCancel(ctx)
	if err := u.repository.Create(persistContext, domain.ToEntity()); err != nil {
		rollbackErr := errors.Join(
			u.proxy.RemoveWorktree(persistContext, root, domain.CheckoutPath()),
			u.proxy.DeleteBranch(persistContext, root, domain.Branch()),
		)
		return WorktreeDto{}, errors.Join(err, rollbackErr)
	}
	return domain.ToDto(), nil
}

// Get returns one worktree by identifier, or ErrWorktreeNotFound.
func (u *WorktreeUseCase) Get(ctx context.Context, worktreeID string) (WorktreeDto, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return WorktreeDto{}, err
	}
	return record.ToDto(), nil
}

// List returns the worktrees of the repository that holds the given path, oldest first.
func (u *WorktreeUseCase) List(ctx context.Context, repositoryPath string) ([]WorktreeDto, error) {
	if !filepath.IsAbs(repositoryPath) {
		return nil, ErrRepositoryPathNotAbsolute
	}
	root, err := u.proxy.RepositoryRoot(ctx, repositoryPath)
	if err != nil {
		return nil, err
	}
	records, err := u.repository.ListByRepository(ctx, root)
	if err != nil {
		return nil, err
	}
	dtos := make([]WorktreeDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, record.ToDto())
	}
	return dtos, nil
}

// Remove deletes the worktree folder, its branch and its record. Unsaved edits block it unless forced.
func (u *WorktreeUseCase) Remove(ctx context.Context, dto RemoveWorktreeDto) error {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return err
	}
	domain := record.ToDomain()
	defer u.lock(domain.RepositoryPath())()

	if !dto.Force && u.proxy.PathExists(ctx, domain.CheckoutPath()) {
		dirty, err := u.proxy.HasUncommittedChanges(ctx, domain.CheckoutPath())
		if err != nil {
			return err
		}
		if dirty {
			return ErrWorktreeHasUncommittedChanges
		}
	}
	return u.removeLocked(ctx, domain)
}

// removeLocked removes the folder, branch and record; the caller holds the repository lock.
func (u *WorktreeUseCase) removeLocked(ctx context.Context, domain WorktreeDomain) error {
	if err := u.proxy.RemoveWorktree(ctx, domain.RepositoryPath(), domain.CheckoutPath()); err != nil {
		return err
	}
	if err := u.proxy.DeleteBranch(ctx, domain.RepositoryPath(), domain.Branch()); err != nil {
		return err
	}
	return u.repository.Delete(ctx, domain.WorktreeID())
}

// Merge lands the worktree's saved work on its base branch as one change. A conflict is an answer, not a refusal:
// nothing changes and the conflicting files come back.
func (u *WorktreeUseCase) Merge(ctx context.Context, dto MergeWorktreeDto) (MergeResultDto, error) {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return MergeResultDto{}, err
	}
	domain := record.ToDomain()
	defer u.lock(domain.RepositoryPath())()

	if u.proxy.PathExists(ctx, domain.CheckoutPath()) {
		dirty, err := u.proxy.HasUncommittedChanges(ctx, domain.CheckoutPath())
		if err != nil {
			return MergeResultDto{}, err
		}
		if dirty {
			return MergeResultDto{}, ErrWorktreeHasUncommittedChanges
		}
	}
	baseExists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return MergeResultDto{}, err
	}
	if !baseExists {
		return MergeResultDto{}, ErrBaseBranchNotFound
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
	domain := record.ToDomain()
	baseExists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil {
		return nil, err
	}
	if !baseExists {
		return nil, ErrBaseBranchNotFound
	}
	return u.proxy.DiffStat(ctx, domain.RepositoryPath(), domain.BaseBranch(), domain.Branch())
}

// DiffStats counts what the worktree changed against its base branch.
func (u *WorktreeUseCase) DiffStats(ctx context.Context, worktreeID string) (DiffStatsDto, error) {
	record, err := u.repository.FindByID(ctx, worktreeID)
	if err != nil {
		return DiffStatsDto{}, err
	}
	return u.proxy.DiffStats(ctx, record.CheckoutPath, record.BaseBranch)
}

// CollectGarbage forgets every record whose folder is gone and tells git to prune what it still lists.
// A failing repository does not stop the others; the failures come back joined.
func (u *WorktreeUseCase) CollectGarbage(ctx context.Context) (GarbageCollectionDto, error) {
	records, err := u.repository.ListAll(ctx)
	if err != nil {
		return GarbageCollectionDto{}, err
	}
	repositoryOrder := make([]string, 0)
	recordsByRepository := map[string][]Worktree{}
	for _, record := range records {
		if _, seen := recordsByRepository[record.RepositoryPath]; !seen {
			repositoryOrder = append(repositoryOrder, record.RepositoryPath)
		}
		recordsByRepository[record.RepositoryPath] = append(recordsByRepository[record.RepositoryPath], record)
	}

	forgotten := 0
	var failures error
	for _, repositoryPath := range repositoryOrder {
		unlock := u.lock(repositoryPath)
		forgottenHere := 0
		for _, record := range recordsByRepository[repositoryPath] {
			if u.proxy.PathExists(ctx, record.CheckoutPath) {
				continue
			}
			if err := u.repository.Delete(ctx, record.ID); err != nil {
				failures = errors.Join(failures, err)
				continue
			}
			forgottenHere++
		}
		if forgottenHere > 0 && u.proxy.PathExists(ctx, repositoryPath) {
			failures = errors.Join(failures, u.proxy.Prune(ctx, repositoryPath))
		}
		unlock()
		forgotten += forgottenHere
	}
	return GarbageCollectionDto{ForgottenCount: forgotten}, failures
}
