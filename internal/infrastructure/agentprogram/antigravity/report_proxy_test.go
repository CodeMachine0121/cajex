package antigravity

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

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
		{name: "the id of each line, not its name", answer: "model-a\tModel A (High)\nmodel-b\tModel B\n", expected: []string{"model-a", "model-b"}},
		{name: "other lines are passed over", answer: "Fetching available models...\nmodel-a\tModel A\n", expected: []string{"model-a"}},
		{name: "a form that is not known", answer: "Please sign in\n", expectedError: reportcommand.ErrNotUnderstood},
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

func TestReportProxy_Allowance(t *testing.T) {
	proxy := NewReportProxy(reportcommand.NewReportCommand(t.TempDir()))
	program, answerFile := reportingProgram(t, "usage --json")
	reset := time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name          string
		answer        string
		expected      agentprogram.AllowanceVo
		expectedError error
	}{
		{
			name: "every limit of every group",
			answer: `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
				{"name":"Gemini Models","buckets":[
					{"id":"w","name":"Weekly Limit Remaining","remaining_fraction":0.22,"reset_time":"2027-01-02T03:04:05Z"},
					{"id":"h","name":"Five Hour Limit Remaining","remaining_fraction":0,"reset_time":"2027-01-02T03:04:05Z"}]},
				{"name":"Other models","buckets":[{"id":"o","name":"Weekly Limit Remaining","remaining_fraction":1}]}]}}}`,
			expected: agentprogram.AllowanceVo{Limits: []agentprogram.AllowanceLimitVo{
				{Group: "Gemini Models", Name: "Weekly Limit Remaining", PercentLeft: 22, ResetsAt: reset},
				{Group: "Gemini Models", Name: "Five Hour Limit Remaining", PercentLeft: 0, ResetsAt: reset},
				{Group: "Other models", Name: "Weekly Limit Remaining", PercentLeft: 100},
			}},
		},
		{
			name:     "a missing share of a limit that resets is nothing left",
			answer:   `{"command":{"data":{"groups":[{"name":"g","buckets":[{"name":"w","reset_time":"2027-01-02T03:04:05Z"}]}]}}}`,
			expected: agentprogram.AllowanceVo{Limits: []agentprogram.AllowanceLimitVo{{Group: "g", Name: "w", ResetsAt: reset}}},
		},
		{name: "a limit without share and reset time", answer: `{"command":{"data":{"groups":[{"name":"g","buckets":[{"name":"w"}]}]}}}`, expectedError: reportcommand.ErrNotUnderstood},
		{name: "a form that is not known", answer: `{"status":"ERROR"}`, expectedError: reportcommand.ErrNotUnderstood},
		{name: "no JSON at all", answer: "Please sign in", expectedError: reportcommand.ErrNotUnderstood},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NoError(t, os.WriteFile(answerFile, []byte(tt.answer), 0o600))

			allowance, err := proxy.Allowance(context.Background(), program)

			require.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected, allowance)
		})
	}

	t.Run("a command that fails says why", func(t *testing.T) {
		require.NoError(t, os.RemoveAll(answerFile))

		_, err := proxy.Allowance(context.Background(), program)

		assert.ErrorContains(t, err, "exit status 1: not signed in")
	})
}
