package tui

import (
	"context"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// widestRemoteSettings is the width of the Remote Settings in a window that has room for it.
const widestRemoteSettings = 82

// Messages carrying asynchronous RemoteService results back to the pop-up.
type (
	remoteLoadedMsg struct {
		status  window.RemoteStatusDto
		devices []window.PairedDeviceDto
	}
	remoteToggledMsg        struct{ status window.RemoteStatusDto }
	remotePairingCodeMsg    struct{ code window.PairingCodeDto }
	remoteDevicesUpdatedMsg struct {
		devices    []window.PairedDeviceDto
		statusText string
	}
	remoteFailedMsg            struct{ err error }
	remotePairingCodeFailedMsg struct{ err error }
)

// RemoteSettingsPopUp is the pop-up over the remote access of the Daemon: it asks the Daemon, and its text can be
// selected with the mouse.
type RemoteSettingsPopUp struct {
	proxy    IRemoteProxy
	clock    func() time.Time
	show     func(text string, level page.StatusLevelVo) tea.Cmd
	settings *RemoteSettingsDomain
	// selection is the text the Developer is dragging over; nil while there is none.
	selection *screen.TextSelectionDomain
}

// NewRemoteSettingsPopUp starts with nothing loaded; show says something on the bottom line.
func NewRemoteSettingsPopUp(proxy IRemoteProxy, clock func() time.Time, show func(text string, level page.StatusLevelVo) tea.Cmd) *RemoteSettingsPopUp {
	return &RemoteSettingsPopUp{proxy: proxy, clock: clock, show: show, settings: NewRemoteSettingsDomain()}
}

func (p *RemoteSettingsPopUp) Focus() FocusVo { return FocusRemoteSettings }

func (p *RemoteSettingsPopUp) KeyHints() []page.KeyHintVo { return hintsRemoteSettings }

// Load asks for the status and the paired devices.
func (p *RemoteSettingsPopUp) Load() tea.Cmd {
	return page.DaemonCmd(page.ActionTimeout, func(ctx context.Context) tea.Msg {
		status, err := p.proxy.GetRemoteStatus(ctx)
		if err != nil {
			return remoteFailedMsg{err: err}
		}
		devices, err := p.proxy.ListPairedDevices(ctx)
		if err != nil {
			return remoteFailedMsg{err: err}
		}
		return remoteLoadedMsg{status: status, devices: devices}
	})
}

// Refresh asks again, except while a change is in flight, and asks for a new pairing code once the last one expired.
func (p *RemoteSettingsPopUp) Refresh() tea.Cmd {
	var cmds []tea.Cmd
	if !p.settings.IsBusy() {
		cmds = append(cmds, p.Load())
	}
	if p.settings.NeedsCode(p.clock()) {
		cmds = append(cmds, p.requestPairingCode())
	}
	return tea.Batch(cmds...)
}

func (p *RemoteSettingsPopUp) requestPairingCode() tea.Cmd {
	p.settings.BeginCodeRequest()
	return page.DaemonCmd(page.ActionTimeout, func(ctx context.Context) tea.Msg {
		code, err := p.proxy.CreatePairingCode(ctx, 0)
		if err != nil {
			return remotePairingCodeFailedMsg{err: err}
		}
		return remotePairingCodeMsg{code: code}
	})
}

// Update takes over what the Daemon answered.
func (p *RemoteSettingsPopUp) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case remoteFailedMsg:
		p.settings.Fail(msg.err.Error())
		return p.show(msg.err.Error(), page.LevelError)
	case remotePairingCodeFailedMsg:
		p.settings.FailCodeRequest(msg.err.Error())
		return p.show(msg.err.Error(), page.LevelError)
	case remoteLoadedMsg:
		p.settings.ApplySnapshot(msg.status, msg.devices)
		if p.settings.NeedsCode(p.clock()) {
			return p.requestPairingCode()
		}
	case remoteToggledMsg:
		p.settings.ApplyStatus(msg.status)
		if msg.status.Enabled {
			return tea.Batch(p.show("remote access enabled", page.LevelSuccess), p.requestPairingCode())
		}
		return p.show("remote access disabled", page.LevelSuccess)
	case remotePairingCodeMsg:
		p.settings.ApplyPairingCode(msg.code)
	case remoteDevicesUpdatedMsg:
		p.settings.ApplyDevices(msg.devices)
		return p.show(msg.statusText, page.LevelSuccess)
	}
	return nil
}

