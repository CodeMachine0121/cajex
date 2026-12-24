package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// whileItGetsInLine runs meanwhile when a start on the not yet existing Board has found the project full and waits for
// the Boards, which are held until meanwhile is over.
func (f *useCaseFixture) whileItGetsInLine(board string, meanwhile func()) {
	f.boards.On("FindOpenByKey", mock.Anything, "p1", board).Run(func(mock.Arguments) {
		f.useCase.live.mutex.Lock() // the start cannot look for a place before the Boards are held here
		go func() {
			f.useCase.boards.mutex.Lock()
			defer f.useCase.boards.mutex.Unlock()
			f.useCase.live.mutex.Unlock()
			time.Sleep(20 * time.Millisecond) // the start looks for a place, finds none and waits for the Boards
			meanwhile()
		}()
	}).Return(nil, ErrBoardNotFound).Once()
	f.boards.On("FindOpenByKey", mock.Anything, "p1", board).Return(nil, ErrBoardNotFound)
}

func TestAgentUseCase_Start_WhatChangesOnTheWayIntoTheLine(t *testing.T) {
	t.Run("a place that frees meanwhile is taken at once, and the new Board is opened once", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		first := newScriptedProcess(0)
		running := fixture.startAgent(t, "r1", first, true)
		second := newScriptedProcess(0)
		defer second.end()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(second, nil).Once()
		fixture.boards.On("Create", mock.Anything, mock.Anything).Return(nil)
		fixture.whileItGetsInLine("fresh", func() {
			first.end()
			fixture.updateOf(t, running.ID, "exited")
		})

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "fresh", Launch: launchOf("h2"), QueueWhenFull: true})

		require.NoError(t, err)
		assert.Equal(t, AgentStatusRunning, started.Status)
		assert.Equal(t, "fresh", started.BoardName)
		fixture.boards.AssertNumberOfCalls(t, "Create", 1)
		fixture.boards.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})

	t.Run("a Project frozen meanwhile refuses the agent and opens no Board", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		first := newScriptedProcess(0)
		first.On("Signal", ProcessSignalPause).Return(nil)
		defer first.end()
		fixture.startAgent(t, "r1", first, true)
		fixture.whileItGetsInLine("fresh", func() {
			_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
			assert.NoError(t, err)
		})

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "fresh", Launch: launchOf("h2"), QueueWhenFull: true})

		assert.ErrorIs(t, err, ErrProjectFrozen)
		fixture.boards.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
		fixture.repository.AssertNumberOfCalls(t, "Create", 1)
	})

	t.Run("a Board closed meanwhile refuses the agent", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		first := newScriptedProcess(0)
		defer first.end()
		fixture.startAgent(t, "r1", first, true)
		closedAt := time.Now()
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "search").Return(&Board{ID: "brd-s", ProjectID: "p1", Name: "search", NameKey: "search"}, nil)
		fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-s"}).Return([]Board{{ID: "brd-s", ProjectID: "p1", Name: "search", ClosedAt: &closedAt}}, nil)

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "search", Launch: launchOf("h2"), QueueWhenFull: true})

		assert.ErrorIs(t, err, ErrBoardClosed)
		fixture.repository.AssertNumberOfCalls(t, "Create", 1)
	})
}

