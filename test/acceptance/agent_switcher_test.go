//go:build acceptance

package acceptance

// Acceptance tests of the Agent Switcher (.sdd/2026-12-24-agent-switcher/PRD.md, US-01 .. US-06), one subtest per
// scenario. The window is the one of workspace_test.go; the team is the PRD's common ground (newSwitcherTeam).

import (
	"context"
	"fmt"
	"regexp"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

// ---- US-01 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US01_Open(t *testing.T) {
	t.Parallel()

	t.Run("Open while navigating", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)

		for encoding, key := range map[string]string{"escape and the digit": keyAltZero, "the kitty keyboard protocol": "\x1b[48;3u"} {
			w.raw(key)

			w.waitFor("the pop-up to open for alt+0 sent as "+encoding, w.switcherOpen)
			w.waitHighlighted("lead")
			lead, _ := w.agentRow("lead")
			assert.Equal(t, "current", lead.Place)
			assert.Contains(t, w.switcherText(), "find an agent")
			w.escape()
			w.waitSwitcherClosed()
		}
	})

	t.Run("What a Mac terminal types for Option+0", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).openProgram(t, switcherWidth, switcherHeight)

		w.raw(macOptionZero)

		if runtime.GOOS == "darwin" {
			w.waitSwitcher()
			return
		}
		w.typeText("z") // the page still takes the next key
		w.waitZoomed("lead")
		w.requireNoSwitcher("elsewhere the character is no key of the window")
		w.openSwitcher()
	})

	t.Run("Typing goes on", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		watcher := team.rig.watch(t, team.members["lead"].ID)
		watcher.waitFor(t, "awake")
		w := team.window(t)
		w.startTyping("lead")

		w.alt(0)

		watcher.waitMatch(t, regexp.MustCompile(`BYTE 1b\s+BYTE 30`))
		w.typeText("k")
		watcher.waitFor(t, "BYTE 6b") // and so does what is typed next
		w.requireNoSwitcher("the key belongs to the agent")
		assert.True(t, w.typing("lead"))
		w.raw(keyCtrlG)
		w.waitFor("the typing to end", func() bool { return !w.typing("lead") })
		w.openSwitcher() // the same key does open it here
	})

	t.Run("Open after leaving the typing", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		w.startTyping("lead")

		w.raw(keyCtrlG)
		w.alt(0)

		w.waitSwitcher()
	})

	t.Run("Another pop-up is open", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		w.ctrlK()
		w.waitShows("Add project")

		w.alt(0)

		w.typeText("zq")
		w.waitShows("zq") // the Command Palette is still open and takes what is typed
		w.requireNoSwitcher("the Command Palette is open")
		w.escape()
		w.waitGone("zq")
		w.openSwitcher()
	})

	t.Run("A pop-up of the page is open", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		w.alt(3)
		w.waitShows("Pick a worktree to review")
		w.waitFor("the list to have a selected worktree", func() bool { return w.rvPickerSelected() != "" })
		before := w.rvPickerSelected()

		w.alt(0)

		w.typeText("j")
		w.waitFor("the list to take the next key", func() bool {
			selected := w.rvPickerSelected()
			return selected != "" && selected != before
		})
		w.requireNoSwitcher("the list of worktrees is open")
		assert.Contains(t, w.text(), "Pick a worktree to review")
		w.enter()
		w.waitGone("Pick a worktree to review")
		w.openSwitcher() // the same key does open it here
	})

	for name, openPage := range map[string]func(w *window){
		"Open from another page":       func(w *window) { w.rvReview("core") },
		"Open from the Terminals page": func(w *window) { w.alt(2) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newSwitcherTeam(t).window(t)
			openPage(w)
			w.waitNoTile("lead")

			w.choose("core")

			w.waitFocus("core")
			_, background, _ := w.colourOf(0, "1 Agents")
			assert.Equal(t, wsAmber, background, "the Agents Page is shown")
		})
	}

	t.Run("Open from the Command Palette", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)

		w.palette("switch ag", "Switch agent")

		w.waitSwitcher()
		w.waitHighlighted("lead")
	})

	t.Run("Close without choosing", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		before := w.places("lead", "core", "api")
		w.openSwitcher()
		w.highlight("web")

		w.escape()

		w.waitSwitcherClosed()
		w.waitFocus("lead")
		assert.Equal(t, before, w.places("lead", "core", "api", "web"))
	})

	t.Run("No agents", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "search")
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitBoardTabs(`search`)

		w.openSwitcher()

		assert.Contains(t, w.switcherText(), "No agents")
	})
}

