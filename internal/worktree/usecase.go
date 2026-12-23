package worktree

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/project"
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
	places     IProjectReader
	home       WorktreeHomeDomain

	locksMutex sync.Mutex
	locks      map[string]*sync.Mutex

	listenersMutex sync.Mutex
	listeners      []IWorktreeRemovalListener
}

// NewWorktreeUseCase creates the use case around its outside dependencies; places finds the Project Repository a
// folder belongs to, and new worktrees are kept under home.
func NewWorktreeUseCase(repository IWorktreeRepository, proxy IWorktreeProxy, agents IAgentPresenceReader, projects IProjectLister,
	places IProjectReader, home WorktreeHomeDomain) *WorktreeUseCase {
	return &WorktreeUseCase{
		repository: repository, proxy: proxy, agents: agents, projects: projects, places: places, home: home, locks: map[string]*sync.Mutex{},
	}
}

// CreateAtPlace cuts a worktree, for the Developer, of the Project Repository holding the folder: the folder must lie
// inside a Project (ErrNotInProject) and in a repository of it. See Create for the branch and the folder.
func (u *WorktreeUseCase) CreateAtPlace(ctx context.Context, dto CreateAtPlaceDto) (WorktreeDto, error) {
	if !filepath.IsAbs(dto.Folder) {
		return WorktreeDto{}, ErrRepositoryPathNotAbsolute
	}
	owner, err := u.places.ContainingProject(ctx, dto.Folder)
	if errors.Is(err, project.ErrProjectNotFound) {
		return WorktreeDto{}, ErrNotInProject
	}
	if err != nil {
		return WorktreeDto{}, err
	}
	place, err := u.places.Locate(ctx, project.LocatePlaceDto{ProjectID: owner.ProjectID, Place: dto.Folder})
	if err != nil {
		return WorktreeDto{}, err
	}
	return u.Create(ctx, CreateWorktreeDto{
		ProjectID: place.ProjectID, ProjectName: place.ProjectName, RepositoryPath: place.RepositoryFolder,
		RepositoryPlace: place.RepositoryPlace, OwnerName: dto.OwnerName, Branch: dto.Branch, BaseBranch: dto.BaseBranch,
	})
}

// ListOfProject returns the worktrees of every repository of the Project named by identifier or name, oldest first.
func (u *WorktreeUseCase) ListOfProject(ctx context.Context, reference string) ([]WorktreeDto, error) {
	owner, err := u.places.Get(ctx, reference)
	if err != nil {
		return nil, err
	}
	return u.ListByProject(ctx, owner.ProjectID)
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

// Create cuts a worktree of a Project Repository on a branch and records it. The branch is the one named (started from
// the base when it does not exist, taken over when it does, followed from the shared remote when only there, refused
// when in use elsewhere), else one made up for the owner under "cajex/". The folder is <Worktree Home>/<Project>/
// <Repository Place>/<branch>; nothing is written inside the repository's own folder.
func (u *WorktreeUseCase) Create(ctx context.Context, dto CreateWorktreeDto) (WorktreeDto, error) {
	if !filepath.IsAbs(dto.RepositoryPath) {
		return WorktreeDto{}, ErrRepositoryPathNotAbsolute
	}
	if dto.ProjectID == "" || dto.ProjectName == "" {
		return WorktreeDto{}, ErrNotInProject
	}
	// A branch is made up for the owner only when none is named, so only then must the owner's name make one.
	branch, madeUp := strings.TrimSpace(dto.Branch), false
	if branch == "" {
		madeUpBranch, err := NewOwnerNameDomain(dto.OwnerName).MadeUpBranch()
		if err != nil {
			return WorktreeDto{}, err
		}
		branch, madeUp = madeUpBranch, true
	} else {
		valid, err := u.proxy.IsValidBranchName(ctx, branch)
		if err != nil {
			return WorktreeDto{}, err
		}
		if !valid {
			return WorktreeDto{}, ErrBranchNameInvalid
		}
	}
	checkoutPath, err := u.home.CheckoutPath(dto.ProjectName, dto.RepositoryPlace, branch)
	if err != nil {
		return WorktreeDto{}, err
	}
	identifier := make([]byte, 4)
	if _, err := rand.Read(identifier); err != nil {
		return WorktreeDto{}, fmt.Errorf("generate worktree id: %w", err)
	}
	worktreeID := worktreeIDPrefix + hex.EncodeToString(identifier)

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

	plan := BranchPlanDomain{}
	if madeUp {
		// A made-up branch is always started: one that exists already is refused, as before.
		branchTaken, err := u.proxy.BranchExists(ctx, root, branch)
		if err != nil {
			return WorktreeDto{}, err
		}
		if branchTaken {
			return WorktreeDto{}, ErrWorktreeBranchExists
		}
		plan, _ = NewBranchPlanDomain(branch, BranchStateVo{})
	} else {
		state, err := u.branchState(ctx, root, branch)
		if err != nil {
			return WorktreeDto{}, err
		}
		if plan, err = NewBranchPlanDomain(branch, state); err != nil {
			return WorktreeDto{}, err
		}
	}
	// An empty folder is free: one left by an earlier worktree whose branch name nested inside it.
	if u.proxy.FolderIsTaken(ctx, checkoutPath) {
		return WorktreeDto{}, ErrWorktreeFolderExists.WithDetail(checkoutPath)
	}

	domain := NewWorktreeDomain(worktreeID, dto, root, branch, plan.Origin(), baseBranch, checkoutPath)
	if err := u.proxy.AddWorktree(ctx, AddWorktreeDto{
		RepositoryPath: root,
		CheckoutPath:   checkoutPath,
		Branch:         branch,
		Mode:           plan.Mode(),
		BaseBranch:     baseBranch,
		RemoteRef:      plan.RemoteRef(),
	}); err != nil {
		return WorktreeDto{}, err
	}
	// The worktree now exists on disk: a client that goes away from here on must not leave it without a record.
	persistContext := context.WithoutCancel(ctx)
	if err := u.repository.Create(persistContext, domain.ToEntity()); err != nil {
		rollbackErr := u.proxy.RemoveWorktree(persistContext, root, checkoutPath)
		if domain.OwnsBranch() {
			rollbackErr = errors.Join(rollbackErr, u.proxy.DeleteBranch(persistContext, root, branch))
		}
		return WorktreeDto{}, errors.Join(err, rollbackErr)
	}
	return domain.ToDto(), nil
}

// branchState reads what the repository knows of a named branch: on this machine (and where it is checked out), else
// on the shared remote.
func (u *WorktreeUseCase) branchState(ctx context.Context, root, branch string) (BranchStateVo, error) {
	localExists, err := u.proxy.BranchExists(ctx, root, branch)
	if err != nil {
		return BranchStateVo{}, err
	}
	if localExists {
		folder, inUse, err := u.proxy.CheckoutOfBranch(ctx, root, branch)
		if err != nil || !inUse {
			return BranchStateVo{LocalExists: true}, err
		}
		return BranchStateVo{LocalExists: true, InUseAt: folder}, nil
	}
	remoteRef, found, err := u.proxy.RemoteBranch(ctx, root, branch)
	if err != nil || !found {
		return BranchStateVo{}, err
	}
	return BranchStateVo{RemoteRef: remoteRef}, nil
}

// ListByProject returns the worktrees of every repository of the Project, oldest first.
func (u *WorktreeUseCase) ListByProject(ctx context.Context, projectID string) ([]WorktreeDto, error) {
	records, err := u.repository.ListByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	dtos := make([]WorktreeDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, record.ToDto())
	}
	return dtos, nil
}

