package agent

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
)

func resumableRecord(id, name, reason string, depth int, createdAt time.Time) Agent {
	code := 143
	exitedAt := createdAt.Add(time.Minute)
	return Agent{
		ID: id, ProjectID: "p1", Name: name, WorkingDirectory: "/work/shop",
		Command: "/bin/claude", Arguments: []string{"--verbose"},
		Status: "exited", ExitCode: &code, ExitReason: reason, CreatedAt: createdAt, ExitedAt: &exitedAt,
		SpawnDepth: depth, Role: "coder", Model: "opus",
		Program: "claude-code", PermissionLevel: "auto", Task: "initial task",
		ProgramSessionID: "sess-" + id,
	}
}

func TestAgentUseCase_ResumeProject(t *testing.T) {
	baseTime := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

	t.Run("Success: resumes parents before Sub-agents, keeping identity, lineage and session", func(t *testing.T) {
		fixture := newFixture(t)
		parent := resumableRecord("a-lead", "lead", "daemon_stopped", 0, baseTime.Add(time.Second))
		parent.Role = ""
		child := resumableRecord("a-coder", "coder", "interrupted_by_restart", 1, baseTime)
		child.ParentAgentID = "a-lead"
		// Child appears first in repository order to prove depth sorting puts parent first.
		fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: true}, nil)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{child, parent}, nil)

		fixture.preparer.ExpectedCalls = nil
		var launchOrder []string
		var seenLaunches []LaunchDto
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			launch := args.Get(1).(LaunchDto)
			launchOrder = append(launchOrder, launch.AgentID)
			seenLaunches = append(seenLaunches, launch)
		}).Return(LaunchAdditionsDto{Arguments: []string{"--resume"}}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		pLead := newScriptedProcess(0)
		pCoder := newScriptedProcess(0)
		defer pLead.end()
		defer pCoder.end()
		fixture.proxy.On("Start", mock.Anything).Return(pLead, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(pCoder, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "shop")

		require.NoError(t, err)
		require.Len(t, result.Agents, 2)
		assert.Equal(t, []string{"a-lead", "a-coder"}, launchOrder)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[0].Outcome)
		assert.Equal(t, "a-lead", result.Agents[0].Agent.ID)
		assert.Equal(t, AgentStatusRunning, result.Agents[0].Agent.Status)
		assert.Nil(t, result.Agents[0].Agent.ExitCode)
		assert.Empty(t, result.Agents[0].Agent.ExitReason)

		assert.Equal(t, ResumeOutcomeResumed, result.Agents[1].Outcome)
		assert.Equal(t, "a-coder", result.Agents[1].Agent.ID)
		assert.Equal(t, "a-lead", result.Agents[1].Agent.ParentAgentID)
		assert.Equal(t, 1, result.Agents[1].Agent.SpawnDepth)
		assert.Equal(t, "coder", result.Agents[1].Agent.Role)
		assert.Equal(t, "opus", result.Agents[1].Agent.Model)

		for _, launch := range seenLaunches {
			assert.True(t, launch.Resume)
			assert.Equal(t, "sess-"+launch.AgentID, launch.ProgramSessionID)
		}
		fixture.nextUpdate(t)
		fixture.nextUpdate(t)
	})

	t.Run("Success: skips non-resumable and missing-folder agents with reasons and leaves non-interrupted agents alone", func(t *testing.T) {
		fixture := newFixture(t)
		lead := resumableRecord("a-lead", "lead", "daemon_stopped", 0, baseTime)
		junie := Agent{ID: "a-rev", ProjectID: "p1", Name: "rev", WorkingDirectory: "/work/shop", Program: "junie", Status: "exited", ExitReason: "interrupted_by_restart", CreatedAt: baseTime.Add(time.Second)}
		old := Agent{ID: "a-old", ProjectID: "p1", Name: "old", WorkingDirectory: "/work/shop", Program: "claude-code", Status: "exited", ExitReason: "interrupted_by_restart", CreatedAt: baseTime.Add(2 * time.Second)}
		gone := resumableRecord("a-gone", "gone", "daemon_stopped", 0, baseTime.Add(3*time.Second))
		gone.WorkingDirectory = "/work/deleted"
		stopped := resumableRecord("a-stop", "stopped", "stopped", 0, baseTime.Add(4*time.Second))
		ended := resumableRecord("a-end", "ended", "process_exited", 0, baseTime.Add(5*time.Second))
		running := Agent{ID: "a-run", ProjectID: "p1", Name: "running", Program: "claude-code", Status: "running", CreatedAt: baseTime.Add(6 * time.Second)}

		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{lead, junie, old, gone, stopped, ended, running}, nil)
		fixture.folders.ExpectedCalls = nil
		fixture.folders.On("Exists", "/work/shop").Return(true)
		fixture.folders.On("Exists", "/work/deleted").Return(false)

		pLead := newScriptedProcess(0)
		defer pLead.end()
		fixture.proxy.On("Start", mock.Anything).Return(pLead, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 4)
		assert.Equal(t, ResumedAgentDto{Agent: result.Agents[0].Agent, Outcome: ResumeOutcomeResumed}, result.Agents[0])
		assert.Equal(t, "a-lead", result.Agents[0].Agent.ID)

		assert.Equal(t, "a-rev", result.Agents[1].Agent.ID)
		assert.Equal(t, ResumeOutcomeNotResumable, result.Agents[1].Outcome)
		assert.Equal(t, "Junie cannot be resumed", result.Agents[1].Reason)

		assert.Equal(t, "a-old", result.Agents[2].Agent.ID)
		assert.Equal(t, ResumeOutcomeNotResumable, result.Agents[2].Outcome)
		assert.Equal(t, "no conversation was recorded", result.Agents[2].Reason)

		assert.Equal(t, "a-gone", result.Agents[3].Agent.ID)
		assert.Equal(t, ResumeOutcomeNotResumable, result.Agents[3].Outcome)
		assert.Equal(t, "its folder is gone", result.Agents[3].Reason)
		assert.True(t, result.Agents[3].Agent.Resumable)

		updated := fixture.nextUpdate(t)
		assert.Equal(t, "a-lead", updated.ID)
		assert.Empty(t, fixture.updates)
	})

	t.Run("Success: agents beyond concurrency cap wait in the Spawn Queue and resume their session when a slot frees", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 2)
		a := resumableRecord("a", "a", "daemon_stopped", 0, baseTime)
		b := resumableRecord("b", "b", "daemon_stopped", 0, baseTime.Add(time.Second))
		c := resumableRecord("c", "c", "daemon_stopped", 0, baseTime.Add(2*time.Second))
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{a, b, c}, nil)

		fixture.preparer.ExpectedCalls = nil
		launched := make(chan LaunchDto, 3)
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			launched <- args.Get(1).(LaunchDto)
		}).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		pA, pB, pC := newScriptedProcess(0), newScriptedProcess(0), newScriptedProcess(0)
		defer pB.end()
		defer pC.end()
		fixture.proxy.On("Start", mock.Anything).Return(pA, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(pB, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(pC, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 3)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[0].Outcome)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[1].Outcome)
		assert.Equal(t, ResumeOutcomeQueued, result.Agents[2].Outcome)
		assert.Equal(t, AgentStatusQueued, result.Agents[2].Agent.Status)
		assert.Equal(t, 1, result.Agents[2].Agent.QueuePosition)

		<-launched
		<-launched

		// Ending "a" frees a slot so queued "c" launches with Resume=true and its ProgramSessionID.
		pA.end()
		select {
		case third := <-launched:
			assert.Equal(t, "c", third.AgentID)
			assert.True(t, third.Resume)
			assert.Equal(t, "sess-c", third.ProgramSessionID)
		case <-time.After(2 * time.Second):
			t.Fatal("queued resumed agent c did not start after slot freed")
		}
	})

	t.Run("Success: a queued resumed agent whose program fails to start stays interrupted and resumable", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		a := resumableRecord("a", "a", "daemon_stopped", 0, baseTime)
		b := resumableRecord("b", "b", "daemon_stopped", 0, baseTime.Add(time.Second))
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{a, b}, nil)

		pA := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(pA, nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(nil, ErrCannotStart).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		require.Len(t, result.Agents, 2)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[0].Outcome)
		assert.Equal(t, ResumeOutcomeQueued, result.Agents[1].Outcome)

		// Ending "a" triggers startWaiting for "b", whose Start fails: "b" must stay resumable (not start_failed).
		pA.end()
		exitedB := fixture.updateOf(t, "b", "exited")
		assert.Equal(t, string(ExitReasonInterruptedByRestart), exitedB.ExitReason)
		assert.Equal(t, "sess-b", exitedB.ProgramSessionID)
		assert.Nil(t, exitedB.QueuedAt)
		assert.True(t, exitedB.ToDomain().IsResumable())
	})

	t.Run("Success: a queued resumed agent whose folder disappears while waiting stays resumable and does not block the next queued agent", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		a := resumableRecord("a", "a", "daemon_stopped", 0, baseTime)
		b := resumableRecord("b", "b", "daemon_stopped", 0, baseTime.Add(time.Second))
		b.WorkingDirectory = "/work/disappearing"
		c := resumableRecord("c", "c", "daemon_stopped", 0, baseTime.Add(2*time.Second))
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{a, b, c}, nil)

		fixture.folders.ExpectedCalls = nil
		fixture.folders.On("Exists", "/work/shop").Return(true)
		fixture.folders.On("Exists", "/work/disappearing").Return(true).Once()
		fixture.folders.On("Exists", "/work/disappearing").Return(false).Once()

		pA, pC := newScriptedProcess(0), newScriptedProcess(0)
		defer pC.end()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.WorkingDirectory == "/work/shop" })).Return(pA, nil).Once()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool { return spec.WorkingDirectory == "/work/shop" })).Return(pC, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		require.Len(t, result.Agents, 3)
		assert.Equal(t, ResumeOutcomeQueued, result.Agents[1].Outcome)
		assert.Equal(t, ResumeOutcomeQueued, result.Agents[2].Outcome)

		// End a: when startWaiting checks b's folder it now returns false, so b stays resumable and c starts.
		pA.end()

		exitedB := fixture.updateOf(t, "b", "exited")
		assert.Equal(t, string(ExitReasonInterruptedByRestart), exitedB.ExitReason)
		assert.True(t, exitedB.ToDomain().IsResumable())
		runningC := fixture.updateOf(t, "c", "running")
		assert.Equal(t, "c", runningC.ID)
	})

	t.Run("Success: nothing to resume returns empty list", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{}, nil)

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		assert.Empty(t, result.Agents)
	})

	t.Run("Success: a start failure reports failed, leaves the agent resumable and continues with the rest", func(t *testing.T) {
		fixture := newFixtureWithCap(t, 1)
		a := resumableRecord("a", "broken", "daemon_stopped", 0, baseTime)
		b := resumableRecord("b", "healthy", "daemon_stopped", 0, baseTime.Add(time.Second))
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{a, b}, nil)

		pB := newScriptedProcess(0)
		defer pB.end()
		fixture.proxy.On("Start", mock.Anything).Return(nil, ErrCannotStart).Once()
		fixture.proxy.On("Start", mock.Anything).Return(pB, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 2)
		assert.Equal(t, ResumeOutcomeFailed, result.Agents[0].Outcome)
		assert.Contains(t, result.Agents[0].Reason, ErrCannotStart.Error())
		assert.True(t, result.Agents[0].Agent.Resumable)

		// Because a's slot was released on failure, b started immediately instead of queueing.
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[1].Outcome)
		assert.Equal(t, "b", result.Agents[1].Agent.ID)
	})

	t.Run("Success: a resumed agent stopped by StopAll is resumable again with the same session", func(t *testing.T) {
		fixture := newFixture(t)
		record := resumableRecord("a1", "lead", "interrupted_by_restart", 0, baseTime)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{record}, nil)
		fixture.repository.On("FindByID", mock.Anything, "a1").Return(&record, nil).Maybe()
		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		_, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		fixture.nextUpdate(t) // running

		fixture.useCase.StopAll(context.Background())

		exited := fixture.nextUpdate(t)
		assert.Equal(t, "exited", exited.Status)
		assert.Equal(t, "daemon_stopped", exited.ExitReason)
		assert.Equal(t, "sess-a1", exited.ProgramSessionID)
		assert.True(t, exited.ToDomain().IsResumable())
	})

	t.Run("Success: Start records the ProgramSessionID returned by Prepare", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{ProgramSessionID: "sess-new"}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		var created Agent
		fixture.repository.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			created = *args.Get(1).(*Agent)
		}).Return(nil)
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		_, err := fixture.useCase.Start(context.Background(), StartAgentDto{ProjectID: "p1", Command: "claude-code"})

		require.NoError(t, err)
		assert.Equal(t, "sess-new", created.ProgramSessionID)
	})

	t.Run("Success: frozen project reports failed without touching records", func(t *testing.T) {
		fixture := newFixture(t)
		_, err := fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{resumableRecord("a1", "lead", "daemon_stopped", 0, baseTime)}, nil)

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		assert.Equal(t, ResumeOutcomeFailed, result.Agents[0].Outcome)
		assert.Equal(t, ErrProjectFrozen.Error(), result.Agents[0].Reason)
		assert.Empty(t, fixture.updates)
	})

	t.Run("Success: concurrent double ResumeProject resumes each agent once", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{resumableRecord("a1", "lead", "daemon_stopped", 0, baseTime)}, nil)
		inStart, release := make(chan struct{}), make(chan struct{})
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			close(inStart)
			<-release
		}).Return(process, nil).Once()

		var firstResult, secondResult ResumeProjectDto
		var firstErr, secondErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			firstResult, firstErr = fixture.useCase.ResumeProject(context.Background(), "p1")
		}()
		<-inStart

		secondResult, secondErr = fixture.useCase.ResumeProject(context.Background(), "p1")
		close(release)
		wg.Wait()

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		assert.Len(t, firstResult.Agents, 1)
		assert.Empty(t, secondResult.Agents)
	})

	refusals := []struct {
		name          string
		ref           string
		setup         func(f *useCaseFixture)
		expectedError error
		expectedText  string
	}{
		{
			name:          "Fail: empty project reference",
			ref:           "",
			setup:         func(*useCaseFixture) {},
			expectedError: ErrProjectRequired,
		},
		{
			name: "Fail: closed project",
			ref:  "shop",
			setup: func(f *useCaseFixture) {
				f.projects.ExpectedCalls = nil
				f.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: false}, nil)
			},
			expectedError: ErrProjectNotOpen,
			expectedText:  "the project is not open",
		},
		{
			name: "Fail: daemon is stopping",
			ref:  "shop",
			setup: func(f *useCaseFixture) {
				f.useCase.StopAll(context.Background())
			},
			expectedError: ErrDaemonStopping,
		},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixture(t)
			tt.setup(fixture)

			_, err := fixture.useCase.ResumeProject(context.Background(), tt.ref)

			assert.ErrorIs(t, err, tt.expectedError)
			if tt.expectedText != "" {
				assert.EqualError(t, err, tt.expectedText)
			}
			assert.Empty(t, fixture.updates)
		})
	}
}

