package job

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func TestNewBackgroundJobSettingsDomain(t *testing.T) {
	tests := []struct {
		name                                string
		chosenEnabled, environmentEnabled   string
		chosenInterval, environmentInterval string
		expectedEnabled                     bool
		expectedInterval                    time.Duration
		expectedError                       string
	}{
		{name: "defaults: on, ten minutes", expectedEnabled: true, expectedInterval: 10 * time.Minute},
		{name: "environment is used when nothing is chosen", environmentEnabled: "off", environmentInterval: "30s", expectedEnabled: false, expectedInterval: 30 * time.Second},
		{name: "the chosen value beats the environment", chosenEnabled: "ON", environmentEnabled: "off", chosenInterval: "1m", environmentInterval: "30s", expectedEnabled: true, expectedInterval: time.Minute},
		{name: "the switch accepts true/false/1/0", chosenEnabled: "1", expectedEnabled: true, expectedInterval: 10 * time.Minute},
		{name: "the switch accepts false", chosenEnabled: "false", expectedEnabled: false, expectedInterval: 10 * time.Minute},
		{name: "the switch accepts true", chosenEnabled: "true", expectedEnabled: true, expectedInterval: 10 * time.Minute},
		{name: "the switch accepts zero", chosenEnabled: "0", expectedEnabled: false, expectedInterval: 10 * time.Minute},
		{name: "zero interval turns the job off", chosenInterval: "0", expectedEnabled: true, expectedInterval: 0},
		{name: "a negative interval turns the job off", chosenInterval: "-5m", expectedEnabled: true, expectedInterval: 0},
		{name: "an unknown switch is refused", chosenEnabled: "maybe", expectedError: `invalid background jobs switch "maybe"`},
		{name: "an unreadable interval is refused", chosenInterval: "soon", expectedError: `invalid worktree clean-up interval "soon"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewBackgroundJobSettingsDomain(tt.chosenEnabled, tt.environmentEnabled, tt.chosenInterval, tt.environmentInterval)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedEnabled, settings.Enabled())
			assert.Equal(t, tt.expectedInterval, settings.WorktreeGarbageCollectionInterval())
		})
	}
}

func TestWorktreeGarbageCollectionJob(t *testing.T) {
	tests := []struct {
		name         string
		collectorErr error
	}{
		{name: "a pass that succeeds"},
		{name: "a pass that fails reports the failure", collectorErr: errors.New("boom")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			collector := new(MockWorktreeGarbageCollector)
			collector.On("CollectGarbage", mock.Anything).Return(worktree.GarbageCollectionDto{ForgottenCount: 2}, tt.collectorErr)
			backgroundJob := NewWorktreeGarbageCollectionJob(collector, time.Minute)

			err := backgroundJob.Run(context.Background())

			assert.Equal(t, tt.collectorErr, err)
			assert.Equal(t, "worktree-garbage-collection", backgroundJob.Name())
			assert.Equal(t, time.Minute, backgroundJob.Interval())
			collector.AssertExpectations(t)
		})
	}
}

func TestQuietNoticeJob(t *testing.T) {
	for _, giverErr := range []error{nil, errors.New("boom")} {
		giver := new(MockQuietNoticeGiver)
		giver.On("GiveDueNotices", mock.Anything).Return(giverErr)
		backgroundJob := NewQuietNoticeJob(giver, time.Second)

		assert.Equal(t, giverErr, backgroundJob.Run(context.Background()))
		assert.Equal(t, "quiet-notice", backgroundJob.Name())
		assert.Equal(t, time.Second, backgroundJob.Interval())
		giver.AssertExpectations(t)
	}
}

func newJob(name string, interval time.Duration, runs *atomic.Int32, runErr error) *MockBackgroundJob {
	backgroundJob := new(MockBackgroundJob)
	backgroundJob.On("Name").Return(name).Maybe()
	backgroundJob.On("Interval").Return(interval)
	backgroundJob.On("Run", mock.Anything).Run(func(mock.Arguments) { runs.Add(1) }).Return(runErr).Maybe()
	return backgroundJob
}

func TestJobScheduler(t *testing.T) {
	t.Run("runs enabled jobs on their interval, skips jobs without one, and logs failures", func(t *testing.T) {
		var fastRuns, offRuns atomic.Int32
		var logged bytes.Buffer
		settings, err := NewBackgroundJobSettingsDomain("on", "", "", "")
		require.NoError(t, err)
		scheduler := NewJobScheduler([]IBackgroundJob{
			newJob("fast", 10*time.Millisecond, &fastRuns, errors.New("boom")),
			newJob("off", 0, &offRuns, nil),
		}, settings, slog.New(slog.NewTextHandler(&logged, nil)))
		ctx, stop := context.WithCancel(context.Background())

		scheduler.Start(ctx)
		require.Eventually(t, func() bool { return fastRuns.Load() >= 2 }, 5*time.Second, 5*time.Millisecond)
		stop()
		scheduler.Wait()

		assert.Zero(t, offRuns.Load())
		assert.Contains(t, logged.String(), "background job failed")
		settled := fastRuns.Load()
		time.Sleep(50 * time.Millisecond)
		assert.Equal(t, settled, fastRuns.Load(), "no run after the scheduler stopped")
	})
	t.Run("the master switch off starts nothing", func(t *testing.T) {
		var runs atomic.Int32
		settings, err := NewBackgroundJobSettingsDomain("off", "", "", "")
		require.NoError(t, err)
		scheduler := NewJobScheduler([]IBackgroundJob{newJob("fast", time.Millisecond, &runs, nil)}, settings, slog.Default())
		ctx, stop := context.WithCancel(context.Background())

		scheduler.Start(ctx)
		time.Sleep(50 * time.Millisecond)
		stop()
		scheduler.Wait()

		assert.Zero(t, runs.Load())
	})
}

func TestAgentWakeJob(t *testing.T) {
	failure := errors.New("boom")
	checker := new(MockAgentWakeChecker)
	checker.On("FollowUpTries", mock.Anything).Return(failure).Once()
	backgroundJob := NewAgentWakeJob(checker, time.Second)

	assert.ErrorIs(t, backgroundJob.Run(context.Background()), failure)
	assert.Equal(t, "agent-wake", backgroundJob.Name())
	assert.Equal(t, time.Second, backgroundJob.Interval())
	checker.AssertExpectations(t)
}
