package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// testGrace is long enough for a polite stop on a machine that is busy; a test that waits for its end shortens it.
const testGrace = 5 * time.Second

var errStorage = errors.New("storage failed")

// scriptedProcess is a mocked program that prints its output, then runs until end is called.
type scriptedProcess struct {
	*MockRunningProcess
	// release is closed when the program ends; outputEnd when its terminal output ends.
	release   chan struct{}
	outputEnd chan struct{}
	// speak lets the program print its late chunk.
	speak      chan struct{}
	programEnd sync.Once
	outputOnce sync.Once
}

func newScriptedProcess(exitCode int, output ...string) *scriptedProcess {
	return newScriptedProcessWithLateOutput(exitCode, "", output...)
}

// newScriptedProcessWithLateOutput also prints late once speak is closed.
func newScriptedProcessWithLateOutput(exitCode int, late string, output ...string) *scriptedProcess {
	process := &scriptedProcess{MockRunningProcess: new(MockRunningProcess), release: make(chan struct{}), outputEnd: make(chan struct{}), speak: make(chan struct{})}
	for _, chunk := range output {
		process.On("Read", mock.Anything).Run(func(args mock.Arguments) { copy(args.Get(0).([]byte), chunk) }).Return(len(chunk), nil).Once()
	}
	if late != "" {
		process.On("Read", mock.Anything).Run(func(args mock.Arguments) {
			<-process.speak
			copy(args.Get(0).([]byte), late)
		}).Return(len(late), nil).Once()
	}
	process.On("Read", mock.Anything).Run(func(mock.Arguments) { <-process.outputEnd }).Return(0, io.EOF).Maybe()
	process.On("Wait").Run(func(mock.Arguments) { <-process.release }).Return(exitCode).Once()
	process.On("Close").Return(nil).Maybe()
	process.On("ProcessID").Return(int(scriptedProcessIDs.Add(1))).Maybe()
	return process
}

// scriptedProcessIDs hands every scripted program a process identifier of its own.
var scriptedProcessIDs atomic.Int32

// end makes the program finish and its output end.
func (p *scriptedProcess) end() {
	p.endProgram()
	p.endOutput()
}

// endProgram makes the program finish while its terminal output stays open (a helper still holds the terminal).
func (p *scriptedProcess) endProgram() {
	p.programEnd.Do(func() { close(p.release) })
}

// endOutput makes the terminal output end.
func (p *scriptedProcess) endOutput() {
	p.outputOnce.Do(func() { close(p.outputEnd) })
}

// endsOn makes the program finish when the signal arrives.
func (p *scriptedProcess) endsOn(signal ProcessSignal) {
	p.On("Signal", signal).Run(func(mock.Arguments) { p.end() }).Return(nil).Maybe()
}

type useCaseFixture struct {
	useCase    *AgentUseCase
	repository *MockAgentRepository
	boards     *MockBoardRepository
	proxy      *MockProcessProxy
	projects   *MockProjectReader
	preparer   *MockAgentLaunchPreparer
	chooser    *MockAgentProgramChooser
	folders    *MockFolderProxy
	updates    chan Agent
}

// claudeLaunch is what the chooser answers in these tests: Claude Code, installed, at auto.
var claudeLaunch = agentprogram.ProgramLaunchVo{
	Kind: agentprogram.AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: agentprogram.PermissionLevelAuto, ReceivesTurnReminders: true,
}

// newChooser is a chooser that lets every Root Agent run Claude Code at auto.
func newChooser() *MockAgentProgramChooser {
	chooser := new(MockAgentProgramChooser)
	chooser.On("Choose", mock.Anything).Return(claudeLaunch, nil).Maybe()
	return chooser
}

// newScreen is a screen that takes everything and shows nothing; a test that looks at it says first what it shows.
func newScreen() *MockScreen {
	screen := new(MockScreen)
	screen.On("Write", mock.Anything).Maybe()
	screen.On("Resize", mock.Anything).Maybe()
	screen.On("Close").Maybe()
	return screen
}

// screensOf opens the same screen for every agent.
func screensOf(screen *MockScreen) *MockScreenProxy {
	screens := new(MockScreenProxy)
	screens.On("Open", mock.Anything).Return(screen).Maybe()
	return screens
}

// newScreens opens blank screens.
func newScreens() *MockScreenProxy {
	screen := newScreen()
	screen.On("Shown").Return("").Maybe()
	screen.On("Lines").Return([]string{}).Maybe()
	screen.On("TakesPastes").Return(false).Maybe()
	return screensOf(screen)
}

// newFixture builds the use case on mocks; every Update is reported on fixture.updates.
func newFixture(t *testing.T) *useCaseFixture {
	t.Helper()
	return newFixtureWithCap(t, 0)
}

// newFixtureWithCap is newFixture for a daemon whose projects may have at most concurrencyCap live agents.
func newFixtureWithCap(t *testing.T, concurrencyCap int) *useCaseFixture {
	t.Helper()
	return newFixtureWithScreens(t, concurrencyCap, newScreens())
}

// newFixtureWithScreens is newFixtureWithCap whose agents' output is drawn on the given screens.
func newFixtureWithScreens(t *testing.T, concurrencyCap int, screens IScreenProxy) *useCaseFixture {
	t.Helper()
	fixture := &useCaseFixture{
		repository: new(MockAgentRepository), boards: new(MockBoardRepository), proxy: new(MockProcessProxy), projects: new(MockProjectReader),
		preparer: new(MockAgentLaunchPreparer), chooser: newChooser(), folders: new(MockFolderProxy), updates: make(chan Agent, 10),
	}
	fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
		fixture.updates <- *args.Get(1).(*Agent)
	}).Return(nil).Maybe()
	fixture.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: true}, nil).Maybe()
	fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil).Maybe()
	fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
	fixture.folders.On("Exists", mock.Anything).Return(true).Maybe()
	expectWorkBoard(fixture.boards)
	fixture.useCase = NewAgentUseCase(fixture.repository, fixture.boards, fixture.proxy, fixture.projects, fixture.preparer, fixture.chooser, fixture.folders, screens, testGrace, 1024, concurrencyCap)
	return fixture
}

// workBoard is the open Board the tests start their Root Agents on.
var workBoard = Board{ID: "brd-work", ProjectID: "p1", Name: "work", NameKey: "work"}

// expectWorkBoard lets every start that names the Board "work" join workBoard.
func expectWorkBoard(boards *MockBoardRepository) {
	boards.On("FindOpenByKey", mock.Anything, "p1", "work").Return(&workBoard, nil).Maybe()
	boards.On("FindByIDs", mock.Anything, []string{workBoard.ID}).Return([]Board{workBoard}, nil).Maybe()
}

// workBoards is a Board repository that knows only workBoard.
func workBoards() *MockBoardRepository {
	boards := new(MockBoardRepository)
	expectWorkBoard(boards)
	return boards
}

