package remote

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRemoteUseCase_PairAuthenticateRefreshRevoke(t *testing.T) {
	now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	current := now
	repo := new(MockPairedDeviceRepository)
	reader := new(MockRemoteEndpointReader)
	reader.On("EndpointStatus").Return(RemoteEndpointVo{
		Enabled:      true,
		Hostname:     "cajex",
		MagicDNSName: "cajex.tailnet.ts.net",
		Endpoint:     "http://cajex.tailnet.ts.net:41643",
	})

	useCase := NewRemoteUseCase(repo, reader, func() time.Time { return current })
	ctx := context.Background()

	codeDto, err := useCase.CreatePairingCode(ctx, 300)
	require.NoError(t, err)
	assert.Equal(t, "http://cajex.tailnet.ts.net:41643", codeDto.Endpoint)

	var saved PairedDevice
	repo.On("Create", ctx, mock.AnythingOfType("remote.PairedDevice")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(PairedDevice)
	}).Return(nil).Once()

	session, err := useCase.PairDevice(ctx, PairDeviceInputDto{
		Code:           codeDto.Code,
		DeviceName:     "iPhone 16 Pro",
		DevicePlatform: "ios",
	})
	require.NoError(t, err)
	assert.Equal(t, "iPhone 16 Pro", session.Device.Name)
	assert.NotEmpty(t, session.AccessToken)
	assert.NotEmpty(t, session.RefreshToken)

	// Reusing the same pairing code fails immediately.
	_, err = useCase.PairDevice(ctx, PairDeviceInputDto{
		Code:           codeDto.Code,
		DeviceName:     "Second iPhone",
		DevicePlatform: "ios",
	})
	assert.ErrorIs(t, err, ErrPairingCodeInvalid)

	// Authenticate access token succeeds.
	accessHash := RawSecretVo{Value: session.AccessToken}.SHA256Hex()
	repo.On("FindByAccessTokenHash", ctx, accessHash).Return(&saved, nil).Once()
	authed, err := useCase.AuthenticateAccessToken(ctx, session.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, saved.DeviceID, authed.DeviceID)

	// Refresh rotates tokens.
	current = now.Add(50 * time.Minute)
	refreshHash := RawSecretVo{Value: session.RefreshToken}.SHA256Hex()
	repo.On("FindByRefreshTokenHash", ctx, refreshHash).Return(&saved, nil).Once()
	var rotated PairedDevice
	repo.On("Update", ctx, mock.AnythingOfType("remote.PairedDevice")).Run(func(args mock.Arguments) {
		rotated = args.Get(1).(PairedDevice)
	}).Return(nil).Once()

	refreshed, err := useCase.RefreshDeviceToken(ctx, session.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, session.AccessToken, refreshed.AccessToken)
	assert.NotEqual(t, session.RefreshToken, refreshed.RefreshToken)
	assert.NotEqual(t, saved.AccessTokenHash, rotated.AccessTokenHash)

	// Revoke wipes hashes and marks revoked.
	repo.On("FindByID", ctx, saved.DeviceID).Return(&rotated, nil).Once()
	var revokedRecord PairedDevice
	repo.On("Update", ctx, mock.AnythingOfType("remote.PairedDevice")).Run(func(args mock.Arguments) {
		revokedRecord = args.Get(1).(PairedDevice)
	}).Return(nil).Once()

	revokedDto, err := useCase.RevokePairedDevice(ctx, saved.DeviceID)
	require.NoError(t, err)
	assert.True(t, revokedDto.Revoked)
	assert.True(t, revokedRecord.Revoked)
	assert.Empty(t, revokedRecord.AccessTokenHash)
	assert.Empty(t, revokedRecord.RefreshTokenHash)

	repo.AssertExpectations(t)
}
