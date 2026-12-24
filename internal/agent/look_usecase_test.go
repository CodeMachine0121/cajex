package agent

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// startSubAgent starts an agent named name below the parent whose program is the process.
func (f *useCaseFixture) startSubAgent(t *testing.T, name, parentID string, process IRunningProcess) AgentDto {
	t.Helper()
	f.expectCreate()
	f.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.Command == name })).Return(process, nil).Once()
	dto, err := f.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Board: "work", Launch: launchOf(name), ParentAgentID: parentID, Task: "Build the discount."})
	require.NoError(t, err)
	return dto
}

func TestAgentUseCase_Look(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		screen := newScreen()
		screen.On("Shown").Return("ready")
		screen.On("Lines").Return([]string{"ready", ""})
		fixture := newFixtureWithScreens(t, 0, screensOf(screen))
		process := newScriptedProcess(0, "ready")
		started := fixture.startSubAgent(t, "coder", "lead", process)
		record := Agent{ID: started.ID, ProjectID: "p1", Status: "running", Task: "Build the discount.", BoardID: workBoard.ID}
		fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&record, nil)
		time.Sleep(4 * time.Second)

		look, err := fixture.useCase.Look(context.Background(), started.ID)

		require.NoError(t, err)
		assert.Equal(t, "Build the discount.", look.Agent.Task)
		assert.Equal(t, AgentStatusRunning, look.Agent.Status)
		require.NotNil(t, look.QuietFor)
		assert.Equal(t, 3*time.Second, *look.QuietFor)
		assert.True(t, look.OutputKept)
		assert.Equal(t, []string{"ready"}, look.Output)
		screen.AssertCalled(t, "Write", []byte("ready"))

		process.end()
		synctest.Wait()
		record.Status = "exited"
		look, err = fixture.useCase.Look(context.Background(), started.ID)
		require.NoError(t, err)
		screen.AssertCalled(t, "Close")
		assert.Nil(t, look.QuietFor, "an ended agent is not quiet")
		assert.True(t, look.OutputKept)
		assert.Equal(t, []string{"ready"}, look.Output)
	})
}

func TestAgentUseCase_Look_NotLive(t *testing.T) {
	tests := []struct {
		name          string
		record        *Agent
		findError     error
		expectedKept  bool
		expectedError error
	}{
		{name: "Success: an agent that ended long ago has no output any more", record: &Agent{ID: "h", ProjectID: "p1", Status: "exited"}},
		{name: "Success: a waiting agent has printed nothing yet", record: &Agent{ID: "h", ProjectID: "p1", Status: "queued"}, expectedKept: true},
		{name: "Fail: an unknown agent", findError: ErrAgentNotFound, expectedError: ErrAgentNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			fixture.repository.On("FindByID", mock.Anything, "h").Return(tt.record, tt.findError)

			look, err := fixture.useCase.Look(context.Background(), "h")

			require.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expectedKept, look.OutputKept)
			assert.Empty(t, look.Output)
			assert.Nil(t, look.QuietFor)
		})
	}
}

