package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
)

const (
	codexHostUsage = "usage: cajex codex-host --socket <path> [-c <setting of the server>]... <codex> [arguments]\n"
	// codexServerStartLimit is how long Codex's server may take before the agent's Codex runs without one.
	codexServerStartLimit = 10 * time.Second
	codexServerLookDelay  = 50 * time.Millisecond
	// codexEndLimit is how long one half may take to end after it was asked to, before it is ended.
	codexEndLimit      = 2 * time.Second
	codexRemoteOption  = "--remote"
	codexResumeCommand = "resume"
	// codexHookTrustOption lets the hooks Cajex sets run without a review.
	codexHookTrustOption = "--dangerously-bypass-hook-trust"
)

// runCodexHost runs one Codex agent: a server of its own at the socket, through which it can be reached from outside,
// and Codex's terminal UI connected to it. Both are direct children in the agent's process group. When either ends, the
// other is ended, and the exit code is the UI's. A Codex whose server does not come up runs without one, and never on
// the shared background server, where its commands would run outside the agent: it works, only it cannot be woken. A
// Codex that does not know how to stay off the shared server refuses to start.
func runCodexHost(args []string, stderr io.Writer) int {
	if len(args) < 3 || args[0] != "--socket" {
		_, _ = io.WriteString(stderr, codexHostUsage)
		return 2
	}
	socket, rest := args[1], args[2:]
	serverSettings := []string{}
	for len(rest) > 2 && rest[0] == "-c" {
		serverSettings, rest = append(serverSettings, rest[:2]...), rest[2:]
	}
	program, arguments := rest[0], rest[1:]

	// What ends the agent goes to its whole process group, so the UI gets it as well and decides; a signal sent to the
	// host alone is passed on. The interrupt keys belong to the UI.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT)
	defer signal.Stop(signals)

	// withServer puts the option that says which server to use where Codex reads it: behind its own sub-command.
	withServer := func(option ...string) []string {
		place := 0
		if len(arguments) > 0 && arguments[0] == codexResumeCommand {
			place = 1
		}
		return slices.Insert(slices.Clone(arguments), place, option...)
	}
	server, serverEnded, err := startCodexServer(socket, program, arguments, serverSettings, codexServerStartLimit)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex: this agent cannot be woken: %v\n", err)
		// The UI soon covers the terminal; the log keeps the reason.
		if log, logErr := os.OpenFile(filepath.Join(filepath.Dir(socket), codex.ServerLogFileName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); logErr == nil { // #nosec G304 G703 -- in the agent's own files folder
			_, _ = fmt.Fprintf(log, "cajex: this agent cannot be woken: %v\n", err)
			_ = log.Close()
		}
		arguments = withServer(codex.PrivateOption)
	} else {
		arguments = withServer(codexRemoteOption, "unix://"+socket)
		defer func() { endCodexHalf(server, serverEnded) }()
	}

	terminal := exec.Command(program, arguments...) // #nosec G204 -- the agent's own program, as Cajex was told to run it
	terminal.Stdin, terminal.Stdout, terminal.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := terminal.Start(); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex: cannot run %s: %v\n", program, err)
		return 1
	}
	terminalEnded := make(chan struct{})
	go func() {
		_ = terminal.Wait()
		close(terminalEnded)
	}()
	for {
		select {
		case received := <-signals:
			if received == syscall.SIGTERM || received == syscall.SIGHUP {
				_ = terminal.Process.Signal(received)
			}
		case <-serverEnded:
			endCodexHalf(terminal, terminalEnded)
		case <-terminalEnded:
		}
		select {
		case <-terminalEnded:
			if status, ok := terminal.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				return 128 + int(status.Signal())
			}
			return terminal.ProcessState.ExitCode()
		default:
		}
	}
}

// startCodexServer starts the agent's own server and waits, as long as patience lasts, until it takes connections. It
// gets the configuration overrides and the hook trust of the UI, since it is the server that runs the agent tools and
// the hooks, and then the settings meant for it alone. The channel closes when the server has ended; without a server it never does.
func startCodexServer(socket, program string, arguments, settings []string, patience time.Duration) (*exec.Cmd, <-chan struct{}, error) {
	// A socket left by the agent's run before a restart would refuse the new server.
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	output, err := os.OpenFile(filepath.Join(filepath.Dir(socket), codex.ServerLogFileName), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // #nosec G304 -- in the agent's own files folder
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = output.Close() }()
	serverArguments := []string{"app-server", "--listen", "unix://" + socket}
	for index, argument := range arguments {
		if argument == "--" {
			break
		}
		switch {
		case argument == codexHookTrustOption:
			serverArguments = append(serverArguments, argument)
		case argument == "-c" && index+1 < len(arguments):
			serverArguments = append(serverArguments, argument, arguments[index+1])
		}
	}
	serverArguments = append(serverArguments, settings...)
	server := exec.Command(program, serverArguments...) // #nosec G204 -- the agent's own program, as Cajex was told to run it
	server.Stdout, server.Stderr = output, output
	if err := server.Start(); err != nil {
		return nil, nil, err
	}
	ended := make(chan struct{})
	go func() {
		_ = server.Wait()
		close(ended)
	}()
	limit := time.After(patience)
	for {
		if connection, err := net.Dial("unix", socket); err == nil {
			_ = connection.Close()
			return server, ended, nil
		}
		select {
		case <-ended:
			return nil, nil, errors.New("the server of Codex ended at once")
		case <-limit:
			endCodexHalf(server, ended)
			return nil, nil, errors.New("the server of Codex did not start in time")
		case <-time.After(codexServerLookDelay):
		}
	}
}

// endCodexHalf asks a half to end, and ends it when it does not.
func endCodexHalf(half *exec.Cmd, ended <-chan struct{}) {
	_ = half.Process.Signal(syscall.SIGTERM)
	select {
	case <-ended:
	case <-time.After(codexEndLimit):
		_ = half.Process.Kill()
		<-ended
	}
}
