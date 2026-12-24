package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/agents"
	"github.com/CodeMachine0121/cajex/tui/canvas"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// team is root "r" and the agents it started, in start order.
// programs is the picker's list with the named programs installed and Claude Code the default.
func programs(installed ...string) []window.AgentProgramDto {
	all := []window.AgentProgramDto{
		{ID: "claude-code", DisplayName: "Claude Code", OfferedLevels: []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}, Default: true},
		{ID: "codex", DisplayName: "Codex", OfferedLevels: []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}},
		{ID: "opencode", DisplayName: "OpenCode", OfferedLevels: []string{"ask_every_time", "approve_edits", "approve_everything"}},
		{ID: "junie", DisplayName: "Junie", OfferedLevels: []string{"approve_edits", "approve_everything"}},
		{ID: "antigravity", DisplayName: "Antigravity", OfferedLevels: []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}},
	}
	for index := range all {
		all[index].Installed = slices.Contains(installed, all[index].ID)
	}
	return all
}

func team(names ...string) window.WindowSnapshotDto {
	agents := []window.AgentDto{liveAgent("r", "", 1)}
	for index, name := range names {
		agents = append(agents, liveAgent(name, "r", int64(index+2)))
	}
	return alphaWith(agents...)
}

func TestAgentsPage_Tiles(t *testing.T) {
	t.Run("A Degraded Agent's tile title says it gets no turn reminder; a full member's says nothing", func(t *testing.T) {
		h := newHarness(t)
		degraded := liveAgent("o", "r", 2)
		degraded.NoTurnReminder = true

		h.show(alphaWith(liveAgent("r", "", 1), degraded))

		_, _, found := h.where("● o RUN · main · no turn reminder")
		assert.True(t, found, h.screen())
		assert.Equal(t, 1, strings.Count(h.screen(), "no turn reminder"))
	})
	t.Run("The title of an agent that three tries did not wake says so", func(t *testing.T) {
		h := newHarness(t)
		silent := liveAgent("o", "r", 2)
		silent.CannotBeWoken = true

		h.show(alphaWith(liveAgent("r", "", 1), silent))

		_, _, found := h.where("● o RUN · main · cannot be woken")
		assert.True(t, found, h.screen())
		assert.Equal(t, 1, strings.Count(h.screen(), "cannot be woken"))
	})
	t.Run("A single root agent fills the page and is labelled root", func(t *testing.T) {
		h := newHarness(t)

		h.show(team())

		row, column, found := h.where("● r RUN · main")
		require.True(t, found)
		assert.Equal(t, 2, row, "the tile starts right under the Board tab row")
		assert.Equal(t, 3, column)
		lines := h.lines()
		assert.True(t, strings.HasSuffix(lines[2], " root ─┐"))
		assert.True(t, strings.HasPrefix(lines[44], "└"), "the tile reaches the row above the bottom line")
		assert.Equal(t, 160, len([]rune(lines[2])))
	})
	t.Run("A root and the two agents it started: root left, the others stacked right in start order", func(t *testing.T) {
		h := newHarness(t)

		h.show(team("a", "b"))

		rootRow, rootColumn, _ := h.where("● r RUN")
		aRow, aColumn, _ := h.where("● a RUN")
		bRow, bColumn, _ := h.where("● b RUN")
		assert.Equal(t, 2, rootRow)
		assert.Equal(t, 3, rootColumn)
		assert.Equal(t, 81+3, aColumn)
		assert.Equal(t, 81+3, bColumn)
		assert.Equal(t, 2, aRow)
		assert.Equal(t, 24, bRow)
		for _, row := range []int{2, 10, 44 - 1} {
			cells := []rune(h.lines()[row])
			assert.Equal(t, " ", string(cells[80]), "row %d: one blank column between the tiles side by side", row)
			assert.NotEqual(t, " ", string(cells[79]), "row %d: the root's right border", row)
			assert.NotEqual(t, " ", string(cells[81]), "row %d: the agents' left border", row)
		}
	})
	t.Run("A newly started agent appears by itself and takes the right half's second place", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		_, _, before := h.where("● c RUN")

		h.show(team("a", "c"))

		aRow, _, _ := h.where("● a RUN")
		cRow, cColumn, found := h.where("● c RUN")
		assert.False(t, before)
		assert.True(t, found)
		assert.Equal(t, 84, cColumn)
		assert.Less(t, aRow, cRow)
	})
	t.Run("Agents that do not fit wait in the strip", func(t *testing.T) {
		h := newHarness(t)

		h.show(team("a1", "a2", "a3", "a4"))

		for _, shown := range []string{"● a1 RUN", "● a2 RUN", "● a3 RUN"} {
			assert.Contains(t, h.screen(), shown)
		}
		_, belowTopBar, _ := strings.Cut(h.screen(), "\n")
		assert.NotContains(t, belowTopBar, "● a4 RUN ·", "a4 has no tile")
		stripRow, _, found := h.where("+1 more")
		require.True(t, found)
		assert.Equal(t, 44, stripRow, "the strip is the line above the bottom line")
		assert.Contains(t, h.lines()[44], "[ ● a4 RUN ]")
		assert.Contains(t, h.lines()[44], "tab to cycle · enter to swap in")
		row1, _, _ := h.where("● a1 RUN")
		row3, _, _ := h.where("● a3 RUN")
		assert.GreaterOrEqual(t, row3-row1, 24, "tiles are at least 12 rows tall")
	})
	t.Run("A wide window uses two columns in the right half and shows no strip", func(t *testing.T) {
		h := newHarness(t)
		h.resize(260, 46)

		h.show(team("a1", "a2", "a3", "a4"))

		_, column1, _ := h.where("● a1 RUN")
		_, column3, _ := h.where("● a3 RUN")
		assert.Equal(t, 131+3, column1)
		assert.Equal(t, 196+3, column3)
		assert.NotContains(t, h.screen(), "more")
	})
	t.Run("Two root agents form two groups side by side", func(t *testing.T) {
		h := newHarness(t)
		agents := []window.AgentDto{liveAgent("r1", "", 1), liveAgent("a", "r1", 2), liveAgent("r2", "", 3), liveAgent("b", "r2", 4)}

		h.show(alphaWith(agents...))

		r1Row, r1Column, _ := h.where("● r1 RUN")
		aRow, aColumn, _ := h.where("● a RUN")
		r2Row, r2Column, _ := h.where("● r2 RUN")
		bRow, bColumn, _ := h.where("● b RUN")
		assert.Equal(t, [2]int{2, 3}, [2]int{r1Row, r1Column})
		assert.Equal(t, [2]int{23, 3}, [2]int{aRow, aColumn})
		assert.Equal(t, [2]int{2, 84}, [2]int{r2Row, r2Column})
		assert.Equal(t, [2]int{23, 84}, [2]int{bRow, bColumn})
		assert.Equal(t, 2, strings.Count(h.screen(), " root ─┐"), "both roots are labelled root")
	})
	t.Run("An agent's output shows on its tile", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("r", "all quiet")
		snapshot := team()

		_, cmd := h.model.Update(snapshotMsg{snapshot: snapshot})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "all quiet")
	})
	t.Run("A tile never shows what an agent prints outside of it", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("r", "\x1b[2J\x1b[1;1Hevil\x1b[40;150Hcorner\x1b]0;title\x07")

		_, cmd := h.model.Update(snapshotMsg{snapshot: team()})
		settle(h.model, cmd)

		for _, line := range h.lines() {
			assert.LessOrEqual(t, len([]rune(line)), 160)
		}
		assert.Len(t, h.lines(), 46)
		assert.True(t, strings.HasPrefix(h.lines()[2], "┌"))
	})
	t.Run("The queued agent's tile says it waits", func(t *testing.T) {
		h := newHarness(t)
		queued := liveAgent("q", "r", 2)
		queued.Status, queued.QueuePosition = window.AgentStatusQueued, 1

		h.show(alphaWith(liveAgent("r", "", 1), queued))

		assert.Contains(t, h.screen(), "● q QUEUE #1")
		assert.Contains(t, h.screen(), "waiting in the spawn queue (#1)")
	})
	t.Run("An agent that is starting shows START", func(t *testing.T) {
		h := newHarness(t)
		starting := liveAgent("r", "", 1)
		starting.Status = window.AgentStatusStarting

		h.show(alphaWith(starting))

		assert.Contains(t, h.screen(), "● r START")
	})
}

