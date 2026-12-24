package reportcommand

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReportCommand_Output(t *testing.T) {
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Setenv("CAJEX_AGENT_TOKEN", "secret-token")
	t.Setenv("CAJEX_REPORT_TEST", "kept")
	tests := []struct {
		name          string
		commands      string
		expected      string
		expectedError string
	}{
		{name: "prints its answer; its complaints are not part of it", commands: `echo loading >&2; printf 'a\nb\n'`, expected: "a\nb\n"},
		{name: "gets its arguments as they are", commands: `printf '%s|' "$@"`, expected: "debug|a b; echo x|"},
		{name: "never sees an Agent Token, but the rest of the environment", commands: `printf '%s,%s' "$CAJEX_AGENT_TOKEN" "$CAJEX_REPORT_TEST"`, expected: ",kept"},
		{name: "runs in the folder given", commands: `pwd -P`, expected: folder + "\n"},
		{name: "a failure repeats the last line of its complaint, without control sequences", commands: `printf 'first\n\033[31mnot signed in\033[0m\n' >&2; exit 3`, expectedError: "exit status 3: not signed in"},
		{name: "a failure without a complaint", commands: `exit 4`, expectedError: "exit status 4"},
		{name: "more than one mebibyte is refused", commands: `head -c 1048577 /dev/zero`, expectedError: "its answer is too long"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output, err := NewReportCommand(folder).Output(context.Background(), "/bin/sh", "-c", tt.commands, "program", "debug", "a b; echo x")

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(output))
		})
	}

	t.Run("variables given win over the Daemon's own", func(t *testing.T) {
		command := NewReportCommand(folder).WithEnvironment(map[string]string{"CAJEX_REPORT_TEST": "given"})

		output, err := command.Output(context.Background(), "/bin/sh", "-c", `printf '%s,%s' "$CAJEX_REPORT_TEST" "$CAJEX_AGENT_TOKEN"`)

		require.NoError(t, err)
		assert.Equal(t, "given,", string(output))
	})
	t.Run("a program that is gone cannot be run", func(t *testing.T) {
		_, err := NewReportCommand(folder).Output(context.Background(), filepath.Join(folder, "nothing"))

		assert.ErrorContains(t, err, "cannot run it")
	})
	t.Run("a program that does not answer is ended with everything it started", func(t *testing.T) {
		processIDFile := filepath.Join(t.TempDir(), "helper")
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			for {
				if content, err := os.ReadFile(processIDFile); err == nil && strings.HasSuffix(string(content), "\n") {
					cancel()
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()

		_, err := NewReportCommand(folder).Output(ctx, "/bin/sh", "-c", `sleep 60 & echo $! > "`+processIDFile+`"; wait`)

		assert.ErrorIs(t, err, context.Canceled)
		requireEnded(t, processIDFile)
	})
	t.Run("a helper left behind neither hides the answer nor stays", func(t *testing.T) {
		processIDFile := filepath.Join(t.TempDir(), "helper")

		output, err := NewReportCommand(folder).Output(context.Background(), "/bin/sh", "-c", `sleep 60 & echo $! > "`+processIDFile+`"; echo done`)

		require.NoError(t, err)
		assert.Equal(t, "done\n", string(output))
		requireEnded(t, processIDFile)
	})
}

func TestReportCommand_Version(t *testing.T) {
	program := filepath.Join(t.TempDir(), "program")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\necho \"$1 1.2.3\"\n"), 0o700)) // #nosec G306 -- a program the test runs

	text, err := NewReportCommand(t.TempDir()).Version(context.Background(), program)

	require.NoError(t, err)
	assert.Equal(t, "--version 1.2.3\n", text)
}

// requireEnded waits until the process whose number the file holds is gone.
func requireEnded(t *testing.T, processIDFile string) {
	t.Helper()
	content, err := os.ReadFile(processIDFile) // #nosec G304 -- the test's own file
	require.NoError(t, err)
	processID, err := strconv.Atoi(strings.TrimSpace(string(content)))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return syscall.Kill(processID, 0) != nil }, 5*time.Second, 10*time.Millisecond, "the helper was ended")
}

type answer struct {
	Name string `json:"name"`
}

func TestDecodeObject(t *testing.T) {
	tests := []struct {
		name          string
		answer        string
		expected      answer
		expectedError error
	}{
		{name: "an object", answer: `{"name":"a"}`, expected: answer{Name: "a"}},
		{name: "lines before the object are passed over", answer: "log file: /x\n\n {\"name\":\n\"a\"}\n", expected: answer{Name: "a"}},
		{name: "no object", answer: "usage: program\n", expectedError: ErrNotUnderstood},
		{name: "an object cut short", answer: `{"name":`, expectedError: ErrNotUnderstood},
		{name: "a field of another form", answer: `{"name":[1]}`, expectedError: ErrNotUnderstood},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoded, err := DecodeObject[answer]([]byte(tt.answer))

			require.ErrorIs(t, err, tt.expectedError)
			if tt.expectedError == nil {
				assert.Equal(t, tt.expected, decoded)
			}
		})
	}
}
