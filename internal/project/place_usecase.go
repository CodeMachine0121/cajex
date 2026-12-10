package project

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

// Repositories finds the Project Repositories, ordered by Repository Place: the one repository holding the Project
// Folder (Place "."), else every repository below it by the search rules. They are searched on every call, so a
// repository made after registration is found.
func (u *ProjectUseCase) Repositories(ctx context.Context, reference string) ([]ProjectRepositoryDto, error) {
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return nil, err
	}
	return u.repositoriesOf(ctx, domain)
}

// repositoriesOf finds the repositories of a Project already resolved.
func (u *ProjectUseCase) repositoriesOf(ctx context.Context, domain ProjectDomain) ([]ProjectRepositoryDto, error) {
	top, err := u.proxy.TopLevel(ctx, domain.RootPath)
	if err == nil {
		return []ProjectRepositoryDto{{Place: ".", Folder: top}}, nil
	}
	if !errors.Is(err, ErrNotARepository) {
		return nil, err
	}
	folders, err := u.proxy.FindRepositories(ctx, NewRepositorySearchVo(domain.RootPath, u.worktreeHome))
	if err != nil {
		return nil, err
	}
	projectFolder := NewProjectFolderDomain(domain.RootPath)
	repositories := make([]ProjectRepositoryDto, 0, len(folders))
	for _, folder := range folders {
		repositories = append(repositories, ProjectRepositoryDto{Place: projectFolder.PlaceOf(folder), Folder: folder})
	}
	slices.SortFunc(repositories, func(left, right ProjectRepositoryDto) int { return strings.Compare(left.Place, right.Place) })
	return repositories, nil
}

// Locate finds the Project Repository a place belongs to. The place is followed through links first; it must lie
// inside the Project Folder, outside the Worktree Home, and in a repository.
func (u *ProjectUseCase) Locate(ctx context.Context, dto LocatePlaceDto) (ProjectPlaceDto, error) {
	domain, err := u.resolve(ctx, dto.ProjectID)
	if err != nil {
		return ProjectPlaceDto{}, err
	}
	place := dto.Place
	switch {
	case place == "":
		place = dto.From
	case !filepath.IsAbs(place):
		place = filepath.Join(domain.RootPath, place)
	}
	if place == "" {
		return ProjectPlaceDto{}, ErrPlaceNotInRepository
	}
	resolved, err := u.proxy.ResolveFolder(ctx, place)
	if err != nil {
		return ProjectPlaceDto{}, err
	}
	projectFolder := NewProjectFolderDomain(domain.RootPath)
	if !projectFolder.Contains(resolved) {
		return ProjectPlaceDto{}, ErrPlaceOutsideProject
	}
	if u.worktreeHome != "" && NewProjectFolderDomain(u.worktreeHome).Contains(resolved) {
		return ProjectPlaceDto{}, ErrPlaceInWorktreeHome
	}
	top, err := u.proxy.TopLevel(ctx, resolved)
	if errors.Is(err, ErrNotARepository) {
		repositories, err := u.repositoriesOf(ctx, domain)
		if err != nil {
			return ProjectPlaceDto{}, err
		}
		if len(repositories) == 0 {
			return ProjectPlaceDto{}, ErrProjectHasNoRepository
		}
		return ProjectPlaceDto{}, ErrPlaceNotInRepository
	}
	if err != nil {
		return ProjectPlaceDto{}, err
	}
	// A Project Folder inside a repository has that repository at its own place.
	repositoryPlace := "."
	if projectFolder.Contains(top) {
		repositoryPlace = projectFolder.PlaceOf(top)
	}
	return ProjectPlaceDto{
		ProjectID: domain.ProjectID, ProjectName: domain.Name, RepositoryFolder: top, RepositoryPlace: repositoryPlace,
		SubFolder: NewProjectFolderDomain(top).PlaceOf(resolved),
	}, nil
}

// ContainingProject is the Project whose folder is or holds the folder (links resolved), or ErrProjectNotFound.
func (u *ProjectUseCase) ContainingProject(ctx context.Context, folder string) (ProjectDto, error) {
	resolved, err := u.proxy.ResolveFolder(ctx, folder)
	if err != nil {
		return ProjectDto{}, err
	}
	records, err := u.repository.List(ctx)
	if err != nil {
		return ProjectDto{}, err
	}
	for _, record := range records {
		if NewProjectFolderDomain(record.RootPath).Contains(resolved) {
			return u.show(ctx, record.ToDomain()), nil
		}
	}
	return ProjectDto{}, ErrProjectNotFound
}
