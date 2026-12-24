package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

var (
	searchBoard  = window.BoardDto{ID: "b-search", Name: "search"}
	releaseBoard = window.BoardDto{ID: "b-release", Name: "release"}
)

// searchAndRelease is Board "search" with lead, what it started and what api started, and Board "release" with pack, notes
// and audit, which lead started.
func searchAndRelease() window.WindowSnapshotDto {
	return alphaWithBoards([]window.BoardDto{searchBoard, releaseBoard},
		boardAgent("lead", "", searchBoard.ID, 1), boardAgent("core", "lead", searchBoard.ID, 2), boardAgent("api", "lead", searchBoard.ID, 3),
		boardAgent("web", "lead", searchBoard.ID, 4), boardAgent("docs", "lead", searchBoard.ID, 5), boardAgent("api-test", "api", searchBoard.ID, 6),
		boardAgent("pack", "", releaseBoard.ID, 7), boardAgent("notes", "pack", releaseBoard.ID, 8), boardAgent("audit", "lead", releaseBoard.ID, 9))
}

// bigTeam is lead and 24 agents it started, more than a small window has rows for.
func bigTeam() window.WindowSnapshotDto {
	var names []string
	for index := range 24 {
		names = append(names, fmt.Sprintf("agent-%02d", index+1))
	}
	return team(names...)
}

// ended is the snapshot after an agent ended for a reason.
func ended(snapshot window.WindowSnapshotDto, agentID, reason string, code int) window.WindowSnapshotDto {
	snapshot.Agents = slices.Clone(snapshot.Agents)
	index := slices.IndexFunc(snapshot.Agents, func(agent window.AgentDto) bool { return agent.AgentID == agentID })
	agent := &snapshot.Agents[index]
	agent.Status, agent.ExitReason, agent.ExitCode, agent.ExitedAtUnixMilli = window.AgentStatusExited, reason, &code, openedAt.UnixMilli()+5
	return snapshot
}

func stoppedAgent(snapshot window.WindowSnapshotDto, agentID string) window.WindowSnapshotDto {
	return ended(snapshot, agentID, window.ExitReasonStopped, 143)
}

// newSwitcherHarness shows searchAndRelease in a window with tiles for lead, core and api only, lead focused; pause lets
// time pass without a key.
func newSwitcherHarness(t *testing.T) (h harness, pause func(time.Duration)) {
	now := openedAt
	h = newHarness(t, func(cfg *Config) { cfg.Clock = func() time.Time { return now } })
	h.resize(122, 32)
	h.show(searchAndRelease())
	return h, func(length time.Duration) { now = now.Add(length) }
}

// listed are the rows of the open Agent Switcher below its query, without its border.
func (h harness) listed() []string {
	h.t.Helper()
	var rows []string
	isInside := false
	for _, line := range h.lines() {
		start := strings.Index(line, "┌─ Agents ─")
		switch {
		case start >= 0:
			isInside = true
		case isInside:
			cells := []rune(line)
			column := (len(cells) - min(widestAgentSwitcher, len(cells)-2)) / 2
			if cells[column] == '└' {
				return rows[2:]
			}
			rows = append(rows, strings.TrimRight(string(cells[column+1:len(cells)-column-1]), " │"))
		}
	}
	h.t.Fatalf("no agent switcher is open:\n%s", h.screen())
	return nil
}

func (h harness) isSwitcherOpen() bool { return h.model.isPopUpOpen(FocusAgentSwitcher) }

// highlightedAgent is the agent the Agent Switcher highlights, by the row that starts with the bar.
func (h harness) highlightedAgent() string {
	h.t.Helper()
	for _, row := range h.listed() {
		if strings.HasPrefix(row, "▌") {
			return strings.Fields(row[strings.IndexAny(row, "●○"):])[1]
		}
	}
	return ""
}

// focused is the agent whose tile enter types into, seen by typing and leaving again.
func (h harness) focused() string {
	h.t.Helper()
	h.press("enter")
	name, typing := h.model.pages.Current().Typing()
	require.True(h.t, typing, h.screen())
	h.press("ctrl+g")
	return name
}

// choose opens the Agent Switcher and goes to the agent with this name.
func (h harness) choose(name string) {
	h.press("alt+0")
	h.typeText(name)
	require.Equal(h.t, name, h.highlightedAgent())
	h.press("enter")
	require.False(h.t, h.isSwitcherOpen())
}

