package tui

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/terminals"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

func ctrl(letter rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: letter, Mod: tea.ModCtrl} }

var (
	ctrlT = ctrl('t')
	ctrlW = ctrl('w')
)

// decodedKey is the key Bubble Tea reports for the bytes a terminal sends.
func decodedKey(t *testing.T, sent string) tea.KeyPressMsg {
	t.Helper()
	var decoder uv.EventDecoder
	length, event := decoder.Decode([]byte(sent))
	require.Equal(t, len(sent), length, "%q is one key", sent)
	key, isKey := event.(uv.KeyPressEvent)
	require.True(t, isKey, "%q is a key press, got %T", sent, event)
	return tea.KeyPressMsg(key)
}

func mainShell() terminals.ShellDto {
	return terminals.ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"}
}

func workerShell() terminals.ShellDto {
	return terminals.ShellDto{ShellID: "sh-2", ProjectID: "p1", Name: "auth-worker", WorktreeID: "w1", WorkingDirectory: "/home/dev/alpha/.worktrees/w1"}
}

// terminalsHarness is the window on its Terminals page with a recording of what the shells were typed.
type terminalsHarness struct {
	harness
	typed *inputLog
}

// terminalsWindow opens the window on the Terminals page of project alpha (with one worktree) that already has shells.
func terminalsWindow(t *testing.T, existing ...terminals.ShellDto) terminalsHarness {
	t.Helper()
	h := newHarness(t)
	typed := &inputLog{typed: map[string]string{}}
	h.shells.On("SendShellInput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		typed.add(args.String(1), args.Get(2).([]byte))
	}).Return(nil).Maybe()
	snapshot := alphaWith()
	snapshot.Worktrees = []window.WorktreeDto{{WorktreeID: "w1", OwnerName: "auth-worker", Branch: "cajex/auth", CheckoutPath: "/home/dev/alpha/.worktrees/w1"}}
	for _, shell := range existing {
		h.runningStream(shell.ShellID, "")
	}
	h.listShells("p1", existing...)
	h.show(snapshot)
	h.press("alt+2")
	return terminalsHarness{harness: h, typed: typed}
}

// listShells makes the Daemon answer the project's list from now on.
func (h harness) listShells(projectID string, shells ...terminals.ShellDto) {
	unsetCalls(&h.shells.Mock, func(call *mock.Call) bool {
		return call.Method == "ListShells" && (call.Arguments[1] == projectID || call.Arguments[1] == mock.Anything)
	})
	h.shells.On("ListShells", mock.Anything, projectID).Return(shells, []terminals.TerminalTabVo(nil), nil).Maybe()
}

// runningStream makes the Daemon replay output for a shell and keep the stream open until the window lets go of it.
func (h harness) runningStream(shellID, output string) {
	h.shells.On("StreamShellOutput", mock.Anything, shellID, mock.Anything).Run(func(args mock.Arguments) {
		if output != "" {
			args.Get(2).(func([]byte))([]byte(output))
		}
		<-args.Get(0).(interface{ Done() <-chan struct{} }).Done()
	}).Return(nil).Maybe()
}

// exitedStream replays the last output of a shell that exited and ends the stream.
func (h harness) exitedStream(shellID, output string) {
	h.shells.On("StreamShellOutput", mock.Anything, shellID, mock.Anything).Run(func(args mock.Arguments) {
		args.Get(2).(func([]byte))([]byte(output))
	}).Return(nil).Maybe()
}

func (h harness) refreshShells() {
	_, cmd := h.model.Update(page.SnapshotChangedMsg{})
	settle(h.model, cmd)
}

func (h harness) tabRow() string { return strings.TrimRight(h.lines()[1], " ") }

func (h harness) pressKeys(keys ...tea.KeyPressMsg) { press(h.model, keys...) }

func (h harness) isTyping() bool {
	_, typing := h.model.pages.Current().Typing()
	return typing
}

