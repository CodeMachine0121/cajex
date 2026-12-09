package review

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockChangeProxy is a testify mock of IChangeProxy.
type MockChangeProxy struct {
	mock.Mock
}

func (m *MockChangeProxy) ListChanges(ctx context.Context, query ChangeQueryDto) (ChangeListDto, error) {
	args := m.Called(ctx, query)
	return args.Get(0).(ChangeListDto), args.Error(1)
}

func (m *MockChangeProxy) GetFileChange(ctx context.Context, query FileChangeQueryDto) (FileChangeDto, error) {
	args := m.Called(ctx, query)
	return args.Get(0).(FileChangeDto), args.Error(1)
}

func (m *MockChangeProxy) GetNewVersion(ctx context.Context, query FileChangeQueryDto) ([]DiffLineDto, error) {
	args := m.Called(ctx, query)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]DiffLineDto), args.Error(1)
}

func (m *MockChangeProxy) MarkViewed(ctx context.Context, query ViewedQueryDto) error {
	return m.Called(ctx, query).Error(0)
}

func (m *MockChangeProxy) UnmarkViewed(ctx context.Context, query ViewedQueryDto) error {
	return m.Called(ctx, query).Error(0)
}