// placeOf is where the agent's tile title starts; false when it has no tile.
func (h harness) placeOf(name string) ([2]int, bool) {
	for _, dot := range []string{"● ", "○ "} {
		if row, column, found := h.where(dot + name + " "); found {
			return [2]int{row, column}, true
		}
	}
	return [2]int{}, false
}

func TestAgentSwitcher_Open(t *testing.T) {
	t.Run("alt+0 opens it on every page with the focused agent highlighted", func(t *testing.T) {
		for _, pageKey := range []string{"alt+1", "alt+2", "alt+3"} {
			h, _ := newSwitcherHarness(t)
			h.press(pageKey)
			if pageKey == "alt+3" {
				h.press("esc") // the Review page asks for a worktree first
			}

			h.press("alt+0")

			assert.Equal(t, "lead", h.highlightedAgent(), pageKey)
			assert.Contains(t, h.listed()[1], "current")
			assert.Equal(t, " ↑↓ select · enter go to agent · esc close", h.bottomLine())
			assert.Contains(t, h.screen(), "find an agent")
		}
	})
	t.Run("While typing alt+0 goes to the agent; after ctrl+g it opens", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("enter", "alt+0")

		assert.False(t, h.isSwitcherOpen())
		assert.Eventually(t, func() bool { return h.input.of("lead") == "\x1b0" }, 2*time.Second, 5*time.Millisecond)

		h.press("ctrl+g", "alt+0")
		assert.True(t, h.isSwitcherOpen())
	})
	t.Run("An open Command Palette stays", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("ctrl+k", "alt+0")

		assert.True(t, h.model.isPopUpOpen(FocusPalette))
	})
	t.Run("A pop-up of the page stays, and the bottom line does not offer the key", func(t *testing.T) {
		tests := map[string]struct {
			open  []string
			title string
		}{
			"the worktrees of Review": {[]string{"alt+3"}, "Pick a worktree to review"},
			"the choice of Terminals": {[]string{"alt+2", "ctrl+t"}, "New terminal"},
		}
		for name, tt := range tests {
			h, _ := newSwitcherHarness(t)
			h.press(tt.open...)
			require.Contains(t, h.screen(), tt.title, name)
			before := h.screen()

			h.press("alt+0")

			assert.False(t, h.isSwitcherOpen(), name)
			assert.Equal(t, before, h.screen(), name)
			assert.NotContains(t, h.bottomLine(), "alt+0", name)
			h.press("esc", "alt+0")
			assert.True(t, h.isSwitcherOpen(), name)
		}
	})
	t.Run("Switch agent in the Command Palette opens it", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)

		h.runFromPalette("switch agent")

		assert.Equal(t, "lead", h.highlightedAgent())
	})
	t.Run("esc changes nothing", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		before := h.raw()
		h.press("alt+0", "down", "down", "down", "down")
		require.Equal(t, "web", h.highlightedAgent())

		h.press("esc")

		assert.Equal(t, before, h.raw())
	})
	t.Run("Without agents it says so, and enter keeps it open", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		h.press("alt+0", "down", "up", "enter")

		assert.Equal(t, []string{" No agents"}, h.listed())
	})
	t.Run("Without a Board it says so too", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards(nil))

		h.press("alt+0")

		assert.Equal(t, []string{" No agents"}, h.listed())
	})
}

