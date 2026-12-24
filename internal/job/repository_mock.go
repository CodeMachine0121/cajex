package job

import (
	"context"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// MockWorktreeGarbageCollector is the testify double of IWorktreeGarbageCollector.
type MockWorktreeGarbageCollector struct {
	mock.Mock
}

func (m *MockWorktreeGarbageCollector) CollectGarbage(ctx context.Context) (worktree.GarbageCollectionDto, error) {
	args := m.Called(ctx)
	dto, _ := args.Get(0).(worktree.GarbageCollectionDto)
	return dto, args.Error(1)
}

// MockQuietNoticeGiver is the testify double of IQuietNoticeGiver.
type MockQuietNoticeGiver struct {
	mock.Mock
}

func (m *MockQuietNoticeGiver) GiveDueNotices(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

// MockAgentWakeChecker is the testify double of IAgentWakeChecker.
type MockAgentWakeChecker struct {
	mock.Mock
}

func (m *MockAgentWakeChecker) FollowUpTries(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

// MockBackgroundJob is the testify double of IBackgroundJob.
type MockBackgroundJob struct {
	mock.Mock
}

func (m *MockBackgroundJob) Name() string { return m.Called().String(0) }

func (m *MockBackgroundJob) Interval() time.Duration { return m.Called().Get(0).(time.Duration) }

func (m *MockBackgroundJob) Run(ctx context.Context) error { return m.Called(ctx).Error(0) }
