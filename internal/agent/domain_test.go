package agent

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

func TestNewTerminalSizeVo(t *testing.T) {
	tests := []struct {
		name          string
		columns, rows uint32
		expectedError error
	}{
		{name: "Success: ordinary size", columns: 120, rows: 40},
		{name: "Success: smallest size", columns: 1, rows: 1},
		{name: "Success: largest size", columns: 1000, rows: 1000},
		{name: "Fail: zero columns", columns: 0, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: zero rows", columns: 100, rows: 0, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many columns", columns: 1001, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many rows", columns: 80, rows: 1001, expectedError: ErrInvalidTerminalSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, err := NewTerminalSizeVo(tt.columns, tt.rows)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, TerminalSizeVo{Columns: tt.columns, Rows: tt.rows}, size)
		})
	}
}

// codexLaunch is a checked launch of Codex with the Developer's options.
var codexLaunch = agentprogram.ProgramLaunchVo{
	Kind: agentprogram.AgentProgramCodex, Executable: "/opt/bin/codex", Options: []string{"--search"}, Model: "gpt-5.5",
	PermissionLevel: agentprogram.PermissionLevelApproveEdits, ReceivesTurnReminders: true,
}

func TestNewAgentDomain(t *testing.T) {
	tests := []struct {
		name              string
		dto               StartAgentDto
		expectedError     error
		expectedName      string
		expectedArguments []string
	}{
		{
			name:         "Success: the program's options come before the agent's own",
			dto:          StartAgentDto{ProjectID: "p1", Name: "reviewer", Arguments: []string{"--own"}},
			expectedName: "reviewer", expectedArguments: []string{"--search", "--own"},
		},
		{
			name:         "Success: the name defaults to the program's name",
			dto:          StartAgentDto{ProjectID: "p1"},
			expectedName: "codex", expectedArguments: []string{"--search"},
		},
		{name: "Fail: project is required", dto: StartAgentDto{}, expectedError: ErrProjectRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(tt.dto, codexLaunch, time.Now())
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			dto := domain.ToDto()
			assert.Len(t, dto.ID, 12)
			assert.Equal(t, strings.ToLower(dto.ID), dto.ID)
			assert.Equal(t, tt.expectedName, dto.Name)
			assert.Equal(t, "/opt/bin/codex", dto.Command)
			assert.Equal(t, tt.expectedArguments, dto.Arguments)
			assert.Equal(t, agentprogram.AgentProgramCodex, dto.Program)
			assert.Equal(t, agentprogram.PermissionLevelApproveEdits, dto.PermissionLevel)
			assert.Equal(t, "gpt-5.5", dto.Model)
			assert.True(t, dto.ReceivesTurnReminders)
		})
	}
}

func TestNewAgentDomain_IdentitiesAreUnique(t *testing.T) {
	first, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, codexLaunch, time.Now())
	require.NoError(t, err)
	second, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, codexLaunch, time.Now())
	require.NoError(t, err)
	assert.NotEqual(t, first.ToDto().ID, second.ToDto().ID)
}

func TestAgent_ToDomain_AgentProgram(t *testing.T) {
	tests := []struct {
		name                string
		record              Agent
		expectedProgram     agentprogram.AgentProgramKind
		expectedReminder    bool
		expectedUnsupported bool
		expectedRecorded    string
	}{
		{name: "Success: a recorded program is kept", record: Agent{Program: "opencode", Command: "/x/opencode-cli"}, expectedProgram: agentprogram.AgentProgramOpenCode, expectedReminder: true, expectedRecorded: "opencode"},
		{name: "Success: an earlier Claude Code agent is recognised by its command", record: Agent{Command: "/usr/local/bin/claude"}, expectedProgram: agentprogram.AgentProgramClaudeCode, expectedReminder: true, expectedRecorded: "claude-code"},
		{name: "Edge: an earlier agent on another program is history marked unsupported", record: Agent{Command: "/bin/bash"}, expectedProgram: "bash", expectedUnsupported: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := tt.record.ToDomain()
			dto := domain.ToDto()

			assert.Equal(t, tt.expectedProgram, dto.Program)
			assert.Equal(t, tt.expectedReminder, dto.ReceivesTurnReminders)
			assert.Equal(t, tt.expectedUnsupported, dto.UnsupportedProgram)
			assert.Equal(t, tt.expectedRecorded, domain.ToEntity().Program, "an unsupported program is never written as one")
		})
	}
}

