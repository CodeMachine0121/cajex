package shell

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// tabLayouts are the trees of the Project's tabs, in order.
func tabLayouts(f shellFixture, projectID string) []ShellLayoutVo {
	listed := []ShellLayoutVo{}
	for _, tab := range f.useCase.Tabs(projectID) {
		listed = append(listed, tab.Layout)
	}
	return listed
}

// openMain opens a running shell in alpha's project folder.
func (f shellFixture) openMain(t *testing.T) (ShellDto, *scriptedShell) {
	t.Helper()
	process := newScriptedShell(true)
	f.startsShell("/w/alpha", process)
	opened, err := f.useCase.Open(context.Background(), OpenShellDto{ProjectID: "alpha"})
	require.NoError(t, err)
	return opened, process
}

func TestShellUseCase_Split(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: v opens the new Terminal in the same place, named by the Terminal Name rule, on the right", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		split, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}})

		require.NoError(t, err)
		assert.Equal(t, "main (2)", split.Name)
		assert.Equal(t, "/w/alpha", split.WorkingDirectory)
		assert.Equal(t, main.TabID, split.TabID, "the new Terminal is in the tab of the one it splits")
		assert.Equal(t, []ShellLayoutVo{*node(SplitSideBySide, leaf(main.ShellID), leaf(split.ShellID))}, tabLayouts(f, "alpha"))
		f.tabRepository.AssertCalled(t, "Save", mock.Anything, ShellTab{
			ID: main.TabID, ProjectID: "alpha", Position: 0,
			Layout: ShellLayoutRecord{Direction: "side_by_side", Ratio: SplitRatio, First: &ShellLayoutRecord{ShellID: main.ShellID}, Second: &ShellLayoutRecord{ShellID: split.ShellID}},
		})
	})
	t.Run("Success: s splits a worktree Terminal stacked, in the same worktree", func(t *testing.T) {
		f := newShellFixture()
		f.startsShell("/wt/auth", newScriptedShell(true))
		worker, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", WorktreeID: "w1"})
		require.NoError(t, err)
		f.startsShell("/wt/auth", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		split, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: worker.ShellID, Direction: SplitStacked}})

		require.NoError(t, err)
		assert.Equal(t, "auth-worker (2)", split.Name)
		assert.Equal(t, "w1", split.WorktreeID)
		assert.Equal(t, []ShellLayoutVo{*node(SplitStacked, leaf(worker.ShellID), leaf(split.ShellID))}, tabLayouts(f, "alpha"))
	})
	t.Run("Success: splits nest", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)
		right, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}})
		require.NoError(t, err)

		below, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: right.ShellID, Direction: SplitStacked}})

		require.NoError(t, err)
		assert.Equal(t, []ShellLayoutVo{*node(SplitSideBySide, leaf(main.ShellID), node(SplitStacked, leaf(right.ShellID), leaf(below.ShellID)))},
			tabLayouts(f, "alpha"))
		listed := f.useCase.List("alpha")
		require.Len(t, listed, 3)
		for _, dto := range listed {
			assert.Equal(t, main.TabID, dto.TabID, "%s is listed with its tab", dto.Name)
		}
	})
	t.Run("Success: a new Terminal that splits nothing gets a tab of its own after the others", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		second, _ := f.openMain(t)
		defer f.useCase.StopAll(ctx)

		assert.NotEqual(t, main.TabID, second.TabID)
		assert.Equal(t, []ShellLayoutVo{*leaf(main.ShellID), *leaf(second.ShellID)}, tabLayouts(f, "alpha"))
	})

	failures := []struct {
		name        string
		dto         func(main ShellDto) OpenShellDto
		expectedErr error
	}{
		{
			name: "Fail: a split together with a worktree is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", WorktreeID: "w1", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}}
			},
			expectedErr: ErrSplitAmbiguous,
		},
		{
			name: "Fail: a split together with a repository folder is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", RepositoryPlace: "api", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}}
			},
			expectedErr: ErrSplitAmbiguous,
		},
		{
			name: "Fail: a split with no known direction is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: "diagonal"}}
			},
			expectedErr: ErrSplitDirectionUnknown,
		},
		{
			name: "Fail: a split smaller than 20 × 5 is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", Size: &agent.TerminalSizeVo{Columns: 19, Rows: 40}, SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}}
			},
			expectedErr: ErrSplitNoRoom,
		},
		{
			name: "Fail: a split of fewer than 5 rows is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", Size: &agent.TerminalSizeVo{Columns: 158, Rows: 4}, SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}}
			},
			expectedErr: ErrSplitNoRoom,
		},
		{
			name: "Fail: splitting an unknown Terminal is refused",
			dto: func(ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: "sh-none", Direction: SplitStacked}}
			},
			expectedErr: ErrShellNotFound,
		},
		{
			name: "Fail: splitting a Terminal of another Project is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "beta", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}}
			},
			expectedErr: ErrShellNotFound,
		},
		{
			name: "Fail: splitting in a closed Project is refused",
			dto: func(main ShellDto) OpenShellDto {
				return OpenShellDto{ProjectID: "gamma", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}}
			},
			expectedErr: ErrProjectNotOpen,
		},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			f := newShellFixture()
			main, _ := f.openMain(t)
			defer f.useCase.StopAll(ctx)

			_, err := f.useCase.Open(ctx, tt.dto(main))

			assert.ErrorIs(t, err, tt.expectedErr)
			assert.Equal(t, []ShellLayoutVo{*leaf(main.ShellID)}, tabLayouts(f, "alpha"), "the tab keeps its Terminals")
			assert.Len(t, f.useCase.List("alpha"), 1)
		})
	}
	t.Run("Fail: splitting an Exited Terminal is refused", func(t *testing.T) {
		f := newShellFixture()
		main, process := f.openMain(t)
		process.exit()
		require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)

		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}})

		assert.ErrorIs(t, err, ErrShellNotRunning)
	})
	t.Run("Success: a split whose Terminal closed while the new one started gets a tab of its own", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		f.processProxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			require.NoError(t, f.useCase.Close(ctx, main.ShellID))
		}).Return(newScriptedShell(true), nil).Once()
		defer f.useCase.StopAll(ctx)

		split, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}})

		require.NoError(t, err)
		assert.Equal(t, []ShellLayoutVo{*leaf(split.ShellID)}, tabLayouts(f, "alpha"))
	})
}