// ---- US-02 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US02_Tree(t *testing.T) {
	t.Parallel()

	t.Run("Agents are listed under the agent that started them", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)

		w.openSwitcher()

		rows := w.waitListed("lead", "core", "api", "api-test", "web", "docs")
		branches := map[string]string{}
		for _, row := range rows {
			assert.Equal(t, "search", row.Board)
			assert.Empty(t, row.By, "%s hangs from the agent that started it", row.Name)
			branches[row.Name] = row.Branch
		}
		assert.Equal(t, map[string]string{"lead": "", "core": "├", "api": "├", "api-test": "│ └", "web": "├", "docs": "└"}, branches)
	})

	t.Run("The shown Board comes first", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")
		pack := g.bdRoot(t, "shop", "pack", "release")
		lead := g.bdRoot(t, "shop", "lead", "search")
		require.Equal(t, []string{"release", "search"}, g.bdBoards(t, "shop"), "setup: release was opened first")
		g.requireRunning(t, pack.ID)
		g.requireRunning(t, lead.ID)
		w := openWindowSized(t, g.daemon, switcherWidth, switcherHeight)
		w.waitBoardTabs(`release.*search`)
		w.goToBoard("search")
		w.waitTile("lead")

		w.openSwitcher()

		w.waitListed("lead", "pack")
		assert.Equal(t, []string{"search", "release"}, w.switcherBoards())
	})

	t.Run("The starter works on another Board", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).withRelease(t).window(t)

		w.openSwitcher()

		w.waitListed("lead", "core", "api", "api-test", "web", "docs", "pack", "notes", "audit")
		audit, _ := w.agentRow("audit")
		assert.Equal(t, "release", audit.Board)
		assert.Empty(t, audit.Branch, "audit is at the top level")
		assert.Equal(t, "lead", audit.By)
		notes, _ := w.agentRow("notes")
		assert.Equal(t, "└", notes.Branch, "notes is a branch of pack")
		assert.Empty(t, notes.By)
	})

	t.Run("Where an agent is now", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		team.endsWithCode3(t, "api")
		w.waitTitle("api", "EXIT 3")
		statuses := map[string]string{}
		for _, name := range []string{"lead", "core", "api"} {
			statuses[name] = w.tileStatus(name)
		}

		w.openSwitcher()

		w.waitListed("lead", "core", "api", "api-test", "web", "docs")
		places := map[string]string{}
		for _, row := range w.agentRows() {
			places[row.Name] = row.Place
			if status, hasTile := statuses[row.Name]; hasTile {
				assert.Equal(t, status, row.Status, "the status word of %s", row.Name)
			} else {
				assert.Equal(t, "RUN", row.Status, "the status word of %s", row.Name)
			}
		}
		assert.Equal(t, map[string]string{"lead": "current", "core": "on screen", "api": "on screen", "api-test": "", "web": "", "docs": ""}, places)
	})

	t.Run("The starter is no longer listed", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		team.leadStops(t, "api")
		team.requireOthersRunning(t, "api")
		w.waitNoTile("api")

		w.openSwitcher()

		w.waitFor("api not to be listed", func() bool { _, listed := w.agentRow("api"); return w.switcherOpen() && !listed })
		orphan, listed := w.agentRow("api-test")
		require.True(t, listed, w.text())
		assert.Regexp(t, `^[├└]$`, orphan.Branch, "api-test is a branch of lead")
		assert.Empty(t, orphan.By)
		assert.Equal(t, "lead", w.agentRows()[0].Name)
	})

	t.Run("More agents than rows", func(t *testing.T) {
		t.Parallel()
		g := switcherConfig(t).start(t)
		g.project(t, "shop")
		for i := 1; i <= 25; i++ {
			g.shAgent(t, "shop", fmt.Sprintf("a%02d", i), wsHoldScript)
		}
		w := openWindowSized(t, g.daemon, 80, 24)
		w.waitTop("25 live")
		w.waitFocus("a01")
		w.openSwitcher()
		w.waitHighlighted("a01")
		_, visible := w.agentRow("a25")
		require.False(t, visible, "setup: not every agent fits\n%s", w.text())

		for range 24 {
			w.down()
		}

		w.waitHighlighted("a25")
	})

	t.Run("The team changes while the list is open", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.openSwitcher()
		w.highlight("web")

		team.starts(t, "lead", "bench", "")

		w.waitListed("lead", "core", "api", "api-test", "web", "docs", "bench")
		assert.Equal(t, "web", w.highlighted())
	})
}

