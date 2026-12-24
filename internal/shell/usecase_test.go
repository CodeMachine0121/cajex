package shell

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

var errWorktreesDown = errors.New("worktrees down")

// scriptedShell is a mocked shell program: it prints its output, then runs until it is hung up, killed or exits.
type scriptedShell struct {
	*agent.MockRunningProcess
	finished chan struct{}
	once     sync.Once
	// sessionHungUpAfterEnd counts the hang-ups of the session that came once the shell had ended; any other counts in
	// sessionHungUpEarly.
	sessionHungUpAfterEnd, sessionHungUpEarly atomic.Int32
}

// newScriptedShell ends when it is hung up when hangsUp is true; a stubborn shell only ends when killed.
func newScriptedShell(hangsUp bool, output ...string) *scriptedShell {
	shellProcess := &scriptedShell{MockRunningProcess: new(agent.MockRunningProcess), finished: make(chan struct{})}
	for _, chunk := range output {
		shellProcess.On("Read", mock.Anything).Run(func(args mock.Arguments) { copy(args.Get(0).([]byte), chunk) }).Return(len(chunk), nil).Once()
	}
	shellProcess.On("Read", mock.Anything).Run(func(mock.Arguments) { <-shellProcess.finished }).Return(0, io.EOF).Maybe()
	shellProcess.On("Wait").Run(func(mock.Arguments) { <-shellProcess.finished }).Return(0).Maybe()
	shellProcess.On("Close").Return(nil).Maybe()
	shellProcess.On("HangUpSession").Run(func(mock.Arguments) {
		select {
		case <-shellProcess.finished:
			shellProcess.sessionHungUpAfterEnd.Add(1)
		default:
			shellProcess.sessionHungUpEarly.Add(1)
		}
	}).Maybe()
	shellProcess.On("ProcessID").Return(int(scriptedShellIDs.Add(1))).Maybe()
	shellProcess.On("Signal", agent.ProcessSignalHangUp).Run(func(mock.Arguments) {
		if hangsUp {
			shellProcess.exit()
		}
	}).Return(nil).Maybe()
	shellProcess.On("Signal", agent.ProcessSignalKill).Run(func(mock.Arguments) { shellProcess.exit() }).Return(nil).Maybe()
	return shellProcess
}

// scriptedShellIDs hands every scripted shell a process identifier of its own.
var scriptedShellIDs atomic.Int32

func (s *scriptedShell) exit() { s.once.Do(func() { close(s.finished) }) }

// released is closed when the shell's terminal is released, which happens after the program ended and before the
// shell's end is decided.
func (s *scriptedShell) released() <-chan struct{} {
	released := make(chan struct{})
	var once sync.Once
	for _, call := range s.ExpectedCalls {
		if call.Method == "Close" {
			call.Run(func(mock.Arguments) { once.Do(func() { close(released) }) })
		}
	}
	return released
}

type shellFixture struct {
	processProxy   *MockShellProcessProxy
	repository     *MockShellRepository
	tabRepository  *MockShellTabRepository
	projectReader  *MockProjectReader
	worktreeLister *MockWorktreeLister
	useCase        *ShellUseCase
}

