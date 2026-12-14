//go:build acceptance

package acceptance

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

const agentWait = 15 * time.Second

// ---- helpers ---------------------------------------------------------------------------------

type agentRig struct {
	daemon   *Daemon
	client   agentv1connect.AgentServiceClient
	pathEnv  string
	projects map[string]string
}

// pid returns the identifier of the registered, open project called name, registering and opening it on first use
// (agents may only start for registered, open projects).
func (r *agentRig) pid(t *testing.T, name string) string {
	t.Helper()
	if id, ok := r.projects[name]; ok {
		return id
	}
	c := NewClient(r.daemon, projectv1connect.NewProjectServiceClient)
	registered := mustRegister(t, c, newNamedRepo(t, name), nil)
	_, err := openProject(c, name)
	require.NoError(t, err)
	r.projects[name] = registered.GetProjectId()
	return registered.GetProjectId()
}

// agentPathEnv returns a PATH whose first entry holds the stand-in `claude` (never the real one): "claude sleep 30" runs
// "sleep 30", and with nothing to run it sleeps.
func agentPathEnv(t *testing.T) string {
	t.Helper()
	bin := NewTempHome(t)
	script := standInClaudeScript
	require.NoError(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755))
	return "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
}

func newAgentRig(t *testing.T) *agentRig {
	t.Helper()
	pathEnv := agentPathEnv(t)
	d := StartDaemon(t, WithEnv(pathEnv))
	return &agentRig{daemon: d, client: NewClient(d, agentv1connect.NewAgentServiceClient), pathEnv: pathEnv, projects: map[string]string{}}
}

// rigOn builds a rig for a daemon started by the test itself (restart scenarios).
func rigOn(t *testing.T, d *Daemon, pathEnv string) *agentRig {
	t.Helper()
	return &agentRig{daemon: d, client: NewClient(d, agentv1connect.NewAgentServiceClient), pathEnv: pathEnv, projects: map[string]string{}}
}

func agentCtx() context.Context { return context.Background() }

func (r *agentRig) tryStart(req *agentv1.StartAgentRequest) (*agentv1.Agent, error) {
	res, err := r.client.StartAgent(agentCtx(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg.Agent, nil
}

// start starts an agent and guarantees it is stopped again in t.Cleanup.
func (r *agentRig) start(t *testing.T, req *agentv1.StartAgentRequest) *agentv1.Agent {
	t.Helper()
	a, err := r.tryStart(req)
	require.NoError(t, err)
	require.NotEmpty(t, a.AgentId)
	r.stopOnCleanup(t, a.AgentId)
	return a
}

func (r *agentRig) stopOnCleanup(t *testing.T, id string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = r.client.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id}))
	})
}

func shRequest(dir, project, script string) *agentv1.StartAgentRequest {
	return &agentv1.StartAgentRequest{
		Board:            "work",
		ProjectId:        project,
		WorkingDirectory: dir,
		Command:          "claude",
		Args:             []string{"sh", scriptFile(script)},
	}
}

// scriptFile writes the shell script to a file of its own and returns its place, so an agent runs it as "sh <file>":
// Cajex strips "-c" (Claude Code's --continue) from a Claude Code agent's options, so "sh -c <script>" cannot be used.
func scriptFile(script string) string {
	file, err := os.CreateTemp(ScriptDir, "script-*.sh")
	if err != nil {
		panic("write an agent's script: " + err.Error())
	}
	defer func() { _ = file.Close() }()
	if _, err := file.WriteString(script + "\n"); err != nil {
		panic("write an agent's script: " + err.Error())
	}
	return file.Name()
}

func (r *agentRig) get(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	res, err := r.client.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
	require.NoError(t, err)
	return res.Msg.Agent
}

func (r *agentRig) list(t *testing.T, project string) []*agentv1.Agent {
	t.Helper()
	res, err := r.client.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: project}))
	require.NoError(t, err)
	return res.Msg.Agents
}

