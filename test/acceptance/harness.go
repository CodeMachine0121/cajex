//go:build acceptance

package acceptance

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/creack/pty"
	"golang.org/x/term"

	healthv1 "github.com/CodeMachine0121/cajex/gen/cajex/health/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/health/v1/healthv1connect"
)

// BinaryPath is the cajex binary built once by TestMain.
var BinaryPath string

type daemonConfig struct {
	home         string
	homeChosen   bool
	fileDatabase bool
	env          []string
	args         []string
	argsChosen   bool
	// sharedGroup starts the Daemon in the test's process group, as a script runs its foreground command, instead of
	// as the leader of a group of its own, as an interactive shell runs a job.
	sharedGroup bool
}

type DaemonOption func(*daemonConfig)

func WithHome(dir string) DaemonOption {
	return func(c *daemonConfig) { c.home = dir; c.homeChosen = true }
}

func WithFileDatabase() DaemonOption {
	return func(c *daemonConfig) { c.fileDatabase = true }
}

func WithEnv(kv ...string) DaemonOption {
	return func(c *daemonConfig) { c.env = append(c.env, kv...) }
}

func WithArgs(args ...string) DaemonOption {
	return func(c *daemonConfig) { c.args = args; c.argsChosen = true }
}

// WithoutOwnProcessGroup starts the Daemon like a script's foreground command, so it runs under its supervisor.
func WithoutOwnProcessGroup() DaemonOption {
	return func(c *daemonConfig) { c.sharedGroup = true }
}

type Daemon struct {
	Home       string
	SocketPath string
	PID        int
	HTTPClient *http.Client
	BaseURL    string

	cmd    *exec.Cmd
	stderr *safeBuffer
	done   chan struct{}
	exit   int
}

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// NewTempHome returns a short temp directory removed on cleanup.
func NewTempHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cajex-")
	if err != nil {
		t.Fatalf("make temp home: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// NewUnixHTTPClient returns an h2c-capable client dialing the given socket.
func NewUnixHTTPClient(socketPath string) *http.Client {
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	transport := &http.Transport{
		Protocols: protocols,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socketPath)
		},
	}
	return &http.Client{Transport: transport}
}

// NewDaemonHandle describes a (possibly non-running) daemon for a home folder.
func NewDaemonHandle(home string) *Daemon {
	socketPath := filepath.Join(home, "cajex.sock")
	return &Daemon{
		Home:       home,
		SocketPath: socketPath,
		HTTPClient: NewUnixHTTPClient(socketPath),
		BaseURL:    "http://cajex",
	}
}

func NewClient[C any](d *Daemon, newClient func(connect.HTTPClient, string, ...connect.ClientOption) C) C {
	return newClient(d.HTTPClient, d.BaseURL)
}

func cleanEnv(extra []string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "CAJEX_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, extra...)
}

// isolateClaudeConfig gives a cajex process an empty Claude Code config folder of its own unless the test chose one:
// the Daemon marks folders trusted in Claude Code's user config, and a test run must never touch the Developer's real
// Claude Code settings.
func isolateClaudeConfig(t *testing.T, env []string) []string {
	t.Helper()
	if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") }) {
		return env
	}
	return append(append([]string{}, env...), "CLAUDE_CONFIG_DIR="+NewTempHome(t))
}

func StartDaemon(t *testing.T, opts ...DaemonOption) *Daemon {
	t.Helper()
	config := &daemonConfig{}
	for _, opt := range opts {
		opt(config)
	}
	if !config.homeChosen {
		config.home = NewTempHome(t)
	}
	config.env = isolateClaudeConfig(t, config.env)
	args := config.args
	if !config.argsChosen {
		args = []string{"daemon", "--home", config.home}
		if !config.fileDatabase {
			args = append(args, "--database", "file::memory:")
		}
	}

	d := NewDaemonHandle(config.home)
	d.stderr = &safeBuffer{}
	d.done = make(chan struct{})
	cmd := exec.Command(BinaryPath, args...)
	cmd.Env = cleanEnv(config.env)
	cmd.Stderr = d.stderr
	cmd.Stdout = d.stderr
	// Like a job of an interactive shell, the Daemon leads its own process group unless the test says otherwise; a
	// crash test that kills it then kills the Daemon itself.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: !config.sharedGroup}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start daemon: %v", err)
	}
	d.cmd = cmd
	d.PID = cmd.Process.Pid
	go func() {
		err := cmd.Wait()
		d.exit = exitCodeOf(err)
		close(d.done)
	}()
	t.Cleanup(func() {
		select {
		case <-d.done:
			return
		default:
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-d.done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-d.done
		}
	})

	health := NewClient(d, healthv1connect.NewHealthServiceClient)
	deadline := time.Now().Add(5 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, err := health.Check(ctx, connect.NewRequest(&healthv1.CheckRequest{}))
		cancel()
		if err == nil {
			return d
		}
		select {
		case <-d.done:
			t.Fatalf("daemon exited before becoming ready (exit %d): %s", d.exit, d.Stderr())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("daemon not ready within 5s: %v\n%s", err, d.Stderr())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func (d *Daemon) Stop(t *testing.T) int {
	t.Helper()
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-d.done:
	case <-time.After(5 * time.Second):
		_ = d.cmd.Process.Kill()
		<-d.done
		t.Fatalf("daemon did not stop within 5s\n%s", d.Stderr())
	}
	return d.exit
}

func (d *Daemon) Kill(t *testing.T) {
	t.Helper()
	_ = d.cmd.Process.Signal(syscall.SIGKILL)
	select {
	case <-d.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("daemon did not die after SIGKILL")
	}
}

func (d *Daemon) Stderr() string { return d.stderr.String() }

type CLIResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

func RunCLI(t *testing.T, env []string, args ...string) CLIResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, BinaryPath, args...)
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("cli %v timed out\nstdout: %s\nstderr: %s", args, stdout.String(), stderr.String())
	}
	return CLIResult{ExitCode: exitCodeOf(err), Stdout: stdout.String(), Stderr: stderr.String()}
}

