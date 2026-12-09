package project

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ProjectUseCase registers, finds, opens, closes and removes Projects.
type ProjectUseCase struct {
	mutex      sync.Mutex
	repository IProjectRepository
	proxy      IRepositoryProxy
	registry   *ProjectContextRegistry
	listeners  []IProjectCloseListener
}

// NewProjectUseCase creates the use case; the registry is owned by it alone.
func NewProjectUseCase(repository IProjectRepository, proxy IRepositoryProxy, registry *ProjectContextRegistry) *ProjectUseCase {
	return &ProjectUseCase{repository: repository, proxy: proxy, registry: registry}
}

// Register makes the repository containing the given folder a closed Project.
func (u *ProjectUseCase) Register(ctx context.Context, dto RegisterProjectDto) (ProjectDto, error) {
	if strings.TrimSpace(dto.Path) == "" {
		return ProjectDto{}, ErrFolderRequired
	}
	if !filepath.IsAbs(dto.Path) {
		return ProjectDto{}, ErrFolderNotAbsolute
	}
	u.mutex.Lock()
	defer u.mutex.Unlock()

	rootPath, err := u.proxy.TopLevel(ctx, dto.Path)
	if err != nil {
		return ProjectDto{}, err
	}
	if _, err := u.repository.FindByRootPath(ctx, rootPath); err == nil {
		return ProjectDto{}, ErrProjectAlreadyRegistered
	} else if !errors.Is(err, ErrProjectNotFound) {
		return ProjectDto{}, err
	}
	domain, err := NewProjectDomain(uuid.NewString(), rootPath, dto.Name)
	if err != nil {
		return ProjectDto{}, err
	}
	if _, err := u.repository.FindByName(ctx, domain.Name); err == nil {
		return ProjectDto{}, ErrProjectNameTaken
	} else if !errors.Is(err, ErrProjectNotFound) {
		return ProjectDto{}, err
	}
	if err := u.repository.Create(ctx, domain.ToEntity()); err != nil {
		return ProjectDto{}, err
	}
	return u.withBranch(ctx, domain.ToDto(nil)), nil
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

// Open gives the Project a Project Context; opening an open Project changes nothing.
func (u *ProjectUseCase) Open(ctx context.Context, reference string) (ProjectDto, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	if existing, ok := u.registry.Get(domain.ProjectID); ok {
		return u.withBranch(ctx, domain.ToDto(&existing)), nil
	}
	rootPath, err := u.proxy.TopLevel(ctx, domain.RootPath)
	if err != nil || rootPath != domain.RootPath {
		return ProjectDto{}, ErrRepositoryMissing
	}
	opened := u.registry.Open(domain.ProjectID, time.Now())
	return u.withBranch(ctx, domain.ToDto(&opened)), nil
}

// AddCloseListener tells the listener whenever an open Project is closed; only the composition root calls it.
func (u *ProjectUseCase) AddCloseListener(listener IProjectCloseListener) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.listeners = append(u.listeners, listener)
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

// Unregister forgets a closed Project; the repository on disk is never touched.
func (u *ProjectUseCase) Unregister(ctx context.Context, reference string) error {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return err
	}
	if _, ok := u.registry.Get(domain.ProjectID); ok {
		return ErrProjectOpen
	}
	return u.repository.Delete(ctx, domain.ProjectID)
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
