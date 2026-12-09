package worktree

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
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
	agents     IAgentPresenceReader
	projects   IProjectLister

	locksMutex sync.Mutex
	locks      map[string]*sync.Mutex

	listenersMutex sync.Mutex
	listeners      []IWorktreeRemovalListener
}

// NewWorktreeUseCase creates the use case around its outside dependencies.
func NewWorktreeUseCase(repository IWorktreeRepository, proxy IWorktreeProxy, agents IAgentPresenceReader, projects IProjectLister) *WorktreeUseCase {
	return &WorktreeUseCase{repository: repository, proxy: proxy, agents: agents, projects: projects, locks: map[string]*sync.Mutex{}}
}

// AddRemovalListener tells the listener whenever a worktree is gone; only the composition root calls it.
func (u *WorktreeUseCase) AddRemovalListener(listener IWorktreeRemovalListener) {
	u.listenersMutex.Lock()
	defer u.listenersMutex.Unlock()
	u.listeners = append(u.listeners, listener)
}

// refuseInUse refuses, naming them, while any agent that has not ended works in the worktree's folder.
func (u *WorktreeUseCase) refuseInUse(ctx context.Context, domain WorktreeDomain) error {
	names, err := u.agents.NamesWorkingIn(ctx, domain.CheckoutPath())
	if err != nil {
		return err
	}
	if len(names) > 0 {
		return ErrWorktreeInUse.WithDetail(strings.Join(names, ", "))
	}
	return nil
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
	domain, err := u.liveBase(ctx, record)
	if err != nil {
		return WorktreeDto{}, err
	}
	return domain.ToDto(), nil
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

// Remove deletes the worktree folder, its branch and its record. An agent working in it blocks it even when forced;
// unsaved edits block it unless forced.
func (u *WorktreeUseCase) Remove(ctx context.Context, dto RemoveWorktreeDto) error {
	record, err := u.repository.FindByID(ctx, dto.WorktreeID)
	if err != nil {
		return err
	}
	domain := record.ToDomain()
	defer u.lock(domain.RepositoryPath())()

	if err := u.refuseInUse(ctx, domain); err != nil {
		return err
	}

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
	// Worktrees cut from this branch are re-pointed while this record still exists, so a failure here leaves the
	// lineage intact for the next base lookup to walk.
	records, err := u.repository.ListByRepository(ctx, domain.RepositoryPath())
	if err != nil {
		return err
	}
	for _, record := range records {
		if repointed, moved := record.ToDomain().RepointedPast(domain); moved {
			if err := u.repository.UpdateBaseBranch(ctx, repointed.WorktreeID(), repointed.BaseBranch()); err != nil {
				return err
			}
		}
	}
	if err := u.repository.Delete(ctx, domain.WorktreeID()); err != nil {
		return err
	}
	u.listenersMutex.Lock()
	listeners := slices.Clone(u.listeners)
	u.listenersMutex.Unlock()
	for _, listener := range listeners {
		// The worktree is gone whatever the caller does next, so its listeners finish even if the caller goes away.
		listener.WorktreeRemoved(context.WithoutCancel(ctx), domain.WorktreeID())
	}
	return nil
}

// liveBase returns the worktree counted from a base branch that exists. The recorded base is kept while it exists;
// otherwise the repository lock is taken and the base is looked up again and stored.
func (u *WorktreeUseCase) liveBase(ctx context.Context, record *Worktree) (WorktreeDomain, error) {
	domain := record.ToDomain()
	baseExists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil || baseExists {
		return domain, err
	}
	defer u.lock(domain.RepositoryPath())()
	// Another request may have corrected the base, or a removal re-pointed it, while this one waited for the lock.
	current, err := u.repository.FindByID(ctx, domain.WorktreeID())
	if err != nil {
		return WorktreeDomain{}, err
	}
	return u.liveBaseLocked(ctx, current.ToDomain())
}

// liveBaseLocked keeps the recorded base branch while it exists. Once it is gone the worktree falls back to the branch
// that one was cut from, up the recorded chain, and finally to the repository's default branch; the new base is
// stored. The caller holds the repository lock.
func (u *WorktreeUseCase) liveBaseLocked(ctx context.Context, domain WorktreeDomain) (WorktreeDomain, error) {
	baseExists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), domain.BaseBranch())
	if err != nil || baseExists {
		return domain, err
	}
	records, err := u.repository.ListByRepository(ctx, domain.RepositoryPath())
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
		exists, err := u.proxy.BranchExists(ctx, domain.RepositoryPath(), candidate)
		if err != nil {
			return WorktreeDomain{}, err
		}
		if exists {
			base = candidate
			break
		}
	}
	if base == "" {
		if base, err = u.proxy.DefaultBranch(ctx, domain.RepositoryPath()); err != nil {
			return WorktreeDomain{}, err
		}
	}
	if err := u.repository.UpdateBaseBranch(ctx, domain.WorktreeID(), base); err != nil {
		return WorktreeDomain{}, err
	}
	return domain.WithBaseBranch(base), nil
}
