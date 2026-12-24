package tui

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func TestRemoteSettingsDomain_NavigationAndCountdown(t *testing.T) {
	now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)

	t.Run("moves cleanly between toggle switch and paired devices", func(t *testing.T) {
		domain := NewRemoteSettingsDomain()
		domain.ApplySnapshot(
			window.RemoteStatusDto{Enabled: true, Endpoint: "http://cajex.tailnet.ts.net:41643"},
			[]window.PairedDeviceDto{
				{DeviceID: "dev-1", Name: "James iPhone", Platform: "ios"},
				{DeviceID: "dev-2", Name: "Work iPad", Platform: "ipados"},
			},
		)

		assert.True(t, domain.IsOnSwitch())
		domain.Move(-1)
		assert.True(t, domain.IsOnSwitch(), "moving up from toggle stays on toggle")

		domain.Move(1)
		assert.False(t, domain.IsOnSwitch())
		assert.Equal(t, 0, domain.DeviceCursor())

		domain.Move(1)
		assert.Equal(t, 1, domain.DeviceCursor())
		selected, ok := domain.SelectedDevice()
		assert.True(t, ok)
		assert.Equal(t, "dev-2", selected.DeviceID)

		domain.Move(1)
		assert.Equal(t, 1, domain.DeviceCursor(), "clamps at last device")

		domain.Move(-1)
		assert.Equal(t, 0, domain.DeviceCursor())

		domain.Move(-1)
		assert.True(t, domain.IsOnSwitch(), "moving up from first device returns to toggle")

		domain.ApplyDevices(nil)
		assert.True(t, domain.IsOnSwitch())
		_, ok = domain.SelectedDevice()
		assert.False(t, ok)
	})

	t.Run("tracks pairing code countdown and expiration", func(t *testing.T) {
		domain := NewRemoteSettingsDomain()
		domain.ApplySnapshot(window.RemoteStatusDto{Enabled: true}, nil)
		assert.True(t, domain.NeedsCode(now))

		domain.ApplyPairingCode(window.PairingCodeDto{
			Code:               "482-915",
			ExpiresAtUnixMilli: now.Add(4*time.Minute + 52*time.Second).UnixMilli(),
		})
		assert.False(t, domain.NeedsCode(now))
		assert.Equal(t, "expires in 4m 52s", domain.CountdownText(now))
		assert.Equal(t, "expires in 42s", domain.CountdownText(now.Add(4*time.Minute+10*time.Second)))
		assert.True(t, domain.NeedsCode(now.Add(5*time.Minute)))
		assert.Equal(t, "regenerating…", domain.CountdownText(now.Add(5*time.Minute)))

		domain.ApplyStatus(window.RemoteStatusDto{Enabled: false})
		_, hasCode := domain.PairingCode()
		assert.False(t, hasCode)
		assert.False(t, domain.NeedsCode(now))
	})
}

