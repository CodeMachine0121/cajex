package project

import (
	"context"
	"errors"
	"log/slog"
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
	// Only a repository the Project lists is a place to cut from: never a hidden, dependency or nested repository,
	// nor a linked worktree, which the search passes over.
	top, err := u.proxy.TopLevel(ctx, resolved)
	if err != nil && !errors.Is(err, ErrNotARepository) {
		return ProjectPlaceDto{}, err
	}
	repositories, err := u.repositoriesOf(ctx, domain)
	if err != nil {
		return ProjectPlaceDto{}, err
	}
	if len(repositories) == 0 {
		return ProjectPlaceDto{}, ErrProjectHasNoRepository
	}
	index := slices.IndexFunc(repositories, func(repository ProjectRepositoryDto) bool { return top != "" && repository.Folder == top })
	if index < 0 {
		return ProjectPlaceDto{}, ErrPlaceNotInRepository
	}
	return ProjectPlaceDto{
		ProjectID: domain.ProjectID, ProjectName: domain.Name, RepositoryFolder: top, RepositoryPlace: repositories[index].Place,
		SubFolder: NewProjectFolderDomain(top).PlaceOf(resolved),
	}, nil
}

// RepositoryPlaces maps each folder (links resolved) that lies in a Project Repository to that repository's Repository
// Place, searching the Project's repositories once; a folder in none is left out.
func (u *ProjectUseCase) RepositoryPlaces(ctx context.Context, reference string, folders []string) (map[string]string, error) {
	domain, err := u.resolve(ctx, reference)
	if err != nil {
		return nil, err
	}
	repositories, err := u.repositoriesOf(ctx, domain)
	if err != nil {
		return nil, err
	}
	places := map[string]string{}
	for _, folder := range folders {
		resolved, err := u.proxy.ResolveFolder(ctx, folder)
		if err != nil {
			continue
		}
		for _, repository := range repositories {
			if NewProjectFolderDomain(repository.Folder).Contains(resolved) {
				places[folder] = repository.Place
				break
			}
		}
	}
	return places, nil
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
	// Projects registered before Folder Projects may nest (two repositories, one inside the other): the innermost wins.
	found := -1
	for index, record := range records {
		if NewProjectFolderDomain(record.RootPath).Contains(resolved) &&
			(found < 0 || NewProjectFolderDomain(records[found].RootPath).Contains(record.RootPath)) {
			found = index
		}
	}
	if found < 0 {
		return ProjectDto{}, ErrProjectNotFound
	}
	return u.show(ctx, records[found].ToDomain()), nil
}

// ReportNestedProjects logs every pair of Projects whose folders hold one another: Projects registered before Folder
// Projects may (two repositories, one inside the other), which no Project registered since can. Each keeps working;
// a folder in both belongs to the inner one. Nothing is reported when the Projects cannot be listed.
func (u *ProjectUseCase) ReportNestedProjects(ctx context.Context) {
	records, err := u.repository.List(ctx)
	if err != nil {
		slog.Error("list the projects to check for nesting", "error", err)
		return
	}
	for _, outer := range records {
		for _, inner := range records {
			if NewProjectFolderDomain(outer.RootPath).RelationTo(inner.RootPath) == FolderRelationHolds {
				slog.Warn("a project's folder holds another project's folder; remove one of them",
					"project", outer.Name, "folder", outer.RootPath, "inner_project", inner.Name, "inner_folder", inner.RootPath)
			}
		}
	}
}
