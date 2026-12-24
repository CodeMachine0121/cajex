package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// pressUnrun presses a key and returns the command it produced without running it: a question still on its way.
func (h harness) pressUnrun(key tea.KeyPressMsg) tea.Cmd {
	_, cmd := h.model.Update(key)
	return cmd
}

const (
	remoteTitle = "Remote Access (Tailscale)"
	keysTitle   = "AGENTS PAGE"
)

func TestPopUps_OneOpensAnother(t *testing.T) {
	tests := []struct {
		name     string
		open     func(h harness)
		expected string
		gone     string
	}{
		{name: "the palette opens the key list", open: func(h harness) { h.runFromPalette("show keys") }, expected: keysTitle, gone: paletteTitle},
		{name: "the palette opens the project switcher", open: func(h harness) { h.runFromPalette("switch project") }, expected: "find a project", gone: paletteTitle},
		{name: "the switcher opens Add project", open: func(h harness) { h.press("ctrl+p", "down", "enter") }, expected: "path to a git repository", gone: "find a project"},
		{name: "the switcher opens Delete project", open: func(h harness) {
			h.press("ctrl+p")
			settle(h.model, h.pressUnrun(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}))
		}, expected: "Delete project alpha?", gone: "find a project"},
		{name: "the key list opens the palette", open: func(h harness) { h.press("?", "ctrl+k") }, expected: paletteTitle, gone: keysTitle},
		{name: "the messages open the key list", open: func(h harness) { h.press("v", "?") }, expected: keysTitle, gone: "Messages ·"},
	}

	for _, tt := range tests {
		t.Run(tt.name+", and esc closes it", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{}, nil).Maybe()

			tt.open(h)

			assert.Contains(t, h.screen(), tt.expected)
			assert.NotContains(t, h.screen(), tt.gone)
			h.press("esc")
			assert.NotContains(t, h.screen(), tt.expected)
		})
	}
}

func TestPopUps_TheirOwnKeyClosesThem(t *testing.T) {
	for key, title := range map[string]string{"?": keysTitle, "R": remoteTitle, "v": "Messages ·"} {
		t.Run(key+" opens and closes it", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{}, nil).Maybe()
			h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{}, nil).Maybe()
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), nil).Maybe()

			h.press(key)
			require.Contains(t, h.screen(), title)
			h.press(key)

			assert.NotContains(t, h.screen(), title)
		})
	}

	for id, title := range map[string]string{page.ActionShowKeys: keysTitle, page.ActionRemoteSettings: remoteTitle, page.ActionShowMessages: "Messages ·"} {
		t.Run(id+" asked for twice closes it", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{}, nil).Maybe()
			h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{}, nil).Maybe()
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), nil).Maybe()

			settle(h.model, page.FrameCmd(id))
			require.Contains(t, h.screen(), title)
			settle(h.model, page.FrameCmd(id))

			assert.NotContains(t, h.screen(), title)
		})
	}
}

// messagesWindow shows the Messages View of project alpha with these messages.
func messagesWindow(t *testing.T, messages ...window.MessageDto) harness {
	t.Helper()
	h := newHarness(t)
	h.show(alphaWith(liveAgent("a", "", 1), liveAgent("b", "", 2)))
	h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)
	h.press("v")
	return h
}

// highlighted is the row of the window that has the cursor mark.
func (h harness) highlighted() string {
	for _, line := range h.lines() {
		if _, row, found := strings.Cut(line, "▌"); found {
			return strings.TrimRight(row, " │")
		}
	}
	return ""
}

