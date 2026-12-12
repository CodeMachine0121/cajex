package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// Messages carrying asynchronous RemoteService results back to the frame.
type (
	remoteLoadedMsg struct {
		status  window.RemoteStatusDto
		devices []window.PairedDeviceDto
		err     error
	}
	remoteToggledMsg struct {
		status window.RemoteStatusDto
		err    error
	}
	remotePairingCodeMsg struct {
		code window.PairingCodeDto
		err  error
	}
	remoteDevicesUpdatedMsg struct {
		devices    []window.PairedDeviceDto
		statusText string
		err        error
	}
)

func (m *Model) openRemoteSettings() tea.Cmd {
	m.remoteSelection = nil
	if m.overlay == overlayRemoteSettings {
		m.overlay = overlayNone
		return nil
	}
	m.overlay = overlayRemoteSettings
	m.remoteSettings = NewRemoteSettingsDomain()
	return tea.Batch(m.loadRemoteSettings(), m.scheduleTick())
}

func (m *Model) handleRemoteSettingsKey(key string) tea.Cmd {
	if m.remoteSettings == nil {
		m.overlay = overlayNone
		return nil
	}
	switch key {
	case "esc", "R":
		m.overlay = overlayNone
		m.remoteSelection = nil
	case "c":
		if label, address, ok := m.remoteSettings.ActiveURL(); ok {
			return tea.Batch(tea.SetClipboard(address), m.setStatus("copied "+label, page.LevelSuccess))
		}
	case "up", "k":
		m.remoteSettings.Move(-1)
	case "down", "j":
		m.remoteSettings.Move(1)
	case "space", " ", "enter":
		if m.remoteSettings.OnToggle() && !m.remoteSettings.Busy() {
			return m.toggleRemote(!m.remoteSettings.Status().Enabled)
		}
	case "g", "r":
		if m.remoteSettings.Status().Enabled && !m.remoteSettings.Busy() && !m.remoteSettings.CodePending() {
			return m.requestPairingCode()
		}
	case "d", "x":
		if !m.remoteSettings.Busy() {
			if device, ok := m.remoteSettings.SelectedDevice(); ok {
				return m.revokePairedDevice(device)
			}
		}
	case "D":
		if !m.remoteSettings.Busy() && len(m.remoteSettings.Devices()) > 0 {
			return m.revokeAllPairedDevices()
		}
	}
	return nil
}

func (m *Model) loadRemoteSettings() tea.Cmd {
	remoteProxy := m.cfg.RemoteProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		status, err := remoteProxy.GetRemoteStatus(ctx)
		if err != nil {
			return remoteLoadedMsg{err: err}
		}
		devices, err := remoteProxy.ListPairedDevices(ctx)
		if err != nil {
			return remoteLoadedMsg{err: err}
		}
		return remoteLoadedMsg{status: status, devices: devices}
	}
}

func (m *Model) toggleRemote(enable bool) tea.Cmd {
	label := "stopping…"
	if enable {
		label = "starting…"
	}
	m.remoteSettings.BeginBusy(label)
	remoteProxy := m.cfg.RemoteProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), remoteToggleTimeout)
		defer cancel()
		var (
			status window.RemoteStatusDto
			err    error
		)
		if enable {
			status, err = remoteProxy.EnableRemote(ctx)
		} else {
			status, err = remoteProxy.DisableRemote(ctx)
		}
		return remoteToggledMsg{status: status, err: err}
	}
}

func (m *Model) requestPairingCode() tea.Cmd {
	m.remoteSettings.BeginCodeRequest()
	remoteProxy := m.cfg.RemoteProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		code, err := remoteProxy.CreatePairingCode(ctx, 0)
		return remotePairingCodeMsg{code: code, err: err}
	}
}

func (m *Model) revokePairedDevice(device window.PairedDeviceDto) tea.Cmd {
	m.remoteSettings.BeginBusy("revoking…")
	remoteProxy := m.cfg.RemoteProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		if err := remoteProxy.RevokePairedDevice(ctx, device.DeviceID); err != nil {
			return remoteDevicesUpdatedMsg{err: err}
		}
		devices, err := remoteProxy.ListPairedDevices(ctx)
		if err != nil {
			return remoteDevicesUpdatedMsg{err: err}
		}
		return remoteDevicesUpdatedMsg{
			devices:    devices,
			statusText: "revoked " + device.DisplayName(),
		}
	}
}

func (m *Model) revokeAllPairedDevices() tea.Cmd {
	m.remoteSettings.BeginBusy("revoking all…")
	remoteProxy := m.cfg.RemoteProxy
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), page.ActionTimeout)
		defer cancel()
		count, err := remoteProxy.RevokeAllPairedDevices(ctx)
		if err != nil {
			return remoteDevicesUpdatedMsg{err: err}
		}
		devices, err := remoteProxy.ListPairedDevices(ctx)
		if err != nil {
			return remoteDevicesUpdatedMsg{err: err}
		}
		return remoteDevicesUpdatedMsg{
			devices:    devices,
			statusText: fmt.Sprintf("revoked %d paired device(s)", count),
		}
	}
}
