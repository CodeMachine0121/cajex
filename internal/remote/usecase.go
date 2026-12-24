package remote

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	maxPendingPairingCodes = 5
	lastSeenUpdateInterval = 1 * time.Minute
)

// RemoteUseCase orchestrates one-time device pairing, device token verification/rotation, revocation, and remote status.
type RemoteUseCase struct {
	devices        IPairedDeviceRepository
	endpointReader IRemoteEndpointReader
	runtime        IRemoteRuntimeController
	now            func() time.Time

	runtimeMu    sync.Mutex
	mu           sync.Mutex
	pendingCodes []*PairingCodeDomain
}

// NewRemoteUseCase constructs the remote pairing and session use case.
func NewRemoteUseCase(devices IPairedDeviceRepository, endpointReader IRemoteEndpointReader, now func() time.Time) *RemoteUseCase {
	if now == nil {
		now = time.Now
	}
	return &RemoteUseCase{
		devices:        devices,
		endpointReader: endpointReader,
		now:            now,
	}
}

// SetRuntimeController attaches the runtime controller that starts and stops the remote listener on demand.
func (u *RemoteUseCase) SetRuntimeController(controller IRemoteRuntimeController) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.runtime = controller
}

// SetEndpointReader attaches a live Tailscale endpoint reader once the remote listener starts.
func (u *RemoteUseCase) SetEndpointReader(reader IRemoteEndpointReader) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.endpointReader = reader
}

// EnableRemote dynamically starts the embedded Tailscale remote listener, attaches its live endpoint reader, and returns status.
func (u *RemoteUseCase) EnableRemote(ctx context.Context) (RemoteStatusDto, error) {
	u.runtimeMu.Lock()
	defer u.runtimeMu.Unlock()

	u.mu.Lock()
	controller := u.runtime
	u.mu.Unlock()
	if controller == nil {
		return RemoteStatusDto{}, ErrRemoteRuntimeUnavailable
	}

	reader, err := controller.Enable(ctx)
	if err != nil {
		return RemoteStatusDto{}, err
	}
	u.SetEndpointReader(reader)
	return u.GetRemoteStatus(ctx, nil), nil
}

// DisableRemote dynamically stops the embedded Tailscale remote listener without affecting local UDS or running agents.
func (u *RemoteUseCase) DisableRemote(ctx context.Context) (RemoteStatusDto, error) {
	u.runtimeMu.Lock()
	defer u.runtimeMu.Unlock()

	u.mu.Lock()
	controller := u.runtime
	u.mu.Unlock()
	if controller == nil {
		return RemoteStatusDto{}, ErrRemoteRuntimeUnavailable
	}

	u.SetEndpointReader(nil)
	if err := controller.Disable(ctx); err != nil {
		return RemoteStatusDto{}, err
	}
	return u.GetRemoteStatus(ctx, nil), nil
}

// CreatePairingCode generates a short-lived, single-use pairing code and QR pairing URI for a new mobile client.
func (u *RemoteUseCase) CreatePairingCode(_ context.Context, ttlSeconds uint32) (PairingCodeDto, error) {
	now := u.now()
	code, err := NewPairingCodeDomain(ttlSeconds, now)
	if err != nil {
		return PairingCodeDto{}, err
	}

	u.mu.Lock()
	active := make([]*PairingCodeDomain, 0, len(u.pendingCodes)+1)
	for _, existing := range u.pendingCodes {
		if !existing.consumed && now.Before(existing.expiresAt) {
			active = append(active, existing)
		}
	}
	active = append(active, &code)
	if len(active) > maxPendingPairingCodes {
		active = active[len(active)-maxPendingPairingCodes:]
	}
	u.pendingCodes = active
	reader := u.endpointReader
	u.mu.Unlock()

	endpoint := ""
	if reader != nil {
		endpoint = reader.EndpointStatus().Endpoint
	}
	return code.ToDto(endpoint), nil
}

// PairDevice consumes a valid one-time pairing code and persists a newly paired device with freshly minted tokens.
func (u *RemoteUseCase) PairDevice(ctx context.Context, input PairDeviceInputDto) (IssuedSessionDto, error) {
	now := u.now()
	trimmedName := strings.TrimSpace(input.DeviceName)
	if trimmedName == "" {
		return IssuedSessionDto{}, ErrDeviceNameRequired
	}

	u.mu.Lock()
	matched := false
	remaining := make([]*PairingCodeDomain, 0, len(u.pendingCodes))
	for _, pending := range u.pendingCodes {
		if pending.consumed || !now.Before(pending.expiresAt) {
			continue
		}
		if !matched && pending.Redeem(input.Code, now) == nil {
			matched = true
			continue
		}
		if !pending.consumed {
			remaining = append(remaining, pending)
		}
	}
	u.pendingCodes = remaining
	u.mu.Unlock()

	if !matched {
		return IssuedSessionDto{}, ErrPairingCodeInvalid
	}

	deviceDomain, accessToken, refreshToken, err := NewPairedDeviceDomain(uuid.NewString(), trimmedName, input.DevicePlatform, now)
	if err != nil {
		return IssuedSessionDto{}, err
	}
	if err := u.devices.Create(ctx, deviceDomain.ToEntity()); err != nil {
		return IssuedSessionDto{}, err
	}
	return deviceDomain.ToIssuedSessionDto(accessToken, refreshToken), nil
}