func TestMessagesView_Highlight(t *testing.T) {
	messages := []window.MessageDto{
		{SenderName: "one", RecipientName: "b", RecipientAgentID: "b", Body: "x"},
		{SenderName: "two", SenderAgentID: "a", RecipientName: "b", RecipientAgentID: "b", Body: "x"},
		{SenderName: "three", RecipientName: "nobody", Body: "x"},
	}
	tests := []struct {
		name     string
		keys     []string
		expected string
	}{
		{name: "the newest message is highlighted first", expected: "three"},
		{name: "up goes to the one before", keys: []string{"up"}, expected: "two"},
		{name: "k and j move too", keys: []string{"k", "k", "j"}, expected: "two"},
		{name: "it stops at the first", keys: []string{"up", "up", "up", "up"}, expected: "one"},
		{name: "it stops at the last", keys: []string{"up", "down", "down", "down"}, expected: "three"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := messagesWindow(t, messages...)

			h.press(tt.keys...)

			assert.Contains(t, h.highlighted(), tt.expected+" → ")
		})
	}

	t.Run("a highlighted message off the screen is scrolled to", func(t *testing.T) {
		t.Parallel()
		many := make([]window.MessageDto, 0, 40)
		for _, tag := range strings.Split(taggedOutput("sender", 40), "\r\n") {
			many = append(many, window.MessageDto{SenderName: tag, RecipientName: "b", Body: "x"})
		}
		h := messagesWindow(t, many...)
		require.NotContains(t, h.screen(), "sender-10.")

		for range 30 {
			h.model.Update(tuitest.Key("up"))
		}

		assert.Contains(t, h.highlighted(), "sender-10.")
	})
	t.Run("the newest is highlighted also when a refresh asked for before the view opened answers first", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.show(alphaWith())
		h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)
		_, onItsWay := h.model.Update(page.FrameActionMsg{ID: page.ActionRefresh})

		h.press("v")
		settle(h.model, onItsWay)

		assert.Contains(t, h.highlighted(), "three → ")
	})
}

func TestMessagesView_GoToAgent(t *testing.T) {
	tests := []struct {
		name     string
		message  window.MessageDto
		expected string
	}{
		{name: "enter shows the sender", message: window.MessageDto{SenderAgentID: "b", RecipientAgentID: "a", Body: "x"}, expected: "b"},
		{name: "without a sender it shows the recipient", message: window.MessageDto{RecipientAgentID: "b", Body: "x"}, expected: "b"},
		{name: "without either the view just closes", message: window.MessageDto{Body: "x"}, expected: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := messagesWindow(t, tt.message)

			h.press("enter")

			assert.NotContains(t, h.screen(), "Messages ·")
			h.press("enter")
			assert.Contains(t, h.bottomLine(), "Every key goes to "+tt.expected+".")
		})
	}
}

func TestRemoteSettingsPopup_LateAnswers(t *testing.T) {
	on := window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint}
	code := window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()}
	device := window.PairedDeviceDto{DeviceID: "d1", Name: "phone"}
	// asked opens the pop-up on this status, presses the keys and leaves the last answer on its way.
	asked := func(h harness, status window.RemoteStatusDto, keys ...string) tea.Cmd {
		openRemote(h, status, code)
		for _, key := range keys[:len(keys)-1] {
			h.press(key)
		}
		return h.pressUnrun(tuitest.Key(keys[len(keys)-1]))
	}
	tests := []struct {
		name string
		ask  func(h harness) tea.Cmd
		// said is what the bottom line says when the answer reaches an open pop-up; shown what the pop-up shows.
		said, shown string
	}{
		{name: "status", shown: "[ ON ]", ask: func(h harness) tea.Cmd {
			h.remote.On("GetRemoteStatus", mock.Anything).Return(on, nil).Maybe()
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{device}, nil).Maybe()
			h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(code, nil).Maybe()
			return h.pressUnrun(tuitest.Key("R"))
		}},
		{name: "toggle", said: "remote access enabled", shown: "[ ON ]", ask: func(h harness) tea.Cmd {
			h.remote.On("EnableRemote", mock.Anything).Return(on, nil).Maybe()
			return asked(h, window.RemoteStatusDto{}, "space")
		}},
		{name: "pairing code", shown: "193-604", ask: func(h harness) tea.Cmd {
			h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(code, nil).Once()
			h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{Code: "193-604", ExpiresAtUnixMilli: code.ExpiresAtUnixMilli}, nil).Once()
			return asked(h, on, "g")
		}},
		{name: "revoke", said: "revoked phone", shown: "PAIRED DEVICES (0)", ask: func(h harness) tea.Cmd {
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{device}, nil).Once()
			h.remote.On("RevokePairedDevice", mock.Anything, "d1").Return(nil).Maybe()
			return asked(h, on, "j", "d")
		}},
	}

	for _, tt := range tests {
		t.Run("the answer to "+tt.name+" does nothing once the pop-up is closed", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			answer := tt.ask(h)
			h.press("esc")
			before := h.raw()

			for _, msg := range tuitest.MessagesOf(answer) {
				_, cmd := h.model.Update(msg)
				assert.Empty(t, tuitest.MessagesOf(cmd))
			}

			assert.Equal(t, before, h.raw())
		})
		t.Run("the answer to "+tt.name+" reaches the pop-up opened since", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			answer := tt.ask(h)
			h.press("esc")
			h.pressUnrun(tuitest.Key("R"))

			for _, msg := range tuitest.MessagesOf(answer) {
				h.model.Update(msg)
			}

			assert.Contains(t, h.bottomLine(), tt.said)
			if tt.name != "pairing code" { // a pop-up that does not know the status yet shows no code
				assert.Contains(t, h.screen(), tt.shown)
			}
		})
	}
}

