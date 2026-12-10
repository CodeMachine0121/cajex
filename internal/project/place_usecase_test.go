package project

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const worktreeHome = "/home/.cajex/worktrees"

var (
	workspaceRecord = &Project{ProjectID: "id-workspace", Name: "workspace", RootPath: "/home/workspace"}
	notesRecord     = &Project{ProjectID: "id-notes", Name: "notes", RootPath: "/home/notes"}
	srcRecord       = &Project{ProjectID: "id-src", Name: "src", RootPath: "/work/shop/src"}
)

// withProject makes the fixture find the record by its identifier.
func withProject(f useCaseFixture, record *Project) {
	f.repository.On("FindByID", mock.Anything, record.ProjectID).Return(record, nil)
}

func TestProjectUseCase_Repositories(t *testing.T) {
	boom := errors.New("walk failed")
	tests := []struct {
		name        string
		record      *Project
		setup       func(f useCaseFixture)
		expected    []ProjectRepositoryDto
		expectedErr error
	}{
		{
			name: "a folder with no repository has none", record: notesRecord,
			setup: func(f useCaseFixture) {
				f.proxy.On("TopLevel", mock.Anything, "/home/notes").Return("", ErrNotARepository)
				f.proxy.On("FindRepositories", mock.Anything, NewRepositorySearchVo("/home/notes", worktreeHome)).Return([]string{}, nil)
			},
			expected: []ProjectRepositoryDto{},
		},
		{
			name: "the repositories below the folder are found, ordered by place", record: workspaceRecord,
			setup: func(f useCaseFixture) {
				f.proxy.On("TopLevel", mock.Anything, "/home/workspace").Return("", ErrNotARepository)
				f.proxy.On("FindRepositories", mock.Anything, NewRepositorySearchVo("/home/workspace", worktreeHome)).
					Return([]string{"/home/workspace/services/api", "/home/workspace/frontend", "/home/workspace/backend"}, nil)
			},
			expected: []ProjectRepositoryDto{
				{Place: "backend", Folder: "/home/workspace/backend"},
				{Place: "frontend", Folder: "/home/workspace/frontend"},
				{Place: "services/api", Folder: "/home/workspace/services/api"},
			},
		},
		{
			name: "a repository's top folder is its own one repository", record: shopRecord,
			setup:    func(f useCaseFixture) { f.proxy.On("TopLevel", mock.Anything, "/w/shop").Return("/w/shop", nil) },
			expected: []ProjectRepositoryDto{{Place: ".", Folder: "/w/shop"}},
		},
		{
			name: "the repository holding the folder is its one repository, at the folder's own place", record: srcRecord,
			setup: func(f useCaseFixture) {
				f.proxy.On("TopLevel", mock.Anything, "/work/shop/src").Return("/work/shop", nil)
			},
			expected: []ProjectRepositoryDto{{Place: ".", Folder: "/work/shop"}},
		},
		{
			name: "a failing repository lookup passes through", record: workspaceRecord, expectedErr: boom,
			setup: func(f useCaseFixture) { f.proxy.On("TopLevel", mock.Anything, "/home/workspace").Return("", boom) },
		},
		{
			name: "a failing search passes through", record: workspaceRecord, expectedErr: boom,
			setup: func(f useCaseFixture) {
				f.proxy.On("TopLevel", mock.Anything, "/home/workspace").Return("", ErrNotARepository)
				f.proxy.On("FindRepositories", mock.Anything, mock.Anything).Return(nil, boom)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			withProject(f, tt.record)
			tt.setup(f)

			repositories, err := f.useCase.Repositories(context.Background(), tt.record.ProjectID)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, repositories)
		})
	}

	t.Run("an unknown Project is not found", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
		f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)

		_, err := f.useCase.Repositories(context.Background(), "ghost")

		assert.ErrorIs(t, err, ErrProjectNotFound)
	})
}