// AuthenticateAccessToken verifies a bearer Device Token against persisted non-revoked devices.
func (u *RemoteUseCase) AuthenticateAccessToken(ctx context.Context, rawToken string) (PairedDeviceDto, error) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return PairedDeviceDto{}, ErrDeviceTokenInvalid
	}
	hash := RawSecretVo{Value: trimmed}.SHA256Hex()
	record, err := u.devices.FindByAccessTokenHash(ctx, hash)
	if errors.Is(err, ErrDeviceNotFound) {
		return PairedDeviceDto{}, ErrDeviceTokenInvalid
	}
	if err != nil {
		return PairedDeviceDto{}, err
	}

	now := u.now()
	previousLastSeen := time.UnixMilli(record.LastSeenAtUnixMilli)
	deviceDomain := record.ToDomain()
	if err := deviceDomain.VerifyAccessToken(trimmed, now); err != nil {
		return PairedDeviceDto{}, err
	}
	if now.Sub(previousLastSeen) >= lastSeenUpdateInterval {
		if err := u.devices.TouchLastSeen(ctx, record.DeviceID, now.UnixMilli()); err != nil {
			slog.Debug("update paired device last seen", "device_id", record.DeviceID, "error", err)
		}
	}
	return deviceDomain.ToDto(), nil
}

// RefreshDeviceToken validates an active refresh token and atomically rotates both access and refresh tokens via compare-and-swap.
func (u *RemoteUseCase) RefreshDeviceToken(ctx context.Context, rawRefreshToken string) (IssuedSessionDto, error) {
	trimmed := strings.TrimSpace(rawRefreshToken)
	if trimmed == "" {
		return IssuedSessionDto{}, ErrDeviceTokenInvalid
	}
	hash := RawSecretVo{Value: trimmed}.SHA256Hex()
	record, err := u.devices.FindByRefreshTokenHash(ctx, hash)
	if errors.Is(err, ErrDeviceNotFound) {
		return IssuedSessionDto{}, ErrDeviceTokenInvalid
	}
	if err != nil {
		return IssuedSessionDto{}, err
	}

	now := u.now()
	deviceDomain := record.ToDomain()
	if err := deviceDomain.VerifyRefreshToken(trimmed, now); err != nil {
		return IssuedSessionDto{}, err
	}
	accessToken, refreshToken, err := deviceDomain.RotateTokens(now)
	if err != nil {
		return IssuedSessionDto{}, err
	}
	rotated, err := u.devices.RotateTokens(ctx, deviceDomain.ToTokenRotationDto(hash))
	if err != nil {
		return IssuedSessionDto{}, err
	}
	if !rotated {
		return IssuedSessionDto{}, ErrDeviceTokenInvalid
	}
	return deviceDomain.ToIssuedSessionDto(accessToken, refreshToken), nil
}

// GetRemoteStatus returns the current Tailscale listener status and optional calling remote device.
func (u *RemoteUseCase) GetRemoteStatus(_ context.Context, currentDevice *PairedDeviceDto) RemoteStatusDto {
	u.mu.Lock()
	reader := u.endpointReader
	u.mu.Unlock()

	endpoint := RemoteEndpointVo{}
	if reader != nil {
		endpoint = reader.EndpointStatus()
		endpoint.TailscaleIPs = slices.Clone(endpoint.TailscaleIPs)
	}
	return RemoteStatusDto{
		Endpoint:      endpoint,
		CurrentDevice: currentDevice,
	}
}

// ListPairedDevices lists every paired device, the revoked ones too.
func (u *RemoteUseCase) ListPairedDevices(ctx context.Context) ([]PairedDeviceDto, error) {
	records, err := u.devices.List(ctx)
	if err != nil {
		return nil, err
	}
	dtos := make([]PairedDeviceDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, record.ToDto())
	}
	return dtos, nil
}

// ListActivePairedDevices lists the paired devices that are not revoked.
func (u *RemoteUseCase) ListActivePairedDevices(ctx context.Context) ([]PairedDeviceDto, error) {
	records, err := u.devices.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	dtos := make([]PairedDeviceDto, 0, len(records))
	for _, record := range records {
		dtos = append(dtos, record.ToDto())
	}
	return dtos, nil
}

// RevokePairedDevice revokes a single device and wipes its token hashes so subsequent requests fail immediately.
func (u *RemoteUseCase) RevokePairedDevice(ctx context.Context, deviceID string) (PairedDeviceDto, error) {
	trimmedID := strings.TrimSpace(deviceID)
	if trimmedID == "" {
		return PairedDeviceDto{}, ErrDeviceNotFound
	}
	record, err := u.devices.FindByID(ctx, trimmedID)
	if err != nil {
		return PairedDeviceDto{}, err
	}
	now := u.now()
	deviceDomain := record.ToDomain()
	deviceDomain.Revoke(now)
	if _, err := u.devices.Revoke(ctx, trimmedID, now.UnixMilli()); err != nil {
		return PairedDeviceDto{}, err
	}
	return deviceDomain.ToDto(), nil
}

// RevokeAllPairedDevices revokes every active paired device immediately.
func (u *RemoteUseCase) RevokeAllPairedDevices(ctx context.Context) (uint32, error) {
	count, err := u.devices.RevokeAll(ctx, u.now().UnixMilli())
	if err != nil {
		return 0, err
	}
	if count < 0 {
		return 0, nil
	}
	return uint32(count), nil
}