// AdoptLegacy gives every record whose Project is unknown — made before worktrees knew their Project, or whose
// Project was removed — the Project whose folder holds its repository now, at that repository's Repository Place.
// Records already of a registered Project are left alone, so running it again changes nothing. A record no Project
// holds is left for a later round (the next Daemon start or Project registration); it keeps working by its repository.
func (u *WorktreeUseCase) AdoptLegacy(ctx context.Context) {
	records, err := u.repository.ListAll(ctx)
	if err != nil {
		slog.Error("list the worktrees to adopt", "error", err)
		return
	}
	projects, err := u.projects.List(ctx)
	if err != nil {
		slog.Error("list the projects that adopt worktrees", "error", err)
		return
	}
	for _, record := range records {
		if slices.ContainsFunc(projects, func(candidate project.ProjectDto) bool { return candidate.ProjectID == record.ProjectID }) {
			continue
		}
		owner, err := u.places.ContainingProject(ctx, record.RepositoryPath)
		if err != nil {
			continue
		}
		place, err := u.places.Locate(ctx, project.LocatePlaceDto{ProjectID: owner.ProjectID, Place: record.RepositoryPath})
		if err != nil {
			continue
		}
		if err := u.repository.UpdateProject(ctx, record.ID, owner.ProjectID, place.RepositoryPlace); err != nil {
			slog.Error("adopt a worktree", "worktree", record.ID, "error", err)
		}
	}
}

// ProjectRegistered adopts the worktrees the new Project holds (project.IProjectRegisterListener).
func (u *WorktreeUseCase) ProjectRegistered(ctx context.Context, _ string) {
	u.AdoptLegacy(ctx)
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

// Remove deletes the worktree folder, its branch (only one Cajex started) and its record. An agent working in it blocks it even when forced;
// unsaved edits block it unless forced, and the refusal names them.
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

	if dto.ApprovedLoss != nil {
		loss, err := u.removalLossLocked(ctx, domain)
		if err != nil {
			return err
		}
		if !loss.Equals(*dto.ApprovedLoss) {
			return ErrRemovalLossChanged
		}
	}
	if !dto.Force && u.proxy.PathExists(ctx, domain.CheckoutPath()) {
		paths, err := u.proxy.UncommittedFiles(ctx, domain.CheckoutPath())
		if err != nil {
			return err
		}
		if err := NewUncommittedFilesDomain(paths).RefuseLoss(); err != nil {
			return err
		}
	}
	return u.removeLocked(ctx, domain)
}

// removeLocked removes the folder, the branch when Cajex started it, and the record; the caller holds the repository
// lock. A branch that was taken over is never deleted.
func (u *WorktreeUseCase) removeLocked(ctx context.Context, domain WorktreeDomain) error {
	if err := u.proxy.RemoveWorktree(ctx, domain.RepositoryPath(), domain.CheckoutPath()); err != nil {
		return err
	}
	u.proxy.RemoveEmptyFolders(ctx, u.home.FoldersAbove(domain.CheckoutPath()))
	if domain.OwnsBranch() {
		if err := u.proxy.DeleteBranch(ctx, domain.RepositoryPath(), domain.Branch()); err != nil {
			return err
		}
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
