package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

// startTestDaemon runs a daemon in this process on a fresh home, with the stand-in as Claude Code, and stops it when the
// test ends.
func startTestDaemon(t *testing.T, extraArguments ...string) string {
	t.Helper()
	home := filepath.Join(shortHome(t), "home")
	var stderr lockedBuffer
	exit := make(chan int, 1)
	go func() {
		// Folder trust stays off: a test never changes the Developer's own Claude Code settings.
		exit <- serveDaemon(append(append([]string{"--home", home, "--database", "file::memory:", "--folder-trust", "off"}, standInProgram(t)...), extraArguments...), &stderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	t.Cleanup(func() {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		select {
		case code := <-exit:
			assert.Equal(t, 0, code, stderr.String())
		case <-time.After(10 * time.Second):
			t.Error("daemon did not stop")
		}
	})
	return home
}

// openProject registers a throw-away git repository as project name, opens it and returns its identifier
// (agents may only start for registered, open projects).
func openProject(t *testing.T, home, name string) string {
	t.Helper()
	repository, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, arguments := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "initial"},
	} {
		output, err := exec.Command("git", append([]string{"-C", repository}, arguments...)...).CombinedOutput()
		require.NoError(t, err, string(output))
	}
	for _, arguments := range [][]string{{"add", repository, "--name", name}, {"open", name}} {
		var stdout, stderr lockedBuffer
		require.Equal(t, 0, runProject(append(arguments, "--home", home), &stdout, &stderr), stderr.String())
	}
	var listed, stderr lockedBuffer
	require.Equal(t, 0, runProject([]string{"list", "--home", home}, &listed, &stderr), stderr.String())
	for _, line := range strings.Split(listed.String(), "\n") {
		if fields := strings.Split(line, "\t"); len(fields) > 1 && fields[1] == name {
			return fields[0]
		}
	}
	t.Fatalf("project %s is not listed", name)
	return ""
}

func runAgentCommand(args ...string) (int, string, string) {
	var stdout, stderr lockedBuffer
	code := runAgent(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunAgent_UsageErrors(t *testing.T) {
	tests := []struct {
		name           string
		args           []string
		expectedStderr string
	}{
		{name: "no sub-command", args: nil, expectedStderr: "usage: cajex agent"},
		{name: "unknown sub-command", args: []string{"frobnicate"}, expectedStderr: `unknown action "frobnicate"`},
		{name: "start without project and folder", args: []string{"start", "--", "claude", "sleep", "30"}, expectedStderr: "cajex agent start: --project, --directory and --board are required"},
		{name: "start without a folder", args: []string{"start", "--project", "p1", "--board", "work", "--", "claude", "sleep", "30"}, expectedStderr: "--project, --directory and --board are required"},
		{name: "start without a board", args: []string{"start", "--project", "p1", "--dir", "/work", "--", "claude", "sleep", "30"}, expectedStderr: "--project, --directory and --board are required"},
		{name: "stop without an id", args: []string{"stop"}, expectedStderr: "exactly one agent id is required"},
		{name: "logs without an id", args: []string{"logs"}, expectedStderr: "exactly one agent id is required"},
		{name: "bad flag", args: []string{"list", "--nope"}, expectedStderr: "nope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, stdout, stderr := runAgentCommand(tt.args...)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout)
			assert.Contains(t, stderr, tt.expectedStderr)
		})
	}
}

func TestRunAgent_StartTakesTheFolderByItsNewAndItsOldName(t *testing.T) {
	home, one, other := startTestDaemon(t), t.TempDir(), t.TempDir()
	openProject(t, home, "p1")
	whereAmI := writeTestScript(t, "pwd -P")
	for _, tt := range []struct {
		name     string
		args     []string
		expected string
	}{
		{name: "new", args: []string{"--directory", one}, expected: one},
		{name: "old", args: []string{"--dir", one}, expected: one},
		{name: "both, the new one later", args: []string{"--dir", one, "--directory", other}, expected: other},
		{name: "both, the old one later", args: []string{"--directory", one, "--dir", other}, expected: other},
	} {
		t.Run(tt.name, func(t *testing.T) {
			arguments := append([]string{"start", "--home", home, "--project", "p1", "--board", "work"}, tt.args...)
			folder, err := filepath.EvalSymlinks(tt.expected)
			require.NoError(t, err)

			code, started, stderr := runAgentCommand(append(arguments, "--", "claude", "sh", whereAmI)...)
			require.Equal(t, 0, code, stderr)
			_, output, _ := runAgentCommand("logs", "--home", home, strings.TrimSpace(started))

			assert.Equal(t, folder, strings.TrimSpace(output))
		})
	}
}

func TestRunAgent_WithoutADaemon(t *testing.T) {
	home := filepath.Join(shortHome(t), "nothing")

	code, stdout, stderr := runAgentCommand("list", "--home", home)

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "cajex agent: cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock"))
}

