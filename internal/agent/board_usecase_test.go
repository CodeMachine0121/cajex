package agent

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

func TestAgentUseCase_ListBoards(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		dto           ListBoardsDto
		mockSetup     func(boards *MockBoardRepository)
		expectedNames []string
		expectedError error
	}{
		{
			name: "Success: open Boards in creation order, with no Main",
			dto:  ListBoardsDto{ProjectID: "p1"},
			mockSetup: func(boards *MockBoardRepository) {
				boards.On("ListOpenByProject", mock.Anything, "p1").Return([]Board{
					{ID: "brd-1", ProjectID: "p1", Name: "search", NameKey: "search", CreatedAt: now},
					{ID: "brd-2", ProjectID: "p1", Name: "billing", NameKey: "billing", CreatedAt: now.Add(time.Second)},
				}, nil)
			},
			expectedNames: []string{"search", "billing"},
		},
		{
			name: "Success: a Project with no Boards lists none",
			dto:  ListBoardsDto{ProjectID: "p1"},
			mockSetup: func(boards *MockBoardRepository) {
				boards.On("ListOpenByProject", mock.Anything, "p1").Return([]Board{}, nil)
			},
			expectedNames: []string{},
		},
		{
			name: "Success: closed Boards are listed too when asked for",
			dto:  ListBoardsDto{ProjectID: "p1", IncludeClosed: true},
			mockSetup: func(boards *MockBoardRepository) {
				boards.On("ListByProject", mock.Anything, "p1").Return([]Board{
					{ID: "brd-1", ProjectID: "p1", Name: "search", NameKey: "search", CreatedAt: now, ClosedAt: &now},
				}, nil)
			},
			expectedNames: []string{"search"},
		},
		{
			name:          "Fail: project is required",
			dto:           ListBoardsDto{},
			mockSetup:     func(*MockBoardRepository) {},
			expectedError: ErrProjectRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			tt.mockSetup(fixture.boards)

			listed, err := fixture.useCase.ListBoards(context.Background(), tt.dto)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			names := make([]string, 0, len(listed))
			for _, board := range listed {
				names = append(names, board.Name)
			}
			assert.Equal(t, tt.expectedNames, names)
			fixture.boards.AssertExpectations(t)
		})
	}
}

func TestAgentUseCase_OpenBoard(t *testing.T) {
	tests := []struct {
		name          string
		dto           OpenBoardDto
		mockSetup     func(boards *MockBoardRepository)
		expectedError error
	}{
		{
			name: "Success: opens a new Board",
			dto:  OpenBoardDto{ProjectID: "p1", Name: "  release  "},
			mockSetup: func(boards *MockBoardRepository) {
				boards.On("FindOpenByKey", mock.Anything, "p1", "release").Return(nil, ErrBoardNotFound)
				boards.On("Create", mock.Anything, mock.MatchedBy(func(b *Board) bool {
					return b.ProjectID == "p1" && b.Name == "release" && b.NameKey == "release" && b.ID != ""
				})).Return(nil)
			},
		},
		{
			name: "Fail: name already taken regardless of letter case",
			dto:  OpenBoardDto{ProjectID: "p1", Name: "Release"},
			mockSetup: func(boards *MockBoardRepository) {
				boards.On("FindOpenByKey", mock.Anything, "p1", "release").Return(&Board{ID: "brd-1", Name: "release", NameKey: "release"}, nil)
			},
			expectedError: ErrBoardNameTaken,
		},
		{
			name:          "Fail: blank name",
			dto:           OpenBoardDto{ProjectID: "p1", Name: "  "},
			mockSetup:     func(*MockBoardRepository) {},
			expectedError: ErrBoardNameBlank,
		},
		{
			name:          "Fail: invalid folder name",
			dto:           OpenBoardDto{ProjectID: "p1", Name: "a/b"},
			mockSetup:     func(*MockBoardRepository) {},
			expectedError: ErrBoardNameNotAFolderName,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			tt.mockSetup(fixture.boards)

			opened, err := fixture.useCase.OpenBoard(context.Background(), tt.dto)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "release", opened.Name)
			assert.NotEmpty(t, opened.ID)
			fixture.boards.AssertExpectations(t)
		})
	}
}