func TestAgentDomain_Life(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name           string
		act            func(domain *AgentDomain)
		expectedStatus AgentStatus
		expectedCode   *int
		expectedReason ExitReason
		expectedExited bool
	}{
		{name: "Running after the program starts", act: func(domain *AgentDomain) { domain.MarkRunning() }, expectedStatus: AgentStatusRunning},
		{
			name:           "Exited with the program's own code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkExited(3, ExitReasonProcessExited, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(3), expectedReason: ExitReasonProcessExited, expectedExited: true,
		},
		{
			name:           "Exited after a stop",
			act:            func(domain *AgentDomain) { domain.MarkExited(143, ExitReasonStopped, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(143), expectedReason: ExitReasonStopped, expectedExited: true,
		},
		{
			name:           "Interrupted by a restart has no exit code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkInterrupted(now) },
			expectedStatus: AgentStatusExited, expectedReason: ExitReasonInterruptedByRestart, expectedExited: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, codexLaunch, now)
			require.NoError(t, err)
			tt.act(domain)

			assert.Equal(t, tt.expectedExited, domain.IsExited())
			dto := domain.ToDto()
			assert.Equal(t, tt.expectedStatus, dto.Status)
			assert.Equal(t, tt.expectedCode, dto.ExitCode)
			assert.Equal(t, tt.expectedReason, dto.ExitReason)
			if tt.expectedExited {
				require.NotNil(t, dto.ExitedAt)
				assert.Equal(t, now, *dto.ExitedAt)
			} else {
				assert.Nil(t, dto.ExitedAt)
			}

			// The record round-trips to the same agent.
			record := domain.ToEntity()
			assert.Equal(t, dto, record.ToDomain().ToDto())
		})
	}
}

func TestAgentDomain_LineageAndProject(t *testing.T) {
	domain, err := NewAgentDomain(StartAgentDto{
		ProjectID: "shop", ParentAgentID: "r1", SpawnDepth: 1, Role: "coder", Task: "review it",
		WorkingDirectory: "/work/shop", Environment: map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"},
	}, codexLaunch, time.Now())
	require.NoError(t, err)

	domain.AssignProject("p-shop")
	launch := domain.LaunchRequest()
	record := domain.ToEntity()
	restored := record.ToDomain().ToDto()

	assert.Equal(t, LaunchDto{
		AgentID: record.ID, ProjectID: "p-shop", SpawnDepth: 1, Program: agentprogram.AgentProgramCodex, Model: "gpt-5.5",
		PermissionLevel: agentprogram.PermissionLevelApproveEdits, Task: "review it", Arguments: []string{"--search"}, WorkingDirectory: "/work/shop",
		Environment: map[string]string{"CLAUDE_CONFIG_DIR": "/agent/config"},
	}, launch)
	assert.Equal(t, "p-shop", record.ProjectID)
	assert.Equal(t, "r1", restored.ParentAgentID)
	assert.Equal(t, 1, restored.SpawnDepth)
	assert.Equal(t, "coder", restored.Role)
	assert.Equal(t, "gpt-5.5", restored.Model)
	assert.Equal(t, agentprogram.PermissionLevelApproveEdits, restored.PermissionLevel)
	assert.Equal(t, "review it", record.Task)
}

