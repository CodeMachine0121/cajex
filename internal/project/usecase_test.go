package project

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type useCaseFixture struct {
	repository *MockProjectRepository
	proxy      *MockRepositoryProxy
	useCase    *ProjectUseCase
}

func newFixture() useCaseFixture {
	repository := new(MockProjectRepository)
	proxy := new(MockRepositoryProxy)
	proxy.On("CurrentBranch", mock.Anything, mock.Anything).Return("main", nil).Maybe()
	return useCaseFixture{repository, proxy, NewProjectUseCase(repository, proxy, NewProjectContextRegistry(), "/home/.cajex/worktrees")}
}

var shopRecord = &Project{ProjectID: "id-shop", Name: "shop", RootPath: "/w/shop"}

func TestProjectUseCase_Register(t *testing.T) {
	text := func(value string) *string { return &value }
	boom := errors.New("store down")
	workspace := Project{ProjectID: "id-workspace", Name: "workspace", RootPath: "/home/workspace"}
	backend := Project{ProjectID: "id-backend", Name: "backend", RootPath: "/home/workspace/backend"}
	tests := []struct {
		name         string
		dto          RegisterProjectDto
		registered   []Project
		resolved     string
		resolveErr   error
		setup        func(f useCaseFixture)
		expectedErr  error
		expectedText string
		expectName   string
		expectFolder string
		// createTried is true when the refusal comes from storing the Project itself.
		createTried bool
	}{
		{name: "blank folder is refused", dto: RegisterProjectDto{Path: " "}, expectedErr: ErrFolderRequired},
		{name: "relative folder is refused", dto: RegisterProjectDto{Path: "src"}, expectedErr: ErrFolderNotAbsolute},
		{
			name: "a folder that does not exist is refused", dto: RegisterProjectDto{Path: "/home/missing"},
			resolveErr: ErrFolderMissing, expectedErr: ErrFolderMissing, expectedText: "folder does not exist",
		},
		{
			name: "a folder with no repository becomes a Project named after it", dto: RegisterProjectDto{Path: "/home/notes"},
			resolved: "/home/notes", expectName: "notes", expectFolder: "/home/notes",
		},
		{
			name: "a folder inside a repository is kept as chosen", dto: RegisterProjectDto{Path: "/work/shop/src"},
			resolved: "/work/shop/src", expectName: "src", expectFolder: "/work/shop/src",
		},
		{
			name: "a linked folder is registered at the folder it leads to", dto: RegisterProjectDto{Path: "/home/link"},
			resolved: "/home/real", expectName: "real", expectFolder: "/home/real",
		},
		{
			name: "a folder inside an existing Project is refused naming it", dto: RegisterProjectDto{Path: "/home/workspace/backend"},
			registered: []Project{workspace}, resolved: "/home/workspace/backend",
			expectedErr: ErrFolderInsideProject, expectedText: "folder lies inside the Project workspace",
		},
		{
			name: "a folder holding an existing Project is refused naming it", dto: RegisterProjectDto{Path: "/home/workspace"},
			registered: []Project{backend}, resolved: "/home/workspace",
			expectedErr: ErrFolderHoldsProject, expectedText: "folder holds the Project backend",
		},
		{
			name: "the same folder cannot be registered twice", dto: RegisterProjectDto{Path: "/home/workspace/"},
			registered: []Project{workspace}, resolved: "/home/workspace",
			expectedErr: ErrProjectAlreadyRegistered, expectedText: "folder already registered",
		},
		{
			name: "folders sharing the start of their name do not contain one another", dto: RegisterProjectDto{Path: "/home/workspace-v2"},
			registered: []Project{workspace}, resolved: "/home/workspace-v2", expectName: "workspace-v2", expectFolder: "/home/workspace-v2",
		},
		{
			name: "listing the Projects failing passes through", dto: RegisterProjectDto{Path: "/home/notes"}, resolved: "/home/notes",
			expectedErr: boom,
			setup: func(f useCaseFixture) {
				f.repository.ExpectedCalls = nil
				f.repository.On("List", mock.Anything).Return(nil, boom)
			},
		},
		{
			name: "blank name is refused", dto: RegisterProjectDto{Path: "/w/shop", Name: text(" ")}, resolved: "/w/shop", expectedErr: ErrProjectNameBlank,
		},
		{
			name: "taken default name is refused", dto: RegisterProjectDto{Path: "/x/shop"}, resolved: "/x/shop", expectedErr: ErrProjectNameTaken,
			setup: func(f useCaseFixture) { f.repository.On("FindByName", mock.Anything, "shop").Return(shopRecord, nil) },
		},
		{
			name: "name lookup failure passes through", dto: RegisterProjectDto{Path: "/x/shop"}, resolved: "/x/shop", expectedErr: boom,
			setup: func(f useCaseFixture) { f.repository.On("FindByName", mock.Anything, "shop").Return(nil, boom) },
		},
		{
			name: "store failure on create passes through", dto: RegisterProjectDto{Path: "/w/shop"}, resolved: "/w/shop", expectedErr: boom, createTried: true,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByName", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
				f.repository.On("Create", mock.Anything, mock.Anything).Return(boom)
			},
		},
		{
			name: "a chosen name is kept", dto: RegisterProjectDto{Path: "/w/shop", Name: text("storefront")},
			resolved: "/w/shop", expectName: "storefront", expectFolder: "/w/shop",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			if tt.resolved != "" || tt.resolveErr != nil {
				f.proxy.On("ResolveFolder", mock.Anything, tt.dto.Path).Return(tt.resolved, tt.resolveErr)
			}
			if tt.setup != nil {
				tt.setup(f)
			}
			f.repository.On("List", mock.Anything).Return(tt.registered, nil).Maybe()
			f.repository.On("FindByName", mock.Anything, mock.Anything).Return(nil, ErrProjectNotFound).Maybe()
			if tt.expectedErr == nil {
				f.repository.On("Create", mock.Anything, mock.MatchedBy(func(record Project) bool {
					return record.RootPath == tt.expectFolder && record.Name == tt.expectName && record.ProjectID != ""
				})).Return(nil).Once()
			}

			dto, err := f.useCase.Register(context.Background(), tt.dto)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				if tt.expectedText != "" {
					assert.EqualError(t, err, tt.expectedText)
				}
				if !tt.createTried {
					f.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				}
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.expectName, dto.Name)
			assert.Equal(t, tt.expectFolder, dto.RootPath)
			assert.NotEmpty(t, dto.ProjectID)
			assert.False(t, dto.IsOpen)
			assert.Equal(t, "main", dto.CurrentBranch)
			f.repository.AssertExpectations(t)
		})
	}
}

