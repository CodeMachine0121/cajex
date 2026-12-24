package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// TestMain makes the times on the screens the same on every machine.
func TestMain(m *testing.M) {
	time.Local = time.UTC
	os.Exit(m.Run())
}

// runFromPalette runs a command by its title.
func (h harness) runFromPalette(title string) {
	h.press("ctrl+k")
	h.typeText(title)
	h.press("enter")
}

// hold makes a Daemon call wait until the test ends.
func (h harness) hold(call *mock.Call) {
	released := make(chan time.Time)
	h.t.Cleanup(func() { close(released) })
	call.WaitUntil(released).Maybe()
}

// TestGoldenScreens compares whole screens byte for byte with the recorded ones: the other tests strip the colours, and an
// empty coloured text still writes escape sequences.
func TestGoldenScreens(t *testing.T) {
	beta := window.ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
	gamma := window.ProjectDto{ProjectID: "p3", Name: "gam\x1b[2Jma", RootPath: "/gamma"}
	threeProjects := func(agents ...window.AgentDto) window.WindowSnapshotDto {
		snapshot := alphaWith(agents...)
		snapshot.Projects = []window.ProjectDto{alphaProject, beta, gamma}
		return snapshot
	}
	stopped := func(id string, resumable bool) window.AgentDto {
		agent := exitedAgent(id, 0, 2_000_000)
		agent.ExitReason, agent.Resumable = window.ExitReasonDaemonStopped, resumable
		return agent
	}
	withStatus := func(id string, status window.AgentStatus) window.AgentDto {
		agent := liveAgent(id, "r", 5)
		agent.Status = status
		return agent
	}
	oneAgent := func(h harness) {
		h.expectStream("r", "first line\r\n\x1b[31mred\x1b[0m line")
		h.show(alphaWith(liveAgent("r", "", 1)))
	}
	messagesOf := func(messages ...window.MessageDto) func(h harness) {
		return func(h harness) {
			oneAgent(h)
			h.daemon.On("ListMessages", mock.Anything, "p1").Return(messages, nil)
			h.press("v")
		}
	}
	threeMessages := []window.MessageDto{
		{SenderName: "r", SenderAgentID: "r", RecipientName: "b", Body: "use JWT", Kind: "request", SentAtUnixMilli: 1_000},
		{SenderName: "b", RecipientName: "r", RecipientAgentID: "r", Body: strings.Repeat("a long answer ", 12), SentAtUnixMilli: 62_000},
		{SenderName: "b", RecipientName: "r", RecipientAgentID: "r", Body: "two\nlines", Kind: "quiet", SentAtUnixMilli: 3_723_000},
	}
	pickerOf := func(installed ...string) func(h harness) {
		return func(h harness) {
			oneAgent(h)
			offered := programs(installed...)
			offered[0].WakesIdleAgents, offered[0].WasWakeTried, offered[1].WakesIdleAgents = true, true, true
			h.daemon.On("ListAgentPrograms", mock.Anything).Return(offered, nil)
			h.press("s")
		}
	}
	code := window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.Add(5 * time.Minute).UnixMilli()}
	remoteOf := func(status window.RemoteStatusDto, code window.PairingCodeDto, devices ...window.PairedDeviceDto) func(h harness) {
		return func(h harness) {
			oneAgent(h)
			h.remote.On("GetRemoteStatus", mock.Anything).Return(status, nil).Maybe()
			h.remote.On("ListPairedDevices", mock.Anything).Return(devices, nil).Maybe()
			h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(code, nil).Maybe()
			h.press("R")
		}
	}
	ready := window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint}
	phone := window.PairedDeviceDto{DeviceID: "d1", Name: "phone", Platform: "ios", PairedAtUnixMilli: 3_600_000, LastSeenAtUnixMilli: 90_000_000}
	tablet := window.PairedDeviceDto{DeviceID: "d2", Name: "tablet", PairedAtUnixMilli: 7_200_000, LastSeenAtUnixMilli: 7_200_000}
	manyBoards := func() []window.BoardDto {
		boards := []window.BoardDto{workBoard}
		for index := range 12 {
			boards = append(boards, window.BoardDto{ID: fmt.Sprintf("b%d", index), Name: fmt.Sprintf("board-%d", index)})
		}
		return boards
	}

	tests := []struct {
		name          string
		width, height int
		show          func(h harness)
	}{
		{name: "before the first refresh", show: func(harness) {}},
		{name: "no project", show: func(h harness) { h.show(window.WindowSnapshotDto{}) }},
		{name: "closed project", show: func(h harness) {
			closed := alphaProject
			closed.Open = false
			h.show(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{closed}})
		}},
		{name: "no board", show: func(h harness) { h.show(alphaWithBoards(nil)) }},
		{name: "no agent", show: func(h harness) { h.show(alphaWith()) }},
		{name: "daemon away", show: func(h harness) {
			h.show(alphaWith())
			h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		}},
		{name: "daemon away, tiny", width: 30, height: 5, show: func(h harness) {
			h.model.Update(refreshFailedMsg{err: ErrDaemonUnreachable})
		}},

		{name: "one agent", show: oneAgent},
		{name: "one agent 80x24", width: 80, height: 24, show: oneAgent},
		{name: "one agent 60x15", width: 60, height: 15, show: oneAgent},
		{name: "typing", show: func(h harness) { oneAgent(h); h.press("enter") }},
		{name: "zoomed", show: func(h harness) { h.show(team("a", "b")); h.press("right", "z") }},
		{name: "frozen with a warning and removals", width: 160, show: func(h harness) {
			snapshot := alphaWith(withStatus("a", window.AgentStatusFrozen))
			snapshot.FrozenProjectIDs = []string{"p1"}
			snapshot.Warnings = []window.RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 7}}
			snapshot.RemovalRequests = []window.RemovalRequestDto{removalOf("r1"), removalOf("r2")}
			h.show(snapshot)
			h.press("esc")
		}},
		{name: "agents in every state", width: 160, height: 50, show: func(h harness) {
			queued := withStatus("queued", window.AgentStatusQueued)
			queued.QueuePosition = 2
			h.show(alphaWith(liveAgent("r", "", 1), queued, withStatus("starting", window.AgentStatusStarting), withStatus("frozen", window.AgentStatusFrozen)))
		}},
		{name: "agents with notes and counts", width: 160, height: 50, show: func(h harness) {
			noReminder, unwoken, worker := liveAgent("plain", "r", 6), liveAgent("silent", "r", 7), liveAgent("worker", "r", 8)
			noReminder.LacksTurnReminders, unwoken.CannotBeWoken = true, true
			worker.WorkingDirectory = "/alpha/.worktrees/wt-1"
			unsetCalls(&h.agents.Mock, ofMethod("ChangeCounts"))
			h.agents.On("ChangeCounts", mock.Anything, "p1", []string{"wt-1"}).Return(map[string]window.ChangeCountsVo{"wt-1": {Added: 42, Removed: 3}}, nil)
			snapshot := alphaWith(liveAgent("r", "", 1), noReminder, unwoken, worker)
			snapshot.Worktrees = []window.WorktreeDto{alphaWorktree}
			h.show(snapshot)
		}},
		{name: "finished agents", width: 160, height: 50, show: func(h harness) {
			h.expectStream("done", "last words")
			h.show(alphaWith(exitedAgent("done", 0, 2_000_000), exitedAgent("failed", 1, 2_000_000), stopped("resumable", true), stopped("lost", false)))
		}},
		{name: "more agents than tiles", width: 80, height: 24, show: func(h harness) { h.show(team("a", "b", "c", "d", "e", "f")) }},
		{name: "agent switcher", width: 122, height: 32, show: func(h harness) {
			h.show(searchAndRelease())
			h.press("alt+0")
		}},
		{name: "agent switcher filtered", show: func(h harness) {
			h.show(searchAndRelease())
			h.press("alt+0")
			h.typeText("test")
		}},
		{name: "agent switcher with more agents than rows", width: 80, height: 24, show: func(h harness) {
			h.show(bigTeam())
			h.press("alt+0")
			for range 12 {
				h.press("down")
			}
		}},
		{name: "board tabs scrolled", width: 80, height: 24, show: func(h harness) {
			failed := exitedAgent("x", 1, 2_000_000)
			failed.BoardID, failed.ExitReason = "b9", window.ExitReasonProcessExited
			h.show(alphaWithBoards(manyBoards(), liveAgent("r", "", 1), failed))
			h.press("]", "]", "]", "]", "]", "]", "]", "]")
		}},
		{name: "terminals page", show: func(h harness) { oneAgent(h); h.press("alt+2") }},
		{name: "review page", show: func(h harness) { oneAgent(h); h.press("alt+3") }},

		{name: "status success", show: func(h harness) {
			oneAgent(h)
			h.model.Update(page.StatusMsg{Text: "started \x1b[2Jagent\nx", Level: page.LevelSuccess})
		}},
		{name: "status warning", show: func(h harness) {
			oneAgent(h)
			h.model.Update(page.TypingEndedMsg{Name: "r", Reason: "ended"})
		}},
		{name: "status error, cut", width: 60, height: 15, show: func(h harness) {
			oneAgent(h)
			h.model.Update(page.ActionFailedMsg{Err: errors.New(strings.Repeat("no such folder ", 6))})
		}},
		{name: "status while typing", show: func(h harness) {
			oneAgent(h)
			h.press("enter")
			h.model.Update(page.StatusMsg{Text: "froze alpha", Level: page.LevelSuccess})
		}},

		{name: "palette", show: func(h harness) { oneAgent(h); h.press("ctrl+k", "down", "down") }},
		{name: "palette 60x15", width: 60, height: 15, show: func(h harness) { oneAgent(h); h.press("ctrl+k") }},
		{name: "palette filtered", show: func(h harness) { oneAgent(h); h.press("ctrl+k"); h.typeText("board") }},
		{name: "palette without a match", show: func(h harness) { oneAgent(h); h.press("ctrl+k"); h.typeText("zzz") }},
		{name: "project switcher", show: func(h harness) { h.show(threeProjects()); h.press("ctrl+p", "down") }},
		{name: "project switcher filtered", show: func(h harness) { h.show(threeProjects()); h.press("ctrl+p"); h.typeText("be") }},
		{name: "add project", show: func(h harness) { oneAgent(h); h.runFromPalette("add project"); h.typeText("/new"); h.press("tab") }},
		{name: "open board", show: func(h harness) { oneAgent(h); h.runFromPalette("open board") }},
		{name: "delete project", show: func(h harness) { h.show(threeProjects()); h.press("ctrl+p", "down", "down", "ctrl+d") }},
		{name: "delete project, wrong name", show: func(h harness) {
			h.show(threeProjects())
			h.press("ctrl+p", "down", "ctrl+d")
			h.typeText("alpha")
			h.press("enter")
		}},
		{name: "resume one agent", show: func(h harness) { h.show(threeProjects(stopped("a", true))); h.press("ctrl+p", "ctrl+r") }},
		{name: "resume two agents", show: func(h harness) {
			h.show(threeProjects(stopped("a", true), stopped("b", true)))
			h.press("ctrl+p", "ctrl+r")
		}},
		{name: "close board", show: func(h harness) { oneAgent(h); h.runFromPalette("close board") }},
		{name: "close empty board", width: 60, height: 15, show: func(h harness) { h.show(alphaWith()); h.runFromPalette("close board") }},
		{name: "removal", show: func(h harness) {
			request := removalOf("r1", "a.go", "b.go", "c", "d", "e", "f", "g", "h")
			request.LosesUnmergedCommits = true
			h.show(alphaWaiting(request))
		}},
		{name: "removal without a loss", width: 80, height: 24, show: func(h harness) { h.show(alphaWaiting(removalOf("r1"))) }},
		{name: "keys of the agents page", show: func(h harness) { oneAgent(h); h.press("?") }},
		{name: "keys of the terminals page", show: func(h harness) { oneAgent(h); h.press("alt+2", "?") }},
		{name: "keys of the review page", show: func(h harness) { oneAgent(h); h.press("alt+3", "?") }},
		{name: "no messages", show: messagesOf()},
		{name: "messages", show: messagesOf(threeMessages...)},
		{name: "messages, the first highlighted", width: 60, height: 15, show: func(h harness) {
			messagesOf(threeMessages...)(h)
			h.press("up", "up")
		}},
		{name: "program picker", show: pickerOf("claude-code", "codex", "junie")},
		{name: "program picker, another level", show: func(h harness) {
			pickerOf("claude-code", "codex", "junie")(h)
			h.press("down", "left")
		}},
		{name: "program picker, not installed", show: func(h harness) {
			pickerOf("claude-code")(h)
			h.press("down", "enter")
		}},
		{name: "program picker, nothing installed", show: pickerOf()},
		{name: "start agent", show: func(h harness) { pickerOf("claude-code")(h); h.press("enter") }},

		{name: "remote loading", show: func(h harness) {
			oneAgent(h)
			h.hold(h.remote.On("GetRemoteStatus", mock.Anything).Return(window.RemoteStatusDto{}, nil))
			h.press("R")
			h.remote.On("ListPairedDevices", mock.Anything).Return([]window.PairedDeviceDto(nil), nil).Maybe()
		}},
		{name: "remote off", show: remoteOf(window.RemoteStatusDto{}, code)},
		{name: "remote on", height: 50, show: remoteOf(ready, code)},
		{name: "remote on 80x24", width: 80, height: 24, show: remoteOf(ready, code)},
		{name: "remote on 60x15", width: 60, height: 15, show: remoteOf(ready, code)},
		{name: "remote connecting", show: remoteOf(window.RemoteStatusDto{Enabled: true}, code)},
		{name: "remote login", show: remoteOf(window.RemoteStatusDto{Enabled: true, AuthURL: loginURL}, code)},
		{name: "remote endpoint and login", show: remoteOf(window.RemoteStatusDto{Enabled: true, Endpoint: readyEndpoint, AuthURL: loginURL}, code)},
		{name: "remote generating the code", show: func(h harness) {
			h.hold(h.remote.On("CreatePairingCode", mock.Anything, uint32(0)).Return(code, nil))
			remoteOf(ready, code)(h)
		}},
		{name: "remote expired code", show: remoteOf(ready, window.PairingCodeDto{Code: "482-915", ExpiresAtUnixMilli: openedAt.UnixMilli() - 1})},
		{name: "remote devices", show: func(h harness) { remoteOf(ready, code, phone, tablet)(h); h.press("down", "down") }},
		{name: "remote revoking", show: func(h harness) {
			h.hold(h.remote.On("RevokeAllPairedDevices", mock.Anything).Return(uint32(2), nil))
			remoteOf(ready, code, phone, tablet)(h)
			h.press("D")
		}},
		{name: "remote refused", show: func(h harness) {
			h.remote.On("EnableRemote", mock.Anything).Return(window.RemoteStatusDto{}, errors.New("no \x1b[2Jtailnet"))
			remoteOf(window.RemoteStatusDto{}, code)(h)
			h.press("space")
		}},
		{name: "remote with a selection", show: func(h harness) {
			remoteOf(ready, code)(h)
			start := h.at(readyEndpoint, 0)
			h.model.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: start.Column, Y: start.Row})
			h.model.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: start.Column + 5, Y: start.Row + 1})
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newHarness(t)
			width, height := tt.width, tt.height
			if width == 0 {
				width = 100
			}
			if height == 0 {
				height = 34
			}
			h.model.Update(tea.WindowSizeMsg{Width: width, Height: height})
			tt.show(h)

			tuitest.AssertGolden(t, strings.NewReplacer(" ", "-", ",", "").Replace(tt.name), h.raw())
		})
	}
}