func newShellFixture() shellFixture {
	processProxy := new(MockShellProcessProxy)
	repository := new(MockShellRepository)
	repository.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
	repository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
	repository.On("DeleteByProject", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository := new(MockShellTabRepository)
	tabRepository.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository.On("DeleteByProject", mock.Anything, mock.Anything).Return(nil).Maybe()
	tabRepository.On("ListByProject", mock.Anything, mock.Anything).Return([]ShellTab(nil), nil).Maybe()
	projectReader := new(MockProjectReader)
	worktreeLister := new(MockWorktreeLister)
	projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha", IsOpen: true}, nil).Maybe()
	projectReader.On("Get", mock.Anything, "beta").Return(project.ProjectDto{ProjectID: "beta", RootPath: "/w/beta", IsOpen: true}, nil).Maybe()
	projectReader.On("Get", mock.Anything, "gamma").Return(project.ProjectDto{ProjectID: "gamma", RootPath: "/w/gamma"}, nil).Maybe()
	projectReader.On("Get", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound).Maybe()
	projectReader.On("Repositories", mock.Anything, "alpha").Return([]project.ProjectRepositoryDto{
		{Place: ".", Folder: "/w/alpha"}, {Place: "api", Folder: "/w/alpha/api"},
	}, nil).Maybe()
	worktreeLister.On("ListByProject", mock.Anything, "alpha").Return([]worktree.WorktreeDto{
		{WorktreeID: "w1", OwnerName: "auth-worker", CheckoutPath: "/wt/auth"},
	}, nil).Maybe()
	useCase := NewShellUseCase(processProxy, repository, tabRepository, projectReader, worktreeLister, ShellSettingsVo{
		Program: "/bin/zsh", ScrollbackCapacity: 1024, CloseGracePeriod: 50 * time.Millisecond, ExitForgetDelay: 10 * time.Millisecond,
	}, time.Now)
	return shellFixture{processProxy, repository, tabRepository, projectReader, worktreeLister, useCase}
}

func (f shellFixture) startsShell(directory string, process agent.IRunningProcess) {
	f.processProxy.On("Start", mock.MatchedBy(func(spec agent.ProcessSpecDto) bool {
		return spec.WorkingDirectory == directory && spec.Command == "/bin/zsh" && spec.Environment["CAJEX_AGENT_TOKEN"] == ""
	})).Return(process, nil).Once()
}

func TestShellUseCase_Open(t *testing.T) {
	ctx := context.Background()
	sized := agent.TerminalSizeVo{Columns: 158, Rows: 41}
	tests := []struct {
		name           string
		dto            OpenShellDto
		setup          func(f shellFixture)
		expectedName   string
		expectedFolder string
		expectedSize   agent.TerminalSizeVo
		expectedErr    error
	}{
		{
			name: "Success: project folder is named main", dto: OpenShellDto{ProjectID: "alpha", Size: &sized},
			setup:        func(f shellFixture) { f.startsShell("/w/alpha", newScriptedShell(true)) },
			expectedName: "main", expectedFolder: "/w/alpha", expectedSize: sized,
		},
		{
			name: "Success: worktree is named after its owner and gets the default size", dto: OpenShellDto{ProjectID: "alpha", WorktreeID: "w1"},
			setup:        func(f shellFixture) { f.startsShell("/wt/auth", newScriptedShell(true)) },
			expectedName: "auth-worker", expectedFolder: "/wt/auth", expectedSize: agent.DefaultTerminalSize,
		},
		{name: "Fail: unknown project", dto: OpenShellDto{ProjectID: "ghost"}, setup: func(shellFixture) {}, expectedErr: project.ErrProjectNotFound},
		{name: "Fail: closed project", dto: OpenShellDto{ProjectID: "gamma"}, setup: func(shellFixture) {}, expectedErr: ErrProjectNotOpen},
		{
			name: "Fail: the worktrees cannot be listed", dto: OpenShellDto{ProjectID: "beta", WorktreeID: "w1"}, expectedErr: errWorktreesDown,
			setup: func(f shellFixture) {
				f.worktreeLister.On("ListByProject", mock.Anything, "beta").Return(nil, errWorktreesDown).Once()
			},
		},
		{name: "Fail: worktree of another project", dto: OpenShellDto{ProjectID: "alpha", WorktreeID: "w9"}, setup: func(shellFixture) {}, expectedErr: ErrWorktreeNotInProject},
		{
			name: "Success: a Project Repository's folder is named after its place", dto: OpenShellDto{ProjectID: "alpha", RepositoryPlace: "api"},
			setup:        func(f shellFixture) { f.startsShell("/w/alpha/api", newScriptedShell(true)) },
			expectedName: "api", expectedFolder: "/w/alpha/api", expectedSize: agent.DefaultTerminalSize,
		},
		{
			name: "Success: the repository at the Project Folder's own place is the project folder", dto: OpenShellDto{ProjectID: "alpha", RepositoryPlace: "."},
			setup:        func(f shellFixture) { f.startsShell("/w/alpha", newScriptedShell(true)) },
			expectedName: "main", expectedFolder: "/w/alpha", expectedSize: agent.DefaultTerminalSize,
		},
		{name: "Fail: a repository the Project does not have", dto: OpenShellDto{ProjectID: "alpha", RepositoryPlace: "web"}, setup: func(shellFixture) {}, expectedErr: ErrRepositoryNotInProject},
		{
			name: "Fail: the repositories cannot be found", dto: OpenShellDto{ProjectID: "beta", RepositoryPlace: "api"}, expectedErr: errWorktreesDown,
			setup: func(f shellFixture) {
				f.projectReader.On("Repositories", mock.Anything, "beta").Return(nil, errWorktreesDown).Once()
			},
		},
		{name: "Fail: a worktree and a repository folder at once", dto: OpenShellDto{ProjectID: "alpha", WorktreeID: "w1", RepositoryPlace: "api"}, setup: func(shellFixture) {}, expectedErr: ErrPlaceAmbiguous},
		{
			name: "Fail: the shell cannot start", dto: OpenShellDto{ProjectID: "alpha"}, expectedErr: agent.ErrCannotStart,
			setup: func(f shellFixture) {
				f.processProxy.On("Start", mock.Anything).Return(nil, agent.ErrCannotStart).Once()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newShellFixture()
			tt.setup(f)

			opened, err := f.useCase.Open(ctx, tt.dto)

			if tt.expectedErr != nil {
				assert.ErrorIs(t, err, tt.expectedErr)
				listed := f.useCase.List(tt.dto.ProjectID)
				assert.Empty(t, listed)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedName, opened.Name)
			assert.Equal(t, tt.expectedFolder, opened.WorkingDirectory)
			assert.Equal(t, ShellStatusRunning, opened.Status)
			assert.Regexp(t, `^sh-[0-9a-f]{8}$`, opened.ShellID)
			started := f.processProxy.Calls[0].Arguments.Get(0).(agent.ProcessSpecDto)
			assert.Equal(t, tt.expectedSize, started.Size)
			f.useCase.StopAll(ctx)
		})
	}
}

func TestShellUseCase_NamingAndListing(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	f.processProxy.On("Start", mock.Anything).Return(newScriptedShell(true), nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(newScriptedShell(true), nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(newScriptedShell(true), nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(newScriptedShell(true), nil).Once()
	first, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	second, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	other, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "beta"})
	defer f.useCase.StopAll(ctx)

	alphaShells := f.useCase.List("alpha")
	betaShells := f.useCase.List("beta")
	nobodyShells := f.useCase.List("gamma")

	assert.Equal(t, []string{"main", "main (2)"}, []string{alphaShells[0].Name, alphaShells[1].Name})
	assert.Equal(t, []string{first.ShellID, second.ShellID}, []string{alphaShells[0].ShellID, alphaShells[1].ShellID})
	assert.Equal(t, []string{"main"}, []string{other.Name}, "numbering is per project")
	require.Len(t, betaShells, 1)
	assert.Equal(t, other.ShellID, betaShells[0].ShellID)
	assert.Empty(t, nobodyShells)

	require.NoError(t, f.useCase.Close(ctx, first.ShellID))
	third, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	require.NoError(t, err)
	assert.Equal(t, "main", third.Name, "the freed name is reused")
	listed := f.useCase.List("alpha")
	assert.Equal(t, []string{second.ShellID, third.ShellID}, []string{listed[0].ShellID, listed[1].ShellID})
}

func TestShellUseCase_Close(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: a running shell is hung up without a kill", func(t *testing.T) {
		f := newShellFixture()
		// A shell that ends on the hang-up is never killed however slowly it is noticed: the grace period must not race.
		f.useCase.settings.CloseGracePeriod = 30 * time.Second
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		err := f.useCase.Close(ctx, opened.ShellID)

		assert.NoError(t, err)
		shellProcess.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
		shellProcess.AssertNotCalled(t, "Signal", agent.ProcessSignalKill)
		assert.EqualValues(t, 1, shellProcess.sessionHungUpAfterEnd.Load(), "the session is hung up once the shell ended")
		assert.Zero(t, shellProcess.sessionHungUpEarly.Load())
		listed := f.useCase.List("alpha")
		assert.Empty(t, listed)
		assert.ErrorIs(t, f.useCase.Close(ctx, opened.ShellID), ErrShellNotFound)
	})
	t.Run("Success: a shell that ignores the hang-up is killed after the grace period", func(t *testing.T) {
		f := newShellFixture()
		shellProcess := newScriptedShell(false)
		f.startsShell("/w/alpha", shellProcess)
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		err := f.useCase.Close(ctx, opened.ShellID)

		assert.NoError(t, err)
		shellProcess.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
		shellProcess.AssertCalled(t, "Signal", agent.ProcessSignalKill)
		assert.EqualValues(t, 1, shellProcess.sessionHungUpAfterEnd.Load(), "the session is hung up after the forced end too")
		assert.Zero(t, shellProcess.sessionHungUpEarly.Load())
	})
	t.Run("Success: an exited shell is simply dropped", func(t *testing.T) {
		f := newShellFixture()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		shellProcess.exit()
		require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)
		require.EqualValues(t, 1, shellProcess.sessionHungUpAfterEnd.Load(), "the session was hung up when the shell ended")

		err := f.useCase.Close(ctx, opened.ShellID)

		assert.NoError(t, err)
		listed := f.useCase.List("alpha")
		assert.Empty(t, listed)
		assert.EqualValues(t, 1, shellProcess.sessionHungUpAfterEnd.Load(),
			"closing the tab of a shell that ended long ago hangs nothing up: its session's number may be someone else's now")
		shellProcess.AssertNotCalled(t, "Signal", agent.ProcessSignalHangUp)
	})
	t.Run("Fail: unknown shell", func(t *testing.T) {
		assert.ErrorIs(t, newShellFixture().useCase.Close(ctx, "sh-none"), ErrShellNotFound)
	})
}