func TestProjectUseCase_OpenCloseListUnregister(t *testing.T) {
	ctx := context.Background()
	blogRecord := Project{ProjectID: "id-blog", Name: "blog", RootPath: "/w/blog"}

	t.Run("open gives a context, is idempotent, close drops it", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
		f.repository.On("FindByName", mock.Anything, "shop").Return(shopRecord, nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil).Once()

		opened, err := f.useCase.Open(ctx, "shop")
		assert.NoError(t, err)
		assert.True(t, opened.IsOpen)
		assert.False(t, opened.OpenedAt.IsZero())

		again, err := f.useCase.Open(ctx, "shop")
		assert.NoError(t, err)
		assert.Equal(t, opened.OpenedAt, again.OpenedAt)

		closed, err := f.useCase.Close(ctx, "shop")
		assert.NoError(t, err)
		assert.False(t, closed.IsOpen)
		closedAgain, err := f.useCase.Close(ctx, "shop")
		assert.NoError(t, err)
		assert.False(t, closedAgain.IsOpen)
	})

	refusals := []struct {
		name      string
		reference string
		setup     func(f useCaseFixture)
		call      func(u *ProjectUseCase) error
		expected  error
	}{
		{
			name: "opening an unknown project is refused", reference: "ghost", expected: ErrProjectNotFound,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
				f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
			},
			call: func(u *ProjectUseCase) error { _, err := u.Open(ctx, "ghost"); return err },
		},
		{
			name: "a blank reference is not found", expected: ErrProjectNotFound, setup: func(useCaseFixture) {},
			call: func(u *ProjectUseCase) error { _, err := u.Get(ctx, " "); return err },
		},
		{
			name: "store failure on lookup passes through", expected: errBoom,
			setup: func(f useCaseFixture) { f.repository.On("FindByID", mock.Anything, "x").Return(nil, errBoom) },
			call:  func(u *ProjectUseCase) error { _, err := u.Close(ctx, "x"); return err },
		},
		{
			name: "opening a project whose folder is gone is refused", expected: ErrProjectFolderMissing,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("", ErrFolderMissing)
			},
			call: func(u *ProjectUseCase) error { _, err := u.Open(ctx, "id-shop"); return err },
		},
		{
			name: "removing an unknown project is refused", expected: ErrProjectNotFound,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
				f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
			},
			call: func(u *ProjectUseCase) error { return u.Unregister(ctx, "ghost") },
		},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			tt.setup(f)

			assert.ErrorIs(t, tt.call(f.useCase), tt.expected)
		})
	}

	t.Run("an open project with no active agents is closed and removed, a closed one is removed directly", func(t *testing.T) {
		f := newFixture()
		counter := new(MockActiveAgentCounter)
		counter.On("CountActive", mock.Anything, "id-shop").Return(0, nil)
		f.useCase.UseActiveAgentCounter(counter)
		closeListener := new(MockProjectCloseListener)
		closeListener.On("ProjectClosed", mock.Anything, "id-shop").Return().Once()
		f.useCase.AddCloseListener(closeListener)
		f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
		f.repository.On("Delete", mock.Anything, "id-shop").Return(nil)

		_, err := f.useCase.Open(ctx, "id-shop")
		require.NoError(t, err)
		assert.NoError(t, f.useCase.Unregister(ctx, "id-shop"))
		f.repository.AssertCalled(t, "Delete", mock.Anything, "id-shop")
		closeListener.AssertNumberOfCalls(t, "ProjectClosed", 1)

		assert.NoError(t, f.useCase.Unregister(ctx, "id-shop"))
		closeListener.AssertNumberOfCalls(t, "ProjectClosed", 1)
	})

	t.Run("a project with active agents cannot be removed", func(t *testing.T) {
		f := newFixture()
		counter := new(MockActiveAgentCounter)
		counter.On("CountActive", mock.Anything, "id-shop").Return(2, nil)
		f.useCase.UseActiveAgentCounter(counter)
		closeListener := new(MockProjectCloseListener)
		f.useCase.AddCloseListener(closeListener)
		f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
		_, err := f.useCase.Open(ctx, "id-shop")
		require.NoError(t, err)

		err = f.useCase.Unregister(ctx, "id-shop")

		assert.ErrorIs(t, err, ErrProjectHasActiveAgents)
		assert.EqualError(t, err, "project shop still has active agents; stop them first")
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		closeListener.AssertNotCalled(t, "ProjectClosed", mock.Anything, mock.Anything)
	})

	t.Run("a failing active-agent count prevents removal", func(t *testing.T) {
		f := newFixture()
		counter := new(MockActiveAgentCounter)
		counter.On("CountActive", mock.Anything, "id-shop").Return(0, errBoom)
		f.useCase.UseActiveAgentCounter(counter)
		f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)

		err := f.useCase.Unregister(ctx, "id-shop")

		assert.ErrorIs(t, err, errBoom)
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})

	t.Run("listing shows open state per project in the stored order", func(t *testing.T) {
		f := newFixture()
		f.repository.On("List", mock.Anything).Return([]Project{blogRecord, *shopRecord}, nil)
		f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
		_, err := f.useCase.Open(ctx, "id-shop")
		assert.NoError(t, err)

		dtos, err := f.useCase.List(ctx)

		assert.NoError(t, err)
		assert.Len(t, dtos, 2)
		assert.Equal(t, "blog", dtos[0].Name)
		assert.False(t, dtos[0].IsOpen)
		assert.Equal(t, "shop", dtos[1].Name)
		assert.True(t, dtos[1].IsOpen)
	})

	t.Run("listing with no projects is empty and a store failure passes through", func(t *testing.T) {
		f := newFixture()
		f.repository.On("List", mock.Anything).Return(nil, errBoom).Once()
		_, err := f.useCase.List(ctx)
		assert.ErrorIs(t, err, errBoom)

		f.repository.On("List", mock.Anything).Return([]Project{}, nil)
		dtos, err := f.useCase.List(ctx)
		assert.NoError(t, err)
		assert.Empty(t, dtos)
	})

	t.Run("get finds by identifier", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)

		dto, err := f.useCase.Get(ctx, "id-shop")

		assert.NoError(t, err)
		assert.Equal(t, "shop", dto.Name)
		assert.False(t, dto.IsOpen)
	})
}

