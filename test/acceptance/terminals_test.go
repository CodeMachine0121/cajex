//go:build acceptance

package acceptance

// Acceptance tests of the Terminals page (.sdd/2026-12-09-terminals-page/PRD.md, US-01 .. US-06).
//
// The window is driven like in workspace_test.go: tui.New run by a tea.Program fed with raw bytes, its output read back
// through a terminal emulator of 160 × 46. The Daemon is real (default shell pinned to /bin/sh), the shells are real
// shells in the folder of a throwaway git repository, and what a shell "sees" (its pid, its terminal size, the keys it
// receives) is read back from the screen or from files the shell writes. Agents are fake programs, never `claude`.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
)

const (
	termTyping = "TYPING · ctrl+g to leave"

	keyCtrlT     = "\x14"
	keyCtrlW     = "\x17"
	keyCtrlG     = "\x07"
	keyCtrlRight = "\x1b[1;5C"

	// termRawScript reads every byte the shell receives and prints it as "BYTE <hex>".
	termRawScript = `stty -icanon -echo min 1 time 0; while :; do b=$(dd bs=1 count=1 2>/dev/null | od -An -tx1); echo BYTE $b; done`
)

// ---- rig ---------------------------------------------------------------------------------------

type termRig struct {
	*guardRig
	shells shellv1connect.ShellServiceClient
}

// newTermRig starts a Daemon whose shells are /bin/sh and whose PATH holds the fake `claude`.
func newTermRig(t *testing.T, flags ...string) *termRig {
	t.Helper()
	config := newGuardConfig(flags...)
	config.binDir = NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(config.binDir, "claude"), []byte(wsClaudeScript), 0o755))
	config.dump = NewTempHome(t)
	config.home = NewTempHome(t)
	config.env = []string{"SHELL=/bin/sh"}
	g := config.start(t)
	return &termRig{guardRig: g, shells: NewClient(g.daemon, shellv1connect.NewShellServiceClient)}
}

// openShell opens a shell of the project, in the project folder (empty worktreeID) or in a worktree.
func (r *termRig) openShell(t *testing.T, project, worktreeID string) *shellv1.Shell {
	t.Helper()
	res, err := r.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: r.ids[project], WorktreeId: worktreeID, Size: &shellv1.ShellSize{Columns: 158, Rows: 41},
	}))
	require.NoError(t, err)
	require.NotEmpty(t, res.Msg.Shell.ShellId)
	return res.Msg.Shell
}

func (r *termRig) listShells(t *testing.T, project string) []*shellv1.Shell {
	t.Helper()
	res, err := r.shells.ListShells(agentCtx(), connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: r.ids[project]}))
	require.NoError(t, err)
	return res.Msg.Shells
}

// input types text into a shell straight through the Daemon.
func (r *termRig) input(t *testing.T, shellID, text string) {
	t.Helper()
	_, err := r.shells.SendShellInput(agentCtx(), connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: shellID, Data: []byte(text)}))
	require.NoError(t, err)
}

// recordPid makes the shell write its own pid into a file and returns it.
func (r *termRig) recordPid(t *testing.T, shellID string) int {
	t.Helper()
	file := filepath.Join(NewTempHome(t), "pid")
	r.input(t, shellID, "echo $$ > "+file+"\n")
	return waitPidFile(t, file)
}

// startJob starts a background job "sleep <tag>" in the shell and returns its pid.
func (r *termRig) startJob(t *testing.T, shellID, tag string) int {
	t.Helper()
	file := filepath.Join(NewTempHome(t), "job.pid")
	r.input(t, shellID, "sleep "+tag+" & echo $! > "+file+"\n")
	return waitPidFile(t, file)
}

func waitPidFile(t *testing.T, file string) int {
	t.Helper()
	pid := 0
	pollUntil(t, wsShowsWithin, "the shell to record its pid in "+file, func() bool {
		content, err := os.ReadFile(file)
		if err != nil {
			return false
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(string(content)))
		pid = parsed
		return err == nil && pid > 0
	})
	killGroupOnCleanup(t, pid)
	return pid
}