func TestAgentSwitcher_Tree(t *testing.T) {
	t.Run("The shown Board first, each Board as a tree, with marks and status words", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)

		h.press("alt+0")

		// The columns between are the pop-up's: the oracle is what stands in a row and in which order.
		var rows []string
		for _, row := range h.listed() {
			rows = append(rows, strings.Join(strings.Fields(row), " "))
		}
		assert.Equal(t, []string{
			"search", "▌ ● lead current RUN", "├ ● core on screen RUN", "├ ● api on screen RUN", "│ └ ● api-test RUN", "├ ● web RUN", "└ ● docs RUN",
			"release", "● pack RUN", "└ ● notes RUN", "● audit by lead RUN",
		}, rows)
	})
	t.Run("The shown Board stands above one that was opened before it", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)

		h.press("]", "alt+0")

		assert.Equal(t, " release", h.listed()[0])
		assert.Equal(t, "pack", h.highlightedAgent())
		assert.Contains(t, h.screen(), " search")
	})
	t.Run("An agent whose starter is not listed hangs from the one above", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.show(stoppedAgent(searchAndRelease(), "api"))

		h.press("alt+0")

		assert.Contains(t, h.listed()[5], "└ ● api-test")
		assert.Len(t, h.listed(), 10)
		assert.NotContains(t, strings.Join(h.listed(), "\n"), "● api ")
	})
	t.Run("by names the closest listed agent on another Board", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		snapshot := searchAndRelease()
		snapshot.Agents = append(snapshot.Agents, boardAgent("licences", "api-test", releaseBoard.ID, 10))
		h.show(stoppedAgent(snapshot, "api-test"))

		h.press("alt+0")

		last := h.listed()[len(h.listed())-1]
		assert.Contains(t, last, "● licences  by api ")
	})
	t.Run("A Board without listed agents is not named, nor is an agent on no Board", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards([]window.BoardDto{searchBoard, releaseBoard}, boardAgent("legacy", "", "", 1), boardAgent("lead", "legacy", searchBoard.ID, 2)))

		h.press("alt+0")

		assert.Len(t, h.listed(), 2)
		assert.NotContains(t, h.screen(), "legacy", "not as the starter either")
	})
	t.Run("The highlighted agent is visible in a small window", func(t *testing.T) {
		for _, size := range [][2]int{{80, 24}, {60, 15}} {
			h := newHarness(t)
			h.resize(size[0], size[1])
			h.show(bigTeam())
			h.press("alt+0")
			for index := range 24 {
				h.press("down")

				require.Equal(t, fmt.Sprintf("agent-%02d", index+1), h.highlightedAgent(), "%v", size)
			}
			assert.Len(t, h.lines(), size[1])
			for _, line := range h.lines() {
				assert.LessOrEqual(t, ansi.StringWidth(line), size[0])
			}
			h.press("down")
			assert.Equal(t, "agent-24", h.highlightedAgent(), "it stops at the last one")
		}
	})
	t.Run("A name with control characters is drawn without them", func(t *testing.T) {
		h := newHarness(t)
		hostile := liveAgent("r", "", 1)
		hostile.Name = "evil\x1b[2Jname"
		h.show(alphaWith(hostile))

		h.press("alt+0")

		assert.Equal(t, "evilname", h.highlightedAgent())
		assert.NotContains(t, h.raw(), "\x1b[2J")
	})
}

func TestAgentSwitcher_FollowsTheTeam(t *testing.T) {
	open := func(t *testing.T, name string) harness {
		h, _ := newSwitcherHarness(t)
		h.press("alt+0")
		for range len(searchAndRelease().Agents) {
			if h.highlightedAgent() != name {
				h.press("down")
			}
		}
		require.Equal(t, name, h.highlightedAgent())
		return h
	}

	t.Run("A new agent is listed with the refresh that brings it, and the highlight stays", func(t *testing.T) {
		h := open(t, "web")
		snapshot := searchAndRelease()
		snapshot.Agents = append(snapshot.Agents, boardAgent("bench", "core", searchBoard.ID, 10))
		h.expectStream("bench", "")

		h.model.Update(snapshotMsg{snapshot: snapshot})

		assert.Contains(t, strings.Join(h.listed(), "\n"), "● bench")
		assert.Equal(t, "web", h.highlightedAgent())
	})
	for left, expected := range map[string]string{"web": "docs", "audit": "notes"} {
		t.Run("When "+left+" leaves, the highlight goes to "+expected, func(t *testing.T) {
			h := open(t, left)

			h.show(stoppedAgent(searchAndRelease(), left))

			assert.Equal(t, expected, h.highlightedAgent())
		})
	}
	t.Run("When the last agent leaves it says so", func(t *testing.T) {
		h := open(t, "web")

		h.show(alphaWithBoards([]window.BoardDto{searchBoard}))

		assert.Equal(t, []string{" No agents"}, h.listed())
	})
}

