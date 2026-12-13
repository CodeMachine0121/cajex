package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAgentUseCase_ProjectListenersAndCountActive(t *testing.T) {
	t.Run("ProjectOpened starts recovered waiting agents in order", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		fixture.repository.On("FindActive", mock.Anything).Return([]Agent{
			{ID: "q1", ProjectID: "p1", Name: "a", Command: "a", Program: "claude-code", PermissionLevel: "auto", Status: "queued"},
			{ID: "q2", ProjectID: "p1", Name: "b", Command: "b", Program: "claude-code", PermissionLevel: "auto", Status: "queued"},
		}, nil)
		require.NoError(t, fixture.useCase.RecoverAfterRestart(context.Background()))
		first := newScriptedProcess(0)
		defer fixture.finish(first)
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "a" })).Return(first, nil).Once()

		fixture.useCase.ProjectOpened(context.Background(), "p1")

		updated := fixture.updateOf(t, "q1", "running")
		assert.Equal(t, "q1", updated.ID)
		assert.Equal(t, 1, fixture.useCase.queue.Position("p1", "q2"))
	})

	t.Run("ProjectUnregistered deletes agent records of the project", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("DeleteByProject", mock.Anything, "p1").Return(nil).Once()

		fixture.useCase.ProjectUnregistered(context.Background(), "p1")

		fixture.repository.AssertExpectations(t)
	})

	t.Run("ProjectUnregistered logs and swallows storage errors", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("DeleteByProject", mock.Anything, "p1").Return(errStorage).Once()

		assert.NotPanics(t, func() {
			fixture.useCase.ProjectUnregistered(context.Background(), "p1")
		})
		fixture.repository.AssertExpectations(t)
	})

	t.Run("CountActive counts queued, starting, running and frozen of the project only", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindActive", mock.Anything).Return([]Agent{
			{ID: "1", ProjectID: "p1", Status: "running"},
			{ID: "2", ProjectID: "p1", Status: "queued"},
			{ID: "3", ProjectID: "p1", Status: "frozen"},
			{ID: "4", ProjectID: "p1", Status: "starting"},
			{ID: "5", ProjectID: "p1", Status: "exited"},
			{ID: "6", ProjectID: "p2", Status: "running"},
		}, nil)

		count, err := fixture.useCase.CountActive(context.Background(), "p1")

		require.NoError(t, err)
		assert.Equal(t, 4, count)
	})

	t.Run("CountActive propagates storage errors", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindActive", mock.Anything).Return(nil, errStorage)

		_, err := fixture.useCase.CountActive(context.Background(), "p1")

		assert.ErrorIs(t, err, errStorage)
	})
}
