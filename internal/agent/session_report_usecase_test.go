package agent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestAgentUseCase_RecordProgramSession(t *testing.T) {
	claudeLaunch := agentprogram.ProgramLaunchVo{
		Kind: agentprogram.AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: agentprogram.PermissionLevelAuto,
	}

	t.Run("Success: newer report updates session and persists once; repeat writes nothing; older seq is ignored", func(t *testing.T) {
		fixture := newFixture(t)
		fixture.expectCreate()
		fixture.preparer.ExpectedCalls = nil
		fixture.preparer.On("Prepare", mock.Anything, mock.Anything).Return(LaunchAdditionsDto{ProgramSessionID: "session-A"}, nil)
		fixture.preparer.On("Release", mock.Anything, mock.Anything).Return(nil).Maybe()
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		started, err := fixture.useCase.Start(context.Background(), StartAgentDto{
			ProjectID: "p1", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)

		// Report a new session B with seq 7: recorded and persisted immediately.
		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-B", Seq: 7,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		persisted := fixture.nextUpdate(t)
		assert.Equal(t, started.ID, persisted.ID)
		assert.Equal(t, "session-B", persisted.ProgramSessionID)

		// Repeat session B with newer seq 9: accepted (recorded=true) but writes nothing to the repository.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-B", Seq: 9,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Empty(t, fixture.updates, "repeating the same session must not write the record")

		// Delayed older report for session A with seq 5: ignored (recorded=false), writes nothing.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-A", Seq: 5,
		})
		require.NoError(t, err)
		assert.False(t, recorded)
		assert.Empty(t, fixture.updates)

		// Equal seq 9 for session A: ignored (recorded=false), writes nothing.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-A", Seq: 9,
		})
		require.NoError(t, err)
		assert.False(t, recorded)
		assert.Empty(t, fixture.updates)

		// Newer seq 10 for session C replaces session B.
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-C", Seq: 10,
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
			ProjectID: "p1", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)
		_, err = fixture.useCase.Freeze(context.Background(), FreezeDto{ProjectReference: "p1"})
		require.NoError(t, err)
		_ = fixture.nextUpdate(t) // frozen update

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-frozen", Seq: 1,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Equal(t, "session-frozen", fixture.nextUpdate(t).ProgramSessionID)
	})

	t.Run("Success: resumed agent starts with seq 0 so a fresh report replaces its resumed session", func(t *testing.T) {
		fixture := newFixture(t)
		record := resumableRecord("a-lead", "lead", "daemon_stopped", 0, time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))
		record.ProgramSessionID = "session-B"
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{record}, nil)
		process := newScriptedProcess(0)
		defer process.end()
		fixture.proxy.On("Start", mock.Anything).Return(process, nil).Once()

		result, err := fixture.useCase.ResumeProject(context.Background(), "p1")
		require.NoError(t, err)
		require.Len(t, result.Agents, 1)
		_ = fixture.nextUpdate(t) // running update

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "a-lead", ProgramSessionID: "session-C", Seq: 1,
		})
		require.NoError(t, err)
		assert.True(t, recorded)
		assert.Equal(t, "session-C", fixture.nextUpdate(t).ProgramSessionID)
	})

	t.Run("Fail: invalid session id is refused without touching live state", func(t *testing.T) {
		fixture := newFixture(t)

		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "a1", ProgramSessionID: "--dangerously-skip-permissions", Seq: 1,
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
			ProjectID: "p1", Name: "lead", WorkingDirectory: "/work/shop", Launch: &claudeLaunch,
		})
		require.NoError(t, err)
		process.end()
		_ = fixture.updateOf(t, started.ID, "exited")

		// Exited agent
		recorded, err := fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: started.ID, ProgramSessionID: "session-X", Seq: 1,
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrAgentNotRunning)
		assert.EqualError(t, err, "agent "+started.ID+" is not running")

		// Unknown agent
		recorded, err = fixture.useCase.RecordProgramSession(context.Background(), ProgramSessionReportDto{
			AgentID: "missing", ProgramSessionID: "session-X", Seq: 1,
		})
		assert.False(t, recorded)
		assert.ErrorIs(t, err, ErrAgentNotRunning)
		assert.EqualError(t, err, "agent missing is not running")
	})
}