// awaitStopping returns once the Daemon refuses new starts and has drained the lines.
func (f *useCaseFixture) awaitStopping(t *testing.T) {
	t.Helper()
	assert.Eventually(t, func() bool {
		f.useCase.live.mutex.Lock()
		defer f.useCase.live.mutex.Unlock()
		return f.useCase.live.stopping
	}, 5*time.Second, time.Millisecond)
}

func (f *useCaseFixture) expectCreate() {
	f.repository.On("Create", mock.Anything, mock.Anything).Return(nil)
}

func (f *useCaseFixture) nextUpdate(t *testing.T) Agent {
	t.Helper()
	select {
	case record := <-f.updates:
		return record
	case <-time.After(5 * time.Second):
		t.Fatal("no record update")
		return Agent{}
	}
}

// awaitEndKept waits, after the agent's exit record arrived, until the Daemon has let go of the ended agent: it is
// forgotten among the running agents in the same step that keeps its output, a moment after the record is written.
func (f *useCaseFixture) awaitEndKept(t *testing.T, agentID string) {
	t.Helper()
	require.Eventually(t, func() bool { return !f.useCase.HasProgramEnded(agentID) }, 5*time.Second, time.Millisecond,
		"the ended agent %s is let go and its output kept", agentID)
}

// startScripted starts an agent whose program is the given script and returns its dto.
func (f *useCaseFixture) startScripted(t *testing.T, process IRunningProcess) AgentDto {
	t.Helper()
	f.expectCreate()
	f.proxy.On("Start", mock.Anything).Return(process, nil).Once()
	dto, err := f.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep", Arguments: []string{"30"}})
	require.NoError(t, err)
	return dto
}

// watchUntilReplayed watches until the replay equals expected (the pump is asynchronous) and returns that watcher.
func (f *useCaseFixture) watchUntilReplayed(t *testing.T, id, expected string) *WatchDomain {
	t.Helper()
	var found *WatchDomain
	require.Eventually(t, func() bool {
		replay, watcher, err := f.useCase.Watch(context.Background(), id)
		if err == nil && string(replay) == expected {
			found = watcher
			return true
		}
		if err == nil {
			watcher.Stop()
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
	return found
}

func TestAgentUseCase_Start(t *testing.T) {
	tests := []struct {
		name          string
		dto           StartAgentDto
		proxyError    error
		createError   error
		chooseError   error
		expectedError error
	}{
		{name: "Success: agent starts running", dto: StartAgentDto{ProjectID: "p1", Board: "work", Name: "greeter", WorkingDirectory: "/work", Command: "claude", Arguments: []string{"hello"}}},
		{
			name: "Fail: a program that is no Agent Program is refused and nothing is created", dto: StartAgentDto{ProjectID: "p1", Board: "work", Command: "bash"},
			chooseError:   agentprogram.ErrProgramUnsupported.Reworded("not a supported agent program; open a Terminal for that"),
			expectedError: agentprogram.ErrProgramUnsupported,
		},
		{name: "Fail: project is required", dto: StartAgentDto{Command: "echo"}, expectedError: ErrProjectRequired},
		{name: "Fail: working directory missing", dto: StartAgentDto{ProjectID: "p1", Board: "work", Command: "echo"}, proxyError: ErrWorkingDirectoryMissing, expectedError: ErrWorkingDirectoryMissing},
		{name: "Fail: program cannot start", dto: StartAgentDto{ProjectID: "p1", Board: "work", Command: "nope"}, proxyError: ErrCannotStart, expectedError: ErrCannotStart},
		{name: "Fail: record cannot be stored", dto: StartAgentDto{ProjectID: "p1", Board: "work", Command: "echo"}, createError: errStorage, expectedError: errStorage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			process := newScriptedProcess(0)
			switch {
			case tt.chooseError != nil:
				fixture.chooser.ExpectedCalls = nil
				fixture.chooser.On("Choose", mock.Anything).Return(nil, tt.chooseError)
			case tt.proxyError != nil:
				fixture.proxy.On("Start", mock.Anything).Return(nil, tt.proxyError)
			case tt.dto.ProjectID != "":
				fixture.proxy.On("Start", mock.Anything).Return(process, nil)
			}
			fixture.repository.On("Create", mock.Anything, mock.Anything).Return(tt.createError).Maybe()
			process.On("Signal", ProcessSignalKill).Run(func(mock.Arguments) { process.end() }).Return(nil).Maybe()

			if tt.dto.ParentAgentID != "" {
				fixture.repository.On("FindByID", mock.Anything, tt.dto.ParentAgentID).Return(&Agent{ID: tt.dto.ParentAgentID, ProjectID: "p1", BoardID: workBoard.ID}, nil)
			}
			dto, err := fixture.useCase.Start(context.Background(), tt.dto)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				if tt.chooseError != nil {
					assert.EqualError(t, err, tt.chooseError.Error())
					fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
					fixture.preparer.AssertNotCalled(t, "Prepare", mock.Anything, mock.Anything)
				}
				if tt.createError != nil {
					process.AssertCalled(t, "Signal", ProcessSignalKill)
					process.AssertCalled(t, "Wait")
				} else {
					fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				}
				return
			}
			require.NoError(t, err)
			assert.Len(t, dto.ID, 12)
			assert.Equal(t, "p1", dto.ProjectID)
			assert.Equal(t, "greeter", dto.Name)
			assert.Equal(t, "/bin/claude", dto.Command)
			assert.Equal(t, []string{"hello"}, dto.Arguments)
			assert.Equal(t, AgentStatusRunning, dto.Status)
			fixture.repository.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(record *Agent) bool {
				return record.ID == dto.ID && record.Status == "running"
			}))
			process.end()
			fixture.nextUpdate(t)
		})
	}
}

