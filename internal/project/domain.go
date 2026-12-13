package project

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// Refusals a Project request can end with.
var (
	ErrFolderRequired    = domainerror.New(domainerror.InvalidArgument, "folder is required")
	ErrFolderNotAbsolute = domainerror.New(domainerror.InvalidArgument, "folder must be an absolute path")
	ErrFolderMissing     = domainerror.New(domainerror.InvalidArgument, "folder does not exist")
	ErrNotARepository    = domainerror.New(domainerror.InvalidArgument, "folder is not a repository")
	ErrProjectNameBlank  = domainerror.New(domainerror.InvalidArgument, "project name must not be blank")
	// ErrProjectNameNotAFolderName means the name cannot name the Project's folder in the Worktree Home.
	ErrProjectNameNotAFolderName = domainerror.New(domainerror.InvalidArgument, "project name must be usable as a folder name (no /, \\, . or ..)")
	ErrProjectAlreadyRegistered  = domainerror.New(domainerror.AlreadyExists, "folder already registered")
	// ErrFolderInsideProject and ErrFolderHoldsProject are refused with the other Project's name as their subject.
	ErrFolderInsideProject    = domainerror.New(domainerror.AlreadyExists, "folder lies inside the Project")
	ErrFolderHoldsProject     = domainerror.New(domainerror.AlreadyExists, "folder holds the Project")
	ErrProjectNameTaken       = domainerror.New(domainerror.AlreadyExists, "project name already taken")
	ErrProjectNotFound        = domainerror.New(domainerror.NotFound, "project not found")
	ErrProjectFolderMissing   = domainerror.New(domainerror.FailedPrecondition, "the Project's folder is missing")
	ErrProjectOpen            = domainerror.New(domainerror.FailedPrecondition, "project is open: close the project first")
	ErrProjectHasActiveAgents = domainerror.New(domainerror.FailedPrecondition, "project still has active agents; stop them first")

	ErrPlaceNotInRepository   = domainerror.New(domainerror.FailedPrecondition, "this place is not in a repository; name one")
	ErrProjectHasNoRepository = domainerror.New(domainerror.FailedPrecondition, "this Project has no repository")
	ErrPlaceOutsideProject    = domainerror.New(domainerror.InvalidArgument, "place is outside the Project")
	ErrPlaceInWorktreeHome    = domainerror.New(domainerror.InvalidArgument, "place is inside a worktree; name the repository")
)

// ProjectDomain is a registered Project Folder and the rules about its identity.
type ProjectDomain struct {
	ProjectID string
	Name      string
	RootPath  string
}

// NewProjectDomain names a Project: the chosen name trimmed (blank is refused), else the folder's own name. The name
// is one folder of the Worktree Home, so a name holding a path separator, or "." or "..", is refused.
func NewProjectDomain(projectID, rootPath string, chosenName *string) (ProjectDomain, error) {
	name := filepath.Base(rootPath)
	if chosenName != nil {
		name = strings.TrimSpace(*chosenName)
		if name == "" {
			return ProjectDomain{}, ErrProjectNameBlank
		}
	}
	if name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return ProjectDomain{}, ErrProjectNameNotAFolderName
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