func TestTerminalsPage_EmptyProject(t *testing.T) {
	h := terminalsWindow(t)

	assert.Contains(t, h.topBar(), " 2 Terminals ")
	assert.Contains(t, h.screen(), "No terminals · ctrl+t opens one")
	assert.Contains(t, h.tabRow(), "+ new terminal")
	assert.Equal(t, " ctrl+t new · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	assert.False(t, h.isTyping())
}

func TestTerminalsPage_OpeningATerminal(t *testing.T) {
	t.Run("Success: ctrl+t lists the project folder first and enter opens a typing tab there", func(t *testing.T) {
		h := terminalsWindow(t)
		h.runningStream("sh-1", "")
		h.shells.On("OpenShell", mock.Anything, terminals.OpenShellDto{ProjectID: "p1", Columns: 158, Rows: 41}).Return(mainShell(), nil).Once()

		h.pressKeys(ctrlT)
		assert.Contains(t, h.screen(), "New terminal")
		assert.Contains(t, h.screen(), "project folder  /alpha")
		assert.Contains(t, h.screen(), "auth-worker     /home/dev/alpha/.worktrees/w1")
		assert.Equal(t, " enter open · ↑↓ choose · esc cancel · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
		h.press("enter")

		assert.Contains(t, h.tabRow(), " main  × ")
		assert.Contains(t, h.tabRow(), "TYPING · ctrl+g to leave")
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"), "the folder ends the tab row: %q", h.tabRow())
		assert.Equal(t, " Every key goes to main. ctrl+g back to Cajex", h.bottomLine())
		assert.NotContains(t, h.screen(), "No terminals")
		assert.Contains(t, h.lines()[2], "▔▔▔▔▔▔▔▔")
	})
	t.Run("A removal question waits while the page asks again, also when the terminal opened before is typed into", func(t *testing.T) {
		h := terminalsWindow(t)
		h.runningStream("sh-1", "")
		h.shells.On("OpenShell", mock.Anything, mock.Anything).Return(mainShell(), nil).Once()
		h.pressKeys(ctrlT)
		opening := h.pressUnrun(tuitest.Key("enter"))
		h.pressKeys(ctrlT)
		settle(h.model, opening)
		require.True(t, h.isTyping())
		require.Contains(t, h.screen(), "New terminal")

		h.show(alphaWaiting(removalOf("r1")))

		assert.NotContains(t, h.screen(), removalQuestion)
	})
	t.Run("Success: a worktree row opens a terminal in that worktree", func(t *testing.T) {
		h := terminalsWindow(t)
		h.runningStream("sh-2", "")
		h.shells.On("OpenShell", mock.Anything, terminals.OpenShellDto{ProjectID: "p1", WorktreeID: "w1", Columns: 158, Rows: 41}).Return(workerShell(), nil).Once()

		h.pressKeys(ctrlT)
		h.press("down", "enter")

		assert.Contains(t, h.tabRow(), " auth-worker  × ")
		assert.Contains(t, h.tabRow(), "~/alpha/.worktrees/w1", "the home folder is shortened")
	})
	t.Run("Success: j and k also move in the chooser, esc cancels it", func(t *testing.T) {
		h := terminalsWindow(t)

		h.pressKeys(ctrlT)
		h.press("j", "k", "esc")

		assert.NotContains(t, h.screen(), "New terminal")
		h.shells.AssertNotCalled(t, "OpenShell", mock.Anything, mock.Anything)
		assert.Contains(t, h.screen(), "No terminals")
	})
	t.Run("Success: a project without worktrees offers only the project folder", func(t *testing.T) {
		h := newHarness(t)
		h.show(alphaWith())
		h.press("alt+2")

		press(h.model, ctrlT)

		assert.Contains(t, h.screen(), "project folder")
		assert.NotContains(t, h.screen(), "auth-worker")
	})
	t.Run("Fail: the Daemon refuses to open the terminal", func(t *testing.T) {
		h := terminalsWindow(t)
		h.shells.On("OpenShell", mock.Anything, mock.Anything).Return(terminals.ShellDto{}, errors.New("working directory does not exist")).Once()

		h.pressKeys(ctrlT)
		h.press("enter")

		assert.Contains(t, h.bottomLine(), "working directory does not exist")
		assert.Contains(t, h.screen(), "No terminals")
		assert.False(t, h.isTyping())
	})
}

func TestTerminalsPage_ClosedProjectHasNoTerminalsToOpen(t *testing.T) {
	tests := []struct {
		name     string
		snapshot window.WindowSnapshotDto
		expected string
	}{
		{
			name:     "Fail: closed project",
			snapshot: window.WindowSnapshotDto{ProjectID: "p3", Projects: []window.ProjectDto{{ProjectID: "p3", Name: "gamma", RootPath: "/gamma"}}},
			expected: "open the project first",
		},
		{name: "Fail: no project at all", snapshot: window.WindowSnapshotDto{}, expected: "select a project first"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.show(tt.snapshot)
			h.press("alt+2")

			h.pressKeys(ctrlT)

			assert.Contains(t, h.bottomLine(), tt.expected)
			assert.NotContains(t, h.screen(), "New terminal")
		})
	}
}

func TestTerminalsPage_SwitchingAndClosing(t *testing.T) {
	t.Run("Success: ] shows the next tab's screen", func(t *testing.T) {
		h := newHarness(t)
		h.runningStream("sh-1", "from the main shell")
		h.runningStream("sh-2", "from the worker shell")
		h.listShells("p1", mainShell(), workerShell())
		h.show(alphaWith())
		h.press("alt+2")
		assert.Eventually(t, func() bool {
			h.refreshShells()
			return strings.HasPrefix(h.lines()[4], " from the main shell")
		}, 5*time.Second, 20*time.Millisecond, h.screen())

		h.press("]")

		assert.True(t, strings.HasPrefix(h.lines()[4], " from the worker shell"), h.screen())
		assert.NotContains(t, h.screen(), "from the main shell")
		assert.Contains(t, h.tabRow(), " auth-worker  × ")
	})
	t.Run("Success: ] and [ move between tabs and stop at the ends", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		assert.Equal(t, " enter type · [ ] switch tab · v/s split · n rename · ctrl+t new · ctrl+w close · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"))

		h.press("]")
		assert.True(t, strings.HasSuffix(h.tabRow(), "~/alpha/.worktrees/w1"), h.tabRow())
		h.press("]")
		assert.True(t, strings.HasSuffix(h.tabRow(), "~/alpha/.worktrees/w1"), "the last tab stays")
		h.press("[")
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"))
		h.press("[")
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"), "the first tab stays")
	})
	t.Run("Success: while typing, ] goes to the shell and the tab stays", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		h.press("enter")

		h.typeText("]")

		assert.Eventually(t, func() bool { return h.typed.of("sh-1") == "]" }, 5*time.Second, 5*time.Millisecond)
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"), h.tabRow())
	})
	oldKeys := []struct {
		name string
		sent string
	}{
		{name: "ctrl+→ (xterm)", sent: "\x1b[1;5C"},
		{name: "ctrl+→ (rxvt)", sent: "\x1bOc"},
		{name: "alt+→", sent: "\x1b[1;3C"},
		{name: "ESC-prefixed →", sent: "\x1b\x1b[C"},
		{name: "option+→ as ESC f", sent: "\x1bf"},
	}
	for _, tt := range oldKeys {
		t.Run("Success: the old tab key "+tt.name+" no longer switches tabs", func(t *testing.T) {
			h := terminalsWindow(t, mainShell(), workerShell())

			h.pressKeys(decodedKey(t, tt.sent))

			assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"), h.tabRow())
		})
	}
	t.Run("Success: ctrl+w closes the current tab and the next one becomes current", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()

		h.pressKeys(ctrlW)

		assert.NotContains(t, h.tabRow(), " main ")
		assert.Contains(t, h.tabRow(), " auth-worker  × ")
		assert.True(t, strings.HasSuffix(h.tabRow(), "~/alpha/.worktrees/w1"))
		h.shells.AssertCalled(t, "CloseShell", mock.Anything, "sh-1")
	})
	t.Run("Success: closing the last tab leaves the empty page", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()

		h.pressKeys(ctrlW)

		assert.Contains(t, h.screen(), "No terminals · ctrl+t opens one")
		assert.Equal(t, " ctrl+t new · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 pages", h.bottomLine())
	})
	t.Run("Success: the tab goes at once, before the Daemon has answered, and a stale list does not bring it back", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		_, pending := h.model.Update(ctrlW)

		assert.NotContains(t, h.tabRow(), " main ")
		assert.Contains(t, h.tabRow(), " auth-worker  × ")
		h.listShells("p1", mainShell(), workerShell())
		h.refreshShells()
		assert.NotContains(t, h.tabRow(), " main ", "the Daemon's older list still carries the terminal")
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(nil).Once()
		settle(h.model, pending)
		h.shells.AssertNumberOfCalls(t, "CloseShell", 1)
	})
	t.Run("Fail: the Daemon cannot close the terminal, says so, and the tab returns with the next list", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.shells.On("CloseShell", mock.Anything, "sh-1").Return(errors.New("shell stuck")).Once()

		h.pressKeys(ctrlW)
		assert.Contains(t, h.bottomLine(), "shell stuck")
		h.refreshShells()

		assert.Contains(t, h.tabRow(), " main  × ")
	})
	t.Run("Success: ctrl+w, ] and enter on the empty page do nothing", func(t *testing.T) {
		h := terminalsWindow(t)

		h.pressKeys(ctrlW)
		h.press("]", "[", "enter", "v", "n")

		h.shells.AssertNotCalled(t, "CloseShell", mock.Anything, mock.Anything)
		assert.Contains(t, h.screen(), "No terminals")
	})
}

