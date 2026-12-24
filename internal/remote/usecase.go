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

const lastSeenUpdateInterval = 1 * time.Minute

// RemoteUseCase pairs remote devices, checks and renews their tokens, revokes them, and turns the remote listener on and
// off.
type RemoteUseCase struct {
	devices        IPairedDeviceRepository
	endpointReader IRemoteEndpointReader
	runtime        IRemoteRuntimeController
	now            func() time.Time

	// runtimeMutex lets one start or stop of the remote listener finish before the next begins.
	runtimeMutex sync.Mutex
	// mutex guards the runtime, the endpoint reader and the pending codes.
	mutex        sync.Mutex
	pendingCodes PendingPairingCodesDomain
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
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.runtime = controller
}

// SetEndpointReader attaches a live Tailscale endpoint reader once the remote listener starts.
func (u *RemoteUseCase) SetEndpointReader(reader IRemoteEndpointReader) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	u.endpointReader = reader
}

// runtimeController is what starts and stops the remote listener; a Daemon without one refuses.
func (u *RemoteUseCase) runtimeController() (IRemoteRuntimeController, error) {
	u.mutex.Lock()
	defer u.mutex.Unlock()
	if u.runtime == nil {
		return nil, ErrRemoteRuntimeUnavailable
	}
	return u.runtime, nil
}

// endpoint is what the remote listener reports of itself now; nothing while there is none.
func (u *RemoteUseCase) endpoint() RemoteEndpointVo {
	u.mutex.Lock()
	reader := u.endpointReader
	u.mutex.Unlock()
	if reader == nil {
		return RemoteEndpointVo{}
	}
	return reader.EndpointStatus()
}

// findByToken finds the device whose token has the digest find looks for; an empty or unknown token is not valid.
func (u *RemoteUseCase) findByToken(ctx context.Context, rawToken string, find func(ctx context.Context, tokenHash string) (*PairedDevice, error)) (*PairedDevice, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrDeviceTokenInvalid
	}
	record, err := find(ctx, RawSecretVo{Value: rawToken}.SHA256Hex())
	if errors.Is(err, ErrDeviceNotFound) {
		return nil, ErrDeviceTokenInvalid
	}
	return record, err
}

// EnableRemote starts the remote listener and answers its status.
func (u *RemoteUseCase) EnableRemote(ctx context.Context) (RemoteStatusDto, error) {
	u.runtimeMutex.Lock()
	defer u.runtimeMutex.Unlock()

	controller, err := u.runtimeController()
	if err != nil {
		return RemoteStatusDto{}, err
	}

	reader, err := controller.Enable(ctx)
	if err != nil {
		return RemoteStatusDto{}, err
	}
	u.SetEndpointReader(reader)
	return u.Status(nil), nil
}

// DisableRemote stops the remote listener and answers its status; local callers and running agents notice nothing.
func (u *RemoteUseCase) DisableRemote(ctx context.Context) (RemoteStatusDto, error) {
	u.runtimeMutex.Lock()
	defer u.runtimeMutex.Unlock()

	controller, err := u.runtimeController()
	if err != nil {
		return RemoteStatusDto{}, err
	}

	u.SetEndpointReader(nil)
	if err := controller.Disable(ctx); err != nil {
		return RemoteStatusDto{}, err
	}
	return u.Status(nil), nil
}

// CreatePairingCode generates a short-lived, single-use pairing code and QR pairing URI for a new mobile client.
func (u *RemoteUseCase) CreatePairingCode(_ context.Context, ttlSeconds uint32) (PairingCodeDto, error) {
	now := u.now()
	code, err := NewPairingCodeDomain(ttlSeconds, now)
	if err != nil {
		return PairingCodeDto{}, err
	}

	u.mutex.Lock()
	u.pendingCodes.Add(code, now)
	u.mutex.Unlock()
	return code.ToDto(u.endpoint().Endpoint), nil
}

// PairDevice consumes a valid one-time pairing code and persists a newly paired device with freshly minted tokens.
func (u *RemoteUseCase) PairDevice(ctx context.Context, input PairDeviceInputDto) (IssuedSessionDto, error) {
	now := u.now()
	trimmedName := strings.TrimSpace(input.DeviceName)
	if trimmedName == "" {
		return IssuedSessionDto{}, ErrDeviceNameRequired
	}

	u.mutex.Lock()
	err := u.pendingCodes.Redeem(input.Code, now)
	u.mutex.Unlock()
	if err != nil {
		return IssuedSessionDto{}, err
	}

	device, tokens, err := NewPairedDeviceDomain(uuid.NewString(), trimmedName, input.DevicePlatform, now)
	if err != nil {
		return IssuedSessionDto{}, err
	}
	if err := u.devices.Create(ctx, device.ToEntity()); err != nil {
		return IssuedSessionDto{}, err
	}
	return device.ToIssuedSessionDto(tokens), nil
}

// AuthenticateAccessToken verifies a bearer Device Token against persisted non-revoked devices.
func (u *RemoteUseCase) AuthenticateAccessToken(ctx context.Context, rawToken string) (PairedDeviceDto, error) {
	record, err := u.findByToken(ctx, rawToken, u.devices.FindByAccessTokenHash)
	if err != nil {
		return PairedDeviceDto{}, err
	}

	now := u.now()
	previousLastSeen := time.UnixMilli(record.LastSeenAtUnixMilli)
	device := record.ToDomain()
	if err := device.CheckAccessToken(rawToken, now); err != nil {
		return PairedDeviceDto{}, err
	}
	device.MarkSeen(now)
	if now.Sub(previousLastSeen) >= lastSeenUpdateInterval {
		if err := u.devices.TouchLastSeen(ctx, record.DeviceID, now.UnixMilli()); err != nil {
			slog.Debug("update paired device last seen", "device_id", record.DeviceID, "error", err)
		}
	}
	return device.ToDto(), nil
}

// RefreshDeviceToken gives the device of a valid refresh token two new tokens; of two calls with the same token only one
// succeeds.
func (u *RemoteUseCase) RefreshDeviceToken(ctx context.Context, rawRefreshToken string) (IssuedSessionDto, error) {
	record, err := u.findByToken(ctx, rawRefreshToken, u.devices.FindByRefreshTokenHash)
	if err != nil {
		return IssuedSessionDto{}, err
	}

	now := u.now()
	device := record.ToDomain()
	if err := device.CheckRefreshToken(rawRefreshToken, now); err != nil {
		return IssuedSessionDto{}, err
	}
	tokens, err := device.RotateTokens(now)
	if err != nil {
		return IssuedSessionDto{}, err
	}
	rotated, err := u.devices.RotateTokens(ctx, device.ToTokenRotationDto(record.RefreshTokenHash))
	if err != nil {
		return IssuedSessionDto{}, err
	}
	if !rotated {
		return IssuedSessionDto{}, ErrDeviceTokenInvalid
	}
	return device.ToIssuedSessionDto(tokens), nil
}

// Status is the state of the remote listener, with the remote device that asks, if one does.
func (u *RemoteUseCase) Status(currentDevice *PairedDeviceDto) RemoteStatusDto {
	endpoint := u.endpoint()
	endpoint.TailscaleIPs = slices.Clone(endpoint.TailscaleIPs)
	return RemoteStatusDto{Endpoint: endpoint, CurrentDevice: currentDevice}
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
	device := record.ToDomain()
	device.Revoke(now)
	if _, err := u.devices.Revoke(ctx, trimmedID, now.UnixMilli()); err != nil {
		return PairedDeviceDto{}, err
	}
	return device.ToDto(), nil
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
