package project

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// registeredProjects are the Projects on record and which of them are open. Add, Open, Close and Delete each finish
// before the next begins; the others only read, and take no lock.
type registeredProjects struct {
	mutex        sync.Mutex
	repository   IProjectRepository
	proxy        IRepositoryProxy
	registry     *ProjectContextRegistry
	activeAgents IActiveAgentCounter
}

// SetActiveAgentCounter sets the counter asked before a Project is deleted.
func (p *registeredProjects) SetActiveAgentCounter(counter IActiveAgentCounter) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.activeAgents = counter
}

// Add stores the folder as a new, closed Project; no Project Folder may be, hold or lie inside another one.
func (p *registeredProjects) Add(ctx context.Context, dto RegisterProjectDto) (ProjectDto, error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	rootPath, err := p.proxy.ResolveFolder(ctx, dto.Path)
	if err != nil {
		return ProjectDto{}, err
	}
	registered, err := p.repository.List(ctx)
	if err != nil {
		return ProjectDto{}, err
	}
	if err := NewProjectFolderDomain(rootPath).CheckOverlap(registered); err != nil {
		return ProjectDto{}, err
	}
	domain, err := NewProjectDomain(uuid.NewString(), rootPath, dto.Name)
	if err != nil {
		return ProjectDto{}, err
	}
	if _, err := p.repository.FindByName(ctx, domain.Name); err == nil {
		return ProjectDto{}, ErrProjectNameTaken
	} else if !errors.Is(err, ErrProjectNotFound) {
		return ProjectDto{}, err
	}
	if err := p.repository.Create(ctx, domain.ToEntity()); err != nil {
		return ProjectDto{}, err
	}
	return p.Describe(ctx, domain), nil
}

// Open gives the Project a Project Context and tells whether it was closed before.
func (p *registeredProjects) Open(ctx context.Context, reference string) (project ProjectDto, wasClosed bool, err error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	domain, err := p.Find(ctx, reference)
	if err != nil {
		return ProjectDto{}, false, err
	}
	if _, isOpen := p.registry.Get(domain.ProjectID); isOpen {
		return p.Describe(ctx, domain), false, nil
	}
	if _, err := p.proxy.ResolveFolder(ctx, domain.RootPath); err != nil {
		return ProjectDto{}, false, ErrProjectFolderMissing
	}
	p.registry.Open(domain.ProjectID, time.Now())
	return p.Describe(ctx, domain), true, nil
}

// Close drops the Project's context and tells whether it was open before.
func (p *registeredProjects) Close(ctx context.Context, reference string) (project ProjectDto, wasOpen bool, err error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	domain, err := p.Find(ctx, reference)
	if err != nil {
		return ProjectDto{}, false, err
	}
	wasOpen = p.registry.Close(domain.ProjectID)
	return p.Describe(ctx, domain), wasOpen, nil
}

// Delete forgets a Project without active agents, closing it, and tells whether it was open before.
func (p *registeredProjects) Delete(ctx context.Context, reference string) (projectID string, wasOpen bool, err error) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	domain, err := p.Find(ctx, reference)
	if err != nil {
		return "", false, err
	}
	if p.activeAgents != nil {
		active, err := p.activeAgents.CountActive(ctx, domain.ProjectID)
		if err != nil {
			return "", false, err
		}
		if active > 0 {
			return "", false, ErrProjectHasActiveAgents.Reworded(fmt.Sprintf("project %s still has active agents; stop them first", domain.Name))
		}
	}
	if err := p.repository.Delete(ctx, domain.ProjectID); err != nil {
		return "", false, err
	}
	return domain.ProjectID, p.registry.Close(domain.ProjectID), nil
}

// Find finds a Project by identifier first, then by name.
func (p *registeredProjects) Find(ctx context.Context, reference string) (ProjectDomain, error) {
	if strings.TrimSpace(reference) == "" {
		return ProjectDomain{}, ErrProjectNotFound
	}
	record, err := p.repository.FindByID(ctx, reference)
	if errors.Is(err, ErrProjectNotFound) {
		record, err = p.repository.FindByName(ctx, reference)
	}
	if err != nil {
		return ProjectDomain{}, err
	}
	return record.ToDomain(), nil
}

// List returns the records of all Projects, ordered by name.
func (p *registeredProjects) List(ctx context.Context) ([]Project, error) {
	return p.repository.List(ctx)
}

// Describe is the Project as clients see it: whether it is open, and its folder's current branch, which is left out
// when git cannot read the folder.
func (p *registeredProjects) Describe(ctx context.Context, domain ProjectDomain) ProjectDto {
	dto := domain.ToDto(nil)
	if opened, isOpen := p.registry.Get(domain.ProjectID); isOpen {
		dto = domain.ToDto(&opened)
	}
	if branch, err := p.proxy.CurrentBranch(ctx, domain.RootPath); err == nil {
		dto.CurrentBranch = branch
	}
	return dto
}