func TestAgentsPage_Titles(t *testing.T) {
	t.Run("An agent in a worktree shows its branch and the lines it changed", func(t *testing.T) {
		h := newHarness(t)
		unsetCalls(&h.agents.Mock, anyCall)
		h.agents.On("SendInput", mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
		h.agents.On("ResizeAgent", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
		h.agents.On("ChangeCounts", mock.Anything, "p1", []string{"wt-1"}).Return(map[string]window.ChangeCountsVo{"wt-1": {Added: 42}}, nil)
		worker := liveAgent("auth-worker", "r", 2)
		worker.WorkingDirectory = "/alpha/.worktrees/wt-1"
		snapshot := alphaWith(liveAgent("r", "", 1), worker)
		snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/auth-worker", CheckoutPath: "/alpha/.worktrees/wt-1"}}

		h.show(snapshot)

		assert.Contains(t, h.screen(), "● auth-worker RUN · cajex/auth-worker +42 −0")
		assert.Contains(t, h.screen(), "● r RUN · main")
		assert.Equal(t, 1, strings.Count(h.screen(), " root ─┐"), "only the root agent is labelled root")
		assert.Contains(t, h.raw(), canvas.StyleEmerald.Render("+42"))
		assert.Contains(t, h.raw(), canvas.StyleRose.Render("−0"))
	})
	t.Run("A root agent in the project folder shows the folder's branch and no counts", func(t *testing.T) {
		h := newHarness(t)

		h.show(team())

		assert.Contains(t, h.screen(), "● r RUN · main")
		assert.NotContains(t, h.screen(), "+0")
	})
	t.Run("Counts refresh on the counts tick", func(t *testing.T) {
		h := newHarness(t)
		worker := liveAgent("w", "r", 2)
		worker.WorkingDirectory = "/alpha/.worktrees/wt-1"
		snapshot := alphaWith(liveAgent("r", "", 1), worker)
		snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/w", CheckoutPath: "/alpha/.worktrees/wt-1"}}
		unsetCalls(&h.agents.Mock, ofMethod("ChangeCounts"))
		h.agents.On("ChangeCounts", mock.Anything, "p1", []string{"wt-1"}).Return(map[string]window.ChangeCountsVo{"wt-1": {Added: 1, Removed: 2}}, nil).Once()
		h.agents.On("ChangeCounts", mock.Anything, "p1", []string{"wt-1"}).Return(map[string]window.ChangeCountsVo{"wt-1": {Added: 5, Removed: 6}}, nil)

		h.show(snapshot)
		assert.Contains(t, h.screen(), "+1 −2")
		_, cmd := h.model.Update(agents.CountsTickMsg{})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "+5 −6")
	})
	t.Run("A counts fetch that fails keeps the old counts", func(t *testing.T) {
		h := newHarness(t)
		worker := liveAgent("w", "r", 2)
		worker.WorkingDirectory = "/alpha/.worktrees/wt-1"
		snapshot := alphaWith(liveAgent("r", "", 1), worker)
		snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/w", CheckoutPath: "/alpha/.worktrees/wt-1"}}
		unsetCalls(&h.agents.Mock, ofMethod("ChangeCounts"))
		h.agents.On("ChangeCounts", mock.Anything, mock.Anything, mock.Anything).Return(map[string]window.ChangeCountsVo{"wt-1": {Added: 7}}, nil).Once()
		h.agents.On("ChangeCounts", mock.Anything, mock.Anything, mock.Anything).Return(nil, errors.New("down"))

		h.show(snapshot)
		_, cmd := h.model.Update(agents.CountsTickMsg{})
		settle(h.model, cmd)

		assert.Contains(t, h.screen(), "+7 −0")
	})
	t.Run("The counts tick stops while the page is hidden and starts again when it shows", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.press("alt+2")
		_, whileHidden := h.model.Update(agents.CountsTickMsg{})
		_, showAgain := h.model.Update(tea.KeyPressMsg{Code: '1', Mod: tea.ModAlt})

		assert.Nil(t, whileHidden)
		assert.NotNil(t, showAgain)
	})
}

