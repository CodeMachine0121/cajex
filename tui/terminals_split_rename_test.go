package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/tui/terminals"
)

// The window is 160 × 46: the page is 44 rows, the Terminals' area 158 × 41 from page row 3 (window row 4).
const (
	areaTopRow    = topBarHeight + terminals.ShellAreaTopRows
	leftColumn    = 5
	rightColumn   = 100
	splitTabID    = "tab-1"
	secondShellID = "sh-3"
)

func secondMain() terminals.ShellDto {
	return terminals.ShellDto{ShellID: secondShellID, ProjectID: "p1", Name: "main (2)", WorkingDirectory: "/alpha", TabID: splitTabID}
}

func leafLayout(shellID string) *terminals.SplitLayoutVo {
	return &terminals.SplitLayoutVo{ShellID: shellID}
}

func splitLayout(direction terminals.SplitDirectionVo, first, second *terminals.SplitLayoutVo) *terminals.SplitLayoutVo {
	return &terminals.SplitLayoutVo{Direction: direction, First: first, Second: second}
}

// listTabs makes the Daemon answer the project's list with these shells and tabs from now on.
func (h harness) listTabs(projectID string, shells []terminals.ShellDto, tabs ...terminals.TerminalTabVo) {
	h.shells.ExpectedCalls = slices.DeleteFunc(h.shells.ExpectedCalls, func(call *mock.Call) bool {
		return call.Method == "ListShells" && (call.Arguments[1] == projectID || call.Arguments[1] == mock.Anything)
	})
	h.shells.On("ListShells", mock.Anything, projectID).Return(shells, tabs, nil).Maybe()
}

// sideBySideWindow is the window on a tab split side by side: "main" left, "main (2)" right, "main (2)" focused and
// typed into, as a v leaves it.
func sideBySideWindow(t *testing.T) terminalsHarness {
	t.Helper()
	h := terminalsWindow(t, mainShell())
	h.runningStream(secondShellID, "")
	h.shells.On("OpenShell", mock.Anything, terminals.OpenShellDto{
		ProjectID: "p1", Columns: 79, Rows: 40, SplitOf: &terminals.ShellSplitDto{ShellID: "sh-1", Direction: terminals.SplitSideBySide},
	}).Return(secondMain(), nil).Once()
	h.press("v")
	return h
}

// click presses the left button at a cell of the window.
func (h harness) click(column, row int) {
	_, cmd := h.model.Update(tea.MouseClickMsg{X: column, Y: row, Button: tea.MouseLeft})
	settle(h.model, cmd)
}

// rowAt is a window row, whitespace kept.
func (h harness) rowAt(row int) string { return h.lines()[row] }

