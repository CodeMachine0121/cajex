package project

import (
	"context"
	"path/filepath"
	"strings"
)

// ProjectUseCase registers, finds, opens, closes and removes Projects, and is the only code that maps a folder to a
// Project Repository.
type ProjectUseCase struct {
	projects  registeredProjects
	listeners projectListeners
	proxy     IRepositoryProxy
	// worktreeHome is never searched for repositories and is no place to cut a worktree from.
	worktreeHome string
}

// NewProjectUseCase creates the use case; the registry is owned by it alone. worktreeHome is the folder worktrees are
// kept in (resolved), which is never taken for part of a Project.
func NewProjectUseCase(repository IProjectRepository, proxy IRepositoryProxy, registry *ProjectContextRegistry, worktreeHome string) *ProjectUseCase {
	return &ProjectUseCase{
		projects: registeredProjects{repository: repository, proxy: proxy, registry: registry},
		proxy:    proxy, worktreeHome: worktreeHome,
	}
}

// AddRegisterListener tells the listener whenever a Project is registered; only the composition root calls it.
func (u *ProjectUseCase) AddRegisterListener(listener IProjectRegisterListener) {
	u.listeners.AddRegister(listener)
}

// AddOpenListener tells the listener whenever a closed Project is opened; only the composition root calls it.
func (u *ProjectUseCase) AddOpenListener(listener IProjectOpenListener) {
	u.listeners.AddOpen(listener)
}

// AddCloseListener tells the listener whenever an open Project is closed; only the composition root calls it.
func (u *ProjectUseCase) AddCloseListener(listener IProjectCloseListener) {
	u.listeners.AddClose(listener)
}

// AddUnregisterListener tells the listener whenever a Project is forgotten; only the composition root calls it.
func (u *ProjectUseCase) AddUnregisterListener(listener IProjectUnregisterListener) {
	u.listeners.AddUnregister(listener)
}

// SetActiveAgentCounter sets the counter checked before a Project is forgotten; only the composition root calls it.
func (u *ProjectUseCase) SetActiveAgentCounter(counter IActiveAgentCounter) {
	u.projects.SetActiveAgentCounter(counter)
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
	registered, err := u.projects.Add(ctx, dto)
	if err != nil {
		return ProjectDto{}, err
	}
	u.listeners.TellRegistered(ctx, registered.ProjectID)
	return registered, nil
}

// List shows every Project ordered by name.
func (u *ProjectUseCase) List(ctx context.Context) ([]ProjectDto, error) {
	records, err := u.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	dtos := make([]ProjectDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, u.projects.Describe(ctx, record.ToDomain()))
	}
	return dtos, nil
}

// Get shows the Project the reference (identifier or name) points at.
func (u *ProjectUseCase) Get(ctx context.Context, reference string) (ProjectDto, error) {
	domain, err := u.projects.Find(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	return u.projects.Describe(ctx, domain), nil
}

// Open gives the Project a Project Context and tells the open listeners; opening an open Project changes nothing and
// tells nobody.
func (u *ProjectUseCase) Open(ctx context.Context, reference string) (ProjectDto, error) {
	dto, wasClosed, err := u.projects.Open(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	if wasClosed {
		u.listeners.TellOpened(ctx, dto.ProjectID)
	}
	return dto, nil
}

// Close drops the Project's context and tells the close listeners; closing a closed Project changes nothing.
func (u *ProjectUseCase) Close(ctx context.Context, reference string) (ProjectDto, error) {
	dto, wasOpen, err := u.projects.Close(ctx, reference)
	if err != nil {
		return ProjectDto{}, err
	}
	if wasOpen {
		u.listeners.TellClosed(ctx, dto.ProjectID)
	}
	return dto, nil
}

// Unregister forgets a Project and tells its listeners: refused while any agent of the Project is active; an open
// Project is closed first (telling the close listeners) before the unregister listeners run. The folder on disk and
// the Project's worktrees are never touched.
func (u *ProjectUseCase) Unregister(ctx context.Context, reference string) error {
	projectID, wasOpen, err := u.projects.Delete(ctx, reference)
	if err != nil {
		return err
	}
	if wasOpen {
		u.listeners.TellClosed(ctx, projectID)
	}
	u.listeners.TellUnregistered(ctx, projectID)
	return nil
}