func TestAgentsPage_Focus(t *testing.T) {
	t.Run("The first tile has focus and arrows move it between tiles", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))

		assert.Contains(t, h.raw(), canvas.StyleAmber.Render("┌─"), "the focused tile has the amber border")
		h.press("right")
		h.press("down")
		h.press("enter")
		assert.Contains(t, h.screen(), "TYPING")
		row, _, _ := h.where("TYPING")
		assert.Equal(t, 24, row, "focus went right to a, then down to b")
	})
	t.Run("hjkl move too", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))

		h.press("l", "j", "enter")

		row, _, _ := h.where("TYPING")
		assert.Equal(t, 24, row)
		h.press("ctrl+g", "h", "k", "enter")
		row, column, _ := h.where("TYPING")
		assert.Equal(t, [2]int{2, 100}, [2]int{row, column - (column - 100)}, "back on the root")
	})
	t.Run("Focus stays on the same agent when the layout changes", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))
		h.press("right", "down")

		h.show(team("a", "b", "c"))
		h.press("enter")

		name, typing := h.model.pages.Current().Typing()
		assert.True(t, typing)
		assert.Equal(t, "b", name)
	})
	t.Run("When the focused agent is gone the first tile has focus", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))
		h.press("right", "down")

		h.show(team("a"))
		h.press("enter")

		name, _ := h.model.pages.Current().Typing()
		assert.Equal(t, "r", name)
	})
	t.Run("Moving past the last tile stays put", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))

		h.press("left", "up", "down", "enter")

		name, _ := h.model.pages.Current().Typing()
		assert.Equal(t, "r", name)
	})
}

func TestAgentsPage_Zoom(t *testing.T) {
	t.Run("Zooming fills the page with one tile and restoring brings the layout back", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))
		h.press("right", "z")

		assert.Contains(t, h.screen(), "● a RUN")
		assert.NotContains(t, h.screen(), "● r RUN")
		assert.NotContains(t, h.screen(), "● b RUN")
		assert.Contains(t, h.screen(), "ZOOMED · 2 more agents · z to restore")
		assert.Equal(t, " z restore · enter type · x stop · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
		h.press("z")

		assert.Contains(t, h.screen(), "● r RUN")
		assert.Contains(t, h.screen(), "● b RUN")
		assert.NotContains(t, h.screen(), "ZOOMED")
		h.press("enter")
		name, _ := h.model.pages.Current().Typing()
		assert.Equal(t, "a", name, "the tile of a is focused again")
	})
	t.Run("One other agent is singular", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))

		h.press("z")

		assert.Contains(t, h.screen(), "ZOOMED · 1 more agent · z to restore")
	})
	t.Run("Move keys do nothing while zoomed", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		h.press("z", "right", "enter")

		name, _ := h.model.pages.Current().Typing()
		assert.Equal(t, "r", name)
	})
	t.Run("Zoom from the palette", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))

		h.press("ctrl+k")
		h.typeText("zoom")
		h.press("enter")

		assert.Contains(t, h.screen(), "ZOOMED")
	})
	t.Run("Zoom needs a tile", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		h.press("z")

		assert.Contains(t, h.bottomLine(), "select an agent first")
	})
}

func TestAgentsPage_Strip(t *testing.T) {
	five := func() window.WindowSnapshotDto { return team("a1", "a2", "a3", "a4") }

	t.Run("tab highlights the next card and the bottom line says what the strip keys do", func(t *testing.T) {
		h := newHarness(t)
		h.show(five())

		h.press("tab")

		assert.Contains(t, h.raw(), canvas.StyleAmberBold.Render("[ ● a4 RUN ]"))
		assert.Equal(t, " enter swap in · tab next · esc back · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("enter swaps the highlighted agent in and the tile's agent into the strip", func(t *testing.T) {
		h := newHarness(t)
		h.show(five())
		h.press("right") // a1

		h.press("tab", "enter")

		assert.Contains(t, h.screen(), "● a4 RUN")
		assert.NotContains(t, h.lines()[1], "● a1 RUN")
		assert.Contains(t, h.lines()[44], "[ ● a1 RUN ]")
		assert.NotContains(t, h.lines()[44], "a4")
		h.press("enter")
		name, _ := h.model.pages.Current().Typing()
		assert.Equal(t, "a4", name, "the swapped-in agent is focused")
	})
	t.Run("The swap survives a refresh", func(t *testing.T) {
		h := newHarness(t)
		h.show(five())
		h.press("right", "tab", "enter")

		h.show(five())

		assert.Contains(t, h.lines()[44], "[ ● a1 RUN ]")
	})
	t.Run("tab wraps around the cards", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a1", "a2", "a3", "a4", "a5"))

		h.press("tab", "tab")
		assert.Contains(t, h.raw(), canvas.StyleAmberBold.Render("[ ● a5 RUN ]"))
		h.press("tab")

		assert.Contains(t, h.raw(), canvas.StyleAmberBold.Render("[ ● a4 RUN ]"))
	})
	t.Run("esc and move keys end the highlight", func(t *testing.T) {
		h := newHarness(t)
		h.show(five())

		h.press("tab", "esc")
		assert.Contains(t, h.bottomLine(), "enter type")
		h.press("tab", "right")

		assert.Contains(t, h.bottomLine(), "enter type")
		assert.NotContains(t, h.raw(), canvas.StyleAmberBold.Render("[ ● a4 RUN ]"))
	})
	t.Run("tab does nothing without a strip", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))

		h.press("tab")

		assert.Contains(t, h.bottomLine(), "enter type")
	})
	t.Run("The highlight ends when the strip empties", func(t *testing.T) {
		h := newHarness(t)
		h.show(five())
		h.press("tab")

		h.show(team("a1", "a2", "a3"))

		assert.Contains(t, h.bottomLine(), "enter type")
	})
	t.Run("A narrow window truncates the strip instead of overflowing", func(t *testing.T) {
		h := newHarness(t)
		h.resize(100, 30)
		agents := []window.AgentDto{liveAgent("r1", "", 1), liveAgent("r2", "", 2), liveAgent("r3", "", 3)}

		h.show(alphaWith(agents...))

		for _, line := range h.lines() {
			assert.LessOrEqual(t, len([]rune(line)), 100)
		}
		assert.Contains(t, h.screen(), "+2 more")
	})
}