func TestAgentUseCase_Start_ProjectAndLaunch(t *testing.T) {
	open := project.ProjectDto{ProjectID: "p-shop", Name: "shop", IsOpen: true}
	tests := []struct {
		name            string
		setup           func(f *useCaseFixture)
		dto             StartAgentDto
		expectedError   error
		expectStarted   bool
		expectedProject string
	}{
		{
			name:            "Success: a project named by its display name is recorded under its identifier",
			setup:           func(f *useCaseFixture) { f.projects.On("Get", mock.Anything, "shop").Return(open, nil) },
			dto:             StartAgentDto{ProjectID: "shop", Board: "work", Command: "sleep"},
			expectStarted:   true,
			expectedProject: "p-shop",
		},
		{
			name: "Fail: unknown project records no agent",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)
			},
			dto:           StartAgentDto{ProjectID: "ghost", Command: "sleep"},
			expectedError: project.ErrProjectNotFound,
		},
		{
			name: "Fail: closed project records no agent",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p-shop", IsOpen: false}, nil)
			},
			dto:           StartAgentDto{ProjectID: "shop", Board: "work", Command: "sleep"},
			expectedError: ErrProjectNotOpen,
		},
		{
			name: "Fail: launch preparation fails and nothing is started",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "shop").Return(open, nil)
				f.preparer.ExpectedCalls = nil
				f.preparer.On("Prepare", mock.Anything, mock.Anything).Return(nil, errStorage)
				f.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
			},
			dto:           StartAgentDto{ProjectID: "shop", Board: "work", Command: "sleep"},
			expectedError: errStorage,
		},
	}
	shopBoard := Board{ID: "brd-shop", ProjectID: "p-shop", Name: "work", NameKey: "work"}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			tt.setup(fixture)
			fixture.boards.On("FindOpenByKey", mock.Anything, "p-shop", "work").Return(&shopBoard, nil).Maybe()
			fixture.boards.On("FindByIDs", mock.Anything, []string{shopBoard.ID}).Return([]Board{shopBoard}, nil).Maybe()
			process := newScriptedProcess(0)
			fixture.repository.On("Create", mock.Anything, mock.Anything).Return(nil).Maybe()
			fixture.proxy.On("Start", mock.Anything).Return(process, nil).Maybe()

			if tt.dto.ParentAgentID != "" {
				fixture.repository.On("FindByID", mock.Anything, tt.dto.ParentAgentID).Return(&Agent{ID: tt.dto.ParentAgentID, ProjectID: "p1", BoardID: workBoard.ID}, nil)
			}
			dto, err := fixture.useCase.Start(context.Background(), tt.dto)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				fixture.repository.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
				fixture.proxy.AssertNotCalled(t, "Start", mock.Anything)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedProject, dto.ProjectID)
			assert.Equal(t, 0, dto.SpawnDepth)
			assert.Empty(t, dto.ParentAgentID)
			process.end()
			fixture.nextUpdate(t)
		})
	}
}

func TestAgentUseCase_Start_AppliesLaunchAdditionsWithoutStoringThem(t *testing.T) {
	spawned := agentprogram.ProgramLaunchVo{
		Kind: agentprogram.AgentProgramCodex, Executable: "/opt/codex", Options: []string{"--search"}, Model: "gpt-5.5",
		PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true,
	}
	tests := []struct {
		name             string
		dto              StartAgentDto
		chosen           *agentprogram.ProgramChoiceDto
		expectedLaunch   LaunchDto
		expectedProgram  agentprogram.AgentProgramKind
		expectedCommand  string
		expectedRecorded []string
	}{
		{
			name: "Success: a Root Agent's program and level are chosen here, uncapped",
			dto: StartAgentDto{
				ProjectID: "p1", Board: "work", Command: "claude-code", Arguments: []string{"--own"}, PermissionLevel: "approve_everything",
				Environment: map[string]string{"KEPT": "yes", "A": "own"},
			},
			chosen:          &agentprogram.ProgramChoiceDto{Program: "claude-code", PermissionLevel: "approve_everything", Root: true},
			expectedLaunch:  LaunchDto{ProjectID: "p1", Program: agentprogram.AgentProgramClaudeCode, PermissionLevel: agentprogram.PermissionLevelAuto, Arguments: []string{"--own"}},
			expectedProgram: agentprogram.AgentProgramClaudeCode, expectedCommand: "/bin/claude", expectedRecorded: []string{"--own"},
		},
		{
			name: "Success: a Sub-agent starts with the launch its spawn checked and its task",
			dto: StartAgentDto{
				ProjectID: "p1", Launch: &spawned, Task: "do it", ParentAgentID: "parent-1", SpawnDepth: 2, Role: "coder",
				Environment: map[string]string{"KEPT": "yes", "A": "own"},
			},
			expectedLaunch: LaunchDto{
				ProjectID: "p1", SpawnDepth: 2, Program: agentprogram.AgentProgramCodex, Model: "gpt-5.5",
				PermissionLevel: agentprogram.PermissionLevelApproveEdits, Task: "do it", Arguments: []string{"--search"},
			},
			expectedProgram: agentprogram.AgentProgramCodex, expectedCommand: "/opt/codex", expectedRecorded: []string{"--search"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.preparer.ExpectedCalls = nil
			fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
			fixture.preparer.On("Prepare", mock.Anything, mock.MatchedBy(func(dto LaunchDto) bool {
				expected := tt.expectedLaunch
				expected.AgentID, expected.Environment = dto.AgentID, map[string]string{"KEPT": "yes", "A": "own"}
				return len(dto.AgentID) == 12 && assert.ObjectsAreEqual(expected, dto)
			})).Return(LaunchAdditionsDto{
				Environment: map[string]string{"CAJEX_AGENT_TOKEN": "token-1", "A": "added"},
				Arguments:   []string{"--mcp-config", "/m.json", "--own-or-options", "--permission-mode", "auto"},
			}, nil)
			process := newScriptedProcess(0)
			fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool {
				return spec.Command == tt.expectedCommand &&
					assert.ObjectsAreEqual([]string{"--mcp-config", "/m.json", "--own-or-options", "--permission-mode", "auto"}, spec.Arguments) &&
					assert.ObjectsAreEqual(map[string]string{"CAJEX_AGENT_TOKEN": "token-1", "A": "added", "KEPT": "yes"}, spec.Environment)
			})).Return(process, nil)
			fixture.repository.On("Create", mock.Anything, mock.MatchedBy(func(record *Agent) bool {
				return assert.ObjectsAreEqual(tt.expectedRecorded, record.Arguments) && record.Program == string(tt.expectedProgram) &&
					record.ParentAgentID == tt.dto.ParentAgentID && record.Task == tt.dto.Task
			})).Return(nil)

			if tt.dto.ParentAgentID != "" {
				fixture.repository.On("FindByID", mock.Anything, tt.dto.ParentAgentID).Return(&Agent{ID: tt.dto.ParentAgentID, ProjectID: "p1", BoardID: workBoard.ID}, nil)
			}
			dto, err := fixture.useCase.Start(context.Background(), tt.dto)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedProgram, dto.Program)
			assert.True(t, dto.ReceivesTurnReminders)
			if tt.chosen != nil {
				fixture.chooser.AssertCalled(t, "Choose", *tt.chosen)
			} else {
				fixture.chooser.AssertNotCalled(t, "Choose", mock.Anything)
			}
			process.end()
			fixture.nextUpdate(t)
			fixture.repository.AssertExpectations(t)
			fixture.proxy.AssertExpectations(t)
		})
	}
}

func TestAgentUseCase_RecordsHowTheProgramEnded(t *testing.T) {
	tests := []struct {
		name           string
		exitCode       int
		expectedCode   int
		expectedReason string
	}{
		{name: "Success: finished successfully", exitCode: 0, expectedCode: 0, expectedReason: "process_exited"},
		{name: "Success: finished with a failure code", exitCode: 3, expectedCode: 3, expectedReason: "process_exited"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			process := newScriptedProcess(tt.exitCode)
			dto := fixture.startScripted(t, process)

			process.end()
			record := fixture.nextUpdate(t)

			assert.Equal(t, dto.ID, record.ID)
			assert.Equal(t, "exited", record.Status)
			require.NotNil(t, record.ExitCode)
			assert.Equal(t, tt.expectedCode, *record.ExitCode)
			assert.Equal(t, tt.expectedReason, record.ExitReason)
			assert.NotNil(t, record.ExitedAt)
		})
	}
}

