package remote

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	defaultTailscaleHostname = "cajex"
	defaultListenAddr        = ":41643"
	defaultTLSListenAddr     = ":443"

	defaultPairingCodeTTLSeconds = 300
	minPairingCodeTTLSeconds     = 30
	maxPairingCodeTTLSeconds     = 900
	pairingCodeDigits            = 6
	pairingCodeUpperBound        = 1_000_000
	maxPairingAttempts           = 5

	deviceTokenBytes       = 32
	accessTokenPrefix      = "cjx_at_"
	refreshTokenPrefix     = "cjx_rt_"
	defaultAccessTokenTTL  = 1 * time.Hour
	defaultRefreshTokenTTL = 30 * 24 * time.Hour

	maxDeviceNameLength     = 120
	maxDevicePlatformLength = 60
)

var (
	// ErrPairingCodeInvalid refuses a missing, expired, already used, or mismatched pairing code.
	ErrPairingCodeInvalid = domainerror.New(domainerror.Unauthenticated, "pairing code is invalid or expired")
	// ErrDeviceTokenInvalid refuses a missing, expired, revoked, or unknown device credential.
	ErrDeviceTokenInvalid = domainerror.New(domainerror.Unauthenticated, "device token is invalid, expired, or revoked")
	// ErrDeviceNotFound marks an unknown paired device identifier.
	ErrDeviceNotFound = domainerror.New(domainerror.NotFound, "paired device not found")
	// ErrDeviceNameRequired marks an empty device name during pairing.
	ErrDeviceNameRequired = domainerror.New(domainerror.InvalidArgument, "device name is required")
	// ErrRemoteProcedureForbidden refuses procedures that may never be called over the remote Tailscale channel.
	ErrRemoteProcedureForbidden = domainerror.New(domainerror.PermissionDenied, "this action is not permitted over remote connection")
	// ErrLocalDeveloperRequired refuses remote callers attempting a local-only pairing administration action.
	ErrLocalDeveloperRequired = domainerror.New(domainerror.PermissionDenied, "this action requires the local Developer")
	// ErrRemoteRuntimeUnavailable marks a daemon without a configured runtime remote listener controller.
	ErrRemoteRuntimeUnavailable = domainerror.New(domainerror.FailedPrecondition, "remote listener runtime control is unavailable")
)

// RemoteSettingsDomain holds validated start-up settings for the embedded Tailscale remote listener.
type RemoteSettingsDomain struct {
	enabled       bool
	hostname      string
	stateDir      string
	authKey       string
	listenAddress string
	tlsEnabled    bool
}

// NewRemoteSettingsDomain resolves and validates CLI flags and environment variables for the Tailscale receiver.
// Remote listening is disabled by default unless explicitly enabled with "on".
func NewRemoteSettingsDomain(sources RemoteSettingsSourcesDto) (RemoteSettingsDomain, error) {
	enabledText := strings.ToLower(strings.TrimSpace(cmp.Or(sources.ChosenEnabled, sources.EnvEnabled, "off")))
	var enabled bool
	switch enabledText {
	case "on", "true", "1":
		enabled = true
	case "off", "false", "0":
		enabled = false
	default:
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale switch %q (use on or off)", enabledText)
	}

	tlsText := strings.ToLower(strings.TrimSpace(cmp.Or(sources.ChosenTLS, sources.EnvTLS, "off")))
	var tlsEnabled bool
	switch tlsText {
	case "on", "true", "1":
		tlsEnabled = true
	case "off", "false", "0":
		tlsEnabled = false
	default:
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale tls switch %q (use on or off)", tlsText)
	}

	hostname := strings.TrimSpace(cmp.Or(sources.ChosenHostname, sources.EnvHostname, defaultTailscaleHostname))
	if hostname == "" || strings.ContainsAny(hostname, " \t\r\n/\\:") {
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale hostname %q", hostname)
	}

	fallbackAddr := defaultListenAddr
	if tlsEnabled {
		fallbackAddr = defaultTLSListenAddr
	}
	listenAddress := strings.TrimSpace(cmp.Or(sources.ChosenListenAddr, sources.EnvListenAddr, fallbackAddr))
	if _, _, err := net.SplitHostPort(listenAddress); err != nil {
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale listen address %q: %w", listenAddress, err)
	}

	return RemoteSettingsDomain{
		enabled:       enabled,
		hostname:      hostname,
		stateDir:      strings.TrimSpace(cmp.Or(sources.ChosenStateDir, sources.EnvStateDir)),
		authKey:       strings.TrimSpace(cmp.Or(sources.ChosenAuthKey, sources.EnvAuthKey)),
		listenAddress: listenAddress,
		tlsEnabled:    tlsEnabled,
	}, nil
}

// Enabled reports whether the embedded Tailscale remote receiver is turned on.
func (s RemoteSettingsDomain) Enabled() bool { return s.enabled }

