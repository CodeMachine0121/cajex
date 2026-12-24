package remote

import (
	"cmp"
	"crypto/rand"
	"crypto/subtle"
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
	defaultListenAddress     = ":41643"
	defaultTLSListenAddress  = ":443"

	defaultPairingCodeTTLSeconds = 300
	minPairingCodeTTLSeconds     = 30
	maxPairingCodeTTLSeconds     = 900
	pairingCodeDigits            = 6
	pairingCodeUpperBound        = 1_000_000
	maxPairingAttempts           = 5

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

// switchVo is one on/off setting as it was written, with the name it is refused by.
type switchVo struct {
	name string
	text string
}

// IsOn reads the setting, or refuses a text that is neither on nor off.
func (s switchVo) IsOn() (bool, error) {
	text := strings.ToLower(strings.TrimSpace(s.text))
	switch text {
	case "on", "true", "1":
		return true, nil
	case "off", "false", "0":
		return false, nil
	}
	return false, fmt.Errorf("invalid %s %q (use on or off)", s.name, text)
}

// RemoteSettingsDomain holds validated start-up settings for the embedded Tailscale remote listener.
type RemoteSettingsDomain struct {
	enabled        bool
	hostname       string
	stateDirectory string
	authKey        string
	listenAddress  string
	tlsEnabled     bool
}

// NewRemoteSettingsDomain resolves and validates CLI flags and environment variables for the Tailscale receiver.
// Remote listening is disabled by default unless explicitly enabled with "on".
func NewRemoteSettingsDomain(sources RemoteSettingsSourcesDto) (RemoteSettingsDomain, error) {
	enabled, err := switchVo{name: "tailscale switch", text: cmp.Or(sources.ChosenEnabled, sources.EnvironmentEnabled, "off")}.IsOn()
	if err != nil {
		return RemoteSettingsDomain{}, err
	}
	tlsEnabled, err := switchVo{name: "tailscale tls switch", text: cmp.Or(sources.ChosenTLS, sources.EnvironmentTLS, "off")}.IsOn()
	if err != nil {
		return RemoteSettingsDomain{}, err
	}

	hostname := strings.TrimSpace(cmp.Or(sources.ChosenHostname, sources.EnvironmentHostname, defaultTailscaleHostname))
	if hostname == "" || strings.ContainsAny(hostname, " \t\r\n/\\:") {
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale hostname %q", hostname)
	}

	fallbackAddress := defaultListenAddress
	if tlsEnabled {
		fallbackAddress = defaultTLSListenAddress
	}
	listenAddress := strings.TrimSpace(cmp.Or(sources.ChosenListenAddress, sources.EnvironmentListenAddress, fallbackAddress))
	if _, _, err := net.SplitHostPort(listenAddress); err != nil {
		return RemoteSettingsDomain{}, fmt.Errorf("invalid tailscale listen address %q: %w", listenAddress, err)
	}

	return RemoteSettingsDomain{
		enabled:        enabled,
		hostname:       hostname,
		stateDirectory: strings.TrimSpace(cmp.Or(sources.ChosenStateDirectory, sources.EnvironmentStateDirectory)),
		authKey:        strings.TrimSpace(cmp.Or(sources.ChosenAuthKey, sources.EnvironmentAuthKey)),
		listenAddress:  listenAddress,
		tlsEnabled:     tlsEnabled,
	}, nil
}

// Enabled reports whether the embedded Tailscale remote receiver is turned on.
func (s RemoteSettingsDomain) Enabled() bool { return s.enabled }

// Hostname is the Tailscale node hostname presented to the tailnet.
func (s RemoteSettingsDomain) Hostname() string { return s.hostname }

// StateDirectory is the optional user-chosen state directory; empty means use Cajex Home's default.
func (s RemoteSettingsDomain) StateDirectory() string { return s.stateDirectory }

// AuthKey is the optional Tailscale auth key (empty uses interactive login or existing persisted node state).
func (s RemoteSettingsDomain) AuthKey() string { return s.authKey }

// ListenAddress is the TCP listen address on the Tailscale interface (e.g. ":41643").
func (s RemoteSettingsDomain) ListenAddress() string { return s.listenAddress }

// TLSEnabled reports whether the listener uses Tailscale automatic TLS certificates.
func (s RemoteSettingsDomain) TLSEnabled() bool { return s.tlsEnabled }

// WithResolvedStateDirectory returns a copy with the resolved absolute state directory.
func (s RemoteSettingsDomain) WithResolvedStateDirectory(directory string) RemoteSettingsDomain {
	s.stateDirectory = directory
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

// PairedDeviceDomain is one paired device: its tokens, and the rules that renew, check and revoke them.
type PairedDeviceDomain struct {
	deviceID   string
	name       string
	platform   string
	access     tokenCredentialVo
	refresh    tokenCredentialVo
	pairedAt   time.Time
	lastSeenAt time.Time
	revoked    bool
	revokedAt  time.Time
}

// NewPairedDeviceDomain creates a newly paired device with normalized metadata and fresh rotated credentials.
func NewPairedDeviceDomain(deviceID, name, platform string, now time.Time) (PairedDeviceDomain, DeviceTokensVo, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return PairedDeviceDomain{}, DeviceTokensVo{}, ErrDeviceNameRequired
	}
	if len(trimmedName) > maxDeviceNameLength {
		// A character the limit falls into goes whole: half of one could not be sent to a client.
		trimmedName = strings.ToValidUTF8(trimmedName[:maxDeviceNameLength], "")
	}
	trimmedPlatform := strings.TrimSpace(platform)
	if trimmedPlatform == "" {
		trimmedPlatform = "ios"
	}
	if len(trimmedPlatform) > maxDevicePlatformLength {
		trimmedPlatform = strings.ToValidUTF8(trimmedPlatform[:maxDevicePlatformLength], "")
	}

	device := PairedDeviceDomain{
		deviceID:   deviceID,
		name:       trimmedName,
		platform:   trimmedPlatform,
		pairedAt:   now,
		lastSeenAt: now,
	}
	tokens, err := device.RotateTokens(now)
	if err != nil {
		return PairedDeviceDomain{}, DeviceTokensVo{}, err
	}
	return device, tokens, nil
}

// RotateTokens gives the device two new tokens, keeping only their digests; a revoked device gets none.
func (d *PairedDeviceDomain) RotateTokens(now time.Time) (DeviceTokensVo, error) {
	if d.revoked {
		return DeviceTokensVo{}, ErrDeviceTokenInvalid
	}
	tokens := NewDeviceTokensVo()
	d.access = tokenCredentialVo{hash: RawSecretVo{Value: tokens.Access}.SHA256Hex(), expiresAt: now.Add(defaultAccessTokenTTL)}
	d.refresh = tokenCredentialVo{hash: RawSecretVo{Value: tokens.Refresh}.SHA256Hex(), expiresAt: now.Add(defaultRefreshTokenTTL)}
	d.lastSeenAt = now
	return tokens, nil
}

// CheckAccessToken refuses a token that is not the device's access token, has expired, or whose device is revoked.
func (d PairedDeviceDomain) CheckAccessToken(rawToken string, now time.Time) error {
	if d.revoked || !d.access.Matches(rawToken, now) {
		return ErrDeviceTokenInvalid
	}
	return nil
}

// CheckRefreshToken refuses a token that is not the device's refresh token, has expired, or whose device is revoked.
func (d PairedDeviceDomain) CheckRefreshToken(rawToken string, now time.Time) error {
	if d.revoked || !d.refresh.Matches(rawToken, now) {
		return ErrDeviceTokenInvalid
	}
	return nil
}

// MarkSeen notes that the device called.
func (d *PairedDeviceDomain) MarkSeen(now time.Time) {
	d.lastSeenAt = now
}

// Revoke marks the device revoked and wipes its active token hashes so existing credentials fail immediately.
func (d *PairedDeviceDomain) Revoke(now time.Time) {
	if d.revoked {
		return
	}
	d.revoked = true
	d.revokedAt = now
	d.access.hash = ""
	d.refresh.hash = ""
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
		DeviceID:                       d.deviceID,
		Name:                           d.name,
		Platform:                       d.platform,
		AccessTokenHash:                d.access.hash,
		AccessTokenExpiresAtUnixMilli:  d.access.expiresAt.UnixMilli(),
		RefreshTokenHash:               d.refresh.hash,
		RefreshTokenExpiresAtUnixMilli: d.refresh.expiresAt.UnixMilli(),
		PairedAtUnixMilli:              d.pairedAt.UnixMilli(),
		LastSeenAtUnixMilli:            d.lastSeenAt.UnixMilli(),
		Revoked:                        d.revoked,
		RevokedAtUnixMilli:             revokedMilli,
	}
}