// ---- US-03 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US03_Filter(t *testing.T) {
	t.Parallel()

	t.Run("Filter by name", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).withRelease(t).window(t)
		w.openSwitcher()

		w.typeText("test")

		rows := w.waitListed("lead", "api", "api-test")
		w.waitHighlighted("api-test")
		assert.Equal(t, wsMuted, w.nameColour(rows[0]), "lead is there for context only")
		assert.Equal(t, wsMuted, w.nameColour(rows[1]), "api is there for context only")
		assert.NotEqual(t, wsMuted, w.nameColour(rows[2]), "api-test matches")
	})

	t.Run("The highlight skips agents that are only there for context", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		w.openSwitcher()
		w.highlight("api")
		w.raw(keyUp) // without a filter the highlight does move up
		w.waitHighlighted("core")
		w.typeText("test")
		w.waitListed("lead", "api", "api-test")
		w.waitHighlighted("api-test")

		w.raw(keyUp)
		w.enter()

		w.waitFocus("api-test") // enter goes to the highlighted agent
	})

	t.Run("Filter by Board", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).withRelease(t).window(t)
		w.openSwitcher()

		w.typeText("release")

		w.waitListed("pack", "notes", "audit")
		assert.Equal(t, []string{"release"}, w.switcherBoards())
	})

	t.Run("Nothing matches", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		w.openSwitcher()

		w.typeText("zzz")
		w.enter()

		w.waitFor("the pop-up to say that nothing matches", func() bool { return hasAll(w.switcherText(), "No matching agents") })
		w.typeText("y")
		w.waitFor("the pop-up to take what is typed next", func() bool { return hasAll(w.switcherText(), "zzzy") })
		assert.Contains(t, w.switcherText(), "No matching agents", "it stays open")
		assert.Empty(t, w.agentRows())
	})
}

// ---- US-04 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US04_GoToAnAgent(t *testing.T) {
	t.Parallel()

	t.Run("The agent has no tile", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		before := w.places("lead", "core", "api")

		w.choose("web")

		w.waitFocus("web")
		assert.Equal(t, map[string]rect{"web": before["lead"], "core": before["core"], "api": before["api"]}, w.places("lead", "core", "api", "web"))
		team.requireOthersRunning(t)
	})

	t.Run("The agent has a tile", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		before := w.places("lead", "core", "api")

		w.choose("core")

		w.waitFocus("core")
		assert.False(t, w.focused("lead"))
		assert.Equal(t, before, w.places("lead", "core", "api"))
		assert.Equal(t, 3, w.tileCount())
	})

	t.Run("A tile is zoomed", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		before, _ := w.tile("lead")
		w.typeText("z")
		w.waitZoomed("lead")

		w.choose("web")

		w.waitZoomed("web")

		w.typeText("z")

		w.waitTileRect("web", "where lead was", func(place rect) bool { return place == before })
		w.waitNoTile("lead")
	})

	t.Run("The agent is on another Board", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).withRelease(t).window(t)

		w.choose("audit")

		w.waitFocus("audit")
		w.waitTile("pack")
		w.waitNoTile("lead")
	})

	t.Run("Typing starts only when asked", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		watcher := team.rig.watch(t, team.members["web"].ID)
		watcher.waitFor(t, "awake")
		w := team.window(t)

		w.choose("web")
		w.waitFocus("web")
		w.typeText("z")

		w.waitZoomed("web") // the window took the key
		w.typeText("z")
		w.waitFor("the tiles to show again", func() bool { return w.tileCount() == 3 })
		w.startTyping("web")
		w.typeText("k")
		watcher.waitFor(t, "BYTE 6b")
		assert.NotContains(t, watcher.output(), "BYTE 7a", "web did not receive the z")
	})

	t.Run("Going to an agent from the messages follows the same rule", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		before := w.places("lead", "core", "api")
		require.NoError(t, team.send(team.members["web"].Token, team.members["lead"].ID, "the result list is drawn"))

		w.typeText("v")
		w.waitShows("the result list is drawn")
		w.enter()

		w.waitFocus("web")
		assert.Equal(t, map[string]rect{"lead": before["lead"], "web": before["core"], "api": before["api"]}, w.places("lead", "core", "api", "web"))
	})

	t.Run("The agent that was replaced is stopped", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.choose("web")
		w.waitFocus("web")
		w.waitNoTile("core")
		w.openSwitcher() // its list tells when the window has heard about the end of core

		team.leadStops(t, "core")

		w.waitListed("lead", "api", "api-test", "web", "docs")
		web, _ := w.agentRow("web")
		require.Equal(t, "current", web.Place, "web is still focused in a tile\n%s", w.text())
		w.escape()
		w.waitSwitcherClosed()
		w.waitFocus("web")
		w.typeText("x")
		team.waitStatus(t, team.members["web"].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		team.requireOthersRunning(t, "core", "web")
	})

	t.Run("A new agent starts while there is no room", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusApi()
		w.openSwitcher() // its list tells when the window has heard about core-test

		team.starts(t, "core", "core-test", "")

		w.waitListed("lead", "core", "core-test", "api", "api-test", "web", "docs")
		api, _ := w.agentRow("api")
		require.Equal(t, "current", api.Place, "api is still focused in a tile\n%s", w.text())
		w.escape()
		w.waitSwitcherClosed()
		w.waitFocus("api")
		assert.Equal(t, 3, w.tileCount(), "every tile was taken before")
	})
}

