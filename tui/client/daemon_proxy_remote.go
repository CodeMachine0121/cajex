package client

import (
	"context"
	"slices"

	"connectrpc.com/connect"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func toRemoteStatusDto(msg *remotev1.GetRemoteStatusResponse) window.RemoteStatusDto {
	if msg == nil {
		return window.RemoteStatusDto{}
	}
	return window.RemoteStatusDto{
		Enabled:        msg.GetEnabled(),
		Hostname:       msg.GetHostname(),
		StateDirectory: msg.GetStateDirectory(),
		ListenAddress:  msg.GetListenAddress(),
		TailscaleIPs:   slices.Clone(msg.GetTailscaleIps()),
		MagicDNSName:   msg.GetMagicDnsName(),
		Endpoint:       msg.GetEndpoint(),
		AuthURL:        msg.GetAuthUrl(),
	}
}

func toPairedDeviceDto(device *remotev1.PairedDevice) window.PairedDeviceDto {
	if device == nil {
		return window.PairedDeviceDto{}
	}
	return window.PairedDeviceDto{
		DeviceID:            device.GetDeviceId(),
		Name:                device.GetName(),
		Platform:            device.GetPlatform(),
		PairedAtUnixMilli:   device.GetPairedAtUnixMilli(),
		LastSeenAtUnixMilli: device.GetLastSeenAtUnixMilli(),
		Revoked:             device.GetRevoked(),
		RevokedAtUnixMilli:  device.GetRevokedAtUnixMilli(),
	}
}

func (p *DaemonProxy) GetRemoteStatus(ctx context.Context) (window.RemoteStatusDto, error) {
	response, err := p.remotes.GetRemoteStatus(ctx, connect.NewRequest(&remotev1.GetRemoteStatusRequest{}))
	if err != nil {
		return window.RemoteStatusDto{}, rpcerror.FromClient(err)
	}
	return toRemoteStatusDto(response.Msg), nil
}

func (p *DaemonProxy) EnableRemote(ctx context.Context) (window.RemoteStatusDto, error) {
	response, err := p.remotes.EnableRemote(ctx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
	if err != nil {
		return window.RemoteStatusDto{}, rpcerror.FromClient(err)
	}
	return toRemoteStatusDto(response.Msg.GetStatus()), nil
}

func (p *DaemonProxy) DisableRemote(ctx context.Context) (window.RemoteStatusDto, error) {
	response, err := p.remotes.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
	if err != nil {
		return window.RemoteStatusDto{}, rpcerror.FromClient(err)
	}
	return toRemoteStatusDto(response.Msg.GetStatus()), nil
}

func (p *DaemonProxy) CreatePairingCode(ctx context.Context, ttlSeconds uint32) (window.PairingCodeDto, error) {
	response, err := p.remotes.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{
		TtlSeconds: ttlSeconds,
	}))
	if err != nil {
		return window.PairingCodeDto{}, rpcerror.FromClient(err)
	}
	return window.PairingCodeDto{
		Code:               response.Msg.GetCode(),
		ExpiresAtUnixMilli: response.Msg.GetExpiresAtUnixMilli(),
		PairingURI:         response.Msg.GetPairingUri(),
		Endpoint:           response.Msg.GetEndpoint(),
	}, nil
}

func (p *DaemonProxy) ListPairedDevices(ctx context.Context) ([]window.PairedDeviceDto, error) {
	response, err := p.remotes.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{
		IncludeRevoked: false,
	}))
	if err != nil {
		return nil, rpcerror.FromClient(err)
	}
	devices := make([]window.PairedDeviceDto, 0, len(response.Msg.GetDevices()))
	for _, device := range response.Msg.GetDevices() {
		devices = append(devices, toPairedDeviceDto(device))
	}
	return devices, nil
}

func (p *DaemonProxy) RevokePairedDevice(ctx context.Context, deviceID string) error {
	_, err := p.remotes.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{
		DeviceId: deviceID,
	}))
	return rpcerror.FromClient(err)
}

func (p *DaemonProxy) RevokeAllPairedDevices(ctx context.Context) (uint32, error) {
	response, err := p.remotes.RevokeAllPairedDevices(ctx, connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
	if err != nil {
		return 0, rpcerror.FromClient(err)
	}
	return response.Msg.GetRevokedCount(), nil
}