// pidOfSleep waits for the process "sleep <tag>" (a unique argument) to run and returns its pid.
func pidOfSleep(t *testing.T, tag string) int {
	t.Helper()
	pid := 0
	pollUntil(t, wsShowsWithin, "the process 'sleep "+tag+"' to run", func() bool {
		out, err := exec.Command("pgrep", "-f", "sleep "+tag).Output()
		if err != nil {
			return false
		}
		first := strings.Fields(string(out))
		if len(first) == 0 {
			return false
		}
		parsed, err := strconv.Atoi(first[0])
		pid = parsed
		return err == nil
	})
	killGroupOnCleanup(t, pid)
	return pid
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func waitGoneProcess(t *testing.T, pid int, what string) {
	t.Helper()
	pollUntil(t, wsShowsWithin, what+" to have ended", func() bool { return processGone(pid) })
}

// ---- window: the Terminals page ----------------------------------------------------------------

// tabRow is the line under the top bar, whitespace collapsed.
func (w *window) tabRow() string { return normalise(w.lines()[1]) }

// tabs are the names on the tab row, in order.
func (w *window) tabs() []string {
	row := w.tabRow()
	cut := strings.Index(row, "+ new terminal")
	if cut < 0 {
		return nil
	}
	names := []string{}
	for _, part := range strings.Split(row[:cut], "×") {
		if name := strings.TrimSpace(part); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// currentTab is the tab with the amber underline ("" if none).
func (w *window) currentTab() string {
	rows := w.cells()
	first, last := -1, -1
	for x, cell := range rows[2] {
		if cell == "▔" {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	if first < 0 {
		return ""
	}
	return normalise(strings.ReplaceAll(strings.Join(rows[1][first:last+1], ""), "×", ""))
}

func (w *window) isTyping() bool { return strings.Contains(w.tabRow(), termTyping) }

// shellLines is the shell's screen: under the tab row, its underline and one blank line.
func (w *window) shellLines() []string {
	lines := w.lines()
	out := make([]string, 0, len(lines))
	for _, line := range lines[4 : len(lines)-1] {
		out = append(out, normalise(line))
	}
	return out
}

func (w *window) shellShows(line string) bool { return slices.Contains(w.shellLines(), line) }

// waitShellLine waits until a line of the shell's screen is exactly line.
func (w *window) waitShellLine(line string) {
	w.t.Helper()
	w.waitFor("the shell to show the line "+strconv.Quote(line), func() bool { return w.shellShows(line) })
}

func (w *window) waitTabs(names ...string) {
	w.t.Helper()
	w.waitFor("the tabs to be "+strconv.Quote(strings.Join(names, " | ")), func() bool { return slices.Equal(w.tabs(), names) })
}

func (w *window) waitCurrentTab(name string) {
	w.t.Helper()
	w.waitFor("the current tab to be "+strconv.Quote(name), func() bool { return w.currentTab() == name })
}

func (w *window) waitTyping() {
	w.t.Helper()
	w.waitFor("the Developer to be typing", w.isTyping)
}

func (w *window) waitNotTyping() {
	w.t.Helper()
	w.waitFor("typing to have stopped", func() bool { return !w.isTyping() && !strings.Contains(w.bottom(), "Every key goes to") })
}

// run types a command line into the shell the Developer is typing into.
func (w *window) run(command string) {
	w.typeText(command)
	w.enter()
}

// quit ends the window (the Daemon and its shells stay).
func (w *window) quit() {
	w.t.Helper()
	w.prog.Quit()
	select {
	case <-w.done:
	case <-time.After(10 * time.Second):
		w.t.Fatalf("the window did not end")
	}
}

// openTerminal presses ctrl+t, chooses the row that is `down` rows below "project folder" and presses enter.
func (w *window) openTerminal(down int) {
	w.t.Helper()
	w.raw(keyCtrlT)
	w.waitShows("New terminal")
	for i := 0; i < down; i++ {
		w.down()
	}
	w.enter()
	w.waitTyping()
}

// leave presses ctrl+g and waits until typing has stopped.
func (w *window) leave() {
	w.t.Helper()
	w.raw(keyCtrlG)
	w.waitNotTyping()
}

// chooserRows are the rows of the open "New terminal" chooser (whitespace collapsed); nil when it is closed.
func (w *window) chooserRows() []string {
	lines := w.lines()
	for y := 1; y < len(lines); y++ {
		if !strings.Contains(lines[y], "New terminal") {
			continue
		}
		rows := []string{}
		for _, line := range lines[y+1:] {
			if strings.ContainsAny(line, "└╰") {
				break
			}
			runes := []rune(line)
			first, last := -1, -1
			for i, r := range runes {
				if r == '│' || r == '┃' || r == '║' {
					if first < 0 {
						first = i
					}
					last = i
				}
			}
			if first < 0 || last <= first {
				continue
			}
			if text := normalise(strings.TrimLeft(strings.TrimSpace(string(runes[first+1:last])), "▌")); text != "" {
				rows = append(rows, text)
			}
		}
		return rows
	}
	return nil
}

func (w *window) chooserOpen() bool {
	return slices.ContainsFunc(w.lines()[1:], func(line string) bool { return strings.Contains(line, "New terminal") })
}

// amberRow reports whether the first line showing text is highlighted amber.
func (w *window) amberRow(text string) bool {
	for y, line := range w.lines() {
		if y == 0 || !strings.Contains(line, text) {
			continue
		}
		foreground, background, _ := w.colourOf(y, text)
		return foreground == wsAmber || background == wsAmber
	}
	return false
}

// waitSize types "stty size" until the shell reports the given "<rows> <columns>".
func (w *window) waitSize(size string) {
	w.t.Helper()
	deadline := time.Now().Add(wsShowsWithin)
	for !w.shellShows(size) {
		if time.Now().After(deadline) {
			w.t.Fatalf("the shell never reported %q\n--- screen ---\n%s\n--------------", size, w.text())
		}
		w.run("stty size")
		time.Sleep(400 * time.Millisecond)
	}
}

// ---- US-01 -------------------------------------------------------------------------------------

func TestTerminals_US01_OpeningAndNaming(t *testing.T) {
	t.Run("A project without terminals", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")

		w.alt(2)

		w.waitFor("2 Terminals to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "2 Terminals")
			return background == wsAmber
		})
		w.waitShows("No terminals")
		w.waitShows("ctrl+t opens one")
		w.waitBottom("ctrl+t new")
		assert.NotContains(t, w.bottom(), "ctrl+w close")
	})

	t.Run("Opening a terminal in the project folder", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")

		w.raw(keyCtrlT)

		w.waitShows("New terminal")
		rows := w.chooserRows()
		require.NotEmpty(t, rows)
		assert.True(t, strings.HasPrefix(rows[0], "project folder"), "the chooser should list the project folder first: %v", rows)
		assert.True(t, w.amberRow("project folder"), "the project folder row should be highlighted")

		w.enter()

		w.waitTabs("main")
		w.waitCurrentTab("main")
		w.waitFor("the tab row to show the project folder", func() bool { return strings.Contains(w.tabRow(), g.repos["alpha"]) })
		w.waitTyping()
		w.run("pwd")
		w.waitShellLine(g.repos["alpha"])
	})

	t.Run("A second terminal in the same place gets a number", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")
		w.openTerminal(0)
		w.waitTabs("main")
		w.leave()

		w.openTerminal(0)

		w.waitTabs("main", "main (2)")
		w.waitCurrentTab("main (2)")
	})

	t.Run("Opening a terminal in a worktree", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		worktree := wtCreate(t, wtClient(g.daemon), g.repos["alpha"], "auth-worker", "main")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")

		w.raw(keyCtrlT)
		w.waitShows("New terminal")
		w.waitFor("the chooser to list auth-worker", func() bool {
			return slices.ContainsFunc(w.chooserRows(), func(r string) bool { return strings.HasPrefix(r, "auth-worker") })
		})
		w.down()
		w.enter()

		w.waitTabs("auth-worker")
		w.waitCurrentTab("auth-worker")
		w.waitTyping()
		w.run("pwd")
		w.waitShellLine(worktree.CheckoutPath)
	})

	t.Run("A project without worktrees offers only the project folder", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")

		w.raw(keyCtrlT)

		w.waitShows("New terminal")
		w.waitFor("the chooser to list its rows", func() bool { return len(w.chooserRows()) > 0 })
		rows := w.chooserRows()
		require.Len(t, rows, 1, "the chooser should list the project folder and nothing else: %v", rows)
		assert.True(t, strings.HasPrefix(rows[0], "project folder"))
	})

	t.Run("Cancelling the chooser", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")
		w.raw(keyCtrlT)
		w.waitShows("New terminal")

		w.escape()

		w.waitFor("the chooser to close", func() bool { return !w.chooserOpen() })
		w.waitShows("No terminals")
		time.Sleep(500 * time.Millisecond)
		assert.Empty(t, w.tabs())
		assert.Empty(t, g.listShells(t, "alpha"), "no terminal should have been opened")
	})

	t.Run("A closed project has no terminals to open", func(t *testing.T) {
		g := newTermRig(t)
		mustRegister(t, g.projects, newNamedRepo(t, "gamma"), nil)
		w := openWindow(t, g.daemon)
		w.waitTop("gamma ▾")
		w.alt(2)
		w.waitShows("No terminals")

		w.raw(keyCtrlT)

		w.waitBottom("open the project first")
		assert.False(t, w.chooserOpen(), "no chooser should open")
	})
}

