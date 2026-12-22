//go:build acceptance

package acceptance

// Acceptance tests of Terminals Split & Rename (.sdd/2026-12-22-terminals-split-rename/PRD.md), the scenarios the Daemon
// can be observed for: a split opens in the same place and is named by the Terminal Name rule, renames are kept, a
// Terminal of a split that exits by itself leaves its tab, closing every Terminal of a tab removes it, and the layout and
// the names come back after a Daemon restart. The Daemon is real, its record store a file in its home so it survives the
// restart; the shells are /bin/sh in throwaway git repositories. The keys, clicks and drawing are covered by the window
// tests of tui/ (terminals_split_rename_test.go); one scenario here drives a real window end to end.

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
)

const (
	sideBySide = shellv1.SplitDirection_SPLIT_DIRECTION_SIDE_BY_SIDE
	stacked    = shellv1.SplitDirection_SPLIT_DIRECTION_STACKED
)

// trySplit asks for a new Terminal in the half of an existing one.
func (r *fcShellRig) trySplit(project, shellID string, direction shellv1.SplitDirection) (*shellv1.Shell, error) {
	res, err := r.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: r.ids[project], Size: &shellv1.ShellSize{Columns: 79, Rows: 40},
		SplitOf: &shellv1.ShellSplit{ShellId: shellID, Direction: direction},
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Shell, nil
}

// split opens a Terminal in the half of an existing one; its shell is killed after the test.
func (r *fcShellRig) split(t *testing.T, project, shellID string, direction shellv1.SplitDirection) *shellv1.Shell {
	t.Helper()
	shell, err := r.trySplit(project, shellID, direction)
	require.NoError(t, err)
	r.shellPid(t, shell.ShellId)
	return shell
}

func (r *fcShellRig) rename(shellID, name string) (*shellv1.Shell, error) {
	res, err := r.shells.RenameShell(agentCtx(), connect.NewRequest(&shellv1.RenameShellRequest{ShellId: shellID, Name: name}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Shell, nil
}

func (r *fcShellRig) tabs(t *testing.T, project string) []*shellv1.ShellTab {
	t.Helper()
	res, err := r.shells.ListShells(agentCtx(), connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: r.ids[project]}))
	require.NoError(t, err)
	return res.Msg.Tabs
}

// layoutOf writes a tab's tree with the Terminals' names: "main", "v(main | main (2))", "s(a / b)".
func layoutOf(layout *shellv1.ShellLayout, names map[string]string) string {
	switch layout.GetDirection() {
	case sideBySide:
		return "v(" + layoutOf(layout.GetFirst(), names) + " | " + layoutOf(layout.GetSecond(), names) + ")"
	case stacked:
		return "s(" + layoutOf(layout.GetFirst(), names) + " / " + layoutOf(layout.GetSecond(), names) + ")"
	}
	return names[layout.GetShellId()]
}

// layouts are the project's tabs written with their Terminals' names, in order.
func (r *fcShellRig) layouts(t *testing.T, project string) []string {
	t.Helper()
	names := map[string]string{}
	for _, s := range r.listShells(t, r.ids[project]) {
		names[s.ShellId] = s.Name
	}
	written := []string{}
	for _, tab := range r.tabs(t, project) {
		written = append(written, layoutOf(tab.GetLayout(), names))
	}
	return written
}

