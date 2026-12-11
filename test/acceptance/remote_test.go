//go:build acceptance

package acceptance

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

	paired, err := remoteClient.PairDevice(ctx, connect.NewRequest(&remotev1.PairDeviceRequest{
		Code:           code,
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

	// Scenario 7: Revoke all invalidates remaining active devices.
	revokeAllOut, err := exec.Command(BinaryPath, "remote", "revoke", "--all", "--home", d.Home).CombinedOutput()
	require.NoError(t, err, string(revokeAllOut))
	assert.Contains(t, string(revokeAllOut), "revoked 1 device(s)")

	_, err = remoteClient.RefreshDeviceToken(ctx, connect.NewRequest(&remotev1.RefreshDeviceTokenRequest{
		RefreshToken: paired2.Msg.GetRefreshToken(),
	}))
	require.Error(t, err)
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

	listed, err := remoteClient.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{IncludeRevoked: false}))
	require.NoError(t, err)
	assert.Empty(t, listed.Msg.GetDevices())
}

func TestRemote_InvalidTailscaleStartupFlagsRejected(t *testing.T) {
	home := NewTempHome(t)
	cmd := exec.Command(BinaryPath, "daemon", "start", "--home", home, "--tailscale", "invalid-switch")
	out, err := cmd.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(out), "invalid tailscale switch")
}
