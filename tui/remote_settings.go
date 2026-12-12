package tui

import (
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/CodeMachine0121/cajex/tui/window"
)

// RemoteSettingsDomain holds the interactive state of the Remote Settings pop-up overlay:
// the Tailscale remote toggle, live status/endpoint/login URL, one-time 6-digit pairing code with countdown,
// and the navigable list of active paired devices.
type RemoteSettingsDomain struct {
	loaded       bool
	busy         bool
	busyLabel    string
	codePending  bool
	notice       string
	status       window.RemoteStatusDto
	pairingCode  *window.PairingCodeDto
	devices      []window.PairedDeviceDto
	onToggle     bool
	deviceCursor int
}

// NewRemoteSettingsDomain starts focused on the remote toggle switch while loading initial state from the Daemon.
func NewRemoteSettingsDomain() *RemoteSettingsDomain {
	return &RemoteSettingsDomain{
		onToggle:  true,
		busy:      true,
		busyLabel: "loading…",
	}
}

// Loaded reports whether the first status and device snapshot has arrived.
func (r *RemoteSettingsDomain) Loaded() bool { return r.loaded }

// Busy reports whether a toggle or revoke request is currently in flight.
func (r *RemoteSettingsDomain) Busy() bool { return r.busy }

// BusyLabel describes the in-flight operation (e.g. "starting…", "stopping…", "revoking…").
func (r *RemoteSettingsDomain) BusyLabel() string { return r.busyLabel }

// CodePending reports whether a fresh pairing code is currently being generated.
func (r *RemoteSettingsDomain) CodePending() bool { return r.codePending }

// Notice returns the latest error or warning message inside the pop-up, if any.
func (r *RemoteSettingsDomain) Notice() string { return r.notice }

// Status returns the latest live Tailscale remote receiver status.
func (r *RemoteSettingsDomain) Status() window.RemoteStatusDto { return r.status }

// Devices returns the active paired devices list.
func (r *RemoteSettingsDomain) Devices() []window.PairedDeviceDto { return r.devices }

// OnToggle reports whether the cursor is currently on the Tailscale toggle switch.
func (r *RemoteSettingsDomain) OnToggle() bool { return r.onToggle }

// DeviceCursor returns the highlighted device index (meaningful when Devices() is non-empty).
func (r *RemoteSettingsDomain) DeviceCursor() int { return r.deviceCursor }

// PairingCode returns the current pairing code when present.
func (r *RemoteSettingsDomain) PairingCode() (window.PairingCodeDto, bool) {
	if r.pairingCode == nil {
		return window.PairingCodeDto{}, false
	}
	return *r.pairingCode, true
}

// PairingURI is what the QR code carries: the pairing URI the iOS app scans, with the live endpoint (the code may have
// been minted before the Tailscale login finished) and the current pairing code. Without a code it is the endpoint
// alone; empty while there is no endpoint.
func (r *RemoteSettingsDomain) PairingURI() string {
	endpoint := r.status.DisplayEndpoint()
	if !r.status.Enabled || endpoint == "" {
		return ""
	}
	if r.pairingCode == nil || r.pairingCode.DisplayCode() == "" {
		return endpoint
	}
	query := url.Values{}
	query.Set("code", r.pairingCode.DisplayCode())
	query.Set("endpoint", endpoint)
	return "cajex://pair?" + query.Encode()
}

// ActiveURL is the address the Developer needs to copy: the Endpoint when ready, else the Login URL while awaiting the
// Tailscale login; false when remote access is off or has neither.
func (r *RemoteSettingsDomain) ActiveURL() (label, address string, ok bool) {
	if !r.status.Enabled {
		return "", "", false
	}
	if endpoint := r.status.DisplayEndpoint(); endpoint != "" {
		return "endpoint", endpoint, true
	}
	if authURL := r.status.DisplayAuthURL(); authURL != "" {
		return "login URL", authURL, true
	}
	return "", "", false
}

// SelectedDevice returns the currently highlighted paired device, or false when none exist.
func (r *RemoteSettingsDomain) SelectedDevice() (window.PairedDeviceDto, bool) {
	if len(r.devices) == 0 || r.deviceCursor < 0 || r.deviceCursor >= len(r.devices) {
		return window.PairedDeviceDto{}, false
	}
	return r.devices[r.deviceCursor], true
}

// BeginBusy marks a toggle or revoke mutation in flight and clears any stale notice.
func (r *RemoteSettingsDomain) BeginBusy(label string) {
	r.busy = true
	r.busyLabel = label
	r.notice = ""
}

// BeginCodeRequest marks a pairing code request in flight so periodic ticks do not duplicate it.
func (r *RemoteSettingsDomain) BeginCodeRequest() {
	r.codePending = true
}

