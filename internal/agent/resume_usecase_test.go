package agent

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/project"
)

func resumableRecord(id, name, reason string) *Agent {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	code := 143
	return &Agent{
		ID: id, ProjectID: "p1", Name: name, WorkingDirectory: "/work/shop",
		Command: "/bin/claude", Arguments: []string{"--verbose"},
		Status: "exited", ExitCode: &code, ExitReason: reason, ExitedAt: &now,
		ParentAgentID: "lead", SpawnDepth: 1, Role: "coder", Model: "opus",
		Program: "claude-code", PermissionLevel: "auto", Task: "initial task",
		ProgramSessionID: "sess-abc",
	}
}

func TestAgentUseCase_Resume(t *testing.T) {
	t.Run("Success: resumes a resumable agent into the same conversation keeping its identity and lineage", func(t *testing.T) {
		fixture := newFixture(t)
		record := resumableRecord("a1", "coder", "daemon_stopped")
		fixture.repository.On("FindByID", mock.Anything, "a1").Return(record, nil)
		fixture.preparer.ExpectedCalls = nil
		var seenLaunch LaunchDto
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			seenLaunch = args.Get(1).(LaunchDto)
		}).Return(LaunchAdditionsDto{Arguments: []string{"--resume", "sess-abc"}, ProgramSessionID: "sess-abc"}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.MatchedBy(func(spec ProcessSpecDto) bool {
			return spec.Command == "/bin/claude" && spec.WorkingDirectory == "/work/shop" && spec.Size == DefaultTerminalSize
		})).Return(process, nil).Once()

		resumed, err := fixture.useCase.Resume(context.Background(), "a1")

		require.NoError(t, err)
		assert.Equal(t, "a1", resumed.ID)
		assert.Equal(t, "coder", resumed.Name)
		assert.Equal(t, "/work/shop", resumed.WorkingDirectory)
		assert.Equal(t, "lead", resumed.ParentAgentID)
		assert.Equal(t, 1, resumed.SpawnDepth)
		assert.Equal(t, "coder", resumed.Role)
		assert.Equal(t, "opus", resumed.Model)
		assert.Equal(t, AgentStatusRunning, resumed.Status)
		assert.Nil(t, resumed.ExitCode)
		assert.Empty(t, resumed.ExitReason)
		assert.Nil(t, resumed.ExitedAt)
		assert.True(t, seenLaunch.Resume)
		assert.Equal(t, "sess-abc", seenLaunch.ProgramSessionID)

		updated := fixture.nextUpdate(t)
		assert.Equal(t, "running", updated.Status)
		assert.Equal(t, "sess-abc", updated.ProgramSessionID)
		assert.Nil(t, updated.ExitCode)
		assert.Empty(t, updated.ExitReason)
	})

	t.Run("Success: a resumed agent stopped by StopAll is resumable again with the same session", func(t *testing.T) {
		fixture := newFixture(t)
		record := resumableRecord("a1", "lead", "interrupted_by_restart")
		fixture.repository.On("FindByID", mock.Anything, "a1").Return(record, nil)
		process := newScriptedProcess(143)
		process.endsOn(ProcessSignalTerminate)
		process.On("Signal", ProcessSignalKill).Return(nil).Maybe()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		_, err := fixture.useCase.Resume(context.Background(), "a1")
		require.NoError(t, err)
		fixture.nextUpdate(t) // running

		fixture.useCase.StopAll(context.Background())

		exited := fixture.nextUpdate(t)
		assert.Equal(t, "exited", exited.Status)
		assert.Equal(t, "daemon_stopped", exited.ExitReason)
		assert.Equal(t, "sess-abc", exited.ProgramSessionID)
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

	refusals := []struct {
		name          string
		cap           int
		setup         func(t *testing.T, f *useCaseFixture) func()
		expectedError error
		expectedText  string
	}{
		{
			name: "Fail: unknown agent",
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.repository.On("FindByID", mock.Anything, "a1").Return(nil, ErrAgentNotFound)
				return nil
			},
			expectedError: ErrAgentNotFound,
		},
		{
			name: "Fail: non-resumable program",
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.repository.On("FindByID", mock.Anything, "a1").Return(&Agent{
					ID: "a1", ProjectID: "p1", Name: "rev", Program: "junie", Status: "exited", ExitReason: "daemon_stopped",
				}, nil)
				return nil
			},
			expectedError: ErrAgentNotResumable, expectedText: "agent rev cannot be resumed",
		},
		{
			name: "Fail: already running agent",
			setup: func(t *testing.T, f *useCaseFixture) func() {
				p := newScriptedProcess(0)
				started := f.startAgent(t, "lead", p, false)
				f.repository.On("FindByID", mock.Anything, started.ID).Return(&Agent{
					ID: started.ID, ProjectID: "p1", Name: "lead", Program: "claude-code", Status: "running", ProgramSessionID: "sess-1",
				}, nil)
				// Also override a1 lookup via closure? Instead test via running record directly on a1:
				f.repository.On("FindByID", mock.Anything, "a1").Return(&Agent{
					ID: "a1", ProjectID: "p1", Name: "lead", Program: "claude-code", Status: "running", ProgramSessionID: "sess-1",
				}, nil)
				return p.end
			},
			expectedError: ErrAgentNotResumable, expectedText: "agent lead cannot be resumed",
		},
		{
			name: "Fail: closed project",
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "lead", "daemon_stopped"), nil)
				f.projects.ExpectedCalls = nil
				f.projects.On("Get", mock.Anything, "p1").Return(project.ProjectDto{ProjectID: "p1", Name: "shop", IsOpen: false}, nil)
				return nil
			},
			expectedError: ErrProjectNotOpen, expectedText: "the project is not open",
		},
		{
			name: "Fail: folder is gone",
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "coder", "daemon_stopped"), nil)
				f.folders.ExpectedCalls = nil
				f.folders.On("Exists", "/work/shop").Return(false)
				return nil
			},
			expectedError: ErrAgentFolderGone, expectedText: "the agent's folder is gone",
		},
		{
			name: "Fail: project is full",
			cap:  1,
			setup: func(t *testing.T, f *useCaseFixture) func() {
				p := newScriptedProcess(0)
				f.startAgent(t, "other", p, true)
				f.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "lead", "daemon_stopped"), nil)
				return p.end
			},
			expectedError: ErrProjectFull,
		},
		{
			name: "Fail: project is frozen",
			setup: func(t *testing.T, f *useCaseFixture) func() {
				_, err := f.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
				require.NoError(t, err)
				f.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "lead", "daemon_stopped"), nil)
				return nil
			},
			expectedError: ErrProjectFrozen,
		},
		{
			name: "Fail: daemon is stopping",
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.useCase.StopAll(context.Background())
				return nil
			},
			expectedError: ErrDaemonStopping,
		},
		{
			name: "Fail: program cannot start leaves agent resumable and frees slot",
			cap:  1,
			setup: func(_ *testing.T, f *useCaseFixture) func() {
				f.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "lead", "daemon_stopped"), nil)
				f.proxy.On("Start", mock.Anything).Return(nil, ErrCannotStart)
				return nil
			},
			expectedError: ErrCannotStart,
		},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newFixtureWithCap(t, tt.cap)
			if cleanup := tt.setup(t, fixture); cleanup != nil {
				defer cleanup()
			}

			_, err := fixture.useCase.Resume(context.Background(), "a1")

			assert.ErrorIs(t, err, tt.expectedError)
			if tt.expectedText != "" {
				assert.EqualError(t, err, tt.expectedText)
			}
			assert.Empty(t, fixture.updates, "a refused or failed resume never writes to the record")
		})
	}

	t.Run("Fail: concurrent double resume accepts one and refuses the other", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.repository.On("FindByID", mock.Anything, "a1").Return(resumableRecord("a1", "lead", "daemon_stopped"), nil)
		inStart, release := make(chan struct{}), make(chan struct{})
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Run(func(mock.Arguments) {
			close(inStart)
			<-release
		}).Return(process, nil).Once()

		var firstErr, secondErr error
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, firstErr = fixture.useCase.Resume(context.Background(), "a1")
		}()
		<-inStart

		_, secondErr = fixture.useCase.Resume(context.Background(), "a1")
		close(release)
		wg.Wait()

		require.NoError(t, firstErr)
		assert.ErrorIs(t, secondErr, ErrAgentNotResumable)
		assert.EqualError(t, secondErr, "agent lead cannot be resumed")
	})
}
