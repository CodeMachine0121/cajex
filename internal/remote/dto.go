package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// RemoteSettingsSourcesDto carries raw CLI flag and environment variable inputs for Tailscale remote settings.
type RemoteSettingsSourcesDto struct {
	ChosenEnabled             string
	EnvironmentEnabled        string
	ChosenHostname            string
	EnvironmentHostname       string
	ChosenStateDirectory      string
	EnvironmentStateDirectory string
	ChosenAuthKey             string
	EnvironmentAuthKey        string
	ChosenListenAddress       string
	EnvironmentListenAddress  string
	ChosenTLS                 string
	EnvironmentTLS            string
}

// PairedDeviceDto is the external summary of one paired remote device.
type PairedDeviceDto struct {
	DeviceID            string
	Name                string
	Platform            string
	PairedAtUnixMilli   int64
	LastSeenAtUnixMilli int64
	Revoked             bool
	RevokedAtUnixMilli  int64
}

// PairingCodeDto is a freshly minted one-time pairing code and its QR pairing URI.
type PairingCodeDto struct {
	Code               string
	ExpiresAtUnixMilli int64
	PairingURI         string
	Endpoint           string
}

// PairDeviceInputDto carries the caller's inputs for redeeming a pairing code.
type PairDeviceInputDto struct {
	Code           string
	DeviceName     string
	DevicePlatform string
}

// IssuedSessionDto carries a paired device along with freshly issued access and refresh credentials.
type IssuedSessionDto struct {
	Device                         PairedDeviceDto
	AccessToken                    string
	AccessTokenExpiresAtUnixMilli  int64
	RefreshToken                   string
	RefreshTokenExpiresAtUnixMilli int64
}

// RemoteEndpointVo is the live state reported by the remote Tailscale listener.
type RemoteEndpointVo struct {
	Enabled        bool
	Hostname       string
	StateDirectory string
	ListenAddress  string
	TailscaleIPs   []string
	MagicDNSName   string
	Endpoint       string
	AuthURL        string
}

// RemoteStatusDto combines the remote listener status with the calling remote device when present.
type RemoteStatusDto struct {
	Endpoint      RemoteEndpointVo
	CurrentDevice *PairedDeviceDto
}

// RawSecretVo wraps a raw credential or pairing code so hashing and normalization live next to the value.
type RawSecretVo struct {
	Value string
}

// TokenRotationDto carries the compare-and-swap fields for atomically rotating a paired device's credentials.
type TokenRotationDto struct {
	DeviceID                       string
	ExpectedRefreshTokenHash       string
	AccessTokenHash                string
	AccessTokenExpiresAtUnixMilli  int64
	RefreshTokenHash               string
	RefreshTokenExpiresAtUnixMilli int64
	LastSeenAtUnixMilli            int64
}

// SHA256Hex returns the lowercase hexadecimal SHA-256 digest of the trimmed secret.
func (s RawSecretVo) SHA256Hex() string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(s.Value)))
	return hex.EncodeToString(sum[:])
}

// NormalizedPairingCode strips whitespace and hyphens and uppercases the pairing code for user-friendly comparison.
func (s RawSecretVo) NormalizedPairingCode() string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(s.Value), "-", "")
	cleaned = strings.ReplaceAll(cleaned, " ", "")
	return strings.ToUpper(cleaned)
}