func TestRemoteSettingsPopup_Refusals(t *testing.T) {
	refused := errors.New("the tailnet said no")
	on := window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint}
	device := window.PairedDeviceDto{DeviceID: "d1", Name: "phone"}
	tests := []struct {
		name  string
		setup func(remote *MockRemoteProxy)
		keys  []string
	}{
		{name: "the status", setup: func(remote *MockRemoteProxy) {
			remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{}, refused)
		}},
		{name: "the devices", setup: func(remote *MockRemoteProxy) {
			remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), refused)
		}},
		{name: "a pairing code", setup: func(remote *MockRemoteProxy) {
			remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{}, refused)
		}},
		{name: "turning it off", keys: []string{"space"}, setup: func(remote *MockRemoteProxy) {
			remote.On("DisableRemote", mock.Anything).Return(window.RemoteStatusDto{}, refused)
		}},
		{name: "revoking a device", keys: []string{"j", "x"}, setup: func(remote *MockRemoteProxy) {
			remote.On("RevokePairedDevice", mock.Anything, "d1").Return(refused)
		}},
		{name: "revoking all", keys: []string{"D"}, setup: func(remote *MockRemoteProxy) {
			remote.On("RevokeAllPairedDevices", mock.Anything).Return(uint32(0), refused)
		}},
		{name: "the devices after revoking one", keys: []string{"j", "x"}, setup: func(remote *MockRemoteProxy) {
			remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{device}, nil).Once()
			remote.On("RevokePairedDevice", mock.Anything, "d1").Return(nil)
			remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), refused)
		}},
		{name: "the devices after revoking all", keys: []string{"D"}, setup: func(remote *MockRemoteProxy) {
			remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{device}, nil).Once()
			remote.On("RevokeAllPairedDevices", mock.Anything).Return(uint32(1), nil)
			remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), refused)
		}},
	}
	for _, tt := range tests {
		t.Run("Fail: "+tt.name+" is refused, and the pop-up and the bottom line say why", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			tt.setup(h.remote)
			h.remote.On("GetRemoteStatus", mock.Anything).Return(on, nil).Maybe()
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto{device}, nil).Maybe()
			h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(window.PairingCodeDto{Code: "1", ExpiresAtUnixMilli: openedAt.Add(time.Minute).UnixMilli()}, nil).Maybe()

			h.press("R")
			h.press(tt.keys...)

			assert.Contains(t, h.bottomLine(), "✗ the tailnet said no")
			assert.Equal(t, 2, strings.Count(h.screen(), "✗ the tailnet said no"))
		})
	}
}

func TestRemovalPrompt_BeforeTheWindowKnowsItsSize(t *testing.T) {
	t.Parallel()
	h, read := newRemovalHarness(t)
	h.resize(0, 0)
	h.show(alphaWaiting(removalOf("r1")))
	read()

	h.press("y")

	assert.Contains(t, h.bottomLine(), "the window is too small to show what is removed")
	h.daemon.AssertNotCalled(t, "AnswerRemoval", mock.Anything, mock.Anything, mock.Anything)
}

func TestPopUps_ADragStartedBeforeOneOpenedGoesOnOnThePage(t *testing.T) {
	t.Parallel()
	h := agentsWindow(t, "hello world", "beta output")
	start := h.at("hello", 0)
	h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
	h.press("ctrl+k")

	h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})
	_, released := h.model.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: start.Column + 4, Y: start.Row})

	copied, found := tuitest.ClipboardOf(tuitest.MessagesOf(released))
	assert.True(t, found)
	assert.Equal(t, "hello", copied)
	assert.Contains(t, h.screen(), paletteTitle)
}

func TestPopUps_Paste(t *testing.T) {
	for key, filtered := range map[string]string{"ctrl+k": "Freeze all projects", "ctrl+p": "alpha"} {
		t.Run("text pasted after "+key+" filters the rows", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			h.press(key)

			_, cmd := h.model.Update(tea.PasteMsg{Content: "zzz"})
			settle(h.model, cmd)

			assert.Contains(t, h.screen(), "zzz")
			assert.NotContains(t, strings.Join(h.lines()[1:], "\n"), filtered)
		})
		t.Run("ctrl+v after "+key+" asks for nothing", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith())
			h.press(key)

			assert.Nil(t, h.pressUnrun(ctrl('v')))
		})
	}
}