func (r *agentRig) waitExited(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	var last *agentv1.Agent
	deadline := time.Now().Add(agentWait)
	for time.Now().Before(deadline) {
		res, err := r.client.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
		if err == nil {
			last = res.Msg.Agent
			if last.Status == agentv1.AgentStatus_AGENT_STATUS_EXITED {
				return last
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("agent %s did not exit within %s (last: %v)", id, agentWait, last)
	return nil
}

func (r *agentRig) sendInput(id, data string) error {
	_, err := r.client.SendInput(agentCtx(), connect.NewRequest(&agentv1.SendInputRequest{AgentId: id, Data: []byte(data)}))
	return err
}

func (r *agentRig) resize(id string, columns, rows uint32) error {
	_, err := r.client.ResizeAgent(agentCtx(), connect.NewRequest(&agentv1.ResizeAgentRequest{
		AgentId: id,
		Size:    &agentv1.TerminalSize{Columns: columns, Rows: rows},
	}))
	return err
}

func (r *agentRig) stop(id string) (*agentv1.Agent, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := r.client.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Agent, nil
}

func requireRefused(t *testing.T, err error, code connect.Code, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, code, connect.CodeOf(err), "error: %v", err)
	assert.Contains(t, err.Error(), message)
}

func exitCodeOfAgent(a *agentv1.Agent) (int, bool) {
	if a.ExitCode == nil {
		return 0, false
	}
	return int(*a.ExitCode), true
}

func requireExitCode(t *testing.T, a *agentv1.Agent, want int) {
	t.Helper()
	require.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, a.Status)
	code, ok := exitCodeOfAgent(a)
	require.True(t, ok, "exit code should be set")
	assert.Equal(t, want, code)
}

func realPath(t *testing.T, p string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(p)
	require.NoError(t, err)
	return resolved
}

// pollUntil retries cond until it holds or the deadline passes.
func pollUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %s", timeout, what)
}

func processGone(pid int) bool {
	return syscall.Kill(pid, 0) == syscall.ESRCH
}

// killGroupOnCleanup guarantees a process (and its group) from an agent is gone after the test.
func killGroupOnCleanup(t *testing.T, pid int) {
	t.Helper()
	t.Cleanup(func() {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})
}

// ---- watcher ---------------------------------------------------------------------------------

type agentWatcher struct {
	mu     sync.Mutex
	buf    []byte
	err    error
	done   chan struct{}
	cancel context.CancelFunc
}

func (r *agentRig) watch(t *testing.T, id string) *agentWatcher {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &agentWatcher{done: make(chan struct{}), cancel: cancel}
	t.Cleanup(cancel)
	go func() {
		defer close(w.done)
		stream, err := r.client.StreamOutput(ctx, connect.NewRequest(&agentv1.StreamOutputRequest{AgentId: id}))
		if err != nil {
			w.mu.Lock()
			w.err = err
			w.mu.Unlock()
			return
		}
		defer func() { _ = stream.Close() }()
		for stream.Receive() {
			w.mu.Lock()
			w.buf = append(w.buf, stream.Msg().Data...)
			w.mu.Unlock()
		}
		w.mu.Lock()
		w.err = stream.Err()
		w.mu.Unlock()
	}()
	return w
}

func (w *agentWatcher) output() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buf)
}

func (w *agentWatcher) result() ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf...), w.err
}

func (w *agentWatcher) waitFor(t *testing.T, substr string) {
	t.Helper()
	pollUntil(t, agentWait, "output containing "+strconv.Quote(substr), func() bool {
		return strings.Contains(w.output(), substr)
	})
}

func (w *agentWatcher) waitMatch(t *testing.T, re *regexp.Regexp) []string {
	t.Helper()
	var m []string
	pollUntil(t, agentWait, "output matching "+re.String(), func() bool {
		m = re.FindStringSubmatch(w.output())
		return m != nil
	})
	return m
}

func (w *agentWatcher) waitDone(t *testing.T) {
	t.Helper()
	select {
	case <-w.done:
	case <-time.After(agentWait):
		t.Fatalf("watch did not end within %s", agentWait)
	}
}