func StartCLI(t *testing.T, env []string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(BinaryPath, args...)
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	if err := cmd.Start(); err != nil {
		t.Fatalf("start cli: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		finished := make(chan struct{})
		go func() { _ = cmd.Wait(); close(finished) }()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-finished
		}
	})
	return cmd
}

func NewGitRepo(t *testing.T) string {
	t.Helper()
	dir := NewTempHome(t)
	for _, args := range [][]string{
		{"init", "-b", "main"},
		{"config", "user.name", "Cajex Test"},
		{"config", "user.email", "test@example.com"},
		{"config", "commit.gpgsign", "false"},
		{"commit", "--allow-empty", "-m", "initial"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return dir
}

// ---- PTY helpers (attach scenarios) ----------------------------------------------------------

// PTYSession is a cajex CLI running with a pseudo terminal as stdin/stdout/stderr.
type PTYSession struct {
	// InitialState is the terminal's settings before the CLI started.
	InitialState *term.State

	cmd    *exec.Cmd
	master *os.File
	tty    *os.File
	mu     sync.Mutex
	output bytes.Buffer
	done   chan struct{}
	exit   int
}

// StartCLIInPTY runs the cajex binary under a PTY of the given window size. The process and the PTY are
// cleaned up in t.Cleanup.
func StartCLIInPTY(t *testing.T, env []string, columns, rows uint16, args ...string) *PTYSession {
	t.Helper()
	master, tty, err := pty.Open()
	if err != nil {
		t.Fatalf("open pty: %v", err)
	}
	if err := pty.Setsize(master, &pty.Winsize{Cols: columns, Rows: rows}); err != nil {
		t.Fatalf("set pty size: %v", err)
	}
	initial, err := term.GetState(int(tty.Fd()))
	if err != nil {
		t.Fatalf("get terminal state: %v", err)
	}

	cmd := exec.Command(BinaryPath, args...)
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start cli in pty: %v", err)
	}

	session := &PTYSession{InitialState: initial, cmd: cmd, master: master, tty: tty, done: make(chan struct{})}
	go func() {
		chunk := make([]byte, 4096)
		for {
			n, readErr := master.Read(chunk)
			if n > 0 {
				session.mu.Lock()
				session.output.Write(chunk[:n])
				session.mu.Unlock()
			}
			if readErr != nil {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		session.exit = exitCodeOf(err)
		close(session.done)
	}()
	t.Cleanup(func() {
		select {
		case <-session.done:
		default:
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-session.done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				<-session.done
			}
		}
		_ = master.Close()
		_ = tty.Close()
	})
	return session
}

// Write types the given text on the terminal.
func (s *PTYSession) Write(text string) {
	_, _ = s.master.WriteString(text)
}

// Output is everything the CLI has printed so far.
func (s *PTYSession) Output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.String()
}

// WaitFor blocks until the output contains substring, else t.Fatal.
func (s *PTYSession) WaitFor(t *testing.T, substring string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(s.Output(), substring) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out after %s waiting for %q in terminal output:\n%q", timeout, substring, s.Output())
}

// Resize changes the window size and raises SIGWINCH for the CLI. The child has no controlling terminal
// (a controlling terminal is revoked on macOS when the child exits, which would make the final terminal state
// unreadable), so the kernel does not deliver SIGWINCH itself and the harness sends it.
func (s *PTYSession) Resize(t *testing.T, columns, rows uint16) {
	t.Helper()
	if err := pty.Setsize(s.master, &pty.Winsize{Cols: columns, Rows: rows}); err != nil {
		t.Fatalf("resize pty: %v", err)
	}
	_ = s.cmd.Process.Signal(syscall.SIGWINCH)
}

// Signal sends a signal to the CLI process.
func (s *PTYSession) Signal(sig syscall.Signal) {
	_ = s.cmd.Process.Signal(sig)
}

// Wait waits (up to 10 s) for the CLI to end and returns its exit code.
func (s *PTYSession) Wait(t *testing.T) int {
	t.Helper()
	select {
	case <-s.done:
		// give the reader a moment to drain the last output
		time.Sleep(100 * time.Millisecond)
		return s.exit
	case <-time.After(10 * time.Second):
		t.Fatalf("cli did not end within 10s; output:\n%q", s.Output())
		return -1
	}
}

// Ended reports whether the CLI has already ended.
func (s *PTYSession) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// TerminalState is the terminal's current settings.
func (s *PTYSession) TerminalState(t *testing.T) *term.State {
	t.Helper()
	state, err := term.GetState(int(s.tty.Fd()))
	if err != nil {
		t.Fatalf("get terminal state: %v", err)
	}
	return state
}
