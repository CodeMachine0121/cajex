package codex

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestCodexWakeProxy_Wake(t *testing.T) {
	folder := t.TempDir()
	calls, program := filepath.Join(folder, "calls"), filepath.Join(folder, "codex")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s|' \"$CODEX_HOME\" \"$@\" > '"+calls+"'\n[ \"$CODEX_HOME\" != broken ] || { echo 'no such thread' >&2; exit 1; }\n"), 0o700)) // #nosec G306 -- test executable
	wake := func(sessionID, codexHome string) error {
		return NewCodexWakeProxy(reportcommand.NewReportCommand(folder), "/home/.cajex/agents").Wake(context.Background(), orchestrator.WakeAgentDto{
			AgentID: "a1", Text: "nudge", Program: agent.RunningProgramDto{Executable: program, ProgramSessionID: sessionID, Environment: map[string]string{"CODEX_HOME": codexHome}},
		})
	}

	require.NoError(t, wake("s1", "/own"))
	recorded, err := os.ReadFile(calls) // #nosec G304 -- the test's own file
	require.NoError(t, err)
	assert.Equal(t, "/own|queue|--thread|s1|--message|nudge|--remote|unix:///home/.cajex/agents/a1/codex.sock|", string(recorded))

	assert.ErrorContains(t, wake("s1", "broken"), "no such thread (see /home/.cajex/agents/a1/codex-server.log)")
	assert.ErrorIs(t, wake("", ""), orchestrator.ErrNoConversation)
	assert.ErrorIs(t, wake("--last", ""), orchestrator.ErrNoConversation, "never read as an option")
}