func TestShellUseCase_TerminalsOfASplitEnding(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: a Terminal of a split that exits by itself goes away and its sibling fills the tab", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		splitProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", splitProcess)
		split, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitSideBySide}})
		require.NoError(t, err)
		defer f.useCase.StopAll(ctx)

		splitProcess.exit()

		require.Eventually(t, func() bool { return len(f.useCase.List("alpha")) == 1 }, 5*time.Second, 5*time.Millisecond)
		assert.Equal(t, main.ShellID, f.useCase.List("alpha")[0].ShellID)
		assert.Equal(t, []ShellLayoutVo{*leaf(main.ShellID)}, tabLayouts(f, "alpha"))
		f.repository.AssertCalled(t, "Delete", mock.Anything, split.ShellID)
		f.tabRepository.AssertCalled(t, "Save", mock.Anything, ShellTab{ID: main.TabID, ProjectID: "alpha", Layout: ShellLayoutRecord{ShellID: main.ShellID}})
		assert.ErrorIs(t, f.useCase.Close(ctx, split.ShellID), ErrShellNotFound, "it is let go as a closed Terminal is")
	})
	t.Run("Success: the last Terminal of a tab that exits by itself stays as exited in its tab", func(t *testing.T) {
		f := newShellFixture()
		main, process := f.openMain(t)

		process.exit()

		require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)
		assert.Equal(t, []ShellLayoutVo{*leaf(main.ShellID)}, tabLayouts(f, "alpha"))
		f.tabRepository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})
	t.Run("Success: closing every Terminal of a tab removes the tab", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		f.startsShell("/w/alpha", newScriptedShell(true))
		split, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}})
		require.NoError(t, err)

		require.NoError(t, f.useCase.Close(ctx, main.ShellID))
		assert.Equal(t, []ShellLayoutVo{*leaf(split.ShellID)}, tabLayouts(f, "alpha"))
		require.NoError(t, f.useCase.Close(ctx, split.ShellID))

		assert.Empty(t, f.useCase.Tabs("alpha"))
		assert.Empty(t, f.useCase.List("alpha"))
		f.tabRepository.AssertCalled(t, "Delete", mock.Anything, main.TabID)
	})
	t.Run("Success: a Daemon stop changes no tab", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		f.startsShell("/w/alpha", newScriptedShell(true))
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", SplitOf: &ShellSplitDto{ShellID: main.ShellID, Direction: SplitStacked}})
		require.NoError(t, err)
		saves := len(f.tabRepository.Calls)

		f.useCase.StopAll(ctx)

		assert.Len(t, f.tabRepository.Calls, saves, "every tab is kept as it was for the next start")
	})
	t.Run("Success: closing the Project forgets its tabs", func(t *testing.T) {
		f := newShellFixture()
		f.openMain(t)

		f.useCase.ProjectClosed(ctx, "alpha")

		f.tabRepository.AssertCalled(t, "DeleteByProject", mock.Anything, "alpha")
		assert.Empty(t, f.useCase.Tabs("alpha"))
		f.tabRepository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})
	t.Run("Success: forgetting the Project forgets its tabs, held and remembered", func(t *testing.T) {
		f := newShellFixture()
		f.openMain(t)
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectUnregistered(ctx, "alpha")

		f.tabRepository.AssertCalled(t, "DeleteByProject", mock.Anything, "alpha")
		assert.Empty(t, f.useCase.Tabs("alpha"))
	})
	t.Run("Success: a tab that cannot be written only costs its layout", func(t *testing.T) {
		f := newShellFixture()
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return(nil, errBoom)
		f.tabRepository.On("Save", mock.Anything, mock.Anything).Return(errBoom)
		f.tabRepository.On("Delete", mock.Anything, mock.Anything).Return(errBoom)
		main, _ := f.openMain(t)

		require.NoError(t, f.useCase.Close(ctx, main.ShellID))

		assert.Empty(t, f.useCase.Tabs("alpha"))
	})
}