func TestAgentUseCase_ExitIsStillRecordedWhenTheStoreFails(t *testing.T) {
	fixture := newFixture(t)
	updated := make(chan struct{})
	fixture.repository.ExpectedCalls = nil
	fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(mock.Arguments) { close(updated) }).Return(errStorage)
	process := newScriptedProcess(0, "bye")
	fixture.startScripted(t, process)

	process.end()
	<-updated

	// The agent has ended anyway: input is refused as not running (after the live entry is gone).
	assert.Eventually(t, func() bool {
		fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{ID: "x"}, nil).Once()
		return errors.Is(fixture.useCase.SendInput(context.Background(), "x", nil), ErrAgentNotRunning)
	}, 5*time.Second, 10*time.Millisecond)
}

func TestAgentUseCase_Stop(t *testing.T) {
	tests := []struct {
		name           string
		endsOn         []ProcessSignal
		exitCode       int
		expectedKilled bool
	}{
		{name: "Success: polite request ends the agent", endsOn: []ProcessSignal{ProcessSignalTerminate}, exitCode: 143},
		{name: "Success: forced after the grace period", endsOn: []ProcessSignal{ProcessSignalKill}, exitCode: 137, expectedKilled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			if tt.expectedKilled {
				fixture.useCase.stopGracePeriod = 50 * time.Millisecond
			}
			process := newScriptedProcess(tt.exitCode)
			for _, signal := range tt.endsOn {
				process.endsOn(signal)
			}
			process.On("Signal", ProcessSignalTerminate).Return(nil).Maybe()
			dto := fixture.startScripted(t, process)
			fixture.repository.On("FindByID", mock.Anything, dto.ID).Return(&Agent{ID: dto.ID, Status: "exited", ExitCode: &tt.exitCode, ExitReason: "stopped"}, nil)

			stopped, err := fixture.useCase.Stop(context.Background(), dto.ID)

			require.NoError(t, err)
			assert.Equal(t, AgentStatusExited, stopped.Status)
			require.NotNil(t, stopped.ExitCode)
			assert.Equal(t, tt.exitCode, *stopped.ExitCode)
			record := fixture.nextUpdate(t)
			assert.Equal(t, "stopped", record.ExitReason)
			process.AssertCalled(t, "Signal", ProcessSignalTerminate)
			if tt.expectedKilled {
				process.AssertCalled(t, "Signal", ProcessSignalKill)
			} else {
				process.AssertNotCalled(t, "Signal", ProcessSignalKill)
			}
		})
	}
}

func TestAgentUseCase_Stop_ForcesWhenTheCallerGivesUp(t *testing.T) {
	fixture := newFixture(t)
	fixture.useCase.stopGracePeriod = time.Hour
	process := newScriptedProcess(137)
	process.On("Signal", ProcessSignalTerminate).Return(nil)
	process.endsOn(ProcessSignalKill)
	dto := fixture.startScripted(t, process)
	fixture.repository.On("FindByID", mock.Anything, dto.ID).Return(&Agent{ID: dto.ID, Status: "exited"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := fixture.useCase.Stop(ctx, dto.ID)

	require.NoError(t, err)
	process.AssertCalled(t, "Signal", ProcessSignalKill)
}

func TestAgentUseCase_Stop_NotLive(t *testing.T) {
	tests := []struct {
		name           string
		found          *Agent
		findError      error
		expectedStatus AgentStatus
		expectedError  error
	}{
		{name: "Success: an exited agent is returned unchanged", found: &Agent{ID: "a1", Status: "exited", ExitCode: new(3)}, expectedStatus: AgentStatusExited},
		{name: "Success: a record that says running though nothing runs (its exit was not stored) is returned at once", found: &Agent{ID: "a1", Status: "running"}, expectedStatus: AgentStatusRunning},
		{name: "Fail: unknown agent", findError: ErrAgentNotFound, expectedError: ErrAgentNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.useCase.stopGracePeriod = time.Hour
			fixture.repository.On("FindByID", mock.Anything, "a1").Return(tt.found, tt.findError)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			dto, err := fixture.useCase.Stop(ctx, "a1")

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			require.NoError(t, ctx.Err(), "nothing was waited for")
			assert.Equal(t, tt.expectedStatus, dto.Status)
			fixture.repository.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		})
	}
}

func TestAgentUseCase_StopAll(t *testing.T) {
	fixture := newFixture(t)
	first, second := newScriptedProcess(143), newScriptedProcess(143)
	for _, process := range []*scriptedProcess{first, second} {
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
	}
	firstDto := fixture.startScripted(t, first)
	secondDto := fixture.startScripted(t, second)
	fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{Status: "exited"}, nil)

	fixture.useCase.StopAll(context.Background())

	first.AssertCalled(t, "Signal", ProcessSignalTerminate)
	second.AssertCalled(t, "Signal", ProcessSignalTerminate)
	assert.ElementsMatch(t, []string{firstDto.ID, secondDto.ID}, []string{fixture.nextUpdate(t).ID, fixture.nextUpdate(t).ID})
}

func TestAgentUseCase_SendInputAndResize(t *testing.T) {
	size := TerminalSizeVo{Columns: 100, Rows: 30}
	tests := []struct {
		name          string
		act           func(useCase *AgentUseCase, id string) error
		expectedCall  string
		expectedError error
	}{
		{name: "Success: keystrokes reach the program", act: func(u *AgentUseCase, id string) error { return u.SendInput(context.Background(), id, []byte("hi\n")) }, expectedCall: "Write"},
		{name: "Success: resize reaches the program", act: func(u *AgentUseCase, id string) error { return u.Resize(context.Background(), id, size) }, expectedCall: "Resize"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			process := newScriptedProcess(0)
			process.On("Write", []byte("hi\n")).Return(3, nil).Maybe()
			process.On("Resize", size).Return(nil).Maybe()
			dto := fixture.startScripted(t, process)

			require.NoError(t, tt.act(fixture.useCase, dto.ID))

			process.AssertCalled(t, tt.expectedCall, mock.Anything)
			process.end()
			fixture.nextUpdate(t)
		})
	}
}

func TestAgentUseCase_SendInputAndResize_NotLive(t *testing.T) {
	size := TerminalSizeVo{Columns: 100, Rows: 30}
	actions := map[string]func(useCase *AgentUseCase, id string) error{
		"input":  func(u *AgentUseCase, id string) error { return u.SendInput(context.Background(), id, []byte("x")) },
		"resize": func(u *AgentUseCase, id string) error { return u.Resize(context.Background(), id, size) },
	}
	tests := []struct {
		name          string
		found         *Agent
		findError     error
		expectedError error
	}{
		{name: "an exited agent is not running", found: &Agent{ID: "a1", Status: "exited"}, expectedError: ErrAgentNotRunning},
		{name: "an unknown agent is not found", findError: ErrAgentNotFound, expectedError: ErrAgentNotFound},
	}
	for action, act := range actions {
		for _, tt := range tests {
			t.Run("Fail: "+action+" to "+tt.name, func(t *testing.T) {
				fixture := newFixture(t)
				fixture.repository.On("FindByID", mock.Anything, "a1").Return(tt.found, tt.findError)

				assert.ErrorIs(t, act(fixture.useCase, "a1"), tt.expectedError)
			})
		}
	}
}

