package sqlite

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/CodeMachine0121/cajex/internal/remote"
)

// PairedDeviceRepository stores paired remote devices in the SQLite record store.
type PairedDeviceRepository struct {
	db *gorm.DB
}

// NewPairedDeviceRepository creates the repository and syncs the PairedDevice table via GORM AutoMigrate.
func NewPairedDeviceRepository(db *gorm.DB) (*PairedDeviceRepository, error) {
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

// List returns paired devices ordered by pairing time (newest first), optionally excluding revoked devices.
func (r *PairedDeviceRepository) List(ctx context.Context, includeRevoked bool) ([]remote.PairedDevice, error) {
	query := r.db.WithContext(ctx).Order("paired_at_unix_milli desc")
	if !includeRevoked {
		query = query.Where("revoked = ?", false)
	}
	var records []remote.PairedDevice
	if err := query.Find(&records).Error; err != nil {
		return nil, err
	}
	return records, nil
}

// Update saves changes to an existing paired device record.
func (r *PairedDeviceRepository) Update(ctx context.Context, record remote.PairedDevice) error {
	return r.db.WithContext(ctx).Save(&record).Error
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
	var record remote.PairedDevice
	err := r.db.WithContext(ctx).Where(condition, value).First(&record).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, remote.ErrDeviceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &record, nil
}