func exitedShell(f shellFixture, projectID string) bool {
	listed := f.useCase.List(projectID)
	return len(listed) == 1 && listed[0].Status == ShellStatusExited
}

func TestShellUseCase_Exit(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	shellProcess := newScriptedShell(true, "bye\r\n")
	f.startsShell("/w/alpha", shellProcess)
	opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	shellProcess.exit()

	require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)

	listed := f.useCase.List("alpha")
	assert.Equal(t, 0, *listed[0].ExitCode)
	replay, watcher, err := f.useCase.Watch(ctx, opened.ShellID)
	require.NoError(t, err)
	assert.Equal(t, "bye\r\n", string(replay), "an exited shell keeps its last screen")
	_, open := <-watcher.Output()
	assert.False(t, open)
	assert.ErrorIs(t, f.useCase.SendInput(ctx, opened.ShellID, []byte("x")), ErrShellNotRunning)
	assert.ErrorIs(t, f.useCase.Resize(ctx, opened.ShellID, agent.DefaultTerminalSize), ErrShellNotRunning)
}

func TestShellUseCase_InputResizeWatch(t *testing.T) {
	ctx := context.Background()
	size := agent.TerminalSizeVo{Columns: 118, Rows: 35}
	tests := []struct {
		name        string
		shellID     func(opened ShellDto) string
		setup       func(shellProcess *scriptedShell)
		expectedErr error
	}{
		{
			name: "Success: input and resize reach a running shell", shellID: func(opened ShellDto) string { return opened.ShellID },
			setup: func(shellProcess *scriptedShell) {
				shellProcess.On("Write", []byte("ls\r")).Return(3, nil).Once()
				shellProcess.On("Resize", size).Return(nil).Once()
			},
		},
		{name: "Fail: unknown shell", shellID: func(ShellDto) string { return "sh-none" }, setup: func(*scriptedShell) {}, expectedErr: ErrShellNotFound},
		{
			name: "Fail: released terminal reads as not running", shellID: func(opened ShellDto) string { return opened.ShellID },
			setup: func(shellProcess *scriptedShell) {
				shellProcess.On("Write", mock.Anything).Return(0, agent.ErrAgentNotRunning).Once()
				shellProcess.On("Resize", mock.Anything).Return(agent.ErrAgentNotRunning).Once()
			},
			expectedErr: ErrShellNotRunning,
		},
		{
			name: "Fail: other write errors pass through", shellID: func(opened ShellDto) string { return opened.ShellID },
			setup: func(shellProcess *scriptedShell) {
				shellProcess.On("Write", mock.Anything).Return(0, errors.New("broken")).Once()
				shellProcess.On("Resize", mock.Anything).Return(errors.New("broken")).Once()
			},
			expectedErr: errors.New("broken"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newShellFixture()
			shellProcess := newScriptedShell(true)
			f.startsShell("/w/alpha", shellProcess)
			opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
			defer f.useCase.StopAll(ctx)
			tt.setup(shellProcess)
			data := []byte("ls\r")
			if tt.expectedErr != nil {
				data = []byte("x")
			}

			inputErr := f.useCase.SendInput(ctx, tt.shellID(opened), data)
			resizeErr := f.useCase.Resize(ctx, tt.shellID(opened), size)

			if tt.expectedErr == nil {
				assert.NoError(t, inputErr)
				assert.NoError(t, resizeErr)
				shellProcess.AssertExpectations(t)
				return
			}
			assert.EqualError(t, inputErr, tt.expectedErr.Error())
			assert.EqualError(t, resizeErr, tt.expectedErr.Error())
		})
	}

	t.Run("Fail: watching an unknown shell", func(t *testing.T) {
		_, _, err := newShellFixture().useCase.Watch(ctx, "sh-none")
		assert.ErrorIs(t, err, ErrShellNotFound)
	})
}