func TestProjectUseCase_CurrentBranch(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		branch   string
		err      error
		expected string
	}{
		{name: "a checked out branch is shown", branch: "feat/x", expected: "feat/x"},
		{name: "a detached HEAD shows no branch", branch: ""},
		{name: "a folder git cannot read shows no branch instead of failing", err: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockProjectRepository)
			proxy := new(MockRepositoryProxy)
			useCase := NewProjectUseCase(repository, proxy, NewProjectContextRegistry(), "/home/.cajex/worktrees")
			repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
			repository.On("List", mock.Anything).Return([]Project{*shopRecord}, nil)
			proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
			proxy.On("CurrentBranch", mock.Anything, "/w/shop").Return(tt.branch, tt.err)

			got, err := useCase.Get(ctx, "id-shop")
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, got.CurrentBranch)

			listed, err := useCase.List(ctx)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, listed[0].CurrentBranch)

			opened, err := useCase.Open(ctx, "id-shop")
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, opened.CurrentBranch)
			reopened, err := useCase.Open(ctx, "id-shop")
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, reopened.CurrentBranch)

			closed, err := useCase.Close(ctx, "id-shop")
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, closed.CurrentBranch)
		})
	}
}

var errBoom = errors.New("store down")

func TestProjectUseCase_CloseTellsListeners(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name          string
		openFirst     bool
		expectedCalls int
	}{
		{name: "Success: closing an open project tells the listener", openFirst: true, expectedCalls: 1},
		{name: "Success: closing a closed project tells nobody", openFirst: false, expectedCalls: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.repository.On("FindByID", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
			f.repository.On("FindByName", mock.Anything, "shop").Return(shopRecord, nil)
			f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
			listener := new(MockProjectCloseListener)
			listener.On("ProjectClosed", mock.Anything, "id-shop").Return().Maybe()
			f.useCase.AddCloseListener(listener)
			if tt.openFirst {
				_, err := f.useCase.Open(ctx, "shop")
				assert.NoError(t, err)
			}

			_, err := f.useCase.Close(ctx, "shop")

			assert.NoError(t, err)
			listener.AssertNumberOfCalls(t, "ProjectClosed", tt.expectedCalls)
		})
	}

	t.Run("Fail: unknown project tells nobody", func(t *testing.T) {
		f := newFixture()
		f.repository.On("FindByID", mock.Anything, "nope").Return(nil, ErrProjectNotFound)
		f.repository.On("FindByName", mock.Anything, "nope").Return(nil, ErrProjectNotFound)
		listener := new(MockProjectCloseListener)
		f.useCase.AddCloseListener(listener)

		_, err := f.useCase.Close(ctx, "nope")

		assert.ErrorIs(t, err, ErrProjectNotFound)
		listener.AssertNotCalled(t, "ProjectClosed", mock.Anything, mock.Anything)
	})
}

