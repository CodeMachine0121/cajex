package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/daemon"
)

// DetachedProcessProxy implements daemon.IDetachedProcessProxy with programs that lead a session of their own.
type DetachedProcessProxy struct{}

// NewDetachedProcessProxy creates the proxy.
func NewDetachedProcessProxy() *DetachedProcessProxy {
	return &DetachedProcessProxy{}
}

// Start keeps a log that reached the rotate size aside, opens the log owner-only for appending, and starts the
// program leading a new session, input from the null device, output to the log, without the caller's Agent Token.
func (p *DetachedProcessProxy) Start(launch daemon.DetachedLaunchVo) (daemon.IDetachedProcess, error) {
	if info, err := os.Stat(launch.LogPath); err == nil && info.Size() >= launch.RotateAtBytes {
		if err := os.Rename(launch.LogPath, launch.RotatedLogPath); err != nil {
			return nil, fmt.Errorf("cannot keep the log aside: %w", err)
		}
	}
	logFile, err := os.OpenFile(launch.LogPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the log: %w", err)
	}
	defer func() { _ = logFile.Close() }()
	if err := logFile.Chmod(0o600); err != nil {
		return nil, fmt.Errorf("cannot restrict the log: %w", err)
	}
	logInfo, err := logFile.Stat()
	if err != nil {
		return nil, fmt.Errorf("cannot read the log: %w", err)
	}
	input, err := os.Open(os.DevNull)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w", os.DevNull, err)
	}
	defer func() { _ = input.Close() }()

	command := exec.Command(launch.ProgramPath, launch.Arguments...) // #nosec G204 -- the caller's own program and arguments as an argv, no shell
	command.Env = EnvironmentWithout(launch.Environment, agent.EnvironmentToken)
	command.Stdin, command.Stdout, command.Stderr = input, logFile, logFile
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("cannot start %s: %w", launch.ProgramPath, err)
	}
	started := &detachedProcess{command: command, exited: make(chan int, 1), logPath: launch.LogPath, logOffset: logInfo.Size()}
	go func() {
		// Waited for, so it never lingers once ended.
		_ = command.Wait()
		started.exited <- ExitCode(command.ProcessState)
		close(started.exited)
	}()
	return started, nil
}

// IsAlive says whether the process exists, also when it belongs to someone else.
func (p *DetachedProcessProxy) IsAlive(processID int) bool {
	err := syscall.Kill(processID, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// detachedProcess is one program Start started.
type detachedProcess struct {
	command   *exec.Cmd
	exited    chan int
	logPath   string
	logOffset int64
}

func (d *detachedProcess) ProcessID() int { return d.command.Process.Pid }

func (d *detachedProcess) Exited() <-chan int { return d.exited }

// NewOutput reads the log from where it ended when the program started; a log it cannot read gives no output.
func (d *detachedProcess) NewOutput() string {
	logFile, err := os.Open(d.logPath)
	if err != nil {
		return ""
	}
	defer func() { _ = logFile.Close() }()
	output, _ := io.ReadAll(io.NewSectionReader(logFile, d.logOffset, 1<<62))
	return string(output)
}

func (d *detachedProcess) Terminate() { _ = d.command.Process.Signal(syscall.SIGTERM) }

func (d *detachedProcess) Kill() { _ = d.command.Process.Kill() }