func TestAgentDomain_GuardrailStates(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	newAgent := func(t *testing.T) *AgentDomain {
		agent, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, codexLaunch, now)
		require.NoError(t, err)
		return agent
	}
	t.Run("An agent waits, runs, freezes and thaws", func(t *testing.T) {
		agent := newAgent(t)
		assert.Equal(t, "p1", agent.ProjectID())

		agent.MarkQueued(now)
		assert.True(t, agent.IsQueued())
		assert.Equal(t, &now, agent.ToEntity().QueuedAt)
		agent.MarkRunning()
		assert.False(t, agent.IsQueued())
		assert.Nil(t, agent.ToEntity().QueuedAt)
		agent.MarkFrozen()
		assert.True(t, agent.IsFrozen())
		agent.MarkThawed()
		assert.False(t, agent.IsFrozen())
		assert.Equal(t, AgentStatusRunning, agent.ToDto().Status)
	})
	t.Run("A waiting agent that is stopped ended without ever running", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued(now)

		agent.MarkStoppedWhileQueued(now)

		dto := agent.ToDto()
		assert.Equal(t, AgentStatusExited, dto.Status)
		assert.Equal(t, ExitReasonStopped, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
		assert.Equal(t, &now, dto.ExitedAt)
		assert.Nil(t, agent.ToEntity().QueuedAt)
	})
	t.Run("A waiting agent whose program cannot start ended as start failed", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued(now)

		agent.MarkStartFailed(now)

		dto := agent.ToDto()
		assert.Equal(t, ExitReasonStartFailed, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
		assert.Nil(t, agent.ToEntity().QueuedAt)
	})
}

func TestAgentDomain_WorksIn(t *testing.T) {
	tests := []struct {
		name             string
		workingDirectory string
		folder           string
		expected         bool
	}{
		{name: "Success: the folder itself", workingDirectory: "/repo/.worktrees/wt-1", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Success: the folder written with a trailing separator", workingDirectory: "/repo/.worktrees/wt-1/", folder: "/repo/.worktrees/wt-1/", expected: true},
		{name: "Success: a folder inside it", workingDirectory: "/repo/.worktrees/wt-1/src/deep", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Fail: the parent folder is not inside", workingDirectory: "/repo", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Fail: a sibling sharing the name's start is not inside", workingDirectory: "/repo/.worktrees/wt-10", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Success: everything is inside the root folder", workingDirectory: "/anywhere", folder: "/", expected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := (&Agent{WorkingDirectory: tt.workingDirectory}).ToDomain()

			assert.Equal(t, tt.expected, domain.WorksIn(tt.folder))
		})
	}
}