func TestProjectUseCase_OpenTellsListeners(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name          string
		reference     string
		setup         func(f useCaseFixture)
		openTwice     bool
		expectedCalls int
	}{
		{
			name: "Success: opening a closed project tells the listener once with its identifier", reference: "shop", expectedCalls: 1,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
				f.repository.On("FindByName", mock.Anything, "shop").Return(shopRecord, nil)
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
			},
		},
		{
			name: "Success: opening an open project again tells nobody", reference: "shop", openTwice: true, expectedCalls: 1,
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
				f.repository.On("FindByName", mock.Anything, "shop").Return(shopRecord, nil)
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
			},
		},
		{
			name: "Fail: an unknown project tells nobody", reference: "ghost",
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
				f.repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
			},
		},
		{
			name: "Fail: a project whose repository is gone tells nobody", reference: "id-shop",
			setup: func(f useCaseFixture) {
				f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("", ErrFolderMissing)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			tt.setup(f)
			listener := new(MockProjectOpenListener)
			listener.On("ProjectOpened", mock.Anything, "id-shop").Return().Maybe()
			f.useCase.AddOpenListener(listener)

			_, _ = f.useCase.Open(ctx, tt.reference)
			if tt.openTwice {
				_, _ = f.useCase.Open(ctx, tt.reference)
			}

			listener.AssertNumberOfCalls(t, "ProjectOpened", tt.expectedCalls)
		})
	}
}

