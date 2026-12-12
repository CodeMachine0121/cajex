//go:build acceptance

package acceptance

import (
	"context"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
)

func TestRemote_DefaultOffPairingRotationAndRevocation(t *testing.T) {
	d := StartDaemon(t)
	ctx := context.Background()
	remoteClient := remotev1connect.NewRemoteServiceClient(d.HTTPClient, d.BaseURL)

	// Scenario 1: Remote listener is disabled by default.
	statusOut, err := exec.Command(BinaryPath, "remote", "status", "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(statusOut))
	assert.Contains(t, string(statusOut), "disabled")

	// Scenario 3 & 4: Local Developer mints a one-time pairing code via CLI and redeems it once.
	pairOut, err := exec.Command(BinaryPath, "remote", "pair", "--home", d.Home, "--ttl", "180").CombinedOutput()
	require.NoError(t, err, string(pairOut))
	assert.Contains(t, string(pairOut), "pairing_uri:")

	var code string
	for _, line := range strings.Split(string(pairOut), "\n") {
		if strings.HasPrefix(line, "pairing_code:") {
			code = strings.TrimSpace(strings.TrimPrefix(line, "pairing_code:"))
		}
	}
	require.NotEmpty(t, code)
	assert.Regexp(t, regexp.MustCompile(`^\d{3}-\d{3}$`), code)

	paired, err := remoteClient.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
		Code:           strings.ReplaceAll(code, "-", " "),
		DeviceName:     "Acceptance iPhone 1",
		DevicePlatform: "ios",
	}))
	require.NoError(t, err)
	assert.NotEmpty(t, paired.Msg.GetAccessToken())
	assert.NotEmpty(t, paired.Msg.GetRefreshToken())

	// Replay of the same one-time pairing code is refused as unauthenticated.
	_, err = remoteClient.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
		Code:           code,
		DeviceName:     "Replay iPhone",
		DevicePlatform: "ios",
	}))
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	// Scenario 5: Refresh rotates both access and refresh tokens and invalidates the previous refresh token.
	refreshed, err := remoteClient.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{
		RefreshToken: paired.Msg.GetRefreshToken(),
	}))
	require.NoError(t, err)
	assert.NotEqual(t, paired.Msg.GetAccessToken(), refreshed.Msg.GetAccessToken())
	assert.NotEqual(t, paired.Msg.GetRefreshToken(), refreshed.Msg.GetRefreshToken())

	_, err = remoteClient.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{
		RefreshToken: paired.Msg.GetRefreshToken(),
	}))
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	// Pair a second device, list both, revoke one via CLI, then revoke remaining with --all.
	code2Resp, err := remoteClient.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{}))
	require.NoError(t, err)
	paired2, err := remoteClient.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
		Code:           code2Resp.Msg.GetCode(),
		DeviceName:     "Acceptance iPhone 2",
		DevicePlatform: "ios",
	}))
	require.NoError(t, err)

	devicesOut, err := exec.Command(BinaryPath, "remote", "devices", "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(devicesOut))
	assert.Contains(t, string(devicesOut), "Acceptance iPhone 1")
	assert.Contains(t, string(devicesOut), "Acceptance iPhone 2")

	// Scenario 6: Revoking one device immediately blocks its refresh token.
	revokeOneOut, err := exec.Command(BinaryPath, "remote", "revoke", paired.Msg.GetDevice().GetDeviceId(), "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(revokeOneOut))
	assert.Contains(t, string(revokeOneOut), "revoked")

	_, err = remoteClient.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{
		RefreshToken: refreshed.Msg.GetRefreshToken(),
	}))
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	// Scenario 7: Pair two active devices and verify `revoke --all` reports 2 revoked devices and invalidates both.
	code3Resp, err := remoteClient.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{}))
	require.NoError(t, err)
	paired3, err := remoteClient.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
		Code:           code3Resp.Msg.GetCode(),
		DeviceName:     "Acceptance iPhone 3",
		DevicePlatform: "ios",
	}))
	require.NoError(t, err)

	revokeAllOut, err := exec.Command(BinaryPath, "remote", "revoke", "--all", "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(revokeAllOut))
	assert.Contains(t, string(revokeAllOut), "revoked 2 device(s)")

	for _, staleRefresh := range []string{paired2.Msg.GetRefreshToken(), paired3.Msg.GetRefreshToken()} {
		_, err = remoteClient.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{
			RefreshToken: staleRefresh,
		}))
		require.Error(t, err)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	}

	listed, err := remoteClient.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{IncludeRevoked: false}))
	require.NoError(t, err)
	assert.Empty(t, listed.Msg.GetDevices())

	// DisableRemote over UDS is idempotent when already off and leaves local UDS unaffected.
	disableResp, err := remoteClient.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
	require.NoError(t, err)
	assert.False(t, disableResp.Msg.GetStatus().GetEnabled())

	disableOut, err := exec.Command(BinaryPath, "remote", "disable", "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(disableOut))
	assert.Contains(t, string(disableOut), "disabled")

	healthClient := healthv1connect.NewHealthServiceClient(d.HTTPClient, d.BaseURL)
	healthResp, err := healthClient.Check(ctx, connect.NewRequest(&healthv1.CheckRequest{}))
	require.NoError(t, err)
	assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, healthResp.Msg.GetStatus())
}