// ToDto converts the domain model to its external DTO shape.
func (d PairedDeviceDomain) ToDto() PairedDeviceDto {
	return d.ToEntity().ToDto()
}

// ToIssuedSessionDto packages the paired device and raw issued credentials for one-time delivery to the caller.
func (d PairedDeviceDomain) ToIssuedSessionDto(tokens DeviceTokensVo) IssuedSessionDto {
	return IssuedSessionDto{
		Device:                         d.ToDto(),
		AccessToken:                    tokens.Access,
		AccessTokenExpiresAtUnixMilli:  d.access.expiresAt.UnixMilli(),
		RefreshToken:                   tokens.Refresh,
		RefreshTokenExpiresAtUnixMilli: d.refresh.expiresAt.UnixMilli(),
	}
}

// ToTokenRotationDto builds the compare-and-swap rotation payload against the expected previous refresh token digest.
func (d PairedDeviceDomain) ToTokenRotationDto(expectedRefreshTokenHash string) TokenRotationDto {
	return TokenRotationDto{
		DeviceID:                       d.deviceID,
		ExpectedRefreshTokenHash:       expectedRefreshTokenHash,
		AccessTokenHash:                d.access.hash,
		AccessTokenExpiresAtUnixMilli:  d.access.expiresAt.UnixMilli(),
		RefreshTokenHash:               d.refresh.hash,
		RefreshTokenExpiresAtUnixMilli: d.refresh.expiresAt.UnixMilli(),
		LastSeenAtUnixMilli:            d.lastSeenAt.UnixMilli(),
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