func TestShellUseCase_WatchFollowsLiveOutput(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	shellProcess := newScriptedShell(true, "$ ")
	f.startsShell("/w/alpha", shellProcess)
	opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	require.Eventually(t, func() bool {
		replay, watcher, _ := f.useCase.Watch(ctx, opened.ShellID)
		watcher.Stop()
		return string(replay) == "$ "
	}, 5*time.Second, 5*time.Millisecond)
	f.useCase.StopAll(ctx)
}

func TestShellUseCase_ProjectClosedAndStopAll(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	alphaOne, alphaTwo, betaOne := newScriptedShell(true), newScriptedShell(true), newScriptedShell(true)
	f.processProxy.On("Start", mock.Anything).Return(alphaOne, nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(alphaTwo, nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(betaOne, nil).Once()
	for _, projectID := range []string{"alpha", "alpha", "beta"} {
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: projectID})
		require.NoError(t, err)
	}

	f.useCase.ProjectClosed(ctx, "alpha")

	alphaShells := f.useCase.List("alpha")
	betaShells := f.useCase.List("beta")
	assert.Empty(t, alphaShells)
	assert.Len(t, betaShells, 1)
	alphaOne.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
	alphaTwo.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
	betaOne.AssertNotCalled(t, "Signal", agent.ProcessSignalHangUp)

	f.useCase.StopAll(ctx)

	betaShells = f.useCase.List("beta")
	assert.Empty(t, betaShells)
	betaOne.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
}

func TestShellUseCase_CloseDoesNotWaitOutTheGracePeriodWhenTheShellEndsPromptly(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	f.useCase.settings.CloseGracePeriod = 30 * time.Second
	shellProcess := newScriptedShell(true)
	f.startsShell("/w/alpha", shellProcess)
	opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	started := time.Now()

	err := f.useCase.Close(ctx, opened.ShellID)

	assert.NoError(t, err)
	assert.Less(t, time.Since(started), 5*time.Second)
	shellProcess.AssertCalled(t, "Close")
}

func TestShellUseCase_ReleasesTheTerminalOnlyAfterTheShellEnded(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	shellProcess := newScriptedShell(true)
	f.startsShell("/w/alpha", shellProcess)
	opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

	require.NoError(t, f.useCase.Close(ctx, opened.ShellID))

	shellProcess.AssertNumberOfCalls(t, "Close", 1)
	hangUp := slices.IndexFunc(shellProcess.Calls, func(call mock.Call) bool { return call.Method == "Signal" })
	release := slices.IndexFunc(shellProcess.Calls, func(call mock.Call) bool { return call.Method == "Close" })
	assert.Less(t, hangUp, release, "the hang-up comes before the terminal is released")
}

func TestShellUseCase_OpenDoesNotStallOtherShellsWhileTheProgramStarts(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	existing := newScriptedShell(true)
	existing.On("Write", mock.Anything).Return(1, nil).Maybe()
	f.startsShell("/w/alpha", existing)
	first, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	release := make(chan struct{})
	startedSlowly := make(chan struct{})
	slow, other := newScriptedShell(true), newScriptedShell(true)
	f.processProxy.On("Start", mock.Anything).Run(func(mock.Arguments) { close(startedSlowly); <-release }).Return(slow, nil).Once()
	f.processProxy.On("Start", mock.Anything).Return(other, nil).Once()
	names := make(chan string, 2)
	go func() {
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		names <- opened.Name
	}()
	<-startedSlowly

	listed := make(chan []ShellDto, 1)
	go func() { listed <- f.useCase.List("alpha") }()
	var sawWhileStarting []ShellDto
	select {
	case sawWhileStarting = <-listed:
	case <-time.After(5 * time.Second):
		t.Fatal("listing waited for a program that was still starting")
	}
	assert.NoError(t, f.useCase.SendInput(ctx, first.ShellID, []byte("x")), "typing into another shell is not held up either")
	secondOpened, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
	close(release)

	require.NoError(t, err)
	assert.Equal(t, []string{first.ShellID}, []string{sawWhileStarting[0].ShellID})
	assert.Len(t, sawWhileStarting, 1, "a shell that is still starting is not listed yet")
	assert.ElementsMatch(t, []string{"main (2)", "main (3)"}, []string{<-names, secondOpened.Name}, "names are reserved before the programs start")
	f.useCase.StopAll(ctx)
}

func TestShellUseCase_OpenRacingAProjectClose(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	f.projectReader.ExpectedCalls = nil
	f.projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha", IsOpen: true}, nil).Once()
	f.projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha"}, nil)
	shellProcess := newScriptedShell(true)
	f.startsShell("/w/alpha", shellProcess)

	_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

	assert.ErrorIs(t, err, ErrProjectNotOpen)
	shellProcess.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
	assert.Empty(t, f.useCase.List("alpha"), "no shell is left in the closed project")
}