func TestTerminalsPage_Splitting(t *testing.T) {
	t.Run("Success: v splits side by side, the new Terminal on the right, focused and typed into", func(t *testing.T) {
		h := sideBySideWindow(t)

		nameRow := h.rowAt(areaTopRow)
		assert.True(t, strings.HasPrefix(nameRow, "  main "), nameRow)
		assert.Contains(t, nameRow, "│ main (2)")
		assert.Contains(t, nameRow, "TYPING · ctrl+g to leave")
		assert.Contains(t, h.tabRow(), " main (2)  × ", "the tab reads its Focused Terminal")
		assert.True(t, h.isTyping())
		h.typeText("x")
		assert.Eventually(t, func() bool { return h.typed.of(secondShellID) == "x" }, 5*time.Second, 5*time.Millisecond)
		assert.Equal(t, "│", string([]rune(h.rowAt(areaTopRow + 5))[1+78]), "a divider column separates the halves")
	})
	t.Run("Success: s splits stacked, the new Terminal below, in the same worktree", func(t *testing.T) {
		h := terminalsWindow(t, workerShell())
		lower := terminals.ShellDto{ShellID: "sh-4", ProjectID: "p1", Name: "auth-worker (2)", WorktreeID: "w1", WorkingDirectory: "/home/dev/alpha/.worktrees/w1", TabID: "sh-2"}
		h.runningStream("sh-4", "")
		h.shells.On("OpenShell", mock.Anything, terminals.OpenShellDto{
			ProjectID: "p1", Columns: 158, Rows: 20, SplitOf: &terminals.ShellSplitDto{ShellID: "sh-2", Direction: terminals.SplitStacked},
		}).Return(lower, nil).Once()

		h.press("s")

		assert.True(t, strings.HasPrefix(h.rowAt(areaTopRow), "  auth-worker "), h.rowAt(areaTopRow))
		assert.True(t, strings.HasPrefix(h.rowAt(areaTopRow+20), "  auth-worker (2)"), h.rowAt(areaTopRow+20))
		assert.Contains(t, h.tabRow(), " auth-worker (2)  × ")
		assert.True(t, h.isTyping())
	})
	t.Run("Success: h and ← focus the left Terminal, l and → the right one, and the focus stops at the edge", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.press("ctrl+g")

		h.press("h")
		assert.Contains(t, h.tabRow(), " main  × ")
		h.press("h")
		assert.Contains(t, h.tabRow(), " main  × ", "the left Terminal stays focused")
		h.press("right")
		assert.Contains(t, h.tabRow(), " main (2)  × ")
		h.press("left", "l")
		assert.Contains(t, h.tabRow(), " main (2)  × ")
		assert.False(t, h.isTyping())
	})
	t.Run("Success: splits nest: s on the right half gives one on the left and two stacked on the right", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.press("ctrl+g")
		third := terminals.ShellDto{ShellID: "sh-5", ProjectID: "p1", Name: "main (3)", WorkingDirectory: "/alpha", TabID: splitTabID}
		h.runningStream("sh-5", "")
		h.shells.On("OpenShell", mock.Anything, terminals.OpenShellDto{
			ProjectID: "p1", Columns: 79, Rows: 20, SplitOf: &terminals.ShellSplitDto{ShellID: secondShellID, Direction: terminals.SplitStacked},
		}).Return(third, nil).Once()

		h.press("s")

		assert.Contains(t, h.rowAt(areaTopRow), "│ main (2)")
		assert.Contains(t, h.rowAt(areaTopRow+20), "│ main (3)")
		assert.True(t, strings.HasPrefix(h.rowAt(areaTopRow+20), "  "), "the left Terminal goes on beside both")
	})
	t.Run("Fail: a split with no room is refused and the tab keeps its Terminals", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.resize(42, 30)

		h.press("v")

		assert.Contains(t, h.bottomLine(), "no room to split this terminal")
		h.shells.AssertNotCalled(t, "OpenShell", mock.Anything, mock.Anything)
		assert.Contains(t, h.tabRow(), " main  × ")
	})
	t.Run("Fail: a split the Daemon refuses leaves the tab unchanged and says why", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("OpenShell", mock.Anything, mock.Anything).Return(terminals.ShellDto{}, errors.New("project is not open")).Once()

		h.press("v")

		assert.Contains(t, h.bottomLine(), "project is not open")
		assert.Contains(t, h.tabRow(), " main  × ")
		assert.False(t, h.isTyping())
	})
	t.Run("Success: the Daemon's layout is drawn after a list, the window reopened", func(t *testing.T) {
		h := newHarness(t)
		for _, id := range []string{"sh-1", secondShellID, "sh-5"} {
			h.runningStream(id, "")
		}
		third := terminals.ShellDto{ShellID: "sh-5", ProjectID: "p1", Name: "tests", WorkingDirectory: "/alpha", TabID: splitTabID}
		h.listTabs("p1", []terminals.ShellDto{mainShell(), secondMain(), third}, terminals.TerminalTabVo{
			TabID: splitTabID, Layout: *splitLayout(terminals.SplitSideBySide, leafLayout("sh-1"), splitLayout(terminals.SplitStacked, leafLayout(secondShellID), leafLayout("sh-5"))),
		})
		h.show(alphaWith())

		h.press("alt+2")

		assert.True(t, strings.HasPrefix(h.rowAt(areaTopRow), "  main "), h.rowAt(areaTopRow))
		assert.Contains(t, h.rowAt(areaTopRow), "│ main (2)")
		assert.Contains(t, h.rowAt(areaTopRow+20), "│ tests")
		assert.Contains(t, h.tabRow(), " main  × ", "the focus starts on the first Terminal")
		assert.Len(t, slices.DeleteFunc(strings.Split(h.tabRow(), "×"), func(part string) bool { return !strings.Contains(part, "main") }), 1, "one tab")
	})
	t.Run("Success: a Terminal of the split that ends gives its half back; typing into it ends", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.listTabs("p1", []terminals.ShellDto{mainShell()}, terminals.TerminalTabVo{TabID: splitTabID, Layout: *leafLayout("sh-1")})

		h.refreshShells()

		assert.NotContains(t, h.tabRow(), "main (2)")
		assert.NotContains(t, h.rowAt(areaTopRow), "│", "main fills the whole tab, with no name line")
		assert.False(t, h.isTyping())
		assert.Contains(t, h.bottomLine(), "main (2) ended")
	})
	t.Run("Success: closing a tab whose Terminal the Daemon already let go of says nothing", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.press("ctrl+g")
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()
		h.shells.On("CloseShell", mock.Anything, secondShellID).Return(domainerror.New(domainerror.NotFound, "shell not found")).Once()

		h.pressKeys(ctrlW)

		assert.NotContains(t, h.bottomLine(), "shell not found")
		assert.Contains(t, h.screen(), "No terminals · ctrl+t opens one")
	})
	t.Run("Success: ctrl+w closes every Terminal of the tab", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.press("ctrl+g")
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()
		h.shells.On("CloseShell", mock.Anything, secondShellID).Return(nil).Once()

		h.pressKeys(ctrlW)

		assert.Contains(t, h.screen(), "No terminals · ctrl+t opens one")
		h.shells.AssertExpectations(t)
	})
}