func TestTerminalsSplitRename_US03_Splitting(t *testing.T) {
	t.Run("v splits side by side in the same place and names the new Terminal main (2)", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		split := r.split(t, "shop", main.ShellId, sideBySide)

		assert.Equal(t, "main (2)", split.Name)
		assert.Equal(t, main.TabId, split.TabId, "main (2) is in main's tab")
		assert.Equal(t, r.shellFolder(t, main.ShellId), r.shellFolder(t, split.ShellId), "main (2) runs in the project folder")
		assert.Equal(t, []string{"v(main | main (2))"}, r.layouts(t, "shop"))
	})
	t.Run("s splits stacked in the same worktree", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		worktree := r.worktree(t, "shop", "auth-worker")
		worker := r.openShell(t, "shop", worktree.WorktreeId)

		split := r.split(t, "shop", worker.ShellId, stacked)

		assert.Equal(t, "auth-worker (2)", split.Name)
		assert.Equal(t, worktree.WorktreeId, split.WorktreeId)
		assert.Equal(t, []string{"s(auth-worker / auth-worker (2))"}, r.layouts(t, "shop"))
	})
	t.Run("Splits nest", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		right := r.split(t, "shop", main.ShellId, sideBySide)

		r.split(t, "shop", right.ShellId, stacked)

		assert.Equal(t, []string{"v(main | s(main (2) / main (3)))"}, r.layouts(t, "shop"))
	})
	t.Run("A split refused by the Daemon leaves the tab unchanged and says why", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		r.input(t, main.ShellId, "exit\n")
		r.waitShellExited(t, "shop", main.ShellId)

		_, err := r.trySplit("shop", main.ShellId, sideBySide)

		require.Error(t, err)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		assert.Equal(t, []string{"main"}, r.layouts(t, "shop"))
	})
	t.Run("A split smaller than 20 x 5 is refused", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		_, err := r.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
			ProjectId: r.ids["shop"], Size: &shellv1.ShellSize{Columns: 19, Rows: 40},
			SplitOf: &shellv1.ShellSplit{ShellId: main.ShellId, Direction: sideBySide},
		}))

		require.Error(t, err)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Contains(t, err.Error(), "no room to split this terminal")
		assert.Equal(t, []string{"main"}, r.layouts(t, "shop"))
	})
	t.Run("A Terminal of a split that exits by itself goes away and main fills the tab", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		split := r.split(t, "shop", main.ShellId, sideBySide)

		r.input(t, split.ShellId, "exit\n")

		pollUntil(t, agentWait, "main (2) to leave the tab", func() bool { return len(r.listShells(t, r.ids["shop"])) == 1 })
		assert.Equal(t, []string{"main"}, shellNames(r.listShells(t, r.ids["shop"])))
		assert.Equal(t, []string{"main"}, r.layouts(t, "shop"))
	})
	t.Run("The last Terminal of a tab that exits by itself stays as exited", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		r.input(t, main.ShellId, "exit\n")

		r.waitShellExited(t, "shop", main.ShellId)
		assert.Equal(t, []string{"main"}, r.layouts(t, "shop"), "the tab stays until it is closed")
	})
	t.Run("ctrl+w (closing every Terminal of the tab) removes the tab and ends all its shells", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		right := r.split(t, "shop", main.ShellId, sideBySide)
		below := r.split(t, "shop", right.ShellId, stacked)
		pids := []int{r.shellPid(t, main.ShellId), r.shellPid(t, right.ShellId), r.shellPid(t, below.ShellId)}

		for _, shellID := range []string{main.ShellId, right.ShellId, below.ShellId} {
			r.closeShell(t, shellID)
		}

		assert.Empty(t, r.tabs(t, "shop"))
		assert.Empty(t, r.listShells(t, r.ids["shop"]))
		for _, pid := range pids {
			waitGoneProcess(t, pid, "a shell of the closed tab")
		}
	})
	t.Run("The layout comes back after a Daemon restart", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		right := r.split(t, "shop", main.ShellId, sideBySide)
		r.split(t, "shop", right.ShellId, stacked)
		r.openShell(t, "shop", "")
		before := r.layouts(t, "shop")
		require.Equal(t, []string{"v(main | s(main (2) / main (3)))", "main (4)"}, before)

		r.restart(t)
		r.open(t, "shop")

		pollUntil(t, agentWait, "the Terminals to come back", func() bool { return len(r.listShells(t, r.ids["shop"])) == 4 })
		for _, s := range r.listShells(t, r.ids["shop"]) {
			r.shellPid(t, s.ShellId)
		}
		assert.Equal(t, before, r.layouts(t, "shop"), "the same Terminals with the same names in the same places")
	})
	t.Run("Terminals of a split whose place is gone after a restart are left out; a tab with none left is gone", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		worktree := r.worktree(t, "shop", "auth-worker")
		main := r.openShell(t, "shop", "")
		worker := r.openShell(t, "shop", worktree.WorktreeId)
		r.split(t, "shop", worker.ShellId, stacked)
		require.Equal(t, []string{"main", "s(auth-worker / auth-worker (2))"}, r.layouts(t, "shop"))
		r.daemon.Stop(t)
		gitOutput(t, r.repos["shop"], "worktree", "remove", "--force", worktree.CheckoutPath)

		r.start(t)
		r.open(t, "shop")

		requireRunningShells(t, r.listShells(t, r.ids["shop"]), "main")
		r.shellPid(t, main.ShellId)
		assert.Equal(t, []string{"main"}, r.layouts(t, "shop"))
	})
}