func (w *agentWatcher) isDone() bool {
	select {
	case <-w.done:
		return true
	default:
		return false
	}
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestAgent_US01_StartAgent(t *testing.T) {
	t.Run("An agent starts with the given details", func(t *testing.T) {
		rig := newAgentRig(t)
		dir := NewTempHome(t)
		a := rig.start(t, &agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), Name: "greeter", WorkingDirectory: dir, Command: "claude", Args: []string{"echo", "hello"},
		})
		assert.NotEmpty(t, a.AgentId)
		assert.Equal(t, rig.pid(t, "p1"), a.ProjectId)
		assert.Equal(t, "greeter", a.Name)
		assert.Equal(t, realPath(t, dir), realPath(t, a.WorkingDirectory))
		assert.Equal(t, "claude", filepath.Base(a.Command), "the command is the program's place")
		assert.Equal(t, "claude-code", a.Program)
		assert.Equal(t, []string{"echo", "hello"}, a.Args)
		assert.Contains(t, []agentv1.AgentStatus{
			agentv1.AgentStatus_AGENT_STATUS_RUNNING, agentv1.AgentStatus_AGENT_STATUS_EXITED,
		}, a.Status)
	})

	t.Run("Without a name the agent is named after its program", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, &agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "30"},
		})
		assert.Equal(t, "claude", a.Name)
	})

	t.Run("Without a program the agent runs the Claude Code agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, &agentv1.StartAgentRequest{Board: "work", ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t)})
		assert.Equal(t, "claude-code", a.Program)
		assert.Equal(t, "claude", filepath.Base(a.Command))
	})

	t.Run("Without a terminal size the agent gets 80 by 24", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "stty size; sleep 30"))
		rig.watch(t, a.AgentId).waitFor(t, "24 80")
	})

	t.Run("The chosen terminal size is used", func(t *testing.T) {
		rig := newAgentRig(t)
		req := shRequest(NewTempHome(t), rig.pid(t, "p1"), "stty size; sleep 30")
		req.Size = &agentv1.TerminalSize{Columns: 120, Rows: 40}
		a := rig.start(t, req)
		rig.watch(t, a.AgentId).waitFor(t, "40 120")
	})

	t.Run("Extra settings reach the agent", func(t *testing.T) {
		rig := newAgentRig(t)
		req := shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo value=$GREETING; sleep 30")
		req.Env = map[string]string{"GREETING": "hi"}
		a := rig.start(t, req)
		rig.watch(t, a.AgentId).waitFor(t, "value=hi")
	})

	t.Run("A project is required", func(t *testing.T) {
		rig := newAgentRig(t)
		_, err := rig.tryStart(&agentv1.StartAgentRequest{
			Board:            "work",
			WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "30"},
		})
		requireRefused(t, err, connect.CodeInvalidArgument, "project is required")
		assert.Empty(t, rig.list(t, ""))
	})

	t.Run("The working folder must exist", func(t *testing.T) {
		rig := newAgentRig(t)
		missing := filepath.Join(NewTempHome(t), "does-not-exist")
		_, err := rig.tryStart(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: missing, Command: "claude", Args: []string{"sleep", "30"},
		})
		requireRefused(t, err, connect.CodeInvalidArgument, "working directory does not exist")
		assert.Empty(t, rig.list(t, ""))
	})

	t.Run("A program that cannot be found is refused", func(t *testing.T) {
		rig := newAgentRig(t)
		_, err := rig.tryStart(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "/no/such/place/codex",
		})
		requireRefused(t, err, connect.CodeFailedPrecondition, "Codex is not installed at /no/such/place/codex")
		assert.Empty(t, rig.list(t, ""))
	})

	t.Run("A zero terminal size is refused", func(t *testing.T) {
		rig := newAgentRig(t)
		_, err := rig.tryStart(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "30"},
			Size: &agentv1.TerminalSize{Columns: 0, Rows: 24},
		})
		requireRefused(t, err, connect.CodeInvalidArgument, "invalid terminal size")
		assert.Empty(t, rig.list(t, ""))
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestAgent_US02_ExitCode(t *testing.T) {
	t.Run("A program that finishes successfully", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 0"))
		requireExitCode(t, rig.waitExited(t, a.AgentId), 0)
	})

	t.Run("A program that finishes with a failure code", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 3"))
		requireExitCode(t, rig.waitExited(t, a.AgentId), 3)
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

func TestAgent_US03_Stop(t *testing.T) {
	t.Run("Stopping a running agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, &agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "30"},
		})
		stopped, err := rig.stop(a.AgentId)
		require.NoError(t, err)
		requireExitCode(t, stopped, 143)
		requireExitCode(t, rig.waitExited(t, a.AgentId), 143)
	})

	t.Run("Stopping also ends the agent's helper processes", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "sleep 300 & echo helper=$!; wait"))
		m := rig.watch(t, a.AgentId).waitMatch(t, regexp.MustCompile(`helper=(\d+)`))
		helperPID, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		killGroupOnCleanup(t, helperPID)
		require.False(t, processGone(helperPID), "helper should be alive before the stop")

		_, err = rig.stop(a.AgentId)
		require.NoError(t, err)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, rig.waitExited(t, a.AgentId).Status)
		pollUntil(t, 5*time.Second, "helper process to disappear", func() bool { return processGone(helperPID) })
	})

	t.Run("An agent that ignores the polite request is forced to end", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), `trap "" TERM; echo armed; while :; do sleep 1; done`))
		rig.watch(t, a.AgentId).waitFor(t, "armed")

		started := time.Now()
		stopped, err := rig.stop(a.AgentId)
		require.NoError(t, err)
		assert.Less(t, time.Since(started), 10*time.Second)
		requireExitCode(t, stopped, 137)
		requireExitCode(t, rig.waitExited(t, a.AgentId), 137)
	})

	t.Run("Stopping an exited agent changes nothing", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 3"))
		rig.waitExited(t, a.AgentId)

		stopped, err := rig.stop(a.AgentId)
		require.NoError(t, err)
		requireExitCode(t, stopped, 3)
		requireExitCode(t, rig.get(t, a.AgentId), 3)
	})

	t.Run("Stopping an unknown agent", func(t *testing.T) {
		rig := newAgentRig(t)
		_, err := rig.stop("no-such-agent")
		requireRefused(t, err, connect.CodeNotFound, "agent not found")
	})
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestAgent_US04_Watch(t *testing.T) {
	t.Run("A watcher first sees the recent output, then new output", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo ready; read line; echo next; sleep 30"))
		// Wait until "ready" is certainly in the recent output, then watch late.
		first := rig.watch(t, a.AgentId)
		first.waitFor(t, "ready")

		late := rig.watch(t, a.AgentId)
		late.waitFor(t, "ready")
		assert.NotContains(t, late.output(), "next")

		require.NoError(t, rig.sendInput(a.AgentId, "go\n"))
		late.waitFor(t, "next")
	})

	t.Run("Two watchers see the same output", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "read line; echo ping; sleep 30"))
		one := rig.watch(t, a.AgentId)
		two := rig.watch(t, a.AgentId)

		require.NoError(t, rig.sendInput(a.AgentId, "go\n"))
		one.waitFor(t, "ping")
		two.waitFor(t, "ping")
	})

	t.Run("Watching an exited agent replays its output and ends", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo bye"))
		rig.waitExited(t, a.AgentId)

		w := rig.watch(t, a.AgentId)
		w.waitDone(t)
		out, err := w.result()
		assert.NoError(t, err)
		assert.Contains(t, string(out), "bye")
	})

	t.Run("A watch ends when the agent exits", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo started; read line"))
		w := rig.watch(t, a.AgentId)
		w.waitFor(t, "started")
		assert.False(t, w.isDone())

		require.NoError(t, rig.sendInput(a.AgentId, "go\n"))
		w.waitDone(t)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, rig.get(t, a.AgentId).Status)
	})

	t.Run("The agent keeps running after its last watcher leaves", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo started; sleep 30"))
		w := rig.watch(t, a.AgentId)
		w.waitFor(t, "started")

		w.cancel()
		w.waitDone(t)
		// Give the daemon a moment to notice the departure, then keep checking the agent is alive.
		for i := 0; i < 10; i++ {
			assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, rig.get(t, a.AgentId).Status)
			time.Sleep(50 * time.Millisecond)
		}
	})

	t.Run("Only the most recent output is kept", func(t *testing.T) {
		rig := newAgentRig(t)
		script := `echo the-start; head -c 3145728 /dev/zero | tr '\0' a; echo the-end`
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), script))
		rig.waitExited(t, a.AgentId)

		w := rig.watch(t, a.AgentId)
		w.waitDone(t)
		out, err := w.result()
		assert.NoError(t, err)
		assert.LessOrEqual(t, len(out), 2*1024*1024)
		assert.True(t, strings.HasSuffix(strings.TrimRight(string(out), "\r\n "), "the-end"), "replay should end with the-end")
		assert.NotContains(t, string(out), "the-start")
	})

	t.Run("Watching an unknown agent", func(t *testing.T) {
		rig := newAgentRig(t)
		w := rig.watch(t, "no-such-agent")
		w.waitDone(t)
		_, err := w.result()
		requireRefused(t, err, connect.CodeNotFound, "agent not found")
	})
}