// ---- US-02 -------------------------------------------------------------------------------------

// twoTabs opens "main" and "auth-worker" through the window and leaves with "main" current, not typing.
func twoTabs(t *testing.T) (*termRig, *window, string) {
	t.Helper()
	g := newTermRig(t)
	g.project(t, "alpha")
	worktree := wtCreate(t, wtClient(g.daemon), g.repos["alpha"], "auth-worker", "main")
	w := openWindow(t, g.daemon)
	w.waitTop("alpha ▾")
	w.alt(2)
	w.waitShows("No terminals")
	w.openTerminal(0)
	w.waitTabs("main")
	w.leave()
	w.raw(keyCtrlT)
	w.waitShows("New terminal")
	w.waitFor("the chooser to list auth-worker", func() bool { return len(w.chooserRows()) == 2 })
	w.down()
	w.enter()
	w.waitTabs("main", "auth-worker")
	w.waitCurrentTab("auth-worker")
	w.waitTyping()
	w.leave()
	w.raw("[")
	w.waitCurrentTab("main")
	return g, w, worktree.CheckoutPath
}

func TestTerminals_US02_SwitchingAndClosing(t *testing.T) {
	t.Run("Moving to the next tab", func(t *testing.T) {
		g, w, checkout := twoTabs(t)
		assert.Contains(t, w.tabRow(), g.repos["alpha"])
		assert.NotContains(t, w.tabRow(), ".worktrees", "main runs in the project folder")
		shells := g.listShells(t, "alpha")
		require.Len(t, shells, 2)
		g.input(t, shells[1].ShellId, "echo WORKER-SCREEN\n")
		time.Sleep(300 * time.Millisecond)
		assert.False(t, w.shellShows("WORKER-SCREEN"), "main's screen is drawn while main is current")

		w.raw("]")

		w.waitCurrentTab("auth-worker")
		w.waitFor("the tab row to show the worktree's folder", func() bool { return strings.Contains(w.tabRow(), checkout) })
		w.waitShellLine("WORKER-SCREEN")
	})

	t.Run("Moving past the last tab stays on it", func(t *testing.T) {
		_, w, _ := twoTabs(t)
		w.raw("]")
		w.waitCurrentTab("auth-worker")

		w.raw("]")
		w.raw(keyCtrlT) // keys are handled in order: once the chooser shows, the ] before it was handled
		w.waitShows("New terminal")
		assert.Equal(t, "auth-worker", w.currentTab())
		w.raw("\x1b")
		w.waitGone("New terminal")

		w.raw("[")
		w.waitCurrentTab("main")
		w.raw("[")
		w.raw(keyCtrlT)
		w.waitShows("New terminal")
		assert.Equal(t, "main", w.currentTab(), "[ stops at the first tab")
	})

	t.Run("The old tab keys no longer switch tabs", func(t *testing.T) {
		_, w, _ := twoTabs(t)
		for _, right := range []string{keyCtrlRight, "\x1bOc", "\x1b[1;3C", "\x1bf"} {
			w.raw(right)
		}
		w.raw(keyCtrlT) // once the chooser shows, every key before it was handled
		w.waitShows("New terminal")

		assert.Equal(t, "main", w.currentTab())
	})

	t.Run("Closing one of two terminals", func(t *testing.T) {
		g, w, _ := twoTabs(t)
		shells := g.listShells(t, "alpha")
		require.Len(t, shells, 2)
		mainPid := g.recordPid(t, shells[0].ShellId)
		jobPid := g.startJob(t, shells[0].ShellId, "600.13662")
		require.True(t, alive(jobPid), "the background job should be running before the tab is closed")

		w.raw(keyCtrlW)

		w.waitTabs("auth-worker")
		w.waitCurrentTab("auth-worker")
		waitGoneProcess(t, mainPid, "the shell of main")
		waitGoneProcess(t, jobPid, "the background job of main's shell (its programs are hung up)")
		assert.Len(t, g.listShells(t, "alpha"), 1)
	})

	t.Run("Closing the last terminal", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")
		w.openTerminal(0)
		w.waitTabs("main")
		w.leave()

		w.raw(keyCtrlW)

		w.waitTabs()
		w.waitShows("No terminals")
		w.waitShows("ctrl+t opens one")
	})
}