func TestAgentsPage_Typing(t *testing.T) {
	t.Run("enter starts typing: the title and the bottom line say so, and keys reach the agent", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.press("enter")

		assert.Contains(t, h.lines()[2], "TYPING · ctrl+g to leave")
		assert.Equal(t, " Every key goes to r. ctrl+g back to Cajex", h.bottomLine())
		h.typeText("hello")
		h.press("enter")
		assert.Eventually(t, func() bool { return h.input.of("r") == "hello\r" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Window keys go to the agent while typing", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		h.typeText("qa")

		assert.Eventually(t, func() bool { return h.input.of("r") == "qa" }, 2*time.Second, 5*time.Millisecond)
		assert.NotContains(t, h.screen(), "Folder")
		assert.Contains(t, h.screen(), "TYPING")
		assert.Contains(t, h.topBar(), "alpha")
	})
	t.Run("Special keys are encoded for the agent", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		h.press("up", "esc", "ctrl+c", "ctrl+k", "ctrl+p")

		assert.Eventually(t, func() bool { return h.input.of("r") == "\x1b[A\x1b\x03\x0b\x10" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Pasted text goes to the agent", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		_, cmd := h.model.Update(tea.PasteMsg{Content: "pasted text"})
		settle(h.model, cmd)

		assert.Eventually(t, func() bool { return h.input.of("r") == "pasted text" }, 2*time.Second, 5*time.Millisecond)
	})
	t.Run("Input the agent did not get is said on the bottom line", func(t *testing.T) {
		h := newHarness(t)
		unsetCalls(&h.agents.Mock, ofMethod("SendInput"))
		h.agents.On("SendInput", mock.Anything, "r", mock.Anything).Return(errors.New("agent is not running"))
		h.show(team())
		h.press("enter")

		h.typeText("x")

		assert.True(t, h.awaitLate(func() bool {
			return strings.Contains(h.bottomLine(), "r did not get 1 byte of input: agent is not running")
		}), h.bottomLine())
	})
	t.Run("ctrl+g and ctrl+] leave typing and the agent keeps running", func(t *testing.T) {
		for _, leave := range []string{"ctrl+g", "ctrl+]"} {
			t.Run(leave, func(t *testing.T) {
				h := newHarness(t)
				h.show(team())
				h.press("enter")

				h.press(leave)

				assert.NotContains(t, h.screen(), "TYPING")
				assert.Contains(t, h.bottomLine(), "enter type · z zoom")
				h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
				h.typeText("a")
				assert.NotContains(t, h.screen(), "Folder", "page keys are back, and a does nothing")
				h.press("enter")
				h.typeText("z")
				assert.Eventually(t, func() bool { return h.input.of("r") != "" }, 5*time.Second, time.Millisecond)
				assert.Equal(t, "z", h.input.of("r"), "input goes out in order, so the leave key would have come before z")
			})
		}
	})
	t.Run("The agent ending while typing returns to navigating and says so", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("x"))
		h.press("right", "enter")
		require.Contains(t, h.screen(), "TYPING")
		ended := team("x")
		ended.Agents[1].Status, ended.Agents[1].ExitCode, ended.Agents[1].ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+5

		h.show(ended)

		assert.NotContains(t, h.screen(), "TYPING")
		assert.Contains(t, h.bottomLine(), "x ended")
		assert.Contains(t, h.screen(), "○ x EXIT 0")
	})
	t.Run("Typing into an agent that has ended is refused", func(t *testing.T) {
		h := newHarness(t)
		agents := alphaWith(liveAgent("r", "", 1), liveAgent("u", "r", 2))
		agents.Agents[1].Status, agents.Agents[1].ExitCode, agents.Agents[1].ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+5
		h.show(agents)
		h.press("right", "enter")

		assert.Contains(t, h.bottomLine(), "u has ended")
		assert.NotContains(t, h.screen(), "TYPING")
	})
	t.Run("Typing into agents that cannot take input is refused with the reason", func(t *testing.T) {
		tests := []struct {
			status   window.AgentStatus
			expected string
		}{
			{window.AgentStatusQueued, "q is waiting in the spawn queue"},
			{window.AgentStatusFrozen, "q is frozen"},
			{window.AgentStatusStarting, "q is still starting"},
		}
		for _, tt := range tests {
			t.Run(string(tt.status), func(t *testing.T) {
				h := newHarness(t)
				snapshot := alphaWith(liveAgent("r", "", 1), liveAgent("q", "r", 2))
				snapshot.Agents[1].Status = tt.status
				h.show(snapshot)

				h.press("right", "enter")

				assert.Contains(t, h.bottomLine(), tt.expected)
				assert.NotContains(t, h.screen(), "TYPING")
			})
		}
	})
	t.Run("alt+2 while typing shows the Terminals page and ends typing", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		h.press("alt+2")

		assert.Contains(t, h.screen(), "No terminals")
		h.agents.AssertNotCalled(t, "StopAgent", mock.Anything, mock.Anything)
		h.press("alt+1")
		assert.NotContains(t, h.screen(), "TYPING")
	})
	t.Run("alt+1 while typing on the Agents page also ends typing, and closes an overlay", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		h.press("alt+1")
		assert.NotContains(t, h.screen(), "TYPING")
		assert.Contains(t, h.screen(), "● r RUN")
		h.press("ctrl+k")
		h.press("alt+1")

		assert.NotContains(t, h.screen(), "Cajex Everywhere")
	})
	t.Run("Enter with no tile does nothing", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		_, cmd := h.model.Update(tuitest.Key("enter"))

		assert.Nil(t, cmd)
	})
	t.Run("A screen stream that breaks while typing is reconnected and typing continues", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.press("enter")

		h.show(team())
		h.typeText("x")

		assert.Contains(t, h.screen(), "TYPING")
		assert.Eventually(t, func() bool { return h.input.of("r") == "x" }, 2*time.Second, 5*time.Millisecond)
	})
}