func TestAgentSwitcher_Filter(t *testing.T) {
	names := func(h harness) []string {
		var found []string
		for _, row := range h.listed() {
			if at := strings.IndexAny(row, "●○"); at >= 0 {
				found = append(found, strings.Fields(row[at:])[1])
			}
		}
		return found
	}

	t.Run("A match is highlighted and the agents above it stay, muted and out of reach", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("alt+0")

		h.typeText("test")

		assert.Equal(t, []string{"lead", "api", "api-test"}, names(h))
		assert.Contains(t, h.listed()[2], "└ ● api")
		assert.Contains(t, h.listed()[3], "  └ ● api-test")
		assert.Contains(t, h.raw(), canvas.StyleMuted.Render("lead"))
		assert.Contains(t, h.raw(), canvas.StyleMuted.Render("api"))
		for _, key := range []string{"up", "down"} {
			h.press(key)
			assert.Equal(t, "api-test", h.highlightedAgent())
		}
	})
	t.Run("Every word has to be in the name or the Board's name, in any case", func(t *testing.T) {
		tests := map[string][]string{
			"release":    {"pack", "notes", "audit"},
			"RELEASE pa": {"pack"},
			"search web": {"lead", "web"},
		}
		for query, expected := range tests {
			h, _ := newSwitcherHarness(t)
			h.press("alt+0")

			h.typeText(query)

			assert.Equal(t, expected, names(h), query)
		}
	})
	t.Run("Another query highlights its first match; a key that does not edit it moves nothing", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("alt+0", "down", "left")
		assert.Equal(t, "core", h.highlightedAgent())

		h.typeText("a")
		assert.Equal(t, "lead", h.highlightedAgent())
	})
	t.Run("Nothing matches", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("alt+0")

		h.typeText("zzz")
		h.press("enter")

		assert.Equal(t, []string{" No matching agents"}, h.listed())
	})
	t.Run("Pasted text filters", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("alt+0")

		h.model.Update(tea.PasteMsg{Content: "docs"})

		assert.Equal(t, "docs", h.highlightedAgent())
	})
}

func TestAgentSwitcher_GoToAgent(t *testing.T) {
	t.Run("An agent without a tile takes the focused one", func(t *testing.T) {
		for _, replaced := range []string{"lead", "core"} {
			h, _ := newSwitcherHarness(t)
			if replaced != "lead" {
				h.choose(replaced)
			}
			before, _ := h.placeOf(replaced)

			h.choose("web")

			after, _ := h.placeOf("web")
			assert.Equal(t, before, after, replaced)
			_, hasTile := h.placeOf(replaced)
			assert.False(t, hasTile, replaced)
			assert.Equal(t, "web", h.focused())
			h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
		}
	})
	t.Run("An agent with a tile only gets the focus", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		before := h.screen()

		h.choose("core")

		assert.Equal(t, before, h.screen())
		assert.Equal(t, "core", h.focused())
	})
	t.Run("A zoomed page stays zoomed, and restored the agent has the tile", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		before, _ := h.placeOf("lead")
		h.press("z")

		h.choose("web")

		assert.Contains(t, h.screen(), "ZOOMED")
		assert.Contains(t, h.screen(), "● web RUN")
		h.press("z")
		after, _ := h.placeOf("web")
		assert.Equal(t, before, after)
	})
	t.Run("The Board of the agent is shown, zoomed when the page was", func(t *testing.T) {
		for _, keys := range [][]string{nil, {"z"}} {
			h, _ := newSwitcherHarness(t)
			h.press(keys...)

			h.choose("audit")

			_, isShown := h.placeOf("audit")
			assert.True(t, isShown)
			_, isLeadShown := h.placeOf("lead")
			assert.False(t, isLeadShown)
			assert.Equal(t, len(keys) > 0, strings.Contains(h.screen(), "ZOOMED"))
			assert.Equal(t, "audit", h.focused())
		}
	})
	t.Run("From the Review page it shows the Agents page", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.press("alt+3", "esc")

		h.choose("core")

		assert.True(t, h.model.pages.ShowsBoards())
		assert.Equal(t, "core", h.focused())
	})
	t.Run("Typing starts only with enter", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("web")

		h.press("z")
		assert.Contains(t, h.screen(), "ZOOMED")
		h.press("z", "enter")
		h.typeText("go")

		assert.Eventually(t, func() bool { return h.input.of("web") == "go" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("The layout forgets the change when the agent is stopped", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		before, _ := h.placeOf("lead")
		h.choose("web")

		h.show(stoppedAgent(searchAndRelease(), "web"))

		after, _ := h.placeOf("lead")
		assert.Equal(t, before, after)
	})
	t.Run("Going to an agent from the messages follows the same rule", func(t *testing.T) {
		for sender, expected := range map[string]string{"web": "web", "docs": "core"} {
			h, _ := newSwitcherHarness(t)
			h.show(stoppedAgent(searchAndRelease(), "docs"))
			h.choose("core")
			before, _ := h.placeOf("core")
			h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{{SenderAgentID: sender, SenderName: sender, Body: "done", SentAtUnixMilli: 1}}, nil)

			h.press("v", "enter")

			after, _ := h.placeOf(expected)
			assert.Equal(t, before, after, "%s sent it", sender)
			assert.Equal(t, expected, h.focused(), "%s sent it", sender)
		}
	})
}

