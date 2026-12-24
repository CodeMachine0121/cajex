package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

// mockRemoteService is the Daemon's side of the remote command.
type mockRemoteService struct {
	mock.Mock
	remotev1connect.UnimplementedRemoteServiceHandler
}

func (m *mockRemoteService) GetRemoteStatus(context.Context, *connect.Request[remotev1.GetRemoteStatusRequest]) (*connect.Response[remotev1.GetRemoteStatusResponse], error) {
	args := m.Called()
	return connect.NewResponse(args.Get(0).(*remotev1.GetRemoteStatusResponse)), args.Error(1)
}

func (m *mockRemoteService) EnableRemote(context.Context, *connect.Request[remotev1.EnableRemoteRequest]) (*connect.Response[remotev1.EnableRemoteResponse], error) {
	args := m.Called()
	return connect.NewResponse(args.Get(0).(*remotev1.EnableRemoteResponse)), args.Error(1)
}

func (m *mockRemoteService) DisableRemote(context.Context, *connect.Request[remotev1.DisableRemoteRequest]) (*connect.Response[remotev1.DisableRemoteResponse], error) {
	args := m.Called()
	return connect.NewResponse(args.Get(0).(*remotev1.DisableRemoteResponse)), args.Error(1)
}

func (m *mockRemoteService) CreatePairingCode(_ context.Context, request *connect.Request[remotev1.CreatePairingCodeRequest]) (*connect.Response[remotev1.CreatePairingCodeResponse], error) {
	args := m.Called(request.Msg.GetTtlSeconds())
	return connect.NewResponse(args.Get(0).(*remotev1.CreatePairingCodeResponse)), args.Error(1)
}

func (m *mockRemoteService) ListPairedDevices(_ context.Context, request *connect.Request[remotev1.ListPairedDevicesRequest]) (*connect.Response[remotev1.ListPairedDevicesResponse], error) {
	args := m.Called(request.Msg.GetIncludeRevoked())
	return connect.NewResponse(args.Get(0).(*remotev1.ListPairedDevicesResponse)), args.Error(1)
}

func (m *mockRemoteService) RevokePairedDevice(_ context.Context, request *connect.Request[remotev1.RevokePairedDeviceRequest]) (*connect.Response[remotev1.RevokePairedDeviceResponse], error) {
	args := m.Called(request.Msg.GetDeviceId())
	return connect.NewResponse(args.Get(0).(*remotev1.RevokePairedDeviceResponse)), args.Error(1)
}

func (m *mockRemoteService) RevokeAllPairedDevices(context.Context, *connect.Request[remotev1.RevokeAllPairedDevicesRequest]) (*connect.Response[remotev1.RevokeAllPairedDevicesResponse], error) {
	args := m.Called()
	return connect.NewResponse(args.Get(0).(*remotev1.RevokeAllPairedDevicesResponse)), args.Error(1)
}