// ---- US-05 -----------------------------------------------------------------------------------

func TestAgent_US05_InputAndResize(t *testing.T) {
	t.Run("Keystrokes reach the agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, &agentv1.StartAgentRequest{Board: "work", ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"cat"}})
		w := rig.watch(t, a.AgentId)

		require.NoError(t, rig.sendInput(a.AgentId, "hello\n"))
		w.waitFor(t, "hello")
	})

	t.Run("Resizing a running agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "while :; do stty size; sleep 0.2; done"))
		w := rig.watch(t, a.AgentId)
		w.waitFor(t, "24 80")

		require.NoError(t, rig.resize(a.AgentId, 100, 30))
		w.waitFor(t, "30 100")
	})

	t.Run("Keystrokes to an exited agent are refused", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 0"))
		rig.waitExited(t, a.AgentId)

		requireRefused(t, rig.sendInput(a.AgentId, "hello\n"), connect.CodeFailedPrecondition, "agent is not running")
	})

	t.Run("Resizing an exited agent is refused", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 0"))
		rig.waitExited(t, a.AgentId)

		requireRefused(t, rig.resize(a.AgentId, 100, 30), connect.CodeFailedPrecondition, "agent is not running")
	})

	t.Run("A zero terminal size is refused on resize", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, &agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: rig.pid(t, "p1"), WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "30"},
		})
		requireRefused(t, rig.resize(a.AgentId, 100, 0), connect.CodeInvalidArgument, "invalid terminal size")
	})

	t.Run("Keystrokes to an unknown agent", func(t *testing.T) {
		rig := newAgentRig(t)
		requireRefused(t, rig.sendInput("no-such-agent", "hello\n"), connect.CodeNotFound, "agent not found")
	})

	t.Run("Resizing an unknown agent", func(t *testing.T) {
		rig := newAgentRig(t)
		requireRefused(t, rig.resize("no-such-agent", 100, 30), connect.CodeNotFound, "agent not found")
	})
}