func TestAgentUseCase_Start_Boards(t *testing.T) {
	t.Run("Success: naming a new Board opens it and places the agent on it", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(nil, ErrBoardNotFound)
		var createdBoard Board
		fixture.boards.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			createdBoard = *args.Get(1).(*Board)
		}).Return(nil)
		var createdAgent Agent
		fixture.repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			createdAgent = *args.Get(1).(*Agent)
		}).Return(nil)
		process := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil)

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "boards-lead", Board: "boards"})

		require.NoError(t, err)
		assert.Equal(t, createdBoard.ID, started.BoardID)
		assert.Equal(t, "boards", started.BoardName)
		assert.Equal(t, createdBoard.ID, createdAgent.BoardID)
		process.end()
		fixture.nextUpdate(t)
		fixture.boards.AssertExpectations(t)
	})

	t.Run("Success: naming an existing Board joins it case-insensitively", func(t *testing.T) {
		fixture := newFixture(t)
		existing := &Board{ID: "brd-1", ProjectID: "p1", Name: "boards", NameKey: "boards"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(existing, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-1"}).Return([]Board{*existing}, nil)
		fixture.expectCreate()
		process := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil)

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "worker", Board: "  BOARDS "})

		require.NoError(t, err)
		assert.Equal(t, "brd-1", started.BoardID)
		assert.Equal(t, "boards", started.BoardName)
		process.end()
		fixture.nextUpdate(t)
		fixture.boards.AssertExpectations(t)
	})

	t.Run("Success: main is an ordinary Board name", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "main").Return(nil, ErrBoardNotFound)
		fixture.boards.On("Create", mock.Anything, mock.MatchedBy(func(b *Board) bool { return b.Name == "main" && b.ID != "" })).Return(nil)
		fixture.expectCreate()
		process := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil)

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "main"})

		require.NoError(t, err)
		assert.NotEmpty(t, started.BoardID)
		assert.Equal(t, "main", started.BoardName)
		process.end()
		fixture.nextUpdate(t)
		fixture.boards.AssertExpectations(t)
	})

	t.Run("Fail: a Root Agent naming no Board is refused before creating anything", func(t *testing.T) {
		for _, board := range []string{"", "   "} {
			fixture := newFixture(t)

			_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "root", Board: board})

			assert.ErrorIs(t, err, ErrBoardRequired)
			fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
			fixture.boards.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
			fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
		}
	})

	t.Run("Fail: a Sub-agent naming no Board whose parent is on no Board is refused", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "old-lead").Return(&Agent{ID: "old-lead", ProjectID: "p1", BoardID: ""}, nil)

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", ParentAgentID: "old-lead"})

		assert.ErrorIs(t, err, ErrBoardRequired)
		fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
	})

	t.Run("Success: blank Board name inherits parent's Board", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "lead").Return(&Agent{ID: "lead", ProjectID: "p1", BoardID: "brd-1"}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-1"}).Return([]Board{{ID: "brd-1", Name: "boards"}}, nil)
		fixture.expectCreate()
		process := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil)

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", ParentAgentID: "lead", Board: "   "})

		require.NoError(t, err)
		assert.Equal(t, "brd-1", started.BoardID)
		assert.Equal(t, "boards", started.BoardName)
		process.end()
		fixture.nextUpdate(t)
	})

	t.Run("Success: queued agent is already on its Board", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		fixture.expectCreate()
		first := newScriptedProcess(0)
		first.endsOn(ProcessSignalTerminate)
		fixture.proxy.On("Start", mock.Anything).Return(first, nil).Once()
		firstAgent, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Name: "first"})
		require.NoError(t, err)

		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "search").Return(nil, ErrBoardNotFound)
		fixture.boards.On("Create", mock.Anything, mock.Anything).Return(nil)

		queued, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "queued-worker", Board: "search", QueueWhenFull: true,
		})

		require.NoError(t, err)
		assert.Equal(t, AgentStatusQueued, queued.Status)
		assert.Equal(t, "search", queued.BoardName)
		assert.NotEmpty(t, queued.BoardID)

		fixture.repository.On("FindByID", mock.Anything, firstAgent.ID).Return(&Agent{ID: firstAgent.ID, ProjectID: "p1", Status: "exited"}, nil).Maybe()
		fixture.useCase.StopAll(context.Background())
	})

	t.Run("Fail: invalid Board name refuses before creating anything", func(t *testing.T) {
		fixture := newFixture(t)

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "worker", Board: "a/b"})

		assert.ErrorIs(t, err, ErrBoardNameNotAFolderName)
		fixture.boards.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})

	t.Run("Fail: a refused start (frozen project or launch failure) opens no Board", func(t *testing.T) {
		fixture := newFixture(t)
		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)

		// Frozen project refuses start before creating a Board.
		_, err = fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "blocked", Board: "never-opened"})
		assert.ErrorIs(t, err, ErrProjectFrozen)
		fixture.boards.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)

		// Launch failure -> proxy.Start fails; Board must NOT be created.
		fixture2 := newFixture(t)
		fixture2.boards.On("FindOpenByKey", mock.Anything, "p1", "launch-fail").Return(nil, ErrBoardNotFound)
		fixture2.proxy.On("Start", mock.Anything).Return(nil, ErrCannotStart).Once()
		_, err = fixture2.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "broken", Board: "launch-fail"})
		assert.ErrorIs(t, err, ErrCannotStart)
		fixture2.boards.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})

	t.Run("Fail: spawning without a Board when parent's Board is closed is refused with ErrBoardClosed", func(t *testing.T) {
		fixture := newFixture(t)
		closedAt := time.Now()
		fixture.repository.On("FindByID", mock.Anything, "lead").Return(&Agent{ID: "lead", ProjectID: "p1", BoardID: "brd-closed"}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-closed"}).Return([]Board{
			{ID: "brd-closed", ProjectID: "p1", Name: "boards", NameKey: "boards", ClosedAt: &closedAt},
		}, nil)

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "late-worker", ParentAgentID: "lead"})

		assert.ErrorIs(t, err, ErrBoardClosed)
		fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
	})

	t.Run("Fail: Board closed while agent process is starting kills process and refuses with ErrBoardClosed", func(t *testing.T) {
		fixture := newFixture(t)
		board := Board{ID: "brd-race", ProjectID: "p1", Name: "boards", NameKey: "boards"}
		closedAt := time.Now()
		closedBoard := board
		closedBoard.ClosedAt = &closedAt

		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(&board, nil).Once()
		process := newScriptedProcess(137)
		process.endsOn(ProcessSignalKill)
		// When proxy.Start runs, simulate CloseBoard having closed brd-race before commitBoardLocked runs.
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-race"}).Return([]Board{closedBoard}, nil).Once()

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "racer", Board: "boards"})

		assert.ErrorIs(t, err, ErrBoardClosed)
		process.AssertCalled(t, "Signal", ProcessSignalKill)
		fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})

	t.Run("Fail: queued start refuses with ErrDaemonStopping and rolls back newly created Board when stopping begins during commit", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		fixture.expectCreate()
		first := newScriptedProcess(0)
		first.endsOn(ProcessSignalTerminate)
		fixture.proxy.On("Start", mock.Anything).Return(first, nil).Once()
		firstAgent, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Name: "first"})
		require.NoError(t, err)

		var createdBoardID string
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "stopping-board").Return(nil, ErrBoardNotFound)
		fixture.boards.On("Create", mock.Anything, mock.AnythingOfType("*agent.Board")).Run(func(args mock.Arguments) {
			createdBoardID = args.Get(1).(*Board).ID
			// Simulate StopAll setting u.stopping between Admit and Enqueue.
			fixture.useCase.live.mutex.Lock()
			fixture.useCase.live.stopping = true
			fixture.useCase.live.mutex.Unlock()
		}).Return(nil).Once()
		fixture.boards.On("Delete", mock.Anything, mock.MatchedBy(func(id string) bool { return id == createdBoardID })).Return(nil).Once()

		_, err = fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "late-queued", Board: "stopping-board", QueueWhenFull: true,
		})

		assert.ErrorIs(t, err, ErrDaemonStopping)
		fixture.boards.AssertCalled(t, "Delete", mock.Anything, createdBoardID)
		fixture.repository.AssertNumberOfCalls(t, "Create", 1) // only firstAgent

		fixture.useCase.live.mutex.Lock()
		fixture.useCase.live.stopping = false
		fixture.useCase.live.mutex.Unlock()
		fixture.repository.On("FindByID", mock.Anything, firstAgent.ID).Return(&Agent{ID: firstAgent.ID, ProjectID: "p1", Status: "exited"}, nil).Maybe()
		fixture.useCase.StopAll(context.Background())
	})

	t.Run("Fail: record-write failure rolls back a newly created Board on both launch and queued paths", func(t *testing.T) {
		writeErr := errors.New("disk full")

		// Launch path with a brand-new Board: rolls back the created Board.
		fixture := newFixture(t)
		var createdBoardID string
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "rollback-launch").Return(nil, ErrBoardNotFound)
		fixture.boards.On("Create", mock.Anything, mock.AnythingOfType("*agent.Board")).Run(func(args mock.Arguments) {
			createdBoardID = args.Get(1).(*Board).ID
		}).Return(nil).Once()
		fixture.boards.On("Delete", mock.Anything, mock.MatchedBy(func(id string) bool { return id == createdBoardID })).Return(nil).Once()
		process := newScriptedProcess(137)
		process.endsOn(ProcessSignalKill)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
		fixture.repository.On("Create", mock.Anything, mock.AnythingOfType("*agent.Agent")).Return(writeErr).Once()

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "worker", Board: "rollback-launch"})
		assert.ErrorIs(t, err, writeErr)
		fixture.boards.AssertCalled(t, "Delete", mock.Anything, createdBoardID)
		process.AssertCalled(t, "Signal", ProcessSignalKill)

		// Launch path with an already-existing Board: does NOT delete the existing Board on write failure.
		fixtureExisting := newFixture(t)
		existing := &Board{ID: "brd-keep", ProjectID: "p1", Name: "keep", NameKey: "keep"}
		fixtureExisting.boards.On("FindOpenByKey", mock.Anything, "p1", "keep").Return(existing, nil).Once()
		fixtureExisting.boards.On("FindByIDs", mock.Anything, []string{"brd-keep"}).Return([]Board{*existing}, nil).Once()
		processExisting := newScriptedProcess(137)
		processExisting.endsOn(ProcessSignalKill)
		fixtureExisting.proxy.On("Start", mock.Anything).Return(processExisting, nil).Once()
		fixtureExisting.repository.On("Create", mock.Anything, mock.AnythingOfType("*agent.Agent")).Return(writeErr).Once()

		_, err = fixtureExisting.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "worker", Board: "keep"})
		assert.ErrorIs(t, err, writeErr)
		fixtureExisting.boards.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)

		// Queued path with a brand-new Board: rolls back the created Board when recording fails.
		fixtureQueued := newFixtureWithCap(t, 1)
		fixtureQueued.repository.On("Create", mock.Anything, mock.AnythingOfType("*agent.Agent")).Return(nil).Once()
		fixtureQueued.repository.On("Update", mock.Anything, mock.AnythingOfType("*agent.Agent")).Return(nil).Maybe()
		first := newScriptedProcess(0)
		first.endsOn(ProcessSignalTerminate)
		fixtureQueued.proxy.On("Start", mock.Anything).Return(first, nil).Once()
		firstAgent, err := fixtureQueued.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Name: "first"})
		require.NoError(t, err)

		var queuedBoardID string
		fixtureQueued.boards.On("FindOpenByKey", mock.Anything, "p1", "rollback-queued").Return(nil, ErrBoardNotFound)
		fixtureQueued.boards.On("Create", mock.Anything, mock.AnythingOfType("*agent.Board")).Run(func(args mock.Arguments) {
			queuedBoardID = args.Get(1).(*Board).ID
		}).Return(nil).Once()
		fixtureQueued.boards.On("Delete", mock.Anything, mock.MatchedBy(func(id string) bool { return id == queuedBoardID })).Return(nil).Once()
		fixtureQueued.repository.On("Create", mock.Anything, mock.AnythingOfType("*agent.Agent")).Return(writeErr).Once()

		_, err = fixtureQueued.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "second", Board: "rollback-queued", QueueWhenFull: true,
		})
		assert.ErrorIs(t, err, writeErr)
		fixtureQueued.boards.AssertCalled(t, "Delete", mock.Anything, queuedBoardID)

		fixtureQueued.repository.On("FindByID", mock.Anything, firstAgent.ID).Return(&Agent{ID: firstAgent.ID, ProjectID: "p1", Status: "exited"}, nil).Maybe()
		fixtureQueued.useCase.StopAll(context.Background())
	})

	t.Run("Success: started process pid is registered in starting before waiting on boardMutex and cleared on ErrBoardClosed", func(t *testing.T) {
		fixture := newFixture(t)
		board := Board{ID: "brd-contend", ProjectID: "p1", Name: "boards", NameKey: "boards"}
		closedAt := time.Now()
		closedBoard := board
		closedBoard.ClosedAt = &closedAt

		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(&board, nil).Once()
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-contend"}).Return([]Board{closedBoard}, nil).Once()

		process := newScriptedProcess(137)
		process.endsOn(ProcessSignalKill)
		pid := process.ProcessID()
		startedProxy := make(chan struct{})
		releaseBoardMutex := make(chan struct{})

		fixture.proxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			// Hold boardMutex before launch reaches boardMutex.Lock() so launch blocks there.
			fixture.useCase.boards.mutex.Lock()
			close(startedProxy)
			go func() {
				<-releaseBoardMutex
				fixture.useCase.boards.mutex.Unlock()
			}()
		}).Return(process, nil).Once()

		startDone := make(chan error, 1)
		go func() {
			_, startErr := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "racer", Board: "boards"})
			startDone <- startErr
		}()

		<-startedProxy
		// Even while launch is blocked on boardMutex, its pid is already recognized as a live starting agent.
		require.Eventually(t, func() bool {
			agentID, found := fixture.useCase.LiveAgentByProcessIDs([]int{pid})
			return found && agentID != ""
		}, time.Second, 5*time.Millisecond)

		close(releaseBoardMutex)
		assert.ErrorIs(t, <-startDone, ErrBoardClosed)
		// Once refused and killed, the pid is no longer in starting.
		_, found := fixture.useCase.LiveAgentByProcessIDs([]int{pid})
		assert.False(t, found)
	})
}