func TestTerminalsPage_Typing(t *testing.T) {
	t.Run("Success: arriving on the page does not type", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		assert.False(t, h.isTyping())
		assert.NotContains(t, h.tabRow(), "TYPING")
		h.press("x")
		assert.Empty(t, h.typed.of("sh-1"), "a key pressed in navigation does not reach the shell")
	})
	t.Run("Success: enter starts typing into the Focused Terminal", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		h.press("enter")
		h.typeText("q")
		h.typeText("pwd")

		assert.True(t, h.isTyping())
		assert.Eventually(t, func() bool { return h.typed.of("sh-1") == "qpwd" }, 5*time.Second, 5*time.Millisecond)
		assert.Contains(t, h.tabRow(), "TYPING · ctrl+g to leave")
		assert.Equal(t, " Every key goes to main. ctrl+g back to Cajex", h.bottomLine())
	})
	t.Run("Fail: input the shell did not get is said on the bottom line", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter")
		unsetCalls(&h.shells.Mock, ofMethod("SendShellInput"))
		h.shells.On("SendShellInput", mock.Anything, "sh-1", mock.Anything).Return(errors.New("cannot reach the cajex daemon"))

		h.typeText("ls")

		assert.True(t, h.awaitLate(func() bool { return strings.Contains(h.bottomLine(), "main did not get") }), h.bottomLine())
		assert.Contains(t, h.bottomLine(), "of input: cannot reach the cajex daemon")
	})
	t.Run("Success: ctrl+g and ctrl+] leave, enter resumes", func(t *testing.T) {
		for _, leave := range []string{"ctrl+g", "ctrl+]"} {
			h := terminalsWindow(t, mainShell())
			h.press("enter")

			h.press(leave)
			assert.False(t, h.isTyping())
			assert.NotContains(t, h.tabRow(), "TYPING")
			h.press("enter")

			assert.True(t, h.isTyping(), leave)
			h.typeText("z")
			assert.Eventually(t, func() bool { return h.typed.of("sh-1") != "" }, 5*time.Second, time.Millisecond)
			assert.Equal(t, "z", h.typed.of("sh-1"), "input goes out in order, so the leave key would have come before z")
		}
	})
	t.Run("Success: ctrl+t after leaving opens the chooser instead of reaching the shell", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter", "ctrl+g")

		h.pressKeys(ctrlT)

		assert.Contains(t, h.screen(), "New terminal")
		assert.Empty(t, h.typed.of("sh-1"))
	})
	t.Run("Success: switching page while typing and coming back arrives in navigation", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter")

		h.press("alt+1")
		assert.NotContains(t, h.screen(), "main")
		h.press("alt+2")

		assert.Contains(t, h.tabRow(), " main  × ")
		assert.False(t, h.isTyping())
		h.shells.AssertNotCalled(t, "CloseShell", mock.Anything, mock.Anything)
	})
	t.Run("Success: pasted text reaches the shell", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter")

		_, cmd := h.model.Update(tea.PasteMsg{Content: "ls -la"})
		settle(h.model, cmd)

		assert.Eventually(t, func() bool { return strings.Contains(h.typed.of("sh-1"), "ls -la") }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("Success: a list that was already on its way when alt+2 was pressed starts no typing", func(t *testing.T) {
		h := newHarness(t)
		h.runningStream("sh-1", "")
		h.listShells("p1", mainShell())
		_, listing := h.model.Update(snapshotMsg{snapshot: alphaWith()})
		h.press("alt+2")

		settle(h.model, listing)

		assert.False(t, h.isTyping())
		assert.Contains(t, h.tabRow(), " main  × ")
	})
}

func TestTerminalsPage_ExitedShells(t *testing.T) {
	exited := mainShell()
	exited.Exited = true

	t.Run("Success: an exited shell keeps its tab and last screen, dimmed, and does not type", func(t *testing.T) {
		h := newHarness(t)
		h.exitedStream("sh-1", "bye\r\n")
		h.listShells("p1", exited)
		h.show(alphaWith())
		h.press("alt+2")

		assert.Contains(t, h.tabRow(), " main · exited  × ")
		assert.Contains(t, h.screen(), "bye")
		assert.False(t, h.isTyping())
		h.press("enter")
		assert.Equal(t, " main has exited · enter type · [ ] switch tab · v/s split · n rename · ctrl+t new · ctrl+w close · alt+0 agents · ctrl+p projects · ctrl+k commands · alt+1-3 …", h.bottomLine())
		assert.False(t, h.isTyping())
		h.press("n")
		assert.NotContains(t, h.screen(), "Rename terminal", "no name is asked for")
		assert.Contains(t, h.bottomLine(), "main has exited")
		h.press("v")
		assert.Contains(t, h.bottomLine(), "main has exited")
		h.shells.AssertNotCalled(t, "OpenShell", mock.Anything, mock.Anything)
	})
	t.Run("Success: a shell that exits while typed into stops typing and says so", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter")
		assert.True(t, h.isTyping())

		h.exitedStream("sh-1", "bye\r\n")
		h.listShells("p1", exited)
		h.refreshShells()

		assert.False(t, h.isTyping())
		assert.Contains(t, h.tabRow(), "main · exited")
		assert.Contains(t, h.bottomLine(), "main ended")
	})
	t.Run("Success: a tab closed in another window disappears and ends typing", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		h.press("enter")
		assert.True(t, h.isTyping())

		h.listShells("p1")
		h.refreshShells()

		assert.False(t, h.isTyping())
		assert.Contains(t, h.screen(), "No terminals")
	})
}

