package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

func TestAntigravityWakeProxy_Wake(t *testing.T) {
	const secret = "s3cret-token"
	// home is a user's home with the files of three sessions, one of them unreadable; the agent is process 100.
	home := func(t *testing.T, own string) string {
		t.Helper()
		folder := t.TempDir()
		sessions := filepath.Join(folder, ".gemini", "antigravity-cli", "daemon")
		require.NoError(t, os.MkdirAll(sessions, 0o700))
		for name, content := range map[string]string{
			"cli_1.json": `not json`, "cli_2.json": `{"pid":99,"httpPort":7001,"csrfToken":"other-token"}`, "cli_3.json": own,
		} {
			require.NoError(t, os.WriteFile(filepath.Join(sessions, name), []byte(content), 0o600))
		}
		return folder
	}
	connected := `{"pid":100,"httpPort":7002,"csrfToken":"` + secret + `"}`
	tests := []struct {
		name          string
		own           string
		sessionID     string
		script        string
		movedHome     bool
		expected      string
		expectedError string
	}{
		{name: "the text goes to the agent's own session, the token only through the environment", own: connected, sessionID: "c1",
			expected: "http://127.0.0.1:7002|" + secret + "|agentapi|send-message|c1|nudge|"},
		{name: "an agent with a home of its own", own: connected, sessionID: "c1", movedHome: true, expected: "http://127.0.0.1:7002|" + secret + "|agentapi|send-message|c1|nudge|"},
		{name: "a failure never tells the token", own: connected, sessionID: "c1", script: "echo \"bad token $ANTIGRAVITY_CSRF_TOKEN\" >&2; exit 1", expectedError: "exit status 1: bad token <secret>"},
		{name: "nor a part of it, where a long complaint is cut", own: connected, sessionID: "c1", script: "printf '%0195d' 0 >&2; echo \"$ANTIGRAVITY_CSRF_TOKEN\" >&2; exit 1", expectedError: "exit status 1: " + strings.Repeat("0", 195) + "<secr"},
		{name: "no session of the agent's process", own: `{"pid":101,"httpPort":7002,"csrfToken":"x"}`, sessionID: "c1", expectedError: ErrNoConnection.Error()},
		{name: "a session that told no address", own: `{"pid":100,"csrfToken":"x"}`, sessionID: "c1", expectedError: ErrNoConnection.Error()},
		{name: "a session that told no token", own: `{"pid":100,"httpPort":7002}`, sessionID: "c1", expectedError: ErrNoConnection.Error()},
		{name: "no conversation yet", own: connected, expectedError: orchestrator.ErrNoConversation.Error()},
		{name: "a conversation that would be read as an option", own: connected, sessionID: "--help", expectedError: orchestrator.ErrNoConversation.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := t.TempDir()
			calls, program := filepath.Join(folder, "calls"), filepath.Join(folder, "agy")
			require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nprintf '%s|' \"$ANTIGRAVITY_LS_ADDRESS\" \"$ANTIGRAVITY_CSRF_TOKEN\" \"$@\" > '"+calls+"'\n"+tt.script+"\n"), 0o700)) // #nosec G306 -- test executable
			userHome, environment := home(t, tt.own), map[string]string(nil)
			if tt.movedHome {
				userHome, environment = t.TempDir(), map[string]string{"HOME": userHome}
			}

			err := NewAntigravityWakeProxy(reportcommand.NewReportCommand(folder), userHome).Wake(context.Background(), orchestrator.WakeAgentDto{
				AgentID: "a1", Text: "nudge", Program: agent.RunningProgramDto{ProcessID: 100, Executable: program, ProgramSessionID: tt.sessionID, Environment: environment},
			})

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			recorded, err := os.ReadFile(calls) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(recorded))
			assert.NotContains(t, environment, "ANTIGRAVITY_CSRF_TOKEN", "the agent's own environment is left alone")
		})
	}
}
