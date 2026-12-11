package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"connectrpc.com/connect"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const remoteUsage = `usage: cajex remote <action> [--home <dir>]

actions:
  status                         show Tailscale remote receiver status and endpoint
  enable                         start the embedded Tailscale remote receiver at runtime
  disable                        stop the embedded Tailscale remote receiver at runtime
  pair [--ttl <seconds>]         generate a short-lived one-time pairing code and QR URI
  devices [--all]                list paired remote devices (include revoked with --all)
  revoke <device-id>             revoke a single paired device immediately
  revoke --all                   revoke every active paired device immediately
`

// runRemote runs one `cajex remote` action against the local daemon over UDS and returns the exit code.
func runRemote(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, remoteUsage)
		return 2
	}
	action := args[0]
	flags := flag.NewFlagSet("cajex remote "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	chosenHome := flags.String("home", "", "")
	ttlSeconds := flags.Uint("ttl", 0, "")
	allFlag := flags.Bool("all", false, "")

	positional := []string{}
	remaining := args[1:]
	for len(remaining) > 0 {
		if err := flags.Parse(remaining); err != nil {
			_, _ = io.WriteString(stderr, remoteUsage)
			return 2
		}
		remaining = flags.Args()
		if len(remaining) > 0 {
			positional = append(positional, remaining[0])
			remaining = remaining[1:]
		}
	}

	switch action {
	case "status", "enable", "disable", "pair", "devices":
		if len(positional) != 0 {
			_, _ = io.WriteString(stderr, remoteUsage)
			return 2
		}
	case "revoke":
		if (*allFlag && len(positional) != 0) || (!*allFlag && len(positional) != 1) {
			_, _ = io.WriteString(stderr, remoteUsage)
			return 2
		}
	default:
		_, _ = fmt.Fprintf(stderr, "cajex remote: unknown action %q\n\n%s", action, remoteUsage)
		return 2
	}

	userHome, _ := userHomeFolder()
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	client := remotev1connect.NewRemoteServiceClient(uds.NewHTTPClient(socketPath), "http://cajex")
	ctx := context.Background()

	output, err := runRemoteAction(ctx, client, action, positional, uint32(*ttlSeconds), *allFlag)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeUnavailable {
			_, _ = fmt.Fprintf(stderr, "cajex remote: cannot reach the cajex daemon at %s\n", socketPath)
			return 1
		}
		var connectError *connect.Error
		if errors.As(err, &connectError) {
			err = errors.New(connectError.Message())
		}
		_, _ = fmt.Fprintf(stderr, "cajex remote: %v\n", err)
		return 1
	}
	_, _ = io.WriteString(stdout, output)
	return 0
}

func runRemoteAction(ctx context.Context, client remotev1connect.RemoteServiceClient, action string, positional []string, ttlSeconds uint32, all bool) (string, error) {
	switch action {
	case "status":
		response, err := client.GetRemoteStatus(ctx, connect.NewRequest(&remotev1.GetRemoteStatusRequest{}))
		if err != nil {
			return "", err
		}
		return formatRemoteStatus(response.Msg), nil

	case "enable":
		response, err := client.EnableRemote(ctx, connect.NewRequest(&remotev1.EnableRemoteRequest{}))
		if err != nil {
			return "", err
		}
		return formatRemoteStatus(response.Msg.GetStatus()), nil

	case "disable":
		response, err := client.DisableRemote(ctx, connect.NewRequest(&remotev1.DisableRemoteRequest{}))
		if err != nil {
			return "", err
		}
		return formatRemoteStatus(response.Msg.GetStatus()), nil

	case "pair":
		response, err := client.CreatePairingCode(ctx, connect.NewRequest(&remotev1.CreatePairingCodeRequest{
			TtlSeconds: ttlSeconds,
		}))
		if err != nil {
			return "", err
		}
		msg := response.Msg
		expiresAt := time.UnixMilli(msg.GetExpiresAtUnixMilli()).Local().Format(time.RFC3339)
		var builder strings.Builder
		fmt.Fprintf(&builder, "pairing_code: %s\n", msg.GetCode())
		fmt.Fprintf(&builder, "expires_at:   %s\n", expiresAt)
		if msg.GetEndpoint() != "" {
			fmt.Fprintf(&builder, "endpoint:     %s\n", msg.GetEndpoint())
		}
		fmt.Fprintf(&builder, "pairing_uri:  %s\n", msg.GetPairingUri())
		return builder.String(), nil

	case "devices":
		response, err := client.ListPairedDevices(ctx, connect.NewRequest(&remotev1.ListPairedDevicesRequest{
			IncludeRevoked: all,
		}))
		if err != nil {
			return "", err
		}
		var builder strings.Builder
		for _, device := range response.Msg.GetDevices() {
			state := "active"
			if device.GetRevoked() {
				state = "revoked"
			}
			pairedAt := time.UnixMilli(device.GetPairedAtUnixMilli()).Local().Format(time.RFC3339)
			fmt.Fprintf(&builder, "%s\t%s\t%s\t%s\t%s\n", device.GetDeviceId(), device.GetName(), device.GetPlatform(), state, pairedAt)
		}
		return builder.String(), nil

	default:
		if all {
			response, err := client.RevokeAllPairedDevices(ctx, connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("revoked %d device(s)\n", response.Msg.GetRevokedCount()), nil
		}
		response, err := client.RevokePairedDevice(ctx, connect.NewRequest(&remotev1.RevokePairedDeviceRequest{
			DeviceId: positional[0],
		}))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("revoked %s (%s)\n", response.Msg.GetDevice().GetDeviceId(), response.Msg.GetDevice().GetName()), nil
	}
}

func formatRemoteStatus(msg *remotev1.GetRemoteStatusResponse) string {
	if msg == nil || !msg.GetEnabled() {
		return "tailscale remote receiver: disabled (enable with 'cajex remote enable', '--tailscale on', or TUI 'R')\n"
	}
	var builder strings.Builder
	fmt.Fprintf(&builder, "tailscale remote receiver: enabled\n")
	fmt.Fprintf(&builder, "hostname:   %s\n", msg.GetHostname())
	fmt.Fprintf(&builder, "listen:     %s\n", msg.GetListenAddress())
	fmt.Fprintf(&builder, "state_dir:  %s\n", msg.GetStateDirectory())
	if msg.GetMagicDnsName() != "" {
		fmt.Fprintf(&builder, "magic_dns:  %s\n", msg.GetMagicDnsName())
	}
	if len(msg.GetTailscaleIps()) > 0 {
		fmt.Fprintf(&builder, "ips:        %s\n", strings.Join(msg.GetTailscaleIps(), ", "))
	}
	if msg.GetEndpoint() != "" {
		fmt.Fprintf(&builder, "endpoint:   %s\n", msg.GetEndpoint())
	}
	if msg.GetAuthUrl() != "" {
		fmt.Fprintf(&builder, "login_url:  %s\n", msg.GetAuthUrl())
	}
	return builder.String()
}