func TestRemote_AgentRefusedRemoteToggleAndPairing(t *testing.T) {
	d := StartDaemon(t)
	ctx := context.Background()
	remoteClient := remotev1connect.NewRemoteServiceClient(d.HTTPClient, d.BaseURL)

	// Any caller carrying an Authorization bearer token on UDS is classified as an Agent by CallerGuard and refused RemoteService.
	enableReq := connect.NewRequest(&remotev1.EnableRemoteRequest{})
	enableReq.Header().Set("Authorization", "Bearer forged-agent-token")
	_, err := remoteClient.EnableRemote(ctx, enableReq)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

	disableReq := connect.NewRequest(&remotev1.DisableRemoteRequest{})
	disableReq.Header().Set("Authorization", "Bearer forged-agent-token")
	_, err = remoteClient.DisableRemote(ctx, disableReq)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))

	pairReq := connect.NewRequest(&remotev1.CreatePairingCodeRequest{})
	pairReq.Header().Set("Authorization", "Bearer forged-agent-token")
	_, err = remoteClient.CreatePairingCode(ctx, pairReq)
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestRemote_RuntimeEnableDisablePreservesLocalUDS(t *testing.T) {
	d := StartDaemon(t)
	ctx := context.Background()
	remoteClient := remotev1connect.NewRemoteServiceClient(d.HTTPClient, d.BaseURL)
	healthClient := healthv1connect.NewHealthServiceClient(d.HTTPClient, d.BaseURL)

	// Enable embedded tsnet at runtime over UDS.
	enabled, err := remoteClient.EnableRemote(ctx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
	require.NoError(t, err)
	assert.True(t, enabled.Msg.GetStatus().GetEnabled())
	assert.NotEmpty(t, enabled.Msg.GetStatus().GetStateDirectory())

	// Disable embedded tsnet at runtime; local UDS stays healthy.
	disabled, err := remoteClient.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
	require.NoError(t, err)
	assert.False(t, disabled.Msg.GetStatus().GetEnabled())

	healthResp, err := healthClient.Check(ctx, connect.NewRequest(&healthv1.CheckRequest{}))
	require.NoError(t, err)
	assert.Equal(t, healthv1.ServingStatus_SERVING_STATUS_SERVING, healthResp.Msg.GetStatus())
}

func TestRemote_InvalidTailscaleStartupFlagsRejected(t *testing.T) {
	tests := []struct {
		name     string
		flag     string
		value    string
		fragment string
	}{
		{name: "tailscale switch", flag: "--tailscale", value: "invalid-switch", fragment: "invalid tailscale switch"},
		{name: "tailscale tls switch", flag: "--tailscale-tls", value: "sometimes", fragment: "invalid tailscale tls switch"},
		{name: "tailscale hostname", flag: "--tailscale-hostname", value: "bad host", fragment: "invalid tailscale hostname"},
		{name: "tailscale addr", flag: "--tailscale-addr", value: "not-a-hostport", fragment: "invalid tailscale listen address"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := NewTempHome(t)
			cmd := exec.Command(BinaryPath, "daemon", "start", "--home", home, tt.flag, tt.value)
			out, err := cmd.CombinedOutput()
			require.Error(t, err)
			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, 2, exitErr.ExitCode())
			assert.Contains(t, string(out), tt.fragment)
		})
	}
}