// Hostname is the Tailscale node hostname presented to the tailnet.
func (s RemoteSettingsDomain) Hostname() string { return s.hostname }

// StateDirectory is the optional user-chosen state directory; empty means use Cajex Home's default.
func (s RemoteSettingsDomain) StateDirectory() string { return s.stateDir }

// AuthKey is the optional Tailscale auth key (empty uses interactive login or existing persisted node state).
func (s RemoteSettingsDomain) AuthKey() string { return s.authKey }

// ListenAddress is the TCP listen address on the Tailscale interface (e.g. ":41643").
func (s RemoteSettingsDomain) ListenAddress() string { return s.listenAddress }

// TLSEnabled reports whether the listener uses Tailscale automatic TLS certificates.
func (s RemoteSettingsDomain) TLSEnabled() bool { return s.tlsEnabled }

// WithResolvedStateDirectory returns a copy with the resolved absolute state directory.
func (s RemoteSettingsDomain) WithResolvedStateDirectory(directory string) RemoteSettingsDomain {
	s.stateDir = directory
	return s
}

// FormatEndpoint builds the advertised HTTP/HTTPS base URL for a given Tailscale host (MagicDNS name or IP).
func (s RemoteSettingsDomain) FormatEndpoint(host string) string {
	trimmed := strings.TrimSuffix(strings.TrimSpace(host), ".")
	if trimmed == "" {
		return ""
	}
	_, port, err := net.SplitHostPort(s.listenAddress)
	if err != nil {
		return ""
	}
	scheme := "http"
	defaultPort := "80"
	if s.tlsEnabled {
		scheme = "https"
		defaultPort = "443"
	}
	if port == defaultPort {
		return fmt.Sprintf("%s://%s", scheme, trimmed)
	}
	return fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(trimmed, port))
}

// PairingCodeDomain represents a short-lived, single-use pairing code with bounded verification attempts.
type PairingCodeDomain struct {
	codeHash       string
	formattedCode  string
	expiresAt      time.Time
	consumed       bool
	failedAttempts int
}

// NewPairingCodeDomain mints a new cryptographically random one-time pairing code with clamped TTL.
func NewPairingCodeDomain(ttlSeconds uint32, now time.Time) (PairingCodeDomain, error) {
	effectiveTTL := int(ttlSeconds)
	if effectiveTTL == 0 {
		effectiveTTL = defaultPairingCodeTTLSeconds
	}
	if effectiveTTL < minPairingCodeTTLSeconds {
		effectiveTTL = minPairingCodeTTLSeconds
	}
	if effectiveTTL > maxPairingCodeTTLSeconds {
		effectiveTTL = maxPairingCodeTTLSeconds
	}

	number, err := rand.Int(rand.Reader, big.NewInt(pairingCodeUpperBound))
	if err != nil {
		return PairingCodeDomain{}, fmt.Errorf("generate pairing code: %w", err)
	}
	normalized := fmt.Sprintf("%0*d", pairingCodeDigits, number.Int64())
	formatted := normalized[:3] + "-" + normalized[3:]
	hash := RawSecretVo{Value: normalized}.SHA256Hex()
	return PairingCodeDomain{
		codeHash:      hash,
		formattedCode: formatted,
		expiresAt:     now.Add(time.Duration(effectiveTTL) * time.Second),
	}, nil
}

// HasEnded reports whether the code was used up or guessed at too often, or its time is over.
func (p PairingCodeDomain) HasEnded(now time.Time) bool {
	return p.consumed || !now.Before(p.expiresAt)
}

// Redeem validates candidate against this code at now. A match consumes the code atomically; too many failed attempts
// invalidate it immediately so brute-force guessing cannot succeed.
func (p *PairingCodeDomain) Redeem(candidate string, now time.Time) error {
	if p.HasEnded(now) || p.failedAttempts >= maxPairingAttempts {
		return ErrPairingCodeInvalid
	}
	normalized := RawSecretVo{Value: candidate}.NormalizedPairingCode()
	if normalized == "" {
		p.failedAttempts++
		return ErrPairingCodeInvalid
	}
	candidateHash := RawSecretVo{Value: normalized}.SHA256Hex()
	if subtle.ConstantTimeCompare([]byte(candidateHash), []byte(p.codeHash)) != 1 {
		p.failedAttempts++
		if p.failedAttempts >= maxPairingAttempts {
			p.consumed = true
		}
		return ErrPairingCodeInvalid
	}
	p.consumed = true
	return nil
}

