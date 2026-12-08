package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRunProject_Usage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no action", args: []string{}},
		{name: "unknown action", args: []string{"frobnicate"}},
		{name: "missing argument", args: []string{"add"}},
		{name: "extra argument", args: []string{"list", "extra"}},
		{name: "bad flag", args: []string{"list", "--bogus"}},
		{name: "name on a non-add action", args: []string{"open", "shop", "--name", "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runProject(tt.args, &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			for _, action := range []string{"add", "list", "open", "close", "remove"} {
				assert.Contains(t, stderr.String(), action)
			}
		})
	}
}

func TestRunProject_CannotReachDaemon(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := runProject([]string{"list", "--home", t.TempDir()}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "cannot reach the cajex daemon")
}

func TestRun_DispatchesProject(t *testing.T) {
	var stdout, stderr bytes.Buffer

	assert.Equal(t, 2, run([]string{"project"}, &stdout, &stderr))
	assert.Contains(t, stderr.String(), "usage: cajex project")
}
