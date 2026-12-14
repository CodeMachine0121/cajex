package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/window"
)

func alphaWithBoards(boards []window.BoardDto, agents ...window.AgentDto) window.WindowSnapshotDto {
	snapshot := alphaWith(agents...)
	snapshot.Boards = boards
	return snapshot
}

func boardAgent(id, parentID, boardID string, created int64) window.AgentDto {
	member := liveAgent(id, parentID, created)
	member.BoardID = boardID
	return member
}

func TestModel_Boards(t *testing.T) {
	leadBoard := window.BoardDto{ID: "b-lead", Name: "lead"}
	searchBoard := window.BoardDto{ID: "b-search", Name: "search"}
	billingBoard := window.BoardDto{ID: "b-billing", Name: "billing"}

	t.Run("Tabs show in opening order, filter agents per Board, and navigate with [ ] and clicks", func(t *testing.T) {
		h := newHarness(t)
		snap := alphaWithBoards(
			[]window.BoardDto{leadBoard, searchBoard, billingBoard},
			boardAgent("main-lead", "", "b-lead", 1),
			boardAgent("search-lead", "main-lead", "b-search", 2),
			boardAgent("search-imple", "search-lead", "b-search", 3),
			boardAgent("billing-lead", "main-lead", "b-billing", 4),
		)
		h.show(snap)

		tabRow := h.lines()[1]
		assert.Contains(t, tabRow, "lead 1")
		assert.Contains(t, tabRow, "search 2")
		assert.Contains(t, tabRow, "billing 1")
		assert.Less(t, strings.Index(tabRow, "lead"), strings.Index(tabRow, "search"))
		assert.Less(t, strings.Index(tabRow, "search"), strings.Index(tabRow, "billing"))

		// lead shows only main-lead.
		assert.Contains(t, h.screen(), "● main-lead RUN")
		assert.NotContains(t, h.screen(), "● search-lead RUN")

		// [ at the first Board stays there.
		h.press("[")
		assert.Contains(t, h.screen(), "● main-lead RUN")

		// ] moves to search; billing-lead is hidden.
		h.press("]")
		assert.Contains(t, h.screen(), "● search-lead RUN")
		assert.Contains(t, h.screen(), "● search-imple RUN")
		assert.NotContains(t, h.screen(), "● billing-lead RUN")

		// ] moves to billing; [ twice returns to lead.
		h.press("]")
		assert.Contains(t, h.screen(), "● billing-lead RUN")
		h.press("[", "[")
		assert.Contains(t, h.screen(), "● main-lead RUN")

		// Clicking the billing tab switches to billing.
		billingX := strings.Index(h.lines()[1], "billing")
		require.Greater(t, billingX, 0)
		_, cmd := h.model.Update(tea.MouseClickMsg{X: billingX, Y: 1, Button: tea.MouseLeft})
		settle(h.model, cmd)
		assert.Contains(t, h.screen(), "● billing-lead RUN")
	})

	t.Run("Command Palette opens a Board, goes to a Board, and starts an agent on the shown Board", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards([]window.BoardDto{leadBoard, searchBoard}, boardAgent("m1", "", "b-lead", 1)))

		releaseBoard := window.BoardDto{ID: "b-release", Name: "release"}
		h.daemon.On("OpenBoard", mock.Anything, "p1", "release").Return(releaseBoard, nil).Once()
		h.daemon.ExpectedCalls = slicesWithout(h.daemon.ExpectedCalls, "Snapshot")
		h.daemon.On("Snapshot", mock.Anything, "p1").Return(alphaWithBoards([]window.BoardDto{leadBoard, searchBoard, releaseBoard}, boardAgent("m1", "", "b-lead", 1)), nil).Maybe()

		h.press("ctrl+k")
		h.typeText("open board")
		h.press("enter")
		assert.Contains(t, h.screen(), "Open board")
		h.typeText("release")
		h.press("enter")

		assert.Contains(t, h.lines()[1], "release 0")
		assert.Contains(t, h.screen(), "No agents")

		// Start an agent from the Agents Page while release is shown -> StartAgentDto.Board == "release".
		h.daemon.On("ListAgentPrograms", mock.Anything).Return([]window.AgentProgramDto{
			{ID: "claude-code", DisplayName: "Claude Code", Installed: true, OfferedLevels: []string{"auto"}, Default: true},
		}, nil).Once()
		h.daemon.On("StartAgent", mock.Anything, mock.MatchedBy(func(req window.StartAgentDto) bool {
			return req.ProjectID == "p1" && req.Board == "release"
		})).Return(nil).Once()

		h.press("s")
		h.press("enter") // pick program
		h.press("enter") // submit form
		h.daemon.AssertExpectations(t)

		// Command Palette "Go to board: search" switches to search.
		h.press("ctrl+k")
		h.typeText("search")
		assert.Contains(t, h.screen(), "Go to board: search")
		h.press("enter")
		assert.Contains(t, h.lines()[1], "search 0")
	})

	t.Run("Closing a Board asks to confirm with live count; declining changes nothing; confirming closes", func(t *testing.T) {
		h := newHarness(t)
		snap := alphaWithBoards(
			[]window.BoardDto{leadBoard, searchBoard},
			boardAgent("m1", "", "b-lead", 1),
			boardAgent("s1", "m1", "b-search", 2),
		)
		h.show(snap)

		// Switch to search and open close confirmation.
		h.press("]")
		h.press("ctrl+k")
		h.typeText("close board")
		h.press("enter")
		assert.Contains(t, h.screen(), "Close board search? 1 live agent will be stopped.")

		// Declining changes nothing.
		h.press("n")
		assert.NotContains(t, h.screen(), "Close board search?")
		h.daemon.AssertNotCalled(t, "CloseBoard", mock.Anything, mock.Anything, mock.Anything)

		// Confirming calls CloseBoard with the exact Board ID (not the name), even if another Board with the same name appears.
		h.daemon.On("CloseBoard", mock.Anything, "p1", "b-search").Return(nil).Once()
		h.daemon.ExpectedCalls = slicesWithout(h.daemon.ExpectedCalls, "Snapshot")
		h.daemon.On("Snapshot", mock.Anything, "p1").Return(alphaWithBoards([]window.BoardDto{leadBoard}, boardAgent("m1", "", "b-lead", 1)), nil).Maybe()
		h.press("ctrl+k")
		h.typeText("close board")
		h.press("enter")
		// Simulate a concurrent replacement Board with the same name before pressing y.
		h.show(alphaWithBoards([]window.BoardDto{leadBoard, {ID: "b-search-2", Name: "search"}}, boardAgent("m1", "", "b-lead", 1)))
		h.press("y")
		h.daemon.AssertCalled(t, "CloseBoard", mock.Anything, "p1", "b-search")
	})

	t.Run("Going to an agent from Messages View switches to its Board and focuses it", func(t *testing.T) {
		h := newHarness(t)
		snap := alphaWithBoards(
			[]window.BoardDto{leadBoard, billingBoard},
			boardAgent("concierge", "", "b-lead", 1),
			boardAgent("billing-lead", "concierge", "b-billing", 2),
		)
		h.show(snap)
		h.daemon.On("Snapshot", mock.Anything, "p1").Return(snap, nil).Maybe()
		h.daemon.On("ListMessages", mock.Anything, "p1").Return([]window.MessageDto{
			{SenderAgentID: "billing-lead", SenderName: "billing-lead", RecipientAgentID: "concierge", RecipientName: "concierge", Body: "invoice ready", SentAtUnixMilli: 1000},
		}, nil)

		h.press("v")
		assert.Contains(t, h.screen(), "billing-lead → concierge")
		h.press("enter")

		assert.NotContains(t, h.screen(), "Messages ·")
		assert.Contains(t, h.screen(), "● billing-lead RUN")
		// Pressing enter now types into billing-lead (proving it is focused).
		h.press("enter")
		name, typing := h.model.page().Typing()
		assert.True(t, typing)
		assert.Equal(t, "billing-lead", name)
	})

	t.Run("When the shown Board is closed elsewhere, page moves right else left", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards(
			[]window.BoardDto{leadBoard, searchBoard, billingBoard},
			boardAgent("m1", "", "b-lead", 1),
			boardAgent("s1", "m1", "b-search", 2),
			boardAgent("b1", "m1", "b-billing", 3),
		))
		h.press("]") // on search
		assert.Contains(t, h.screen(), "● s1 RUN")

		// search disappears -> moves right to billing.
		h.show(alphaWithBoards(
			[]window.BoardDto{leadBoard, billingBoard},
			boardAgent("m1", "", "b-lead", 1),
			boardAgent("b1", "m1", "b-billing", 3),
		))
		assert.Contains(t, h.screen(), "● b1 RUN")

		// billing disappears -> moves left to lead.
		h.show(alphaWithBoards(
			[]window.BoardDto{leadBoard},
			boardAgent("m1", "", "b-lead", 1),
		))
		assert.Contains(t, h.screen(), "● m1 RUN")
	})

	t.Run("Any Board can be closed, including the first", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards([]window.BoardDto{leadBoard}, boardAgent("m1", "", "b-lead", 1)))
		h.daemon.On("CloseBoard", mock.Anything, "p1", "b-lead").Return(nil).Once()
		h.daemon.ExpectedCalls = slicesWithout(h.daemon.ExpectedCalls, "Snapshot")
		h.daemon.On("Snapshot", mock.Anything, "p1").Return(alphaWithBoards(nil, boardAgent("m1", "", "b-lead", 1)), nil).Maybe()

		h.press("ctrl+k")
		h.typeText("close board")
		h.press("enter")
		assert.Contains(t, h.screen(), "Close board lead? 1 live agent will be stopped.")
		h.press("y")

		h.daemon.AssertCalled(t, "CloseBoard", mock.Anything, "p1", "b-lead")
	})

	t.Run("A project with no Boards shows how to open one and refuses to start or close", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards(nil))

		assert.Contains(t, h.screen(), "No boards")
		assert.Contains(t, h.screen(), "press ctrl+k and choose Open board")

		h.press("s")
		assert.Contains(t, h.bottomLine(), "open a board first (ctrl+k, Open board)")
		h.daemon.AssertNotCalled(t, "ListAgentPrograms", mock.Anything)

		h.press("ctrl+k")
		h.typeText("close board")
		h.press("enter")
		assert.Contains(t, h.bottomLine(), "there is no board to close")
		h.daemon.AssertNotCalled(t, "CloseBoard", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("An agent on no Board is shown on no tab", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWithBoards([]window.BoardDto{searchBoard}, boardAgent("legacy", "", "", 1), boardAgent("s1", "", "b-search", 2)))

		assert.Contains(t, h.screen(), "● s1 RUN")
		assert.NotContains(t, h.screen(), "legacy")

		h.show(alphaWithBoards(nil, boardAgent("legacy", "", "", 1)))
		assert.Contains(t, h.screen(), "No boards")
		assert.NotContains(t, h.screen(), "legacy")
	})
}
