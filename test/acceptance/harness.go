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
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"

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

func StartDaemon(t *testing.T, opts ...DaemonOption) *Daemon {
	t.Helper()
	config := &daemonConfig{}
	for _, opt := range opts {
		opt(config)
	}
	if !config.homeChosen {
		config.home = NewTempHome(t)
	}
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
	cmd.Env = cleanEnv(env)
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
	cmd.Env = cleanEnv(env)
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
