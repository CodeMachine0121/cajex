package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runBoardCommand(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := runBoard(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunBoard_UsageErrors(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		expectedStderr string
	}{
		{name: "no sub-command", args: nil, expectedStderr: "usage: cajex board"},
		{name: "unknown sub-command", args: []string{"rename"}, expectedStderr: `unknown command "rename"`},
		{name: "open without a name", args: []string{"open", "--project", "shop"}, expectedStderr: "usage: cajex board"},
		{name: "close without a name", args: []string{"close", "--project", "shop"}, expectedStderr: "usage: cajex board"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runBoardCommand(tt.args...)
			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tt.expectedStderr)
		})
	}
}

func TestRunBoard_LifecycleAndAgentBoard(t *testing.T) {
	home := startTestDaemon(t)
	folder := t.TempDir()
	openProject(t, home, "shop")

	code, stdout, stderr := runBoardCommand("list", "--home", home, "--project", "shop")
	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout, "a Project starts with no Board")

	code, stdout, stderr = runBoardCommand("open", "--home", home, "--project", "shop", "release")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "opened release\n", stdout)

	code, stdout, stderr = runBoardCommand("list", "--home", home, "--project", "shop")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "release\n", stdout)

	// Opening a duplicate name is refused.
	code, _, stderr = runBoardCommand("open", "--home", home, "--project", "shop", "Release")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "board name already taken")

	// Start an agent on the release Board and verify cajex agent list shows the BOARD column.
	code, stdout, stderr = runAgentCommand("start", "--home", home, "--project", "shop", "--dir", folder, "--name", "rel-worker", "--board", "release", "--", "claude", "sleep", "30")
	require.Equal(t, 0, code, stderr)
	agentID := strings.TrimSpace(stdout)

	code, stdout, stderr = runAgentCommand("list", "--home", home, "--project", "shop")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "BOARD")
	assert.Contains(t, stdout, "release")
	assert.Contains(t, stdout, agentID)

	// Close the release Board, the only one; the agent record still names "release".
	code, stdout, stderr = runBoardCommand("close", "--home", home, "--project", "shop", "release")
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, "closed release\n", stdout)

	code, stdout, stderr = runBoardCommand("list", "--home", home, "--project", "shop")
	require.Equal(t, 0, code, stderr)
	assert.Empty(t, stdout, "every Board may be closed")

	code, stdout, stderr = runAgentCommand("list", "--home", home, "--project", "shop")
	require.Equal(t, 0, code, stderr)
	assert.Contains(t, stdout, "release")
	assert.Contains(t, stdout, "exited")

	// There is no Main Board to close.
	code, _, stderr = runBoardCommand("close", "--home", home, "--project", "shop", "Main")
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "board not found")
}