// ---- US-03 -------------------------------------------------------------------------------------

// typingIntoMain opens a window on the Terminals page of project alpha with a fresh terminal "main" typed into.
func typingIntoMain(t *testing.T) (*termRig, *window) {
	t.Helper()
	g := newTermRig(t)
	g.project(t, "alpha")
	w := openWindow(t, g.daemon)
	w.waitTop("alpha ▾")
	w.alt(2)
	w.waitShows("No terminals")
	w.openTerminal(0)
	w.waitTabs("main")
	return g, w
}

func TestTerminals_US03_TypingAndLeaving(t *testing.T) {
	t.Run("Keys reach the shell while typing", func(t *testing.T) {
		_, w := typingIntoMain(t)

		w.typeText("q")
		w.enter() // "q" is just a command to the shell, it does not quit the window
		w.run("echo hi")

		w.waitShellLine("hi")
		assert.False(t, w.closed(), "the window should still be open")
		assert.True(t, w.isTyping())
	})

	t.Run("The tab row says how to leave while typing", func(t *testing.T) {
		_, w := typingIntoMain(t)

		w.waitFor("the tab row to say how to leave", func() bool { return strings.Contains(w.tabRow(), termTyping) })
		w.waitBottom("ctrl+g back to Cajex")
	})

	t.Run("Leaving with ctrl+g", func(t *testing.T) {
		_, w := typingIntoMain(t)

		w.raw(keyCtrlG)

		w.waitGone("TYPING")
		w.waitBottom("enter type · [ ] switch tab · v/s split · n rename · ctrl+t new · ctrl+w close")
		w.raw(keyCtrlT)
		w.waitShows("New terminal")
	})

	t.Run("enter resumes typing", func(t *testing.T) {
		_, w := typingIntoMain(t)
		w.leave()
		w.waitCurrentTab("main")

		w.enter()

		w.waitTyping()
		w.waitBottom("Every key goes to main")
	})

	encodings := []struct{ key, encoding, bytes string }{
		{"ctrl+g", "the plain control character", "\x07"},
		{"ctrl+g", "the kitty keyboard protocol form", "\x1b[103;5u"},
		{"ctrl+g", "the xterm modifyOtherKeys form", "\x1b[27;5;103~"},
		{"ctrl+]", "the plain control character", "\x1d"},
		{"ctrl+]", "the kitty keyboard protocol form", "\x1b[93;5u"},
		{"ctrl+]", "the xterm modifyOtherKeys form", "\x1b[27;5;93~"},
	}
	for _, tc := range encodings {
		t.Run("Leaving works in every keyboard encoding: "+tc.key+" as "+tc.encoding, func(t *testing.T) {
			_, w := typingIntoMain(t)
			w.run(termRawScript)
			w.typeText("z")
			w.waitShows("BYTE 7a") // the shell does read what is typed

			w.raw(tc.bytes)

			w.waitNotTyping()
			w.waitBottom("ctrl+t new")
			time.Sleep(500 * time.Millisecond)
			for _, leaked := range []string{"BYTE 07", "BYTE 1d", "BYTE 1b"} {
				assert.NotContains(t, w.text(), leaked, "the shell should not receive the leave key")
			}
		})
	}

	t.Run("Switching page while typing keeps the shell running", func(t *testing.T) {
		_, w := typingIntoMain(t)
		w.run("sleep 600.31")
		pid := pidOfSleep(t, "600.31")

		w.alt(1)

		w.waitFor("the Agents page to show", func() bool { return !strings.Contains(w.text(), "new terminal") })
		w.waitFor("1 Agents to be highlighted", func() bool {
			_, background, _ := w.colourOf(0, "1 Agents")
			return background == wsAmber
		})

		w.alt(2)

		w.waitTabs("main")
		assert.NotContains(t, w.tabRow(), "exited")
		time.Sleep(500 * time.Millisecond)
		assert.True(t, alive(pid), "the shell should still be running sleep 600.31")
		assert.NotContains(t, w.tabRow(), "exited")
	})

	t.Run("Coming back to the page arrives in navigation; enter types", func(t *testing.T) {
		_, w := typingIntoMain(t)
		w.leave()
		w.alt(1)
		w.waitFor("the Agents page to show", func() bool { return !strings.Contains(w.text(), "new terminal") })

		w.alt(2)

		w.waitTabs("main")
		time.Sleep(300 * time.Millisecond)
		assert.False(t, w.isTyping(), "arriving on the page does not type")
		w.enter()
		w.waitTyping()
		w.run("echo back")
		w.waitShellLine("back")
	})
}