func TestAgentUseCase_QuietSubAgents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newFixture(t)
		began := time.Now()
		programs := []*scriptedProcess{}
		start := func(name, parentID string) AgentDto {
			process := newScriptedProcess(0)
			process.On("Signal", mock.Anything).Return(nil).Maybe()
			process.On("Write", mock.Anything).Return(1, nil).Maybe()
			programs = append(programs, process)
			return fixture.startSubAgent(t, name, parentID, process)
		}
		lead := start("lead", "")
		coder, tester := start("coder", lead.ID), start("tester", lead.ID)
		time.Sleep(2*time.Minute - time.Second)

		assert.Empty(t, fixture.useCase.QuietSubAgents(2*time.Minute), "one second too early")

		time.Sleep(time.Second)
		quiet := fixture.useCase.QuietSubAgents(2 * time.Minute)
		ids := []string{}
		for _, one := range quiet {
			ids = append(ids, one.Agent.ID)
			assert.Equal(t, 2*time.Minute, one.QuietFor)
			assert.Equal(t, began, one.Since)
			assert.Zero(t, one.WorkGivenAt)
		}
		assert.ElementsMatch(t, []string{coder.ID, tester.ID}, ids, "a Root Agent is nobody's Sub-agent")
		assert.IsIncreasing(t, ids)

		// Only what the Parent Agent types is work given.
		require.NoError(t, fixture.useCase.Type(context.Background(), TypeDto{AgentID: coder.ID, Text: "go on", TypistID: tester.ID}))
		require.NoError(t, fixture.useCase.Type(context.Background(), TypeDto{AgentID: tester.ID, Text: "go on", TypistID: lead.ID}))
		for _, one := range fixture.useCase.QuietSubAgents(0) {
			assert.Equal(t, one.Agent.ID != tester.ID, one.WorkGivenAt.IsZero(), one.Agent.Name)
		}
		stillQuiet := fixture.useCase.QuietSubAgents(2 * time.Minute)
		require.Len(t, stillQuiet, 1, "work given begins a new spell")
		assert.Equal(t, coder.ID, stillQuiet[0].Agent.ID)

		// A settled spell is not listed again; the next one is.
		fixture.useCase.SettleQuietSpell(coder.ID, stillQuiet[0].Since)
		time.Sleep(10 * time.Minute)
		laterQuiet := fixture.useCase.QuietSubAgents(2 * time.Minute)
		require.Len(t, laterQuiet, 1)
		assert.Equal(t, tester.ID, laterQuiet[0].Agent.ID)
		fixture.useCase.RememberWorkGiven(coder.ID)
		fixture.useCase.RememberWorkGiven("nobody")
		fixture.useCase.SettleQuietSpell("nobody", time.Now())
		assert.Len(t, fixture.useCase.QuietSubAgents(2*time.Minute), 1)
		time.Sleep(2 * time.Minute)
		assert.Len(t, fixture.useCase.QuietSubAgents(2*time.Minute), 2)

		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		assert.Empty(t, fixture.useCase.QuietSubAgents(0), "frozen agents are not quiet")
		time.Sleep(time.Hour)
		_, err = fixture.useCase.Thaw(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		thawed := fixture.useCase.QuietSubAgents(0)
		require.Len(t, thawed, 2)
		for _, one := range thawed {
			assert.Less(t, one.QuietFor, 13*time.Minute, "the hour frozen does not count")
		}

		for _, process := range programs {
			process.end()
		}
		synctest.Wait()
		assert.Empty(t, fixture.useCase.QuietSubAgents(0))
	})
}

func TestAgentUseCase_TellsWhenAnAgentEndsByItself(t *testing.T) {
	tests := []struct {
		name         string
		end          func(fixture *useCaseFixture, process *scriptedProcess, id string)
		expectedTold bool
	}{
		{name: "Success: a program that ends by itself is told", end: func(_ *useCaseFixture, process *scriptedProcess, _ string) { process.end() }, expectedTold: true},
		{name: "Success: a stopped agent is not", end: func(fixture *useCaseFixture, _ *scriptedProcess, id string) {
			_, _ = fixture.useCase.Stop(context.Background(), id)
		}},
		{name: "Success: nor one ended with the Daemon", end: func(fixture *useCaseFixture, _ *scriptedProcess, _ string) {
			fixture.useCase.StopAll(context.Background())
		}},
		{name: "Success: nor one that ends by itself while the Daemon stops others", end: func(fixture *useCaseFixture, process *scriptedProcess, _ string) {
			process.endProgram()
			synctest.Wait()
			fixture.useCase.StopAll(context.Background())
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				screen := newScreen()
				screen.On("Lines").Return([]string{"unknown model"})
				fixture := newFixtureWithScreens(t, 0, screensOf(screen))
				process := newScriptedProcess(1)
				process.endsOn(ProcessSignalTerminate)
				listener := new(MockAgentEndListener)
				var output []string
				listener.On("AgentEnded", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
					look, err := fixture.useCase.Look(context.Background(), args.Get(1).(EndedAgentDto).Agent.ID)
					assert.NoError(t, err)
					output = look.Output
				}).Maybe()
				fixture.useCase.AddEndListener(listener)
				started := fixture.startSubAgent(t, "coder", "lead", process)
				fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&Agent{ID: started.ID, ProjectID: "p1", Status: "exited"}, nil)

				tt.end(fixture, process, started.ID)
				process.end()
				time.Sleep(time.Minute)

				if !tt.expectedTold {
					listener.AssertNotCalled(t, "AgentEnded", mock.Anything, mock.Anything)
					return
				}
				listener.AssertNumberOfCalls(t, "AgentEnded", 1)
				told := listener.Calls[0].Arguments.Get(1).(EndedAgentDto).Agent
				assert.Equal(t, started.ID, told.ID)
				assert.Equal(t, "lead", told.ParentAgentID)
				assert.Equal(t, AgentStatusExited, told.Status)
				assert.Equal(t, []string{"unknown model"}, output, "its output can be looked at when it is told")
			})
		})
	}
}
