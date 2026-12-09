package worktree

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/authorization"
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

	locksMutex sync.Mutex
	locks      map[string]*sync.Mutex
}

// NewWorktreeUseCase creates the use case around its outside dependencies.
func NewWorktreeUseCase(repository IWorktreeRepository, proxy IWorktreeProxy, agents IAgentPresenceReader) *WorktreeUseCase {
	return &WorktreeUseCase{repository: repository, proxy: proxy, agents: agents, locks: map[string]*sync.Mutex{}}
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
	return u.repository.Delete(ctx, domain.WorktreeID())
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

// CollectGarbage forgets every worktree whose folder is gone, together with its branch, unless the branch holds work
// its base branch does not contain. A repository that cannot be reached is skipped. A failing worktree stays for the
// next round and does not stop the others; the failures come back joined.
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
		if u.proxy.PathExists(ctx, repositoryPath) {
			for _, record := range recordsByRepository[repositoryPath] {
				if u.proxy.PathExists(ctx, record.CheckoutPath) {
					continue
				}
				removed, err := u.forgetVanishedLocked(ctx, record.ToDomain())
				failures = errors.Join(failures, err)
				if removed {
					forgotten++
				}
			}
		}
		unlock()
	}
	return GarbageCollectionDto{ForgottenCount: forgotten}, failures
}

// forgetVanishedLocked removes a worktree whose folder is gone when its branch holds no unmerged work, and reports
// whether it did. Work counts as merged exactly as Merge judges "nothing to merge" (Cajex lands work as one new change,
// so the branch's own changes never become ancestors of the base): merging the branch into the base's tip would change
// nothing. A conflict is unmerged work; a branch that is already gone holds none. The base it counts from falls back
// like a merge's. The caller holds the repository lock.
func (u *WorktreeUseCase) forgetVanishedLocked(ctx context.Context, domain WorktreeDomain) (bool, error) {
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
		if err != nil {
			return false, err
		}
		if merge.HasConflicts() || !tip.AlreadyContains(merge) {
			return false, nil
		}
	}
	if err := u.removeLocked(ctx, domain); err != nil {
		return false, err
	}
	return true, nil
}
