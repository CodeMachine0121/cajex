//go:build acceptance

package acceptance

// The rules and edge cases of .sdd/2026-12-24-agent-switcher/PRD.md, sections 1, 4 and 6, that no scenario shows.

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

func TestAgentSwitcher_Rules_List(t *testing.T) {
	t.Parallel()

	t.Run("An agent that had ended before the window opened is not listed", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		team.endsWithCode3(t, "docs")
		w := team.window(t)

		w.openSwitcher()

		w.waitListed("lead", "core", "api", "api-test", "web")
	})

	t.Run("The other Boards follow in the order of their tabs, and one without agents is not named", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		for _, board := range []string{"release", "calm", "billing"} {
			g.bdOpen(t, "shop", board)
		}
		g.bdRoot(t, "shop", "lead", "search")
		g.bdRoot(t, "shop", "cashier", "billing")
		g.bdRoot(t, "shop", "pack", "release")
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitBoardTabs(`release.*calm.*billing.*search`)
		w.goToBoard("search")
		w.waitTile("lead")

		w.openSwitcher()

		w.waitListed("lead", "pack", "cashier")
		assert.Equal(t, []string{"search", "release", "billing"}, w.switcherBoards())
	})

	t.Run("An agent hangs from the closest listed agent above it on its own Board", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t).withRelease(t)
		team.starts(t, "audit", "recheck", "search") // lead (search) > audit (release) > recheck (search)
		w := team.window(t)

		w.openSwitcher()

		w.waitListed("lead", "core", "api", "api-test", "web", "docs", "recheck", "pack", "notes", "audit")
		recheck, _ := w.agentRow("recheck")
		assert.Equal(t, "└", recheck.Branch)
		assert.Empty(t, recheck.By)
	})

	t.Run("by names the closest agent above that is still listed", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t).withRelease(t)
		team.starts(t, "api", "probe", "release") // lead (search) > api (search) > probe (release)
		w := team.window(t)
		startedBy := func(name string) func() bool {
			return func() bool { probe, _ := w.agentRow("probe"); return probe.By == name }
		}
		w.openSwitcher()
		w.waitFor("probe to be listed by api", startedBy("api"))

		team.leadStops(t, "api")

		w.waitFor("probe to be listed by lead", startedBy("lead"))
	})

	t.Run("Every typed word has to occur in the name or the Board, in upper or lower case", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).withRelease(t).window(t)
		w.openSwitcher()

		w.typeText("SEARCH Test")

		w.waitListed("lead", "api", "api-test")
		w.waitHighlighted("api-test")
		w.escape()
		w.waitSwitcherClosed()
		w.openSwitcher()

		w.typeText("release test")

		w.waitFor("the pop-up to say that nothing matches", func() bool { return hasAll(w.switcherText(), "No matching agents") })
	})

	t.Run("The highlighted agent leaves the list", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.openSwitcher()
		w.highlight("web")

		team.leadStops(t, "web")

		w.waitListed("lead", "core", "api", "api-test", "docs")
		w.waitHighlighted("docs") // the agent now at its place

		team.leadStops(t, "docs")

		w.waitListed("lead", "core", "api", "api-test")
		w.waitHighlighted("api-test") // the last one
	})

	t.Run("The smallest window", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := openWindowSized(t, team.daemon, 60, 15)
		w.waitFocus("lead")
		place, _ := w.tile("lead")

		w.choose("docs")

		w.waitTileRect("docs", "where lead was", func(now rect) bool { return now == place })
		w.waitFocus("docs")
	})

	t.Run("A name with control characters is shown as plain text", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		g.shAgent(t, "shop", "r", wsHoldScript)
		request := shRequest(g.repos["shop"], g.ids["shop"], wsHoldScript)
		request.Name = "evil\x1b[2Jname"
		started, err := g.rig.tryStart(request)
		if err != nil {
			t.Skipf("the Daemon refuses such a name (%v), so it cannot reach the window", err)
		}
		g.rig.stopOnCleanup(t, started.GetAgentId())
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitTile("r")

		w.openSwitcher()

		w.waitFor("both agents to be listed", func() bool { return len(w.agentRows()) == 2 })
		assert.Contains(t, w.switcherText(), "evil")
		w.waitTop("shop ▾")
	})
}

func TestAgentSwitcher_Rules_Open(t *testing.T) {
	t.Parallel()

	t.Run("The choice of a new Terminal is open", func(t *testing.T) {
		t.Parallel()
		config := switcherConfig(t)
		config.env = []string{"SHELL=/bin/sh"}
		w := switcherTeamOn(t, config.start(t)).window(t)
		w.alt(2)
		w.waitNoTile("lead")
		w.raw(keyCtrlT)
		w.waitFor("the choice to open", w.chooserOpen)

		w.alt(0)

		w.enter()
		w.waitTyping() // the choice took the key: it opened a Terminal
		w.requireNoSwitcher("the choice was open")
		w.raw(keyCtrlG)
		w.waitNotTyping()
		w.openSwitcher() // the same key does open it here
	})
}

