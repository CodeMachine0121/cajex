package project

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ProjectUseCase registers, finds, opens, closes and removes Projects, and is the only code that maps a folder to a
// Project Repository.
type ProjectUseCase struct {
	mutex      sync.Mutex
	repository IProjectRepository
	proxy      IRepositoryProxy
	registry   *ProjectContextRegistry
	// worktreeHome is never searched for repositories and is no place to cut a worktree from.
	worktreeHome string
	listeners    []IProjectCloseListener
	// openListeners and unregisterListeners are told, like listeners, after the lock is released.
	openListeners       []IProjectOpenListener
	registerListeners   []IProjectRegisterListener
	unregisterListeners []IProjectUnregisterListener
	activeAgents        IActiveAgentCounter
}

// NewProjectUseCase creates the use case; the registry is owned by it alone. worktreeHome is the folder worktrees are
// kept in (resolved), which is never taken for part of a Project.
func NewProjectUseCase(repository IProjectRepository, proxy IRepositoryProxy, registry *ProjectContextRegistry, worktreeHome string) *ProjectUseCase {
	return &ProjectUseCase{repository: repository, proxy: proxy, registry: registry, worktreeHome: worktreeHome}
}

// Register makes the folder, as chosen (links resolved, never widened to a repository), a closed Project. No Project
// Folder may be, hold or lie inside another one. The register listeners are told afterwards.
func (u *ProjectUseCase) Register(ctx context.Context, dto RegisterProjectDto) (ProjectDto, error) {
	if strings.TrimSpace(dto.Path) == "" {
		return ProjectDto{}, ErrFolderRequired
	}
	if !filepath.IsAbs(dto.Path) {
		return ProjectDto{}, ErrFolderNotAbsolute
	}
	registered, listeners, err := u.registerRecord(ctx, dto)
	if err != nil {
		return ProjectDto{}, err
	}
	// Listeners run after the lock is released: they may take a while and may call back into the use case.
	for _, listener := range listeners {
		listener.ProjectRegistered(ctx, registered.ProjectID)
	}
	return registered, nil
}

// registerRecord stores the new Project and returns it with the listeners to tell.
func (u *ProjectUseCase) registerRecord(ctx context.Context, dto RegisterProjectDto) (ProjectDto, []IProjectRegisterListener, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()

	rootPath, err := u.proxy.ResolveFolder(ctx, dto.Path)
	if err != nil {
		return ProjectDto{}, nil, err
	}
	registered, err := u.repository.List(ctx)
	if err != nil {
		return ProjectDto{}, nil, err
	}
	folder := NewProjectFolderDomain(rootPath)
	for _, other := range registered {
		switch folder.RelationTo(other.RootPath) {
		case FolderRelationSame:
			return ProjectDto{}, nil, ErrProjectAlreadyRegistered
		case FolderRelationInside:
			return ProjectDto{}, nil, ErrFolderInsideProject.WithSubject(other.Name)
		case FolderRelationHolds:
			return ProjectDto{}, nil, ErrFolderHoldsProject.WithSubject(other.Name)
		}
	}
	domain, err := NewProjectDomain(uuid.NewString(), rootPath, dto.Name)
	if err != nil {
		return ProjectDto{}, nil, err
	}
	if _, err := u.repository.FindByName(ctx, domain.Name); err == nil {
		return ProjectDto{}, nil, ErrProjectNameTaken
	} else if !errors.Is(err, ErrProjectNotFound) {
		return ProjectDto{}, nil, err
	}
	if err := u.repository.Create(ctx, domain.ToEntity()); err != nil {
		return ProjectDto{}, nil, err
	}
	return u.withBranch(ctx, domain.ToDto(nil)), append([]IProjectRegisterListener(nil), u.registerListeners...), nil
}

// List shows every Project ordered by name.
func (u *ProjectUseCase) List(ctx context.Context) ([]ProjectDto, error) {
	records, err := u.repository.List(ctx)
	if err != nil {
		return nil, err
	}
	dtos := make([]ProjectDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, u.show(ctx, record.ToDomain()))
	}
	return dtos, nil
}

// Get shows the Project the reference (identifier or name) points at.
func (u *ProjectUseCase) Get(ctx context.Context, reference string) (ProjectDto, error) {
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	return u.show(ctx, domain), nil
}

// Open gives the Project a Project Context and tells the open listeners; opening an open Project changes nothing and
// tells nobody.
func (u *ProjectUseCase) Open(ctx context.Context, reference string) (ProjectDto, error) {
	dto, listeners, err := u.openContext(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	// Listeners run after the lock is released: they may take a while and may call back into the use case.
	for _, listener := range listeners {
		listener.ProjectOpened(ctx, dto.ProjectID)
	}
	return dto, nil
}

// openContext opens the Project and returns the listeners to tell, none when it was open already.
func (u *ProjectUseCase) openContext(ctx context.Context, reference string) (ProjectDto, []IProjectOpenListener, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return ProjectDto{}, nil, err
	}
	if existing, ok := u.registry.Get(domain.ProjectID); ok {
		return u.withBranch(ctx, domain.ToDto(&existing)), nil, nil
	}
	if _, err := u.proxy.ResolveFolder(ctx, domain.RootPath); err != nil {
		return ProjectDto{}, nil, ErrProjectFolderMissing
	}
	opened := u.registry.Open(domain.ProjectID, time.Now())
	return u.withBranch(ctx, domain.ToDto(&opened)), append([]IProjectOpenListener(nil), u.openListeners...), nil
}