func TestTerminalsPage_ProjectScope(t *testing.T) {
	h := newHarness(t)
	betaProject := window.ProjectDto{ProjectID: "p2", Name: "beta", RootPath: "/beta", Open: true}
	betaShell := terminals.ShellDto{ShellID: "sh-9", ProjectID: "p2", Name: "main", WorkingDirectory: "/beta"}
	h.runningStream("sh-1", "")
	h.runningStream("sh-2", "")
	h.runningStream("sh-9", "")
	h.listShells("p1", mainShell(), workerShell())
	h.listShells("p2", betaShell)
	h.show(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{alphaProject, betaProject}})
	h.press("alt+2")
	assert.Contains(t, h.tabRow(), " auth-worker  × ")

	h.press("ctrl+g")
	h.show(window.WindowSnapshotDto{ProjectID: "p2", Projects: []window.ProjectDto{alphaProject, betaProject}})
	h.model.window.SetCurrentProject("p2")
	h.refreshShells()

	assert.NotContains(t, h.tabRow(), "auth-worker")
	assert.True(t, strings.HasSuffix(h.tabRow(), "/beta"), h.tabRow())
	assert.False(t, h.isTyping())
}

func TestTerminalsPage_ShellScreenAndSize(t *testing.T) {
	t.Run("Success: the current shell's screen is drawn with a margin under the tab row", func(t *testing.T) {
		h := newHarness(t)
		h.runningStream("sh-1", "hello from the shell")
		h.listShells("p1", mainShell())
		h.show(alphaWith())
		h.press("alt+2")

		assert.Eventually(t, func() bool {
			h.refreshShells()
			return strings.HasPrefix(h.lines()[4], " hello from the shell")
		}, 5*time.Second, 20*time.Millisecond, h.screen())
	})
	t.Run("Success: resizing the window resizes every running shell", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())

		h.resize(120, 40)

		assert.Eventually(t, func() bool {
			return slices.ContainsFunc(h.shells.Calls, func(call mock.Call) bool {
				return call.Method == "ResizeShell" && call.Arguments[2] == 118 && call.Arguments[3] == 35
			})
		}, 5*time.Second, 5*time.Millisecond)
		assert.Len(t, h.lines(), 40)
		assert.True(t, strings.HasSuffix(h.tabRow(), "/alpha"))
	})
	t.Run("Success: every row of the window is exactly as wide as the window", func(t *testing.T) {
		h := terminalsWindow(t, mainShell(), workerShell())
		h.pressKeys(ctrlT)

		for _, size := range [][2]int{{160, 46}, {60, 20}, {30, 8}} {
			h.resize(size[0], size[1])
			for index, line := range h.lines()[:size[1]-1] {
				assert.Equal(t, size[0], len([]rune(line)), "row %d of %v: %q", index, size, line)
			}
			assert.Len(t, h.lines(), size[1])
		}
	})
}

