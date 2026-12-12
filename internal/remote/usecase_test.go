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

	// Refresh rotates tokens atomically via compare-and-swap.
	current = now.Add(50 * time.Minute)
	refreshHash := RawSecretVo{Value: session.RefreshToken}.SHA256Hex()
	repo.On("FindByRefreshTokenHash", ctx, refreshHash).Return(&saved, nil).Once()
	var rotation TokenRotationDto
	repo.On("RotateTokens", ctx, mock.AnythingOfType("remote.TokenRotationDto")).Run(func(args mock.Arguments) {
		rotation = args.Get(1).(TokenRotationDto)
	}).Return(true, nil).Once()

	refreshed, err := useCase.RefreshDeviceToken(ctx, session.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, session.AccessToken, refreshed.AccessToken)
	assert.NotEqual(t, session.RefreshToken, refreshed.RefreshToken)
	assert.Equal(t, refreshHash, rotation.ExpectedRefreshTokenHash)
	assert.NotEqual(t, saved.AccessTokenHash, rotation.AccessTokenHash)

	// Concurrent refresh losing compare-and-swap fails with ErrDeviceTokenInvalid.
	repo.On("FindByRefreshTokenHash", ctx, refreshHash).Return(&saved, nil).Once()
	repo.On("RotateTokens", ctx, mock.AnythingOfType("remote.TokenRotationDto")).Return(false, nil).Once()
	_, err = useCase.RefreshDeviceToken(ctx, session.RefreshToken)
	assert.ErrorIs(t, err, ErrDeviceTokenInvalid)

	// Revoke atomically marks revoked and wipes hashes.
	rotatedRecord := saved
	rotatedRecord.AccessTokenHash = rotation.AccessTokenHash
	rotatedRecord.RefreshTokenHash = rotation.RefreshTokenHash
	repo.On("FindByID", ctx, saved.DeviceID).Return(&rotatedRecord, nil).Once()
	repo.On("Revoke", ctx, saved.DeviceID, current.UnixMilli()).Return(true, nil).Once()

	revokedDto, err := useCase.RevokePairedDevice(ctx, saved.DeviceID)
	require.NoError(t, err)
	assert.True(t, revokedDto.Revoked)

	repo.AssertExpectations(t)
}

func TestRemoteUseCase_EnableAndDisableRemote(t *testing.T) {
	ctx := context.Background()

	t.Run("fails when no runtime controller is attached", func(t *testing.T) {
		useCase := NewRemoteUseCase(new(MockPairedDeviceRepository), nil, nil)

		_, err := useCase.EnableRemote(ctx)
		assert.ErrorIs(t, err, ErrRemoteRuntimeUnavailable)

		_, err = useCase.DisableRemote(ctx)
		assert.ErrorIs(t, err, ErrRemoteRuntimeUnavailable)
	})

	t.Run("enables remote listener, attaches live endpoint reader, then disables cleanly", func(t *testing.T) {
		repo := new(MockPairedDeviceRepository)
		controller := new(MockRemoteRuntimeController)
		reader := new(MockRemoteEndpointReader)
		expectedEndpoint := RemoteEndpointVo{
			Enabled:        true,
			Hostname:       "cajex",
			StateDirectory: "/home/dev/.cajex/tailscale",
			ListenAddress:  ":41643",
			TailscaleIPs:   []string{"100.64.0.10"},
			MagicDNSName:   "cajex.tailnet.ts.net",
			Endpoint:       "http://cajex.tailnet.ts.net:41643",
			AuthURL:        "https://login.tailscale.com/a/abc123",
		}
		reader.On("EndpointStatus").Return(expectedEndpoint)
		controller.On("Enable", ctx).Return(reader, nil).Once()
		controller.On("Disable", ctx).Return(nil).Once()

		useCase := NewRemoteUseCase(repo, nil, nil)
		useCase.SetRuntimeController(controller)

		// Initially disabled.
		initial := useCase.GetRemoteStatus(ctx, nil)
		assert.False(t, initial.Endpoint.Enabled)

		// Enable attaches reader and returns live status.
		enabled, err := useCase.EnableRemote(ctx)
		require.NoError(t, err)
		assert.Equal(t, expectedEndpoint, enabled.Endpoint)
		assert.True(t, useCase.GetRemoteStatus(ctx, nil).Endpoint.Enabled)

		// Pairing code picks up the live endpoint once enabled.
		code, err := useCase.CreatePairingCode(ctx, 300)
		require.NoError(t, err)
		assert.Equal(t, expectedEndpoint.Endpoint, code.Endpoint)

		// Disable clears endpoint reader and returns disabled status.
		disabled, err := useCase.DisableRemote(ctx)
		require.NoError(t, err)
		assert.False(t, disabled.Endpoint.Enabled)
		assert.Empty(t, disabled.Endpoint.Endpoint)
		assert.False(t, useCase.GetRemoteStatus(ctx, nil).Endpoint.Enabled)

		controller.AssertExpectations(t)
		reader.AssertExpectations(t)
	})
}
