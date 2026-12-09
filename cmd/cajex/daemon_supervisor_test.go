package main

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExitCodeOf(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		expected int
	}{
		{name: "a process that exits gives its exit code", script: "exit 3", expected: 3},
		{name: "a process that ends cleanly gives zero", script: "exit 0", expected: 0},
		{name: "a process ended by a signal gives 128 plus the signal", script: "kill -TERM $$", expected: 143},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			process := exec.Command("/bin/sh", "-c", tt.script)
			_ = process.Run()

			assert.Equal(t, tt.expected, exitCodeOf(process.ProcessState))
		})
	}
}

// supervisorLinkProbe is set in a child test process that only reports what takeSupervisorLink found on its
// descriptor 3, which the parent test chose.
const supervisorLinkProbe = "CAJEX_TEST_SUPERVISOR_LINK_PROBE"

func TestTakeSupervisorLinkProbe(t *testing.T) {
	if os.Getenv(supervisorLinkProbe) == "" {
		t.Skip("runs only as the child of TestTakeSupervisorLink")
	}
	link := takeSupervisorLink()
	_, marked := os.LookupEnv(supervisedEnvironment)
	fmt.Printf("link=%t marked=%t\n", link != nil, marked)
}

func TestTakeSupervisorLink(t *testing.T) {
	devNull, err := os.Open(os.DevNull)
	require.NoError(t, err)
	t.Cleanup(func() { _ = devNull.Close() })
	pipeReader, pipeWriter, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() { _ = pipeReader.Close(); _ = pipeWriter.Close() })

	tests := []struct {
		name        string
		mark        string
		descriptor3 *os.File
		expected    string
	}{
		{name: "a supervised Daemon takes the inherited pipe and drops the mark", mark: "1", descriptor3: pipeReader, expected: "link=true marked=false"},
		{name: "a mark without an inherited pipe is dropped with the mark", mark: "1", descriptor3: devNull, expected: "link=false marked=false"},
		{name: "a Daemon without the mark has no supervisor, whatever descriptor 3 is", descriptor3: pipeReader, expected: "link=false marked=false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			probe := exec.Command(os.Args[0], "-test.run=^TestTakeSupervisorLinkProbe$", "-test.count=1")
			probe.Env = append(os.Environ(), supervisorLinkProbe+"=1")
			if tt.mark != "" {
				probe.Env = append(probe.Env, supervisedEnvironment+"="+tt.mark)
			}
			probe.ExtraFiles = []*os.File{tt.descriptor3}

			output, err := probe.CombinedOutput()

			require.NoError(t, err, string(output))
			assert.Contains(t, string(output), tt.expected)
		})
	}
}
