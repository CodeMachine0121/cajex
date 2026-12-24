package agent

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// antigravityLaunch is a program that has no hook for every way it comes to wait.
var antigravityLaunch = agentprogram.ProgramLaunchVo{
	Kind: agentprogram.AgentProgramAntigravity, Executable: "/bin/agy", PermissionLevel: agentprogram.PermissionLevelAuto, ReceivesTurnReminders: true,
}

// restRig is one running agent whose screen changes whenever it prints, and what the activity listener is told of it.
type restRig struct {
	*useCaseFixture
	process *scriptedProcess
	agent   AgentDto
	spoken  bool

	mutex  sync.Mutex
	rested []time.Time
}

// rests is since when the agent was told to be at rest, each time.
func (r *restRig) rests() []time.Time {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return slices.Clone(r.rested)
}

// speak changes the screen once more.
func (r *restRig) speak() {
	if !r.spoken {
		r.spoken = true
		close(r.process.speak)
	}
}

// end lets the program say its last and finish.
func (r *restRig) end() {
	r.speak()
	r.process.end()
}

func newRestRig(t *testing.T, launch agentprogram.ProgramLaunchVo) *restRig {
	t.Helper()
	screen := newScreen()
	screen.On("Encode", mock.Anything).Maybe()
	screen.On("TakesPastes").Return(false).Maybe()
	screen.On("Shown").Return("working").Once()
	screen.On("Shown").Return("done").Maybe()
	screen.On("Lines").Return([]string{}).Maybe()
	rig := &restRig{useCaseFixture: newFixtureWithScreens(t, 0, screensOf(screen))}
	rig.listen()
	rig.process = newScriptedProcessWithLateOutput(0, "done", "working")
	rig.process.On("Write", mock.Anything).Return(1, nil).Maybe()
	rig.process.On("Signal", mock.Anything).Return(nil).Maybe()
	rig.expectCreate()
	rig.proxy.On("Start", mock.Anything).Return(rig.process, nil).Once()
	started, err := rig.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Launch: &launch})
	require.NoError(t, err)
	rig.agent = started
	time.Sleep(time.Minute)
	return rig
}

// listen remembers when the agent came to rest.
func (r *restRig) listen() {
	listener := new(MockAgentActivityListener)
	listener.On("AgentCameToRest", mock.Anything, mock.Anything, mock.Anything).Run(func(arguments mock.Arguments) {
		r.mutex.Lock()
		defer r.mutex.Unlock()
		r.rested = append(r.rested, arguments.Get(2).(time.Time))
	}).Return().Maybe()
	listener.On("AgentThawed", mock.Anything, mock.Anything).Return().Maybe()
	listener.On("AgentGone", mock.Anything).Return().Maybe()
	r.useCase.AddActivityListener(listener)
}

func TestAgentUseCase_AnInterruptedProgramComesToRest(t *testing.T) {
	input := func(keys string) func(rig *restRig) error {
		return func(rig *restRig) error {
			return rig.useCase.SendInput(context.Background(), rig.agent.ID, []byte(keys))
		}
	}
	claude := claudeLaunch
	for _, tt := range []struct {
		name     string
		launch   agentprogram.ProgramLaunchVo
		act      func(rig *restRig) error
		expected bool
	}{
		{name: "Esc", launch: antigravityLaunch, act: input("\x1b"), expected: true},
		{name: "Ctrl-C", launch: antigravityLaunch, act: input("\x03"), expected: true},
		{name: "Esc in the extended keyboard protocol", launch: antigravityLaunch, act: input("\x1b[27u"), expected: true},
		{name: "Ctrl-C in the extended keyboard protocol", launch: antigravityLaunch, act: input("\x1b[99;5u"), expected: true},
		{name: "Esc typed by the Parent Agent", launch: antigravityLaunch, act: func(rig *restRig) error {
			return rig.useCase.Type(context.Background(), TypeDto{AgentID: rig.agent.ID, Text: "\x1b"})
		}, expected: true},
		{name: "an arrow key interrupts nothing", launch: antigravityLaunch, act: input("\x1b[A")},
		{name: "nor do letters", launch: antigravityLaunch, act: input("hello")},
		{name: "a program that tells by itself is not watched", launch: claude, act: input("\x1b")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rig := newRestRig(t, tt.launch)
				defer rig.end()
				interrupted := time.Now()

				require.NoError(t, tt.act(rig))
				time.Sleep(1900 * time.Millisecond)
				assert.Empty(t, rig.rests(), "too early to tell")
				time.Sleep(time.Minute)

				if tt.expected {
					require.Len(t, rig.rests(), 1)
					assert.WithinRange(t, rig.rests()[0], interrupted, interrupted.Add(time.Second))
				} else {
					assert.Empty(t, rig.rests())
				}
			})
		})
	}
}