func TestAgentsPage_StoppedAgents(t *testing.T) {
	t.Run("The tile of an agent somebody else stopped closes", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)

		h.show(stoppedAgent(searchAndRelease(), "core"))

		_, hasTile := h.placeOf("core")
		assert.False(t, hasTile)
		h.press("alt+0")
		assert.NotContains(t, strings.Join(h.listed(), "\n"), "core")
	})
	t.Run("The tile of an agent the Developer stopped stays until x closes it", func(t *testing.T) {
		stops := map[string]func(h harness){
			"x":          func(h harness) { h.press("x") },
			"Stop agent": func(h harness) { h.runFromPalette("stop agent") },
		}
		for how, stop := range stops {
			t.Run(how, func(t *testing.T) {
				h, _ := newSwitcherHarness(t)
				h.expectStream("core", "last words")
				h.choose("core")
				h.agents.On("StopAgent", mock.Anything, "core").Return(nil).Once()

				stop(h)
				h.show(stoppedAgent(searchAndRelease(), "core"))

				assert.Contains(t, h.screen(), "○ core EXIT 143")
				h.press("alt+0")
				assert.Contains(t, h.listed()[2], "○ core")
				assert.Contains(t, h.listed()[2], "EXIT 143")
				h.press("esc", "x", "alt+0")
				assert.NotContains(t, strings.Join(h.listed(), "\n"), "core")
				h.agents.AssertNumberOfCalls(t, "StopAgent", 1)
			})
		}
	})
	t.Run("The tile stays when the refresh arrives before the answer", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("core")
		h.agents.On("StopAgent", mock.Anything, "core").Return(nil)

		h.model.Update(tuitest.Key("x")) // its command is not run yet
		h.show(stoppedAgent(searchAndRelease(), "core"))

		assert.Contains(t, h.screen(), "○ core EXIT 143")
	})
	t.Run("A stop that failed does not count as the Developer's", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("core")
		h.agents.On("StopAgent", mock.Anything, "core").Return(errors.New("no such agent"))

		h.press("x")
		assert.Contains(t, h.bottomLine(), "✗ no such agent")
		h.show(stoppedAgent(searchAndRelease(), "core"))

		_, hasTile := h.placeOf("core")
		assert.False(t, hasTile)
	})
	t.Run("An agent that ended in another way keeps its tile", func(t *testing.T) {
		for _, reason := range []string{window.ExitReasonProcessExited, window.ExitReasonStartFailed, window.ExitReasonInterruptedByRestart, window.ExitReasonDaemonStopped} {
			h, _ := newSwitcherHarness(t)

			h.show(ended(searchAndRelease(), "core", reason, 3))

			assert.Contains(t, h.screen(), "○ core EXIT 3", reason)
		}
	})
	t.Run("When the zoomed agent is stopped the other tiles are shown again", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("core")
		h.press("z")

		h.show(stoppedAgent(searchAndRelease(), "core"))

		assert.NotContains(t, h.screen(), "ZOOMED")
		assert.Contains(t, h.screen(), "● lead RUN")
		assert.Contains(t, h.screen(), "● api RUN")
	})
	t.Run("When the last agent is stopped the page says there are none", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.show(stoppedAgent(team(), "r"))

		assert.Contains(t, h.screen(), "No agents")
	})
}