func TestProjectUseCase_UnregisterTellsListeners(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name          string
		setup         func(f useCaseFixture)
		expectedErr   error
		expectedCalls int
	}{
		{
			name: "Success: forgetting a closed project tells the listener with its identifier", expectedCalls: 1,
			setup: func(f useCaseFixture) {
				f.repository.On("Delete", mock.Anything, "id-shop").Return(nil)
			},
		},
		{
			name: "Success: forgetting an open project closes it and tells both close and unregister listeners", expectedCalls: 1,
			setup: func(f useCaseFixture) {
				f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
				f.repository.On("Delete", mock.Anything, "id-shop").Return(nil)
				_, err := f.useCase.Open(ctx, "id-shop")
				require.NoError(t, err)
			},
		},
		{
			name: "Fail: a project with active agents is not forgotten and tells nobody", expectedErr: ErrProjectHasActiveAgents,
			setup: func(f useCaseFixture) {
				counter := new(MockActiveAgentCounter)
				counter.On("CountActive", mock.Anything, "id-shop").Return(1, nil)
				f.useCase.UseActiveAgentCounter(counter)
			},
		},
		{
			name: "Fail: a record that cannot be deleted tells nobody", expectedErr: errBoom,
			setup: func(f useCaseFixture) {
				f.repository.On("Delete", mock.Anything, "id-shop").Return(errBoom)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
			listener := new(MockProjectUnregisterListener)
			listener.On("ProjectUnregistered", mock.Anything, "id-shop").Return().Maybe()
			f.useCase.AddUnregisterListener(listener)
			tt.setup(f)

			err := f.useCase.Unregister(ctx, "id-shop")

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
			} else {
				assert.NoError(t, err)
			}
			listener.AssertNumberOfCalls(t, "ProjectUnregistered", tt.expectedCalls)
		})
	}
}