// ---- US-06 -----------------------------------------------------------------------------------

func sleepRequest(dir, project string) *agentv1.StartAgentRequest {
	return &agentv1.StartAgentRequest{Board: "work", ProjectId: project, WorkingDirectory: dir, Command: "claude", Args: []string{"sleep", "30"}}
}

func agentIDs(agents []*agentv1.Agent) []string {
	ids := make([]string, 0, len(agents))
	for _, a := range agents {
		ids = append(ids, a.AgentId)
	}
	return ids
}

func TestAgent_US06_ListAndGet(t *testing.T) {
	t.Run("Listing all agents", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))
		time.Sleep(20 * time.Millisecond)
		b := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p2")))

		assert.Equal(t, []string{a.AgentId, b.AgentId}, agentIDs(rig.list(t, "")))
	})

	t.Run("Listing one project's agents", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))
		rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p2")))

		assert.Equal(t, []string{a.AgentId}, agentIDs(rig.list(t, rig.pid(t, "p1"))))
	})

	t.Run("Listing a project with no agents", func(t *testing.T) {
		rig := newAgentRig(t)
		rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))

		assert.Empty(t, rig.list(t, rig.pid(t, "p9")))
	})

	t.Run("Looking at one agent", func(t *testing.T) {
		rig := newAgentRig(t)
		dir := NewTempHome(t)
		req := sleepRequest(dir, rig.pid(t, "p1"))
		req.Name = "greeter"
		a := rig.start(t, req)

		got := rig.get(t, a.AgentId)
		assert.Equal(t, a.AgentId, got.AgentId)
		assert.Equal(t, rig.pid(t, "p1"), got.ProjectId)
		assert.Equal(t, "greeter", got.Name)
		assert.Equal(t, realPath(t, dir), realPath(t, got.WorkingDirectory))
		assert.Equal(t, "claude-code", got.Program)
		assert.Equal(t, []string{"sleep", "30"}, got.Args)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, got.Status)
	})

	t.Run("Looking at an unknown agent", func(t *testing.T) {
		rig := newAgentRig(t)
		_, err := rig.client.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: "no-such-agent"}))
		requireRefused(t, err, connect.CodeNotFound, "agent not found")
	})
}