func TestAgentsPage_InterruptedTyping(t *testing.T) {
	typingInto := func(t *testing.T) (harness, func(time.Duration)) {
		h, pause := newSwitcherHarness(t)
		h.choose("core")
		h.press("enter")
		return h, pause
	}

	t.Run("The tile closes, the window says so, and keys do nothing until a second without one", func(t *testing.T) {
		h, pause := typingInto(t)

		h.show(stoppedAgent(searchAndRelease(), "core"))

		_, typing := h.model.pages.Current().Typing()
		assert.False(t, typing)
		assert.Contains(t, h.bottomLine(), "core ended")
		before := h.screen()
		for _, key := range []string{"x", "q", "ctrl+c", "alt+0", "alt+2", "enter"} {
			pause(page.KeyPauseLength - time.Millisecond)
			_, cmd := h.model.Update(tuitest.Key(key))
			assert.Nil(t, cmd, key)
			assert.Equal(t, before, h.screen(), key)
		}

		pause(page.KeyPauseLength)
		h.press("alt+0")
		assert.True(t, h.isSwitcherOpen())
		h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
	})
	t.Run("A key that comes right after the refresh is held back too", func(t *testing.T) {
		h, _ := typingInto(t)

		h.model.Update(snapshotMsg{snapshot: stoppedAgent(searchAndRelease(), "core")}) // its commands are not run yet
		_, cmd := h.model.Update(tuitest.Key("x"))

		assert.Nil(t, cmd)
		h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
	})
	t.Run("The window says the name of the agent, not its id", func(t *testing.T) {
		h := newHarness(t)
		named := liveAgent("a1", "", 1)
		named.Name = "backend"
		h.show(alphaWith(named))
		h.press("enter")

		h.show(stoppedAgent(alphaWith(named), "a1"))

		assert.Contains(t, h.bottomLine(), "backend ended")
	})
	t.Run("An agent that ends by itself keeps its tile, and keys work at once", func(t *testing.T) {
		h, _ := typingInto(t)

		h.show(ended(searchAndRelease(), "core", window.ExitReasonProcessExited, 3))
		assert.Contains(t, h.bottomLine(), "core ended")
		h.press("alt+0")

		assert.Equal(t, "core", h.highlightedAgent())
	})
}

func TestAgentsPage_FocusedTileCloses(t *testing.T) {
	stopApi := func(h harness) { h.agents.On("StopAgent", mock.Anything, "api").Return(nil).Once() }

	for _, keys := range [][]string{nil, {"z"}} {
		t.Run(fmt.Sprintf("While navigating keys do nothing until a second without one, after %v", keys), func(t *testing.T) {
			h, pause := newSwitcherHarness(t)
			h.choose("core")
			h.press(keys...)

			h.model.Update(snapshotMsg{snapshot: stoppedAgent(searchAndRelease(), "core")}) // its commands are not run yet
			for _, key := range []string{"x", "x", "q"} {
				_, cmd := h.model.Update(tuitest.Key(key))
				assert.Nil(t, cmd, key)
				pause(page.KeyPauseLength - time.Millisecond)
			}
			h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)

			pause(page.KeyPauseLength)
			h.agents.On("StopAgent", mock.Anything, "lead").Return(nil).Once()
			h.press("x")
			h.agents.AssertNumberOfCalls(t, "StopAgent", 1)
		})
	}
	t.Run("A tile without the focus that closes holds nothing back", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("api")
		stopApi(h)

		h.show(stoppedAgent(searchAndRelease(), "core"))
		h.press("x")

		h.agents.AssertNumberOfCalls(t, "StopAgent", 1)
	})
	t.Run("A tile the Developer closed holds nothing back", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("api")
		stopApi(h)
		h.press("x")
		h.show(stoppedAgent(searchAndRelease(), "api"))

		h.press("x", "alt+0")

		assert.True(t, h.isSwitcherOpen())
		assert.NotContains(t, strings.Join(h.listed(), "\n"), "● api ")
	})
	t.Run("The Board of a focused finished agent is closed from elsewhere", func(t *testing.T) {
		h, pause := newSwitcherHarness(t)
		finished := ended(searchAndRelease(), "audit", window.ExitReasonProcessExited, 0)
		h.show(finished)
		h.choose("audit")

		finished.Boards = []window.BoardDto{searchBoard}
		h.show(finished)
		h.press("x")

		_, isLeadShown := h.placeOf("lead")
		assert.True(t, isLeadShown)
		h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
		pause(page.KeyPauseLength)
		h.agents.On("StopAgent", mock.Anything, "lead").Return(nil).Once()
		h.press("x")
		h.agents.AssertNumberOfCalls(t, "StopAgent", 1)
	})
	t.Run("A finished tile the Developer closes, a zoom and another project hold nothing back", func(t *testing.T) {
		actions := map[string]func(h harness){
			"closing a finished tile": func(h harness) { h.press("x") },
			"zooming":                 func(h harness) { h.press("z") },
			"changing the project":    func(h harness) { h.press("ctrl+p"); h.typeText("beta"); h.press("enter") },
		}
		for name, act := range actions {
			h, _ := newSwitcherHarness(t)
			h.daemon.On("ProjectDetails", mock.Anything, "p2").Return(window.ProjectDetailsDto{}, nil).Maybe()
			snapshot := ended(searchAndRelease(), "core", window.ExitReasonProcessExited, 0)
			snapshot.Projects = append(slices.Clone(snapshot.Projects), window.ProjectDto{ProjectID: "p2", Name: "beta", Open: true})
			h.show(snapshot)
			h.choose("core")

			act(h)
			h.show(snapshot)
			h.press("alt+0")

			assert.True(t, h.isSwitcherOpen(), name)
		}
	})
	t.Run("The project is deleted from elsewhere", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("core")
		snapshot := searchAndRelease()
		snapshot.ProjectID = "p2"
		snapshot.Projects = []window.ProjectDto{{ProjectID: "p2", Name: "beta", Open: true}}

		h.show(snapshot)
		h.press("alt+0")

		assert.False(t, h.isSwitcherOpen())
	})
	t.Run("Going to another Board holds nothing back", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)

		h.press("]", "alt+0")

		assert.Equal(t, "pack", h.highlightedAgent())
	})
	t.Run("Behind another page it holds nothing back, nor when the page is shown again", func(t *testing.T) {
		h, _ := newSwitcherHarness(t)
		h.choose("core")
		h.press("alt+2")

		h.show(stoppedAgent(searchAndRelease(), "core"))
		h.press("alt+1", "alt+0")

		assert.True(t, h.isSwitcherOpen())
	})
}