func TestProjectUseCase_RegisterTellsListeners(t *testing.T) {
	t.Run("a registered Project is told to the listeners", func(t *testing.T) {
		f := newFixture()
		listener := new(MockProjectRegisterListener)
		f.useCase.AddRegisterListener(listener)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
		f.repository.On("List", mock.Anything).Return([]Project{}, nil)
		f.repository.On("FindByName", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
		f.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
		listener.On("ProjectRegistered", mock.Anything, mock.AnythingOfType("string")).Once()

		registered, err := f.useCase.Register(context.Background(), RegisterProjectDto{Path: "/w/shop"})

		require.NoError(t, err)
		listener.AssertCalled(t, "ProjectRegistered", mock.Anything, registered.ProjectID)
	})
	t.Run("a refused registration tells nobody", func(t *testing.T) {
		f := newFixture()
		listener := new(MockProjectRegisterListener)
		f.useCase.AddRegisterListener(listener)
		f.proxy.On("ResolveFolder", mock.Anything, "/w/missing").Return("", ErrFolderMissing)

		_, err := f.useCase.Register(context.Background(), RegisterProjectDto{Path: "/w/missing"})

		assert.ErrorIs(t, err, ErrFolderMissing)
		listener.AssertNotCalled(t, "ProjectRegistered", mock.Anything, mock.Anything)
	})
}

func TestProjectUseCase_ReportNestedProjects(t *testing.T) {
	t.Run("nested Projects are reported, apart ones are not", func(t *testing.T) {
		f := newFixture()
		f.repository.On("List", mock.Anything).Return([]Project{
			{Name: "shop", RootPath: "/w/shop"}, {Name: "lib", RootPath: "/w/shop/lib"}, {Name: "shop-v2", RootPath: "/w/shop-v2"},
		}, nil)

		var logged bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
		defer slog.SetDefault(previous)

		f.useCase.ReportNestedProjects(context.Background())

		assert.Equal(t, 1, strings.Count(logged.String(), "holds another project"))
		assert.Contains(t, logged.String(), "inner_project=lib")
	})
	t.Run("a failing listing is logged", func(t *testing.T) {
		f := newFixture()
		f.repository.On("List", mock.Anything).Return(nil, errors.New("store down"))

		var logged bytes.Buffer
		previous := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
		defer slog.SetDefault(previous)

		f.useCase.ReportNestedProjects(context.Background())

		assert.Contains(t, logged.String(), "store down")
	})
}

func TestProjectUseCase_ListenersMayCallBack(t *testing.T) {
	ctx := context.Background()
	f := newFixture()
	f.repository.On("List", mock.Anything).Return([]Project{}, nil)
	f.repository.On("FindByName", mock.Anything, "shop").Return(nil, ErrProjectNotFound)
	f.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	f.repository.On("FindByID", mock.Anything, mock.Anything).Return(shopRecord, nil)
	f.repository.On("Delete", mock.Anything, "id-shop").Return(nil)
	f.proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
	registerListener, openListener := new(MockProjectRegisterListener), new(MockProjectOpenListener)
	closeListener, unregisterListener := new(MockProjectCloseListener), new(MockProjectUnregisterListener)
	f.useCase.AddRegisterListener(registerListener)
	f.useCase.AddOpenListener(openListener)
	f.useCase.AddCloseListener(closeListener)
	f.useCase.AddUnregisterListener(unregisterListener)
	// Opening and closing wait for the same lock as the call that tells the listener.
	registerListener.On("ProjectRegistered", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		opened, err := f.useCase.Open(ctx, args.String(1))
		assert.NoError(t, err)
		assert.True(t, opened.IsOpen)
	}).Once()
	openListener.On("ProjectOpened", mock.Anything, "id-shop").Run(func(mock.Arguments) {
		_, err := f.useCase.Open(ctx, "id-shop")
		assert.NoError(t, err)
	}).Once()
	closeAgain := func(mock.Arguments) {
		closed, err := f.useCase.Close(ctx, "id-shop")
		assert.NoError(t, err)
		assert.False(t, closed.IsOpen)
	}
	closeListener.On("ProjectClosed", mock.Anything, "id-shop").Run(closeAgain).Once()
	unregisterListener.On("ProjectUnregistered", mock.Anything, "id-shop").Run(closeAgain).Once()

	_, err := f.useCase.Register(ctx, RegisterProjectDto{Path: "/w/shop"})
	require.NoError(t, err)
	require.NoError(t, f.useCase.Unregister(ctx, "id-shop"))

	mock.AssertExpectationsForObjects(t, registerListener, openListener, closeListener, unregisterListener)
}