// workspaceRepositories arms the Project "workspace" (not a repository) holding backend, frontend and services/api.
func workspaceRepositories(f useCaseFixture) {
	f.proxy.On("TopLevel", mock.Anything, "/home/workspace").Return("", ErrNotARepository)
	f.proxy.On("FindRepositories", mock.Anything, NewRepositorySearchVo("/home/workspace", worktreeHome)).
		Return([]string{"/home/workspace/backend", "/home/workspace/frontend", "/home/workspace/services/api"}, nil)
}

// resolvesIn arms a place that resolves to itself and lies in the repository top ("" for none).
func resolvesIn(f useCaseFixture, place, top string) {
	f.proxy.On("ResolveFolder", mock.Anything, place).Return(place, nil)
	if top == "" {
		f.proxy.On("TopLevel", mock.Anything, place).Return("", ErrNotARepository)
		return
	}
	f.proxy.On("TopLevel", mock.Anything, place).Return(top, nil)
}

func TestProjectUseCase_Locate(t *testing.T) {
	boom := errors.New("git failed")
	tests := []struct {
		name         string
		record       *Project
		dto          LocatePlaceDto
		setup        func(f useCaseFixture)
		expected     ProjectPlaceDto
		expectedErr  error
		expectedText string
	}{
		{
			name: "no place named is where the asker works", record: workspaceRecord, dto: LocatePlaceDto{From: "/home/workspace/backend"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/workspace/backend", "/home/workspace/backend")
				workspaceRepositories(f)
			},
			expected: ProjectPlaceDto{RepositoryFolder: "/home/workspace/backend", RepositoryPlace: "backend", SubFolder: "."},
		},
		{
			name: "a relative place is taken from the Project Folder", record: workspaceRecord, dto: LocatePlaceDto{Place: "frontend", From: "/home/workspace/backend"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/workspace/frontend", "/home/workspace/frontend")
				workspaceRepositories(f)
			},
			expected: ProjectPlaceDto{RepositoryFolder: "/home/workspace/frontend", RepositoryPlace: "frontend", SubFolder: "."},
		},
		{
			name: "a folder inside a repository names the whole repository and the folder inside it", record: workspaceRecord,
			dto: LocatePlaceDto{Place: "backend/src", From: "/home/workspace"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/workspace/backend/src", "/home/workspace/backend")
				workspaceRepositories(f)
			},
			expected: ProjectPlaceDto{RepositoryFolder: "/home/workspace/backend", RepositoryPlace: "backend", SubFolder: "src"},
		},
		{
			name: "an absolute place inside the Project is accepted", record: workspaceRecord, dto: LocatePlaceDto{Place: "/home/workspace/services/api"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/workspace/services/api", "/home/workspace/services/api")
				workspaceRepositories(f)
			},
			expected: ProjectPlaceDto{RepositoryFolder: "/home/workspace/services/api", RepositoryPlace: "services/api", SubFolder: "."},
		},
		{
			name: "a Project Folder inside a repository puts the repository at its own place", record: srcRecord, dto: LocatePlaceDto{Place: "api"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/work/shop/src/api", "/work/shop")
				f.proxy.On("TopLevel", mock.Anything, "/work/shop/src").Return("/work/shop", nil)
			},
			expected: ProjectPlaceDto{RepositoryFolder: "/work/shop", RepositoryPlace: ".", SubFolder: "src/api"},
		},
		{
			name: "a repository the Project does not list (nested, dependency, hidden or a worktree) is refused", record: workspaceRecord,
			dto: LocatePlaceDto{Place: "backend/vendor/lib"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/workspace/backend/vendor/lib", "/home/workspace/backend/vendor/lib")
				workspaceRepositories(f)
			},
			expectedErr: ErrPlaceNotInRepository,
		},
		{
			name: "a place outside the Project is refused", record: workspaceRecord, dto: LocatePlaceDto{Place: "/home/elsewhere"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/elsewhere").Return("/home/elsewhere", nil)
			},
			expectedErr: ErrPlaceOutsideProject, expectedText: "place is outside the Project",
		},
		{
			name: "a place that leads outside the Project through a link is refused", record: workspaceRecord, dto: LocatePlaceDto{Place: "ext"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/ext").Return("/home/elsewhere/repo", nil)
			},
			expectedErr: ErrPlaceOutsideProject,
		},
		{
			name: "a place sharing the start of the Project Folder's name is outside it", record: workspaceRecord, dto: LocatePlaceDto{Place: "/home/workspace-v2"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace-v2").Return("/home/workspace-v2", nil)
			},
			expectedErr: ErrPlaceOutsideProject,
		},
		{
			name: "a place inside the Worktree Home is refused", record: &Project{ProjectID: "id-home", Name: "home", RootPath: "/home"},
			dto: LocatePlaceDto{Place: ".cajex/worktrees/workspace/backend/fix-1"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/.cajex/worktrees/workspace/backend/fix-1").Return("/home/.cajex/worktrees/workspace/backend/fix-1", nil)
			},
			expectedErr: ErrPlaceInWorktreeHome,
		},
		{
			name: "a place that does not exist is refused", record: workspaceRecord, dto: LocatePlaceDto{Place: "ghost"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/ghost").Return("", ErrFolderMissing)
			},
			expectedErr: ErrFolderMissing,
		},
		{
			name: "no place and nowhere to work from is not in a repository", record: workspaceRecord, dto: LocatePlaceDto{},
			setup: func(useCaseFixture) {}, expectedErr: ErrPlaceNotInRepository,
		},
		{
			name: "a place in no repository of a Project with repositories asks to name one", record: workspaceRecord, dto: LocatePlaceDto{From: "/home/workspace"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace").Return("/home/workspace", nil)
				workspaceRepositories(f)
			},
			expectedErr: ErrPlaceNotInRepository, expectedText: "this place is not in a repository; name one",
		},
		{
			name: "a Project with no repository has no place to cut from", record: notesRecord, dto: LocatePlaceDto{From: "/home/notes"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/notes", "")
				f.proxy.On("FindRepositories", mock.Anything, mock.Anything).Return([]string{}, nil)
			},
			expectedErr: ErrProjectHasNoRepository, expectedText: "this Project has no repository",
		},
		{
			name: "a failing search passes through", record: notesRecord, dto: LocatePlaceDto{From: "/home/notes"},
			setup: func(f useCaseFixture) {
				resolvesIn(f, "/home/notes", "")
				f.proxy.On("FindRepositories", mock.Anything, mock.Anything).Return(nil, boom)
			},
			expectedErr: boom,
		},
		{
			name: "a failing repository lookup passes through", record: workspaceRecord, dto: LocatePlaceDto{Place: "backend"},
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/backend").Return("/home/workspace/backend", nil)
				f.proxy.On("TopLevel", mock.Anything, "/home/workspace/backend").Return("", boom)
			},
			expectedErr: boom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			withProject(f, tt.record)
			tt.setup(f)
			tt.dto.ProjectID = tt.record.ProjectID

			place, err := f.useCase.Locate(context.Background(), tt.dto)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				if tt.expectedText != "" {
					assert.EqualError(t, err, tt.expectedText)
				}
				return
			}
			require.NoError(t, err)
			tt.expected.ProjectID, tt.expected.ProjectName = tt.record.ProjectID, tt.record.Name
			assert.Equal(t, tt.expected, place)
		})
	}

	t.Run("an unknown Project is not found", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
		f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)

		_, err := f.useCase.Locate(context.Background(), LocatePlaceDto{ProjectID: "ghost", Place: "backend"})

		assert.ErrorIs(t, err, ErrProjectNotFound)
	})
}