func TestTerminalsPage_HintsAndHelp(t *testing.T) {
	h := terminalsWindow(t, mainShell())
	terminals := h.model.pages.Current()

	assert.Equal(t, "Terminals", terminals.Title())
	assert.Equal(t, []page.KeyHintVo{
		{Key: "enter", Label: "type"}, {Key: "[ ]", Label: "switch tab"}, {Key: "hjkl/←↑↓→", Label: "move"}, {Key: "v", Label: "split side by side"},
		{Key: "s", Label: "split stacked"}, {Key: "n", Label: "rename"}, {Key: "ctrl+t", Label: "new"}, {Key: "ctrl+w", Label: "close tab"},
		{Key: "drag", Label: "select & copy"}, {Key: "shift+drag", Label: "select over a mouse app"},
	}, terminals.HelpKeys())
	action, handled := terminals.RunAction("anything")
	assert.Nil(t, action)
	assert.False(t, handled)
}

func TestTerminalsPage_WindowCloseKeepsShellsRunning(t *testing.T) {
	h := terminalsWindow(t, mainShell())

	h.model.pages.Close()

	h.shells.AssertNotCalled(t, "CloseShell", mock.Anything, mock.Anything)
}

func TestTerminalTabRowIsSafeAndFits(t *testing.T) {
	evil := terminals.ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "ma\x1b[2Jin", WorkingDirectory: "/al\x1b[31mpha"}
	h := newHarness(t)
	h.runningStream("sh-1", "")
	h.listShells("p1", evil)
	h.show(alphaWith())
	h.press("alt+2")

	assert.NotContains(t, h.raw(), "\x1b[2J")
	assert.NotContains(t, h.raw(), "\x1b[31mpha")
	for _, width := range []int{160, 50, 24} {
		h.resize(width, 20)
		assert.Len(t, []rune(h.lines()[1]), width, "tab row at %d", width)
	}
}

