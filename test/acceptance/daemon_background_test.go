//go:build acceptance

package acceptance

// Acceptance tests of the Daemon running in the background (.sdd/2026-12-11-daemon-background/PRD.md, US-01 .. US-05).
// Exact texts come from ARCH.md §5. The Daemon is driven only through the cajex binary ("cajex daemon start|stop",
// "cajex tui"), its socket (Health Check, the stop request) and the files in its home.

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

var (
	alreadyRunningLine = regexp.MustCompile(`cajex daemon is already running \(home (.+)\)`)
	stoppedLine        = regexp.MustCompile(`cajex daemon stopped \(home (.+)\)`)
	notRunningLine     = regexp.MustCompile(`cajex daemon is not running \(home (.+)\)`)
	exitedEarlyLine    = regexp.MustCompile(`cajex daemon: the daemon did not start \(exit (-?\d+)\); log (.+)`)
	tuiStartedLine     = regexp.MustCompile(`cajex tui: started the daemon \(pid (\d+), log ([^)]+)\)`)
	tuiExitedEarlyLine = regexp.MustCompile(`cajex tui: the daemon did not start \(exit (-?\d+)\); log (\S+)`)
)

// uiOpened is what the TUI sends its terminal once the UI runs (the cursor is hidden for the full-screen window).
const uiOpened = "\x1b[?25l"

// daemonLogSize is the size from which a start keeps the old log as "daemon.log.1" (PRD US-01: 10 MiB).
const daemonLogSize = 10 << 20

// requireSameFolder checks a folder named in an output is the given folder (temp folders may be named through a
// symlink).
func requireSameFolder(t *testing.T, want, named string) {
	t.Helper()
	wantInfo, err := os.Stat(want)
	require.NoError(t, err)
	namedInfo, err := os.Stat(named)
	require.NoError(t, err, "the output names %q", named)
	assert.True(t, os.SameFile(wantInfo, namedInfo), "the output names %q, not %q", named, want)
}

// answers reports whether a Daemon answers a Health Check on the home's socket.
func answers(home string) bool {
	health := NewClient(NewDaemonHandle(home), healthv1connect.NewHealthServiceClient)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := health.Check(ctx, connect.NewRequest(&healthv1.CheckRequest{}))
	return err == nil
}

// requireNoDaemon checks no Daemon answers for the home.
func requireNoDaemon(t *testing.T, home string) {
	t.Helper()
	assert.False(t, answers(home), "no daemon should answer for %s", home)
}

// adoptStarted takes the Daemon a "cajex daemon start" printed as started, and stops it after the test.
func adoptStarted(t *testing.T, home string, env []string, stdout string) *Daemon {
	t.Helper()
	match := startedLine.FindStringSubmatch(stdout)
	require.NotNil(t, match, "stdout: %q", stdout)
	d := NewDaemonHandle(home)
	d.env = env
	d.PID, _ = strconv.Atoi(match[1])
	t.Cleanup(func() { d.stopOnCleanup(t) })
	return d
}

// unopenableDatabase is a record-store path that cannot be opened: its parent is a regular file.
func unopenableDatabase(t *testing.T) string {
	t.Helper()
	blocker := filepath.Join(NewTempHome(t), "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("not a folder"), 0o600))
	return filepath.Join(blocker, "records", "cajex.db")
}

// requireDaemonOwnError checks the failure output shows the log output of this attempt: the lines after the first
// one are non-empty and come from the home's daemon.log.
func requireDaemonOwnError(t *testing.T, output, home string) {
	t.Helper()
	log, err := os.ReadFile(filepath.Join(home, "daemon.log"))
	require.NoError(t, err, "the daemon writes its output to daemon.log")
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(output, "\r\n", "\n")), "\n")
	require.Greater(t, len(lines), 1, "the failure should show the daemon's own error: %q", output)
	shown := 0
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		shown++
		assert.Contains(t, string(log), line, "a shown line should come from the daemon's log")
	}
	assert.Positive(t, shown, "the failure should show the daemon's own error: %q", output)
}

// terminalStart is "cajex daemon start" run in a terminal of its own: the command leads a new session whose
// controlling terminal is a pseudo terminal, as a terminal window runs a shell command.
type terminalStart struct {
	result  CLIResult
	leader  int
	ttyName string
	master  *os.File
	tty     *os.File
}