func TestAgentUseCase_Watch(t *testing.T) {
	t.Run("Success: replay of recent output, then live output, then the end", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0, "ready")
		dto := fixture.startScripted(t, process)

		watcher := fixture.watchUntilReplayed(t, dto.ID, "ready")
		defer watcher.Stop()

		process.end()
		fixture.nextUpdate(t)
		_, open := <-watcher.Output()
		assert.False(t, open, "the watch ends when the agent exits")
	})

	t.Run("Success: an agent that exited during this life replays its output and ends", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0, "bye")
		dto := fixture.startScripted(t, process)
		fixture.watchUntilReplayed(t, dto.ID, "bye").Stop()
		process.end()
		fixture.nextUpdate(t)

		watcher := fixture.watchUntilReplayed(t, dto.ID, "bye")
		_, open := <-watcher.Output()
		assert.False(t, open)
	})

	t.Run("Success: a recorded agent from before a restart has an empty replay and ends", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "old").Return(&Agent{ID: "old", Status: "exited"}, nil)

		replay, watcher, err := fixture.useCase.Watch(context.Background(), "old")

		require.NoError(t, err)
		assert.Empty(t, replay)
		_, open := <-watcher.Output()
		assert.False(t, open)
	})

	t.Run("Fail: unknown agent", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "nope").Return(nil, ErrAgentNotFound)

		_, _, err := fixture.useCase.Watch(context.Background(), "nope")

		assert.ErrorIs(t, err, ErrAgentNotFound)
	})
}

func TestAgentUseCase_ListAndGet(t *testing.T) {
	fixture := newFixture(t)
	records := []Agent{{ID: "a", ProjectID: "p1", Status: "running"}, {ID: "b", ProjectID: "p2", Status: "exited"}}
	fixture.repository.On("FindAll", mock.Anything, "").Return(records, nil)
	fixture.repository.On("FindAll", mock.Anything, "p9").Return([]Agent{}, nil)
	fixture.repository.On("FindAll", mock.Anything, "broken").Return(nil, errStorage)
	fixture.repository.On("FindByID", mock.Anything, "a").Return(&records[0], nil)
	fixture.repository.On("FindByID", mock.Anything, "nope").Return(nil, ErrAgentNotFound)

	all, err := fixture.useCase.List(context.Background(), "")
	require.NoError(t, err)
	require.Len(t, all, 2)
	assert.Equal(t, "a", all[0].ID)
	assert.Equal(t, AgentStatusExited, all[1].Status)

	none, err := fixture.useCase.List(context.Background(), "p9")
	require.NoError(t, err)
	assert.Empty(t, none)

	_, err = fixture.useCase.List(context.Background(), "broken")
	assert.ErrorIs(t, err, errStorage)

	one, err := fixture.useCase.Get(context.Background(), "a")
	require.NoError(t, err)
	assert.Equal(t, "p1", one.ProjectID)

	_, err = fixture.useCase.Get(context.Background(), "nope")
	assert.ErrorIs(t, err, ErrAgentNotFound)
}

func TestAgentUseCase_ProjectIDOf(t *testing.T) {
	tests := []struct {
		name          string
		reference     string
		expectedID    string
		expectedError error
	}{
		{name: "Success: a project id", reference: "p1", expectedID: "p1"},
		{name: "Success: a project name", reference: "shop", expectedID: "p1"},
		{name: "Fail: an unknown project", reference: "ghost", expectedError: project.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1", Name: "shop"}, nil).Maybe()
			fixture.projects.On("Get", mock.Anything, "ghost").Return(project.ProjectDto{}, project.ErrProjectNotFound).Maybe()

			projectID, err := fixture.useCase.ProjectIDOf(context.Background(), tt.reference)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedID, projectID)
		})
	}
}

func TestAgentUseCase_RecoverAfterRestart(t *testing.T) {
	tests := []struct {
		name              string
		active            []Agent
		findError         error
		updateError       error
		releaseError      error
		expectedError     error
		expectedIDs       []string
		expectedPositions map[string]int
	}{
		{name: "Success: active agents become interrupted", active: []Agent{{ID: "a", Status: "running"}, {ID: "b", Status: "starting"}}, expectedIDs: []string{"a", "b"}},
		{
			name:        "Success: frozen becomes interrupted while queued stays queued in order",
			active:      []Agent{{ID: "q1", ProjectID: "p1", BoardID: workBoard.ID, Status: "queued"}, {ID: "f", ProjectID: "p1", Status: "frozen"}, {ID: "q2", ProjectID: "p1", Status: "queued"}},
			expectedIDs: []string{"f"}, expectedPositions: map[string]int{"q1": 1, "q2": 2},
		},
		{name: "Success: a launch folder that cannot be removed does not stop the recovery", active: []Agent{{ID: "a", Status: "running"}}, releaseError: errStorage, expectedIDs: []string{"a"}},
		{name: "Success: nothing to recover", active: []Agent{}},
		{name: "Fail: records cannot be read", findError: errStorage, expectedError: errStorage},
		{name: "Fail: record cannot be saved", active: []Agent{{ID: "a", Status: "running"}}, updateError: errStorage, expectedError: errStorage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockAgentRepository)
			repository.On("FindActive", mock.Anything).Return(tt.active, tt.findError)
			var updated []Agent
			repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				updated = append(updated, *args.Get(1).(*Agent))
			}).Return(tt.updateError).Maybe()
			preparer := new(MockAgentLaunchPreparer)
			var released []string
			preparer.On("Release", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				released = append(released, args.Get(1).(LaunchDto).AgentID)
			}).Return(tt.releaseError).Maybe()
			proxy := new(MockProcessProxy)
			useCase := NewAgentUseCase(repository, workBoards(), proxy, new(MockProjectReader), preparer, newChooser(), new(MockFolderProxy), newScreens(), testGrace, 1024, 0)

			err := useCase.RecoverAfterRestart(context.Background())

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			ids := make([]string, 0, len(updated))
			for _, record := range updated {
				ids = append(ids, record.ID)
				assert.Equal(t, "exited", record.Status)
				assert.Equal(t, "interrupted_by_restart", record.ExitReason)
				assert.Nil(t, record.ExitCode)
				assert.NotNil(t, record.ExitedAt)
			}
			assert.Equal(t, tt.expectedIDs, append([]string(nil), ids...))
			assert.Equal(t, tt.expectedIDs, released, "launch files of every interrupted agent are removed")
			for id, wantPos := range tt.expectedPositions {
				assert.Equal(t, wantPos, useCase.live.queue.Position("p1", id))
			}
			proxy.AssertNotCalled(t, "Start", mock.Anything)
		})
	}
}