func TestShellUseCase_Rename(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: a running Terminal takes the Developer's name, which is remembered", func(t *testing.T) {
		f := newShellFixture()
		main, _ := f.openMain(t)
		defer f.useCase.StopAll(ctx)

		renamed, err := f.useCase.Rename(ctx, RenameShellDto{ShellID: main.ShellID, Name: " tests "})

		require.NoError(t, err)
		assert.Equal(t, "tests", renamed.Name)
		assert.Equal(t, main.TabID, renamed.TabID)
		assert.Equal(t, "tests", f.useCase.List("alpha")[0].Name)
		f.repository.AssertCalled(t, "Save", mock.Anything, Shell{ID: main.ShellID, ProjectID: "alpha", PlaceName: "main", Name: "tests", Number: 0, CreatedAt: main.CreatedAt})
	})
	t.Run("Success: a renamed Terminal gives its number back", func(t *testing.T) {
		f := newShellFixture()
		f.openMain(t)
		second, _ := f.openMain(t)
		defer f.useCase.StopAll(ctx)
		_, err := f.useCase.Rename(ctx, RenameShellDto{ShellID: second.ShellID, Name: "tests"})
		require.NoError(t, err)

		third, _ := f.openMain(t)

		assert.Equal(t, "main (2)", third.Name)
	})
	t.Run("Success: two Terminals may share a name", func(t *testing.T) {
		f := newShellFixture()
		first, _ := f.openMain(t)
		second, _ := f.openMain(t)
		defer f.useCase.StopAll(ctx)

		_, firstErr := f.useCase.Rename(ctx, RenameShellDto{ShellID: first.ShellID, Name: "tests"})
		_, secondErr := f.useCase.Rename(ctx, RenameShellDto{ShellID: second.ShellID, Name: "tests"})

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		listed := f.useCase.List("alpha")
		assert.Equal(t, []string{"tests", "tests"}, []string{listed[0].Name, listed[1].Name})
	})

	failures := []struct {
		name        string
		setup       func(f shellFixture, main ShellDto, process *scriptedShell) RenameShellDto
		expectedErr error
	}{
		{
			name: "Fail: a blank name is refused",
			setup: func(_ shellFixture, main ShellDto, _ *scriptedShell) RenameShellDto {
				return RenameShellDto{ShellID: main.ShellID, Name: "   "}
			},
			expectedErr: ErrTerminalNameBlank,
		},
		{
			name: "Fail: an Exited Terminal cannot be renamed",
			setup: func(f shellFixture, main ShellDto, process *scriptedShell) RenameShellDto {
				process.exit()
				require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)
				return RenameShellDto{ShellID: main.ShellID, Name: "tests"}
			},
			expectedErr: ErrShellNotRunning,
		},
		{
			name: "Fail: an unknown Terminal cannot be renamed",
			setup: func(shellFixture, ShellDto, *scriptedShell) RenameShellDto {
				return RenameShellDto{ShellID: "sh-none", Name: "tests"}
			},
			expectedErr: ErrShellNotFound,
		},
		{
			name: "Fail: a name the record store cannot keep is refused",
			setup: func(f shellFixture, main ShellDto, _ *scriptedShell) RenameShellDto {
				f.repository.ExpectedCalls = nil
				f.repository.On("Save", mock.Anything, mock.Anything).Return(errBoom)
				f.repository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
				return RenameShellDto{ShellID: main.ShellID, Name: "tests"}
			},
			expectedErr: errBoom,
		},
	}
	for _, tt := range failures {
		t.Run(tt.name, func(t *testing.T) {
			f := newShellFixture()
			main, process := f.openMain(t)
			defer f.useCase.StopAll(ctx)
			dto := tt.setup(f, main, process)

			_, err := f.useCase.Rename(ctx, dto)

			assert.ErrorIs(t, err, tt.expectedErr)
			if !errors.Is(tt.expectedErr, errBoom) {
				assert.Equal(t, "main", f.useCase.List("alpha")[0].Name)
			}
		})
	}
}

