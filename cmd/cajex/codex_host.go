package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
)

const (
	codexHostUsage = "usage: cajex codex-host --socket <path> [-c <setting of the server>]... <codex> [arguments]\n"
	// codexServerStartLimit is how long Codex's server may take before the agent's Codex runs without one.
	codexServerStartLimit = 10 * time.Second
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
	program, arguments := rest[0], codexArguments(rest[1:])

	// What ends the agent goes to its whole process group, so the UI gets it as well and decides; a signal sent to the
	// host alone is passed on. The interrupt keys belong to the UI.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT)
	defer signal.Stop(signals)

	// Without a server this never closes.
	serverEnded := make(chan struct{})
	server, err := codexServer{socket: socket, program: program, settings: serverSettings, patience: codexServerStartLimit}.Start(arguments)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex: this agent cannot be woken: %v\n", err)
		// The UI soon covers the terminal; the log keeps the reason.
		if log, logErr := os.OpenFile(filepath.Join(filepath.Dir(socket), codex.ServerLogFileName), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); logErr == nil { // #nosec G304 G703 -- in the agent's own files folder
			_, _ = fmt.Fprintf(log, "cajex: this agent cannot be woken: %v\n", err)
			_ = log.Close()
		}
		arguments = arguments.WithServer(codex.PrivateOption)
	} else {
		arguments = arguments.WithServer(codexRemoteOption, codex.SocketScheme+socket)
		serverEnded = server.ended
		defer server.End()
	}

	command := exec.Command(program, arguments...) // #nosec G204 -- the agent's own program, as Cajex was told to run it
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	terminal, err := newCodexHalf(command)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex: cannot run %s: %v\n", program, err)
		return 1
	}
	for {
		select {
		case received := <-signals:
			if received == syscall.SIGTERM || received == syscall.SIGHUP {
				_ = command.Process.Signal(received)
			}
		case <-serverEnded:
			terminal.End()
		case <-terminal.ended:
		}
		select {
		case <-terminal.ended:
			return terminal.ExitCode()
		default:
		}
	}
}