func TestAgentUseCase_Start_ProgramThatEndsAtOnceDoesNotRaceTheResponse(t *testing.T) {
	for range 30 {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.end()

		dto := fixture.startScripted(t, process)

		assert.Equal(t, AgentStatusRunning, dto.Status)
		assert.Nil(t, dto.ExitCode)
		fixture.nextUpdate(t)
	}
}

func TestAgentUseCase_StopAll_RefusesNewAgentsWhileStopping(t *testing.T) {
	t.Run("Fail: a start that arrives while agents are being stopped is refused", func(t *testing.T) {
		fixture := newFixture(t)
		stubborn := newScriptedProcess(137)
		terminated := make(chan struct{})
		stubborn.On("Signal", ProcessSignalTerminate).Run(func(mock.Arguments) { close(terminated) }).Return(nil)
		stubborn.endsOn(ProcessSignalKill)
		fixture.useCase.stopGracePeriod = 300 * time.Millisecond
		stubbornDto := fixture.startScripted(t, stubborn)
		fixture.repository.On("FindByID", mock.Anything, stubbornDto.ID).Return(&Agent{ID: stubbornDto.ID, Status: "exited"}, nil)
		stopped := make(chan struct{})
		go func() { fixture.useCase.StopAll(context.Background()); close(stopped) }()
		<-terminated

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "echo"})

		assert.ErrorIs(t, err, ErrDaemonStopping)
		fixture.proxy.AssertNumberOfCalls(t, "Start", 1)
		<-stopped
	})

	t.Run("Success: a start already in progress returns its agent, and StopAll waits until that program ended", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.stopGracePeriod = time.Hour
		fixture.expectCreate()
		inFlight := newScriptedProcess(137)
		inFlight.On("Signal", ProcessSignalTerminate).Return(nil)
		inFlight.endsOn(ProcessSignalKill)
		reached, proceed := make(chan struct{}), make(chan struct{})
		fixture.proxy.On("Start", mock.Anything).Run(func(mock.Arguments) { close(reached); <-proceed }).Return(inFlight, nil)
		fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{Status: "exited"}, nil)
		result := make(chan AgentDto, 1)
		go func() {
			started, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep"})
			assert.NoError(t, err, "the agent started: the caller must know it, or it would undo what it set up for a live agent")
			result <- started
		}()
		<-reached
		// StopAll's own budget, not the start request's context, is what forces the program to end.
		stopContext, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		stopped := make(chan struct{})
		go func() { fixture.useCase.StopAll(stopContext); close(stopped) }()

		select {
		case <-stopped:
			t.Fatal("StopAll returned while a start was still in flight")
		case <-time.After(50 * time.Millisecond):
		}
		close(proceed)

		assert.NotEmpty(t, (<-result).ID)
		<-stopped
		select {
		case record := <-fixture.updates:
			assert.Equal(t, "daemon_stopped", record.ExitReason, "the program had ended and was recorded before StopAll returned")
		default:
			t.Fatal("StopAll returned before the in-flight program ended")
		}
		inFlight.AssertCalled(t, "Signal", ProcessSignalKill)
	})
}

func TestAgentUseCase_ProgramThatEndedOnItsOwn(t *testing.T) {
	// The program has ended but a helper still holds the terminal, so the agent is not yet recorded as exited.
	newEndedProgram := func(t *testing.T) (*useCaseFixture, *scriptedProcess, AgentDto) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.On("Signal", mock.Anything).Return(nil).Maybe()
		process.On("Write", mock.Anything).Return(1, nil).Maybe()
		process.On("Resize", mock.Anything).Return(nil).Maybe()
		dto := fixture.startScripted(t, process)
		fixture.repository.On("FindByID", mock.Anything, dto.ID).Return(&Agent{ID: dto.ID, Status: "exited"}, nil)
		process.endProgram()
		require.Eventually(t, func() bool {
			return errors.Is(fixture.useCase.SendInput(context.Background(), dto.ID, []byte("x")), ErrAgentNotRunning)
		}, 5*time.Second, 5*time.Millisecond)
		return fixture, process, dto
	}

	t.Run("Fail: input is refused as not running", func(t *testing.T) {
		fixture, process, dto := newEndedProgram(t)
		defer func() { process.end(); fixture.nextUpdate(t) }()

		assert.ErrorIs(t, fixture.useCase.SendInput(context.Background(), dto.ID, []byte("x")), ErrAgentNotRunning)
		assert.ErrorIs(t, fixture.useCase.Resize(context.Background(), dto.ID, TerminalSizeVo{Columns: 100, Rows: 30}), ErrAgentNotRunning)
	})

	t.Run("Success: a stop that arrives afterwards does not make it stopped", func(t *testing.T) {
		fixture, process, dto := newEndedProgram(t)
		time.AfterFunc(20*time.Millisecond, process.endOutput)

		_, err := fixture.useCase.Stop(context.Background(), dto.ID)

		require.NoError(t, err)
		record := fixture.nextUpdate(t)
		assert.Equal(t, "process_exited", record.ExitReason)
		process.AssertNotCalled(t, "Signal", mock.Anything)
	})

	t.Run("Success: a caller that gives up does not wait for the last output", func(t *testing.T) {
		fixture, process, dto := newEndedProgram(t)
		defer func() { process.end(); fixture.nextUpdate(t) }()
		givenUp, giveUp := context.WithCancel(context.Background())
		giveUp()

		_, err := fixture.useCase.Stop(givenUp, dto.ID)

		require.NoError(t, err)
		assert.True(t, fixture.useCase.HasProgramEnded(dto.ID), "its exit is not recorded yet")
		process.AssertNotCalled(t, "Signal", mock.Anything)
	})
}

func TestAgentUseCase_LiveAgentByProcessIDs(t *testing.T) {
	t.Run("a running agent is found by its program's identifier among others", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)
		t.Cleanup(process.end)

		agentID, found := fixture.useCase.LiveAgentByProcessIDs([]int{-7, process.ProcessID(), -8})

		assert.True(t, found)
		assert.Equal(t, started.ID, agentID)
	})
	t.Run("identifiers of no agent's program find nothing", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		fixture.startScripted(t, process)
		t.Cleanup(process.end)

		agentID, found := fixture.useCase.LiveAgentByProcessIDs([]int{-7, -8})

		assert.False(t, found)
		assert.Empty(t, agentID)
	})
	t.Run("an agent whose program ended is not found while its last output is still collected", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)
		t.Cleanup(process.endOutput)

		process.endProgram()

		require.Eventually(t, func() bool {
			_, found := fixture.useCase.LiveAgentByProcessIDs([]int{process.ProcessID()})
			return !found
		}, 5*time.Second, 5*time.Millisecond)
		select {
		case record := <-fixture.updates:
			assert.NotEqual(t, string(AgentStatusExited), record.Status, "the exit of %s is recorded only after its output", started.ID)
		default:
		}
	})
	t.Run("an exited agent is not found", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)

		process.end()
		fixture.updateOf(t, started.ID, string(AgentStatusExited))

		_, found := fixture.useCase.LiveAgentByProcessIDs([]int{process.ProcessID()})
		assert.False(t, found)
	})
	t.Run("an agent being launched is found before it is recorded", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		t.Cleanup(process.end)
		recording, release := make(chan string, 1), make(chan struct{})
		fixture.repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			recording <- args.Get(1).(*Agent).ID
			<-release
		}).Return(nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
		started := make(chan error, 1)
		go func() {
			_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep"})
			started <- err
		}()

		recordedID := <-recording
		agentID, found := fixture.useCase.LiveAgentByProcessIDs([]int{process.ProcessID()})
		close(release)

		assert.True(t, found)
		assert.Equal(t, recordedID, agentID)
		require.NoError(t, <-started)
	})
	t.Run("a launch that fails to be recorded leaves nothing to find", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.endsOn(ProcessSignalKill)
		fixture.repository.On("Create", mock.Anything, mock.Anything).Return(errors.New("store is down")).Once()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep"})

		require.Error(t, err)
		_, found := fixture.useCase.LiveAgentByProcessIDs([]int{process.ProcessID()})
		assert.False(t, found)
	})
}