func TestAgentDomain_Resumable(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		record   Agent
		expected bool
	}{
		{name: "resumable after restart on Claude Code", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "exited", ExitReason: "interrupted_by_restart", ProgramSessionID: "sess-1"}, expected: true},
		{name: "resumable after daemon stop on Claude Code", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "exited", ExitReason: "daemon_stopped", ProgramSessionID: "sess-1"}, expected: true},
		{name: "not resumable when Developer stopped it", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "exited", ExitReason: "stopped", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when process ended on its own", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "exited", ExitReason: "process_exited", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when start failed", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "exited", ExitReason: "start_failed", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when still running", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "running", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when queued", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "queued", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when frozen", record: Agent{ID: "a1", Name: "lead", Program: "claude-code", Status: "frozen", ProgramSessionID: "sess-1"}, expected: false},
		{name: "resumable when Junie reported its session", record: Agent{ID: "a1", Name: "rev", Program: "junie", Status: "exited", ExitReason: "daemon_stopped", ProgramSessionID: "session-261213-203444-nthi"}, expected: true},
		{name: "not resumable when program is unsupported", record: Agent{ID: "a1", Name: "old", Command: "/bin/bash", Status: "exited", ExitReason: "interrupted_by_restart", ProgramSessionID: "sess-1"}, expected: false},
		{name: "not resumable when ProgramSessionID is empty (old record)", record: Agent{ID: "a1", Name: "old", Program: "claude-code", Status: "exited", ExitReason: "interrupted_by_restart"}, expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := tt.record.ToDomain()
			assert.Equal(t, tt.expected, domain.IsResumable())
			assert.Equal(t, tt.expected, domain.ToDto().Resumable)
		})
	}

	t.Run("FixProgramSession records once and never changes", func(t *testing.T) {
		domain, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, codexLaunch, now)
		require.NoError(t, err)
		domain.FixProgramSession("")
		assert.Empty(t, domain.ToEntity().ProgramSessionID)
		domain.FixProgramSession("sess-first")
		domain.FixProgramSession("sess-second")
		assert.Equal(t, "sess-first", domain.ToEntity().ProgramSessionID)
	})

	t.Run("Resume transitions a resumable agent to starting, clears exit fields and sets LaunchRequest Resume", func(t *testing.T) {
		code := 143
		domain := (&Agent{
			ID: "a1", ProjectID: "p1", Name: "lead", WorkingDirectory: "/work/shop",
			Program: "claude-code", PermissionLevel: "auto", Status: "exited",
			ExitCode: &code, ExitReason: "daemon_stopped", ExitedAt: &now,
			ProgramSessionID: "sess-1", Task: "initial task",
		}).ToDomain()

		err := domain.Resume()

		require.NoError(t, err)
		dto := domain.ToDto()
		assert.Equal(t, AgentStatusStarting, dto.Status)
		assert.Nil(t, dto.ExitCode)
		assert.Empty(t, dto.ExitReason)
		assert.Nil(t, dto.ExitedAt)
		assert.False(t, dto.Resumable)
		launch := domain.LaunchRequest()
		assert.True(t, launch.Resume)
		assert.Equal(t, "sess-1", launch.ProgramSessionID)
		assert.Equal(t, DefaultTerminalSize, domain.ProcessSpecWith(LaunchAdditionsDto{}).Size)
	})

	t.Run("Resume refuses a non-resumable agent naming it", func(t *testing.T) {
		domain := (&Agent{ID: "a1", Name: "rev", Program: "junie", Status: "exited", ExitReason: "daemon_stopped"}).ToDomain()

		err := domain.Resume()

		assert.ErrorIs(t, err, ErrAgentNotResumable)
		assert.EqualError(t, err, "agent rev cannot be resumed")
	})

	t.Run("IsActive distinguishes active statuses from exited", func(t *testing.T) {
		for _, status := range []AgentStatus{AgentStatusQueued, AgentStatusStarting, AgentStatusRunning, AgentStatusFrozen} {
			assert.True(t, (&Agent{Status: string(status)}).ToDomain().IsActive(), "%s", status)
		}
		assert.False(t, (&Agent{Status: string(AgentStatusExited)}).ToDomain().IsActive())
	})

	t.Run("NotResumableReason names the program or missing conversation", func(t *testing.T) {
		old := (&Agent{ID: "a2", Program: "claude-code", Status: "exited", ExitReason: "interrupted_by_restart"}).ToDomain()
		unsupported := (&Agent{ID: "a3", Command: "/bin/bash", Status: "exited", ExitReason: "interrupted_by_restart"}).ToDomain()
		resumable := (&Agent{ID: "a4", Program: "claude-code", Status: "exited", ExitReason: "daemon_stopped", ProgramSessionID: "sess-1"}).ToDomain()

		assert.Equal(t, "no conversation was recorded", old.NotResumableReason())
		assert.Equal(t, "bash cannot be resumed", unsupported.NotResumableReason())
		assert.Empty(t, resumable.NotResumableReason())
	})

	t.Run("Queued agent with a ProgramSessionID still launches with Resume true", func(t *testing.T) {
		queuedResume := (&Agent{ID: "a1", Program: "claude-code", Status: "queued", ProgramSessionID: "sess-1"}).ToDomain()
		queuedFresh := (&Agent{ID: "a2", Program: "claude-code", Status: "queued"}).ToDomain()

		assert.True(t, queuedResume.LaunchRequest().Resume)
		assert.False(t, queuedFresh.LaunchRequest().Resume)
	})

	t.Run("CompareResumeOrder puts parents before Sub-agents, then oldest first, then by id", func(t *testing.T) {
		t1 := now
		t2 := now.Add(time.Second)
		parentEarly := (&Agent{ID: "a", SpawnDepth: 0, CreatedAt: t1}).ToDomain()
		parentLate := (&Agent{ID: "b", SpawnDepth: 0, CreatedAt: t2}).ToDomain()
		child := (&Agent{ID: "0", SpawnDepth: 1, CreatedAt: t1}).ToDomain()
		sameTimeA := (&Agent{ID: "a", SpawnDepth: 1, CreatedAt: t2}).ToDomain()
		sameTimeB := (&Agent{ID: "b", SpawnDepth: 1, CreatedAt: t2}).ToDomain()

		assert.Negative(t, parentEarly.CompareResumeOrder(parentLate))
		assert.Negative(t, parentLate.CompareResumeOrder(child))
		assert.Negative(t, sameTimeA.CompareResumeOrder(sameTimeB))
	})

	t.Run("CompareQueueOrder orders by QueuedAt, falling back to CreatedAt then id", func(t *testing.T) {
		day1 := now
		day2 := now.Add(24 * time.Hour)
		qFirst := day2.Add(time.Second)
		qSecond := day2.Add(2 * time.Second)
		newerSpawnedFirst := (&Agent{ID: "y", CreatedAt: day2, QueuedAt: &qFirst}).ToDomain()
		olderResumedSecond := (&Agent{ID: "x", CreatedAt: day1, QueuedAt: &qSecond}).ToDomain()
		legacyWithoutQueuedAt := (&Agent{ID: "old", CreatedAt: day1}).ToDomain()

		assert.Negative(t, newerSpawnedFirst.CompareQueueOrder(olderResumedSecond))
		assert.Negative(t, legacyWithoutQueuedAt.CompareQueueOrder(newerSpawnedFirst))
	})
}