func TestTerminalsPage_Clicks(t *testing.T) {
	// The tab row starts one column in: " main  × " (9 columns), two blank, " auth-worker  × " (16), two blank, "+ new terminal".
	const (
		workerTabColumn = 14
		mainCloseColumn = 8
		newColumn       = 31
		tabRow          = topBarHeight
	)
	t.Run("Success: a click on a tab makes it current and leaves typing", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		h.press("enter")

		h.click(workerTabColumn, tabRow)

		assert.True(t, strings.HasSuffix(h.tabRow(), "~/alpha/.worktrees/w1"), h.tabRow())
		assert.False(t, h.isTyping())
	})
	t.Run("Success: a click on a tab's × closes that tab", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()

		h.click(mainCloseColumn, tabRow)

		assert.NotContains(t, h.tabRow(), " main ")
		assert.Contains(t, h.tabRow(), " auth-worker  × ")
		h.shells.AssertCalled(t, "CloseShell", mock.Anything, "sh-1")
	})
	t.Run("Success: a click on + new terminal opens the place chooser", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())

		h.click(newColumn, tabRow)

		assert.Contains(t, h.screen(), "New terminal")
		assert.Contains(t, h.screen(), "project folder  /alpha")
	})
	t.Run("Success: a click past the tabs does nothing", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())

		h.click(120, tabRow)

		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"))
		assert.NotContains(t, h.screen(), "New terminal")
	})
	t.Run("Success: a click inside a Terminal focuses it without typing", func(t *testing.T) {
		h := sideBySideWindow(t)

		h.click(leftColumn, areaTopRow+5)

		assert.Contains(t, h.tabRow(), " main  × ")
		assert.False(t, h.isTyping())
		h.click(rightColumn, areaTopRow)
		assert.Contains(t, h.tabRow(), " main (2)  × ", "a click on a name line focuses too")
	})
}

func TestTerminalsPage_Renaming(t *testing.T) {
	renamed := mainShell()
	renamed.Name = "tests"
	clearName := []string{"backspace", "backspace", "backspace", "backspace"}
	t.Run("Success: n renames the Focused Terminal", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("RenameShell", mock.Anything, "sh-1", "tests").Return(renamed, nil).Once()

		h.press("n")
		assert.Contains(t, h.screen(), "Rename terminal")
		assert.Equal(t, " enter save · esc cancel", h.bottomLine())
		h.press(clearName...)
		h.typeText("tests")
		h.press("enter")

		assert.NotContains(t, h.screen(), "Rename terminal")
		assert.Contains(t, h.tabRow(), " tests  × ")
		assert.Empty(t, h.typed.of("sh-1"), "the name never reaches the shell")
	})
	t.Run("Success: a renamed Terminal reads its name on its top line in a split", func(t *testing.T) {
		h := sideBySideWindow(t)
		h.press("ctrl+g")
		renamedSecond := secondMain()
		renamedSecond.Name = "tests"
		h.shells.On("RenameShell", mock.Anything, secondShellID, "tests").Return(renamedSecond, nil).Once()

		h.press("n")
		h.press("backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace", "backspace")
		h.typeText("tests")
		h.press("enter")

		assert.Contains(t, h.rowAt(areaTopRow), "│ tests")
		assert.Contains(t, h.tabRow(), " tests  × ")
	})
	t.Run("Fail: a blank name is refused", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		h.press("n")
		h.press(clearName...)
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "a terminal name may not be blank")
		h.shells.AssertNotCalled(t, "RenameShell", mock.Anything, mock.Anything, mock.Anything)
		h.press("esc")
		assert.Contains(t, h.tabRow(), " main  × ")
	})
	t.Run("Fail: a name over 64 characters is refused and the TUI says so", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		h.press("n")
		h.typeText(strings.Repeat("x", 61))
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "a terminal name may be at most 64 characters")
		h.shells.AssertNotCalled(t, "RenameShell", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("Success: esc cancels the rename", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		h.press("n")
		h.typeText("x")
		h.press("esc")

		assert.NotContains(t, h.screen(), "Rename terminal")
		assert.Contains(t, h.tabRow(), " main  × ")
		h.shells.AssertNotCalled(t, "RenameShell", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("Success: pasted text goes into the name", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("RenameShell", mock.Anything, "sh-1", "main-tests").Return(renamed, nil).Once()

		h.press("n")
		_, cmd := h.model.Update(tea.PasteMsg{Content: "-tests"})
		settle(h.model, cmd)
		h.press("enter")

		h.shells.AssertExpectations(t)
		assert.Empty(t, h.typed.of("sh-1"))
	})
	t.Run("Fail: a rename the Daemon refuses keeps the old name and says why", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("RenameShell", mock.Anything, "sh-1", "mainx").Return(terminals.ShellDto{}, errors.New("shell is not running")).Once()

		h.press("n")
		h.typeText("x")
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "shell is not running")
		assert.Contains(t, h.tabRow(), " main  × ")
	})
	t.Run("Success: a prompt whose Terminal went away closes", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("n")

		h.listShells("p1")
		h.refreshShells()

		assert.NotContains(t, h.screen(), "Rename terminal")
		assert.Contains(t, h.screen(), "No terminals")
	})
}