// The shell ends while Open looks at the project for the second time. Nothing here waits for the end through the use
// case: that would order the two sides, and the race detector could no longer see one that is not guarded.
func TestShellUseCase_OpenWhoseShellEndsMeanwhile(t *testing.T) {
	f := newShellFixture()
	process := newScriptedShell(true)
	f.startsShell("/w/alpha", process)
	open := project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha", IsOpen: true}
	f.projectReader.ExpectedCalls = nil
	f.projectReader.On("Get", mock.Anything, "alpha").Return(open, nil).Once()
	f.projectReader.On("Get", mock.Anything, "alpha").Run(func(mock.Arguments) {
		process.exit()
		time.Sleep(100 * time.Millisecond)
	}).Return(open, nil).Once()

	opened, err := f.useCase.Open(context.Background(), OpenShellDto{ProjectID: "alpha"})

	require.NoError(t, err)
	assert.Equal(t, ShellStatusRunning, opened.Status, "the shell as it was when it was opened")
	assert.Eventually(t, func() bool { return exitedShell(f, "alpha") }, time.Second, time.Millisecond)
}

func TestShellUseCase_OpenWhoseProjectReadFailsAfterStarting(t *testing.T) {
	ctx := context.Background()
	f := newShellFixture()
	readFailure := errors.New("project store unavailable")
	f.projectReader.ExpectedCalls = nil
	f.projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha", IsOpen: true}, nil).Once()
	f.projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{}, readFailure)
	shellProcess := newScriptedShell(true)
	f.startsShell("/w/alpha", shellProcess)

	_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

	assert.ErrorIs(t, err, readFailure)
	assert.NotErrorIs(t, err, ErrProjectNotOpen)
	assert.Empty(t, f.useCase.List("alpha"))
}

func TestShellUseCase_HasLiveShellAmongProcessIDs(t *testing.T) {
	ctx := context.Background()

	t.Run("a running shell is found by its program's identifier among others", func(t *testing.T) {
		f := newShellFixture()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)
		t.Cleanup(func() { f.useCase.StopAll(ctx) })

		assert.True(t, f.useCase.HasLiveShellAmongProcessIDs([]int{-1, shellProcess.ProcessID()}))
		assert.False(t, f.useCase.HasLiveShellAmongProcessIDs([]int{-1, -2}))
	})
	t.Run("a shell that has ended is not found", func(t *testing.T) {
		f := newShellFixture()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		opened, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)

		shellProcess.exit()
		require.Eventually(t, func() bool {
			index := slices.IndexFunc(f.useCase.List("alpha"), func(shell ShellDto) bool { return shell.ShellID == opened.ShellID })
			return index >= 0 && f.useCase.List("alpha")[index].Status == ShellStatusExited
		}, 5*time.Second, 5*time.Millisecond)

		assert.False(t, f.useCase.HasLiveShellAmongProcessIDs([]int{shellProcess.ProcessID()}))
	})
	t.Run("no shell, nothing found", func(t *testing.T) {
		f := newShellFixture()

		assert.False(t, f.useCase.HasLiveShellAmongProcessIDs([]int{1234}))
	})
}

func TestShellUseCase_LogsNameATerminalAsOne(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	f := newShellFixture()
	f.strictRepository()
	f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{{ID: "sh-1", ProjectID: "alpha", PlaceName: "alpha", Name: "alpha", Number: 1}}, nil)
	f.processProxy.On("Start", mock.Anything).Return(nil, errors.New("no such shell"))
	f.repository.On("Delete", mock.Anything, "sh-1").Return(errors.New("database is locked"))

	f.useCase.ProjectOpened(context.Background(), "alpha")

	assert.Contains(t, logged.String(), `msg="bring back a terminal" project=alpha terminal=sh-1 error="no such shell"`)
	assert.Contains(t, logged.String(), `msg="forget a terminal" terminal=sh-1 error="database is locked"`)
}

func TestShellUseCase_StopAllWhileShellsOpen(t *testing.T) {
	ctx := context.Background()

	t.Run("Fail: a shell opened after StopAll began is refused and nothing starts", func(t *testing.T) {
		f := newShellFixture()
		f.useCase.StopAll(ctx)

		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		assert.ErrorIs(t, err, ErrDaemonStopping)
		f.processProxy.AssertNotCalled(t, "Start", mock.Anything)
	})
	t.Run("Success: a shell whose open was in progress is ended by StopAll too", func(t *testing.T) {
		f := newShellFixture()
		starting := newScriptedShell(true)
		reached, proceed := make(chan struct{}), make(chan struct{})
		f.processProxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			close(reached)
			<-proceed
		}).Return(starting, nil).Once()
		opened := make(chan error, 1)
		go func() {
			_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
			opened <- err
		}()
		<-reached
		stopped := make(chan struct{})
		go func() {
			f.useCase.StopAll(ctx)
			close(stopped)
		}()

		select {
		case <-stopped:
			t.Fatal("StopAll returned while a shell was still opening")
		case <-time.After(50 * time.Millisecond):
		}
		close(proceed)
		<-stopped

		require.NoError(t, <-opened)
		starting.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
		assert.Empty(t, f.useCase.List("alpha"), "no shell outlives the Daemon's stop")
	})
}

// strictRepository drops the fixture's permissive repository so a test sets exactly the calls it expects.
func (f shellFixture) strictRepository() {
	f.repository.ExpectedCalls = nil
}