func TestTerminalsPage_StaleAndFailedAnswersAreHarmless(t *testing.T) {
	t.Run("Success: a failed list keeps the tabs", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		unsetCalls(&h.shells.Mock, ofMethod("ListShells"))
		h.shells.On("ListShells", mock.Anything, "p1").Return(nil, nil, errors.New("slow")).Maybe()

		h.press("enter")
		h.refreshShells()

		assert.Contains(t, h.tabRow(), " main  × ")
		assert.True(t, h.isTyping())
	})
	t.Run("Success: a resize the Daemon refused is sent again at the next refresh", func(t *testing.T) {
		h := terminalsWindow(t, mainShell())
		unsetCalls(&h.shells.Mock, ofMethod("ResizeShell"))
		h.shells.On("ResizeShell", mock.Anything, "sh-1", 118, 35).Return(errors.New("busy")).Once()
		h.shells.On("ResizeShell", mock.Anything, "sh-1", 118, 35).Return(nil).Once()

		h.resize(120, 40)
		h.refreshShells()

		resizes := 0
		for _, call := range h.shells.Calls {
			if call.Method == "ResizeShell" && call.Arguments[2] == 118 && call.Arguments[3] == 35 {
				resizes++
			}
		}
		assert.Equal(t, 2, resizes)
	})
}

func TestTerminalsPage_ADroppedStreamOfARunningShellIsReconnected(t *testing.T) {
	h := terminalsWindow(t)
	var streams atomic.Int32
	h.shells.On("StreamShellOutput", mock.Anything, "sh-1", mock.Anything).Run(func(args mock.Arguments) {
		if streams.Add(1) > 1 {
			<-args.Get(0).(interface{ Done() <-chan struct{} }).Done()
		}
	}).Return(nil).Maybe()
	h.listShells("p1", mainShell())
	h.shells.On("OpenShell", mock.Anything, mock.Anything).Return(mainShell(), nil).Once()

	h.pressKeys(ctrlT)
	h.press("enter")

	assert.GreaterOrEqual(t, int(streams.Load()), 2, "a running shell whose stream ended is followed again")
	assert.True(t, h.isTyping(), "typing continues on the new screen")
	assert.Contains(t, h.tabRow(), " main  × ")
}