func TestAgentUseCase_HasProgramEnded(t *testing.T) {
	t.Run("a running agent's program has not ended", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)
		t.Cleanup(process.end)

		assert.False(t, fixture.useCase.HasProgramEnded(started.ID))
	})
	t.Run("a program that ended while its last output is still collected has ended", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)
		t.Cleanup(process.endOutput)

		process.endProgram()

		require.Eventually(t, func() bool { return fixture.useCase.HasProgramEnded(started.ID) }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("an agent whose exit is recorded is left to its record", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		started := fixture.startScripted(t, process)

		process.end()
		fixture.updateOf(t, started.ID, string(AgentStatusExited))

		// The agent leaves the live set right after its exit is recorded.
		require.Eventually(t, func() bool { return !fixture.useCase.HasProgramEnded(started.ID) }, 5*time.Second, 5*time.Millisecond)
	})
	t.Run("an unknown agent has not ended", func(t *testing.T) {
		fixture := newFixture(t)

		assert.False(t, fixture.useCase.HasProgramEnded("ghost"))
	})
}

func TestAgentUseCase_Watch_KeepsOnlyTheMostRecentlyEndedOutputs(t *testing.T) {
	tests := []struct {
		name           string
		endedAfterA    int
		expectedReplay string
	}{
		{name: "Success: the 20th most recently ended agent still has its output", endedAfterA: 19, expectedReplay: "hello"},
		{name: "Success: the 21st most recently ended agent has lost its output", endedAfterA: 20, expectedReplay: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			endAgent := func(output string) AgentDto {
				process := newScriptedProcess(0, output)
				dto := fixture.startScripted(t, process)
				fixture.watchUntilReplayed(t, dto.ID, output).Stop()
				process.end()
				fixture.nextUpdate(t)
				fixture.awaitEndKept(t, dto.ID)
				return dto
			}
			first := endAgent("hello")
			for range tt.endedAfterA {
				endAgent("other")
			}
			fixture.repository.On("FindByID", mock.Anything, first.ID).Return(&Agent{ID: first.ID, Status: "exited"}, nil).Maybe()

			replay, watcher, err := fixture.useCase.Watch(context.Background(), first.ID)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedReplay, string(replay))
			_, open := <-watcher.Output()
			assert.False(t, open, "the watch ends")
		})
	}

	t.Run("Success: a running agent keeps its output however many agents end", func(t *testing.T) {
		fixture := newFixture(t)
		running := newScriptedProcessWithLateOutput(0, "later", "first")
		runningDto := fixture.startScripted(t, running)
		for range KeptEndedOutputCount + 1 {
			process := newScriptedProcess(0, "other")
			dto := fixture.startScripted(t, process)
			fixture.watchUntilReplayed(t, dto.ID, "other").Stop()
			process.end()
			fixture.nextUpdate(t)
			fixture.awaitEndKept(t, dto.ID)
		}

		watcher := fixture.watchUntilReplayed(t, runningDto.ID, "first")
		defer watcher.Stop()
		close(running.speak)

		select {
		case chunk := <-watcher.Output():
			assert.Equal(t, "later", string(chunk))
		case <-time.After(5 * time.Second):
			t.Fatal("output printed afterwards did not arrive")
		}
		running.end()
		fixture.nextUpdate(t)
	})
}

func TestAgentUseCase_NamesWorkingIn(t *testing.T) {
	const worktreeFolder = "/repo/.worktrees/wt-1"
	tests := []struct {
		name          string
		active        []Agent
		findError     error
		expectedNames []string
		expectedError error
	}{
		{
			name: "Success: agents in the folder or inside it, oldest first",
			active: []Agent{
				{ID: "1", Name: "coder", WorkingDirectory: worktreeFolder, Status: "running"},
				{ID: "2", Name: "root", WorkingDirectory: "/repo", Status: "running"},
				{ID: "3", Name: "deep", WorkingDirectory: worktreeFolder + "/src", Status: "frozen"},
				{ID: "4", Name: "next", WorkingDirectory: worktreeFolder, Status: "queued"},
			},
			expectedNames: []string{"coder", "deep", "next"},
		},
		{name: "Success: nobody works there", active: []Agent{{ID: "2", Name: "root", WorkingDirectory: "/repo", Status: "running"}}, expectedNames: []string{}},
		{name: "Fail: records cannot be read", findError: errStorage, expectedError: errStorage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockAgentRepository)
			repository.On("FindActive", mock.Anything).Return(tt.active, tt.findError)
			useCase := NewAgentUseCase(repository, workBoards(), new(MockProcessProxy), new(MockProjectReader), new(MockAgentLaunchPreparer), newChooser(), new(MockFolderProxy), newScreens(), testGrace, 1024, 0)

			names, err := useCase.NamesWorkingIn(context.Background(), worktreeFolder)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedNames, names)
		})
	}
}

func TestAgentUseCase_LiveAgentIDsWorkingIn(t *testing.T) {
	const worktreeFolder = "/repo/.worktrees/wt-1"
	tests := []struct {
		name          string
		active        []Agent
		findError     error
		expectedIDs   []string
		expectedError error
	}{
		{
			name: "Success: agents of any project in the folder or inside it, oldest first",
			active: []Agent{
				{ID: "1", ProjectID: "shop", WorkingDirectory: worktreeFolder, Status: "running"},
				{ID: "2", ProjectID: "shop", WorkingDirectory: "/repo", Status: "running"},
				{ID: "3", ProjectID: "blog", WorkingDirectory: worktreeFolder + "/src", Status: "frozen"},
			},
			expectedIDs: []string{"1", "3"},
		},
		{name: "Success: nobody works there", active: []Agent{{ID: "2", WorkingDirectory: "/repo", Status: "running"}}, expectedIDs: []string{}},
		{name: "Fail: records cannot be read", findError: errStorage, expectedError: errStorage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockAgentRepository)
			repository.On("FindActive", mock.Anything).Return(tt.active, tt.findError)
			useCase := NewAgentUseCase(repository, workBoards(), new(MockProcessProxy), new(MockProjectReader), new(MockAgentLaunchPreparer), newChooser(), new(MockFolderProxy), newScreens(), testGrace, 1024, 0)

			ids, err := useCase.LiveAgentIDsWorkingIn(context.Background(), worktreeFolder)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedIDs, ids)
		})
	}
}