func TestProgramPicker_Keys(t *testing.T) {
	picker := func(t *testing.T) harness {
		h := newHarness(t)
		h.show(alphaWith())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("claude-code", "codex"), nil)
		h.press("s")
		return h
	}
	t.Run("up wraps around to the last program", func(t *testing.T) {
		t.Parallel()
		h := picker(t)
		h.press("up")
		assert.Contains(t, h.highlighted(), "Antigravity")
	})
	t.Run("left and right change the level", func(t *testing.T) {
		t.Parallel()
		h := picker(t)
		h.press("left")
		assert.Contains(t, h.screen(), "‹ approve edits ›")
		h.press("right", "right")
		assert.Contains(t, h.screen(), "‹ approve everything ›")
	})
	t.Run("the bottom line shows the keys of the picker, then those of the form", func(t *testing.T) {
		t.Parallel()
		h := picker(t)
		assert.Equal(t, " ↑↓ program · ←→ level · enter choose · esc cancel", h.bottomLine())
		h.press("enter")
		assert.Equal(t, " tab next field · enter submit · esc cancel", h.bottomLine())
	})
	t.Run("esc starts nothing", func(t *testing.T) {
		t.Parallel()
		h := picker(t)
		h.press("esc")
		assert.NotContains(t, h.screen(), "Permission level")
		h.daemon.AssertNotCalled(t, "StartAgent", mock.Anything, mock.Anything)
	})
	t.Run("shift+tab in the form goes back to the field before", func(t *testing.T) {
		t.Parallel()
		h := picker(t)
		h.press("enter", "tab")
		settle(h.model, h.pressUnrun(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}))
		h.typeText("/other")
		h.daemon.On("StartAgent", mock.Anything, mock.Anything).Return(nil).Once()

		h.press("enter")

		h.daemon.AssertCalled(t, "StartAgent", mock.Anything, mock.MatchedBy(func(request window.StartAgentDto) bool {
			return request.WorkingDirectory == "/other" && len(request.Args) == 0
		}))
	})
}

func TestProjectSwitcher_Resume(t *testing.T) {
	resumable := exitedAgent("a1", 0, 2_000_000)
	resumable.ExitReason, resumable.Resumable = window.ExitReasonDaemonStopped, true

	t.Run("enter on an open project with a resumable agent offers to resume it", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.show(alphaWith(resumable))

		h.press("ctrl+p", "enter")

		assert.Contains(t, h.screen(), "Resume 1 agent of alpha?")
		h.daemon.AssertNotCalled(t, "OpenProject", mock.Anything, mock.Anything)
	})
	t.Run("ctrl+r on an open project without one resumes at once and says how it ended", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.show(alphaWith())
		h.daemon.On("ResumeProject", mock.Anything, "p1").Return(window.ResumeProjectDto{}, nil).Once()

		h.press("ctrl+p", "ctrl+r")

		assert.Contains(t, h.bottomLine(), "✓ no agent to resume")
	})
	t.Run("ctrl+r on a closed project says it was opened until the resume answers", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		gamma := window.ProjectDto{ProjectID: "p3", Name: "gamma", RootPath: "/gamma"}
		snapshot := alphaWith()
		snapshot.Projects = append(snapshot.Projects, gamma)
		h.show(snapshot)
		answered := make(chan time.Time)
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(nil).Once()
		h.daemon.On("ResumeProject", mock.Anything, "p3").Return(window.ResumeProjectDto{}, nil).WaitUntil(answered)
		h.answerRefresh("p3", window.WindowSnapshotDto{ProjectID: "p3", Projects: snapshot.Projects}, nil)

		h.press("ctrl+p", "down", "ctrl+r")

		assert.Contains(t, h.bottomLine(), "✓ opened project gamma")
		close(answered)
		assert.True(t, h.awaitLate(func() bool { return strings.Contains(h.bottomLine(), "✓ no agent to resume") }), h.bottomLine())
	})
	t.Run("ctrl+r on a closed project says it was opened no longer than any other status, however long the resume takes", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		gamma := window.ProjectDto{ProjectID: "p3", Name: "gamma", RootPath: "/gamma"}
		snapshot := alphaWith()
		snapshot.Projects = append(snapshot.Projects, gamma)
		h.show(snapshot)
		answered := make(chan time.Time)
		t.Cleanup(func() { close(answered) })
		h.daemon.On("OpenProject", mock.Anything, "p3").Return(nil).Once()
		h.daemon.On("ResumeProject", mock.Anything, "p3").Return(window.ResumeProjectDto{}, nil).WaitUntil(answered)
		h.answerRefresh("p3", window.WindowSnapshotDto{ProjectID: "p3", Projects: snapshot.Projects}, nil)
		h.press("ctrl+p", "down", "ctrl+r")
		require.Contains(t, h.bottomLine(), "✓ opened project gamma")

		isGone := func() bool { return !strings.Contains(h.bottomLine(), "opened project gamma") }

		// A status lives as long as awaitLate waits, so the first wait may end just before it does.
		if !h.awaitLate(isGone) {
			h.awaitLate(isGone)
		}
		assert.True(t, isGone(), h.bottomLine())
	})
}

