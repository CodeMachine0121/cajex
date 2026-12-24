package remote

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"time"
)

const (
	deviceTokenBytes   = 32
	accessTokenPrefix  = "cjx_at_"
	refreshTokenPrefix = "cjx_rt_"
)

// DeviceTokensVo is a paired device's two tokens in the clear, as handed over once.
type DeviceTokensVo struct {
	Access  string
	Refresh string
}

// NewDeviceTokensVo makes two new random tokens.
func NewDeviceTokensVo() DeviceTokensVo {
	random := make([]byte, 2*deviceTokenBytes)
	// crypto/rand.Read never fails: it fills the slice entirely or the program ends.
	_, _ = rand.Read(random)
	return DeviceTokensVo{
		Access:  accessTokenPrefix + base64.RawURLEncoding.EncodeToString(random[:deviceTokenBytes]),
		Refresh: refreshTokenPrefix + base64.RawURLEncoding.EncodeToString(random[deviceTokenBytes:]),
	}
}

// tokenCredentialVo is what is kept of one token: its digest (empty for none) and when it expires.
type tokenCredentialVo struct {
	hash      string
	expiresAt time.Time
}

// Matches tells whether the raw token is this one and has not expired.
func (c tokenCredentialVo) Matches(raw string, now time.Time) bool {
	candidateHash := RawSecretVo{Value: raw}.SHA256Hex()
	return c.hash != "" && now.Before(c.expiresAt) && subtle.ConstantTimeCompare([]byte(candidateHash), []byte(c.hash)) == 1
}
