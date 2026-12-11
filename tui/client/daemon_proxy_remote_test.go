package client

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/window"
)

type mockRemoteClient struct {
	mock.Mock
	remotev1connect.RemoteServiceClient
}

func (m *mockRemoteClient) GetRemoteStatus(_ context.Context, _ *connect.Request[remotev1.GetRemoteStatusRequest]) (*connect.Response[remotev1.GetRemoteStatusResponse], error) {
	args := m.Called()
	response, _ := args.Get(0).(*connect.Response[remotev1.GetRemoteStatusResponse])
	return response, args.Error(1)
}

func (m *mockRemoteClient) EnableRemote(_ context.Context, _ *connect.Request[remotev1.EnableRemoteRequest]) (*connect.Response[remotev1.EnableRemoteResponse], error) {
	args := m.Called()
	response, _ := args.Get(0).(*connect.Response[remotev1.EnableRemoteResponse])
	return response, args.Error(1)
}

func (m *mockRemoteClient) DisableRemote(_ context.Context, _ *connect.Request[remotev1.DisableRemoteRequest]) (*connect.Response[remotev1.DisableRemoteResponse], error) {
	args := m.Called()
	response, _ := args.Get(0).(*connect.Response[remotev1.DisableRemoteResponse])
	return response, args.Error(1)
}

func (m *mockRemoteClient) CreatePairingCode(_ context.Context, request *connect.Request[remotev1.CreatePairingCodeRequest]) (*connect.Response[remotev1.CreatePairingCodeResponse], error) {
	args := m.Called(request.Msg.GetTtlSeconds())
	response, _ := args.Get(0).(*connect.Response[remotev1.CreatePairingCodeResponse])
	return response, args.Error(1)
}

func (m *mockRemoteClient) ListPairedDevices(_ context.Context, request *connect.Request[remotev1.ListPairedDevicesRequest]) (*connect.Response[remotev1.ListPairedDevicesResponse], error) {
	args := m.Called(request.Msg.GetIncludeRevoked())
	response, _ := args.Get(0).(*connect.Response[remotev1.ListPairedDevicesResponse])
	return response, args.Error(1)
}

func (m *mockRemoteClient) RevokePairedDevice(_ context.Context, request *connect.Request[remotev1.RevokePairedDeviceRequest]) (*connect.Response[remotev1.RevokePairedDeviceResponse], error) {
	return nil, m.Called(request.Msg.GetDeviceId()).Error(0)
}

func (m *mockRemoteClient) RevokeAllPairedDevices(_ context.Context, _ *connect.Request[remotev1.RevokeAllPairedDevicesRequest]) (*connect.Response[remotev1.RevokeAllPairedDevicesResponse], error) {
	args := m.Called()
	response, _ := args.Get(0).(*connect.Response[remotev1.RevokeAllPairedDevicesResponse])
	return response, args.Error(1)
}