// ---- US-04 -------------------------------------------------------------------------------------

func TestTerminals_US04_ProjectsAndLifetime(t *testing.T) {
	t.Run("Only the current project's terminals have tabs", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		g.project(t, "beta")
		g.openShell(t, "alpha", "")
		g.openShell(t, "alpha", "")
		g.openShell(t, "beta", "")
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("be")
		w.enter()
		w.waitTop("beta ▾")

		w.alt(2)

		w.waitTabs("main")
		w.waitFor("beta's folder on the tab row", func() bool { return strings.Contains(w.tabRow(), g.repos["beta"]) })
		w.leave()

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("al")
		w.enter()

		w.waitTop("alpha ▾")
		w.waitTabs("main", "main (2)")
		assert.NotContains(t, w.tabRow(), g.repos["beta"])
	})

	t.Run("Terminals survive closing and reopening the window", func(t *testing.T) {
		g, w := typingIntoMain(t)
		w.run("sleep 600.32")
		pid := pidOfSleep(t, "600.32")

		w.quit()
		reopened := openWindow(t, g.daemon)
		reopened.waitTop("alpha ▾")
		reopened.alt(2)

		reopened.waitTabs("main")
		assert.NotContains(t, reopened.tabRow(), "exited")
		time.Sleep(500 * time.Millisecond)
		assert.True(t, alive(pid), "the shell should still be running sleep 600.32")
	})

	t.Run("A shell that exits keeps its tab", func(t *testing.T) {
		_, w := typingIntoMain(t)

		w.run("echo bye; exit")

		w.waitTabs("main · exited")
		w.waitShellLine("bye")
		w.waitNotTyping()

		w.raw(keyCtrlW)

		w.waitTabs()
		w.waitShows("No terminals")
	})

	t.Run("Typing into an exited shell is refused", func(t *testing.T) {
		_, w := typingIntoMain(t)
		w.run("exit")
		w.waitTabs("main · exited")
		w.waitNotTyping()
		w.waitCurrentTab("main · exited")

		w.enter()

		w.waitBottom("main has exited")
		assert.False(t, w.isTyping(), "typing should not start")
	})

	t.Run("Closing the project ends its terminals", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		first := g.openShell(t, "alpha", "")
		second := g.openShell(t, "alpha", "")
		firstPid := g.recordPid(t, first.ShellId)
		secondPid := g.recordPid(t, second.ShellId)
		firstJob := g.startJob(t, first.ShellId, "600.13663")
		secondJob := g.startJob(t, second.ShellId, "600.13664")

		_, err := closeProject(g.projects, "alpha")
		require.NoError(t, err)

		waitGoneProcess(t, firstPid, "the first shell")
		waitGoneProcess(t, secondPid, "the second shell")
		waitGoneProcess(t, firstJob, "the background job of the first shell")
		waitGoneProcess(t, secondJob, "the background job of the second shell")
		_, err = openProject(g.projects, "alpha")
		require.NoError(t, err)
		assert.Empty(t, g.listShells(t, "alpha"))
		w := openWindow(t, g.daemon)
		w.waitTop("alpha ▾")
		w.alt(2)
		w.waitShows("No terminals")
	})
}