func startInTerminal(t *testing.T, env []string, args ...string) *terminalStart {
	t.Helper()
	master, tty, err := pty.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _ = master.Close(); _ = tty.Close() })
	var output bytes.Buffer
	drained := make(chan struct{})
	go func() { _, _ = output.ReadFrom(master); close(drained) }()

	cmd := exec.Command(BinaryPath, append([]string{"daemon", "start"}, args...)...)
	cmd.Env = cleanEnv(env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	require.NoError(t, cmd.Start())
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-finished:
	case <-time.After(daemonStartLimit):
		_ = cmd.Process.Kill()
		t.Fatalf("cajex daemon start did not return within %s", daemonStartLimit)
	}
	// give the reader a moment to drain the last output
	time.Sleep(200 * time.Millisecond)
	return &terminalStart{
		result:  CLIResult{ExitCode: exitCodeOf(waitErr), Stdout: strings.ReplaceAll(readSoFar(&output, drained), "\r\n", "\n")},
		leader:  cmd.Process.Pid,
		ttyName: tty.Name(),
		master:  master,
		tty:     tty,
	}
}

func readSoFar(output *bytes.Buffer, drained chan struct{}) string {
	select {
	case <-drained:
	default:
	}
	return output.String()
}

// hangUp closes the terminal: the command's process group and session are hung up and the terminal goes away.
func (s *terminalStart) hangUp() {
	_ = syscall.Kill(-s.leader, syscall.SIGHUP)
	_ = s.master.Close()
	_ = s.tty.Close()
	_ = syscall.Kill(-s.leader, syscall.SIGKILL)
}