func TestAgentsPage_TerminalSizes(t *testing.T) {
	resized := func(h harness, agentID string, columns, rows int) bool {
		for _, call := range h.agents.Calls {
			if call.Method == "ResizeAgent" && call.Arguments.String(1) == agentID && call.Arguments.Int(2) == columns && call.Arguments.Int(3) == rows {
				return true
			}
		}
		return false
	}
	lastSize := func(h harness, agentID string) [2]int {
		var size [2]int
		for _, call := range h.agents.Calls {
			if call.Method == "ResizeAgent" && call.Arguments.String(1) == agentID {
				size = [2]int{call.Arguments.Int(2), call.Arguments.Int(3)}
			}
		}
		return size
	}

	t.Run("A single agent gets the whole page's size", func(t *testing.T) {
		h := newHarness(t)

		h.show(team())

		assert.True(t, resized(h, "r", 158, 41))
	})
	t.Run("Agents side by side get half the width", func(t *testing.T) {
		h := newHarness(t)

		h.show(team("a"))

		assert.True(t, resized(h, "r", 78, 41))
		assert.True(t, resized(h, "a", 77, 41))
	})
	t.Run("A zoomed agent gets the zoomed size and its tile size back", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a", "b"))
		h.press("right")

		h.press("z")
		assert.Equal(t, [2]int{158, 41}, lastSize(h, "a"))
		h.press("z")

		assert.Equal(t, [2]int{77, 20}, lastSize(h, "a"))
	})
	t.Run("Resizing the window resizes the agents", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.resize(120, 40)

		assert.Equal(t, [2]int{118, 35}, lastSize(h, "r"))
	})
	t.Run("An agent is never resized when its size did not change", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		count := func() int {
			total := 0
			for _, call := range h.agents.Calls {
				if call.Method == "ResizeAgent" {
					total++
				}
			}
			return total
		}
		before := count()

		h.show(team("a"))
		h.show(team("a"))

		assert.Equal(t, before, count())
	})
	t.Run("A resize the Daemon refused is tried again on the next refresh", func(t *testing.T) {
		h := newHarness(t)
		unsetCalls(&h.agents.Mock, ofMethod("ResizeAgent"))
		h.agents.On("ResizeAgent", mock.Anything, "r", 158, 41).Return(errors.New("agent is not running")).Once()
		h.agents.On("ResizeAgent", mock.Anything, "r", 158, 41).Return(nil)

		h.show(team())
		h.show(team())

		h.agents.AssertNumberOfCalls(t, "ResizeAgent", 2)
	})
	t.Run("Agents that ended or wait in the queue are not resized", func(t *testing.T) {
		h := newHarness(t)
		queued := liveAgent("q", "r", 2)
		queued.Status = window.AgentStatusQueued
		ended := liveAgent("e", "r", 3)
		ended.Status, ended.ExitCode, ended.ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+1

		h.show(alphaWith(liveAgent("r", "", 1), queued, ended))

		assert.False(t, resized(h, "q", 78, 20))
		assert.False(t, resized(h, "e", 78, 20))
		for _, call := range h.agents.Calls {
			if call.Method == "ResizeAgent" {
				assert.Equal(t, "r", call.Arguments.String(1))
			}
		}
	})
}