func TestTerminalsSplitRename_US04_Renaming(t *testing.T) {
	t.Run("A Terminal takes the Developer's name", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		renamed, err := r.rename(main.ShellId, "  tests ")

		require.NoError(t, err)
		assert.Equal(t, "tests", renamed.Name)
		assert.Equal(t, []string{"tests"}, shellNames(r.listShells(t, r.ids["shop"])))
	})
	t.Run("A renamed Terminal gives its number back", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")
		second := r.openShell(t, "shop", "")
		_, err := r.rename(second.ShellId, "tests")
		require.NoError(t, err)

		third := r.openShell(t, "shop", "")

		assert.Equal(t, "main (2)", third.Name)
	})
	t.Run("Two Terminals may share a name", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		first := r.openShell(t, "shop", "")
		second := r.openShell(t, "shop", "")

		_, firstErr := r.rename(first.ShellId, "tests")
		_, secondErr := r.rename(second.ShellId, "tests")

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Equal(t, []string{"tests", "tests"}, shellNames(r.listShells(t, r.ids["shop"])))
	})
	t.Run("A blank name is refused", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		_, err := r.rename(main.ShellId, "   ")

		require.Error(t, err)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Contains(t, err.Error(), "a terminal name may not be blank")
		assert.Equal(t, []string{"main"}, shellNames(r.listShells(t, r.ids["shop"])))
	})
	t.Run("A name over 64 characters is refused", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")

		_, err := r.rename(main.ShellId, strings.Repeat("x", 65))

		require.Error(t, err)
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Contains(t, err.Error(), "a terminal name may be at most 64 characters")
		assert.Equal(t, []string{"main"}, shellNames(r.listShells(t, r.ids["shop"])))
	})
	t.Run("An Exited Terminal cannot be renamed", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		r.input(t, main.ShellId, "exit\n")
		r.waitShellExited(t, "shop", main.ShellId)

		_, err := r.rename(main.ShellId, "tests")

		require.Error(t, err)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		assert.Equal(t, []string{"main"}, shellNames(r.listShells(t, r.ids["shop"])))
	})
	t.Run("A Terminal Name is kept across a Daemon restart", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		_, err := r.rename(main.ShellId, "tests")
		require.NoError(t, err)

		r.restart(t)
		r.open(t, "shop")

		pollUntil(t, agentWait, "the Terminal to come back", func() bool { return len(r.listShells(t, r.ids["shop"])) == 1 })
		r.shellPid(t, main.ShellId)
		assert.Equal(t, []string{"tests"}, shellNames(r.listShells(t, r.ids["shop"])))
		assert.Equal(t, "main", r.openShell(t, "shop", "").Name, "the renamed Terminal holds no number after the restart either")
	})
}

func TestTerminalsSplitRename_Window(t *testing.T) {
	t.Run("A split made in the window comes back when the window is reopened", func(t *testing.T) {
		g, w := typingIntoMain(t)
		w.leave()

		w.raw("v")

		w.waitFor("the split to show both Terminals", func() bool { return strings.Contains(w.lines()[4], "│ main (2)") })
		w.waitTyping()
		require.Len(t, g.listShells(t, "alpha"), 2)
		w.quit()

		reopened := openWindow(t, g.daemon)
		reopened.waitTop("alpha ▾")
		reopened.alt(2)

		reopened.waitFor("the same two Terminals in the same places", func() bool {
			row := reopened.lines()[4]
			return strings.HasPrefix(strings.TrimSpace(row), "main ") && strings.Contains(row, "│ main (2)")
		})
		assert.False(t, reopened.isTyping(), "arriving on the page does not type")
	})
}
