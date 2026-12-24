package tui

import (
	"fmt"
	"net/url"
	"slices"
	"time"

	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// remoteBusyVo is the change or question in flight.
type remoteBusyVo int

const (
	busyNot remoteBusyVo = iota
	busyLoading
	busyStarting
	busyStopping
	busyRevoking
	busyRevokingAll
)

// Label describes what is in flight; empty when nothing is.
func (b remoteBusyVo) Label() string {
	return [...]string{"", "loading…", "starting…", "stopping…", "revoking…", "revoking all…"}[b]
}

// RemoteSettingsDomain holds the interactive state of the Remote Settings pop-up:
// the Tailscale remote toggle, live status/endpoint/login URL, one-time 6-digit pairing code with countdown,
// and the navigable list of active paired devices.
type RemoteSettingsDomain struct {
	loaded       bool
	busy         remoteBusyVo
	codePending  bool
	notice       string
	status       window.RemoteStatusDto
	pairingCode  *window.PairingCodeDto
	devices      []window.PairedDeviceDto
	onSwitch     bool
	deviceCursor int
}

// NewRemoteSettingsDomain starts focused on the remote toggle switch while loading initial state from the Daemon.
func NewRemoteSettingsDomain() *RemoteSettingsDomain {
	return &RemoteSettingsDomain{
		onSwitch: true,
		busy:     busyLoading,
	}
}

// IsBusy reports whether a toggle or revoke request is currently in flight.
func (r *RemoteSettingsDomain) IsBusy() bool { return r.busy != busyNot }

// IsCodePending reports whether a fresh pairing code is currently being generated.
func (r *RemoteSettingsDomain) IsCodePending() bool { return r.codePending }

// Notice returns the latest error or warning message inside the pop-up, if any.
func (r *RemoteSettingsDomain) Notice() string { return r.notice }

// Status returns the latest live Tailscale remote receiver status.
func (r *RemoteSettingsDomain) Status() window.RemoteStatusDto { return r.status }

// Devices returns the active paired devices list.
func (r *RemoteSettingsDomain) Devices() []window.PairedDeviceDto { return r.devices }

// IsOnSwitch reports whether the cursor is currently on the Tailscale toggle switch.
func (r *RemoteSettingsDomain) IsOnSwitch() bool { return r.onSwitch }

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

// AddressToCopy is the address the Developer needs to copy: the Endpoint when ready, else the Login URL while awaiting the
// Tailscale login; false when remote access is off or has neither.
func (r *RemoteSettingsDomain) AddressToCopy() (label, address string, ok bool) {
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
func (r *RemoteSettingsDomain) BeginBusy(change remoteBusyVo) {
	r.busy = change
	r.notice = ""
}

// BeginCodeRequest marks a pairing code request in flight so periodic ticks do not duplicate it.
func (r *RemoteSettingsDomain) BeginCodeRequest() {
	r.codePending = true
}

// Fail ends any in-flight busy operation and records the reason to display inside the pop-up.
func (r *RemoteSettingsDomain) Fail(reason string) {
	r.loaded = true
	r.busy = busyNot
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
	if r.busy == busyLoading {
		r.busy = busyNot
	}
	r.takeStatus(status)
	r.setDevices(devices)
}

// ApplyStatus applies the outcome of EnableRemote or DisableRemote.
func (r *RemoteSettingsDomain) ApplyStatus(status window.RemoteStatusDto) {
	r.loaded = true
	r.busy = busyNot
	r.notice = ""
	r.takeStatus(status)
}

// takeStatus takes over the status; remote access that is off has no pairing code.
func (r *RemoteSettingsDomain) takeStatus(status window.RemoteStatusDto) {
	r.status = status
	if !status.Enabled {
		r.pairingCode = nil
		r.codePending = false
	}
}

// ApplyPairingCode stores a newly generated one-time 6-digit pairing code.
func (r *RemoteSettingsDomain) ApplyPairingCode(code window.PairingCodeDto) {
	r.pairingCode = &code
	r.codePending = false
	r.notice = ""
}

// ApplyDevices replaces the paired devices list after a revoke operation and clamps cursor focus.
func (r *RemoteSettingsDomain) ApplyDevices(devices []window.PairedDeviceDto) {
	r.busy = busyNot
	r.notice = ""
	r.setDevices(devices)
}

func (r *RemoteSettingsDomain) setDevices(devices []window.PairedDeviceDto) {
	r.devices = slices.Clone(devices)
	if len(r.devices) == 0 {
		r.deviceCursor = 0
		r.onSwitch = true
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
		r.onSwitch = true
		r.deviceCursor = 0
		return
	}
	if r.onSwitch {
		if delta > 0 {
			r.onSwitch = false
			r.deviceCursor = 0
		}
		return
	}
	next := r.deviceCursor + delta
	if next < 0 {
		r.onSwitch = true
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
	if !r.loaded || !r.status.Enabled || r.IsBusy() || r.codePending {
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

// SwitchLine is the row that turns remote access on and off, with what is in flight.
func (r *RemoteSettingsDomain) SwitchLine(width int) string {
	pill := canvas.StyleMuted.Render("[ OFF ]")
	if r.IsBusy() {
		pill = canvas.StyleAmberBold.Render("[ " + r.busy.Label() + " ]")
	} else if r.status.Enabled {
		pill = canvas.StyleEmerald.Bold(true).Render("[ ON ]")
	}
	return canvas.Spread(canvas.Gutter(r.onSwitch, true)+canvas.RowText("Tailscale Remote Access", r.onSwitch, true), pill+" ", width)
}

// AddressLines tell where the Daemon is reached and the pairing code, or how to turn remote access on.
func (r *RemoteSettingsDomain) AddressLines(now time.Time) []string {
	if !r.status.Enabled {
		return []string{" " + canvas.StyleMuted.Render("Press Space or Enter to turn Tailscale remote access ON.")}
	}
	var lines []string
	add := func(label, value string) { lines = append(lines, " "+canvas.StyleSecondary.Render(label)+value) }
	endpoint, authURL := r.status.DisplayEndpoint(), r.status.DisplayAuthURL()
	if endpoint != "" {
		add("Endpoint  ", canvas.StyleCyan.Render(endpoint))
	}
	if authURL != "" {
		add("Login URL ", canvas.StyleAmber.Render(authURL))
	}
	if endpoint == "" && authURL == "" {
		add("Status    ", canvas.StyleMuted.Render("connecting to tailnet…"))
	}
	if code, found := r.PairingCode(); found {
		add("Pair Code ", canvas.StyleAmberBold.Render(code.DisplayCode())+"  "+canvas.StyleMuted.Render("("+r.CountdownText(now)+")"))
	} else {
		add("Pair Code ", canvas.StyleMuted.Render("generating…"))
	}
	return lines
}

// NoticeLines tell what went wrong last; none when nothing did.
func (r *RemoteSettingsDomain) NoticeLines() []string {
	if r.notice == "" {
		return nil
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	return []string{"", " " + canvas.StyleRose.Render("✗ "+sanitizer.SanitizeLine(r.notice))}
}

// DeviceLines list the paired devices with when each was last seen, or paired when it was not seen since.
func (r *RemoteSettingsDomain) DeviceLines(width int) []string {
	lines := []string{"", " " + canvas.StyleMuted.Render(fmt.Sprintf("PAIRED DEVICES (%d)", len(r.devices)))}
	if len(r.devices) == 0 {
		return append(lines, "  "+canvas.StyleMuted.Render("No paired devices"))
	}
	for index, device := range r.devices {
		isSelected := !r.onSwitch && index == r.deviceCursor
		left := canvas.Gutter(isSelected, true) + canvas.RowText(device.DisplayName(), isSelected, true)
		if platform := device.DisplayPlatform(); platform != "" {
			left += " " + canvas.StyleMuted.Render("("+platform+")")
		}
		timeLabel := "paired " + r.FormatDeviceTime(device.PairedAtUnixMilli)
		if device.LastSeenAtUnixMilli > 0 && device.LastSeenAtUnixMilli != device.PairedAtUnixMilli {
			timeLabel = "seen " + r.FormatDeviceTime(device.LastSeenAtUnixMilli)
		}
		lines = append(lines, canvas.Spread(left, canvas.StyleMuted.Render(timeLabel)+" ", width))
	}
	return lines
}