func TestAgentUseCase_CloseBoard(t *testing.T) {
	developerReach := func() authorization.ReachDomain {
		reach, err := authorization.AgentReachFromContext(authorization.ContextWithCaller(context.Background(), authorization.CallerVo{Kind: authorization.CallerKindDeveloper}))
		require.NoError(t, err)
		return reach
	}

	t.Run("Success: a Board named main closes like any other", func(t *testing.T) {
		fixture := newFixture(t)
		mainBoard := &Board{ID: "brd-m", ProjectID: "p1", Name: "main", NameKey: "main"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "main").Return(mainBoard, nil)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{}, nil)
		fixture.boards.On("Update", mock.Anything, mock.MatchedBy(func(b *Board) bool { return b.ID == "brd-m" && b.ClosedAt != nil })).Return(nil)

		result, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{ProjectID: "p1", Name: "Main", Reach: developerReach()})

		require.NoError(t, err)
		assert.Empty(t, result.StoppedAgentIDs)
		fixture.boards.AssertExpectations(t)
	})

	t.Run("Fail: unknown Board returns ErrBoardNotFound", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "nowhere").Return(nil, ErrBoardNotFound)

		_, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{ProjectID: "p1", Name: "nowhere", Reach: developerReach()})

		assert.ErrorIs(t, err, ErrBoardNotFound)
	})

	t.Run("Fail: agent cannot close a Board holding an outsider agent", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(&Board{ID: "brd-1", ProjectID: "p1", Name: "boards", NameKey: "boards"}, nil)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: "lead", ProjectID: "p1", BoardID: "brd-1", Status: "running"},
			{ID: "outsider", ProjectID: "p1", BoardID: "brd-1", Status: "exited"},
		}, nil)
		leadReach := authorization.NewReachDomain("lead", []authorization.AgentNodeVo{
			{AgentID: "lead", ProjectID: "p1"},
			{AgentID: "outsider", ProjectID: "p1"},
		})

		_, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", Name: "boards", Reach: leadReach, CallerAgentID: "lead",
		})

		assert.ErrorIs(t, err, authorization.ErrOutsideReach)
		fixture.boards.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	})

	t.Run("Success: closes Board, stops teammates immediately, and stops closer after delay", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.callerStopDelay = 20 * time.Millisecond
		fixture.expectCreate()

		board := &Board{ID: "brd-1", ProjectID: "p1", Name: "boards", NameKey: "boards"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "boards").Return(board, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-1"}).Return([]Board{*board}, nil).Maybe()

		leadProcess := newScriptedProcess(143)
		leadProcess.endsOn(ProcessSignalTerminate)
		workerProcess := newScriptedProcess(143)
		workerProcess.endsOn(ProcessSignalTerminate)
		fixture.proxy.On("Start", mock.Anything).Return(leadProcess, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(workerProcess, nil).Once()

		lead, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "lead", Board: "boards"})
		require.NoError(t, err)
		worker, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "worker", ParentAgentID: lead.ID, Board: "boards"})
		require.NoError(t, err)

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: lead.ID, ProjectID: "p1", BoardID: "brd-1", Status: "running"},
			{ID: worker.ID, ProjectID: "p1", ParentAgentID: lead.ID, BoardID: "brd-1", Status: "running"},
		}, nil)
		fixture.repository.On("FindByID", mock.Anything, worker.ID).Return(&Agent{ID: worker.ID, ProjectID: "p1", BoardID: "brd-1", Status: "exited"}, nil)
		fixture.repository.On("FindByID", mock.Anything, lead.ID).Return(&Agent{ID: lead.ID, ProjectID: "p1", BoardID: "brd-1", Status: "exited"}, nil)
		fixture.boards.On("Update", mock.Anything, mock.MatchedBy(func(b *Board) bool {
			return b.ID == "brd-1" && b.ClosedAt != nil
		})).Return(nil)

		leadReach := authorization.NewReachDomain(lead.ID, []authorization.AgentNodeVo{
			{AgentID: lead.ID, ProjectID: "p1"},
			{AgentID: worker.ID, ParentAgentID: lead.ID, ProjectID: "p1"},
		})

		result, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", Name: "boards", Reach: leadReach, CallerAgentID: lead.ID,
		})

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{worker.ID, lead.ID}, result.StoppedAgentIDs)
		workerProcess.AssertCalled(t, "Signal", ProcessSignalTerminate)

		// The closer is stopped asynchronously after callerStopDelay.
		require.Eventually(t, func() bool {
			return fixture.useCase.HasProgramEnded(lead.ID) || !func() bool { live, _ := fixture.useCase.live.Lookup(lead.ID); return live != nil }()
		}, 2*time.Second, 5*time.Millisecond)
		leadProcess.AssertCalled(t, "Signal", ProcessSignalTerminate)
	})

	t.Run("Success: closing a Board cancels its queued agent", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		fixture.expectCreate()

		first := newScriptedProcess(0)
		first.endsOn(ProcessSignalTerminate)
		fixture.proxy.On("Start", mock.Anything).Return(first, nil).Once()
		firstAgent, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Name: "main-worker"})
		require.NoError(t, err)

		searchBoard := &Board{ID: "brd-s", ProjectID: "p1", Name: "search", NameKey: "search"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "search").Return(searchBoard, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-s"}).Return([]Board{*searchBoard}, nil).Maybe()

		queued, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "queued-search", Board: "search", QueueWhenFull: true,
		})
		require.NoError(t, err)
		require.Equal(t, AgentStatusQueued, queued.Status)

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: queued.ID, ProjectID: "p1", BoardID: "brd-s", Status: "queued"},
		}, nil)
		fixture.repository.On("FindByID", mock.Anything, queued.ID).Return(&Agent{
			ID: queued.ID, ProjectID: "p1", BoardID: "brd-s", Status: "queued",
		}, nil)
		fixture.boards.On("Update", mock.Anything, mock.MatchedBy(func(b *Board) bool {
			return b.ID == "brd-s" && b.ClosedAt != nil
		})).Return(nil)

		result, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", Name: "search", Reach: developerReach(),
		})
		require.NoError(t, err)
		assert.Equal(t, []string{queued.ID}, result.StoppedAgentIDs)
		assert.Equal(t, 0, fixture.useCase.live.queue.Position("p1", queued.ID))

		fixture.repository.On("FindByID", mock.Anything, firstAgent.ID).Return(&Agent{ID: firstAgent.ID, ProjectID: "p1", Status: "exited"}, nil).Maybe()
		fixture.useCase.StopAll(context.Background())
	})

	t.Run("Fail: an agent may not close an empty Board; the Developer may", func(t *testing.T) {
		fixture := newFixture(t)
		release := &Board{ID: "brd-empty", ProjectID: "p1", Name: "release", NameKey: "release"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "release").Return(release, nil)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: "lead", ProjectID: "p1", BoardID: "", Status: "running"},
		}, nil)
		agentReach := authorization.NewReachDomain("lead", []authorization.AgentNodeVo{{AgentID: "lead", ProjectID: "p1"}})

		_, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", Name: "release", Reach: agentReach, CallerAgentID: "lead",
		})
		assert.ErrorIs(t, err, authorization.ErrOutsideReach)
		fixture.boards.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)

		fixture.boards.On("Update", mock.Anything, mock.MatchedBy(func(b *Board) bool {
			return b.ID == "brd-empty" && b.ClosedAt != nil
		})).Return(nil).Once()
		_, err = fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", Name: "release", Reach: developerReach(),
		})
		require.NoError(t, err)
	})

	t.Run("Success: closing by BoardID ignores a newly opened Board with the same name", func(t *testing.T) {
		fixture := newFixture(t)
		closedAt := time.Now()
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-old"}).Return([]Board{
			{ID: "brd-old", ProjectID: "p1", Name: "search", NameKey: "search", ClosedAt: &closedAt},
		}, nil).Once()

		_, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", BoardID: "brd-old", Reach: developerReach(),
		})
		assert.ErrorIs(t, err, ErrBoardNotFound)
		fixture.boards.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)

		openBoard := Board{ID: "brd-new", ProjectID: "p1", Name: "search", NameKey: "search"}
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-new"}).Return([]Board{openBoard}, nil).Once()
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{}, nil).Once()
		fixture.boards.On("Update", mock.Anything, mock.MatchedBy(func(b *Board) bool {
			return b.ID == "brd-new" && b.ClosedAt != nil
		})).Return(nil).Once()

		_, err = fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{
			ProjectID: "p1", BoardID: "brd-new", Reach: developerReach(),
		})
		require.NoError(t, err)
	})

	t.Run("Fail: a Board whose close cannot be recorded stops nobody", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		defer process.end()
		worker := fixture.startAgent(t, "worker", process, false)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{{ID: worker.ID, ProjectID: "p1", BoardID: workBoard.ID, Status: "running"}}, nil)
		fixture.boards.On("Update", mock.Anything, mock.Anything).Return(errStorage)

		_, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{ProjectID: "p1", Name: "work", Reach: developerReach()})

		assert.ErrorIs(t, err, errStorage)
		process.AssertNotCalled(t, "Signal", mock.Anything)
	})

	t.Run("Success: an agent that cannot be stopped is left out of the result and keeps nobody else from being stopped", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.endsOn(ProcessSignalTerminate)
		worker := fixture.startAgent(t, "worker", process, false)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: "unreadable", ProjectID: "p1", BoardID: workBoard.ID, Status: "running"},
			{ID: worker.ID, ProjectID: "p1", BoardID: workBoard.ID, Status: "running"},
		}, nil)
		fixture.repository.On("FindByID", mock.Anything, "unreadable").Return(nil, errStorage)
		fixture.repository.On("FindByID", mock.Anything, worker.ID).Return(&Agent{ID: worker.ID, ProjectID: "p1", BoardID: workBoard.ID, Status: "exited"}, nil)
		fixture.boards.On("Update", mock.Anything, mock.Anything).Return(nil)

		result, err := fixture.useCase.CloseBoard(context.Background(), CloseBoardDto{ProjectID: "p1", Name: "work", Reach: developerReach()})

		require.NoError(t, err)
		assert.Equal(t, []string{worker.ID}, result.StoppedAgentIDs)
	})

	t.Run("Success: stops run in parallel and complete even when caller context is canceled", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.stopGracePeriod = 80 * time.Millisecond
		fixture.expectCreate()

		board := &Board{ID: "brd-p", ProjectID: "p1", Name: "parallel", NameKey: "parallel"}
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "parallel").Return(board, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-p"}).Return([]Board{*board}, nil).Maybe()

		// Two stubborn processes that ignore SIGTERM and only exit on SIGKILL (each waits stopGracePeriod).
		// A polite request returns once both were made, or after a while when the other one does not come.
		signals := make(chan ProcessSignal, 4)
		bothAsked := make(chan struct{})
		asked := atomic.Int32{}
		stubborn := func() *scriptedProcess {
			process := newScriptedProcess(137)
			process.On("Signal", ProcessSignalTerminate).Run(func(mock.Arguments) {
				signals <- ProcessSignalTerminate
				if asked.Add(1) == 2 {
					close(bothAsked)
				}
				select {
				case <-bothAsked:
				case <-time.After(5 * time.Second):
				}
			}).Return(nil)
			process.On("Signal", ProcessSignalKill).Run(func(mock.Arguments) {
				signals <- ProcessSignalKill
				process.end()
			}).Return(nil)
			return process
		}
		p1, p2 := stubborn(), stubborn()
		fixture.proxy.On("Start", mock.Anything).Return(p1, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(p2, nil).Once()

		a1, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "s1", Board: "parallel"})
		require.NoError(t, err)
		a2, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Name: "s2", Board: "parallel"})
		require.NoError(t, err)

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
			{ID: a1.ID, ProjectID: "p1", BoardID: "brd-p", Status: "running"},
			{ID: a2.ID, ProjectID: "p1", BoardID: "brd-p", Status: "running"},
		}, nil)
		fixture.repository.On("FindByID", mock.Anything, a1.ID).Return(&Agent{ID: a1.ID, ProjectID: "p1", BoardID: "brd-p", Status: "exited"}, nil)
		fixture.repository.On("FindByID", mock.Anything, a2.ID).Return(&Agent{ID: a2.ID, ProjectID: "p1", BoardID: "brd-p", Status: "exited"}, nil)

		// Cancel the caller context right after Update persists the close: stops must still run to completion via WithoutCancel.
		ctx, cancel := context.WithCancel(context.Background())
		fixture.boards.On("Update", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			cancel()
		}).Return(nil).Once()

		result, err := fixture.useCase.CloseBoard(ctx, CloseBoardDto{
			ProjectID: "p1", Name: "parallel", Reach: developerReach(),
		})

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{a1.ID, a2.ID}, result.StoppedAgentIDs)
		p1.AssertCalled(t, "Signal", ProcessSignalKill)
		p2.AssertCalled(t, "Signal", ProcessSignalKill)
		close(signals)
		order := []ProcessSignal{}
		for signal := range signals {
			order = append(order, signal)
		}
		assert.Equal(t, []ProcessSignal{ProcessSignalTerminate, ProcessSignalTerminate, ProcessSignalKill, ProcessSignalKill}, order, "both are asked before either is forced: they stop in parallel")
	})
}