// AddOpenListener tells the listener whenever a closed Project is opened; only the composition root calls it.
func (u *ProjectUseCase) AddOpenListener(listener IProjectOpenListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.openListeners = append(u.openListeners, listener)
}

// AddRegisterListener tells the listener whenever a Project is registered; only the composition root calls it.
func (u *ProjectUseCase) AddRegisterListener(listener IProjectRegisterListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.registerListeners = append(u.registerListeners, listener)
}

// AddUnregisterListener tells the listener whenever a Project is forgotten; only the composition root calls it.
func (u *ProjectUseCase) AddUnregisterListener(listener IProjectUnregisterListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.unregisterListeners = append(u.unregisterListeners, listener)
}

// AddCloseListener tells the listener whenever an open Project is closed; only the composition root calls it.
func (u *ProjectUseCase) AddCloseListener(listener IProjectCloseListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.listeners = append(u.listeners, listener)
}

// UseActiveAgentCounter sets the counter checked before a Project is forgotten; only the composition root calls it.
func (u *ProjectUseCase) UseActiveAgentCounter(counter IActiveAgentCounter) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.activeAgents = counter
}

// Close drops the Project's context and tells the close listeners; closing a closed Project changes nothing.
func (u *ProjectUseCase) Close(ctx context.Context, reference string) (ProjectDto, error) {
	dto, listeners, wasOpen, err := u.closeContext(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	// Listeners run after the lock is released: they may take a while and may call back into the use case.
	if wasOpen {
		for _, listener := range listeners {
			listener.ProjectClosed(ctx, dto.ProjectID)
		}
	}
	return dto, nil
}

func (u *ProjectUseCase) closeContext(ctx context.Context, reference string) (ProjectDto, []IProjectCloseListener, bool, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return ProjectDto{}, nil, false, err
	}
	_, wasOpen := u.registry.Get(domain.ProjectID)
	u.registry.Close(domain.ProjectID)
	return u.withBranch(ctx, domain.ToDto(nil)), append([]IProjectCloseListener(nil), u.listeners...), wasOpen, nil
}

// Unregister forgets a Project and tells its listeners: refused while any agent of the Project is active; an open
// Project is closed first (telling the close listeners) before the unregister listeners run. The folder on disk and
// the Project's worktrees are never touched.
func (u *ProjectUseCase) Unregister(ctx context.Context, reference string) error {
	projectID, wasOpen, closeListeners, unregisterListeners, err := u.unregisterRecord(ctx, reference)
	if err != nil {
		return err
	}
	if wasOpen {
		for _, listener := range closeListeners {
			listener.ProjectClosed(ctx, projectID)
		}
	}
	for _, listener := range unregisterListeners {
		listener.ProjectUnregistered(ctx, projectID)
	}
	return nil
}

// unregisterRecord checks for active agents, deletes the Project's record, closes its context when open and returns
// its identifier with the listeners to tell.
func (u *ProjectUseCase) unregisterRecord(ctx context.Context, reference string) (string, bool, []IProjectCloseListener, []IProjectUnregisterListener, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return "", false, nil, nil, err
	}
	if u.activeAgents != nil {
		active, err := u.activeAgents.CountActive(ctx, domain.ProjectID)
		if err != nil {
			return "", false, nil, nil, err
		}
		if active > 0 {
			return "", false, nil, nil, ErrProjectHasActiveAgents.Reworded(fmt.Sprintf("project %s still has active agents; stop them first", domain.Name))
		}
	}
	if err := u.repository.Delete(ctx, domain.ProjectID); err != nil {
		return "", false, nil, nil, err
	}
	_, wasOpen := u.registry.Get(domain.ProjectID)
	u.registry.Close(domain.ProjectID)
	return domain.ProjectID, wasOpen, append([]IProjectCloseListener(nil), u.listeners...), append([]IProjectUnregisterListener(nil), u.unregisterListeners...), nil
}

func (u *ProjectUseCase) show(ctx context.Context, domain ProjectDomain) ProjectDto {
	if opened, ok := u.registry.Get(domain.ProjectID); ok {
		return u.withBranch(ctx, domain.ToDto(&opened))
	}
	return u.withBranch(ctx, domain.ToDto(nil))
}

// withBranch adds the folder's current branch; a folder git cannot read simply shows no branch.
func (u *ProjectUseCase) withBranch(ctx context.Context, dto ProjectDto) ProjectDto {
	if branch, err := u.proxy.CurrentBranch(ctx, dto.RootPath); err == nil {
		dto.CurrentBranch = branch
	}
	return dto
}

// resolve finds a Project by identifier first, then by name.
func (u *ProjectUseCase) resolve(ctx context.Context, reference string) (ProjectDomain, error) {
	if strings.TrimSpace(reference) == "" {
		return ProjectDomain{}, ErrProjectNotFound
	}
	record, err := u.repository.FindByID(ctx, reference)
	if errors.Is(err, ErrProjectNotFound) {
		record, err = u.repository.FindByName(ctx, reference)
	}
	if err != nil {
		return ProjectDomain{}, err
	}
	return record.ToDomain(), nil
}
