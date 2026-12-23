package opencode

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
)

// reportingProgram writes a program that prints what the answer file holds (and a log line beside it) when called with
// exactly the arguments given; without an answer file it fails. It returns the program's and the file's place.
func reportingProgram(t *testing.T, arguments string) (place, answerFile string) {
	t.Helper()
	folder := t.TempDir()
	place, answerFile = filepath.Join(folder, "program"), filepath.Join(folder, "answer")
	script := "#!/bin/sh\n[ \"$*\" = '" + arguments + "' ] || { echo \"unknown command $*\" >&2; exit 2; }\necho 'log line' >&2\n" +
		"[ -f '" + answerFile + "' ] || { echo 'not signed in' >&2; exit 1; }\ncat '" + answerFile + "'\n"
	require.NoError(t, os.WriteFile(place, []byte(script), 0o700)) // #nosec G306 -- a program has to be executable
	return place, answerFile
}

func TestReportProxy_Models(t *testing.T) {
	proxy := NewReportProxy(reportcommand.NewReportCommand(t.TempDir()))
	program, answerFile := reportingProgram(t, "models")
	tests := []struct {
		name          string
		answer        string
		expected      []string
		expectedError error
	}{
		{name: "one id per line", answer: "opencode/model-a\nlocal/maker/model-b\n", expected: []string{"opencode/model-a", "local/maker/model-b"}},
		{name: "other lines are passed over", answer: "Preparing things\n\nopencode/model-a\n", expected: []string{"opencode/model-a"}},
		{name: "a form that is not known", answer: "No models found\n", expectedError: reportcommand.ErrNotUnderstood},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(answerFile, []byte(tt.answer), 0o600))

			models, err := proxy.Models(context.Background(), program)

			require.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, models)
		})
	}

	t.Run("a command that fails says why", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(answerFile))

		_, err := proxy.Models(context.Background(), program)

		assert.ErrorContains(t, err, "exit status 1: not signed in")
	})
}

func TestReportProxy_Allowance_IsNotReported(t *testing.T) {
	_, err := NewReportProxy(reportcommand.NewReportCommand(t.TempDir())).Allowance(context.Background(), "/nowhere")

	assert.ErrorIs(t, err, agentprogram.ErrNotReported)
}