func TestAgentUseCase_TheWatchForRest(t *testing.T) {
	interrupt := func(t *testing.T, rig *restRig) {
		t.Helper()
		require.NoError(t, rig.useCase.SendInput(context.Background(), rig.agent.ID, []byte("\x1b")))
	}
	t.Run("a screen that still changes puts it off", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRestRig(t, antigravityLaunch)
			defer rig.end()
			interrupt(t, rig)
			time.Sleep(1500 * time.Millisecond)
			rig.speak()
			time.Sleep(1500 * time.Millisecond)
			assert.Empty(t, rig.rests())

			time.Sleep(3 * time.Second)

			assert.Len(t, rig.rests(), 1)
		})
	})
	t.Run("a second interrupt takes the place of the first", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRestRig(t, antigravityLaunch)
			defer rig.end()
			interrupt(t, rig)
			time.Sleep(time.Second)
			interrupt(t, rig)

			time.Sleep(time.Minute)

			assert.Len(t, rig.rests(), 1)
		})
	})
	t.Run("an agent that ends meanwhile is not told of", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRestRig(t, antigravityLaunch)
			interrupt(t, rig)
			time.Sleep(time.Second)
			rig.end()

			time.Sleep(time.Minute)

			assert.Empty(t, rig.rests())
		})
	})
	t.Run("a frozen agent rests only after the thaw", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRestRig(t, antigravityLaunch)
			defer rig.end()
			interrupt(t, rig)
			_, err := rig.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
			require.NoError(t, err)
			time.Sleep(time.Hour)
			assert.Empty(t, rig.rests())

			_, err = rig.useCase.Thaw(context.Background(), FreezeDto{ProjectReference: "p1"})
			require.NoError(t, err)
			time.Sleep(time.Minute)

			assert.Len(t, rig.rests(), 1)
		})
	})
	t.Run("a resumed program rests once it shows its conversation", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := &restRig{useCaseFixture: newFixture(t)}
			rig.listen()
			record := resumableRecord("a1", "coder", "daemon_stopped", 1, time.Now())
			record.Program, record.Command = "antigravity", "/bin/agy"
			rig.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: true}, nil)
			rig.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{record}, nil)
			process := newScriptedProcess(0)
			defer process.end()
			rig.proxy.On("Start", mock.Anything).Return(process, nil).Once()

			_, err := rig.useCase.ResumeProject(context.Background(), "shop")
			require.NoError(t, err)
			time.Sleep(time.Minute)

			assert.Len(t, rig.rests(), 1)
			running, err := rig.useCase.RunningProgram("a1")
			require.NoError(t, err)
			assert.True(t, running.Resumed)
			assert.Equal(t, "sess-a1", running.ProgramSessionID)
		})
	})
}