func TestNewProgramSessionIDVo(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		expectedError error
	}{
		{name: "Success: UUID", raw: "0f8fad5b-d9cb-469f-a165-70867728950e"},
		{name: "Success: OpenCode session id", raw: "ses_01JABCDEFGHJKMNPQRSTVWXYZ0"},
		{name: "Success: single letter", raw: "a"},
		{name: "Success: single digit", raw: "0"},
		{name: "Success: punctuation allowed after first character", raw: "A1.b_2:c-3"},
		{name: "Success: maximum length 128", raw: "a" + strings.Repeat("b", 127)},
		{name: "Fail: empty", raw: "", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: too long 129", raw: "a" + strings.Repeat("b", 128), expectedError: ErrProgramSessionInvalid},
		{name: "Fail: option-like leading dash", raw: "--dangerously-skip-permissions", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: leading dot", raw: ".hidden", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: leading underscore", raw: "_internal", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: leading colon", raw: ":colon", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: space inside", raw: "abc def", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: newline inside", raw: "abc\ndef", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: shell metacharacter", raw: "abc;rm", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: slash inside", raw: "abc/def", expectedError: ErrProgramSessionInvalid},
		{name: "Fail: non-ASCII character", raw: "abcé", expectedError: ErrProgramSessionInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vo, err := NewProgramSessionIDVo(tt.raw)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				assert.EqualError(t, err, "program session id is not valid")
				assert.Empty(t, vo.String())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.raw, vo.String())
		})
	}
}

func TestAgentDomain_AcceptProgramSession(t *testing.T) {
	sessionA, err := NewProgramSessionIDVo("session-A")
	require.NoError(t, err)
	sessionB, err := NewProgramSessionIDVo("session-B")
	require.NoError(t, err)

	tests := []struct {
		name            string
		record          Agent
		reported        ProgramSessionIDVo
		sequence        int64
		lastSequence    int64
		expectedChanged bool
		expectedSession string
	}{
		{
			name:            "Success: newer sequence replaces initial session",
			record:          Agent{ID: "a1", Program: "claude-code", ProgramSessionID: "session-A"},
			reported:        sessionB,
			sequence:        10,
			lastSequence:    0,
			expectedChanged: true,
			expectedSession: "session-B",
		},
		{
			name:            "Success: newer sequence sets session when none was fixed",
			record:          Agent{ID: "a1", Program: "antigravity"},
			reported:        sessionB,
			sequence:        7,
			lastSequence:    0,
			expectedChanged: true,
			expectedSession: "session-B",
		},
		{
			name:            "Success: older sequence is ignored and keeps current session",
			record:          Agent{ID: "a1", Program: "claude-code", ProgramSessionID: "session-B"},
			reported:        sessionA,
			sequence:        5,
			lastSequence:    7,
			expectedChanged: false,
			expectedSession: "session-B",
		},
		{
			name:            "Success: equal sequence is ignored",
			record:          Agent{ID: "a1", Program: "claude-code", ProgramSessionID: "session-B"},
			reported:        sessionA,
			sequence:        7,
			lastSequence:    7,
			expectedChanged: false,
			expectedSession: "session-B",
		},
		{
			name:            "Success: same session with newer sequence changes nothing",
			record:          Agent{ID: "a1", Program: "claude-code", ProgramSessionID: "session-B"},
			reported:        sessionB,
			sequence:        12,
			lastSequence:    7,
			expectedChanged: false,
			expectedSession: "session-B",
		},
		{
			name:            "Success: Junie takes a report",
			record:          Agent{ID: "a1", Program: "junie"},
			reported:        sessionB,
			sequence:        10,
			lastSequence:    0,
			expectedChanged: true,
			expectedSession: "session-B",
		},
		{
			name:            "Success: unsupported program ignores report",
			record:          Agent{ID: "a1", Command: "/bin/bash"},
			reported:        sessionB,
			sequence:        10,
			lastSequence:    0,
			expectedChanged: false,
			expectedSession: "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := tt.record.ToDomain()

			changed := domain.AcceptProgramSession(tt.reported, tt.sequence, tt.lastSequence)

			assert.Equal(t, tt.expectedChanged, changed)
			assert.Equal(t, tt.expectedSession, domain.ToEntity().ProgramSessionID)
			assert.Equal(t, tt.expectedSession, domain.LaunchRequest().ProgramSessionID)
		})
	}
}

