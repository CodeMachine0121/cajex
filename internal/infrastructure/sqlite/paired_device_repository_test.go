package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

func TestPairedDeviceRepository_CRUDAndRevokeAll(t *testing.T) {
	store, err := Open("file::memory:")
	require.NoError(t, err)
	repo, err := NewPairedDeviceRepository(store)
	require.NoError(t, err)

	ctx := context.Background()
	first := remote.PairedDevice{
		DeviceID:                       "dev-1",
		Name:                           "iPhone A",
		Platform:                       "ios",
		AccessTokenHash:                "hash-access-1",
		AccessTokenExpiresAtUnixMilli:  2000,
		RefreshTokenHash:               "hash-refresh-1",
		RefreshTokenExpiresAtUnixMilli: 5000,
		PairedAtUnixMilli:              1000,
		LastSeenAtUnixMilli:            1000,
	}
	second := remote.PairedDevice{
		DeviceID:                       "dev-2",
		Name:                           "iPhone B",
		Platform:                       "ios",
		AccessTokenHash:                "hash-access-2",
		AccessTokenExpiresAtUnixMilli:  2000,
		RefreshTokenHash:               "hash-refresh-2",
		RefreshTokenExpiresAtUnixMilli: 5000,
		PairedAtUnixMilli:              1500,
		LastSeenAtUnixMilli:            1500,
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

	active, err := repo.ListActive(ctx)
	require.NoError(t, err)
	require.Len(t, active, 2)
	assert.Equal(t, "dev-2", active[0].DeviceID)

	revokedCount, err := repo.RevokeAll(ctx, 3000)
	require.NoError(t, err)
	assert.Equal(t, int64(2), revokedCount)

	activeAfter, err := repo.ListActive(ctx)
	require.NoError(t, err)
	assert.Empty(t, activeAfter)

	allAfter, err := repo.List(ctx)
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
		DeviceID:                       "dev-race",
		Name:                           "Race iPhone",
		Platform:                       "ios",
		AccessTokenHash:                "at-hash-1",
		AccessTokenExpiresAtUnixMilli:  5000,
		RefreshTokenHash:               "rt-hash-1",
		RefreshTokenExpiresAtUnixMilli: 9000,
		PairedAtUnixMilli:              1000,
		LastSeenAtUnixMilli:            1000,
	}
	require.NoError(t, repo.Create(ctx, device))

	// First rotation succeeds via CAS; second rotation with the stale expected refresh hash loses cleanly.
	firstWon, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                       "dev-race",
		ExpectedRefreshTokenHash:       "rt-hash-1",
		AccessTokenHash:                "at-hash-2",
		AccessTokenExpiresAtUnixMilli:  6000,
		RefreshTokenHash:               "rt-hash-2",
		RefreshTokenExpiresAtUnixMilli: 10000,
		LastSeenAtUnixMilli:            2000,
	})
	require.NoError(t, err)
	assert.True(t, firstWon)

	secondWon, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                       "dev-race",
		ExpectedRefreshTokenHash:       "rt-hash-1",
		AccessTokenHash:                "at-hash-3",
		AccessTokenExpiresAtUnixMilli:  7000,
		RefreshTokenHash:               "rt-hash-3",
		RefreshTokenExpiresAtUnixMilli: 11000,
		LastSeenAtUnixMilli:            2500,
	})
	require.NoError(t, err)
	assert.False(t, secondWon)

	// Revoke atomically clears hashes; subsequent TouchLastSeen and RotateTokens never resurrect the device.
	revoked, err := repo.Revoke(ctx, "dev-race", 3000)
	require.NoError(t, err)
	assert.True(t, revoked)

	require.NoError(t, repo.TouchLastSeen(ctx, "dev-race", 4000))
	postRevokeRotate, err := repo.RotateTokens(ctx, remote.TokenRotationDto{
		DeviceID:                       "dev-race",
		ExpectedRefreshTokenHash:       "rt-hash-2",
		AccessTokenHash:                "at-hash-resurrected",
		AccessTokenExpiresAtUnixMilli:  9999,
		RefreshTokenHash:               "rt-hash-resurrected",
		RefreshTokenExpiresAtUnixMilli: 9999,
		LastSeenAtUnixMilli:            4000,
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

// pairedDeviceOfV160 is a paired device as Cajex 1.6.0 stored it.
type pairedDeviceOfV160 struct {
	DeviceID                 string `gorm:"primaryKey"`
	Name                     string `gorm:"not null"`
	Platform                 string `gorm:"not null"`
	AccessTokenHash          string `gorm:"index"`
	AccessTokenExpiresMilli  int64  `gorm:"not null"`
	RefreshTokenHash         string `gorm:"index"`
	RefreshTokenExpiresMilli int64  `gorm:"not null"`
	PairedAtUnixMilli        int64  `gorm:"not null"`
	LastSeenAtUnixMilli      int64  `gorm:"not null"`
	Revoked                  bool   `gorm:"not null;default:false"`
	RevokedAtUnixMilli       int64  `gorm:"not null;default:0"`
}

// TableName is the table they were kept in.
func (pairedDeviceOfV160) TableName() string { return "paired_devices" }

func TestNewPairedDeviceRepository_KeepsTheTokensOfAnOlderStore(t *testing.T) {
	closeStore := func(t *testing.T, store *gorm.DB) {
		connection, err := store.DB()
		require.NoError(t, err)
		require.NoError(t, connection.Close())
	}
	written := pairedDeviceOfV160{
		DeviceID: "dev-1", Name: "Phone", Platform: "ios", AccessTokenHash: "at", AccessTokenExpiresMilli: 2000,
		RefreshTokenHash: "rt", RefreshTokenExpiresMilli: 5000, PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 1500,
	}
	kept := remote.PairedDevice{
		DeviceID: "dev-1", Name: "Phone", Platform: "ios", AccessTokenHash: "at", AccessTokenExpiresAtUnixMilli: 2000,
		RefreshTokenHash: "rt", RefreshTokenExpiresAtUnixMilli: 5000, PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 1500,
	}
	tests := []struct {
		name    string
		prepare func(t *testing.T, store *gorm.DB)
	}{
		{name: "both columns have the old name", prepare: func(*testing.T, *gorm.DB) {}},
		{name: "the start before ended between the two columns", prepare: func(t *testing.T, store *gorm.DB) {
			require.NoError(t, store.Migrator().RenameColumn(&pairedDeviceOfV160{}, "access_token_expires_milli", "access_token_expires_at_unix_milli"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "cajex.db")
			older, err := Open(path)
			require.NoError(t, err)
			require.NoError(t, older.AutoMigrate(&pairedDeviceOfV160{}))
			require.NoError(t, older.Create(&written).Error)
			tt.prepare(t, older)
			closeStore(t, older)

			for _, opening := range []string{"first", "second"} {
				store, err := Open(path)
				require.NoError(t, err, opening)
				repository, err := NewPairedDeviceRepository(store)
				require.NoError(t, err, opening)

				found, err := repository.FindByAccessTokenHash(ctx, "at")
				require.NoError(t, err, opening)
				assert.Equal(t, kept, *found, opening)
				assert.False(t, store.Migrator().HasColumn(&pairedDeviceOfV160{}, "access_token_expires_milli"), opening)
				assert.False(t, store.Migrator().HasColumn(&pairedDeviceOfV160{}, "refresh_token_expires_milli"), opening)
				closeStore(t, store)
			}

			store, err := Open(path)
			require.NoError(t, err)
			defer closeStore(t, store)
			repository, err := NewPairedDeviceRepository(store)
			require.NoError(t, err)
			rotated, err := repository.RotateTokens(ctx, remote.TokenRotationDto{
				DeviceID: "dev-1", ExpectedRefreshTokenHash: "rt", AccessTokenHash: "at-2", AccessTokenExpiresAtUnixMilli: 6000,
				RefreshTokenHash: "rt-2", RefreshTokenExpiresAtUnixMilli: 9000, LastSeenAtUnixMilli: 3000,
			})
			require.NoError(t, err)
			assert.True(t, rotated, "the device refreshes its tokens as before")
			require.NoError(t, repository.Create(ctx, remote.PairedDevice{DeviceID: "dev-2", Name: "Tablet", Platform: "ios"}), "another device can be paired")
		})
	}
}

func TestNewPairedDeviceRepository_AfterGoingBackToV160(t *testing.T) {
	ctx := context.Background()
	store, err := Open("file::memory:")
	require.NoError(t, err)
	fresh, err := Open("file::memory:")
	require.NoError(t, err)
	_, err = NewPairedDeviceRepository(fresh)
	require.NoError(t, err)
	// v1.6.0 starts on the renamed columns only while no device is paired, and puts its own beside them.
	require.NoError(t, store.AutoMigrate(&pairedDeviceOfV160{}))
	_, err = NewPairedDeviceRepository(store)
	require.NoError(t, err)
	require.NoError(t, store.AutoMigrate(&pairedDeviceOfV160{}))
	require.True(t, store.Migrator().HasColumn(&pairedDeviceOfV160{}, "access_token_expires_milli"))

	repository, err := NewPairedDeviceRepository(store)
	require.NoError(t, err)
	device := remote.PairedDevice{
		DeviceID: "dev-1", Name: "Phone", Platform: "ios", AccessTokenHash: "at", AccessTokenExpiresAtUnixMilli: 2000,
		RefreshTokenHash: "rt", RefreshTokenExpiresAtUnixMilli: 5000, PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 1500,
	}
	require.NoError(t, repository.Create(ctx, device), "a device can be paired")
	assert.Equal(t, tableShape(t, fresh, &remote.PairedDevice{}), tableShape(t, store, &remote.PairedDevice{}))

	repository, err = NewPairedDeviceRepository(store)
	require.NoError(t, err)
	found, err := repository.FindByAccessTokenHash(ctx, "at")
	require.NoError(t, err)
	assert.Equal(t, device, *found, "opening it once more changes nothing")
	assert.Equal(t, tableShape(t, fresh, &remote.PairedDevice{}), tableShape(t, store, &remote.PairedDevice{}))
}
