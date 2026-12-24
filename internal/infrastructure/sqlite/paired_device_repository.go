package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

// PairedDeviceRepository stores paired remote devices in the SQLite record store.
type PairedDeviceRepository struct {
	db *gorm.DB
}

// NewPairedDeviceRepository creates the repository and syncs the PairedDevice table via GORM AutoMigrate, after giving
// the columns of a store written by v1.6.0 or earlier their present names.
func NewPairedDeviceRepository(db *gorm.DB) (*PairedDeviceRepository, error) {
	if err := renameColumn[remote.PairedDevice](db, "access_token_expires_milli", "access_token_expires_at_unix_milli"); err != nil {
		return nil, err
	}
	if err := renameColumn[remote.PairedDevice](db, "refresh_token_expires_milli", "refresh_token_expires_at_unix_milli"); err != nil {
		return nil, err
	}
	if err := db.AutoMigrate(&remote.PairedDevice{}); err != nil {
		return nil, fmt.Errorf("migrate paired devices: %w", err)
	}
	return &PairedDeviceRepository{db: db}, nil
}

// Create stores a newly paired device record.
func (r *PairedDeviceRepository) Create(ctx context.Context, record remote.PairedDevice) error {
	return r.db.WithContext(ctx).Create(&record).Error
}

// FindByID finds a paired device by its identifier.
func (r *PairedDeviceRepository) FindByID(ctx context.Context, deviceID string) (*remote.PairedDevice, error) {
	return r.findOne(ctx, "device_id = ?", deviceID)
}

// FindByAccessTokenHash finds a paired device matching a non-empty access token digest.
func (r *PairedDeviceRepository) FindByAccessTokenHash(ctx context.Context, tokenHash string) (*remote.PairedDevice, error) {
	if tokenHash == "" {
		return nil, remote.ErrDeviceNotFound
	}
	return r.findOne(ctx, "access_token_hash = ?", tokenHash)
}

// FindByRefreshTokenHash finds a paired device matching a non-empty refresh token digest.
func (r *PairedDeviceRepository) FindByRefreshTokenHash(ctx context.Context, tokenHash string) (*remote.PairedDevice, error) {
	if tokenHash == "" {
		return nil, remote.ErrDeviceNotFound
	}
	return r.findOne(ctx, "refresh_token_hash = ?", tokenHash)
}

// List returns every paired device, newest first.
func (r *PairedDeviceRepository) List(ctx context.Context) ([]remote.PairedDevice, error) {
	var records []remote.PairedDevice
	if err := r.db.WithContext(ctx).Order("paired_at_unix_milli desc").Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// ListActive returns the paired devices that are not revoked, newest first.
func (r *PairedDeviceRepository) ListActive(ctx context.Context) ([]remote.PairedDevice, error) {
	var records []remote.PairedDevice
	if err := r.db.WithContext(ctx).Where("revoked = ?", false).Order("paired_at_unix_milli desc").Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// TouchLastSeen updates only last_seen_at_unix_milli for an active (non-revoked) device so concurrent revocations can never be undone.
func (r *PairedDeviceRepository) TouchLastSeen(ctx context.Context, deviceID string, lastSeenAtUnixMilli int64) error {
	return r.db.WithContext(ctx).
		Model(&remote.PairedDevice{}).
		Where("device_id = ? AND revoked = ?", deviceID, false).
		Update("last_seen_at_unix_milli", lastSeenAtUnixMilli).Error
}

// RotateTokens performs an atomic compare-and-swap of access and refresh token digests for an active device.
// Returns false if the device was revoked or its refresh token was already rotated concurrently.
func (r *PairedDeviceRepository) RotateTokens(ctx context.Context, rotation remote.TokenRotationDto) (bool, error) {
	if rotation.DeviceID == "" || rotation.ExpectedRefreshTokenHash == "" {
		return false, nil
	}
	result := r.db.WithContext(ctx).
		Model(&remote.PairedDevice{}).
		Where("device_id = ? AND revoked = ? AND refresh_token_hash = ?", rotation.DeviceID, false, rotation.ExpectedRefreshTokenHash).
		Updates(map[string]any{
			"access_token_hash":                   rotation.AccessTokenHash,
			"access_token_expires_at_unix_milli":  rotation.AccessTokenExpiresAtUnixMilli,
			"refresh_token_hash":                  rotation.RefreshTokenHash,
			"refresh_token_expires_at_unix_milli": rotation.RefreshTokenExpiresAtUnixMilli,
			"last_seen_at_unix_milli":             rotation.LastSeenAtUnixMilli,
		})
	return result.RowsAffected == 1, result.Error
}

// Revoke atomically marks a single paired device revoked and wipes its token hashes.
func (r *PairedDeviceRepository) Revoke(ctx context.Context, deviceID string, revokedAtUnixMilli int64) (bool, error) {
	result := r.db.WithContext(ctx).
		Model(&remote.PairedDevice{}).
		Where("device_id = ? AND revoked = ?", deviceID, false).
		Updates(map[string]any{
			"revoked":               true,
			"revoked_at_unix_milli": revokedAtUnixMilli,
			"access_token_hash":     "",
			"refresh_token_hash":    "",
		})
	return result.RowsAffected > 0, result.Error
}

// RevokeAll marks every active paired device as revoked and clears all stored token digests.
func (r *PairedDeviceRepository) RevokeAll(ctx context.Context, revokedAtUnixMilli int64) (int64, error) {
	result := r.db.WithContext(ctx).
		Model(&remote.PairedDevice{}).
		Where("revoked = ?", false).
		Updates(map[string]any{
			"revoked":               true,
			"revoked_at_unix_milli": revokedAtUnixMilli,
			"access_token_hash":     "",
			"refresh_token_hash":    "",
		})
	return result.RowsAffected, result.Error
}

func (r *PairedDeviceRepository) findOne(ctx context.Context, condition string, value string) (*remote.PairedDevice, error) {
	return find[remote.PairedDevice](r.db.WithContext(ctx).Where(condition, value), remote.ErrDeviceNotFound)
}
