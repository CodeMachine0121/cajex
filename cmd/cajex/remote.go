package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	remotev1 "github.com/CodeMachine0121/cajex/gen/cajex/remote/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/remote/v1/remotev1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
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

// remoteCall is one call of a remote action: where its answer goes, its positional arguments and its flags.
type remoteCall struct {
	stdout      io.Writer
	positionals []string
	ttlSeconds  uint32
	all         bool
}

// remoteAction is an action that knows --ttl and --all, as every one of them does.
func remoteAction(positionals int, run func(client remotev1connect.RemoteServiceClient, call remoteCall) error) commandAction {
	return commandAction{positionals: positionals, declare: func(flags *flag.FlagSet) actionRun {
		ttlSeconds := flags.Uint("ttl", 0, "")
		all := flags.Bool("all", false, "")
		return func(session commandSession, positionals []string) error {
			client := remotev1connect.NewRemoteServiceClient(session.httpClient, daemonclient.BaseURL)
			return run(client, remoteCall{stdout: session.stdout, positionals: positionals, ttlSeconds: uint32(*ttlSeconds), all: *all})
		}
	}}
}

// runRemote runs one `cajex remote` action against the local daemon over UDS and returns the exit code.
func runRemote(args []string, stdout, stderr io.Writer) int {
	return actionTable{
		commandName: "remote",
		usage:       remoteUsage,
		actions: map[string]commandAction{
			"status":  remoteAction(0, showRemoteStatus),
			"enable":  remoteAction(0, enableRemote),
			"disable": remoteAction(0, disableRemote),
			"pair":    remoteAction(0, pairRemoteDevice),
			"devices": remoteAction(0, listRemoteDevices),
			"revoke":  remoteAction(anyCount, revokeRemoteDevices),
		},
	}.run(args, stdout, stderr)
}

func showRemoteStatus(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	response, err := client.GetRemoteStatus(context.Background(), connect.NewRequest(&remotev1.GetRemoteStatusRequest{}))
	if err != nil {
		return err
	}
	_, _ = io.WriteString(call.stdout, formatRemoteStatus(response.Msg))
	return nil
}

func enableRemote(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	response, err := client.EnableRemote(context.Background(), connect.NewRequest(&remotev1.EnableRemoteRequest{}))
	if err != nil {
		return err
	}
	_, _ = io.WriteString(call.stdout, formatRemoteStatus(response.Msg.GetStatus()))
	return nil
}

func disableRemote(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	response, err := client.DisableRemote(context.Background(), connect.NewRequest(&remotev1.DisableRemoteRequest{}))
	if err != nil {
		return err
	}
	_, _ = io.WriteString(call.stdout, formatRemoteStatus(response.Msg.GetStatus()))
	return nil
}

func pairRemoteDevice(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	response, err := client.CreatePairingCode(context.Background(), connect.NewRequest(&remotev1.CreatePairingCodeRequest{TtlSeconds: call.ttlSeconds}))
	if err != nil {
		return err
	}
	created := response.Msg
	var sanitizer terminaltext.TerminalTextSanitizer
	_, _ = fmt.Fprintf(call.stdout, "pairing_code: %s\n", created.GetCode())
	_, _ = fmt.Fprintf(call.stdout, "expires_at:   %s\n", time.UnixMilli(created.GetExpiresAtUnixMilli()).Local().Format(time.RFC3339))
	if created.GetEndpoint() != "" {
		_, _ = fmt.Fprintf(call.stdout, "endpoint:     %s\n", sanitizer.SanitizeLine(created.GetEndpoint()))
	}
	_, _ = fmt.Fprintf(call.stdout, "pairing_uri:  %s\n", sanitizer.SanitizeLine(created.GetPairingUri()))
	return nil
}

func listRemoteDevices(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	response, err := client.ListPairedDevices(context.Background(), connect.NewRequest(&remotev1.ListPairedDevicesRequest{IncludeRevoked: call.all}))
	if err != nil {
		return err
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	for _, device := range response.Msg.GetDevices() {
		state := "active"
		if device.GetRevoked() {
			state = "revoked"
		}
		pairedAt := time.UnixMilli(device.GetPairedAtUnixMilli()).Local().Format(time.RFC3339)
		_, _ = fmt.Fprintf(call.stdout, "%s\t%s\t%s\t%s\t%s\n", device.GetDeviceId(), sanitizer.SanitizeLine(device.GetName()), sanitizer.SanitizeLine(device.GetPlatform()), state, pairedAt)
	}
	return nil
}

// revokeRemoteDevices revokes the one device it is given, or with --all every active one.
func revokeRemoteDevices(client remotev1connect.RemoteServiceClient, call remoteCall) error {
	if (call.all && len(call.positionals) != 0) || (!call.all && len(call.positionals) != 1) {
		return usageError{remoteUsage}
	}
	if call.all {
		response, err := client.RevokeAllPairedDevices(context.Background(), connect.NewRequest(&remotev1.RevokeAllPairedDevicesRequest{}))
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(call.stdout, "revoked %s\n", plural.Count(int(response.Msg.GetRevokedCount()), "device", "devices"))
		return nil
	}
	response, err := client.RevokePairedDevice(context.Background(), connect.NewRequest(&remotev1.RevokePairedDeviceRequest{DeviceId: call.positionals[0]}))
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(call.stdout, "revoked %s (%s)\n", response.Msg.GetDevice().GetDeviceId(), terminaltext.TerminalTextSanitizer{}.SanitizeLine(response.Msg.GetDevice().GetName()))
	return nil
}

// formatRemoteStatus tells whether remote access is on and where it is reached.
func formatRemoteStatus(status *remotev1.GetRemoteStatusResponse) string {
	if status == nil || !status.GetEnabled() {
		return "tailscale remote receiver: disabled (enable with 'cajex remote enable', '--tailscale on', or TUI 'R')\n"
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	var builder strings.Builder
	fmt.Fprintf(&builder, "tailscale remote receiver: enabled\n")
	fmt.Fprintf(&builder, "hostname:   %s\n", sanitizer.SanitizeLine(status.GetHostname()))
	fmt.Fprintf(&builder, "listen:     %s\n", sanitizer.SanitizeLine(status.GetListenAddress()))
	fmt.Fprintf(&builder, "state_dir:  %s\n", sanitizer.SanitizeLine(status.GetStateDirectory()))
	if status.GetMagicDnsName() != "" {
		fmt.Fprintf(&builder, "magic_dns:  %s\n", sanitizer.SanitizeLine(status.GetMagicDnsName()))
	}
	if len(status.GetTailscaleIps()) > 0 {
		fmt.Fprintf(&builder, "ips:        %s\n", sanitizer.SanitizeLine(strings.Join(status.GetTailscaleIps(), ", ")))
	}
	if status.GetEndpoint() != "" {
		fmt.Fprintf(&builder, "endpoint:   %s\n", sanitizer.SanitizeLine(status.GetEndpoint()))
	}
	if status.GetAuthUrl() != "" {
		fmt.Fprintf(&builder, "login_url:  %s\n", sanitizer.SanitizeLine(status.GetAuthUrl()))
	}
	return builder.String()
}
