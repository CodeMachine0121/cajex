package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

func TestAgentUseCase_RecordProgramSession(t *testing.T) {
	claudeLaunch := agentprogram.ProgramLaunchVo{
		Kind: agentprogram.AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: agentprogram.PermissionLevelAuto,
	}

	t.Run("Success: newer report updates session and persists once; repeat writes nothing; older sequence is ignored", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{ProgramSessionID: "session-A"}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Board: "work", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)

		// Report a new session B with sequence 7: recorded and persisted immediately.
		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-B", Sequence: 7,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		persisted := fixture.nextUpdate(t)
		assert.Equal(t, started.ID, persisted.ID)
		assert.Equal(t, "session-B", persisted.ProgramSessionID)

		// Repeat session B with newer sequence 9: accepted (recorded=true) but writes nothing to the repository.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-B", Sequence: 9,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Empty(t, fixture.updates, "repeating the same session must not write the record")

		// Delayed older report for session A with sequence 5: ignored (recorded=false), writes nothing.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-A", Sequence: 5,
		})
		require.NoError(t, err)
		assert.False(t, recorded)
		assert.Empty(t, fixture.updates)

		// Equal sequence 9 for session A: ignored (recorded=false), writes nothing.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-A", Sequence: 9,
		})
		require.NoError(t, err)
		assert.False(t, recorded)
		assert.Empty(t, fixture.updates)

		// Newer sequence 10 for session C replaces session B.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-C", Sequence: 10,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		persisted = fixture.nextUpdate(t)
		assert.Equal(t, "session-C", persisted.ProgramSessionID)
	})

	t.Run("Success: frozen agent is live and may report its session", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.expectCreate()
		process := newScriptedProcess(0)
		defer process.end()
		process.On("Signal", ProcessSignalPause).Return(nil).Once()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Board: "work", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)
		_, err = fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		_ = fixture.nextUpdate(t) // frozen update

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-frozen", Sequence: 1,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Equal(t, "session-frozen", fixture.nextUpdate(t).ProgramSessionID)
	})

	t.Run("Success: resumed agent starts with sequence 0 so a fresh report replaces its resumed session", func(t *testing.T) {
		fixture := newFixture(t)
		record := resumableRecord("a-lead", "lead", "daemon_stopped", 0, time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
		record.ProgramSessionID = "session-B"
		fixture.repository.On("List", mock.Anything, "p1").Return([]Agent{record}, nil)
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		_ = fixture.nextUpdate(t) // running update

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "a-lead", ProgramSessionID: "session-C", Sequence: 1,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Equal(t, "session-C", fixture.nextUpdate(t).ProgramSessionID)
	})

	t.Run("Fail: invalid session id is refused without touching live state", func(t *testing.T) {
		fixture := newFixture(t)

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "a1", ProgramSessionID: "--dangerously-skip-permissions", Sequence: 1,
		})

		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrProgramSessionInvalid)
		assert.EqualError(t, err, "program session id is not valid")
		assert.Empty(t, fixture.updates)
	})

	t.Run("Fail: report for an agent that is not running is refused", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.expectCreate()
		process := newScriptedProcess(0)
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Board: "work", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)
		process.end()
		_ = fixture.updateOf(t, started.ID, "exited")

		// Exited agent
		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-X", Sequence: 1,
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrAgentNotRunning)
		assert.EqualError(t, err, "agent "+started.ID+" is not running")

		// Unknown agent
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "missing", ProgramSessionID: "session-X", Sequence: 1,
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrAgentNotRunning)
		assert.EqualError(t, err, "agent missing is not running")
	})

	t.Run("Fail: wrong protocol or nested program is refused without changing session", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{ProgramSessionID: "session-A"}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Board: "work", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)

		// Wrong protocol (antigravity hook on Claude Code agent)
		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-evil", Sequence: 5,
			Origin: HookOriginVo{Protocol: "antigravity", FromAgentWork: true},
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrReportOriginNotProgram)
		assert.Empty(t, fixture.updates)

		// Nested copy of Claude Code nearer than the agent's own pid (1000 from newScriptedProcess)
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-nested", Sequence: 6,
			Origin: HookOriginVo{
				Protocol:      "claude-code",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 2000, Executable: "/bin/claude"},
					{ProcessID: process.ProcessID(), Executable: "/bin/claude"},
				},
			},
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrReportOriginNotProgram)
		assert.Empty(t, fixture.updates)

		// CheckHookOrigin directly: allows valid origin, refuses nested, refuses non-running
		assert.NoError(t, fixture.useCase.CheckHookOrigin(started.ID, HookOriginVo{
			Protocol:      "claude-code",
			FromAgentWork: true,
			Ancestors: []authorization.ProcessAncestorVo{
				{ProcessID: 1500, Executable: "/bin/sh"},
				{ProcessID: process.ProcessID(), Executable: "/bin/claude"},
			},
		}))
		assert.ErrorIs(t, fixture.useCase.CheckHookOrigin(started.ID, HookOriginVo{
			Protocol: "antigravity",
		}), ErrReportOriginNotProgram)
		assert.ErrorIs(t, fixture.useCase.CheckHookOrigin("missing", HookOriginVo{
			Protocol: "claude-code",
		}), ErrAgentNotRunning)
	})
}