// ---- US-05 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US05_OnlyTiles(t *testing.T) {
	t.Parallel()

	t.Run("Agents without a tile are not listed below the tiles", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)

		for _, name := range []string{"lead", "api"} {
			w.waitTileRect(name, "down to the bottom line", func(place rect) bool { return place.Y+place.H == switcherHeight-1 })
		}
		for _, name := range []string{"web", "docs"} {
			assert.NotContains(t, w.pageText(), name)
		}
		assert.NotRegexp(t, `\+\d+ more`, w.pageText())
	})

	t.Run("tab does not switch any more", func(t *testing.T) {
		t.Parallel()
		w := newSwitcherTeam(t).window(t)
		before := w.places("lead", "core", "api")

		w.tab()
		w.enter()

		w.waitFor("lead to be typed into", func() bool { return w.typing("lead") })
		assert.Equal(t, before, w.places("lead", "core", "api"))
		assert.Equal(t, 3, w.tileCount())
	})

	t.Run("The key is shown", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)

		for _, width := range []int{switcherWidth, 80} {
			w := team.openProgram(t, width, switcherHeight)

			w.waitBottom(zeroKeyLabel() + " agents")
			w.typeText("?")
			named := regexp.MustCompile(regexp.QuoteMeta(zeroKeyLabel()) + `\s+agents`)
			w.waitFor("the list of all keys to name it", func() bool { return named.MatchString(w.pageText()) })
			assert.NotContains(t, w.text(), "strip")
		}
	})
}

// ---- US-06 -------------------------------------------------------------------------------------