func TestModel_RefusedChanges(t *testing.T) {
	refused := errors.New("the daemon said no")
	resumable := exitedAgent("a1", 0, 2_000_000)
	resumable.ExitReason, resumable.Resumable = window.ExitReasonDaemonStopped, true
	tests := []struct {
		name   string
		refuse func(daemon *MockWindowProxy)
		ask    func(h harness)
	}{
		{name: "listing the programs", refuse: func(daemon *MockWindowProxy) {
			daemon.On("ListAgentPrograms", mock.Anything).Return([]window.AgentProgramDto(nil), refused)
		}, ask: func(h harness) { h.press("s") }},
		{name: "opening a board", refuse: func(daemon *MockWindowProxy) {
			daemon.On("OpenBoard", mock.Anything, "p1", "search").Return(window.BoardDto{}, refused)
		}, ask: func(h harness) { h.runFromPalette("open board"); h.typeText(" search "); h.press("enter") }},
		{name: "closing a board", refuse: func(daemon *MockWindowProxy) {
			daemon.On("CloseBoard", mock.Anything, "p1", workBoard.ID).Return(refused)
		}, ask: func(h harness) { h.runFromPalette("close board"); h.press("y") }},
		{name: "resuming a project", refuse: func(daemon *MockWindowProxy) {
			daemon.On("ResumeProject", mock.Anything, "p1").Return(window.ResumeProjectDto{}, refused)
		}, ask: func(h harness) { h.press("ctrl+p", "ctrl+r", "enter") }},
	}
	for _, tt := range tests {
		t.Run("Fail: "+tt.name+" is refused and the bottom line says why", func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			h.show(alphaWith(resumable))
			tt.refuse(h.daemon)

			tt.ask(h)

			assert.Contains(t, h.bottomLine(), "✗ the daemon said no")
			h.daemon.AssertExpectations(t)
		})
	}
}

func TestModel_ABoardOpenedFromAnotherPageIsShownOnTheAgentsPage(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.show(alphaWith(liveAgent("r", "", 1)))
	search := window.BoardDto{ID: "b-search", Name: "search"}
	h.daemon.On("OpenBoard", mock.Anything, "p1", "search").Return(search, nil)
	h.answerRefresh("p1", alphaWithBoards([]window.BoardDto{workBoard, search}, liveAgent("r", "", 1)), nil)

	h.press("alt+3")
	h.runFromPalette("open board")
	h.typeText("search")
	h.press("enter")

	assert.Contains(t, h.lines()[1], "search 0")
	assert.Contains(t, h.screen(), "No agents")
	assert.Contains(t, h.bottomLine(), "✓ opened board search")
}

func TestAgentsPage_AnAgentThatLeavesTheQueueHasTheSizeOfItsTile(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	line := strings.Repeat("0123456789", 12) // longer than the 80 columns a screen starts with
	h.agents.On("StreamOutput", mock.Anything, "q", mock.Anything).Run(func(args mock.Arguments) {
		args.Get(2).(func([]byte))([]byte(line))
		<-args.Get(0).(context.Context).Done()
	}).Return(nil).Maybe()
	queued := liveAgent("q", "", 1)
	queued.Status = window.AgentStatusQueued
	h.show(alphaWith(queued))
	h.agents.AssertNotCalled(t, "ResizeAgent", mock.Anything, "q", mock.Anything, mock.Anything)

	h.show(alphaWith(liveAgent("q", "", 1)))

	assert.Contains(t, h.screen(), line, "the whole line is on one row")
	h.agents.AssertCalled(t, "ResizeAgent", mock.Anything, "q", 158, 41)
}