func TestAgentsPage_FinishedTiles(t *testing.T) {
	ending := func(code int, id string) window.WindowSnapshotDto {
		snapshot := alphaWith(liveAgent("r", "", 1), liveAgent(id, "r", 2))
		snapshot.Agents[1].Status, snapshot.Agents[1].ExitCode, snapshot.Agents[1].ExitedAtUnixMilli = window.AgentStatusExited, &code, openedAt.UnixMilli()+5
		return snapshot
	}

	t.Run("An agent that ends with code 0 keeps its tile, dimmed, with its last screen", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("u", "all done")
		h.show(team("u"))

		h.show(ending(0, "u"))

		assert.Contains(t, h.screen(), "○ u EXIT 0")
		assert.Contains(t, h.raw(), canvas.StyleMuted.Render("all done"))
	})
	t.Run("A finished tile's last screen replays when the window sees it for the first time", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("u", "all done")

		h.show(ending(0, "u"))

		assert.Contains(t, h.screen(), "all done")
	})
	t.Run("A failing exit code is shown in rose", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("u"))

		h.show(ending(1, "u"))

		assert.Contains(t, h.screen(), "○ u EXIT 1")
		assert.Contains(t, h.raw(), canvas.StyleRose.Render("EXIT 1"))
	})
	t.Run("An exit without a known code says only EXIT", func(t *testing.T) {
		h := newHarness(t)
		snapshot := ending(0, "u")
		snapshot.Agents[1].ExitCode = nil

		h.show(snapshot)

		assert.Contains(t, h.screen(), "○ u EXIT ·")
	})
	t.Run("A finished tile that is focused offers to close, and its keys are the finished ones", func(t *testing.T) {
		h := newHarness(t)
		h.show(ending(0, "u"))

		h.press("right")

		assert.Contains(t, h.screen(), " x close ─┘")
		assert.Equal(t, " x close · d review changes · [ ] board · ←↑↓→ move · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("x closes a finished tile and the other tile fills the page", func(t *testing.T) {
		h := newHarness(t)
		h.show(ending(0, "u"))
		h.press("right", "x")

		assert.NotContains(t, h.screen(), "○ u")
		row, column, _ := h.where("● r RUN")
		assert.Equal(t, [2]int{2, 3}, [2]int{row, column})
		assert.True(t, strings.HasSuffix(h.lines()[2], " root ─┐"))
		assert.Equal(t, 160, len([]rune(h.lines()[2])))
		h.show(ending(0, "u"))
		assert.NotContains(t, h.screen(), "○ u", "a closed tile stays closed across refreshes")
	})
	t.Run("x stops a running agent, whose tile then stays", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		h.agents.On("StopAgent", mock.Anything, "a").Return(nil)
		h.press("right", "x")

		h.agents.AssertCalled(t, "StopAgent", mock.Anything, "a")
		assert.Contains(t, h.bottomLine(), "stopped agent a")
		h.show(ending(0, "a"))
		assert.Contains(t, h.screen(), "○ a EXIT 0")
	})
	t.Run("A refused stop shows the Daemon's reason", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		h.agents.On("StopAgent", mock.Anything, "a").Return(errors.New("agent is not running"))

		h.press("right", "x")

		assert.Contains(t, h.bottomLine(), "✗ agent is not running")
	})
	t.Run("Stop from the palette stops the focused agent", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		h.agents.On("StopAgent", mock.Anything, "r").Return(nil)

		h.press("ctrl+k")
		h.typeText("stop")
		h.press("enter")

		h.agents.AssertCalled(t, "StopAgent", mock.Anything, "r")
	})
	t.Run("An agent that had ended before the window opened gets no tile", func(t *testing.T) {
		h := newHarness(t)
		old := liveAgent("old", "r", 2)
		old.Status, old.ExitCode, old.ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()-10_000

		h.show(alphaWith(liveAgent("r", "", 1), old))

		assert.NotContains(t, h.screen(), "old")
		assert.Contains(t, h.topBar(), "1 live")
	})
	t.Run("An agent seen live keeps its tile after it ends even if the clock says it ended earlier", func(t *testing.T) {
		h := newHarness(t)
		h.show(team("a"))
		gone := team("a")
		gone.Agents[1].Status, gone.Agents[1].ExitCode, gone.Agents[1].ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()-10_000

		h.show(gone)

		assert.Contains(t, h.screen(), "○ a EXIT 0")
	})
	t.Run("Closing the tile of a parent attaches its agents to the closest agent still shown", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("r", "", 1), liveAgent("p", "r", 2), liveAgent("c", "p", 3))
		snapshot.Agents[1].Status, snapshot.Agents[1].ExitCode, snapshot.Agents[1].ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+5
		h.show(snapshot)
		h.press("right", "x")

		assert.NotContains(t, h.screen(), "○ p")
		assert.Contains(t, h.screen(), "● c RUN")
		_, column, _ := h.where("● c RUN")
		assert.Equal(t, 84, column, "c sits in the right half next to r")
	})
	t.Run("Resumable and restart-interrupted agents show after restart with labels and without per-agent r resume", func(t *testing.T) {
		h := newHarness(t)
		resumable := liveAgent("lead", "", 1)
		resumable.Status = window.AgentStatusExited
		resumable.ExitReason = window.ExitReasonDaemonStopped
		resumable.Resumable = true
		resumable.ExitedAtUnixMilli = openedAt.UnixMilli() - 10_000

		notResumable := liveAgent("rev", "lead", 2)
		notResumable.Status = window.AgentStatusExited
		notResumable.ExitReason = window.ExitReasonInterruptedByRestart
		notResumable.Resumable = false
		notResumable.ExitedAtUnixMilli = openedAt.UnixMilli() - 10_000

		h.show(alphaWith(resumable, notResumable))

		assert.Contains(t, h.screen(), "○ lead EXIT · resumable")
		assert.Contains(t, h.raw(), canvas.StyleEmerald.Render("· resumable"))
		assert.Contains(t, h.screen(), "○ rev EXIT · cannot be resumed")
		assert.NotContains(t, h.bottomLine(), "r resume")
		assert.NotContains(t, h.screen(), "r resume")
	})
	t.Run("Strip cards show resumable and cannot be resumed", func(t *testing.T) {
		h := newHarness(t)
		a4 := liveAgent("a4", "r", 5)
		a4.Status = window.AgentStatusExited
		a4.ExitReason = window.ExitReasonDaemonStopped
		a4.Resumable = true
		a4.ExitedAtUnixMilli = openedAt.UnixMilli() - 10_000
		a5 := liveAgent("a5", "r", 6)
		a5.Status = window.AgentStatusExited
		a5.ExitReason = window.ExitReasonInterruptedByRestart
		a5.ExitedAtUnixMilli = openedAt.UnixMilli() - 10_000

		h.show(alphaWith(liveAgent("r", "", 1), liveAgent("a1", "r", 2), liveAgent("a2", "r", 3), liveAgent("a3", "r", 4), a4, a5))

		assert.Contains(t, h.lines()[44], "[ ○ a4 EXIT · resumable ]")
		assert.Contains(t, h.lines()[44], "[ ○ a5 EXIT · cannot be resumed ]")
	})
}