func TestRemoteProxy_StatusTogglePairingAndDevices(t *testing.T) {
	ctx := context.Background()

	t.Run("maps status, enable, disable, pairing code, list, and revoke responses", func(t *testing.T) {
		client := new(mockRemoteClient)
		statusProto := &remotev1.GetRemoteStatusResponse{
			Enabled:        true,
			Hostname:       "cajex",
			StateDirectory: "/home/dev/.cajex/tailscale",
			ListenAddress:  ":41643",
			TailscaleIps:   []string{"100.64.0.10"},
			MagicDnsName:   "cajex.tailnet.ts.net",
			Endpoint:       "http://cajex.tailnet.ts.net:41643",
			AuthUrl:        "https://login.tailscale.com/a/token",
		}
		client.On("GetRemoteStatus").Return(connect.NewResponse(statusProto), nil).Once()
		client.On("EnableRemote").Return(connect.NewResponse(&remotev1.EnableRemoteResponse{Status: statusProto}), nil).Once()
		client.On("DisableRemote").Return(connect.NewResponse(&remotev1.DisableRemoteResponse{
			Status: &remotev1.GetRemoteStatusResponse{Enabled: false},
		}), nil).Once()
		client.On("CreatePairingCode", uint32(300)).Return(connect.NewResponse(&remotev1.CreatePairingCodeResponse{
			Code:               "482-915",
			ExpiresAtUnixMilli: 1_900_000,
			PairingUri:         "cajex://pair?code=482-915&endpoint=http%3A%2F%2Fcajex.tailnet.ts.net%3A41643",
			Endpoint:           "http://cajex.tailnet.ts.net:41643",
		}), nil).Once()
		client.On("ListPairedDevices", false).Return(connect.NewResponse(&remotev1.ListPairedDevicesResponse{
			Devices: []*remotev1.PairedDevice{
				{DeviceId: "dev-1", Name: "James iPhone", Platform: "ios", PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 2000},
			},
		}), nil).Once()
		client.On("RevokePairedDevice", "dev-1").Return(nil).Once()
		client.On("RevokeAllPairedDevices").Return(connect.NewResponse(&remotev1.RevokeAllPairedDevicesResponse{RevokedCount: 2}), nil).Once()

		proxy := &DaemonProxy{remotes: client}

		gotStatus, err := proxy.GetRemoteStatus(ctx)
		require.NoError(t, err)
		assert.Equal(t, window.RemoteStatusDto{
			Enabled:        true,
			Hostname:       "cajex",
			StateDirectory: "/home/dev/.cajex/tailscale",
			ListenAddress:  ":41643",
			TailscaleIPs:   []string{"100.64.0.10"},
			MagicDNSName:   "cajex.tailnet.ts.net",
			Endpoint:       "http://cajex.tailnet.ts.net:41643",
			AuthURL:        "https://login.tailscale.com/a/token",
		}, gotStatus)

		enabled, err := proxy.EnableRemote(ctx)
		require.NoError(t, err)
		assert.True(t, enabled.Enabled)

		disabled, err := proxy.DisableRemote(ctx)
		require.NoError(t, err)
		assert.False(t, disabled.Enabled)

		code, err := proxy.CreatePairingCode(ctx, 300)
		require.NoError(t, err)
		assert.Equal(t, "482-915", code.Code)
		assert.Equal(t, int64(1_900_000), code.ExpiresAtUnixMilli)

		devices, err := proxy.ListPairedDevices(ctx)
		require.NoError(t, err)
		assert.Equal(t, []window.PairedDeviceDto{{
			DeviceID: "dev-1", Name: "James iPhone", Platform: "ios", PairedAtUnixMilli: 1000, LastSeenAtUnixMilli: 2000,
		}}, devices)

		require.NoError(t, proxy.RevokePairedDevice(ctx, "dev-1"))
		revokedCount, err := proxy.RevokeAllPairedDevices(ctx)
		require.NoError(t, err)
		assert.Equal(t, uint32(2), revokedCount)

		client.AssertExpectations(t)
	})

	t.Run("translates unavailable daemon and refusal errors consistently", func(t *testing.T) {
		client := new(mockRemoteClient)
		down := connect.NewError(connect.CodeUnavailable, errors.New("down"))
		refused := connect.NewError(connect.CodeFailedPrecondition, errors.New("remote runtime unavailable"))
		client.On("GetRemoteStatus").Return(nil, down).Once()
		client.On("EnableRemote").Return(nil, refused).Once()
		client.On("DisableRemote").Return(nil, down).Once()
		client.On("CreatePairingCode", uint32(0)).Return(nil, down).Once()
		client.On("ListPairedDevices", false).Return(nil, down).Once()
		client.On("RevokePairedDevice", "dev-1").Return(down).Once()
		client.On("RevokeAllPairedDevices").Return(nil, down).Once()

		proxy := &DaemonProxy{remotes: client}

		_, err := proxy.GetRemoteStatus(ctx)
		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
		_, err = proxy.EnableRemote(ctx)
		assert.EqualError(t, err, "remote runtime unavailable")
		_, err = proxy.DisableRemote(ctx)
		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
		_, err = proxy.CreatePairingCode(ctx, 0)
		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
		_, err = proxy.ListPairedDevices(ctx)
		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
		assert.ErrorIs(t, proxy.RevokePairedDevice(ctx, "dev-1"), rpcerror.ErrUnreachable)
		_, err = proxy.RevokeAllPairedDevices(ctx)
		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
	})
}