// ---- US-05 -------------------------------------------------------------------------------------

func TestTerminals_US05_NotAgents(t *testing.T) {
	t.Run("Terminals never appear as agents", func(t *testing.T) {
		g := newTermRig(t)
		g.project(t, "alpha")
		g.shAgent(t, "alpha", "r", wsHoldScript)
		for i := 0; i < 3; i++ {
			g.openShell(t, "alpha", "")
		}

		w := openWindow(t, g.daemon)

		w.waitTile("r")
		w.waitTop("alpha ▾", "1 live")
		time.Sleep(1500 * time.Millisecond) // past a refresh of the terminal list
		assert.Equal(t, 1, w.tileCount())
		assert.Contains(t, w.top(), "1 live")
		assert.Len(t, g.rig.list(t, g.ids["alpha"]), 1)
	})

	t.Run("Terminals do not use up the concurrency cap", func(t *testing.T) {
		g := newTermRig(t, "--project-concurrency", "1")
		g.project(t, "alpha")
		g.openShell(t, "alpha", "")
		g.openShell(t, "alpha", "")

		started := g.shAgent(t, "alpha", "a", wsHoldScript)

		g.waitStatus(t, started.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})
}

// ---- US-06 -------------------------------------------------------------------------------------

func TestTerminals_US06_Size(t *testing.T) {
	t.Run("A shell gets the page's size", func(t *testing.T) {
		_, w := typingIntoMain(t)

		w.waitSize("41 158")
	})

	t.Run("Resizing the window resizes the shell", func(t *testing.T) {
		_, w := typingIntoMain(t)
		w.waitSize("41 158")

		w.resize(120, 40)
		w.waitFor("the window to be redrawn", func() bool { return strings.Contains(w.tabRow(), "main") })
		w.waitSize("35 118")
	})
}