func TestAgentUseCase_ResumeProject_AnAgentThatHasToWait(t *testing.T) {
	createdAt := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	searchBoard := Board{ID: "brd-s", ProjectID: "p1", Name: "search", NameKey: "search"}
	closedAt := createdAt.Add(time.Hour)
	closedBoard := searchBoard
	closedBoard.ClosedAt = &closedAt
	// resumeTwo resumes a, which takes the only place, and b, whose Board is looked up a second time on its way into the line.
	resumeTwo := func(t *testing.T, secondLook func(fixture *useCaseFixture)) (*useCaseFixture, ResumeProjectDto, error) {
		fixture := newFixtureWithCap(t, 1)
		a := resumableRecord("a", "a", "daemon_stopped", 0, createdAt)
		b := resumableRecord("b", "b", "daemon_stopped", 0, createdAt.Add(time.Second))
		b.BoardID = searchBoard.ID
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{a, b}, nil)
		fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{Status: "exited"}, nil).Maybe()
		process := newScriptedProcess(0)
		process.endsOn(ProcessSignalTerminate)
		t.Cleanup(process.end)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
		fixture.boards.On("FindByIDs", mock.Anything, []string{searchBoard.ID}).Return([]Board{searchBoard}, nil).Once()
		secondLook(fixture)
		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		return fixture, result, err
	}

	t.Run("is left alone when its Board closes meanwhile", func(t *testing.T) {
		_, result, err := resumeTwo(t, func(fixture *useCaseFixture) {
			fixture.boards.On("FindByIDs", mock.Anything, []string{searchBoard.ID}).Return([]Board{closedBoard}, nil)
		})

		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		assert.Equal(t, "a", result.Agents[0].Agent.ID)
	})

	t.Run("ends the resume when its Board cannot be read", func(t *testing.T) {
		_, _, err := resumeTwo(t, func(fixture *useCaseFixture) {
			fixture.boards.On("FindByIDs", mock.Anything, []string{searchBoard.ID}).Return(nil, errStorage)
		})

		assert.ErrorIs(t, err, errStorage)
	})

	t.Run("ends the resume when the Daemon begins to stop", func(t *testing.T) {
		_, _, err := resumeTwo(t, func(fixture *useCaseFixture) {
			fixture.boards.On("FindByIDs", mock.Anything, []string{searchBoard.ID}).Run(func(mock.Arguments) {
				go fixture.useCase.StopAll(context.Background())
				fixture.awaitStopping(t) // StopAll refuses new starts by now, and waits for this one
			}).Return([]Board{searchBoard}, nil)
		})

		assert.ErrorIs(t, err, ErrDaemonStopping)
	})

	t.Run("is reported as failed when its place in the line cannot be recorded", func(t *testing.T) {
		fixture, result, err := resumeTwo(t, func(fixture *useCaseFixture) {
			fixture.boards.On("FindByIDs", mock.Anything, []string{searchBoard.ID}).Return([]Board{searchBoard}, nil)
			fixture.repository.ExpectedCalls = append([]*mock.Call{
				fixture.repository.On("Update", mock.Anything, mock.MatchedBy(func(record *Agent) bool { return record.Status == "queued" })).Return(errStorage),
			}, fixture.repository.ExpectedCalls...)
		})

		require.NoError(t, err)
		require.Len(t, result.Agents, 2)
		assert.Equal(t, ResumeOutcomeFailed, result.Agents[1].Outcome)
		assert.Equal(t, "storage failed", result.Agents[1].Reason)
		assert.Equal(t, AgentStatusExited, result.Agents[1].Agent.Status)
		assert.Equal(t, "search", result.Agents[1].Agent.BoardName)
		fixture.repository.On("FindActive", mock.Anything).Return([]Agent{}, nil)
		inLine, err := fixture.useCase.CountActive(context.Background(), "p1")
		require.NoError(t, err)
		assert.Equal(t, 1, inLine, "only a is left; b has left the line again")
	})
}

func TestAgentUseCase_ResumeProject_EndsWhenTheDaemonIsStoppingBeforeAnAgentIsClaimed(t *testing.T) {
	fixture := newFixture(t)
	record := resumableRecord("a", "a", "daemon_stopped", 0, time.Now())
	fixture.repository.On("FindAll", mock.Anything, "p1").Run(func(mock.Arguments) {
		go fixture.useCase.StopAll(context.Background())
		fixture.awaitStopping(t) // the resume was accepted before, so StopAll waits for it
	}).Return([]Agent{record}, nil)

	_, err := fixture.useCase.ResumeProject(context.Background(), "p1")

	assert.ErrorIs(t, err, ErrDaemonStopping)
	fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
	fixture.repository.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestAgentUseCase_AWaitingAgentWithoutAnOpenBoardNeverStarts(t *testing.T) {
	closedAt := time.Now()
	tests := []struct {
		name    string
		boardID string
	}{
		{name: "its Board was closed", boardID: "brd-s"},
		{name: "it is on no Board"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.boards.On("FindByIDs", mock.Anything, []string{"brd-s"}).Return([]Board{{ID: "brd-s", ProjectID: "p1", Name: "search", ClosedAt: &closedAt}}, nil).Maybe()
			fixture.repository.On("FindActive", mock.Anything).Return([]Agent{{ID: "w1", ProjectID: "p1", BoardID: tt.boardID, Status: "queued", Program: "claude-code", CreatedAt: closedAt}}, nil)
			require.NoError(t, fixture.useCase.RecoverAfterRestart(context.Background()))

			fixture.useCase.ProjectOpened(context.Background(), "p1")

			ended := fixture.nextUpdate(t)
			assert.Equal(t, "w1", ended.ID)
			assert.Equal(t, "exited", ended.Status)
			assert.Equal(t, "stopped", ended.ExitReason)
			fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
		})
	}
}