func TestRunAgent_StartListLogsAndStop(t *testing.T) {
	home := startTestDaemon(t)
	folder := t.TempDir()
	openProject(t, home, "p1")
	secondProjectID := openProject(t, home, "p2")

	talkerScript := writeTestScript(t, "echo hello; sleep 1; echo world")
	code, stdout, stderr := runAgentCommand("start", "--home", home, "--project", "p1", "--dir", folder, "--name", "talker", "--board", "work", "--", "claude", "sh", talkerScript)
	require.Equal(t, 0, code, stderr)
	talker := strings.TrimSpace(stdout)
	assert.Len(t, talker, 12)
	assert.NotContains(t, talker, "\n")

	code, stdout, stderr = runAgentCommand("start", "--home", home, "--project", "p2", "--dir", folder, "--board", "work", "--", "claude", "sleep", "30")
	require.Equal(t, 0, code, stderr)
	sleeper := strings.TrimSpace(stdout)

	code, stdout, _ = runAgentCommand("list", "--home", home, "--project", secondProjectID)
	assert.Equal(t, 0, code)
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	require.Len(t, lines, 2)
	assert.Equal(t, []string{"ID", "PROJECT", "NAME", "STATUS", "EXIT", "QUEUE", "BOARD", "PROGRAM", "LEVEL", "MODEL", "NOTE"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{sleeper, secondProjectID, "claude", "running", "-", "-", "work", "claude-code", "auto", "-", "-"}, strings.Fields(lines[1]))
	assert.NotContains(t, stdout, talker)

	code, stdout, stderr = runAgentCommand("logs", "--home", home, talker)
	assert.Equal(t, 0, code, stderr)
	assert.Regexp(t, `hello[\s\S]*world`, stdout)

	code, stdout, stderr = runAgentCommand("stop", "--home", home, sleeper)
	assert.Equal(t, 0, code, stderr)
	assert.Equal(t, []string{sleeper, secondProjectID, "claude", "exited", "143", "-", "work", "claude-code", "auto", "-", "-"}, strings.Fields(stdout))

	code, stdout, _ = runAgentCommand("list", "--home", home)
	assert.Equal(t, 0, code)
	assert.Contains(t, stdout, talker)
	assert.Contains(t, stdout, sleeper)
}

func TestRunAgent_ServerRefusalsAreOneLine(t *testing.T) {
	home := startTestDaemon(t)

	code, stdout, stderr := runAgentCommand("stop", "--home", home, "no-such-agent")

	assert.Equal(t, 1, code)
	assert.Empty(t, stdout)
	assert.Equal(t, "cajex agent: agent not found\n", stderr)
}

func TestServeDaemon_StopsItsAgentsBeforeExiting(t *testing.T) {
	home := filepath.Join(shortHome(t), "home")
	database := filepath.Join(shortHome(t), "cajex.db")
	var stderr lockedBuffer
	exit := make(chan int, 1)
	standIn := standInProgram(t)
	go func() {
		exit <- serveDaemon(append([]string{"--home", home, "--database", database, "--folder-trust", "off"}, standIn...), &stderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	openProject(t, home, "p1")
	code, _, startErr := runAgentCommand("start", "--home", home, "--project", "p1", "--dir", t.TempDir(), "--board", "work", "--", "claude", "sleep", "30")
	require.Equal(t, 0, code, startErr)

	require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
	select {
	case code := <-exit:
		assert.Equal(t, 0, code, stderr.String())
	case <-time.After(10 * time.Second):
		t.Fatal("daemon did not stop")
	}

	second := make(chan int, 1)
	go func() {
		second <- serveDaemon(append([]string{"--home", home, "--database", database, "--folder-trust", "off"}, standIn...), &stderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	t.Cleanup(func() {
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		<-second
	})
	code, stdout, listErr := runAgentCommand("list", "--home", home)
	require.Equal(t, 0, code, listErr)
	assert.Contains(t, stdout, "exited")
	assert.Contains(t, stdout, "143")
	assert.Contains(t, stdout, "resumable")

	// Resume the project via the CLI after opening it.
	var openOut, openErr strings.Builder
	require.Equal(t, 0, runProject([]string{"open", "p1", "--home", home}, &openOut, &openErr), openErr.String())
	fields := strings.Fields(strings.Split(strings.TrimSpace(stdout), "\n")[1])
	agentID := fields[0]
	var resumeOut, resumeErr strings.Builder
	require.Equal(t, 0, runProject([]string{"resume", "p1", "--home", home}, &resumeOut, &resumeErr), resumeErr.String())
	assert.Equal(t, agentID+" claude resumed\n", resumeOut.String())

	// Calling resume again when nothing is resumable prints "no agent to resume".
	var secondOut, secondErr strings.Builder
	require.Equal(t, 0, runProject([]string{"resume", "p1", "--home", home}, &secondOut, &secondErr), secondErr.String())
	assert.Equal(t, "no agent to resume\n", secondOut.String())
}

func TestRunProject_ResumeUsageAndFormatting(t *testing.T) {
	var stdout, stderr strings.Builder
	assert.Equal(t, 2, runProject([]string{"resume"}, &stdout, &stderr))
	assert.Contains(t, stderr.String(), "exactly one project is required")

	stderr.Reset()
	assert.Equal(t, 2, runProject([]string{"resume", "a", "b"}, &stdout, &stderr))
	assert.Contains(t, stderr.String(), "exactly one project is required")

	assert.Equal(t, "no agent to resume\n", formatResumeProjectOutput(nil))
	formatted := formatResumeProjectOutput([]*agentv1.ResumedAgent{
		{Agent: &agentv1.Agent{AgentId: "a1", Name: "lead"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED},
		{Agent: &agentv1.Agent{AgentId: "a2", Name: "coder", QueuePosition: 1}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED},
		{Agent: &agentv1.Agent{AgentId: "a3", Name: "rev"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, Reason: "aider cannot be resumed"},
		{Agent: &agentv1.Agent{AgentId: "a4", Name: "bad"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_FAILED, Reason: "cannot start program"},
	})
	assert.Equal(t, "a1 lead resumed\na2 coder queued #1\na3 rev not resumable: aider cannot be resumed\na4 bad failed: cannot start program\n", formatted)

	sanitized := formatResumeProjectOutput([]*agentv1.ResumedAgent{
		{Agent: &agentv1.Agent{AgentId: "a1", Name: "\x1b]52;c;aGk=\x07evil\x1b[2J"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED},
		{Agent: &agentv1.Agent{AgentId: "a2", Name: "bad\nname"}, Outcome: agentv1.ResumeOutcome_RESUME_OUTCOME_FAILED, Reason: "\x1b[31mboom\x1b[0m\nnext"},
	})
	assert.Equal(t, "a1 evil resumed\na2 bad name failed: boom next\n", sanitized)
	assert.NotContains(t, sanitized, "\x1b")
}

func TestAgentLine(t *testing.T) {
	code := int32(3)
	tests := []struct {
		name     string
		listed   *agentv1.Agent
		expected []string
	}{
		{name: "running has no exit", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", BoardName: "work", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING}, expected: []string{"a", "p", "n", "running", "-", "-", "work", "claude-code", "auto", "-", "-"}},
		{name: "exited shows its code", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", BoardName: "search", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitCode: &code}, expected: []string{"a", "p", "n", "exited", "3", "-", "search", "claude-code", "auto", "-", "-"}},
		{name: "interrupted by a restart", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitReason: agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART}, expected: []string{"a", "p", "n", "exited", "interrupted", "-", "-", "claude-code", "auto", "-", "-"}},
		{name: "daemon stopped and resumable", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitReason: agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED, Resumable: true}, expected: []string{"a", "p", "n", "exited", "daemon", "stopped", "-", "-", "claude-code", "auto", "-", "resumable"}},
		{name: "a program that could not start", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitReason: agentv1.ExitReason_EXIT_REASON_START_FAILED}, expected: []string{"a", "p", "n", "exited", "start", "failed", "-", "-", "claude-code", "auto", "-", "-"}},
		{name: "queued shows its place in line", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_QUEUED, QueuePosition: 2}, expected: []string{"a", "p", "n", "queued", "-", "#2", "-", "claude-code", "auto", "-", "-"}},
		{name: "frozen is named", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_FROZEN}, expected: []string{"a", "p", "n", "frozen", "-", "-", "-", "claude-code", "auto", "-", "-"}},
		{name: "an older Daemon says that an agent gets Turn Reminders with the old name", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", TurnReminder: true, Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING}, expected: []string{"a", "p", "n", "running", "-", "-", "-", "claude-code", "auto", "-", "-"}},
		{name: "a Degraded Agent is noted", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "junie", PermissionLevel: "approve_edits", Model: "sonnet", Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING},
			expected: []string{"a", "p", "n", "running", "-", "-", "-", "junie", "approve_edits", "sonnet", "no", "turn", "reminder"}},
		{name: "an agent that cannot be woken is noted", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "claude-code", PermissionLevel: "auto", ReceivesTurnReminders: true, Wake: "cannot_be_woken", Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING},
			expected: []string{"a", "p", "n", "running", "-", "-", "-", "claude-code", "auto", "-", "cannot", "be", "woken"}},
		{name: "an earlier agent on an unsupported program is noted", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "n", Program: "bash", UnsupportedProgram: true, Status: agentv1.AgentStatus_AGENT_STATUS_EXITED, ExitCode: &code},
			expected: []string{"a", "p", "n", "exited", "3", "-", "-", "bash", "-", "-", "unsupported", "program"}},
		{name: "terminal escape sequences in agent name and model are stripped", listed: &agentv1.Agent{AgentId: "a", ProjectId: "p", Name: "\x1b]52;c;aGk=\x07evil\x1b[2J", Program: "claude-code", PermissionLevel: "auto", Model: "\x1b[31mopus\x1b[0m", ReceivesTurnReminders: true, Status: agentv1.AgentStatus_AGENT_STATUS_RUNNING},
			expected: []string{"a", "p", "evil", "running", "-", "-", "-", "claude-code", "auto", "opus", "-"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, strings.Fields(agentLine(tt.listed)))
		})
	}
}

func TestRunAgent_StartChoosesTheAgentProgram(t *testing.T) {
	home := startTestDaemon(t)
	projectID := openProject(t, home, "p1")
	folder := t.TempDir()

	code, stdout, stderr := runAgentCommand("start", "--home", home, "--project", "p1", "--dir", folder, "--permission-level", "approve_everything", "--board", "work", "--", "claude-code", "sleep", "30")
	require.Equal(t, 0, code, stderr)
	started := strings.TrimSpace(stdout)
	refusedCode, _, refused := runAgentCommand("start", "--home", home, "--project", "p1", "--dir", folder, "--board", "work", "--", "sh", "-c", "sleep 30")
	_, listed, _ := runAgentCommand("list", "--home", home, "--project", projectID)

	assert.Equal(t, 1, refusedCode)
	assert.Equal(t, "cajex agent: not a supported agent program; open a Terminal for that\n", refused)
	lines := strings.Split(strings.TrimSpace(listed), "\n")
	require.Len(t, lines, 2, "the refused start created nothing")
	assert.Equal(t, []string{started, projectID}, strings.Fields(lines[1])[:2])
	assert.Equal(t, []string{"claude-code", "approve_everything", "-", "-"}, strings.Fields(lines[1])[7:])
}
