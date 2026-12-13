// Package pty starts agent programs in a pseudo terminal, each in its own session and process group.
package pty

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"syscall"

	creackpty "github.com/creack/pty"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

const terminalType = "TERM=xterm-256color"

// ProcessProxy implements agent.IProcessProxy with a pseudo terminal.
type ProcessProxy struct{}

// NewProcessProxy creates the proxy.
func NewProcessProxy() *ProcessProxy {
	return &ProcessProxy{}
}

// Start runs the program in a new session, so its pid is also its process group id and a group signal reaches
// everything it started. The environment is the daemon's, plus the terminal type, plus the extra settings (which win).
func (p *ProcessProxy) Start(spec agent.ProcessSpecDto) (agent.IRunningProcess, error) {
	info, err := os.Stat(spec.WorkingDirectory)
	if err != nil || !info.IsDir() {
		return nil, agent.ErrWorkingDirectoryMissing
	}

	environment := map[string]string{}
	keys := []string{}
	extras := make([]string, 0, len(spec.Environment))
	for key, value := range spec.Environment {
		extras = append(extras, key+"="+value)
	}
	sort.Strings(extras)
	for _, entry := range append(append(os.Environ(), terminalType), extras...) {
		key, value, _ := strings.Cut(entry, "=")
		if _, seen := environment[key]; !seen {
			keys = append(keys, key)
		}
		environment[key] = value
	}
	merged := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, overridden := spec.Environment[key]; overridden && value == "" {
			continue
		}
		merged = append(merged, key+"="+environment[key])
	}

	command := exec.Command(spec.Command, spec.Arguments...) // #nosec G204 -- starting the program the Developer asked for is what this proxy is for; no shell
	command.Dir = spec.WorkingDirectory
	command.Env = merged
	terminal, programSide, err := creackpty.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", agent.ErrCannotStart, err)
	}
	if err := creackpty.Setsize(terminal, &creackpty.Winsize{Cols: uint16(spec.Size.Columns), Rows: uint16(spec.Size.Rows)}); err != nil {
		_, _ = terminal.Close(), programSide.Close()
		return nil, fmt.Errorf("%w: %w", agent.ErrCannotStart, err)
	}
	command.Stdin, command.Stdout, command.Stderr = programSide, programSide, programSide
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := command.Start(); err != nil {
		_, _ = terminal.Close(), programSide.Close()
		return nil, fmt.Errorf("%w: %w", agent.ErrCannotStart, err)
	}
	// The daemon keeps its own handle on the program's side of the terminal until the program has ended. If the
	// program's exit closed the last handle, macOS could throw away output the daemon had not read yet; closing it
	// only after the exit is what ends the output (Read returns io.EOF once everything written has been read).
	exited := make(chan struct{})
	go func() {
		_ = command.Wait()
		_ = programSide.Close()
		close(exited)
	}()
	return &runningProcess{command: command, terminal: terminal, exited: exited}, nil
}

// runningProcess is one program with its pseudo terminal.
type runningProcess struct {
	command  *exec.Cmd
	terminal *os.File
	exited   chan struct{}
}

// Read returns terminal output; the terminal hanging up (EIO on Linux) is the end of the output.
func (r *runningProcess) Read(p []byte) (int, error) {
	count, err := r.terminal.Read(p)
	if errors.Is(err, syscall.EIO) {
		return count, io.EOF
	}
	return count, err
}

// Write sends keystrokes to the program; a released terminal means the agent is no longer running.
func (r *runningProcess) Write(p []byte) (int, error) {
	count, err := r.terminal.Write(p)
	if errors.Is(err, os.ErrClosed) {
		return count, agent.ErrAgentNotRunning
	}
	return count, err
}

// Resize changes the terminal size.
func (r *runningProcess) Resize(size agent.TerminalSizeVo) error {
	err := creackpty.Setsize(r.terminal, &creackpty.Winsize{Cols: uint16(size.Columns), Rows: uint16(size.Rows)})
	if errors.Is(err, os.ErrClosed) || errors.Is(err, syscall.EBADF) {
		return agent.ErrAgentNotRunning
	}
	return err
}

// Signal reaches the whole process group; a group that is already gone is not an error. A hang-up reaches the whole
// session as well: an interactive shell runs each job in a process group of its own and is meant to pass the hang-up
// on, but not every shell does (dash, the /bin/sh of Debian and Ubuntu, does not).
func (r *runningProcess) Signal(signal agent.ProcessSignal) error {
	operatingSystemSignal := map[agent.ProcessSignal]syscall.Signal{
		agent.ProcessSignalTerminate: syscall.SIGTERM,
		agent.ProcessSignalKill:      syscall.SIGKILL,
		agent.ProcessSignalPause:     syscall.SIGSTOP,
		agent.ProcessSignalResume:    syscall.SIGCONT,
		agent.ProcessSignalHangUp:    syscall.SIGHUP,
	}[signal]
	if signal == agent.ProcessSignalHangUp {
		for _, member := range sessionMembers(r.command.Process.Pid) {
			_ = syscall.Kill(member, operatingSystemSignal)
		}
	}
	err := syscall.Kill(-r.command.Process.Pid, operatingSystemSignal)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// HangUpSession sends SIGHUP to every process the session still holds, found afresh. A session with a leader is left
// alone: either the program still runs, or its number now belongs to another program that leads a session of its own.
// The program's own process group is never signalled for the same reason.
func (r *runningProcess) HangUpSession() {
	sessionID := r.command.Process.Pid
	members := sessionMembers(sessionID)
	if slices.Contains(members, sessionID) {
		return
	}
	for _, member := range members {
		_ = syscall.Kill(member, syscall.SIGHUP)
	}
}

// Wait blocks until the program ends; a signal death reads as 128 plus the signal number.
func (r *runningProcess) Wait() int {
	<-r.exited
	status, ok := r.command.ProcessState.Sys().(syscall.WaitStatus)
	if ok && status.Signaled() {
		return 128 + int(status.Signal())
	}
	return r.command.ProcessState.ExitCode()
}

// ProcessID is the program's process identifier; Setsid makes it the session and process group leader too.
func (r *runningProcess) ProcessID() int {
	return r.command.Process.Pid
}

// Close releases the terminal.
func (r *runningProcess) Close() error {
	return r.terminal.Close()
}
