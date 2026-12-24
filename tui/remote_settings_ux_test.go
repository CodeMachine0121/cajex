package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

const (
	readyEndpoint = "http://cajex.tailnet.ts.net:41643"
	loginURL      = "https://login.tailscale.com/a/abc123"
)

// openRemote opens the Remote Settings pop-up on a Daemon that answers with status and, when it is on, mints code.
func openRemote(h harness, status window.RemoteStatusDto, code window.PairingCodeDto) {
	h.t.Helper()
	h.remote.On("GetRemoteStatus", mock.Anything).Return(status, nil).Maybe()
	h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{}, nil).Maybe()
	h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(code, nil).Maybe()
	h.press("R")
	require.Contains(h.t, h.screen(), "Remote Access (Tailscale)")
}

func readyRemote(h harness) {
	h.t.Helper()
	openRemote(h,
		window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint},
		window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()},
	)
}

// pressed runs a key and what it produced, and returns the messages the key's commands made.
func (h harness) pressed(name string) []tea.Msg {
	h.t.Helper()
	_, cmd := h.model.Update(tuitest.Key(name))
	msgs := tuitest.MessagesOf(cmd)
	for _, msg := range msgs {
		h.model.Update(msg)
	}
	return msgs
}

func TestRemoteSettingsPopup_MouseSelection(t *testing.T) {
	t.Run("Success: a drag over the endpoint highlights it and the release copies it", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)
		start := h.at(readyEndpoint, 0)

		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 11, Y: start.Row})
		assert.Contains(t, h.raw(), canvas.StyleSelection.Render("http://cajex"), "the dragged text is highlighted")
		assert.Contains(t, h.screen(), "Remote Access (Tailscale)", "the pop-up stays open")
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + len(readyEndpoint) - 1, Y: start.Row})
		_, cmd := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + len(readyEndpoint) - 1, Y: start.Row})
		msgs := tuitest.MessagesOf(cmd)
		for _, msg := range msgs {
			h.model.Update(msg)
		}

		copied, found := tuitest.ClipboardOf(msgs)
		assert.True(t, found)
		assert.Equal(t, readyEndpoint, copied)
		assert.Contains(t, h.bottomLine(), "copied 33 characters")
		assert.NotContains(t, h.raw(), canvas.StyleSelection.Render("http://cajex"), "the highlight is gone after the copy")
	})
	t.Run("Success: a drag over several rows copies the rows without the border", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)
		start, end := h.at("Endpoint", 0), h.at("482-915", 6)

		copied, found := tuitest.ClipboardOf(h.drag(0, start, end))

		assert.True(t, found)
		lines := strings.Split(copied, "\n")
		require.GreaterOrEqual(t, len(lines), 2, copied)
		assert.Equal(t, "Endpoint  "+readyEndpoint, strings.TrimSpace(lines[0]))
		assert.NotContains(t, copied, "│")
		assert.Contains(t, copied, "Pair Code 482-915")
	})
	t.Run("Edge: a click without a drag copies nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)

		msgs := h.drag(0, h.at(readyEndpoint, 3))

		_, found := tuitest.ClipboardOf(msgs)
		assert.False(t, found)
		assert.NotContains(t, h.bottomLine(), "copied")
	})
	t.Run("Edge: esc clears a selection in progress and the release copies nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)
		start := h.at(readyEndpoint, 0)
		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 11, Y: start.Row})
		require.Contains(t, h.raw(), canvas.StyleSelection.Render("http://cajex"))

		h.press("esc")
		_, cmd := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 11, Y: start.Row})

		assert.NotContains(t, h.screen(), "Remote Access (Tailscale)")
		_, found := tuitest.ClipboardOf(tuitest.MessagesOf(cmd))
		assert.False(t, found)
		h.press("R")
		assert.NotContains(t, h.raw(), canvas.StyleSelection.Render("http://cajex"), "a reopened pop-up starts with nothing selected")
	})
	t.Run("Edge: the page under the pop-up gets no press, motion or release", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		start := h.at("hello", 0)
		h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
		h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 2, Y: start.Row})
		readyRemote(h)

		// The tile holds a selection from before the pop-up opened; the pop-up swallows what would extend and end it.
		_, moved := h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})
		_, released := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})

		assert.Nil(t, moved)
		_, found := tuitest.ClipboardOf(tuitest.MessagesOf(released))
		assert.False(t, found, "the release must not copy the page's text")
		assert.NotContains(t, h.raw(), canvas.StyleSelection.Render("hello"))
	})
	t.Run("Edge: a press on the page outside the pop-up selects nothing", func(t *testing.T) {
		h := agentsWindow(t, "hello world", "beta output")
		start := h.at("hello", 0)
		readyRemote(h)

		msgs := h.drag(0, start, tuitest.Cell(start.Column+4, start.Row))

		_, found := tuitest.ClipboardOf(msgs)
		assert.False(t, found)
	})
}

