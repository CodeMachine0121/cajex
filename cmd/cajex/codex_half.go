package main

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/process"
)

const (
	codexServerLookDelay = 50 * time.Millisecond
	// codexEndLimit is how long one half may take to end after it was asked to, before it is ended.
	codexEndLimit      = 2 * time.Second
	codexRemoteOption  = "--remote"
	codexResumeCommand = "resume"
)

// codexHalf is one of the two programs a Codex agent runs as: its server or its terminal UI.
type codexHalf struct {
	command *exec.Cmd
	// ended closes when the program has ended.
	ended chan struct{}
}

// newCodexHalf starts the program and waits for its end, so that it never lingers.
func newCodexHalf(command *exec.Cmd) (*codexHalf, error) {
	if err := command.Start(); err != nil {
		return nil, err
	}
	half := &codexHalf{command: command, ended: make(chan struct{})}
	go func() {
		_ = command.Wait()
		close(half.ended)
	}()
	return half, nil
}

// End asks the program to end, and ends it when it does not.
func (h *codexHalf) End() {
	_ = h.command.Process.Signal(syscall.SIGTERM)
	select {
	case <-h.ended:
	case <-time.After(codexEndLimit):
		_ = h.command.Process.Kill()
		<-h.ended
	}
}

// ExitCode is the code of the program, once it has ended.
func (h *codexHalf) ExitCode() int { return process.ExitCode(h.command.ProcessState) }

// codexArguments are the arguments of an agent's Codex UI.
type codexArguments []string

// WithServer puts the option that says which server to use where Codex reads it: behind its own sub-command.
func (a codexArguments) WithServer(option ...string) codexArguments {
	place := 0
	if len(a) > 0 && a[0] == codexResumeCommand {
		place = 1
	}
	return slices.Insert(slices.Clone(a), place, option...)
}

// ForServer are the arguments of the agent's own server at the socket. It gets the configuration overrides and the hook
// trust of the UI, since it is the server that runs the agent tools and the hooks, and then the settings meant for it
// alone.
func (a codexArguments) ForServer(socket string, settings []string) []string {
	arguments := []string{"app-server", "--listen", codex.SocketScheme + socket}
	for index, argument := range a {
		if argument == "--" {
			break
		}
		switch {
		case argument == codex.HookTrustOption:
			arguments = append(arguments, argument)
		case argument == "-c" && index+1 < len(a):
			arguments = append(arguments, argument, a[index+1])
		}
	}
	return append(arguments, settings...)
}

// codexServer is how an agent's own Codex server is started: where it listens, the program, the settings meant for it
// alone, and how long it may take until it takes connections.
type codexServer struct {
	socket   string
	program  string
	settings []string
	patience time.Duration
}

// Start starts the server of the UI with the arguments and waits, as long as patience lasts, until it takes connections.
func (s codexServer) Start(arguments codexArguments) (*codexHalf, error) {
	// A socket left by the agent's run before a restart would refuse the new server.
	if err := os.Remove(s.socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	output, err := os.OpenFile(filepath.Join(filepath.Dir(s.socket), codex.ServerLogFileName), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- in the agent's own files folder
	if err != nil {
		return nil, err
	}
	defer func() { _ = output.Close() }()
	command := exec.Command(s.program, arguments.ForServer(s.socket, s.settings)...) // #nosec G204 -- the agent's own program, as Cajex was told to run it
	command.Stdout, command.Stderr = output, output
	server, err := newCodexHalf(command)
	if err != nil {
		return nil, err
	}
	limit := time.After(s.patience)
	for {
		if connection, err := net.Dial("unix", s.socket); err == nil {
			_ = connection.Close()
			return server, nil
		}
		select {
		case <-server.ended:
			return nil, errors.New("the server of Codex ended at once")
		case <-limit:
			server.End()
			return nil, errors.New("the server of Codex did not start in time")
		case <-time.After(codexServerLookDelay):
		}
	}
}
