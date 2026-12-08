package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		expectedCode   int
		expectedStdout string
		expectedStderr []string
	}{
		{name: "tui is not implemented", args: []string{"tui"}, expectedCode: 1, expectedStderr: []string{"tui: not implemented yet"}},
		{name: "attach without an agent shows its usage", args: []string{"attach"}, expectedCode: 2, expectedStderr: []string{"usage: cajex attach"}},
		{name: "mcp is not implemented", args: []string{"mcp"}, expectedCode: 1, expectedStderr: []string{"mcp: not implemented yet"}},
		{name: "unknown command shows the command list", args: []string{"frobnicate"}, expectedCode: 2, expectedStderr: []string{"daemon", "tui", "attach", "mcp"}},
		{name: "no command shows the command list", args: nil, expectedCode: 2, expectedStderr: []string{"daemon", "tui", "attach", "mcp"}},
		{name: "version prints the program version", args: []string{"version"}, expectedCode: 0, expectedStdout: "cajex dev\n"},
		{name: "daemon with a bad flag is a usage error", args: []string{"daemon", "--nope"}, expectedCode: 2, expectedStderr: []string{"nope"}},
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