func TestAgentSwitcher_Rules_GoToAnAgent(t *testing.T) {
	t.Parallel()

	t.Run("Going to an agent from the messages keeps the page zoomed", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		require.NoError(t, team.send(team.members["web"].Token, team.members["lead"].ID, "the result list is drawn"))
		w.typeText("z")
		w.waitZoomed("lead")

		w.typeText("v")
		w.waitShows("the result list is drawn")
		w.enter()

		w.waitZoomed("web")
	})

	t.Run("The layout forgets a swap when the agent brought in is stopped", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		before, _ := w.tile("lead")
		w.choose("web")
		w.waitNoTile("lead")

		team.leadStops(t, "web")

		w.waitTileRect("lead", "where it was", func(place rect) bool { return place == before })
		w.waitNoTile("web")
	})

	t.Run("The focused agent keeps its tile in a smaller window", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusApi()

		w.resize(switcherNarrow, switcherHeight)

		w.waitFor("a page with fewer tiles", func() bool { return w.tileCount() > 0 && w.tileCount() < 3 })
		w.waitFocus("api")
		w.typeText("x")
		team.waitStatus(t, team.members["api"].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		team.requireOthersRunning(t, "api")
	})
}

func TestAgentSwitcher_Rules_StoppedAgents(t *testing.T) {
	t.Parallel()

	t.Run("Stopped on the command line", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)

		result := RunCLI(t, developerEnv(team.daemon), "agent", "stop", team.members["core"].ID)

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		w.waitNoTile("core")
	})

	t.Run("Stopped in another window", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w, other := team.window(t), team.window(t)
		other.focusCore()

		other.typeText("x")

		w.waitNoTile("core")
		team.leadStopsApi(t, other) // a tile stopped by somebody else is gone by now
		assert.Contains(t, other.title("core"), "EXIT", "the window the Developer pressed x in keeps the tile")
	})

	t.Run("Stop agent in the Command Palette keeps the tile", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()

		w.palette("stop ag", "Stop agent")

		team.waitStatus(t, team.members["core"].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		w.waitTitle("core", "EXIT")
		team.leadStopsApi(t, w) // a tile stopped by somebody else is gone by now
		assert.Contains(t, w.title("core"), "EXIT", "the tile stays")
	})

	t.Run("An agent that failed to start keeps its tile", func(t *testing.T) {
		t.Parallel()
		g := newWsRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		lead := g.bdRoot(t, "shop", "lead", "search")
		blocker, _ := g.bdSpawn(t, lead, "blocker", "")
		queued := g.spawnQueued(t, lead, "late")
		require.Equal(t, "queued", queued.GetStatus())
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitTitle("late", "QUEUE #1")
		breakStandIn(t, filepath.Join(g.binDir, "claude"))

		g.stop(t, blocker.ID)

		failed := g.waitStatus(t, queued.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)
		require.Equal(t, agentv1.ExitReason_EXIT_REASON_START_FAILED, failed.GetExitReason(), "setup: late could not be started")
		w.waitNoTile("blocker") // somebody else stopped it
		w.waitTitle("late", "EXIT")
	})

	t.Run("An agent cut off by a restart keeps its tile", func(t *testing.T) {
		t.Parallel()
		config := bdWsConfig(t)
		config.fileDB = true
		first := config.start(t)
		first.project(t, "shop")
		lead := first.bdRoot(t, "shop", "lead", "search")
		bdRestartFake(t, first, lead.Directory)
		w := openWindowSized(t, first.daemon, switcherWidth, switcherHeight)
		w.waitTitle("lead", "RUN")

		first.daemon.Kill(t)
		w.waitShows("Cannot reach the Cajex daemon")
		second := config.start(t)
		_, err := openProject(second.projects, "shop")
		require.NoError(t, err)

		ended := second.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		require.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, ended.GetExitReason(), "setup: the restart cut lead off")
		w.waitTitle("lead", "EXIT")
	})

	t.Run("The last agent of the page is stopped", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		solo := g.bdRoot(t, "shop", "solo", "search")
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitTile("solo")

		g.stop(t, solo.ID)

		w.waitNoTile("solo")
		w.waitShows("No agents")
	})

	t.Run("A tile without the focus that closes holds no key back", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		team.leadStops(t, "core")
		w.waitNoTile("core")

		w.typeText("z")

		w.waitZoomed("lead")
	})

	t.Run("No key does anything before the pause, not even ctrl+c", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.startTyping("core")
		team.leadStops(t, "core")
		w.waitNoTile("core")

		w.alt(0)
		w.raw("\x03")

		time.Sleep(switcherPause)
		require.False(t, w.closed(), "ctrl+c was held back: it may have been meant for the agent")
		w.requireNoSwitcher("alt+0 was held back")
		w.openSwitcher()
		w.escape()
		w.waitSwitcherClosed()
		w.raw("\x03")
		select {
		case <-w.done: // the same key does quit now
		case <-time.After(wsShowsWithin):
			t.Fatalf("ctrl+c does not quit after the pause\n%s", w.text())
		}
	})
}