// standardInputOf names what the process has open as its standard input.
func standardInputOf(t *testing.T, pid int) string {
	t.Helper()
	if runtime.GOOS == "linux" {
		target, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/fd/0")
		require.NoError(t, err)
		return target
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof not installed")
	}
	out, _ := exec.Command("lsof", "-a", "-p", strconv.Itoa(pid), "-d", "0", "-Fn").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return strings.TrimPrefix(line, "n")
		}
	}
	return ""
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestDaemonBackground_US01_Start(t *testing.T) {
	t.Run("Start returns once the Daemon answers", func(t *testing.T) {
		home := NewTempHome(t)
		env := isolateClaudeConfig(t, nil)
		StopDaemonOnCleanup(t, home, env)

		res := runCLIWithin(t, daemonStartLimit, env, "daemon", "start", "--home", home, "--database", "file::memory:")

		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		match := startedLine.FindStringSubmatch(res.Stdout)
		require.NotNil(t, match, "stdout: %q", res.Stdout)
		pid, err := strconv.Atoi(match[1])
		require.NoError(t, err)
		assert.Positive(t, pid)
		requireSameFolder(t, home, match[2])
		assert.Equal(t, filepath.Join(match[2], "daemon.log"), match[3])
		adoptStarted(t, home, env, res.Stdout)
		assert.True(t, answers(home), "the daemon answers a health check once start returned")
	})

	t.Run("The Daemon keeps running after the starting command and its terminal are gone", func(t *testing.T) {
		home := NewTempHome(t)
		env := isolateClaudeConfig(t, nil)
		StopDaemonOnCleanup(t, home, env)

		started := startInTerminal(t, env, "--home", home, "--database", "file::memory:")
		require.Equal(t, 0, started.result.ExitCode, "output: %q", started.result.Stdout)
		d := adoptStarted(t, home, env, started.result.Stdout)

		started.hangUp()
		time.Sleep(500 * time.Millisecond)

		assert.False(t, d.Ended(), "the daemon process should still run")
		assert.True(t, answers(home), "the daemon still answers a health check")
	})

	t.Run("The Daemon is detached from the terminal", func(t *testing.T) {
		home := NewTempHome(t)
		env := isolateClaudeConfig(t, nil)
		StopDaemonOnCleanup(t, home, env)

		started := startInTerminal(t, env, "--home", home, "--database", "file::memory:")
		require.Equal(t, 0, started.result.ExitCode, "output: %q", started.result.Stdout)
		d := adoptStarted(t, home, env, started.result.Stdout)

		session, err := unix.Getsid(d.PID)
		require.NoError(t, err)
		assert.Equal(t, d.PID, session, "the daemon leads its own session")
		input := standardInputOf(t, d.PID)
		assert.NotEqual(t, started.ttyName, input, "the daemon's standard input is not the terminal")
		pollUntil(t, 5*time.Second, "the daemon to log", func() bool { return d.Stderr() != "" })
		info, err := os.Stat(filepath.Join(home, "daemon.log"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "daemon.log is for the owner only")
	})

	t.Run("Start accepts every setting the daemon command accepts", func(t *testing.T) {
		database := filepath.Join(NewTempHome(t), "records.db")
		trees := NewTempHome(t)
		cfg := newGuardConfig(
			"--database", database,
			"--background-jobs", "off",
			"--worktree-gc-interval", "10m",
			"--default-program", "claude-code",
			"--program-args", "claude-code=--effort high",
			"--program-models", "claude-code=opus,sonnet",
			"--highest-permission-level", "auto",
			"--folder-trust", "off",
			"--max-spawn-depth", "3",
			"--project-concurrency", "4",
			"--message-rate", "7",
			"--worktree-home", trees,
		)
		cfg.fileDB = true
		g := cfg.start(t)

		pollUntil(t, 5*time.Second, "the guardrail log line", func() bool {
			return strings.Contains(g.daemon.Stderr(), "max_spawn_depth=3 project_concurrency=4 message_rate_per_minute=7")
		})
		_, err := os.Stat(database)
		assert.NoError(t, err, "the record store given with --database is used")

		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		env := agentEnv(g.daemon, r1.Token)
		spawned := RunCLI(t, env, "orchestrator", "spawn", "--name", "reviewer", "--role", "reviewer", "--task", "review it", "--model", "sonnet")
		require.Equal(t, 0, spawned.ExitCode, "stderr: %s", spawned.Stderr)
		fields := strings.Split(strings.TrimSpace(spawned.Stdout), "\t")
		require.GreaterOrEqual(t, len(fields), 3, "stdout: %q", spawned.Stdout)
		arguments := dumpedArguments(t, g.waitDump(t, fields[2]))
		assert.Equal(t, []string{"sonnet"}, fcModelsOf(arguments), "arguments: %v", arguments)
		requireOption(t, arguments, "--effort", "high")
	})

	t.Run("Settings come from the environment as before", func(t *testing.T) {
		home := NewTempHome(t)
		env := isolateClaudeConfig(t, []string{"CAJEX_HOME=" + home, "CAJEX_PROJECT_CONCURRENCY=1"})
		StopDaemonOnCleanup(t, home, env)

		res := runCLIWithin(t, daemonStartLimit, env, "daemon", "start")

		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		d := adoptStarted(t, home, env, res.Stdout)
		assert.True(t, answers(home), "the daemon runs for the home named by CAJEX_HOME")
		pollUntil(t, 5*time.Second, "the guardrail log line", func() bool {
			return strings.Contains(d.Stderr(), "project_concurrency=1 ")
		})
	})

	t.Run("A bad setting is refused before anything starts", func(t *testing.T) {
		home := NewTempHome(t)
		StopDaemonOnCleanup(t, home, nil)

		res := runCLIWithin(t, daemonStartLimit, nil, "daemon", "start", "--home", home, "--database", "file::memory:", "--project-concurrency=-1")

		assert.Equal(t, 2, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		assert.Regexp(t, `project[ -]concurrency`, res.Stderr)
		requireNoDaemon(t, home)
		_, err := os.Lstat(filepath.Join(home, "cajex.sock"))
		assert.True(t, os.IsNotExist(err), "no daemon socket should exist")
	})

	t.Run("A Daemon already running is not started twice", func(t *testing.T) {
		d := StartDaemon(t)

		res := runCLIWithin(t, daemonStartLimit, d.env, "daemon", "start", "--home", d.Home, "--database", "file::memory:")

		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		match := alreadyRunningLine.FindStringSubmatch(res.Stdout)
		require.NotNil(t, match, "stdout: %q", res.Stdout)
		requireSameFolder(t, d.Home, match[1])
		assert.False(t, d.Ended(), "the running daemon is the same process as before")
		assert.True(t, answers(d.Home), "the running daemon keeps serving")
		require.Equal(t, 0, d.Stop(t))
		requireNoDaemon(t, d.Home) // no second daemon was started behind the first
	})

	t.Run("A Daemon that cannot come up is reported", func(t *testing.T) {
		home := NewTempHome(t)
		StopDaemonOnCleanup(t, home, nil)

		res := runCLIWithin(t, daemonStartLimit, nil, "daemon", "start", "--home", home, "--database", unopenableDatabase(t))

		assert.Equal(t, 1, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		match := exitedEarlyLine.FindStringSubmatch(res.Stderr)
		require.NotNil(t, match, "stderr: %q", res.Stderr)
		requireSameFolder(t, filepath.Join(home, "daemon.log"), strings.TrimSpace(match[2]))
		requireDaemonOwnError(t, res.Stderr, home)
		requireNoDaemon(t, home)
	})

	t.Run("A Daemon still stopping keeps its home", func(t *testing.T) {
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home))

		// Hold an unfinished request open: headers promise a body that never arrives.
		held, err := net.Dial("unix", first.SocketPath)
		require.NoError(t, err)
		defer func() { _ = held.Close() }()
		_, err = held.Write([]byte("POST /cajex.health.v1.HealthService/Check HTTP/1.1\r\n" +
			"Host: cajex\r\nContent-Type: application/proto\r\nContent-Length: 10\r\n\r\n"))
		require.NoError(t, err)
		// The server gives no signal when it has read the request, so give it a moment to mark the connection active.
		time.Sleep(300 * time.Millisecond)

		require.NoError(t, syscall.Kill(first.PID, syscall.SIGTERM))
		require.Eventually(t, func() bool {
			conn, dialErr := net.Dial("unix", first.SocketPath)
			if dialErr != nil {
				return true
			}
			_ = conn.Close()
			return false
		}, 3*time.Second, 20*time.Millisecond, "daemon should stop accepting new connections")
		require.False(t, first.Ended(), "the first daemon ended before the unfinished request was released")

		res := runCLIWithin(t, daemonStartLimit, first.env, "daemon", "start", "--home", home, "--database", "file::memory:")

		assert.Equal(t, 1, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		assert.Contains(t, res.Stdout+res.Stderr, "already running")

		_ = held.Close()
		require.True(t, first.waitEnded(10*time.Second), "the first daemon did not end after the request was released")
		requireServing(t, StartDaemon(t, WithHome(home)))
	})

	t.Run("A leftover socket from a crashed Daemon does not block a start", func(t *testing.T) {
		home := NewTempHome(t)
		crashed := StartDaemon(t, WithHome(home))
		crashed.Kill(t)
		_, err := os.Lstat(crashed.SocketPath)
		require.NoError(t, err, "a killed daemon leaves its socket file behind")

		res := runCLIWithin(t, daemonStartLimit, crashed.env, "daemon", "start", "--home", home, "--database", "file::memory:")

		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		adoptStarted(t, home, crashed.env, res.Stdout)
		assert.True(t, answers(home), "the new daemon answers a health check")
	})

	t.Run("The log is kept from growing without bound", func(t *testing.T) {
		home := NewTempHome(t)
		old := bytes.Repeat([]byte("an old log line\n"), daemonLogSize/16)
		require.Len(t, old, daemonLogSize)
		require.NoError(t, os.WriteFile(filepath.Join(home, "daemon.log"), old, 0o600))

		d := StartDaemon(t, WithHome(home))

		kept, err := os.ReadFile(filepath.Join(home, "daemon.log.1"))
		require.NoError(t, err, "the old log is kept as daemon.log.1")
		assert.Equal(t, len(old), len(kept))
		assert.True(t, bytes.Equal(old, kept), "daemon.log.1 is the old log")
		current, err := os.ReadFile(filepath.Join(home, "daemon.log"))
		require.NoError(t, err)
		assert.Less(t, len(current), daemonLogSize, "the daemon writes to a new daemon.log")
		assert.NotContains(t, string(current), "an old log line")
		assert.True(t, answers(d.Home))
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestDaemonBackground_US02_Stop(t *testing.T) {
	t.Run("Stop ends the Daemon gracefully", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		shell := r.openShell(t, "shop", "")
		shellPid := r.shellPid(t, shell.ShellId)
		killGroupOnCleanup(t, shellPid)
		agents := rigOn(t, r.daemon, "")
		a := agents.start(t, shRequest(NewTempHome(t), r.ids["shop"], "echo pid=$$; sleep 300"))
		m := agents.watch(t, a.AgentId).waitMatch(t, regexp.MustCompile(`pid=(\d+)`))
		agentPid, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		killGroupOnCleanup(t, agentPid)

		res := runCLIWithin(t, daemonStopLimit, r.daemon.env, "daemon", "stop", "--home", r.home)

		// "ended" includes being reaped by the system after the exit; allow the reaper a moment.
		assert.True(t, r.daemon.waitEnded(2*time.Second), "the daemon process has ended when stop returns")
		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		match := stoppedLine.FindStringSubmatch(res.Stdout)
		require.NotNil(t, match, "stdout: %q", res.Stdout)
		requireSameFolder(t, r.home, match[1])
		assert.True(t, processGone(agentPid), "the agent's program is stopped")
		assert.True(t, processGone(shellPid), "the Terminal's shell is stopped")

		r.start(t)
		listed := rigOn(t, r.daemon, "").list(t, "")
		require.Len(t, listed, 1)
		assert.Equal(t, a.AgentId, listed[0].AgentId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed[0].Status, "the agent's end is recorded")
	})

	t.Run("Stopping when nothing runs says so", func(t *testing.T) {
		home := NewTempHome(t)

		res := runCLIWithin(t, daemonStopLimit, nil, "daemon", "stop", "--home", home)

		require.Equal(t, 0, res.ExitCode, "stdout: %s\nstderr: %s", res.Stdout, res.Stderr)
		match := notRunningLine.FindStringSubmatch(res.Stdout)
		require.NotNil(t, match, "stdout: %q", res.Stdout)
		requireSameFolder(t, home, match[1])
	})

	t.Run("An agent may not stop the Daemon", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		r := rig.startRoot(t, "shop", "R")

		result := rig.runAs(t, r, cajexCommand("daemon", "stop", "--home", rig.daemon.Home))

		assert.Equal(t, 1, result.Code, "stdout: %s", result.Stdout)
		assert.Contains(t, result.Stderr, "cajex daemon: this action is for the Developer only")
		assert.False(t, rig.daemon.Ended(), "the daemon keeps running")
		assert.True(t, answers(rig.daemon.Home), "the daemon keeps serving")

		// the stop request itself, called with the agent's token
		request, err := http.NewRequest(http.MethodPost, rig.daemon.BaseURL+"/cajex.daemon.v1.DaemonService/StopDaemon", strings.NewReader("{}"))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Authorization", "Bearer "+r.Token)
		response, err := rig.daemon.HTTPClient.Do(request)
		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		var body bytes.Buffer
		_, _ = body.ReadFrom(response.Body)
		assert.Equal(t, http.StatusForbidden, response.StatusCode, "body: %s", body.String())
		assert.Contains(t, body.String(), developerOnly)
		time.Sleep(300 * time.Millisecond)
		assert.False(t, rig.daemon.Ended(), "the daemon keeps running")
		assert.True(t, answers(rig.daemon.Home), "the daemon keeps serving")
	})

	t.Run("The Daemon can be started again after a stop", func(t *testing.T) {
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase())
		mustRegister(t, NewClient(first, projectv1connect.NewProjectServiceClient), newNamedRepo(t, "shop"), nil)
		require.Equal(t, 0, first.Stop(t))

		again := StartDaemon(t, WithHome(home), WithFileDatabase())

		assert.True(t, answers(home))
		assert.Contains(t, projectNames(t, NewClient(again, projectv1connect.NewProjectServiceClient)), "shop")
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

// openTUI runs "cajex tui --home <home>" in a terminal; a Daemon it starts is stopped after the test.
func openTUI(t *testing.T, home string, env []string) *PTYSession {
	t.Helper()
	StopDaemonOnCleanup(t, home, env)
	return StartCLIInPTY(t, env, 120, 40, "tui", "--home", home)
}

func TestDaemonBackground_US03_TUI(t *testing.T) {
	t.Run("The TUI starts a missing Daemon", func(t *testing.T) {
		home := NewTempHome(t)

		session := openTUI(t, home, []string{"CAJEX_DATABASE=file::memory:"})

		session.WaitFor(t, "cajex tui: started the daemon (pid ", daemonStartLimit)
		pollUntil(t, daemonStartLimit, "the daemon to answer", func() bool { return answers(home) })
		session.WaitFor(t, uiOpened, 10*time.Second)
		match := tuiStartedLine.FindStringSubmatch(session.Output())
		require.NotNil(t, match, "output: %q", session.Output())
		requireSameFolder(t, filepath.Join(home, "daemon.log"), match[2])
		assert.False(t, session.Ended(), "the UI is open")
	})

	t.Run("The Daemon keeps running after the TUI ends", func(t *testing.T) {
		home := NewTempHome(t)
		session := openTUI(t, home, []string{"CAJEX_DATABASE=file::memory:"})
		session.WaitFor(t, uiOpened, daemonStartLimit)
		match := tuiStartedLine.FindStringSubmatch(session.Output())
		require.NotNil(t, match, "output: %q", session.Output())
		pid, err := strconv.Atoi(match[1])
		require.NoError(t, err)

		session.Signal(syscall.SIGTERM) // the Developer leaves the TUI
		session.Wait(t)
		time.Sleep(300 * time.Millisecond)

		assert.False(t, processGone(pid), "the daemon process still runs")
		assert.True(t, answers(home), "the daemon still answers a health check")
	})

	t.Run("The TUI uses a running Daemon", func(t *testing.T) {
		d := StartDaemon(t)

		session := openTUI(t, d.Home, d.env)
		session.WaitFor(t, uiOpened, daemonStartLimit)

		assert.NotContains(t, session.Output(), "started the daemon")
		assert.False(t, d.Ended(), "the running daemon is kept")
		require.Equal(t, 0, d.Stop(t))
		requireNoDaemon(t, d.Home) // no second daemon was started behind the first
	})

	t.Run("The TUI reports a Daemon that cannot come up", func(t *testing.T) {
		home := NewTempHome(t)

		session := openTUI(t, home, []string{"CAJEX_DATABASE=" + unopenableDatabase(t)})
		exit := session.Wait(t)

		output := strings.ReplaceAll(session.Output(), "\r\n", "\n")
		assert.Equal(t, 1, exit, "output: %q", output)
		assert.NotContains(t, output, uiOpened, "the UI is not opened")
		match := tuiExitedEarlyLine.FindStringSubmatch(output)
		require.NotNil(t, match, "output: %q", output)
		requireSameFolder(t, filepath.Join(home, "daemon.log"), match[2])
		_, failure, _ := strings.Cut(output, match[0])
		requireDaemonOwnError(t, match[0]+failure, home)
		requireNoDaemon(t, home)
	})
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestDaemonBackground_US04_OnlyStartAndStop(t *testing.T) {
	t.Run("The old foreground form is gone", func(t *testing.T) {
		home := NewTempHome(t)
		StopDaemonOnCleanup(t, home, nil)
		for _, args := range [][]string{{"daemon"}, {"daemon", "--home", home}} {
			res := RunCLI(t, []string{"CAJEX_HOME=" + home}, args...)

			assert.Equal(t, 2, res.ExitCode, "%v stdout: %s\nstderr: %s", args, res.Stdout, res.Stderr)
			assert.Contains(t, res.Stderr, "usage: cajex daemon <start|stop> [flags]", "%v", args)
			assert.Contains(t, res.Stderr, "start", "%v", args)
			assert.Contains(t, res.Stderr, "stop", "%v", args)
		}
		requireNoDaemon(t, home)
	})

	t.Run("The command list names the new actions", func(t *testing.T) {
		res := RunCLI(t, nil)

		var daemonLine string
		for _, line := range strings.Split(res.Stderr, "\n") {
			fields := strings.Fields(line)
			if len(fields) > 0 && fields[0] == "daemon" {
				daemonLine = line
			}
		}
		require.NotEmpty(t, daemonLine, "stderr: %s", res.Stderr)
		assert.Contains(t, daemonLine, "start or stop the Cajex daemon")
	})
}

// ---- US-05 -----------------------------------------------------------------------------------

func TestDaemonBackground_US05_ProgramsAreNotTheDeveloper(t *testing.T) {
	t.Run("An agent of a background Daemon is not the Developer", func(t *testing.T) {
		rig := newAuthzRig(t) // started with "cajex daemon start"
		rig.project(t, "shop")
		r := rig.startRoot(t, "shop", "R")
		other := newNamedRepo(t, "other")

		result := rig.hookCallDuringSpawn(t, r, "shop", "%s", "project", "add", other)

		requireRefusedCommand(t, result, developerOnly)
		assert.NotContains(t, projectNames(t, rig.projects), "other")
	})
}