func TestAgentSwitcher_US06_StoppedAgents(t *testing.T) {
	t.Parallel()

	t.Run("An agent stops its Sub-agent", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)

		team.leadStops(t, "core")

		w.waitNoTile("core")
		w.openSwitcher()
		w.waitListed("lead", "api", "api-test", "web", "docs")
	})

	t.Run("The Developer stops an agent with x", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		before, _ := w.tile("core")

		w.typeText("x")

		team.waitStatus(t, team.members["core"].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		w.waitTitle("core", "○ core EXIT")
		team.leadStopsApi(t, w) // a tile stopped by somebody else is gone by now
		after, kept := w.tile("core")
		assert.True(t, kept, "the tile stays")
		assert.Equal(t, before, after)
		assert.Contains(t, w.insideTile("core"), "awake", "its last screen stays")
		status := w.tileStatus("core")
		w.openSwitcher()
		core, listed := w.agentRow("core")
		require.True(t, listed, w.text())
		assert.Equal(t, status, core.Status)
	})

	t.Run("Closing the tile of an agent the Developer stopped", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.typeText("x")
		w.waitTitle("core", "EXIT")

		w.typeText("x")

		w.waitNoTile("core")
		w.openSwitcher()
		w.waitListed("lead", "api", "api-test", "web", "docs")
		team.requireOthersRunning(t, "core")
	})

	t.Run("An agent ends by itself", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)

		team.endsWithCode3(t, "core")

		w.waitTitle("core", "○ core EXIT 3")
		team.leadStopsApi(t, w) // a tile stopped by somebody else is gone by now
		assert.Equal(t, "EXIT 3", w.tileStatus("core"), "the tile stays")
		assert.Contains(t, w.insideTile("core"), "last words")
	})

	t.Run("The agent being typed into is stopped by another agent", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.startTyping("core")
		tools := team.toolsOf(t, "lead")
		// typeOn types "x" without a pause until the condition holds, at most for the given time.
		typeOn := func(atMost time.Duration, until func() bool) bool {
			for deadline := time.Now().Add(atMost); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				if until() {
					return true
				}
				w.typeText("x")
			}
			return false
		}

		stopped := tools.callLater(context.Background(), t, "cajex_stop_agent", map[string]any{"agent_id": team.members["core"].ID})
		closed := typeOn(agentWait, func() bool { _, shown := w.tile("core"); return !shown })

		require.True(t, closed, "the tile of core closes\n%s", w.text())
		assert.True(t, typeOn(2*time.Second, func() bool { return hasAll(w.bottom(), "core ended") }), "a message says so: %s", w.bottom())
		typeOn(2*time.Second, func() bool { return false }) // longer than the pause, but without one
		require.False(t, waitOutcome(t, stopped).IsError)
		assert.NotContains(t, w.text(), "TYPING", "the typing ended")
		team.requireOthersRunning(t, "core")
	})

	t.Run("Keys work again after a pause", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.startTyping("core")
		team.leadStops(t, "core")
		w.waitNoTile("core")

		time.Sleep(switcherPause)
		w.alt(0)

		w.waitSwitcher()
	})

	t.Run("The focused agent is stopped by another agent while the Developer navigates", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		tools := team.toolsOf(t, "lead")

		stopped := tools.callLater(context.Background(), t, "cajex_stop_agent", map[string]any{"agent_id": team.members["core"].ID})
		w.waitNoTile("core")
		w.typeText("x")

		require.False(t, waitOutcome(t, stopped).IsError)
		time.Sleep(switcherPause)
		team.requireOthersRunning(t, "core")

		next := w.waitAnyFocus()
		w.typeText("x")
		team.waitStatus(t, team.members[next].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		team.requireOthersRunning(t, "core", next)
	})

	t.Run("The Board of a focused finished agent is closed from elsewhere", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		team.starts(t, "lead", "audit", "release")
		w := team.window(t)
		team.endsWithCode3(t, "audit")
		w.goToBoard("release")
		w.waitFocus("audit")
		w.waitTitle("audit", "EXIT 3")
		tools := team.toolsOf(t, "lead")

		closed := tools.callLater(context.Background(), t, "cajex_close_board", map[string]any{"name": "release"})
		w.waitNoTile("audit")
		w.typeText("x")

		require.False(t, waitOutcome(t, closed).IsError)
		w.waitBoardTabsWithout("release")
		w.waitTile("lead") // the Board "search" is shown
		time.Sleep(switcherPause)
		team.requireOthersRunning(t, "audit")

		next := w.waitAnyFocus()
		w.typeText("x")
		team.waitStatus(t, team.members[next].ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		team.requireOthersRunning(t, "audit", next)
	})

	t.Run("The stopped agent was zoomed", func(t *testing.T) {
		t.Parallel()
		team := newSwitcherTeam(t)
		w := team.window(t)
		w.focusCore()
		w.typeText("z")
		w.waitZoomed("core")

		team.leadStops(t, "core")

		w.waitTile("lead")
		w.waitTile("api")
		w.waitNoTile("core")
		assert.NotContains(t, w.text(), "ZOOMED")
	})
}