func TestAgentsPage_StartAndReview(t *testing.T) {
	t.Run("s opens the picker: the five programs, installed ones plain, the others dimmed and marked", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("claude-code", "codex"), nil)

		h.press("s")

		screen := h.screen()
		for _, name := range []string{"Claude Code", "Codex", "OpenCode", "Junie", "Antigravity"} {
			assert.Contains(t, screen, name)
		}
		assert.Equal(t, 3, strings.Count(screen, "not installed"), "OpenCode, Junie and Antigravity")
		assert.Contains(t, screen, "▌Claude Code", "Claude Code is chosen beforehand")
		assert.Contains(t, screen, "‹ auto ›", "auto is chosen beforehand")
	})
	t.Run("The picker says of every installed program whether its idle agents are woken", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		offered := programs("claude-code", "codex", "junie")
		offered[0].Woken, offered[0].WakeTried = true, true
		offered[1].Woken = true
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(offered, nil)

		h.press("s")

		for name, note := range map[string]string{"Claude Code": "woken", "Codex": "woken, not yet tried", "Junie": "not woken"} {
			assert.Regexp(t, name+` {2,}`+note+` `, h.screen())
		}
	})
	t.Run("A program and level are chosen, then the options; enter starts it", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("claude-code", "codex"), nil)
		started := window.StartAgentDto{ProjectID: "p1", WorkingDirectory: "/alpha", Command: "codex", Args: []string{"-p", "fix the login bug", "it's"}, PermissionLevel: "approve_everything", Board: workBoard.Name}
		h.daemon.On("StartAgent", mock.Anything, started).Return(nil)

		h.press("s", "down", "right", "enter")
		assert.Contains(t, h.screen(), "Start Codex · approve everything")
		h.press("tab")
		h.typeText(`-p "fix the login bug" 'it'\''s'`)
		h.press("enter")

		h.daemon.AssertCalled(t, "StartAgent", mock.Anything, started)
		assert.Contains(t, h.bottomLine(), "started agent Codex")
		assert.NotContains(t, h.screen(), "Start Codex")
	})
	t.Run("A program that is not installed cannot be confirmed", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("claude-code", "codex"), nil)

		h.press("s", "down", "down", "down", "enter")

		assert.Contains(t, h.screen(), "Junie is not installed")
		assert.NotContains(t, h.screen(), "Start Junie")
		h.daemon.AssertNotCalled(t, "StartAgent", mock.Anything, mock.Anything)
	})
	t.Run("The first installed program is chosen when the default is not installed", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("codex", "junie"), nil)

		h.press("s", "enter")

		assert.Contains(t, h.screen(), "Start Codex · auto")
	})
	t.Run("No installed program means nothing can start", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs(), nil)

		h.press("s", "enter")

		assert.Contains(t, h.screen(), "no agent program is installed")
		assert.NotContains(t, h.screen(), "Start Claude Code")
		h.daemon.AssertNotCalled(t, "StartAgent", mock.Anything, mock.Anything)
	})
	t.Run("A quote that is not closed keeps the form open and says why", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())
		h.daemon.On("ListAgentPrograms", mock.Anything).Return(programs("claude-code"), nil)

		h.press("s", "enter", "tab")
		h.typeText(` -p "fix it`)
		h.press("enter")

		assert.Contains(t, h.screen(), "Start Claude Code", "the form stays open to be fixed")
		assert.Contains(t, h.bottomLine(), "a quote is not closed")
		h.daemon.AssertNotCalled(t, "StartAgent", mock.Anything, mock.Anything)
	})
	t.Run("Starting an agent in a closed project is refused", func(t *testing.T) {
		h := newHarness(t)
		h.show(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha"}}})

		h.press("s")

		assert.Contains(t, h.bottomLine(), "open the project first")
		assert.NotContains(t, h.screen(), "Start agent")
	})
	t.Run("s with no project is refused", func(t *testing.T) {
		h := newHarness(t)
		h.show(window.WindowSnapshotDto{})

		h.press("s")

		assert.Contains(t, h.bottomLine(), "select a project first")
	})
	t.Run("An empty page offers to start an agent", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		assert.Equal(t, " s start · [ ] board · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("d on an agent with a worktree shows the Review page aimed at it", func(t *testing.T) {
		h := newHarness(t)
		worker := liveAgent("a", "r", 2)
		worker.WorkingDirectory = "/alpha/.worktrees/wt-1"
		snapshot := alphaWith(liveAgent("r", "", 1), worker)
		snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-1", Branch: "cajex/a", CheckoutPath: "/alpha/.worktrees/wt-1"}}
		h.show(snapshot)
		h.press("right")

		h.press("d")

		assert.Contains(t, h.screen(), "cajex/a ▾")
		assert.NotContains(t, h.screen(), "Pick a worktree to review")
		assert.Contains(t, h.raw(), lipglossOnAmber(" 3 Review "))
	})
	t.Run("d on an agent without a worktree is refused and the page stays", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.press("d")

		assert.Contains(t, h.bottomLine(), "r has no worktree to review")
		assert.Contains(t, h.screen(), "● r RUN")
	})
	t.Run("Review is not offered where there is no repository", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("r", "", 1))
		snapshot.Repositories = []window.RepositoryDto{}
		h.show(snapshot)

		h.press("d")

		assert.Contains(t, h.bottomLine(), "this agent works in no repository")
		assert.Contains(t, h.screen(), "● r RUN")
	})
	t.Run("While the repositories are not known yet, review says the agent has no worktree", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("r", "", 1))
		snapshot.Repositories, snapshot.RepositoriesKnown = nil, false
		h.show(snapshot)

		h.press("d")

		assert.Contains(t, h.bottomLine(), "r has no worktree to review")
	})
	t.Run("An Agent Tile names its Project Repository before its branch", func(t *testing.T) {
		h := newHarness(t)
		worker := liveAgent("ui-dev", "r", 2)
		worker.WorkingDirectory = "/trees/alpha/frontend/feature/login"
		snapshot := alphaWith(liveAgent("r", "", 1), worker)
		snapshot.Repositories = []window.RepositoryDto{{Place: "frontend", Folder: "/alpha/frontend"}}
		snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "wt-ui", Branch: "feature/login", CheckoutPath: worker.WorkingDirectory, RepositoryPlace: "frontend"}}

		h.show(snapshot)

		assert.Contains(t, h.screen(), "ui-dev RUN · frontend · feature/login")
	})
	t.Run("d with no tile is refused", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		h.press("d")

		assert.Contains(t, h.bottomLine(), "select an agent first")
	})
	t.Run("Review changes from the palette goes the same way", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		h.press("ctrl+k")
		h.typeText("review")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "r has no worktree to review")
	})
	t.Run("x with no tile is refused", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())

		h.press("x")

		assert.Contains(t, h.bottomLine(), "select an agent first")
	})
}

