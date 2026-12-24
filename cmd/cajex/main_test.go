package main

import (
	"bytes"
	"os"
	"os/user"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runCajexEnvironment makes the test program behave as cajex itself, so `cajex daemon start` can start this program as
// the Daemon (it starts the running program with "daemon serve").
const runCajexEnvironment = "CAJEX_TEST_RUN_CAJEX"

func TestMain(m *testing.M) {
	if os.Getenv(runCajexEnvironment) == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	if folder := os.Getenv(codexStandInFolder); folder != "" {
		os.Exit(runCodexStandIn(folder, os.Args[1:]))
	}
	os.Exit(m.Run())
}

func TestRun(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		expectedCode   int
		expectedStdout string
		expectedStderr []string
	}{
		{name: "tui with a bad flag is a usage error", args: []string{"tui", "--nope"}, expectedCode: 2, expectedStderr: []string{"nope"}},
		{name: "attach without an agent shows its usage", args: []string{"attach"}, expectedCode: 2, expectedStderr: []string{"usage: cajex attach"}},
		{name: "unknown command shows the command list", args: []string{"frobnicate"}, expectedCode: 2, expectedStderr: []string{"daemon", "tui", "attach", "mcp", "inbox", "orchestrator"}},
		{name: "no command shows the command list", args: nil, expectedCode: 2, expectedStderr: []string{"daemon", "tui", "attach", "mcp"}},
		{name: "freeze without a target shows its usage", args: []string{"freeze"}, expectedCode: 2, expectedStderr: []string{"usage: cajex freeze"}},
		{name: "thaw without a target shows its usage", args: []string{"thaw"}, expectedCode: 2, expectedStderr: []string{"usage: cajex freeze"}},
		{name: "messages without a project shows its usage", args: []string{"messages"}, expectedCode: 2, expectedStderr: []string{"usage: cajex messages"}},
		{name: "the command list names the guardrail commands", args: nil, expectedCode: 2, expectedStderr: []string{"freeze    freeze agents (kill switch)", "thaw      resume frozen agents", "messages  list a project's agent messages"}},
		{name: "version prints the program version", args: []string{"version"}, expectedCode: 0, expectedStdout: "cajex " + version + "\n"},
		{name: "daemon without an action shows its usage", args: []string{"daemon"}, expectedCode: 2, expectedStderr: []string{"usage: cajex daemon <start|stop> [flags]", "start", "stop"}},
		{name: "the old foreground daemon form shows the daemon usage", args: []string{"daemon", "--home", "/nowhere"}, expectedCode: 2, expectedStderr: []string{"usage: cajex daemon <start|stop> [flags]"}},
		{name: "daemon start with a bad setting is a usage error naming it", args: []string{"daemon", "start", "--home", "/nowhere", "--project-concurrency=-1"}, expectedCode: 2, expectedStderr: []string{`cajex daemon: invalid project concurrency "-1"`}},
		{name: "daemon start with an unknown flag is a usage error", args: []string{"daemon", "start", "--nope"}, expectedCode: 2, expectedStderr: []string{"nope"}},
		{name: "daemon stop with an unknown flag is a usage error", args: []string{"daemon", "stop", "--nope"}, expectedCode: 2, expectedStderr: []string{"nope"}},
		{name: "the command list describes starting and stopping the daemon", args: nil, expectedCode: 2, expectedStderr: []string{"daemon    start or stop the Cajex daemon"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(tt.args, &stdout, &stderr)

			assert.Equal(t, tt.expectedCode, code)
			assert.Equal(t, tt.expectedStdout, stdout.String())
			for _, fragment := range tt.expectedStderr {
				assert.Contains(t, stderr.String(), fragment)
			}
		})
	}
}

func TestUserHomeFolder(t *testing.T) {
	account, err := user.Current()
	require.NoError(t, err)
	tests := []struct {
		name     string
		home     string
		expected string
	}{
		{name: "Success: $HOME is the home folder", home: "/somewhere/else", expected: "/somewhere/else"},
		{name: "Success: without $HOME the account's home folder is used", home: "", expected: account.HomeDir},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", tt.home)

			home, err := userHomeFolder()

			require.NoError(t, err)
			assert.Equal(t, tt.expected, home)
		})
	}
}