func TestAgentUseCase_ProjectAgentsOf(t *testing.T) {
	shopAgents := []Agent{
		{ID: "r", ProjectID: "shop", Status: "running"},
		{ID: "h", ProjectID: "shop", ParentAgentID: "r", Status: "exited"},
	}
	tests := []struct {
		name          string
		mockSetup     func(repository *MockAgentRepository)
		expectedNodes []authorization.AgentNodeVo
		expectedError error
	}{
		{
			name: "Success: every agent of the agent's project, whatever its status",
			mockSetup: func(repository *MockAgentRepository) {
				repository.On("FindByID", mock.Anything, "h").Return(&shopAgents[1], nil)
				repository.On("FindAll", mock.Anything, "shop").Return(shopAgents, nil)
			},
			expectedNodes: []authorization.AgentNodeVo{
				{AgentID: "r", ProjectID: "shop"},
				{AgentID: "h", ParentAgentID: "r", ProjectID: "shop"},
			},
		},
		{
			name: "Fail: an unknown agent has no tree",
			mockSetup: func(repository *MockAgentRepository) {
				repository.On("FindByID", mock.Anything, "h").Return(nil, ErrAgentNotFound)
			},
			expectedError: ErrAgentNotFound,
		},
		{
			name: "Fail: records that cannot be read are reported",
			mockSetup: func(repository *MockAgentRepository) {
				repository.On("FindByID", mock.Anything, "h").Return(&shopAgents[1], nil)
				repository.On("FindAll", mock.Anything, "shop").Return(nil, errStorage)
			},
			expectedError: errStorage,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository := new(MockAgentRepository)
			tt.mockSetup(repository)
			useCase := NewAgentUseCase(repository, workBoards(), new(MockProcessProxy), new(MockProjectReader), new(MockAgentLaunchPreparer), newChooser(), new(MockFolderProxy), newScreens(), testGrace, 1024, 0)

			nodes, err := useCase.ProjectAgentsOf(context.Background(), "h")

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedNodes, nodes)
			repository.AssertExpectations(t)
		})
	}
}

func TestAgentUseCase_Stop_WhileStarting(t *testing.T) {
	t.Run("Success: an agent whose program runs but whose record is still being written is stopped once it is live", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.stopGracePeriod = time.Hour
		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
		recording, proceed := make(chan string, 1), make(chan struct{})
		fixture.repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			recording <- args.Get(1).(*Agent).ID
			<-proceed
		}).Return(nil).Once()
		looked := make(chan struct{}, 1)
		var recorded atomic.Bool
		fixture.repository.On("FindByID", mock.Anything, mock.MatchedBy(func(string) bool { return !recorded.Load() })).Run(func(mock.Arguments) {
			select {
			case looked <- struct{}{}:
			default:
			}
		}).Return(nil, ErrAgentNotFound)
		started := make(chan error, 1)
		go func() {
			_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep"})
			started <- err
		}()
		id := <-recording
		stopped := make(chan error, 1)
		go func() {
			_, err := fixture.useCase.Stop(context.Background(), id)
			stopped <- err
		}()
		<-looked

		select {
		case err := <-stopped:
			t.Fatalf("Stop returned (%v) before the starting agent was live", err)
		case <-time.After(50 * time.Millisecond):
		}
		fixture.repository.On("FindByID", mock.Anything, mock.MatchedBy(func(string) bool { return recorded.Load() })).
			Return(&Agent{ID: id, ProjectID: "p1", Status: "running"}, nil)
		recorded.Store(true)
		close(proceed)

		require.NoError(t, <-started)
		require.NoError(t, <-stopped)
		process.AssertCalled(t, "Signal", ProcessSignalTerminate)
		assert.Equal(t, "stopped", fixture.nextUpdate(t).ExitReason)
	})
}

func TestAgentUseCase_RecordsAreWrittenOutsideTheLock(t *testing.T) {
	repository, proxy, projects, preparer := new(MockAgentRepository), new(MockProcessProxy), new(MockProjectReader), new(MockAgentLaunchPreparer)
	projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: true}, nil)
	preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
	preparer.On("Release", mock.Anything, mock.Anything).Return(nil)
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	writing, proceed := make(chan struct{}), make(chan struct{})
	repository.On("Update", mock.Anything, mock.MatchedBy(func(record *Agent) bool { return record.Status == "frozen" })).Run(func(mock.Arguments) {
		close(writing)
		<-proceed
	}).Return(nil).Once()
	repository.On("Update", mock.Anything, mock.Anything).Return(nil).Maybe()
	running := newScriptedProcess(0)
	running.On("Signal", ProcessSignalPause).Return(nil)
	proxy.On("Start", mock.Anything).Return(running, nil)
	useCase := NewAgentUseCase(repository, workBoards(), proxy, projects, preparer, newChooser(), new(MockFolderProxy), newScreens(), testGrace, 1024, 0)
	_, err := useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Command: "sleep"})
	require.NoError(t, err)
	frozen := make(chan error, 1)
	go func() {
		_, err := useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		frozen <- err
	}()
	<-writing

	answered := make(chan bool, 1)
	go func() { answered <- useCase.IsProjectFrozen("p1") }()

	select {
	case isFrozen := <-answered:
		assert.True(t, isFrozen, "the freeze is in effect while its record is still being written")
	case <-time.After(2 * time.Second):
		t.Fatal("a slow record write holds the use case's lock")
	}
	close(proceed)
	require.NoError(t, <-frozen)
	running.end()
}

// launchOf is a checked launch of Claude Code whose program is called name, so a test can tell the programs apart.
func launchOf(name string) *agentprogram.ProgramLaunchVo {
	return &agentprogram.ProgramLaunchVo{Kind: agentprogram.AgentProgramClaudeCode, Executable: name, PermissionLevel: agentprogram.PermissionLevelAuto}
}

func TestAgentUseCase_Start_LogsTheAgentProgramAndLevel(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	fixture := newFixture(t)
	fixture.expectCreate()
	process := newScriptedProcess(0)
	fixture.proxy.On("Start", mock.Anything).Return(process, nil)

	started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
		ProjectID: "p1", Board: "work", Launch: &agentprogram.ProgramLaunchVo{Kind: agentprogram.AgentProgramJunie, Executable: "/opt/junie", PermissionLevel: agentprogram.PermissionLevelApproveEdits},
	})

	require.NoError(t, err)
	assert.Contains(t, logged.String(), "msg=\"agent started\" agent="+started.ID+" program=junie permission_level=approve_edits")
	process.end()
	fixture.nextUpdate(t)
}
