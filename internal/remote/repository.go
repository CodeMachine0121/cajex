package remote

import (
	"context"
	"net"
)

// IPairedDeviceRepository persists paired remote devices and looks up active token hashes.
type IPairedDeviceRepository interface {
	Create(ctx context.Context, record PairedDevice) error
	FindByID(ctx context.Context, deviceID string) (*PairedDevice, error)
	FindByAccessTokenHash(ctx context.Context, tokenHash string) (*PairedDevice, error)
	FindByRefreshTokenHash(ctx context.Context, tokenHash string) (*PairedDevice, error)
	// List returns every paired device, newest first.
	List(ctx context.Context) ([]PairedDevice, error)
	// ListActive returns the paired devices that are not revoked, newest first.
	ListActive(ctx context.Context) ([]PairedDevice, error)
	TouchLastSeen(ctx context.Context, deviceID string, lastSeenAtUnixMilli int64) error
	RotateTokens(ctx context.Context, rotation TokenRotationDto) (bool, error)
	Revoke(ctx context.Context, deviceID string, revokedAtUnixMilli int64) (bool, error)
	RevokeAll(ctx context.Context, revokedAtUnixMilli int64) (int64, error)
}

// IRemoteEndpointReader reports the live Tailscale node address and login status.
type IRemoteEndpointReader interface {
	EndpointStatus() RemoteEndpointVo
}

// IRemoteListener is a running remote Tailscale network listener that can report its live endpoint and shut down cleanly.
type IRemoteListener interface {
	NetListener() net.Listener
	EndpointStatus() RemoteEndpointVo
	Close() error
}

// IRemoteListenerProxy starts an embedded Tailscale node listener for the Daemon.
type IRemoteListenerProxy interface {
	Listen(ctx context.Context, settings RemoteSettingsDomain) (IRemoteListener, error)
}

// IRemoteRuntimeController dynamically starts and stops the embedded Tailscale remote listener while the Daemon runs.
type IRemoteRuntimeController interface {
	Enable(ctx context.Context) (IRemoteEndpointReader, error)
	Disable(ctx context.Context) error
}

// IDeviceTokenAuthenticator validates a remote bearer access token and returns the active paired device.
type IDeviceTokenAuthenticator interface {
	AuthenticateAccessToken(ctx context.Context, rawToken string) (PairedDeviceDto, error)
}
