package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// startAgent starts an agent named name whose program is the process; queueWhenFull is what the orchestrator sets.
func (f *useCaseFixture) startAgent(t *testing.T, name string, process IRunningProcess, queueWhenFull bool) AgentDto {
	t.Helper()
	f.expectCreate()
	f.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == name })).Return(process, nil).Once()
	dto, err := f.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: name, QueueWhenFull: queueWhenFull})
	require.NoError(t, err)
	return dto
}

// finish ends the running program at the end of a test; whoever still waits behind it starts on a program that is
// already over.
func (f *useCaseFixture) finish(process *scriptedProcess) {
	over := newScriptedProcess(0)
	over.end()
	f.proxy.On("Start", mock.Anything).Return(over, nil).Maybe()
	process.end()
}

// startQueued fills the project (cap 1) with a running agent and returns it with a queued one.
func startQueued(t *testing.T, fixture *useCaseFixture) (running, queued AgentDto, runningProcess *scriptedProcess) {
	t.Helper()
	runningProcess = newScriptedProcess(0)
	running = fixture.startAgent(t, "r1", runningProcess, true)
	queued, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "h2", QueueWhenFull: true})
	require.NoError(t, err)
	return running, queued, runningProcess
}

func TestAgentUseCase_Start_SpawnQueue(t *testing.T) {
	tests := []struct {
		name  string
		check func(t *testing.T)
	}{
		{
			name: "A spawn at the cap waits in line, its program not started",
			check: func(t *testing.T) {
				fixture := newFixtureWithCap(t, 1)
				_, queued, process := startQueued(t, fixture)
				defer fixture.finish(process)

				assert.Equal(t, AgentStatusQueued, queued.Status)
				assert.Equal(t, 1, queued.QueuePosition)
				fixture.proxy.AssertNumberOfCalls(t, "Start", 1)
				fixture.repository.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(record *Agent) bool {
					return record.ID == queued.ID && record.Status == "queued"
				}))
			},
		},
		{
			name: "The Developer's own agent is never queued",
			check: func(t *testing.T) {
				fixture := newFixtureWithCap(t, 1)
				first := newScriptedProcess(0)
				second := newScriptedProcess(0)
				defer first.end()
				defer second.end()
				fixture.startAgent(t, "r1", first, true)

				own := fixture.startAgent(t, "own", second, false)

				assert.Equal(t, AgentStatusRunning, own.Status)
			},
		},
		{
			name: "A cap of 0 never queues",
			check: func(t *testing.T) {
				fixture := newFixtureWithCap(t, 0)
				processes := []*scriptedProcess{newScriptedProcess(0), newScriptedProcess(0), newScriptedProcess(0)}
				for index, name := range []string{"a", "b", "c"} {
					defer processes[index].end()
					assert.Equal(t, AgentStatusRunning, fixture.startAgent(t, name, processes[index], true).Status)
				}
			},
		},
		{
			name: "A queued record that cannot be stored leaves no place in line",
			check: func(t *testing.T) {
				fixture := newFixtureWithCap(t, 1)
				process := newScriptedProcess(0)
				defer fixture.finish(process)
				fixture.startAgent(t, "r1", process, true)
				fixture.repository.ExpectedCalls = nil
				fixture.repository.On("Create", mock.Anything, mock.Anything).Return(errStorage)
				fixture.repository.On("Update", mock.Anything, mock.Anything).Return(nil).Maybe()

				_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "h2", QueueWhenFull: true})

				assert.ErrorIs(t, err, errStorage)
			},
		},
		{
			name: "A start that fails gives its place back",
			check: func(t *testing.T) {
				fixture := newFixtureWithCap(t, 1)
				fixture.expectCreate()
				fixture.preparer.ExpectedCalls = nil
				fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
				fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, errStorage).Once()
				_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "r1", QueueWhenFull: true})
				require.ErrorIs(t, err, errStorage)
				fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
				process := newScriptedProcess(0)
				defer process.end()
				fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

				second, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "r1", QueueWhenFull: true})

				require.NoError(t, err)
				assert.Equal(t, AgentStatusRunning, second.Status)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, tt.check)
	}
}

func TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, first, runningProcess := startQueued(t, fixture)
	second, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "h3", QueueWhenFull: true})
	require.NoError(t, err)
	assert.Equal(t, 2, second.QueuePosition)
	firstProcess := newScriptedProcess(0)
	defer fixture.finish(firstProcess)
	fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(firstProcess, nil).Once()
	fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

	runningProcess.end()

	exited := fixture.nextUpdate(t)
	assert.Equal(t, "exited", exited.Status)
	started := fixture.nextUpdate(t)
	assert.Equal(t, first.ID, started.ID)
	assert.Equal(t, "running", started.Status)
	fixture.repository.On("FindByID", mock.Anything, second.ID).Return(&Agent{ID: second.ID, ProjectID: "p1", Status: "queued"}, nil)
	waiting, err := fixture.useCase.Get(context.Background(), second.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, waiting.QueuePosition, "the next agent moves up")
	fixture.preparer.AssertCalled(t, "Release", mock.Anything, exited.ID)
}

func TestAgentUseCase_QueuedProgramThatCannotStartIsSkipped(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, failing, runningProcess := startQueued(t, fixture)
	next, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "h3", QueueWhenFull: true})
	require.NoError(t, err)
	nextProcess := newScriptedProcess(0)
	defer nextProcess.end()
	fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(nil, ErrCannotStart).Once()
	fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h3" })).Return(nextProcess, nil).Once()

	runningProcess.end()

	fixture.nextUpdate(t)
	failed := fixture.nextUpdate(t)
	assert.Equal(t, failing.ID, failed.ID)
	assert.Equal(t, "exited", failed.Status)
	assert.Equal(t, "start_failed", failed.ExitReason)
	assert.Nil(t, failed.ExitCode)
	started := fixture.nextUpdate(t)
	assert.Equal(t, next.ID, started.ID)
	assert.Equal(t, "running", started.Status)
}

func TestAgentUseCase_Stop_QueuedAgent(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, queued, process := startQueued(t, fixture)
	defer fixture.finish(process)
	other, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "h3", QueueWhenFull: true})
	require.NoError(t, err)
	fixture.repository.On("FindByID", mock.Anything, queued.ID).Return(&Agent{ID: queued.ID, ProjectID: "p1", Status: "queued"}, nil)
	fixture.repository.On("FindByID", mock.Anything, other.ID).Return(&Agent{ID: other.ID, ProjectID: "p1", Status: "queued"}, nil)

	stopped, err := fixture.useCase.Stop(context.Background(), queued.ID)

	require.NoError(t, err)
	assert.Equal(t, AgentStatusExited, stopped.Status)
	assert.Equal(t, ExitReasonStopped, stopped.ExitReason)
	assert.Nil(t, stopped.ExitCode, "it never ran")
	record := fixture.nextUpdate(t)
	assert.Equal(t, "stopped", record.ExitReason)
	waiting, err := fixture.useCase.Get(context.Background(), other.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, waiting.QueuePosition)
}

func TestAgentUseCase_Stop_NotWaitingAnymore(t *testing.T) {
	tests := []struct {
		name          string
		record        *Agent
		findError     error
		updateError   error
		expectedError error
		expected      AgentStatus
	}{
		{name: "Fail: unknown agent", findError: ErrAgentNotFound, expectedError: ErrAgentNotFound},
		{name: "An exited agent is reported as it is", record: &Agent{ID: "x", ProjectID: "p1", Status: "exited"}, expected: AgentStatusExited},
		{name: "A queued record that is no longer in line is reported as it is", record: &Agent{ID: "x", ProjectID: "p1", Status: "queued"}, expected: AgentStatusQueued},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixtureWithCap(t, 1)
			fixture.repository.On("FindByID", mock.Anything, "x").Return(tt.record, tt.findError)

			stopped, err := fixture.useCase.Stop(context.Background(), "x")

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, stopped.Status)
		})
	}
}

func TestAgentUseCase_Stop_QueuedAgentThatCannotBeRecorded(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, queued, process := startQueued(t, fixture)
	defer fixture.finish(process)
	fixture.repository.ExpectedCalls = nil
	fixture.repository.On("FindByID", mock.Anything, queued.ID).Return(&Agent{ID: queued.ID, ProjectID: "p1", Status: "queued"}, nil)
	fixture.repository.On("Update", mock.Anything, mock.Anything).Return(errStorage)

	_, err := fixture.useCase.Stop(context.Background(), queued.ID)

	assert.ErrorIs(t, err, errStorage)
}

func TestAgentUseCase_StopAll_EndsQueuedAgentsWithoutStartingThem(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, queued, process := startQueued(t, fixture)
	process.endsOn(ProcessSignalTerminate)
	process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
	fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{Status: "exited"}, nil)

	fixture.useCase.StopAll(context.Background())

	records := map[string]Agent{}
	for range 2 {
		record := fixture.nextUpdate(t)
		records[record.ID] = record
	}
	assert.Equal(t, "stopped", records[queued.ID].ExitReason)
	assert.Equal(t, "exited", records[queued.ID].Status)
	fixture.proxy.AssertNumberOfCalls(t, "Start", 1)
}