func TestRunRemote_ShowsTheAnswer(t *testing.T) {
	const disabled = "tailscale remote receiver: disabled (enable with 'cajex remote enable', '--tailscale on', or TUI 'R')\n"
	moment := time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC)
	shownMoment := moment.Local().Format(time.RFC3339)
	devices := &remotev1.ListPairedDevicesResponse{Devices: []*remotev1.PairedDevice{
		{DeviceId: "d1", Name: "phone", Platform: "ios", PairedAtUnixMilli: moment.UnixMilli()},
		{DeviceId: "d2", Name: "old", Platform: "ios", PairedAtUnixMilli: moment.UnixMilli(), Revoked: true},
	}}
	tests := []struct {
		name         string
		args         string
		method       string
		with         []any
		answer       any
		err          error
		expected     string
		expectedFail string
	}{
		{name: "status while off", args: "status", method: "GetRemoteStatus", answer: &remotev1.GetRemoteStatusResponse{}, expected: disabled},
		{name: "status while on", args: "status", method: "GetRemoteStatus", answer: &remotev1.GetRemoteStatusResponse{
			Enabled: true, Hostname: "cajex", ListenAddress: ":443", StateDirectory: "/s", MagicDnsName: "c.ts.net",
			TailscaleIps: []string{"100.1.1.1", "fd7a::1"}, Endpoint: "https://c.ts.net", AuthUrl: "https://login",
		}, expected: "tailscale remote receiver: enabled\nhostname:   cajex\nlisten:     :443\nstate_dir:  /s\nmagic_dns:  c.ts.net\n" +
			"ips:        100.1.1.1, fd7a::1\nendpoint:   https://c.ts.net\nlogin_url:  https://login\n"},
		{name: "status with terminal sequences", args: "status", method: "GetRemoteStatus", answer: &remotev1.GetRemoteStatusResponse{
			Enabled: true, Hostname: "ca\x1b[2Kjex", ListenAddress: ":4\x1b[1A43", StateDirectory: "/s\x1b[31m\nforged: x", MagicDnsName: "c.\x1b[2Kts.net",
			TailscaleIps: []string{"100.1\x1b[2K.1.1"}, Endpoint: "https://c\x1b]52;c;aGk=\a.ts.net", AuthUrl: "https://lo\rgin",
		}, expected: "tailscale remote receiver: enabled\nhostname:   cajex\nlisten:     :443\nstate_dir:  /s forged: x\nmagic_dns:  c.ts.net\n" +
			"ips:        100.1.1.1\nendpoint:   https://c.ts.net\nlogin_url:  https://login\n"},
		{name: "pair with terminal sequences", args: "pair", method: "CreatePairingCode", with: []any{uint32(0)},
			answer:   &remotev1.CreatePairingCodeResponse{Code: "123", ExpiresAtUnixMilli: moment.UnixMilli(), Endpoint: "https://\x1b[2Ke", PairingUri: "cajex://\x1b[1Ap"},
			expected: "pairing_code: 123\nexpires_at:   " + shownMoment + "\nendpoint:     https://e\npairing_uri:  cajex://p\n"},
		{name: "enable", args: "enable", method: "EnableRemote", answer: &remotev1.EnableRemoteResponse{Status: &remotev1.GetRemoteStatusResponse{Enabled: true, Hostname: "h"}},
			expected: "tailscale remote receiver: enabled\nhostname:   h\nlisten:     \nstate_dir:  \n"},
		{name: "disable", args: "disable", method: "DisableRemote", answer: &remotev1.DisableRemoteResponse{}, expected: disabled},
		{name: "pair", args: "pair --ttl 180", method: "CreatePairingCode", with: []any{uint32(180)},
			answer:   &remotev1.CreatePairingCodeResponse{Code: "123", ExpiresAtUnixMilli: moment.UnixMilli(), Endpoint: "https://e", PairingUri: "cajex://p"},
			expected: "pairing_code: 123\nexpires_at:   " + shownMoment + "\nendpoint:     https://e\npairing_uri:  cajex://p\n"},
		{name: "pair without an endpoint", args: "pair", method: "CreatePairingCode", with: []any{uint32(0)},
			answer:   &remotev1.CreatePairingCodeResponse{Code: "123", ExpiresAtUnixMilli: moment.UnixMilli(), PairingUri: "cajex://p"},
			expected: "pairing_code: 123\nexpires_at:   " + shownMoment + "\npairing_uri:  cajex://p\n"},
		{name: "devices", args: "devices", method: "ListPairedDevices", with: []any{false}, answer: devices,
			expected: "d1\tphone\tios\tactive\t" + shownMoment + "\nd2\told\tios\trevoked\t" + shownMoment + "\n"},
		{name: "a device that names itself with terminal sequences", args: "devices", method: "ListPairedDevices", with: []any{false},
			answer: &remotev1.ListPairedDevicesResponse{Devices: []*remotev1.PairedDevice{
				{DeviceId: "d1", Name: "pho\x1b[2Kne\nd9\tmine", Platform: "i\x1b]52;c;aGk=\aos", PairedAtUnixMilli: moment.UnixMilli()},
			}},
			expected: "d1\tphone d9 mine\tios\tactive\t" + shownMoment + "\n"},
		{name: "all devices, of which there are none", args: "devices --all", method: "ListPairedDevices", with: []any{true}, answer: &remotev1.ListPairedDevicesResponse{}},
		{name: "revoke one", args: "revoke d1", method: "RevokePairedDevice", with: []any{"d1"},
			answer: &remotev1.RevokePairedDeviceResponse{Device: &remotev1.PairedDevice{DeviceId: "d1", Name: "phone"}}, expected: "revoked d1 (phone)\n"},
		{name: "revoke one that names itself with terminal sequences", args: "revoke d1", method: "RevokePairedDevice", with: []any{"d1"},
			answer: &remotev1.RevokePairedDeviceResponse{Device: &remotev1.PairedDevice{DeviceId: "d1", Name: "pho\x1b[2Kne"}}, expected: "revoked d1 (phone)\n"},
		{name: "revoke all", args: "revoke --all", method: "RevokeAllPairedDevices", answer: &remotev1.RevokeAllPairedDevicesResponse{RevokedCount: 2}, expected: "revoked 2 devices\n"},
		{name: "revoke all, of which there is one", args: "revoke --all", method: "RevokeAllPairedDevices", answer: &remotev1.RevokeAllPairedDevicesResponse{RevokedCount: 1}, expected: "revoked 1 device\n"},
		{name: "a refusal", args: "revoke d9", method: "RevokePairedDevice", with: []any{"d9"}, answer: &remotev1.RevokePairedDeviceResponse{},
			err: connect.NewError(connect.CodeNotFound, assert.AnError), expectedFail: "cajex remote: " + assert.AnError.Error() + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := new(mockRemoteService)
			service.On(tt.method, tt.with...).Return(tt.answer, tt.err).Once()
			home := shortHome(t)
			listener, err := net.Listen("unix", filepath.Join(home, "cajex.sock"))
			require.NoError(t, err)
			mux := http.NewServeMux()
			mux.Handle(remotev1connect.NewRemoteServiceHandler(service))
			ctx, stopServing := context.WithCancel(context.Background())
			t.Cleanup(stopServing)
			go func() { _ = uds.Serve(ctx, listener, mux, nil) }()
			var stdout, stderr bytes.Buffer

			code := runRemote(append(strings.Fields(tt.args), "--home", home), &stdout, &stderr)

			assert.Equal(t, tt.expected, stdout.String())
			assert.Equal(t, tt.expectedFail, stderr.String())
			assert.Equal(t, tt.expectedFail != "", code == 1)
			service.AssertExpectations(t)
		})
	}
}