// ToDto returns the external pairing code payload including the QR-scannable URI.
func (p PairingCodeDomain) ToDto(endpoint string) PairingCodeDto {
	query := url.Values{}
	query.Set("code", p.formattedCode)
	if endpoint != "" {
		query.Set("endpoint", endpoint)
	}
	pairingURI := "cajex://pair?" + query.Encode()
	return PairingCodeDto{
		Code:               p.formattedCode,
		ExpiresAtUnixMilli: p.expiresAt.UnixMilli(),
		PairingURI:         pairingURI,
		Endpoint:           endpoint,
	}
}

// PairedDeviceDomain encapsulates the credential lifecycle and revocation rules of one paired remote device.
type PairedDeviceDomain struct {
	deviceID              string
	name                  string
	platform              string
	accessTokenHash       string
	accessTokenExpiresAt  time.Time
	refreshTokenHash      string
	refreshTokenExpiresAt time.Time
	pairedAt              time.Time
	lastSeenAt            time.Time
	revoked               bool
	revokedAt             time.Time
}

// NewPairedDeviceDomain creates a newly paired device with normalized metadata and fresh rotated credentials.
func NewPairedDeviceDomain(deviceID, name, platform string, now time.Time) (PairedDeviceDomain, string, string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return PairedDeviceDomain{}, "", "", ErrDeviceNameRequired
	}
	if len(trimmedName) > maxDeviceNameLength {
		trimmedName = trimmedName[:maxDeviceNameLength]
	}
	trimmedPlatform := strings.TrimSpace(platform)
	if trimmedPlatform == "" {
		trimmedPlatform = "ios"
	}
	if len(trimmedPlatform) > maxDevicePlatformLength {
		trimmedPlatform = trimmedPlatform[:maxDevicePlatformLength]
	}

	device := PairedDeviceDomain{
		deviceID:   deviceID,
		name:       trimmedName,
		platform:   trimmedPlatform,
		pairedAt:   now,
		lastSeenAt: now,
	}
	accessToken, refreshToken, err := device.RotateTokens(now)
	if err != nil {
		return PairedDeviceDomain{}, "", "", err
	}
	return device, accessToken, refreshToken, nil
}

// RotateTokens generates fresh cryptographically random access and refresh tokens, storing only their SHA-256 hashes.
func (d *PairedDeviceDomain) RotateTokens(now time.Time) (string, string, error) {
	if d.revoked {
		return "", "", ErrDeviceTokenInvalid
	}
	accessBytes := make([]byte, deviceTokenBytes)
	if _, err := rand.Read(accessBytes); err != nil {
		return "", "", fmt.Errorf("generate access token: %w", err)
	}
	refreshBytes := make([]byte, deviceTokenBytes)
	if _, err := rand.Read(refreshBytes); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	accessToken := accessTokenPrefix + base64.RawURLEncoding.EncodeToString(accessBytes)
	refreshToken := refreshTokenPrefix + base64.RawURLEncoding.EncodeToString(refreshBytes)

	d.accessTokenHash = RawSecretVo{Value: accessToken}.SHA256Hex()
	d.accessTokenExpiresAt = now.Add(defaultAccessTokenTTL)
	d.refreshTokenHash = RawSecretVo{Value: refreshToken}.SHA256Hex()
	d.refreshTokenExpiresAt = now.Add(defaultRefreshTokenTTL)
	d.lastSeenAt = now
	return accessToken, refreshToken, nil
}

// VerifyAccessToken checks that the device is active, not revoked, and its access token matches and is not expired.
func (d *PairedDeviceDomain) VerifyAccessToken(rawToken string, now time.Time) error {
	if d.revoked || d.accessTokenHash == "" || !now.Before(d.accessTokenExpiresAt) {
		return ErrDeviceTokenInvalid
	}
	candidateHash := RawSecretVo{Value: rawToken}.SHA256Hex()
	if subtle.ConstantTimeCompare([]byte(candidateHash), []byte(d.accessTokenHash)) != 1 {
		return ErrDeviceTokenInvalid
	}
	d.lastSeenAt = now
	return nil
}

// VerifyRefreshToken checks that the device is active, not revoked, and its refresh token matches and is not expired.
func (d PairedDeviceDomain) VerifyRefreshToken(rawToken string, now time.Time) error {
	if d.revoked || d.refreshTokenHash == "" || !now.Before(d.refreshTokenExpiresAt) {
		return ErrDeviceTokenInvalid
	}
	candidateHash := RawSecretVo{Value: rawToken}.SHA256Hex()
	if subtle.ConstantTimeCompare([]byte(candidateHash), []byte(d.refreshTokenHash)) != 1 {
		return ErrDeviceTokenInvalid
	}
	return nil
}

// Revoke marks the device revoked and wipes its active token hashes so existing credentials fail immediately.
func (d *PairedDeviceDomain) Revoke(now time.Time) {
	if d.revoked {
		return
	}
	d.revoked = true
	d.revokedAt = now
	d.accessTokenHash = ""
	d.refreshTokenHash = ""
}

