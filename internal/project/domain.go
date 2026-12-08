package project

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// Refusals a Project request can end with.
var (
	ErrFolderRequired           = domainerror.New(domainerror.InvalidArgument, "folder is required")
	ErrFolderNotAbsolute        = domainerror.New(domainerror.InvalidArgument, "folder must be an absolute path")
	ErrNotARepository           = domainerror.New(domainerror.InvalidArgument, "folder is not a repository")
	ErrProjectNameBlank         = domainerror.New(domainerror.InvalidArgument, "project name must not be blank")
	ErrProjectAlreadyRegistered = domainerror.New(domainerror.AlreadyExists, "repository already registered")
	ErrProjectNameTaken         = domainerror.New(domainerror.AlreadyExists, "project name already taken")
	ErrProjectNotFound          = domainerror.New(domainerror.NotFound, "project not found")
	ErrRepositoryMissing        = domainerror.New(domainerror.FailedPrecondition, "repository is missing")
	ErrProjectOpen              = domainerror.New(domainerror.FailedPrecondition, "project is open: close the project first")
)

// ProjectDomain is a registered repository and the rules about its identity.
type ProjectDomain struct {
	ProjectID string
	Name      string
	RootPath  string
}

// NewProjectDomain names a Project: the chosen name trimmed (blank is refused), else the top folder's own name.
func NewProjectDomain(projectID, rootPath string, chosenName *string) (ProjectDomain, error) {
	if chosenName == nil {
		return ProjectDomain{ProjectID: projectID, Name: filepath.Base(rootPath), RootPath: rootPath}, nil
	}
	name := strings.TrimSpace(*chosenName)
	if name == "" {
		return ProjectDomain{}, ErrProjectNameBlank
	}
	return ProjectDomain{ProjectID: projectID, Name: name, RootPath: rootPath}, nil
}

// ToEntity turns the Project into its persisted record.
func (p ProjectDomain) ToEntity() Project {
	return Project{ProjectID: p.ProjectID, Name: p.Name, RootPath: p.RootPath}
}

// ToDto shows the Project; a non-nil context means it is open.
func (p ProjectDomain) ToDto(context *ProjectContextDomain) ProjectDto {
	dto := ProjectDto{ProjectID: p.ProjectID, Name: p.Name, RootPath: p.RootPath}
	if context != nil {
		dto.IsOpen = true
		dto.OpenedAt = context.OpenedAt
	}
	return dto
}

// ProjectContextDomain is the isolated runtime space of one open Project.
type ProjectContextDomain struct {
	ProjectID string
	OpenedAt  time.Time
}
