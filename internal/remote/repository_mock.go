package remote

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockPairedDeviceRepository mocks IPairedDeviceRepository for unit tests.
type MockPairedDeviceRepository struct {
	mock.Mock
}

func (m *MockPairedDeviceRepository) Create(ctx context.Context, record PairedDevice) error {
	args := m.Called(ctx, record)
	return args.Error(0)
}

func (m *MockPairedDeviceRepository) FindByID(ctx context.Context, deviceID string) (*PairedDevice, error) {
	args := m.Called(ctx, deviceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*PairedDevice), args.Error(1)
}

func (m *MockPairedDeviceRepository) FindByAccessTokenHash(ctx context.Context, tokenHash string) (*PairedDevice, error) {
	args := m.Called(ctx, tokenHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*PairedDevice), args.Error(1)
}

func (m *MockPairedDeviceRepository) FindByRefreshTokenHash(ctx context.Context, tokenHash string) (*PairedDevice, error) {
	args := m.Called(ctx, tokenHash)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*PairedDevice), args.Error(1)
}

func (m *MockPairedDeviceRepository) List(ctx context.Context) ([]PairedDevice, error) {
	args := m.Called(ctx)
	records, _ := args.Get(0).([]PairedDevice)
	return records, args.Error(1)
}

func (m *MockPairedDeviceRepository) ListActive(ctx context.Context) ([]PairedDevice, error) {
	args := m.Called(ctx)
	records, _ := args.Get(0).([]PairedDevice)
	return records, args.Error(1)
}

func (m *MockPairedDeviceRepository) TouchLastSeen(ctx context.Context, deviceID string, lastSeenAtUnixMilli int64) error {
	args := m.Called(ctx, deviceID, lastSeenAtUnixMilli)
	return args.Error(0)
}

func (m *MockPairedDeviceRepository) RotateTokens(ctx context.Context, rotation TokenRotationDto) (bool, error) {
	args := m.Called(ctx, rotation)
	return args.Bool(0), args.Error(1)
}

func (m *MockPairedDeviceRepository) Revoke(ctx context.Context, deviceID string, revokedAtUnixMilli int64) (bool, error) {
	args := m.Called(ctx, deviceID, revokedAtUnixMilli)
	return args.Bool(0), args.Error(1)
}

func (m *MockPairedDeviceRepository) RevokeAll(ctx context.Context, revokedAtUnixMilli int64) (int64, error) {
	args := m.Called(ctx, revokedAtUnixMilli)
	return args.Get(0).(int64), args.Error(1)
}

// MockRemoteEndpointReader mocks IRemoteEndpointReader for unit tests.
type MockRemoteEndpointReader struct {
	mock.Mock
}

func (m *MockRemoteEndpointReader) EndpointStatus() RemoteEndpointVo {
	args := m.Called()
	return args.Get(0).(RemoteEndpointVo)
}

// MockDeviceTokenAuthenticator mocks IDeviceTokenAuthenticator for guard tests.
type MockDeviceTokenAuthenticator struct {
	mock.Mock
}

func (m *MockDeviceTokenAuthenticator) AuthenticateAccessToken(ctx context.Context, rawToken string) (PairedDeviceDto, error) {
	args := m.Called(ctx, rawToken)
	return args.Get(0).(PairedDeviceDto), args.Error(1)
}

// MockRemoteRuntimeController mocks IRemoteRuntimeController for unit tests.
type MockRemoteRuntimeController struct {
	mock.Mock
}

func (m *MockRemoteRuntimeController) Enable(ctx context.Context) (IRemoteEndpointReader, error) {
	args := m.Called(ctx)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(IRemoteEndpointReader), args.Error(1)
}

func (m *MockRemoteRuntimeController) Disable(ctx context.Context) error {
	args := m.Called(ctx)
	return args.Error(0)
}