func TestAgentUseCase_SessionDiscovery(t *testing.T) {
	antigravityLaunch := agentprogram.ProgramLaunchVo{
		Kind: agentprogram.AgentProgramAntigravity, Executable: "/bin/agy", PermissionLevel: agentprogram.PermissionLevelAuto,
	}

	t.Run("Success: polls FindSession until found and persists ProgramSessionID", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.sessionDiscoveryInterval = 10 * time.Millisecond
		fixture.useCase.sessionDiscoveryTimeout = time.Second
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("FindSession", mock.Anything, mock.Anything).Return(SessionFindingVo{Status: SessionDiscoveryNotYet}, nil).Once()
		fixture.preparer.On("FindSession", mock.Anything, mock.Anything).Return(SessionFindingVo{Status: SessionDiscoveryFound, SessionID: "conv-ag-1"}, nil).Once()
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "ag", WorkingDirectory: "/work/shop", Launch: &antigravityLaunch,
		})
		require.NoError(t, err)

		discovered := fixture.updateOf(t, started.ID, "running")
		assert.Equal(t, "conv-ag-1", discovered.ProgramSessionID)

		fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&discovered, nil).Maybe()
		fixture.useCase.StopAll(context.Background())

		exited := fixture.updateOf(t, started.ID, "exited")
		assert.Equal(t, "daemon_stopped", exited.ExitReason)
		assert.Equal(t, "conv-ag-1", exited.ProgramSessionID)
		assert.True(t, exited.ToDomain().IsResumable())
	})

	t.Run("Success: stops polling on ambiguous and leaves agent not resumable", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.sessionDiscoveryInterval = 10 * time.Millisecond
		fixture.useCase.sessionDiscoveryTimeout = time.Second
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		called := make(chan struct{}, 2)
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("FindSession", mock.Anything, mock.Anything).Run(func(mock.Arguments) {
			select {
			case called <- struct{}{}:
			default:
			}
		}).Return(SessionFindingVo{Status: SessionDiscoveryAmbiguous}, nil).Once()
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "ag", WorkingDirectory: "/work/shop", Launch: &antigravityLaunch,
		})
		require.NoError(t, err)
		<-called
		time.Sleep(30 * time.Millisecond)

		fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&Agent{ID: started.ID, ProjectID: "p1", Program: "antigravity", Status: "exited", ExitReason: "daemon_stopped"}, nil).Maybe()
		fixture.useCase.StopAll(context.Background())

		exited := fixture.updateOf(t, started.ID, "exited")
		assert.Empty(t, exited.ProgramSessionID)
		assert.False(t, exited.ToDomain().IsResumable())
		fixture.preparer.AssertNumberOfCalls(t, "FindSession", 1)
	})

	t.Run("Success: stops polling on timeout and leaves agent not resumable", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.sessionDiscoveryInterval = 15 * time.Millisecond
		fixture.useCase.sessionDiscoveryTimeout = 40 * time.Millisecond
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("FindSession", mock.Anything, mock.Anything).Return(SessionFindingVo{Status: SessionDiscoveryNotYet}, nil).Maybe()
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "ag", WorkingDirectory: "/work/shop", Launch: &antigravityLaunch,
		})
		require.NoError(t, err)
		time.Sleep(70 * time.Millisecond)

		fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&Agent{ID: started.ID, ProjectID: "p1", Program: "antigravity", Status: "exited", ExitReason: "daemon_stopped"}, nil).Maybe()
		fixture.useCase.StopAll(context.Background())

		exited := fixture.updateOf(t, started.ID, "exited")
		assert.Empty(t, exited.ProgramSessionID)
		assert.False(t, exited.ToDomain().IsResumable())
	})

	t.Run("Success: final check before exit captures a conversation recorded before the first poll tick", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.sessionDiscoveryInterval = time.Hour
		fixture.useCase.sessionDiscoveryTimeout = time.Hour
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{}, nil)
		fixture.preparer.On("FindSession", mock.Anything, mock.Anything).Return(SessionFindingVo{Status: SessionDiscoveryFound, SessionID: "conv-fast"}, nil).Once()
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()

		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "ag", WorkingDirectory: "/work/shop", Launch: &antigravityLaunch,
		})
		require.NoError(t, err)
		fixture.repository.On("FindByID", mock.Anything, started.ID).Return(&Agent{ID: started.ID, ProjectID: "p1", Program: "antigravity", Status: "exited", ExitReason: "daemon_stopped", ProgramSessionID: "conv-fast"}, nil).Maybe()

		fixture.useCase.StopAll(context.Background())

		exited := fixture.updateOf(t, started.ID, "exited")
		assert.Equal(t, "conv-fast", exited.ProgramSessionID)
		assert.True(t, exited.ToDomain().IsResumable())
	})

	t.Run("Success: resumed Antigravity agent already has a session and never polls FindSession", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.useCase.sessionDiscoveryInterval = 10 * time.Millisecond
		record := resumableRecord("ag-1", "ag", "daemon_stopped", 0, time.Now())
		record.Program = "antigravity"
		record.Command = "/bin/agy"
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{record}, nil)
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")

		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		assert.Equal(t, ResumeOutcomeResumed, result.Agents[0].Outcome)
		time.Sleep(30 * time.Millisecond)
		fixture.preparer.AssertNotCalled(t, "FindSession", mock.Anything, mock.Anything)
	})
}