func TestShellUseCase_TabsComeBack(t *testing.T) {
	ctx := context.Background()
	opened := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	main := Shell{ID: "sh-0000000a", ProjectID: "alpha", PlaceName: "main", Name: "main", Number: 1, CreatedAt: opened}
	tests := Shell{ID: "sh-0000000b", ProjectID: "alpha", PlaceName: "main", Name: "tests", Number: 0, CreatedAt: opened.Add(time.Second)}
	worker := Shell{ID: "sh-0000000c", ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker", Number: 1, CreatedAt: opened.Add(2 * time.Second)}
	gone := Shell{ID: "sh-0000000d", ProjectID: "alpha", WorktreeID: "w9", PlaceName: "old-worker", Name: "old-worker", Number: 1, CreatedAt: opened.Add(3 * time.Second)}
	threeWay := ShellTab{ID: "tab-1", ProjectID: "alpha", Position: 0, Layout: node(SplitSideBySide, leaf(main.ID), node(SplitStacked, leaf(tests.ID), leaf(worker.ID))).ToRecord()}

	t.Run("Success: a split tab comes back with the same Terminals in the same places and names", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, tests, worker}, nil)
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return([]ShellTab{threeWay}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/wt/auth", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, []ShellLayoutVo{*node(SplitSideBySide, leaf(main.ID), node(SplitStacked, leaf(tests.ID), leaf(worker.ID)))}, tabLayouts(f, "alpha"))
		listed := f.useCase.List("alpha")
		require.Len(t, listed, 3)
		assert.Equal(t, []string{"main", "tests", "auth-worker"}, []string{listed[0].Name, listed[1].Name, listed[2].Name})
		f.tabRepository.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
	})
	t.Run("Success: a Terminal whose place is gone is left out and its sibling fills its half", func(t *testing.T) {
		f := newShellFixture()
		withGone := ShellTab{ID: "tab-1", ProjectID: "alpha", Layout: node(SplitSideBySide, leaf(main.ID), leaf(gone.ID)).ToRecord()}
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, gone}, nil)
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return([]ShellTab{withGone}, nil)
		f.tabRepository.On("Save", mock.Anything, mock.Anything).Return(nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, []ShellLayoutVo{*leaf(main.ID)}, tabLayouts(f, "alpha"))
		f.tabRepository.AssertCalled(t, "Save", mock.Anything, ShellTab{ID: "tab-1", ProjectID: "alpha", Layout: ShellLayoutRecord{ShellID: main.ID}})
	})
	t.Run("Success: a tab with none of its Terminals left is gone", func(t *testing.T) {
		f := newShellFixture()
		onlyGone := ShellTab{ID: "tab-1", ProjectID: "alpha", Layout: ShellLayoutRecord{ShellID: gone.ID}}
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{gone}, nil)
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return([]ShellTab{onlyGone}, nil)
		f.tabRepository.On("Delete", mock.Anything, "tab-1").Return(nil).Once()

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Empty(t, f.useCase.Tabs("alpha"))
		f.tabRepository.AssertExpectations(t)
	})
	t.Run("Success: a remembered Terminal in no tab gets a tab of its own", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/wt/auth", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, []ShellLayoutVo{*leaf(main.ID), *leaf(worker.ID)}, tabLayouts(f, "alpha"))
		f.tabRepository.AssertNumberOfCalls(t, "Save", 2)
	})
	t.Run("Success: tabs that cannot be read leave every Terminal in a tab of its own", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, tests}, nil)
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return(nil, errBoom)
		f.tabRepository.On("Save", mock.Anything, mock.Anything).Return(nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, []ShellLayoutVo{*leaf(main.ID), *leaf(tests.ID)}, tabLayouts(f, "alpha"))
	})
	t.Run("Success: a split whose worktree cannot be looked up now keeps its tab for the next open", func(t *testing.T) {
		f := newShellFixture()
		secondWorker := Shell{ID: "sh-0000000e", ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker (2)", Number: 2, CreatedAt: opened.Add(4 * time.Second)}
		workerSplit := ShellTab{ID: "tab-2", ProjectID: "alpha", Position: 1, Layout: node(SplitStacked, leaf(worker.ID), leaf(secondWorker.ID)).ToRecord()}
		f.worktreeLister.ExpectedCalls = nil
		f.worktreeLister.On("ListByProject", mock.Anything, "alpha").Return(nil, errWorktreesDown)
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker, secondWorker}, nil)
		f.tabRepository.ExpectedCalls = nil
		f.tabRepository.On("ListByProject", mock.Anything, "alpha").Return([]ShellTab{workerSplit}, nil)
		f.tabRepository.On("Save", mock.Anything, mock.Anything).Return(nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, []ShellLayoutVo{*leaf(main.ID)}, tabLayouts(f, "alpha"), "only the Terminals that came back are shown")
		f.tabRepository.AssertNotCalled(t, "Delete", mock.Anything, "tab-2")
		f.tabRepository.AssertNotCalled(t, "Save", mock.Anything, mock.MatchedBy(func(record ShellTab) bool { return record.ID == "tab-2" }))
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, worker.ID)
	})
	t.Run("Success: a Project with no tabs known lists none", func(t *testing.T) {
		assert.Empty(t, newShellFixture().useCase.Tabs("beta"))
	})
}