func TestAgentsPage_Streams(t *testing.T) {
	t.Run("Switching project stops the old project's streams and clears zoom", func(t *testing.T) {
		h := newHarness(t)
		beta := window.ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
		two := func(agents ...window.AgentDto) window.WindowSnapshotDto {
			return window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, beta}, Agents: agents}
		}
		h.show(two(liveAgent("a1", "", 1)))
		h.press("z")
		other := liveAgent("b1", "", 2)
		other.ProjectID, other.WorkingDirectory = "p2", "/beta"
		h.daemon.On("Snapshot", mock.Anything, "p2").Return(window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p2", Projects: two().Projects, Agents: []window.AgentDto{liveAgent("a1", "", 1), other}}, nil)
		h.expectStream("b1", "beta screen")

		h.press("ctrl+p", "down", "enter")

		assert.Contains(t, h.screen(), "beta screen")
		assert.NotContains(t, h.screen(), "ZOOMED")
		assert.NotContains(t, h.screen(), "a1")
	})
	t.Run("A closed finished tile stays closed after switching to another project and back", func(t *testing.T) {
		h := newHarness(t)
		beta := window.ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
		ended := liveAgent("u", "r", 2)
		ended.Status, ended.ExitCode, ended.ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+5
		snapshot := window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, beta}, Agents: []window.AgentDto{liveAgent("r", "", 1), ended}}
		h.show(snapshot)
		h.press("right", "x")
		require.NotContains(t, h.screen(), "EXIT 0")
		h.daemon.On("Snapshot", mock.Anything, "p2").Return(window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p2", Projects: snapshot.Projects, Agents: snapshot.Agents}, nil)

		h.press("ctrl+p", "down", "enter")
		h.press("ctrl+p", "up", "enter")
		h.show(snapshot)

		assert.NotContains(t, h.screen(), "EXIT 0")
	})
	t.Run("Names with escape sequences are drawn without them", func(t *testing.T) {
		h := newHarness(t)
		hostile := liveAgent("r", "", 1)
		hostile.Name = "evil\x1b[2Jname\x1b]0;title\x07"
		project := alphaProject
		project.Name = "proj\x1b[2Jname"
		snapshot := window.WindowSnapshotDto{Boards: []window.BoardDto{workBoard}, ProjectID: "p1", Projects: []window.ProjectDto{project}, Agents: []window.AgentDto{hostile}}

		h.show(snapshot)
		h.press("ctrl+p")

		assert.Contains(t, h.screen(), "evilname")
		assert.Contains(t, h.screen(), "projname")
		assert.NotContains(t, h.model.View().Content, "\x1b[2J")
		assert.NotContains(t, h.model.View().Content, "\x1b]0;")
	})
	t.Run("A live agent whose stream ended is reconnected on the next refresh", func(t *testing.T) {
		h := newHarness(t)
		h.expectStream("r", "first")
		_, cmd := h.model.Update(snapshotMsg{snapshot: team()})
		settle(h.model, cmd)
		require.Contains(t, h.screen(), "first")

		unsetCalls(&h.agents.Mock, ofMethod("StreamOutput"))
		h.expectStream("r", "second")
		_, again := h.model.Update(snapshotMsg{snapshot: team()})
		settle(h.model, again)

		h.agents.AssertNumberOfCalls(t, "StreamOutput", 2)
		assert.Contains(t, h.screen(), "second")
	})
	t.Run("A finished agent's stream is not reconnected", func(t *testing.T) {
		h := newHarness(t)
		snapshot := alphaWith(liveAgent("r", "", 1))
		snapshot.Agents[0].Status, snapshot.Agents[0].ExitCode, snapshot.Agents[0].ExitedAtUnixMilli = window.AgentStatusExited, new(int), openedAt.UnixMilli()+5

		h.show(snapshot)
		h.show(snapshot)

		h.agents.AssertNumberOfCalls(t, "StreamOutput", 1)
	})
	t.Run("Output of a replaced stream is ignored", func(t *testing.T) {
		h := newHarness(t)
		h.show(team())

		replaced, _ := screen.NewOutputStream("r", screen.NewTerminalScreenDomain(10, 3), nil)
		ghost, _ := screen.NewOutputStream("ghost", screen.NewTerminalScreenDomain(10, 3), nil)
		t.Cleanup(replaced.Close)
		t.Cleanup(ghost.Close)

		_, cmd := h.model.Update(screen.OutputMsg{Stream: replaced, Data: []byte("stale")})
		_, noStream := h.model.Update(screen.OutputMsg{Stream: ghost, Data: []byte("stale")})
		h.model.Update(screen.OutputEndedMsg{Stream: ghost})

		assert.Nil(t, cmd)
		assert.Nil(t, noStream)
		assert.NotContains(t, h.screen(), "stale")
	})
}

// textCursor is where the window puts the terminal's cursor, and false when it hides it.
func textCursor(h harness) ([2]int, bool) {
	cursor := h.model.View().Cursor
	if cursor == nil {
		return [2]int{}, false
	}
	return [2]int{cursor.X, cursor.Y}, true
}

// cellAfter is the window cell right after the first appearance of text: column and row.
func cellAfter(h harness, text string) [2]int {
	for row, line := range h.lines() {
		if before, _, found := strings.Cut(line, text); found {
			return [2]int{ansi.StringWidth(before) + ansi.StringWidth(text), row}
		}
	}
	h.t.Fatalf("%q is not on the screen:\n%s", text, h.screen())
	return [2]int{}
}

func TestAgentsPage_TextCursor(t *testing.T) {
	tests := []struct {
		name      string
		snapshot  window.WindowSnapshotDto
		agentID   string
		output    string
		keys      []string
		wantShown bool
		// wantHidden is whether the window keeps its cursor hidden on the cell: the agent draws a cursor of its own.
		wantHidden bool
		wantAfter  string
	}{
		{
			name:     "Typing puts the cursor where the agent left it, so an input method composes in place",
			snapshot: team(), agentID: "r", output: "\x1b[3;5Hab", keys: []string{"enter"},
			wantShown: true, wantAfter: "ab",
		},
		{
			name:     "Wide characters move the cursor two cells each",
			snapshot: team(), agentID: "r", output: "\x1b[2;1H❯ 幫我", keys: []string{"enter"},
			wantShown: true, wantAfter: "❯ 幫我",
		},
		{
			name:     "The cursor follows the agent into a tile that is not the first",
			snapshot: team("x"), agentID: "x", output: "\x1b[4;2Hxy", keys: []string{"right", "enter"},
			wantShown: true, wantAfter: "xy",
		},
		{
			name:     "No cursor while navigating",
			snapshot: team(), agentID: "r", output: "ab",
			wantShown: false,
		},
		{
			name:     "No cursor after leaving typing",
			snapshot: team(), agentID: "r", output: "ab", keys: []string{"enter", "ctrl+g"},
			wantShown: false,
		},
		{
			name:     "An agent that hides its cursor and draws its own (Junie) gets the cell, kept hidden, for the input method",
			snapshot: team(), agentID: "r", output: "\x1b[?25l\x1b[3;5H\x1b[48;2;95;215;135m \x1b[0m\x1b[3;5Hab", keys: []string{"enter"},
			wantShown: true, wantHidden: true, wantAfter: "ab",
		},
		{
			name:     "An agent that shows its cursor again gets a visible cursor",
			snapshot: team(), agentID: "r", output: "\x1b[?25l\x1b[?25h\x1b[2;1Hcd", keys: []string{"enter"},
			wantShown: true, wantAfter: "cd",
		},
		{
			name:     "No cursor while the command palette is open",
			snapshot: team(), agentID: "r", output: "ab\x1b[?25l", keys: []string{"enter", "ctrl+g", "ctrl+k"},
			wantShown: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.expectStream(tt.agentID, tt.output)
			h.show(tt.snapshot)
			h.press(tt.keys...)

			position, shown := textCursor(h)

			require.Equal(t, tt.wantShown, shown)
			assert.Equal(t, tt.wantHidden, h.model.CursorHidden())
			if tt.wantShown {
				assert.Equal(t, cellAfter(h, tt.wantAfter), position)
			}
		})
	}
}