func TestShellUseCase_RemembersOpenTerminals(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: a Terminal is remembered before anyone can see it", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		visibleWhenSaved := make(chan int, 2)
		f.repository.On("Save", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			visibleWhenSaved <- len(f.useCase.List("alpha"))
		}).Return(nil)
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{{ID: "sh-0000000a", ProjectID: "alpha", PlaceName: "main", Name: "main", Number: 1}}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)
		f.useCase.ProjectOpened(ctx, "alpha")

		assert.Equal(t, 0, <-visibleWhenSaved, "the opened Terminal is not listed while it is saved")
		assert.Equal(t, 1, <-visibleWhenSaved, "the restored Terminal is not listed while it is saved")
		assert.Len(t, f.useCase.List("alpha"), 2)
	})
	t.Run("Success: a Terminal is remembered with its project, place, name and number", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("Save", mock.Anything, mock.Anything).Return(nil).Twice()
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/wt/auth", newScriptedShell(true))

		main, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)
		worker, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", WorktreeID: "w1"})
		require.NoError(t, err)
		defer f.useCase.StopAll(ctx)

		f.repository.AssertCalled(t, "Save", mock.Anything, Shell{
			ID: main.ShellID, ProjectID: "alpha", PlaceName: "main", Name: "main", Number: 1, CreatedAt: main.CreatedAt,
		})
		f.repository.AssertCalled(t, "Save", mock.Anything, Shell{
			ID: worker.ShellID, ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker", Number: 1,
			CreatedAt: worker.CreatedAt,
		})
	})
	t.Run("Fail: a Terminal that cannot be remembered is closed again", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("Save", mock.Anything, mock.Anything).Return(errBoom).Once()
		f.repository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)

		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		assert.ErrorIs(t, err, errBoom)
		shellProcess.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
		assert.Empty(t, f.useCase.List("alpha"))
	})
}

var errBoom = errors.New("record store down")

func TestShellUseCase_ForgetsTerminals(t *testing.T) {
	ctx := context.Background()
	t.Run("Success: closing the tab forgets the Terminal", func(t *testing.T) {
		f := newShellFixture()
		f.startsShell("/w/alpha", newScriptedShell(true))
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		require.NoError(t, f.useCase.Close(ctx, opened.ShellID))

		f.repository.AssertCalled(t, "Delete", mock.Anything, opened.ShellID)
	})
	t.Run("Success: a shell that ends by itself is forgotten", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
		forgotten := make(chan string, 1)
		f.repository.On("Delete", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { forgotten <- args.String(1) }).Return(nil).Once()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		shellProcess.exit()

		select {
		case shellID := <-forgotten:
			assert.Equal(t, opened.ShellID, shellID)
		case <-time.After(5 * time.Second):
			t.Fatal("the shell that ended was not forgotten")
		}
	})
	t.Run("Success: a forget that fails is only logged", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
		f.repository.On("Delete", mock.Anything, mock.Anything).Return(errBoom).Once()
		f.startsShell("/w/alpha", newScriptedShell(true))
		opened, _ := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		err := f.useCase.Close(ctx, opened.ShellID)

		assert.NoError(t, err)
		assert.Empty(t, f.useCase.List("alpha"))
	})
	t.Run("Success: closing the Project forgets all of its Terminals", func(t *testing.T) {
		f := newShellFixture()
		f.startsShell("/w/alpha", newScriptedShell(true))
		_, _ = f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		f.useCase.ProjectClosed(ctx, "alpha")

		f.repository.AssertCalled(t, "DeleteByProject", mock.Anything, "alpha")
		assert.Empty(t, f.useCase.List("alpha"))
	})
	t.Run("Success: forgetting the Project forgets its Terminals", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("DeleteByProject", mock.Anything, "alpha").Return(errBoom).Once()

		f.useCase.ProjectUnregistered(ctx, "alpha")

		f.repository.AssertExpectations(t)
	})
	t.Run("Success: a shell that ends once the Daemon began to stop is not forgotten, and no shell opens", func(t *testing.T) {
		f := newShellFixture()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)

		f.useCase.BeginStop()
		shellProcess.exit()
		require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)
		_, openErr := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})

		assert.ErrorIs(t, openErr, ErrDaemonStopping)
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		f.useCase.StopAll(ctx)
	})
	t.Run("Success: a shell that ended by itself shows as exited only once it is forgotten", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("Save", mock.Anything, mock.Anything).Return(nil).Once()
		var forgotten atomic.Bool
		f.repository.On("Delete", mock.Anything, mock.Anything).Run(func(mock.Arguments) { forgotten.Store(true) }).Return(nil).Once()
		shellProcess := newScriptedShell(true)
		f.startsShell("/w/alpha", shellProcess)
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)

		shellProcess.exit()

		require.Eventually(t, func() bool {
			if !exitedShell(f, "alpha") {
				return false
			}
			assert.True(t, forgotten.Load(), "the shell showed as exited before its record was gone")
			return true
		}, 5*time.Second, time.Millisecond)
	})
	t.Run("Success: a shell that ended just before the Daemon began to stop is kept, without waiting out the delay", func(t *testing.T) {
		f := newShellFixture()
		f.useCase.settings.ExitForgetDelay = time.Hour
		shellProcess := newScriptedShell(true)
		released := shellProcess.released()
		f.startsShell("/w/alpha", shellProcess)
		_, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)

		shellProcess.exit()
		<-released
		f.useCase.BeginStop()

		require.Eventually(t, func() bool { return exitedShell(f, "alpha") }, 5*time.Second, 5*time.Millisecond)
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		f.useCase.StopAll(ctx)
	})
	t.Run("Success: closing the tab during the wait is quick and forgets the shell once", func(t *testing.T) {
		f := newShellFixture()
		f.useCase.settings.ExitForgetDelay = time.Hour
		shellProcess := newScriptedShell(true)
		released := shellProcess.released()
		f.startsShell("/w/alpha", shellProcess)
		opened, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)

		shellProcess.exit()
		<-released
		require.NoError(t, f.useCase.Close(ctx, opened.ShellID))

		shellProcess.AssertNotCalled(t, "Signal", agent.ProcessSignalKill)
		f.repository.AssertNumberOfCalls(t, "Delete", 1)
		assert.Empty(t, f.useCase.List("alpha"))
	})
	t.Run("Success: stopping the Daemon forgets nothing", func(t *testing.T) {
		f := newShellFixture()
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/wt/auth", newScriptedShell(true))
		_, _ = f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		_, _ = f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha", WorktreeID: "w1"})

		f.useCase.StopAll(ctx)
		f.useCase.ProjectClosed(ctx, "alpha")

		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
		f.repository.AssertNotCalled(t, "DeleteByProject", mock.Anything, mock.Anything)
	})
}