// Revoked reports whether the device has been revoked.
func (d PairedDeviceDomain) Revoked() bool { return d.revoked }

// ToEntity converts the domain model to the persistence entity.
func (d PairedDeviceDomain) ToEntity() PairedDevice {
	revokedMilli := int64(0)
	if d.revoked && !d.revokedAt.IsZero() {
		revokedMilli = d.revokedAt.UnixMilli()
	}
	return PairedDevice{
		DeviceID:                 d.deviceID,
		Name:                     d.name,
		Platform:                 d.platform,
		AccessTokenHash:          d.accessTokenHash,
		AccessTokenExpiresMilli:  d.accessTokenExpiresAt.UnixMilli(),
		RefreshTokenHash:         d.refreshTokenHash,
		RefreshTokenExpiresMilli: d.refreshTokenExpiresAt.UnixMilli(),
		PairedAtUnixMilli:        d.pairedAt.UnixMilli(),
		LastSeenAtUnixMilli:      d.lastSeenAt.UnixMilli(),
		Revoked:                  d.revoked,
		RevokedAtUnixMilli:       revokedMilli,
	}
}

// ToDto converts the domain model to its external DTO shape.
func (d PairedDeviceDomain) ToDto() PairedDeviceDto {
	return d.ToEntity().ToDto()
}

// ToIssuedSessionDto packages the paired device and raw issued credentials for one-time delivery to the caller.
func (d PairedDeviceDomain) ToIssuedSessionDto(accessToken, refreshToken string) IssuedSessionDto {
	return IssuedSessionDto{
		Device:                     d.ToDto(),
		AccessToken:                accessToken,
		AccessTokenExpiresAtMilli:  d.accessTokenExpiresAt.UnixMilli(),
		RefreshToken:               refreshToken,
		RefreshTokenExpiresAtMilli: d.refreshTokenExpiresAt.UnixMilli(),
	}
}

// ToTokenRotationDto builds the compare-and-swap rotation payload against the expected previous refresh token digest.
func (d PairedDeviceDomain) ToTokenRotationDto(expectedRefreshTokenHash string) TokenRotationDto {
	return TokenRotationDto{
		DeviceID:                 d.deviceID,
		ExpectedRefreshTokenHash: expectedRefreshTokenHash,
		AccessTokenHash:          d.accessTokenHash,
		AccessTokenExpiresMilli:  d.accessTokenExpiresAt.UnixMilli(),
		RefreshTokenHash:         d.refreshTokenHash,
		RefreshTokenExpiresMilli: d.refreshTokenExpiresAt.UnixMilli(),
		LastSeenAtUnixMilli:      d.lastSeenAt.UnixMilli(),
	}
}

// RemoteAccessVerdict describes what the remote Tailscale guard allows for a given procedure path.
type RemoteAccessVerdict int

const (
	// RemoteAccessRequireDeviceToken requires a valid, non-revoked Device Token in Authorization: Bearer.
	RemoteAccessRequireDeviceToken RemoteAccessVerdict = iota
	// RemoteAccessPublic allows the procedure without a Device Token (e.g. Health Check, PairDevice, RefreshDeviceToken).
	RemoteAccessPublic
	// RemoteAccessForbidden always refuses the procedure over the remote Tailscale channel.
	RemoteAccessForbidden
)

// RemoteAccessPolicyDomain decides how each Connect-RPC procedure is gated on the remote Tailscale listener.
// It is strictly an allow-list: any procedure not listed as public or explicitly allowed fails closed.
type RemoteAccessPolicyDomain struct {
	publicProcedures           []string
	allowedProtectedProcedures []string
}

// NewRemoteAccessPolicyDomain constructs the allow-list remote access policy.
func NewRemoteAccessPolicyDomain(publicProcedures, allowedProtectedProcedures []string) RemoteAccessPolicyDomain {
	return RemoteAccessPolicyDomain{
		publicProcedures:           slices.Clone(publicProcedures),
		allowedProtectedProcedures: slices.Clone(allowedProtectedProcedures),
	}
}

// Decide evaluates a Connect-RPC request path ("/<service>/<method>") on the remote listener.
// Malformed or unlisted paths always fail closed (RemoteAccessForbidden).
func (p RemoteAccessPolicyDomain) Decide(procedure string) RemoteAccessVerdict {
	segments := strings.Split(procedure, "/")
	if len(segments) != 3 || segments[0] != "" || slices.Contains([]string{"", ".", ".."}, segments[1]) || slices.Contains([]string{"", ".", ".."}, segments[2]) {
		return RemoteAccessForbidden
	}
	if slices.Contains(p.publicProcedures, procedure) {
		return RemoteAccessPublic
	}
	if slices.Contains(p.allowedProtectedProcedures, procedure) {
		return RemoteAccessRequireDeviceToken
	}
	return RemoteAccessForbidden
}
