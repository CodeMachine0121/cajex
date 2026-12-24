package remote

import (
	"context"
	"errors"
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

var errStore = errors.New("disk full")

func TestRemoteUseCase_PairDevice_SeveralPendingCodes(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)

	// codes makes that many pairing codes, a second apart, and returns them oldest first.
	codes := func(t *testing.T, useCase *RemoteUseCase, now *time.Time, count int) []string {
		made := []string{}
		for range count {
			code, err := useCase.CreatePairingCode(ctx, 60)
			require.NoError(t, err)
			made = append(made, code.Code)
			*now = now.Add(time.Second)
		}
		return made
	}
	tests := []struct {
		name      string
		codeCount int
		wait      time.Duration
		redeemed  int
		wantErr   error
	}{
		{name: "an older code still works next to a newer one", codeCount: 2, redeemed: 0},
		{name: "the newest code works", codeCount: 2, redeemed: 1},
		{name: "the oldest of five works", codeCount: 5, redeemed: 0},
		{name: "a sixth code pushes the oldest out", codeCount: 6, redeemed: 0, wantErr: ErrPairingCodeInvalid},
		{name: "an expired code is refused while a newer one lives", codeCount: 2, wait: 58 * time.Second, redeemed: 0, wantErr: ErrPairingCodeInvalid},
		{name: "a newer code outlives an expired one", codeCount: 2, wait: 58 * time.Second, redeemed: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := start
			repository := new(MockPairedDeviceRepository)
			if tt.wantErr == nil {
				repository.On("Create", ctx, mock.Anything).Return(nil).Once()
			}
			useCase := NewRemoteUseCase(repository, nil, func() time.Time { return now })
			made := codes(t, useCase, &now, tt.codeCount)
			now = now.Add(tt.wait)

			_, err := useCase.PairDevice(ctx, PairDeviceInputDto{Code: made[tt.redeemed], DeviceName: "Phone"})

			assert.ErrorIs(t, err, tt.wantErr)
			repository.AssertExpectations(t)
		})
	}

	t.Run("pairing with one code leaves the others", func(t *testing.T) {
		now := start
		repository := new(MockPairedDeviceRepository)
		repository.On("Create", ctx, mock.Anything).Return(nil).Twice()
		useCase := NewRemoteUseCase(repository, nil, func() time.Time { return now })
		made := codes(t, useCase, &now, 2)

		for _, code := range made {
			_, err := useCase.PairDevice(ctx, PairDeviceInputDto{Code: code, DeviceName: "Phone"})
			assert.NoError(t, err)
		}
		repository.AssertExpectations(t)
	})

	t.Run("five wrong guesses end every pending code", func(t *testing.T) {
		now := start
		useCase := NewRemoteUseCase(new(MockPairedDeviceRepository), nil, func() time.Time { return now })
		made := codes(t, useCase, &now, 2)

		for range 5 {
			_, err := useCase.PairDevice(ctx, PairDeviceInputDto{Code: "wrong", DeviceName: "Phone"})
			assert.ErrorIs(t, err, ErrPairingCodeInvalid)
		}

		for _, code := range made {
			_, err := useCase.PairDevice(ctx, PairDeviceInputDto{Code: code, DeviceName: "Phone"})
			assert.ErrorIs(t, err, ErrPairingCodeInvalid)
		}
	})
}

func TestRemoteUseCase_PairDevice_ANamelessDeviceLeavesTheCodeUsable(t *testing.T) {
	ctx := context.Background()
	repository := new(MockPairedDeviceRepository)
	repository.On("Create", ctx, mock.Anything).Return(nil).Once()
	useCase := NewRemoteUseCase(repository, nil, nil)
	code, err := useCase.CreatePairingCode(ctx, 300)
	require.NoError(t, err)

	_, err = useCase.PairDevice(ctx, PairDeviceInputDto{Code: code.Code, DeviceName: "  "})
	assert.ErrorIs(t, err, ErrDeviceNameRequired)

	_, err = useCase.PairDevice(ctx, PairDeviceInputDto{Code: code.Code, DeviceName: "Phone"})
	assert.NoError(t, err)
	repository.AssertExpectations(t)
}