func TestProjectUseCase_RepositoryPlaces(t *testing.T) {
	t.Run("each folder in a repository gets its place, the others none", func(t *testing.T) {
		f := newFixture()
		withProject(f, workspaceRecord)
		workspaceRepositories(f)
		f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/backend/src").Return("/home/workspace/backend/src", nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/link/to/frontend").Return("/home/workspace/frontend", nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace").Return("/home/workspace", nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/backend-old").Return("/home/workspace/backend-old", nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/gone").Return("", ErrFolderMissing)

		places, err := f.useCase.RepositoryPlaces(context.Background(), "id-workspace",
			[]string{"/home/workspace/backend/src", "/link/to/frontend", "/home/workspace", "/home/workspace/backend-old", "/gone"})

		require.NoError(t, err)
		assert.Equal(t, map[string]string{"/home/workspace/backend/src": "backend", "/link/to/frontend": "frontend"}, places)
		f.proxy.AssertNumberOfCalls(t, "FindRepositories", 1)
	})
	t.Run("an unknown Project is not found", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
		f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)

		_, err := f.useCase.RepositoryPlaces(context.Background(), "ghost", nil)

		assert.ErrorIs(t, err, ErrProjectNotFound)
	})
	t.Run("a failing search passes through", func(t *testing.T) {
		f := newFixture()
		withProject(f, workspaceRecord)
		f.proxy.On("TopLevel", mock.Anything, "/home/workspace").Return("", errors.New("git failed"))

		_, err := f.useCase.RepositoryPlaces(context.Background(), "id-workspace", []string{"/home/workspace"})

		assert.Error(t, err)
	})
}

