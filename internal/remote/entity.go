// Package remote manages Tailscale remote connectivity, one-time device pairing, and paired device credentials.
package remote

import "time"

// PairedDevice is the persisted record of a mobile or remote client paired with this Cajex daemon.
// Only SHA-256 digests of the access and refresh tokens are stored; raw credentials are never persisted.
type PairedDevice struct {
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

// ToDomain converts the persisted entity to its domain model.
func (d PairedDevice) ToDomain() PairedDeviceDomain {
	return PairedDeviceDomain{
		deviceID:              d.DeviceID,
		name:                  d.Name,
		platform:              d.Platform,
		accessTokenHash:       d.AccessTokenHash,
		accessTokenExpiresAt:  time.UnixMilli(d.AccessTokenExpiresMilli),
		refreshTokenHash:      d.RefreshTokenHash,
		refreshTokenExpiresAt: time.UnixMilli(d.RefreshTokenExpiresMilli),
		pairedAt:              time.UnixMilli(d.PairedAtUnixMilli),
		lastSeenAt:            time.UnixMilli(d.LastSeenAtUnixMilli),
		revoked:               d.Revoked,
		revokedAt:             time.UnixMilli(d.RevokedAtUnixMilli),
	}
}

// ToDto converts the persisted entity to the external DTO shape.
func (d PairedDevice) ToDto() PairedDeviceDto {
	return PairedDeviceDto{
		DeviceID:            d.DeviceID,
		Name:                d.Name,
		Platform:            d.Platform,
		PairedAtUnixMilli:   d.PairedAtUnixMilli,
		LastSeenAtUnixMilli: d.LastSeenAtUnixMilli,
		Revoked:             d.Revoked,
		RevokedAtUnixMilli:  d.RevokedAtUnixMilli,
	}
}