// TestAgentDomain_CheckHookOrigin_SecondProcess is about programs whose hooks are not started by the process Cajex
// started: OpenCode has a server below its UI, and a hosted Codex one beside it. The ancestors are nearest first, and 100
// is always the agent's process.
func TestAgentDomain_CheckHookOrigin_SecondProcess(t *testing.T) {
	const (
		host, openCode, codex, node = "/opt/cajex", "/opt/bin/opencode", "/opt/bin/codex", "/usr/bin/node"
	)
	tests := []struct {
		name      string
		program   string
		hosted    bool
		ancestors []string
		accepted  bool
	}{
		{name: "OpenCode's own server", program: "opencode", ancestors: []string{openCode, openCode}, accepted: true},
		{name: "a shell of OpenCode's own server", program: "opencode", ancestors: []string{"/bin/sh", openCode, openCode}, accepted: true},
		{name: "OpenCode's UI itself", program: "opencode", ancestors: []string{"/bin/sh", openCode}, accepted: true},
		{name: "an OpenCode started from the agent's shell", program: "opencode", ancestors: []string{openCode, "/bin/sh", openCode, openCode}},
		{name: "the server of an OpenCode started from the agent's shell", program: "opencode", ancestors: []string{openCode, openCode, "/bin/sh", openCode, openCode}},
		{name: "an OpenCode started directly by the server", program: "opencode", ancestors: []string{openCode, openCode, openCode}},
		{name: "an OpenCode behind another program", program: "opencode", ancestors: []string{openCode, "/usr/bin/env", openCode}},
		{name: "a process nobody can name below OpenCode's server", program: "opencode", ancestors: []string{"/bin/sh", "", openCode, openCode}},
		{name: "Codex's server below the host", program: "codex", hosted: true, ancestors: []string{codex, host}, accepted: true},
		{name: "a shell of Codex's server", program: "codex", hosted: true, ancestors: []string{"/bin/sh", codex, host}, accepted: true},
		{name: "Codex's server started through its script", program: "codex", hosted: true, ancestors: []string{"/bin/sh", "/lib/codex-aarch64-apple-darwin", node, host}, accepted: true},
		{name: "a Codex started from the agent's shell", program: "codex", hosted: true, ancestors: []string{codex, "/bin/sh", codex, host}},
		{name: "a Codex of another build started from the agent's shell", program: "codex", hosted: true, ancestors: []string{"/lib/codex-aarch64-apple-darwin", "/bin/sh", codex, host}},
		{name: "a script started from the agent's shell of a Codex that is one itself", program: "codex", hosted: true, ancestors: []string{node, "/bin/sh", codex, node, host}},
		{name: "a process nobody can name below Codex", program: "codex", hosted: true, ancestors: []string{"", codex, host}},
		{name: "something else directly below the host", program: "codex", hosted: true, ancestors: []string{"/bin/sh", host}},
		{name: "a script alone below the host", program: "codex", hosted: true, ancestors: []string{node, host}},
		{name: "nothing below the host", program: "codex", hosted: true, ancestors: []string{host}},
		{name: "a program without a second process has none", program: "codex", ancestors: []string{codex, codex}},
		{name: "nor has Claude Code", program: "claude-code", ancestors: []string{"/opt/bin/claude", "/opt/bin/claude"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ancestors := []authorization.ProcessAncestorVo{}
			for index, executable := range tt.ancestors {
				ancestors = append(ancestors, authorization.ProcessAncestorVo{ProcessID: 100 + len(tt.ancestors) - 1 - index, Executable: executable})
			}
			domain := (&Agent{ID: "a1", Program: tt.program}).ToDomain()
			domain.RecordHost(tt.hosted)

			err := domain.CheckHookOrigin(HookOriginVo{Protocol: tt.program, FromAgentWork: true, Ancestors: ancestors}, 100)

			if tt.accepted {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrReportOriginNotProgram)
			}
		})
	}
}