func TestProjectUseCase_ContainingProject(t *testing.T) {
	boom := errors.New("store down")
	tests := []struct {
		name        string
		folder      string
		setup       func(f useCaseFixture)
		expectedID  string
		expectedErr error
	}{
		{
			name: "a folder inside a Project belongs to it", folder: "/home/workspace/frontend/src",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace/frontend/src").Return("/home/workspace/frontend/src", nil)
				f.repository.On("List", mock.Anything).Return([]Project{*notesRecord, *workspaceRecord}, nil)
			},
			expectedID: "id-workspace",
		},
		{
			name: "the Project Folder itself belongs to its Project", folder: "/home/notes",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/notes").Return("/home/notes", nil)
				f.repository.On("List", mock.Anything).Return([]Project{*notesRecord, *workspaceRecord}, nil)
			},
			expectedID: "id-notes",
		},
		{
			name: "of Projects nested before Folder Projects, the innermost holds the folder", folder: "/w/shop/lib/src",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop/lib/src").Return("/w/shop/lib/src", nil)
				f.repository.On("List", mock.Anything).Return([]Project{
					{ProjectID: "id-lib", Name: "lib", RootPath: "/w/shop/lib"}, {ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"},
				}, nil)
			},
			expectedID: "id-lib",
		},
		{
			name: "the innermost wins whatever the listing order", folder: "/w/shop/lib",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop/lib").Return("/w/shop/lib", nil)
				f.repository.On("List", mock.Anything).Return([]Project{
					{ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"}, {ProjectID: "id-lib", Name: "lib", RootPath: "/w/shop/lib"},
				}, nil)
			},
			expectedID: "id-lib",
		},
		{
			name: "a folder in no Project is not found", folder: "/home/workspace-v2",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/workspace-v2").Return("/home/workspace-v2", nil)
				f.repository.On("List", mock.Anything).Return([]Project{*workspaceRecord}, nil)
			},
			expectedErr: ErrProjectNotFound,
		},
		{
			name: "a missing folder is refused", folder: "/home/missing",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/missing").Return("", ErrFolderMissing)
			},
			expectedErr: ErrFolderMissing,
		},
		{
			name: "a failing listing passes through", folder: "/home/notes",
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/home/notes").Return("/home/notes", nil)
				f.repository.On("List", mock.Anything).Return(nil, boom)
			},
			expectedErr: boom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			tt.setup(f)

			owner, err := f.useCase.ContainingProject(context.Background(), tt.folder)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedID, owner.ProjectID)
		})
	}
}
