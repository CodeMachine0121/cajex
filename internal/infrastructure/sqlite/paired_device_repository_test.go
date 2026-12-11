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