func TestAgentDomain_CheckHookOrigin(t *testing.T) {
	tests := []struct {
		name          string
		program       string
		agentPID      int
		origin        HookOriginVo
		expectedError error
	}{
		{
			name:     "Success: direct hook child of the agent's own program",
			program:  "antigravity",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 101, Executable: "/bin/sh"},
					{ProcessID: 100, Executable: "/opt/bin/agy"},
				},
			},
		},
		{
			name:     "Success: caller is the agent process itself",
			program:  "antigravity",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:        "antigravity",
				FromAgentWork:   true,
				CallerProcessID: 100,
			},
		},
		{
			name:     "Success: external caller with matching protocol",
			program:  "claude-code",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "claude-code",
				FromAgentWork: false,
			},
		},
		{
			name:     "Success: external caller with empty protocol (direct RPC)",
			program:  "claude-code",
			agentPID: 100,
			origin: HookOriginVo{
				FromAgentWork: false,
			},
		},
		{
			name:     "Fail: wrong protocol from inside agent work (Antigravity hook under Claude Code)",
			program:  "claude-code",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 120, Executable: "/opt/bin/agy"},
					{ProcessID: 100, Executable: "/opt/bin/claude"},
				},
			},
			expectedError: ErrReportOriginNotProgram,
		},
		{
			name:     "Fail: wrong protocol from outside agent work",
			program:  "claude-code",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: false,
			},
			expectedError: ErrReportOriginNotProgram,
		},
		{
			name:     "Fail: empty protocol from inside agent work",
			program:  "claude-code",
			agentPID: 100,
			origin: HookOriginVo{
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 100, Executable: "/opt/bin/claude"},
				},
			},
			expectedError: ErrReportOriginNotProgram,
		},
		{
			name:     "Fail: nested copy of the same program is nearer than the agent's own program",
			program:  "antigravity",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 121, Executable: "/bin/sh"},
					{ProcessID: 120, Executable: "/opt/bin/agy"},
					{ProcessID: 110, Executable: "/bin/sh"},
					{ProcessID: 100, Executable: "/opt/bin/agy"},
				},
			},
			expectedError: ErrReportOriginNotProgram,
		},
		{
			name:     "Fail: agent pid missing from ancestors (orphaned child in agent session)",
			program:  "antigravity",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 120, Executable: "/opt/bin/agy"},
				},
			},
			expectedError: ErrReportOriginNotProgram,
		},
		{
			name:     "Fail: agent pid executable unknown (fail closed)",
			program:  "antigravity",
			agentPID: 100,
			origin: HookOriginVo{
				Protocol:      "antigravity",
				FromAgentWork: true,
				Ancestors: []authorization.ProcessAncestorVo{
					{ProcessID: 100, Executable: ""},
				},
			},
			expectedError: ErrReportOriginNotProgram,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := (&Agent{ID: "a1", Program: tt.program}).ToDomain()

			err := domain.CheckHookOrigin(tt.origin, tt.agentPID)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				assert.EqualError(t, err, "the report does not come from the agent's own program")
				return
			}
			assert.NoError(t, err)
		})
	}
}