// ---- US-07 -----------------------------------------------------------------------------------

func TestAgent_US07_Records(t *testing.T) {
	t.Run("An exited agent is remembered after a restart", func(t *testing.T) {
		pathEnv := agentPathEnv(t)
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		rig := rigOn(t, first, pathEnv)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "exit 0"))
		requireExitCode(t, rig.waitExited(t, a.AgentId), 0)

		first.Stop(t)
		second := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		listed := rigOn(t, second, pathEnv).list(t, "")
		require.Len(t, listed, 1)
		assert.Equal(t, a.AgentId, listed[0].AgentId)
		requireExitCode(t, listed[0], 0)
	})

	t.Run("A running agent of a crashed Daemon is shown as interrupted", func(t *testing.T) {
		pathEnv := agentPathEnv(t)
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		rig := rigOn(t, first, pathEnv)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo pid=$$; sleep 300"))
		m := rig.watch(t, a.AgentId).waitMatch(t, regexp.MustCompile(`pid=(\d+)`))
		pid, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		killGroupOnCleanup(t, pid)

		first.Kill(t)
		second := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		listed := rigOn(t, second, pathEnv).list(t, "")
		require.Len(t, listed, 1)
		assert.Equal(t, a.AgentId, listed[0].AgentId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed[0].Status)
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, listed[0].ExitReason)
		_, hasCode := exitCodeOfAgent(listed[0])
		assert.False(t, hasCode, "an interrupted agent has no exit code")
	})

	t.Run("A Daemon that is asked to stop stops its agents first", func(t *testing.T) {
		pathEnv := agentPathEnv(t)
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		rig := rigOn(t, first, pathEnv)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo pid=$$; sleep 30"))
		m := rig.watch(t, a.AgentId).waitMatch(t, regexp.MustCompile(`pid=(\d+)`))
		pid, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		killGroupOnCleanup(t, pid)

		first.Stop(t)
		pollUntil(t, 5*time.Second, "the agent's program to be gone", func() bool { return processGone(pid) })

		second := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		listed := rigOn(t, second, pathEnv).list(t, "")
		require.Len(t, listed, 1)
		assert.Equal(t, a.AgentId, listed[0].AgentId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed[0].Status)
	})

	t.Run("A Daemon that is stopping refuses new agents", func(t *testing.T) {
		pathEnv := agentPathEnv(t)
		home := NewTempHome(t)
		d := StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv(pathEnv))
		rig := rigOn(t, d, pathEnv)
		stubborn := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), `trap "" TERM; echo pid=$$; while :; do sleep 1; done`))
		m := rig.watch(t, stubborn.AgentId).waitMatch(t, regexp.MustCompile(`pid=(\d+)`))
		pid, err := strconv.Atoi(m[1])
		require.NoError(t, err)
		killGroupOnCleanup(t, pid)

		otherProject := rig.pid(t, "p2")

		// Ask the Daemon to stop; it stays "stopping" while it works on the agent that ignores the request.
		require.NoError(t, syscall.Kill(d.PID, syscall.SIGTERM))

		var refusal error
		deadline := time.Now().Add(2500 * time.Millisecond)
		for time.Now().Before(deadline) {
			started, startErr := rig.tryStart(sleepRequest(NewTempHome(t), otherProject))
			if startErr != nil {
				refusal = startErr
				break
			}
			// The signal had not been handled yet; this agent is stopped with the Daemon, retry.
			rig.stopOnCleanup(t, started.AgentId)
			time.Sleep(25 * time.Millisecond)
		}
		requireRefused(t, refusal, connect.CodeFailedPrecondition, "daemon is stopping")

		d.Stop(t) // waits for the Daemon to have exited
		pollUntil(t, 5*time.Second, "no program left running", func() bool { return processGone(pid) })
	})
}