func TestAgentUseCase_ClosedBoardNotResumable(t *testing.T) {
	baseTime := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	closedAt := baseTime.Add(2 * time.Minute)

	t.Run("Success: List and Get mark agents on a closed Board as not Resumable while open-Board agents stay Resumable", func(t *testing.T) {
		fixture := newFixture(t)
		closedAgent := resumableRecord("a-closed", "search-lead", "daemon_stopped", 0, baseTime)
		closedAgent.BoardID = "brd-closed"
		openAgent := resumableRecord("a-open", "billing-lead", "daemon_stopped", 0, baseTime.Add(time.Second))
		openAgent.BoardID = "brd-open"
		mainAgent := resumableRecord("a-main", "main-lead", "daemon_stopped", 0, baseTime.Add(2*time.Second))
		mainAgent.BoardID = "" // started before Boards became flat

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{closedAgent, openAgent, mainAgent}, nil)
		fixture.repository.On("FindByID", mock.Anything, "a-closed").Return(&closedAgent, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-closed", "brd-open"}).Return([]Board{
			{ID: "brd-closed", ProjectID: "p1", Name: "search", NameKey: "search", ClosedAt: &closedAt},
			{ID: "brd-open", ProjectID: "p1", Name: "billing", NameKey: "billing"},
		}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-closed"}).Return([]Board{
			{ID: "brd-closed", ProjectID: "p1", Name: "search", NameKey: "search", ClosedAt: &closedAt},
		}, nil)

		listed, err := fixture.useCase.List(context.Background(), "p1")
		require.NoError(t, err)
		require.Len(t, listed, 3)
		assert.False(t, listed[0].Resumable)
		assert.Equal(t, "search", listed[0].BoardName)
		assert.True(t, listed[1].Resumable)
		assert.Equal(t, "billing", listed[1].BoardName)
		assert.False(t, listed[2].Resumable, "an agent on no Board is never resumed")
		assert.Empty(t, listed[2].BoardName)

		got, err := fixture.useCase.Get(context.Background(), "a-closed")
		require.NoError(t, err)
		assert.False(t, got.Resumable)
		assert.Equal(t, "search", got.BoardName)
	})

	t.Run("Success: ResumeProject skips agents on closed Boards without launching them and resumes open-Board agents", func(t *testing.T) {
		fixture := newFixture(t)
		closedAgent := resumableRecord("a-closed", "search-lead", "daemon_stopped", 0, baseTime)
		closedAgent.BoardID = "brd-closed"
		openAgent := resumableRecord("a-open", "billing-lead", "daemon_stopped", 0, baseTime.Add(time.Second))
		openAgent.BoardID = "brd-open"

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{closedAgent, openAgent}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-closed"}).Return([]Board{
			{ID: "brd-closed", ProjectID: "p1", Name: "search", NameKey: "search", ClosedAt: &closedAt},
		}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-open"}).Return([]Board{
			{ID: "brd-open", ProjectID: "p1", Name: "billing", NameKey: "billing"},
		}, nil)

		pOpen := newScriptedProcess(0)
		defer pOpen.end()
		fixture.proxy.On("Start", mock.Anything).Return(pOpen, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		assert.Equal(t, "a-open", result.Agents[0].Agent.ID)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[0].Outcome)
		assert.Equal(t, "billing", result.Agents[0].Agent.BoardName)
		fixture.proxy.AssertNumberOfCalls(t, "Start", 1)
		fixture.nextUpdate(t)
	})

	t.Run("Success: ResumeProject skips an agent whose Board closes mid-launch", func(t *testing.T) {
		fixture := newFixture(t)
		racer := resumableRecord("a-race", "search-lead", "daemon_stopped", 0, baseTime)
		racer.BoardID = "brd-race"
		openBoard := Board{ID: "brd-race", ProjectID: "p1", Name: "search", NameKey: "search"}
		closedBoard := openBoard
		closedBoard.ClosedAt = &closedAt

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{racer}, nil)
		// First FindByIDs (top of resumeOne) sees the Board open; second (commitBoardLocked in launch) sees it closed.
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-race"}).Return([]Board{openBoard}, nil).Once()
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-race"}).Return([]Board{closedBoard}, nil).Once()

		process := newScriptedProcess(137)
		process.endsOn(ProcessSignalKill)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		assert.Empty(t, result.Agents)
		process.AssertCalled(t, "Signal", ProcessSignalKill)
	})
}
