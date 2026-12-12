package sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

func TestPairedDeviceRepository_CRUDAndRevokeAll(t *testing.T) {
	store, err := Open("file::memory:")
	require.NoError(t, err)
	repo, err := NewPairedDeviceRepository(store)
	require.NoError(t, err)

	ctx := context.Background()
	first := remote.PairedDevice{
		DeviceID:                 "dev-1",
		Name:                     "iPhone A",
		Platform:                 "ios",
		AccessTokenHash:          "hash-access-1",
		AccessTokenExpiresMilli:  2000,
		RefreshTokenHash:         "hash-refresh-1",
		RefreshTokenExpiresMilli: 5000,
		PairedAtUnixMilli:        1000,
		LastSeenAtUnixMilli:      1000,
	}
	second := remote.PairedDevice{
		DeviceID:                 "dev-2",
		Name:                     "iPhone B",
		Platform:                 "ios",
		AccessTokenHash:          "hash-access-2",
		AccessTokenExpiresMilli:  2000,
		RefreshTokenHash:         "hash-refresh-2",
		RefreshTokenExpiresMilli: 5000,
		PairedAtUnixMilli:        1500,
		LastSeenAtUnixMilli:      1500,
	}
	require.NoError(t, repo.Create(ctx, first))
	require.NoError(t, repo.Create(ctx, second))

	found, err := repo.FindByAccessTokenHash(ctx, "hash-access-1")
	require.NoError(t, err)
	assert.Equal(t, "dev-1", found.DeviceID)

	foundByRefresh, err := repo.FindByRefreshTokenHash(ctx, "hash-refresh-2")
	require.NoError(t, err)
	assert.Equal(t, "dev-2", foundByRefresh.DeviceID)

	_, err = repo.FindByAccessTokenHash(ctx, "")
	assert.ErrorIs(t, err, remote.ErrDeviceNotFound)

	active, err := repo.List(ctx, false)
	require.NoError(t, err)
	require.Len(t, active, 2)
	assert.Equal(t, "dev-2", active[0].DeviceID)

	revokedCount, err := repo.RevokeAll(ctx, 3000)
	require.NoError(t, err)
	assert.Equal(t, int64(2), revokedCount)

	activeAfter, err := repo.List(ctx, false)
	require.NoError(t, err)
	assert.Empty(t, activeAfter)

	allAfter, err := repo.List(ctx, true)
	require.NoError(t, err)
	require.Len(t, allAfter, 2)
	for _, record := range allAfter {
		assert.True(t, record.Revoked)
		assert.Empty(t, record.AccessTokenHash)
		assert.Empty(t, record.RefreshTokenHash)
	}
}

func TestPairedDeviceRepository_AtomicRotationAndRevocationInterleaving(t *testing.T) {
	store, err := Open("file::memory:")
	require.NoError(t, err)
	repo, err := NewPairedDeviceRepository(store)
	require.NoError(t, err)

	ctx := context.Background()
	device := remote.PairedDevice{
		DeviceID:                 "dev-race",
		Name:                     "Race iPhone",
		Platform:                 "ios",
		AccessTokenHash:          "at-hash-1",
		AccessTokenExpiresMilli:  5000,
		RefreshTokenHash:         "rt-hash-1",
		RefreshTokenExpiresMilli: 9000,
		PairedAtUnixMilli:        1000,
		LastSeenAtUnixMilli:      1000,
	}
	require.NoError(t, repo.Create(ctx, device))

	// First rotation succeeds via CAS; second rotation with the stale expected refresh hash loses cleanly.
	firstWon, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                 "dev-race",
		ExpectedRefreshTokenHash: "rt-hash-1",
		AccessTokenHash:          "at-hash-2",
		AccessTokenExpiresMilli:  6000,
		RefreshTokenHash:         "rt-hash-2",
		RefreshTokenExpiresMilli: 10000,
		LastSeenAtUnixMilli:      2000,
	})
	require.NoError(t, err)
	assert.True(t, firstWon)

	secondWon, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                 "dev-race",
		ExpectedRefreshTokenHash: "rt-hash-1",
		AccessTokenHash:          "at-hash-3",
		AccessTokenExpiresMilli:  7000,
		RefreshTokenHash:         "rt-hash-3",
		RefreshTokenExpiresMilli: 11000,
		LastSeenAtUnixMilli:      2500,
	})
	require.NoError(t, err)
	assert.False(t, secondWon)

	// Revoke atomically clears hashes; subsequent TouchLastSeen and RotateTokens never resurrect the device.
	revoked, err := repo.Revoke(ctx, "dev-race", 3000)
	require.NoError(t, err)
	assert.True(t, revoked)

	require.NoError(t, repo.TouchLastSeen(ctx, "dev-race", 4000))
	postRevokeRotate, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                 "dev-race",
		ExpectedRefreshTokenHash: "rt-hash-2",
		AccessTokenHash:          "at-hash-resurrected",
		AccessTokenExpiresMilli:  9999,
		RefreshTokenHash:         "rt-hash-resurrected",
		RefreshTokenExpiresMilli: 9999,
		LastSeenAtUnixMilli:      4000,
	})
	require.NoError(t, err)
	assert.False(t, postRevokeRotate)

	persisted, err := repo.FindByID(ctx, "dev-race")
	require.NoError(t, err)
	assert.True(t, persisted.Revoked)
	assert.Empty(t, persisted.AccessTokenHash)
	assert.Empty(t, persisted.RefreshTokenHash)
	assert.Equal(t, int64(2000), persisted.LastSeenAtUnixMilli)
}