// ---- US-08 -----------------------------------------------------------------------------------

func TestAgent_US08_CommandLine(t *testing.T) {
	t.Run("Starting an agent from the command line", func(t *testing.T) {
		rig := newAgentRig(t)
		dir := NewTempHome(t)
		res := RunCLI(t, cliEnv(rig.daemon), "agent", "start", "--project", rig.pid(t, "p1"), "--dir", dir, "--board", "work", "--", "claude", "sleep", "30")
		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)

		id := strings.TrimSpace(res.Stdout)
		require.NotEmpty(t, id)
		assert.NotContains(t, id, "\n", "the identity is alone on one line")
		rig.stopOnCleanup(t, id)
		got := rig.get(t, id)
		assert.Equal(t, rig.pid(t, "p1"), got.ProjectId)
		assert.Equal(t, "claude-code", got.Program)
		assert.Equal(t, []string{"sleep", "30"}, got.Args)
	})

	t.Run("Listing agents from the command line", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))
		b := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p2")))

		res := RunCLI(t, cliEnv(rig.daemon), "agent", "list", "--project", rig.pid(t, "p1"))
		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		var line string
		for _, l := range strings.Split(res.Stdout, "\n") {
			if strings.Contains(l, a.AgentId) {
				line = l
			}
		}
		require.NotEmpty(t, line, "output: %s", res.Stdout)
		assert.Contains(t, line, "running")
		assert.NotContains(t, res.Stdout, b.AgentId)
	})

	t.Run("Listing agents by project name, and refusing an unknown project", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))
		b := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p2")))

		res := RunCLI(t, cliEnv(rig.daemon), "agent", "list", "--project", "p1")
		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Contains(t, res.Stdout, a.AgentId)
		assert.NotContains(t, res.Stdout, b.AgentId)

		unknown := RunCLI(t, cliEnv(rig.daemon), "agent", "list", "--project", "ghost")
		assert.Equal(t, 1, unknown.ExitCode)
		assert.Contains(t, unknown.Stderr, "cajex agent: project not found")
		assert.Empty(t, unknown.Stdout, "an unknown project is refused, never listed empty")
	})

	t.Run("Following an agent's output from the command line", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), "echo hello; sleep 1; echo world"))

		res := RunCLI(t, cliEnv(rig.daemon), "agent", "logs", a.AgentId)
		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		hello := strings.Index(res.Stdout, "hello")
		world := strings.Index(res.Stdout, "world")
		assert.GreaterOrEqual(t, hello, 0, "output: %q", res.Stdout)
		assert.Greater(t, world, hello, "output: %q", res.Stdout)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, rig.waitExited(t, a.AgentId).Status)
	})

	t.Run("Stopping an agent from the command line", func(t *testing.T) {
		rig := newAgentRig(t)
		a := rig.start(t, sleepRequest(NewTempHome(t), rig.pid(t, "p1")))

		res := RunCLI(t, cliEnv(rig.daemon), "agent", "stop", a.AgentId)
		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, rig.waitExited(t, a.AgentId).Status)
	})

	t.Run("Agent commands without a Daemon", func(t *testing.T) {
		home := NewTempHome(t)
		res := RunCLI(t, []string{"CAJEX_HOME=" + home}, "agent", "list")
		assert.NotEqual(t, 0, res.ExitCode)
		assert.Contains(t, res.Stderr, "cannot reach the daemon")
	})

	t.Run("Starting without a project or folder is a usage error", func(t *testing.T) {
		home := NewTempHome(t)
		res := RunCLI(t, []string{"CAJEX_HOME=" + home}, "agent", "start", "--", "claude", "sleep", "30")
		assert.Equal(t, 2, res.ExitCode)
		assert.Contains(t, res.Stderr, "--project, --dir and --board are required")
	})
}
