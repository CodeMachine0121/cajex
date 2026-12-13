package project

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockProjectRepository is a testify mock of IProjectRepository.
type MockProjectRepository struct {
	mock.Mock
}

func (m *MockProjectRepository) Create(ctx context.Context, record Project) error {
	return m.Called(ctx, record).Error(0)
}

func (m *MockProjectRepository) FindByID(ctx context.Context, projectID string) (*Project, error) {
	args := m.Called(ctx, projectID)
	record, _ := args.Get(0).(*Project)
	return record, args.Error(1)
}

func (m *MockProjectRepository) FindByName(ctx context.Context, name string) (*Project, error) {
	args := m.Called(ctx, name)
	record, _ := args.Get(0).(*Project)
	return record, args.Error(1)
}

func (m *MockProjectRepository) List(ctx context.Context) ([]Project, error) {
	args := m.Called(ctx)
	records, _ := args.Get(0).([]Project)
	return records, args.Error(1)
}

func (m *MockProjectRepository) Delete(ctx context.Context, projectID string) error {
	return m.Called(ctx, projectID).Error(0)
}

// MockRepositoryProxy is a testify mock of IRepositoryProxy.
type MockRepositoryProxy struct {
	mock.Mock
}

func (m *MockRepositoryProxy) TopLevel(ctx context.Context, path string) (string, error) {
	args := m.Called(ctx, path)
	return args.String(0), args.Error(1)
}

func (m *MockRepositoryProxy) CurrentBranch(ctx context.Context, path string) (string, error) {
	args := m.Called(ctx, path)
	return args.String(0), args.Error(1)
}

func (m *MockRepositoryProxy) ResolveFolder(ctx context.Context, path string) (string, error) {
	args := m.Called(ctx, path)
	return args.String(0), args.Error(1)
}

func (m *MockRepositoryProxy) FindRepositories(ctx context.Context, search RepositorySearchVo) ([]string, error) {
	args := m.Called(ctx, search)
	folders, _ := args.Get(0).([]string)
	return folders, args.Error(1)
}

// MockProjectCloseListener is a testify mock of IProjectCloseListener.
type MockProjectCloseListener struct {
	mock.Mock
}

func (m *MockProjectCloseListener) ProjectClosed(ctx context.Context, projectID string) {
	m.Called(ctx, projectID)
}

// MockProjectOpenListener is a testify mock of IProjectOpenListener.
type MockProjectOpenListener struct {
	mock.Mock
}

func (m *MockProjectOpenListener) ProjectOpened(ctx context.Context, projectID string) {
	m.Called(ctx, projectID)
}

// MockProjectUnregisterListener is a testify mock of IProjectUnregisterListener.
type MockProjectUnregisterListener struct {
	mock.Mock
}

func (m *MockProjectUnregisterListener) ProjectUnregistered(ctx context.Context, projectID string) {
	m.Called(ctx, projectID)
}

// MockProjectRegisterListener is a testify mock of IProjectRegisterListener.
type MockProjectRegisterListener struct {
	mock.Mock
}

func (m *MockProjectRegisterListener) ProjectRegistered(ctx context.Context, projectID string) {
	m.Called(ctx, projectID)
}

// MockActiveAgentCounter is a testify mock of IActiveAgentCounter.
type MockActiveAgentCounter struct {
	mock.Mock
}

func (m *MockActiveAgentCounter) CountActive(ctx context.Context, projectID string) (int, error) {
	args := m.Called(ctx, projectID)
	return args.Int(0), args.Error(1)
}