func TestShellUseCase_ProjectOpened(t *testing.T) {
	ctx := context.Background()
	opened := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	main := Shell{ID: "sh-0000000a", ProjectID: "alpha", PlaceName: "main", Name: "main", Number: 1, CreatedAt: opened}
	secondMain := Shell{ID: "sh-0000000b", ProjectID: "alpha", PlaceName: "main", Name: "main (2)", Number: 2, CreatedAt: opened.Add(time.Second)}
	worker := Shell{ID: "sh-0000000c", ProjectID: "alpha", WorktreeID: "w1", PlaceName: "auth-worker", Name: "auth-worker", Number: 1, CreatedAt: opened.Add(2 * time.Second)}
	gone := Shell{ID: "sh-0000000d", ProjectID: "alpha", WorktreeID: "w9", PlaceName: "old-worker", Name: "old-worker", Number: 1, CreatedAt: opened.Add(3 * time.Second)}
	inRepository := Shell{ID: "sh-0000000e", ProjectID: "alpha", RepositoryPlace: "api", PlaceName: "api", Name: "api", Number: 1, CreatedAt: opened.Add(4 * time.Second)}
	goneRepository := Shell{ID: "sh-0000000f", ProjectID: "alpha", RepositoryPlace: "web", PlaceName: "web", Name: "web", Number: 1, CreatedAt: opened.Add(5 * time.Second)}
	type shown struct {
		ShellID, Name, WorkingDirectory string
		Status                          ShellStatus
	}

	tests := []struct {
		name            string
		projectID       string
		setup           func(f shellFixture)
		expected        []shown
		expectedDeleted []string
	}{
		{
			name: "Success: the Terminals left open come back in their order, in their places", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
				f.startsShell("/wt/auth", newScriptedShell(true))
			},
			expected: []shown{
				{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning},
				{ShellID: worker.ID, Name: "auth-worker", WorkingDirectory: "/wt/auth", Status: ShellStatusRunning},
			},
		},
		{
			name: "Success: numbered Terminals keep their names", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, secondMain}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
				f.startsShell("/w/alpha", newScriptedShell(true))
			},
			expected: []shown{
				{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning},
				{ShellID: secondMain.ID, Name: "main (2)", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning},
			},
		},
		{
			name: "Success: a numbered Terminal left alone keeps its number and name", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{secondMain}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
			},
			expected: []shown{{ShellID: secondMain.ID, Name: "main (2)", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning}},
		},
		{
			name: "Success: a Terminal whose worktree is gone is forgotten, the others come back", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, gone}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
			},
			expected:        []shown{{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning}},
			expectedDeleted: []string{gone.ID},
		},
		{
			name: "Success: a Terminal in a Project Repository's folder comes back there; one whose repository is gone is forgotten", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{inRepository, goneRepository}, nil)
				f.startsShell("/w/alpha/api", newScriptedShell(true))
			},
			expected:        []shown{{ShellID: inRepository.ID, Name: "api", WorkingDirectory: "/w/alpha/api", Status: ShellStatusRunning}},
			expectedDeleted: []string{goneRepository.ID},
		},
		{
			name: "Success: repository Terminals are kept when the repositories cannot be found", projectID: "alpha",
			setup: func(f shellFixture) {
				f.projectReader.ExpectedCalls = nil
				f.projectReader.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "alpha", RootPath: "/w/alpha", IsOpen: true}, nil)
				f.projectReader.On("Repositories", mock.Anything, "alpha").Return(nil, errWorktreesDown)
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, inRepository}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
			},
			expected: []shown{{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning}},
		},
		{
			name: "Success: a Terminal that cannot start is forgotten, the others come back", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
				f.processProxy.On("Start", mock.MatchedBy(func(spec agent.ProcessSpecDto) bool { return spec.WorkingDirectory == "/wt/auth" })).
					Return(nil, agent.ErrWorkingDirectoryMissing).Once()
			},
			expected:        []shown{{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning}},
			expectedDeleted: []string{worker.ID},
		},
		{
			name: "Success: worktree Terminals are kept when the worktrees cannot be listed", projectID: "alpha",
			setup: func(f shellFixture) {
				f.worktreeLister.ExpectedCalls = nil
				f.worktreeLister.On("ListByProject", mock.Anything, "alpha").Return(nil, errWorktreesDown)
				f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker}, nil)
				f.startsShell("/w/alpha", newScriptedShell(true))
			},
			expected: []shown{{ShellID: main.ID, Name: "main", WorkingDirectory: "/w/alpha", Status: ShellStatusRunning}},
		},
		{
			name: "Fail: nothing comes back in a Project that is not open", projectID: "gamma",
			setup: func(shellFixture) {},
		},
		{
			name: "Fail: nothing comes back in an unknown Project", projectID: "ghost",
			setup: func(shellFixture) {},
		},
		{
			name: "Fail: nothing comes back when the remembered Terminals cannot be read", projectID: "alpha",
			setup: func(f shellFixture) {
				f.repository.On("ListByProject", mock.Anything, "alpha").Return(nil, errBoom)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newShellFixture()
			f.strictRepository()
			f.repository.On("Delete", mock.Anything, mock.Anything).Return(nil).Maybe()
			f.repository.On("Save", mock.Anything, mock.Anything).Return(nil).Maybe()
			tt.setup(f)
			defer f.useCase.StopAll(ctx)

			f.useCase.ProjectOpened(ctx, tt.projectID)

			listed := []shown{}
			for _, dto := range f.useCase.List(tt.projectID) {
				listed = append(listed, shown{ShellID: dto.ShellID, Name: dto.Name, WorkingDirectory: dto.WorkingDirectory, Status: dto.Status})
			}
			assert.Equal(t, append([]shown{}, tt.expected...), listed)
			for _, deleted := range tt.expectedDeleted {
				f.repository.AssertCalled(t, "Delete", mock.Anything, deleted)
			}
			if len(tt.expectedDeleted) == 0 {
				f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
			}
			f.repository.AssertNumberOfCalls(t, "Save", len(tt.expected))
			for _, restored := range tt.expected {
				f.repository.AssertCalled(t, "Save", mock.Anything, mock.MatchedBy(func(record Shell) bool { return record.ID == restored.ShellID }))
			}
		})
	}

	t.Run("Success: the worktrees are not looked up when no Terminal worked in one", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		f.worktreeLister.AssertNotCalled(t, "ListByProject", mock.Anything, mock.Anything)
		f.projectReader.AssertNotCalled(t, "Repositories", mock.Anything, mock.Anything)
		assert.Len(t, f.useCase.List("alpha"), 1)
	})
	t.Run("Success: a restored Terminal is remembered again as it is", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{worker}, nil)
		f.startsShell("/wt/auth", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		f.repository.AssertCalled(t, "Save", mock.Anything, worker)
	})
	t.Run("Success: an overlapping bringing back of the same Project waits and never starts a Terminal twice", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)
		reached, proceed := make(chan struct{}), make(chan struct{})
		f.processProxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			close(reached)
			<-proceed
		}).Return(newScriptedShell(true), nil).Once()
		defer f.useCase.StopAll(ctx)
		first := make(chan struct{})
		go func() {
			f.useCase.ProjectOpened(ctx, "alpha")
			close(first)
		}()
		<-reached
		second := make(chan struct{})
		go func() {
			f.useCase.ProjectOpened(ctx, "alpha")
			close(second)
		}()

		select {
		case <-second:
			t.Fatal("the second bringing back did not wait for the first")
		case <-time.After(50 * time.Millisecond):
		}
		close(proceed)
		<-first
		<-second

		f.processProxy.AssertNumberOfCalls(t, "Start", 1)
		listed := f.useCase.List("alpha")
		require.Len(t, listed, 1)
		assert.Equal(t, main.ID, listed[0].ShellID)
	})

	t.Run("Success: a restored Terminal starts fresh at the default size and keeps its opening time", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		started := f.processProxy.Calls[0].Arguments.Get(0).(agent.ProcessSpecDto)
		assert.Equal(t, agent.DefaultTerminalSize, started.Size)
		listed := f.useCase.List("alpha")
		require.Len(t, listed, 1)
		assert.True(t, opened.Equal(listed[0].CreatedAt))
		replay, watcher, err := f.useCase.Watch(ctx, main.ID)
		require.NoError(t, err)
		watcher.Stop()
		assert.Empty(t, replay)
	})
	t.Run("Success: a Terminal already held is not started again", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)
		f.startsShell("/w/alpha", newScriptedShell(true))
		defer f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")
		f.useCase.ProjectOpened(ctx, "alpha")

		f.processProxy.AssertNumberOfCalls(t, "Start", 1)
		assert.Len(t, f.useCase.List("alpha"), 1)
	})
	t.Run("Success: a Terminal whose number was taken meanwhile comes back with the next one and is remembered so", func(t *testing.T) {
		f := newShellFixture()
		f.startsShell("/w/alpha", newScriptedShell(true))
		f.startsShell("/w/alpha", newScriptedShell(true))
		newer, err := f.useCase.Open(ctx, OpenShellDto{ProjectID: "alpha"})
		require.NoError(t, err)
		defer f.useCase.StopAll(ctx)
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)

		f.useCase.ProjectOpened(ctx, "alpha")

		listed := f.useCase.List("alpha")
		require.Len(t, listed, 2)
		assert.Equal(t, []string{newer.ShellID, main.ID}, []string{listed[0].ShellID, listed[1].ShellID})
		assert.Equal(t, "main (2)", listed[1].Name)
		f.repository.AssertCalled(t, "Save", mock.Anything, Shell{
			ID: main.ID, ProjectID: "alpha", PlaceName: "main", Name: "main (2)", Number: 2, CreatedAt: opened,
		})
	})
	t.Run("Fail: a restored Terminal that cannot be remembered again is closed and forgotten", func(t *testing.T) {
		f := newShellFixture()
		f.strictRepository()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main}, nil)
		f.repository.On("Save", mock.Anything, mock.Anything).Return(errBoom)
		f.repository.On("Delete", mock.Anything, main.ID).Return(nil)
		restored := newScriptedShell(true)
		f.startsShell("/w/alpha", restored)

		f.useCase.ProjectOpened(ctx, "alpha")

		restored.AssertCalled(t, "Signal", agent.ProcessSignalHangUp)
		assert.Empty(t, f.useCase.List("alpha"))
		f.repository.AssertCalled(t, "Delete", mock.Anything, main.ID)
	})
	t.Run("Fail: nothing comes back while the Daemon stops", func(t *testing.T) {
		f := newShellFixture()
		f.repository.On("ListByProject", mock.Anything, "alpha").Return([]Shell{main, worker}, nil)
		f.useCase.StopAll(ctx)

		f.useCase.ProjectOpened(ctx, "alpha")

		f.processProxy.AssertNotCalled(t, "Start", mock.Anything)
		f.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
	})
}