func TestAgentUseCase_ActivityListeners(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newFixture(t)
		listener := new(MockAgentActivityListener)
		listener.On("AgentThawed", mock.Anything, mock.Anything).Return()
		listener.On("AgentGone", mock.Anything).Return()
		fixture.useCase.AddActivityListener(listener)
		process := newScriptedProcess(0)
		process.On("Signal", ProcessSignalPause).Return(nil)
		process.On("Signal", ProcessSignalResume).Return(nil)
		process.endsOn(ProcessSignalTerminate)
		coder := fixture.startAgent(t, "coder", process, false)

		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		listener.AssertNotCalled(t, "AgentThawed", mock.Anything, mock.Anything)
		_, err = fixture.useCase.Thaw(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)

		listener.AssertCalled(t, "AgentThawed", mock.Anything, mock.MatchedBy(func(thawed AgentDto) bool {
			return thawed.ID == coder.ID && thawed.Status == AgentStatusRunning
		}))
		fixture.repository.On("FindByID", mock.Anything, coder.ID).Return(&Agent{ID: coder.ID, Status: "exited"}, nil).Maybe()
		_, err = fixture.useCase.Stop(context.Background(), coder.ID)
		require.NoError(t, err)
		listener.AssertCalled(t, "AgentGone", coder.ID)
	})
}

func TestAgentUseCase_RunningProgram(t *testing.T) {
	fixture := newFixture(t)
	fixture.expectCreate()
	process := newScriptedProcess(0)
	fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()
	launch := antigravityLaunch
	coder, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Launch: &launch, WorkingDirectory: "/work/shop", Environment: map[string]string{"HOME": "/agent"}})
	require.NoError(t, err)

	running, err := fixture.useCase.RunningProgram(coder.ID)

	require.NoError(t, err)
	assert.Equal(t, RunningProgramDto{ProcessID: process.ProcessID(), Executable: "/bin/agy", WorkingDirectory: "/work/shop", Environment: map[string]string{"HOME": "/agent"}}, running)
	_, err = fixture.useCase.RunningProgram("nobody")
	assert.ErrorIs(t, err, ErrAgentNotRunning)
	process.end()
	fixture.nextUpdate(t)
	fixture.awaitEndKept(t, coder.ID)
	_, err = fixture.useCase.RunningProgram(coder.ID)
	assert.ErrorIs(t, err, ErrAgentNotRunning)
}

func TestAgentUseCase_WakeOutlook(t *testing.T) {
	fixture := newFixture(t)
	assert.Equal(t, agentprogram.WakeOutlookNotWoken, fixture.useCase.WakeOutlook(AgentDto{ID: "a1"}), "nobody tells")

	reader := new(MockWakeOutlookReader)
	reader.On("Outlook", AgentDto{ID: "a1"}).Return(agentprogram.WakeOutlookCannotBeWoken)
	fixture.useCase.UseWakeOutlookReader(reader)

	assert.Equal(t, agentprogram.WakeOutlookCannotBeWoken, fixture.useCase.WakeOutlook(AgentDto{ID: "a1"}))
}

func TestAgentDomain_ProcessSpecWith_Host(t *testing.T) {
	domain := (&Agent{ID: "a1", Program: "codex", Command: "/opt/codex"}).ToDomain()

	spec := domain.ProcessSpecWith(LaunchAdditionsDto{Host: []string{"/opt/cajex", "codex-host", "--socket", "/s"}, Arguments: []string{"-a", "never"}})

	assert.Equal(t, "/opt/cajex", spec.Command)
	assert.Equal(t, []string{"codex-host", "--socket", "/s", "/opt/codex", "-a", "never"}, spec.Arguments)
}

func TestAgentUseCase_SendInput_AProgramThatTakesNoInput(t *testing.T) {
	fixture := newFixture(t)
	process := newScriptedProcess(0)
	process.On("Write", mock.Anything).Return(0, errStorage)
	coder := fixture.startScripted(t, process)

	assert.ErrorIs(t, fixture.useCase.SendInput(context.Background(), coder.ID, []byte("\x1b")), errStorage)

	process.end()
	fixture.nextUpdate(t)
}
