package shell

import (
	"errors"
	"slices"

	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// ShellPlaceReferenceVo names a place of a Project: one of its worktrees, one of its repositories, or, with neither, the
// Project Folder.
type ShellPlaceReferenceVo struct {
	WorktreeID      string
	RepositoryPlace string
}

// ProjectPlacesDomain is the places of one Project a shell can run in, as far as they were looked up. A lookup that
// failed leaves its places unknown, which is not the same as gone.
type ProjectPlacesDomain struct {
	rootPath        string
	worktrees       []worktree.WorktreeDto
	worktreesErr    error
	repositories    []project.ProjectRepositoryDto
	repositoriesErr error
}

// NewProjectPlacesDomain knows the Project Folder alone.
func NewProjectPlacesDomain(rootPath string) ProjectPlacesDomain {
	return ProjectPlacesDomain{rootPath: rootPath}
}

// WithWorktrees adds the outcome of looking up the Project's worktrees.
func (p ProjectPlacesDomain) WithWorktrees(worktrees []worktree.WorktreeDto, err error) ProjectPlacesDomain {
	p.worktrees, p.worktreesErr = worktrees, err
	return p
}

// WithRepositories adds the outcome of looking up the Project's repositories.
func (p ProjectPlacesDomain) WithRepositories(repositories []project.ProjectRepositoryDto, err error) ProjectPlacesDomain {
	p.repositories, p.repositoriesErr = repositories, err
	return p
}

// WorktreesError is why the worktrees are unknown; nil when they are known or were not looked up.
func (p ProjectPlacesDomain) WorktreesError() error { return p.worktreesErr }

// RepositoriesError is why the repositories are unknown; nil when they are known or were not looked up.
func (p ProjectPlacesDomain) RepositoriesError() error { return p.repositoriesErr }

// PlaceOf is the place the reference names. One that is no longer the Project's is refused with an error IsGone knows;
// any other error means that it is not known now. The repository at the Project Folder's own place is the Project
// Folder.
func (p ProjectPlacesDomain) PlaceOf(reference ShellPlaceReferenceVo) (ShellPlaceVo, error) {
	switch {
	case reference.WorktreeID != "" && p.worktreesErr != nil:
		return ShellPlaceVo{}, p.worktreesErr
	case reference.WorktreeID != "":
		index := slices.IndexFunc(p.worktrees, func(candidate worktree.WorktreeDto) bool { return candidate.WorktreeID == reference.WorktreeID })
		if index < 0 {
			return ShellPlaceVo{}, ErrWorktreeNotInProject
		}
		found := p.worktrees[index]
		return NewWorktreePlaceVo(found.WorktreeID, found.CheckoutPath, found.OwnerName), nil
	case reference.RepositoryPlace != "" && p.repositoriesErr != nil:
		return ShellPlaceVo{}, p.repositoriesErr
	case reference.RepositoryPlace != "":
		index := slices.IndexFunc(p.repositories, func(candidate project.ProjectRepositoryDto) bool { return candidate.Place == reference.RepositoryPlace })
		if index < 0 {
			return ShellPlaceVo{}, ErrRepositoryNotInProject
		}
		if found := p.repositories[index]; found.Place != "." {
			return NewRepositoryPlaceVo(found.Place, found.Folder), nil
		}
	}
	return NewProjectFolderPlaceVo(p.rootPath), nil
}

// IsGone tells whether PlaceOf refused because the place is no longer the Project's.
func (p ProjectPlacesDomain) IsGone(refusal error) bool {
	return errors.Is(refusal, ErrWorktreeNotInProject) || errors.Is(refusal, ErrRepositoryNotInProject)
}