func TestModel_RemoteSettingsPopup(t *testing.T) {
	t.Run("opens with R, toggles ON with Space, mints 6-digit code with live countdown, regenerates, and closes with Esc", func(t *testing.T) {
		now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
		current := now
		h := newHarness(t, func(cfg *Config) {
			cfg.Clock = func() time.Time { return current }
		})
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{Enabled: false}, nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{}, nil).Once()

		h.press("R")

		assert.Contains(t, h.screen(), "Remote access (Tailscale)")
		assert.Contains(t, h.screen(), "[ OFF ]")
		assert.Contains(t, h.screen(), "No paired devices")
		assert.Contains(t, h.bottomLine(), "space/enter toggle")

		// Toggle ON with Space: starts remote listener and automatically mints a 6-digit pairing code.
		h.remote.On("EnableRemote", mock.Anything).Return(window.RemoteStatusDto{
			Enabled:      true,
			Hostname:     "cajex",
			MagicDNSName: "cajex.tailnet.ts.net",
			Endpoint:     "http://cajex.tailnet.ts.net:41643",
		}, nil).Once()
		h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{
			Code:               "482-915",
			ExpiresAtUnixMilli: now.Add(4*time.Minute + 52*time.Second).UnixMilli(),
			Endpoint:           "http://cajex.tailnet.ts.net:41643",
		}, nil).Once()

		h.press("space")

		assert.Contains(t, h.screen(), "[ ON ]")
		assert.Contains(t, h.screen(), "http://cajex.tailnet.ts.net:41643")
		assert.Contains(t, h.screen(), "482-915")
		assert.Contains(t, h.screen(), "expires in 4m 52s")

		// Regenerate on demand with g.
		h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{
			Code:               "193-604",
			ExpiresAtUnixMilli: now.Add(5 * time.Minute).UnixMilli(),
		}, nil).Once()

		h.press("g")

		assert.Contains(t, h.screen(), "193-604")
		assert.Contains(t, h.screen(), "expires in 5m 00s")

		// Advance clock past expiration and trigger tick: code regenerates automatically.
		current = now.Add(6 * time.Minute)
		h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{
			Enabled:  true,
			Endpoint: "http://cajex.tailnet.ts.net:41643",
		}, nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{}, nil).Once()
		h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{
			Code:               "777-222",
			ExpiresAtUnixMilli: current.Add(5 * time.Minute).UnixMilli(),
		}, nil).Once()

		_, cmd := h.model.Update(tickMsg{})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "777-222")

		// Toggle OFF with Enter on toggle.
		h.remote.On("DisableRemote", mock.Anything).Return(window.RemoteStatusDto{Enabled: false}, nil).Once()

		h.press("enter")

		assert.Contains(t, h.screen(), "[ OFF ]")
		assert.NotContains(t, h.screen(), "777-222")

		// Esc closes the pop-up.
		h.press("esc")
		assert.NotContains(t, h.screen(), "Remote access (Tailscale)")
		h.remote.AssertExpectations(t)
	})

	t.Run("opens via Command Palette, sanitizes AuthURL and device metadata, navigates and revokes devices", func(t *testing.T) {
		now := time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC)
		h := newHarness(t, func(cfg *Config) {
			cfg.Clock = func() time.Time { return now }
		})
		h.show(alphaWith(liveAgent("r", "", 1)))

		dev1 := window.PairedDeviceDto{
			DeviceID: "dev-1", Name: "James \x1b[2JiPhone", Platform: "ios",
			PairedAtUnixMilli: now.Add(-time.Hour).UnixMilli(), LastSeenAtUnixMilli: now.Add(-5 * time.Minute).UnixMilli(),
		}
		dev2 := window.PairedDeviceDto{
			DeviceID: "dev-2", Name: "Studio iPad", Platform: "ipados",
			PairedAtUnixMilli: now.Add(-2 * time.Hour).UnixMilli(), LastSeenAtUnixMilli: now.Add(-2 * time.Hour).UnixMilli(),
		}

		h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{
			Enabled: true,
			AuthURL: "https://login.tailscale.com/a/abc\x1b[31m123",
		}, nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{dev1, dev2}, nil).Once()
		h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{
			Code:               "501-889",
			ExpiresAtUnixMilli: now.Add(5 * time.Minute).UnixMilli(),
		}, nil).Once()

		// Open from Command Palette ("remote access").
		h.press("ctrl+k")
		h.typeText("remote access")
		h.press("enter")

		assert.Contains(t, h.screen(), "Remote access (Tailscale)")
		assert.Contains(t, h.screen(), "https://login.tailscale.com/a/abc123")
		assert.NotContains(t, h.raw(), "\x1b[2J", "device name escape sequences must be stripped")
		assert.Contains(t, h.screen(), "James iPhone")
		assert.Contains(t, h.screen(), "Studio iPad")
		assert.Contains(t, h.screen(), "501-889")

		// Navigate down to second device (j -> dev1, j -> dev2) and revoke it with d.
		h.remote.On("RevokePairedDevice", mock.Anything, "dev-2").Return(nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{dev1}, nil).Once()

		h.press("j", "j", "d")

		assert.Contains(t, h.screen(), "PAIRED DEVICES (1)")
		assert.Contains(t, h.bottomLine(), "revoked Studio iPad")
		popupLines := h.lines()[:len(h.lines())-1]
		assert.NotContains(t, popupLines, "Studio iPad")
		for _, line := range popupLines {
			assert.NotContains(t, line, "Studio iPad")
		}
		assert.Contains(t, h.screen(), "James iPhone")

		// Revoke all remaining devices with D.
		h.remote.On("RevokeAllPairedDevices", mock.Anything).Return(uint32(1), nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{}, nil).Once()

		h.press("D")

		assert.Contains(t, h.screen(), "No paired devices")
		assert.Contains(t, h.bottomLine(), "revoked 1 paired device ·")
		h.remote.AssertExpectations(t)
	})

	t.Run("R is forwarded to the agent while in Typing mode instead of opening Remote Settings", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.press("enter", "R")

		assert.NotContains(t, h.screen(), "Remote access (Tailscale)")
		assert.Contains(t, h.input.of("r"), "R")
	})

	t.Run("shows clear error notice when EnableRemote fails", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))

		h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{Enabled: false}, nil).Once()
		h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{}, nil).Once()
		h.remote.On("EnableRemote", mock.Anything).Return(window.RemoteStatusDto{}, errors.New("tsnet failed to start")).Once()

		h.press("R", "space")

		assert.Contains(t, h.screen(), "tsnet failed to start")
		assert.Contains(t, h.screen(), "[ OFF ]")
		h.remote.AssertExpectations(t)
	})
}