// HandleKey moves the highlight, copies the address, turns remote access on or off, asks for a new pairing code and
// revokes devices. Nothing is changed while another change is in flight.
func (p *RemoteSettingsPopUp) HandleKey(key tea.KeyPressMsg) (page.PopUpAnswerVo, tea.Cmd) {
	switch pressed := key.String(); pressed {
	case "esc", "R":
		return page.PopUpDismissed, nil
	case "c":
		if label, address, found := p.settings.AddressToCopy(); found {
			return page.PopUpPending, tea.Batch(tea.SetClipboard(address), p.show("copied "+label, page.LevelSuccess))
		}
	case "up", "k":
		p.settings.Move(-1)
	case "down", "j":
		p.settings.Move(1)
	case "space", " ", "enter":
		if !p.settings.IsOnSwitch() || p.settings.IsBusy() {
			return page.PopUpPending, nil
		}
		change, busy := p.proxy.EnableRemote, busyStarting
		if p.settings.Status().Enabled {
			change, busy = p.proxy.DisableRemote, busyStopping
		}
		p.settings.BeginBusy(busy)
		return page.PopUpPending, page.DaemonCmd(remoteToggleTimeout, func(ctx context.Context) tea.Msg {
			status, err := change(ctx)
			if err != nil {
				return remoteFailedMsg{err: err}
			}
			return remoteToggledMsg{status: status}
		})
	case "g", "r":
		if p.settings.Status().Enabled && !p.settings.IsBusy() && !p.settings.IsCodePending() {
			return page.PopUpPending, p.requestPairingCode()
		}
	case "d", "x", "D":
		device, found := p.settings.SelectedDevice()
		if !found || p.settings.IsBusy() {
			return page.PopUpPending, nil
		}
		revoke, busy := func(ctx context.Context) (string, error) {
			return "revoked " + device.DisplayName(), p.proxy.RevokePairedDevice(ctx, device.DeviceID)
		}, busyRevoking
		if pressed == "D" {
			revoke, busy = func(ctx context.Context) (string, error) {
				count, err := p.proxy.RevokeAllPairedDevices(ctx)
				return "revoked " + plural.Count(int(count), "paired device", "paired devices"), err
			}, busyRevokingAll
		}
		p.settings.BeginBusy(busy)
		return page.PopUpPending, page.DaemonCmd(page.ActionTimeout, func(ctx context.Context) tea.Msg {
			revoked, err := revoke(ctx)
			if err != nil {
				return remoteFailedMsg{err: err}
			}
			devices, err := p.proxy.ListPairedDevices(ctx)
			if err != nil {
				return remoteFailedMsg{err: err}
			}
			return remoteDevicesUpdatedMsg{devices: devices, statusText: revoked}
		})
	}
	return page.PopUpPending, nil
}

// HandleMousePress starts selecting text when the left button goes down inside the borders; a press anywhere else
// selects nothing.
func (p *RemoteSettingsPopUp) HandleMousePress(press tea.MouseClickMsg, width, height int) tea.Cmd {
	p.selection = nil
	pane := p.pane(width, height)
	x, y := canvas.PlacementOf(pane, width, height, canvas.Centred)
	area := canvas.RectVo{X: x + 1, Y: y + 1, Width: max(ansi.StringWidth(pane[0])-2, 0), Height: max(len(pane)-2, 0)}
	if press.Button == tea.MouseLeft && area.Contains(press.X, press.Y) {
		p.selection = screen.NewTextSelectionDomain(NewPaneTextVo(pane), area, press.X, press.Y)
	}
	return nil
}

// HandleMouseMotion moves the head of the selection under the pointer.
func (p *RemoteSettingsPopUp) HandleMouseMotion(motion tea.MouseMotionMsg) tea.Cmd {
	if p.selection != nil {
		p.selection.Drag(motion.X, motion.Y)
	}
	return nil
}

// HandleMouseRelease ends the drag: the selected text goes to the clipboard, and the selection is gone.
func (p *RemoteSettingsPopUp) HandleMouseRelease(tea.MouseReleaseMsg) tea.Cmd {
	selection := p.selection
	p.selection = nil
	if selection == nil {
		return nil
	}
	return selection.Copy()
}

// View draws the settings with the selection over the rows inside the borders.
func (p *RemoteSettingsPopUp) View(width, height int) []string {
	pane := p.pane(width, height)
	if p.selection == nil {
		return pane
	}
	paneWidth := ansi.StringWidth(pane[0])
	painted := slices.Clone(pane)
	for index, row := range p.selection.Highlight(paneInnerRows(pane)) {
		line := pane[index+1]
		painted[index+1] = ansi.Cut(line, 0, 1) + row + ansi.Cut(line, paneWidth-1, paneWidth)
	}
	return painted
}

// pane draws the settings for a page of the given height; the QR code of the pairing URI is part of them only when the
// whole pop-up still fits that height.
func (p *RemoteSettingsPopUp) pane(width, height int) []string {
	boxWidth := min(widestRemoteSettings, max(width-2, 24))
	inner := max(boxWidth-2, 1)
	above := slices.Concat([]string{p.settings.SwitchLine(inner), ""}, p.settings.AddressLines(p.clock()))
	below := slices.Concat(p.settings.NoticeLines(), p.settings.DeviceLines(inner), []string{"", " " + renderHints(hintsRemoteSettings, canvas.StyleTextBold)})
	var code []string
	if uri := p.settings.PairingURI(); uri != "" {
		code = []string{"", " " + canvas.StyleMuted.Render("QR code unavailable")}
		if qr, err := NewQRCodeVo(uri); err == nil {
			code = qr.PopUpLines(len(above)+len(below), inner, height)
		}
	}
	return canvas.PopUp("Remote access (Tailscale)", slices.Concat(above, code, below), boxWidth)
}