// Fail ends any in-flight busy operation and records the reason to display inside the pop-up.
func (r *RemoteSettingsDomain) Fail(reason string) {
	r.loaded = true
	r.busy = false
	r.busyLabel = ""
	r.notice = reason
}

// FailCodeRequest ends an in-flight pairing code request and records the reason.
func (r *RemoteSettingsDomain) FailCodeRequest(reason string) {
	r.codePending = false
	r.notice = reason
}

// ApplySnapshot updates both status and active paired devices from a Daemon refresh.
func (r *RemoteSettingsDomain) ApplySnapshot(status window.RemoteStatusDto, devices []window.PairedDeviceDto) {
	r.loaded = true
	if r.busyLabel == "loading…" {
		r.busy = false
		r.busyLabel = ""
	}
	r.status = status
	if !status.Enabled {
		r.pairingCode = nil
		r.codePending = false
	}
	r.setDevices(devices)
}

// ApplyStatus applies the outcome of EnableRemote or DisableRemote.
func (r *RemoteSettingsDomain) ApplyStatus(status window.RemoteStatusDto) {
	r.loaded = true
	r.busy = false
	r.busyLabel = ""
	r.notice = ""
	r.status = status
	if !status.Enabled {
		r.pairingCode = nil
		r.codePending = false
	}
}

// ApplyPairingCode stores a newly generated one-time 6-digit pairing code.
func (r *RemoteSettingsDomain) ApplyPairingCode(code window.PairingCodeDto) {
	copyCode := code
	r.pairingCode = &copyCode
	r.codePending = false
	r.notice = ""
}

// ApplyDevices replaces the paired devices list after a revoke operation and clamps cursor focus.
func (r *RemoteSettingsDomain) ApplyDevices(devices []window.PairedDeviceDto) {
	r.busy = false
	r.busyLabel = ""
	r.notice = ""
	r.setDevices(devices)
}

func (r *RemoteSettingsDomain) setDevices(devices []window.PairedDeviceDto) {
	r.devices = slices.Clone(devices)
	if len(r.devices) == 0 {
		r.deviceCursor = 0
		r.onToggle = true
		return
	}
	if r.deviceCursor >= len(r.devices) {
		r.deviceCursor = len(r.devices) - 1
	}
	if r.deviceCursor < 0 {
		r.deviceCursor = 0
	}
}

// Move moves selection between the toggle switch (top) and the paired devices list below it.
func (r *RemoteSettingsDomain) Move(delta int) {
	if len(r.devices) == 0 {
		r.onToggle = true
		r.deviceCursor = 0
		return
	}
	if r.onToggle {
		if delta > 0 {
			r.onToggle = false
			r.deviceCursor = 0
		}
		return
	}
	next := r.deviceCursor + delta
	if next < 0 {
		r.onToggle = true
		r.deviceCursor = 0
		return
	}
	if next >= len(r.devices) {
		r.deviceCursor = len(r.devices) - 1
		return
	}
	r.deviceCursor = next
}

// CodeRemaining returns the positive duration left before the current pairing code expires.
func (r *RemoteSettingsDomain) CodeRemaining(now time.Time) (time.Duration, bool) {
	if r.pairingCode == nil {
		return 0, false
	}
	remaining := time.UnixMilli(r.pairingCode.ExpiresAtUnixMilli).Sub(now)
	if remaining <= 0 {
		return 0, false
	}
	return remaining, true
}

// NeedsCode reports whether remote is ON and needs an initial or freshly regenerated pairing code at now.
func (r *RemoteSettingsDomain) NeedsCode(now time.Time) bool {
	if !r.loaded || !r.status.Enabled || r.busy || r.codePending {
		return false
	}
	_, valid := r.CodeRemaining(now)
	return !valid
}

// CountdownText formats the live remaining lifetime of the current pairing code (e.g. "expires in 4m 52s").
func (r *RemoteSettingsDomain) CountdownText(now time.Time) string {
	remaining, ok := r.CodeRemaining(now)
	if !ok {
		return "regenerating…"
	}
	totalSeconds := int((remaining + time.Second - 1) / time.Second)
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	if minutes > 0 {
		return fmt.Sprintf("expires in %dm %02ds", minutes, seconds)
	}
	return fmt.Sprintf("expires in %ds", seconds)
}

// FormatDeviceTime renders a device paired/last-seen timestamp compactly in local time.
func (r *RemoteSettingsDomain) FormatDeviceTime(unixMilli int64) string {
	if unixMilli <= 0 {
		return "—"
	}
	return time.UnixMilli(unixMilli).Local().Format("01-02 15:04")
}