func TestTerminalsPage_LettingGoOfAStreamNeverBlocksOnABusyShell(t *testing.T) {
	h := newHarness(t)
	finished := make(chan struct{})
	h.shells.On("StreamShellOutput", mock.Anything, "sh-1", mock.Anything).Run(func(args mock.Arguments) {
		defer close(finished)
		for range 500 {
			args.Get(2).(func([]byte))([]byte("x"))
		}
	}).Return(nil).Maybe()
	h.listShells("p1", mainShell())
	h.show(alphaWith())

	h.model.pages.Close()

	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream is still stuck after the window let go of it")
	}
}

func TestTerminalsPage_FolderInTheTabRow(t *testing.T) {
	tests := []struct {
		name     string
		home     string
		folder   string
		expected string
	}{
		{name: "Success: the home folder itself is ~", home: "/home/dev", folder: "/home/dev", expected: "~"},
		{name: "Success: a folder inside home starts with ~", home: "/home/dev/", folder: "/home/dev/alpha", expected: "~/alpha"},
		{name: "Success: a sibling of home is not shortened", home: "/home/dev", folder: "/home/developer/alpha", expected: "/home/developer/alpha"},
		{name: "Success: an unknown home shortens nothing", home: "", folder: "/home/dev/alpha", expected: "/home/dev/alpha"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, func(cfg *Config) { cfg.UserHome = tt.home })
			h.shells.On("StreamShellOutput", mock.Anything, "sh-1", mock.Anything).Return(nil).Maybe()
			h.listShells("p1", terminals.ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: tt.folder})
			h.show(alphaWith())
			h.press("alt+2")

			h.refreshShells()

			assert.True(t, strings.HasSuffix(h.tabRow(), " "+tt.expected), h.tabRow())
		})
	}
}

func TestTerminalsPage_TinyWindowsStillDrawTheTabRow(t *testing.T) {
	h := terminalsWindow(t, mainShell())

	h.resize(40, 3)

	assert.Len(t, h.lines(), 3)
	assert.Contains(t, h.lines()[1], "main")
}

func TestTerminalsPage_ChooserLearnsWorktreesThatArriveAfterItOpened(t *testing.T) {
	h := newHarness(t)
	h.show(alphaWith()) // the first snapshot of a new window carries no worktrees yet
	h.press("alt+2")
	h.pressKeys(ctrlT)
	assert.NotContains(t, h.screen(), "auth-worker")

	withWorktree := alphaWith()
	withWorktree.Worktrees = []window.WorktreeDto{{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/alpha/.worktrees/w1"}}
	h.show(withWorktree)

	assert.Contains(t, h.screen(), "auth-worker     /alpha/.worktrees/w1")
	assert.Contains(t, h.screen(), "▌project folder", "the highlight stays on the project folder")
}

func TestTerminalsPage_TextCursor(t *testing.T) {
	tests := []struct {
		name       string
		output     string
		keys       []string
		wantShown  bool
		wantHidden bool
	}{
		{name: "Typing into the shell puts the cursor after its prompt", output: "\x1b[2;3H$ ok", keys: []string{"enter"}, wantShown: true},
		{name: "No cursor in navigation", output: "\x1b[2;3H$ ok", wantShown: false},
		{name: "No cursor after leaving typing", output: "\x1b[2;3H$ ok", keys: []string{"enter", "ctrl+g"}, wantShown: false},
		{name: "A shell that hides its cursor gets the cell, kept hidden, for the input method", output: "$ ok\x1b[?25l", keys: []string{"enter"}, wantShown: true, wantHidden: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			h.runningStream("sh-1", tt.output)
			h.listShells("p1", mainShell())
			h.show(alphaWith())
			h.press("alt+2")
			require.Eventually(t, func() bool {
				h.refreshShells()
				return strings.Contains(h.screen(), "$ ok")
			}, 5*time.Second, 20*time.Millisecond, h.screen())
			h.press(tt.keys...)

			position, shown := textCursor(h)

			require.Equal(t, tt.wantShown, shown)
			assert.Equal(t, tt.wantHidden, h.model.CursorHidden())
			if tt.wantShown {
				assert.Equal(t, cellAfter(h, "$ ok"), position)
			}
		})
	}
}
