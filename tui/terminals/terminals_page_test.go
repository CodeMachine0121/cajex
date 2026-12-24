package terminals

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/CodeMachine0121/cajex/tui/page"
	"github.com/CodeMachine0121/cajex/tui/screen"
	"github.com/CodeMachine0121/cajex/tui/tuitest"
	"github.com/CodeMachine0121/cajex/tui/window"
)

// openPage shows the Terminals page of project p1 with the shells the Daemon lists; their streams stay open.
func openPage(t *testing.T, shells ...ShellDto) (*TerminalsPage, *MockShellProxy) {
	t.Helper()
	proxy := new(MockShellProxy)
	proxy.On("ListShells", mock.Anything, "p1").Return(shells, nil, nil).Maybe()
	proxy.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	proxy.On("StreamShellOutput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		<-args.Get(0).(context.Context).Done()
	}).Return(nil).Maybe()
	current := window.NewWindowDomain()
	current.Apply(window.WindowSnapshotDto{ProjectID: "p1", Projects: []window.ProjectDto{{ProjectID: "p1", Name: "alpha", RootPath: "/alpha", Open: true}}})
	terminals := NewTerminalsPage(proxy, current, "/home/dev")
	t.Cleanup(terminals.Close)
	settle(terminals, terminals.Update(tea.WindowSizeMsg{Width: 100, Height: 20}))
	settle(terminals, terminals.Show(page.TargetVo{}))
	settle(terminals, terminals.Update(page.SnapshotChangedMsg{}))
	return terminals, proxy
}

// settle feeds a command's results back into the page until nothing more comes.
func settle(terminals *TerminalsPage, cmd tea.Cmd) {
	for depth := 0; depth < 8 && cmd != nil; depth++ {
		var next []tea.Cmd
		for _, msg := range tuitest.MessagesOf(cmd) {
			next = append(next, terminals.Update(msg))
		}
		cmd = tea.Batch(next...)
	}
}

func screenOf(terminals *TerminalsPage) string { return ansi.Strip(terminals.View(100, 20)) }

func TestTerminalsPage_LateAnswers(t *testing.T) {
	main := ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"}
	t.Run("Success: a list for another project is not shown", func(t *testing.T) {
		terminals, _ := openPage(t)

		settle(terminals, terminals.Update(shellsMsg{projectID: "elsewhere", shells: []ShellDto{main}}))

		assert.Contains(t, screenOf(terminals), "No terminals")
	})
	t.Run("Success: a terminal opened for another project gets no tab", func(t *testing.T) {
		terminals, _ := openPage(t)

		settle(terminals, terminals.Update(shellOpenedMsg{projectID: "elsewhere", shell: main}))

		assert.Contains(t, screenOf(terminals), "No terminals")
		_, typing := terminals.Typing()
		assert.False(t, typing)
	})
	t.Run("Success: output and endings of a stream the page does not follow are ignored", func(t *testing.T) {
		terminals, _ := openPage(t, main)
		for _, id := range []string{"sh-gone", "sh-1"} {
			stray, _ := screen.NewOutputStream(id, screen.NewTerminalScreenDomain(10, 3), nil)
			t.Cleanup(stray.Close)

			settle(terminals, terminals.Update(screen.OutputMsg{Stream: stray, Data: []byte("late")}))
			settle(terminals, terminals.Update(screen.OutputEndedMsg{Stream: stray}))
		}

		assert.NotContains(t, screenOf(terminals), "late")
		assert.True(t, strings.Contains(strings.Split(screenOf(terminals), "\n")[0], " main "), screenOf(terminals))
	})
}

func TestTerminalsPage_AListAskedForBeforeAnOpenIsAskedForAgain(t *testing.T) {
	main := ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha", TabID: "tab-1"}
	terminals, proxy := openPage(t)
	stale := terminals.requestList()
	for len(proxy.ExpectedCalls) > 0 {
		// Unset holds the mock's lock: a stream may be calling the mock meanwhile.
		proxy.ExpectedCalls[0].Unset()
	}
	proxy.On("ListShells", mock.Anything, "p1").Return([]ShellDto{main}, nil, nil).Maybe()
	proxy.On("ResizeShell", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(nil).Maybe()
	proxy.On("StreamShellOutput", mock.Anything, mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		<-args.Get(0).(context.Context).Done()
	}).Return(nil).Maybe()

	settle(terminals, terminals.Update(shellOpenedMsg{projectID: "p1", shell: main}))
	settle(terminals, terminals.Update(shellsMsg{projectID: "p1", answeredCount: 0, shells: nil}))

	assert.NotNil(t, stale)
	assert.Contains(t, strings.Split(screenOf(terminals), "\n")[0], " main ", "the list from before the open does not drop the new Terminal")
	typing, isTyping := terminals.Typing()
	assert.True(t, isTyping)
	assert.Equal(t, "main", typing)
	proxy.AssertCalled(t, "ListShells", mock.Anything, "p1")
}

func TestTerminalsPage_OnlyRunningTerminalsAreResizedAtTheDaemon(t *testing.T) {
	running := ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"}
	exited := ShellDto{ShellID: "sh-2", ProjectID: "p1", Name: "main (2)", WorkingDirectory: "/alpha", Exited: true}
	terminals, proxy := openPage(t, running, exited)

	settle(terminals, terminals.Update(tea.WindowSizeMsg{Width: 80, Height: 30}))

	proxy.AssertCalled(t, "ResizeShell", mock.Anything, "sh-1", 78, 27)
	proxy.AssertNotCalled(t, "ResizeShell", mock.Anything, "sh-2", mock.Anything, mock.Anything)
}

func TestTerminalsPage_PasteKeyInTheRenamePromptAsksForTheClipboard(t *testing.T) {
	terminals, _ := openPage(t, ShellDto{ShellID: "sh-1", ProjectID: "p1", Name: "main", WorkingDirectory: "/alpha"})
	settle(terminals, terminals.HandleKey(tuitest.Key("n")))

	cmd := terminals.HandleKey(tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl})

	// The command is not run: it would read the clipboard of whoever runs the tests.
	assert.NotNil(t, cmd)
}
