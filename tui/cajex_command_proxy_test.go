package tui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordingScript is a real executable that appends its arguments and CAJEX_HOME to a file, then runs body.
func recordingScript(t *testing.T, body string) (script, record string) {
	t.Helper()
	directory := t.TempDir()
	script, record = filepath.Join(directory, "cajex"), filepath.Join(directory, "record")
	content := "#!/bin/sh\necho \"$@ home=$CAJEX_HOME\" >> '" + record + "'\n" + body + "\n"
	require.NoError(t, os.WriteFile(script, []byte(content), 0o755))
	return script, record
}

func TestCajexCommandProxy_AttachCommand(t *testing.T) {
	tests := []struct {
		name         string
		home         string
		expectedHome bool
	}{
		{"The home is passed on as CAJEX_HOME", "/tmp/cajex-home", true},
		{"Without a home the environment is untouched", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy := NewCajexCommandProxy("/usr/bin/cajex", tt.home)

			command := proxy.AttachCommand("a1")

			assert.Equal(t, []string{"/usr/bin/cajex", "attach", "a1"}, command.Args)
			if tt.expectedHome {
				assert.Contains(t, command.Env, "CAJEX_HOME="+tt.home)
			} else {
				assert.NotContains(t, command.Env, "CAJEX_HOME=")
			}
		})
	}
}

func TestCajexCommandProxy_Merge(t *testing.T) {
	tests := []struct {
		name            string
		body            string
		expected        MergeResultDto
		expectedProgram bool
	}{
		{"Success reports the message", "echo merged into main", MergeResultDto{Succeeded: true, Message: "merged into main"}, true},
		{"A non-zero exit is a failed merge, not an error", "echo 'conflict in a.txt' >&2\nexit 1", MergeResultDto{Succeeded: false, Message: "conflict in a.txt"}, true},
		{"Multi-line output is joined with spaces", "printf 'one\\ntwo\\n'", MergeResultDto{Succeeded: true, Message: "one two"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script, record := recordingScript(t, tt.body)
			proxy := NewCajexCommandProxy(script, "/tmp/h")

			result, err := proxy.Merge(context.Background(), "wt-1")

			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
			recorded, readErr := os.ReadFile(record)
			require.NoError(t, readErr)
			assert.Equal(t, "worktree merge wt-1 home=/tmp/h\n", string(recorded))
		})
	}

	t.Run("A program that cannot start is an error", func(t *testing.T) {
		proxy := NewCajexCommandProxy(filepath.Join(t.TempDir(), "missing"), "")

		_, err := proxy.Merge(context.Background(), "wt-1")

		assert.Error(t, err)
	})
}
