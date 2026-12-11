package window

import (
	"strings"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// RemoteStatusDto is the live Tailscale remote receiver status shown in the Remote Settings pop-up.
type RemoteStatusDto struct {
	Enabled        bool
	Hostname       string
	StateDirectory string
	ListenAddress  string
	TailscaleIPs   []string
	MagicDNSName   string
	Endpoint       string
	AuthURL        string
}

// DisplayEndpoint returns the sanitized advertised remote endpoint, falling back to MagicDNS or first Tailscale IP.
func (r RemoteStatusDto) DisplayEndpoint() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	if endpoint := strings.TrimSpace(sanitizer.SanitizeLine(r.Endpoint)); endpoint != "" {
		return endpoint
	}
	if magicDNS := strings.TrimSpace(sanitizer.SanitizeLine(r.MagicDNSName)); magicDNS != "" {
		return magicDNS
	}
	if len(r.TailscaleIPs) > 0 {
		return strings.TrimSpace(sanitizer.SanitizeLine(r.TailscaleIPs[0]))
	}
	return ""
}

// DisplayAuthURL returns the sanitized Tailscale interactive login URL safe to draw on a terminal.
func (r RemoteStatusDto) DisplayAuthURL() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return strings.TrimSpace(sanitizer.SanitizeLine(r.AuthURL))
}

// DisplayHostname returns the sanitized Tailscale node hostname.
func (r RemoteStatusDto) DisplayHostname() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return strings.TrimSpace(sanitizer.SanitizeLine(r.Hostname))
}

// PairingCodeDto is a freshly minted one-time 6-digit pairing code and its expiration time.
type PairingCodeDto struct {
	Code               string
	ExpiresAtUnixMilli int64
	PairingURI         string
	Endpoint           string
}

// DisplayCode returns the sanitized 6-digit pairing code (e.g. 482-915).
func (p PairingCodeDto) DisplayCode() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return strings.TrimSpace(sanitizer.SanitizeLine(p.Code))
}

// PairedDeviceDto is one active remote client paired with this Daemon.
type PairedDeviceDto struct {
	DeviceID            string
	Name                string
	Platform            string
	PairedAtUnixMilli   int64
	LastSeenAtUnixMilli int64
	Revoked             bool
	RevokedAtUnixMilli  int64
}

// DisplayName returns the device name made safe to draw on a terminal.
func (d PairedDeviceDto) DisplayName() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(d.Name)
}

// DisplayPlatform returns the device platform made safe to draw on a terminal.
func (d PairedDeviceDto) DisplayPlatform() string {
	var sanitizer terminaltext.TerminalTextSanitizer
	return sanitizer.SanitizeLine(d.Platform)
}