func TestRemoteUseCase_PairDevice_ReportsAFailingStore(t *testing.T) {
	ctx := context.Background()
	repository := new(MockPairedDeviceRepository)
	repository.On("Create", ctx, mock.Anything).Return(errStore).Once()
	useCase := NewRemoteUseCase(repository, nil, nil)
	code, err := useCase.CreatePairingCode(ctx, 300)
	require.NoError(t, err)

	_, err = useCase.PairDevice(ctx, PairDeviceInputDto{Code: code.Code, DeviceName: "Phone"})

	assert.ErrorIs(t, err, errStore)
}

func TestRemoteUseCase_AuthenticateAccessToken(t *testing.T) {
	ctx := context.Background()
	pairedAt := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	device, tokens, err := NewPairedDeviceDomain("dev-1", "Phone", "ios", pairedAt)
	require.NoError(t, err)
	record := device.ToEntity()
	hash := RawSecretVo{Value: tokens.Access}.SHA256Hex()

	tests := []struct {
		name         string
		token        string
		now          time.Time
		setup        func(repository *MockPairedDeviceRepository)
		wantLastSeen time.Time
		wantErr      error
	}{
		{name: "Success: seen less than a minute ago, nothing is stored", token: " " + tokens.Access + " ", now: pairedAt.Add(59 * time.Second),
			wantLastSeen: pairedAt.Add(59 * time.Second),
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(&record, nil)
			}},
		{name: "Success: seen a minute ago, the new time is stored", token: tokens.Access, now: pairedAt.Add(time.Minute),
			wantLastSeen: pairedAt.Add(time.Minute),
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(&record, nil)
				repository.On("TouchLastSeen", ctx, "dev-1", pairedAt.Add(time.Minute).UnixMilli()).Return(nil).Once()
			}},
		{name: "Success: the device is let in although the time cannot be stored", token: tokens.Access, now: pairedAt.Add(time.Minute),
			wantLastSeen: pairedAt.Add(time.Minute),
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(&record, nil)
				repository.On("TouchLastSeen", ctx, "dev-1", mock.Anything).Return(errStore).Once()
			}},
		{name: "Fail: no token", token: " ", now: pairedAt, setup: func(*MockPairedDeviceRepository) {}, wantErr: ErrDeviceTokenInvalid},
		{name: "Fail: unknown token", token: tokens.Access, now: pairedAt, wantErr: ErrDeviceTokenInvalid,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(nil, ErrDeviceNotFound)
			}},
		{name: "Fail: expired token", token: tokens.Access, now: pairedAt.Add(time.Hour), wantErr: ErrDeviceTokenInvalid,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(&record, nil)
			}},
		{name: "Fail: the store fails", token: tokens.Access, now: pairedAt, wantErr: errStore,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByAccessTokenHash", ctx, hash).Return(nil, errStore)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockPairedDeviceRepository)
			tt.setup(repository)
			useCase := NewRemoteUseCase(repository, nil, func() time.Time { return tt.now })

			got, err := useCase.AuthenticateAccessToken(ctx, tt.token)

			repository.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, PairedDeviceDto{}, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "dev-1", got.DeviceID)
			assert.Equal(t, tt.wantLastSeen.UnixMilli(), got.LastSeenAtUnixMilli)
		})
	}
}