func TestRemoteSettingsPopup_CopyKey(t *testing.T) {
	t.Run("Success: c copies the endpoint and the bottom line says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)

		msgs := h.pressed("c")

		copied, found := tuitest.ClipboardOf(msgs)
		assert.True(t, found)
		assert.Equal(t, readyEndpoint, copied)
		assert.Contains(t, h.bottomLine(), "copied endpoint")
		assert.Contains(t, h.bottomLine(), "c copy url")
	})
	t.Run("Success: c copies the login URL while the Tailscale login is awaited", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		openRemote(h,
			window.RemoteStatusDto{Enabled: true, AuthURL: loginURL},
			window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()},
		)

		msgs := h.pressed("c")

		copied, found := tuitest.ClipboardOf(msgs)
		assert.True(t, found)
		assert.Equal(t, loginURL, copied)
		assert.Contains(t, h.bottomLine(), "copied login URL")
	})
	t.Run("Edge: c copies nothing while remote access is off", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		openRemote(h, window.RemoteStatusDto{Enabled: false}, window.PairingCodeDto{})

		msgs := h.pressed("c")

		_, found := tuitest.ClipboardOf(msgs)
		assert.False(t, found)
	})
}

func TestRemoteSettingsPopup_QRCode(t *testing.T) {
	const payload = "cajex://pair?code=482-915&endpoint=http%3A%2F%2Fcajex.tailnet.ts.net%3A41643"
	hasQR := func(h harness) bool {
		raw := h.raw()
		return strings.Contains(raw, "█") || strings.Contains(raw, "▀") || strings.Contains(raw, "▄")
	}

	t.Run("Success: the endpoint is shown as a QR code of the pairing URI", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)

		assert.Equal(t, payload, h.model.popUp.(*RemoteSettingsPopUp).settings.PairingURI())
		expected, err := NewQRCodeVo(payload)
		require.NoError(t, err)
		for _, row := range expected.Lines() {
			assert.Contains(t, h.raw(), row)
		}
		assert.NotContains(t, h.screen(), "enlarge terminal")
	})
	t.Run("Success: the code carries the live endpoint even when the pairing code was minted without one", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		openRemote(h,
			window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint},
			window.PairingCodeDto{Code: "482-915", Endpoint: "", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()},
		)

		assert.Equal(t, payload, h.model.popUp.(*RemoteSettingsPopUp).settings.PairingURI())
		assert.True(t, hasQR(h))
	})
	t.Run("Edge: without a pairing code yet the code carries the endpoint alone", func(t *testing.T) {
		domain := NewRemoteSettingsDomain()
		domain.ApplySnapshot(window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint}, nil)

		assert.Equal(t, readyEndpoint, domain.PairingURI())
	})
	t.Run("Edge: no QR code while remote access is off", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		openRemote(h, window.RemoteStatusDto{Enabled: false}, window.PairingCodeDto{})

		assert.False(t, hasQR(h))
		assert.NotContains(t, h.screen(), "enlarge terminal")
		assert.Empty(t, h.model.popUp.(*RemoteSettingsPopUp).settings.PairingURI())
	})
	t.Run("Edge: no QR code while only the login URL is known", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		openRemote(h,
			window.RemoteStatusDto{Enabled: true, AuthURL: loginURL},
			window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()},
		)

		assert.False(t, hasQR(h))
		assert.NotContains(t, h.screen(), "enlarge terminal")
		assert.Empty(t, h.model.popUp.(*RemoteSettingsPopUp).settings.PairingURI())
	})
	t.Run("Edge: a terminal too short for the code shows a hint and keeps the pop-up whole", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith(liveAgent("r", "", 1)))
		readyRemote(h)

		h.resize(100, 24)

		assert.False(t, hasQR(h))
		assert.Contains(t, h.screen(), "enlarge terminal to show QR code")
		assert.Contains(t, h.screen(), "Remote Access (Tailscale)")
		assert.Contains(t, h.screen(), readyEndpoint)
		assert.Contains(t, h.screen(), "esc close")

		h.resize(160, 46)
		assert.True(t, hasQR(h), "a taller terminal brings the code back")
	})
}