func TestAgentUseCase_List_ShowsQueuePositions(t *testing.T) {
	fixture := newFixtureWithCap(t, 1)
	_, queued, process := startQueued(t, fixture)
	defer fixture.finish(process)
	fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{
		{ID: "r", ProjectID: "p1", Status: "running"}, {ID: queued.ID, ProjectID: "p1", Status: "queued"},
	}, nil)

	listed, err := fixture.useCase.List(context.Background(), "p1")

	require.NoError(t, err)
	assert.Equal(t, []int{0, 1}, []int{listed[0].QueuePosition, listed[1].QueuePosition})
}

func TestAgentUseCase_Freeze(t *testing.T) {
	process := func() *scriptedProcess {
		process := newScriptedProcess(0)
		process.On("Signal", ProcessSignalPause).Return(nil).Maybe()
		process.On("Signal", ProcessSignalResume).Return(nil).Maybe()
		return process
	}
	t.Run("Freezing a project pauses its agents and thawing resumes them", func(t *testing.T) {
		fixture := newFixture(t)
		first := process()
		defer first.end()
		agentDto := fixture.startAgent(t, "r1", first, false)

		frozen, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})

		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{"p1"}, AgentCount: 1}, frozen)
		first.AssertCalled(t, "Signal", ProcessSignalPause)
		assert.Equal(t, "frozen", fixture.nextUpdate(t).Status)
		assert.Equal(t, []string{"p1"}, fixture.useCase.FrozenProjectIDs())
		_, err = fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "r2"})
		assert.ErrorIs(t, err, ErrProjectFrozen)

		again, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		assert.Equal(t, 0, again.AgentCount, "an agent that is already frozen is not counted")

		thawed, err := fixture.useCase.Thaw(context.Background(), FreezeDto{ProjectReference: "p1"})

		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{"p1"}, AgentCount: 1}, thawed)
		first.AssertCalled(t, "Signal", ProcessSignalResume)
		record := fixture.nextUpdate(t)
		assert.Equal(t, agentDto.ID, record.ID)
		assert.Equal(t, "running", record.Status)
		assert.Empty(t, fixture.useCase.FrozenProjectIDs())
	})
	t.Run("Freezing and thawing all projects", func(t *testing.T) {
		fixture := newFixture(t)
		first := process()
		defer first.end()
		fixture.startAgent(t, "r1", first, false)

		frozen, err := fixture.useCase.Freeze(context.Background(), FreezeDto{All: true})
		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{"p1"}, AgentCount: 1}, frozen)

		thawed, err := fixture.useCase.Thaw(context.Background(), FreezeDto{All: true})
		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{"p1"}, AgentCount: 1}, thawed)

		nothing, err := fixture.useCase.Thaw(context.Background(), FreezeDto{All: true})
		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{}, AgentCount: 0}, nothing)
	})
	t.Run("Freezing a project without agents only marks it", func(t *testing.T) {
		fixture := newFixture(t)

		frozen, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})

		require.NoError(t, err)
		assert.Equal(t, FreezeResultDto{ProjectIDs: []string{"p1"}}, frozen)
		assert.Equal(t, []string{"p1"}, fixture.useCase.FrozenProjectIDs())
	})
	t.Run("Fail: the target is neither or both", func(t *testing.T) {
		fixture := newFixture(t)
		for _, dto := range []FreezeDto{{}, {ProjectReference: "p1", All: true}} {
			_, err := fixture.useCase.Freeze(context.Background(), dto)
			assert.ErrorIs(t, err, ErrFreezeTargetRequired)
			_, err = fixture.useCase.Thaw(context.Background(), dto)
			assert.ErrorIs(t, err, ErrFreezeTargetRequired)
		}
	})
	t.Run("Fail: an unknown project", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.projects.On("Get", mock.Anything, "ghost").Return(nil, ErrAgentNotFound)

		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "ghost"})

		assert.ErrorIs(t, err, ErrAgentNotFound)
	})
	t.Run("A frozen project holds its line until it is thawed", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		_, queued, runningProcess := startQueued(t, fixture)
		runningProcess.On("Signal", ProcessSignalPause).Return(nil).Maybe()
		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		fixture.nextUpdate(t)

		runningProcess.end()

		assert.Equal(t, "exited", fixture.nextUpdate(t).Status)
		fixture.proxy.AssertNumberOfCalls(t, "Start", 1)
		startedProcess := newScriptedProcess(0)
		defer startedProcess.end()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(startedProcess, nil).Once()

		_, err = fixture.useCase.Thaw(context.Background(), FreezeDto{ProjectReference: "p1"})

		require.NoError(t, err)
		started := fixture.nextUpdate(t)
		assert.Equal(t, queued.ID, started.ID)
		assert.Equal(t, "running", started.Status)
	})
	t.Run("An agent that finishes starting in a frozen project is frozen at once", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
			require.NoError(t, err)
		}).Return(LaunchAdditionsDto{}, nil)
		starting := process()
		defer starting.end()

		started := fixture.startAgent(t, "r1", starting, false)

		assert.Equal(t, AgentStatusFrozen, started.Status)
		starting.AssertCalled(t, "Signal", ProcessSignalPause)
		assert.Equal(t, "frozen", fixture.nextUpdate(t).Status)
	})
	t.Run("A frozen agent can be stopped: the paused group is resumed so it can act on the request", func(t *testing.T) {
		fixture := newFixture(t)
		frozen := process()
		frozen.endsOn(ProcessSignalTerminate)
		frozen.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		agentDto := fixture.startAgent(t, "r1", frozen, false)
		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		fixture.nextUpdate(t)
		fixture.repository.On("FindByID", mock.Anything, agentDto.ID).Return(&Agent{ID: agentDto.ID, ProjectID: "p1", Status: "exited", ExitReason: "stopped"}, nil)

		stopped, err := fixture.useCase.Stop(context.Background(), agentDto.ID)

		require.NoError(t, err)
		assert.Equal(t, AgentStatusExited, stopped.Status)
		frozen.AssertCalled(t, "Signal", ProcessSignalResume)
	})
}