func TestAgentsPage_FocusedAgentKeepsItsTile(t *testing.T) {
	coreTestStarts := func() window.WindowSnapshotDto {
		snapshot := searchAndRelease()
		snapshot.Agents = append(snapshot.Agents, boardAgent("core-test", "core", searchBoard.ID, 10))
		return snapshot
	}
	tests := []struct {
		name    string
		focused []string // gone to one after the other
		change  func(h harness)
	}{
		{"when the agent it replaced is stopped", []string{"core", "web"}, func(h harness) { h.show(stoppedAgent(searchAndRelease(), "core")) }},
		{"when an agent that belongs before it starts", []string{"api"}, func(h harness) { h.show(coreTestStarts()) }},
		{"when the window gets smaller", []string{"api"}, func(h harness) { h.resize(80, 24) }},
	}
	for _, tt := range tests {
		focused := tt.focused[len(tt.focused)-1]
		start := func(t *testing.T) harness {
			h, _ := newSwitcherHarness(t)
			h.expectStream("core-test", "")
			for _, name := range tt.focused {
				h.choose(name)
			}
			return h
		}
		t.Run(tt.name+", and x stops it", func(t *testing.T) {
			h := start(t)
			h.agents.On("StopAgent", mock.Anything, focused).Return(nil).Once()

			tt.change(h)

			_, hasTile := h.placeOf(focused)
			assert.True(t, hasTile, h.screen())
			h.press("x")
			h.agents.AssertNumberOfCalls(t, "StopAgent", 1)
		})
		t.Run(tt.name+", and typing goes on", func(t *testing.T) {
			h := start(t)
			h.press("enter")

			tt.change(h)
			h.typeText("go")

			_, hasTile := h.placeOf(focused)
			assert.True(t, hasTile, h.screen())
			assert.Eventually(t, func() bool { return h.input.of(focused) == "go" }, 2*time.Second, 5*time.Millisecond)
		})
	}
}

func TestModel_AgentsKeyIsShown(t *testing.T) {
	for isMac, expected := range map[bool]string{true: "opt+0 agents", false: "alt+0 agents"} {
		h := newHarness(t, func(cfg *Config) { cfg.MacOptionKeys = isMac })
		snapshot := searchAndRelease()
		snapshot.Warnings = []window.RateLimitWarningDto{{ProjectID: "p1", RefusedCount: 2}}
		for _, width := range []int{80, 122, 160} {
			h.resize(width, 24)
			h.show(snapshot)
			assert.Contains(t, h.bottomLine(), expected, "%d columns", width)
			assert.Contains(t, h.bottomLine(), "enter type", "%d columns", width)
		}

		h.resize(122, 50)
		h.press("?")
		assert.Contains(t, h.screen(), expected)
		assert.NotContains(t, h.screen(), "strip")
		h.press("esc", "ctrl+k")
		h.typeText("switch agent")
		assert.Contains(t, h.screen(), strings.Fields(expected)[0], "the palette labels the key the same way")
	}
}
