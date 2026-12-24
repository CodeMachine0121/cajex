// Package remote manages Tailscale remote connectivity, one-time device pairing, and paired device credentials.
package remote

import (
	"strings"
	"time"
)

// PairedDevice is the persisted record of a mobile or remote client paired with this Cajex daemon.
// Only SHA-256 digests of the access and refresh tokens are stored; raw credentials are never persisted.
type PairedDevice struct {
	DeviceID                       string `gorm:"primaryKey"`
	Name                           string `gorm:"not null"`
	Platform                       string `gorm:"not null"`
	AccessTokenHash                string `gorm:"index"`
	AccessTokenExpiresAtUnixMilli  int64  `gorm:"not null"`
	RefreshTokenHash               string `gorm:"index"`
	RefreshTokenExpiresAtUnixMilli int64  `gorm:"not null"`
	PairedAtUnixMilli              int64  `gorm:"not null"`
	LastSeenAtUnixMilli            int64  `gorm:"not null"`
	Revoked                        bool   `gorm:"not null;default:false"`
	RevokedAtUnixMilli             int64  `gorm:"not null;default:0"`
}

// ToDomain converts the persisted entity to its domain model.
func (d PairedDevice) ToDomain() PairedDeviceDomain {
	return PairedDeviceDomain{
		deviceID:   d.DeviceID,
		name:       d.Name,
		platform:   d.Platform,
		access:     tokenCredentialVo{hash: d.AccessTokenHash, expiresAt: time.UnixMilli(d.AccessTokenExpiresAtUnixMilli)},
		refresh:    tokenCredentialVo{hash: d.RefreshTokenHash, expiresAt: time.UnixMilli(d.RefreshTokenExpiresAtUnixMilli)},
		pairedAt:   time.UnixMilli(d.PairedAtUnixMilli),
		lastSeenAt: time.UnixMilli(d.LastSeenAtUnixMilli),
		revoked:    d.Revoked,
		revokedAt:  time.UnixMilli(d.RevokedAtUnixMilli),
	}
}

// ToDto converts the persisted entity to the external DTO shape, which every answer about a device is made from. Older
// records may end in half a character, which no answer can carry: it is left out.
func (d PairedDevice) ToDto() PairedDeviceDto {
	return PairedDeviceDto{
		DeviceID:            d.DeviceID,
		Name:                strings.ToValidUTF8(d.Name, ""),
		Platform:            strings.ToValidUTF8(d.Platform, ""),
		PairedAtUnixMilli:   d.PairedAtUnixMilli,
		LastSeenAtUnixMilli: d.LastSeenAtUnixMilli,
		Revoked:             d.Revoked,
		RevokedAtUnixMilli:  d.RevokedAtUnixMilli,
	}
}

// pairedDevices are the records of several paired devices.
type pairedDevices []PairedDevice

// ToDtos converts the records, in their order, to their external shape.
func (d pairedDevices) ToDtos() []PairedDeviceDto {
	dtos := make([]PairedDeviceDto, 0, len(d))
	for _, record := range d {
		dtos = append(dtos, record.ToDto())
	}
	return dtos
}