func TestRemoteUseCase_RefreshDeviceToken_Refusals(t *testing.T) {
	ctx := context.Background()
	pairedAt := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
	device, tokens, err := NewPairedDeviceDomain("dev-1", "Phone", "ios", pairedAt)
	require.NoError(t, err)
	record := device.ToEntity()
	hash := RawSecretVo{Value: tokens.Refresh}.SHA256Hex()

	tests := []struct {
		name    string
		token   string
		now     time.Time
		setup   func(repository *MockPairedDeviceRepository)
		wantErr error
	}{
		{name: "no token", token: "", now: pairedAt, setup: func(*MockPairedDeviceRepository) {}, wantErr: ErrDeviceTokenInvalid},
		{name: "unknown token", token: tokens.Refresh, now: pairedAt, wantErr: ErrDeviceTokenInvalid,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByRefreshTokenHash", ctx, hash).Return(nil, ErrDeviceNotFound)
			}},
		{name: "expired token", token: tokens.Refresh, now: pairedAt.Add(30 * 24 * time.Hour), wantErr: ErrDeviceTokenInvalid,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByRefreshTokenHash", ctx, hash).Return(&record, nil)
			}},
		{name: "the device cannot be looked up", token: tokens.Refresh, now: pairedAt, wantErr: errStore,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByRefreshTokenHash", ctx, hash).Return(nil, errStore)
			}},
		{name: "the new tokens cannot be stored", token: tokens.Refresh, now: pairedAt, wantErr: errStore,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByRefreshTokenHash", ctx, hash).Return(&record, nil)
				repository.On("RotateTokens", ctx, mock.Anything).Return(false, errStore)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockPairedDeviceRepository)
			tt.setup(repository)
			useCase := NewRemoteUseCase(repository, nil, func() time.Time { return tt.now })

			session, err := useCase.RefreshDeviceToken(ctx, tt.token)

			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, IssuedSessionDto{}, session)
			repository.AssertExpectations(t)
		})
	}
}

func TestRemoteUseCase_RevokePairedDevice_Refusals(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name     string
		deviceID string
		setup    func(repository *MockPairedDeviceRepository)
		wantErr  error
	}{
		{name: "no device named", deviceID: " ", setup: func(*MockPairedDeviceRepository) {}, wantErr: ErrDeviceNotFound},
		{name: "unknown device", deviceID: "dev-1", wantErr: ErrDeviceNotFound,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByID", ctx, "dev-1").Return(nil, ErrDeviceNotFound)
			}},
		{name: "the store fails", deviceID: " dev-1 ", wantErr: errStore,
			setup: func(repository *MockPairedDeviceRepository) {
				repository.On("FindByID", ctx, "dev-1").Return(&PairedDevice{DeviceID: "dev-1"}, nil)
				repository.On("Revoke", ctx, "dev-1", mock.Anything).Return(false, errStore)
			}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockPairedDeviceRepository)
			tt.setup(repository)

			_, err := NewRemoteUseCase(repository, nil, nil).RevokePairedDevice(ctx, tt.deviceID)

			assert.ErrorIs(t, err, tt.wantErr)
			repository.AssertExpectations(t)
		})
	}
}

func TestRemoteUseCase_EnableAndDisableRemote_ReportAFailingController(t *testing.T) {
	ctx := context.Background()
	reader := new(MockRemoteEndpointReader)
	reader.On("EndpointStatus").Return(RemoteEndpointVo{Enabled: true})
	controller := new(MockRemoteRuntimeController)
	controller.On("Enable", ctx).Return(nil, errStore).Once()
	controller.On("Disable", ctx).Return(errStore).Once()
	useCase := NewRemoteUseCase(new(MockPairedDeviceRepository), reader, nil)
	useCase.SetRuntimeController(controller)

	_, err := useCase.EnableRemote(ctx)
	assert.ErrorIs(t, err, errStore)
	assert.True(t, useCase.GetRemoteStatus(ctx, nil).Endpoint.Enabled, "a failed start leaves the endpoint as it was")

	_, err = useCase.DisableRemote(ctx)
	assert.ErrorIs(t, err, errStore)
	assert.False(t, useCase.GetRemoteStatus(ctx, nil).Endpoint.Enabled, "the endpoint is let go before the listener stops")
}