func TestAgentUseCase_StorageFailuresWhileTidyingAreNotFatal(t *testing.T) {
	t.Run("A freeze whose record cannot be stored still pauses the agent", func(t *testing.T) {
		fixture := newFixture(t)
		process := newScriptedProcess(0)
		process.On("Signal", ProcessSignalPause).Return(nil).Maybe()
		process.On("Signal", ProcessSignalResume).Return(nil).Maybe()
		defer process.end()
		fixture.startAgent(t, "r1", process, false)
		fixture.repository.ExpectedCalls = nil
		fixture.repository.On("Update", mock.Anything, mock.Anything).Return(errStorage)

		frozen, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})

		require.NoError(t, err)
		assert.Equal(t, 1, frozen.AgentCount)
		process.AssertCalled(t, "Signal", ProcessSignalPause)
	})
	t.Run("An agent that starts frozen but cannot be recorded as frozen is still frozen", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
			require.NoError(t, err)
		}).Return(LaunchAdditionsDto{}, nil)
		fixture.repository.ExpectedCalls = nil
		fixture.repository.On("Update", mock.Anything, mock.Anything).Return(errStorage)
		process := newScriptedProcess(0)
		process.On("Signal", ProcessSignalPause).Return(nil)
		defer process.end()

		started := fixture.startAgent(t, "r1", process, false)

		assert.Equal(t, AgentStatusFrozen, started.Status)
	})
	t.Run("Launch files that cannot be removed do not stop the next agent from starting", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(errStorage)
		_, _, process := startQueued(t, fixture)
		next := newScriptedProcess(0)
		defer next.end()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(next, nil).Once()

		process.end()

		fixture.nextUpdate(t)
		assert.Equal(t, "running", fixture.nextUpdate(t).Status)
	})
	t.Run("A queued agent whose failed start cannot be recorded does not block the line", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		_, _, process := startQueued(t, fixture)
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == "h2" })).Return(nil, ErrCannotStart).Once()
		fixture.repository.ExpectedCalls = nil
		updated := make(chan string, 4)
		fixture.repository.On("Update", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			updated <- args.Get(1).(*Agent).ExitReason
		}).Return(errStorage)

		process.end()

		assert.Equal(t, "process_exited", <-updated)
		assert.Equal(t, "start_failed", <-updated)
	})
	t.Run("Stopping the daemon with a queued agent whose record cannot be stored still stops everything", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		_, _, process := startQueued(t, fixture)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.repository.ExpectedCalls = nil
		fixture.repository.On("Update", mock.Anything, mock.Anything).Return(errStorage)
		fixture.repository.On("FindByID", mock.Anything, mock.Anything).Return(&Agent{Status: "exited"}, nil)

		fixture.useCase.StopAll(context.Background())

		process.AssertCalled(t, "Signal", ProcessSignalTerminate)
	})
}
