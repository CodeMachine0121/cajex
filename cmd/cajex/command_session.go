package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

// homeFlagUsage describes --home, which every command that talks to the Daemon takes.
const homeFlagUsage = "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)"

// commandSession is one command's way to the Daemon: where it listens, and how a failed call is told.
type commandSession struct {
	commandName string
	socketPath  string
	httpClient  *http.Client
	stdout      io.Writer
	stderr      io.Writer
}

// newCommandSession finds the Daemon through the home folder the flags chose.
func newCommandSession(commandName, chosenHome string, stdout, stderr io.Writer) commandSession {
	socketPath := homeOf(chosenHome).SocketPath()
	return commandSession{
		commandName: commandName, socketPath: socketPath, httpClient: uds.NewHTTPClient(socketPath),
		stdout: stdout, stderr: stderr,
	}
}

// describeFailure is what a failed call ends with. The Daemon's reason may name a file or a folder, so it is made safe to
// show.
func (s commandSession) describeFailure(err error) string {
	translated := rpcerror.FromClient(err)
	if errors.Is(translated, rpcerror.ErrUnreachable) {
		return fmt.Sprintf("cajex %s: cannot reach the cajex daemon at %s", s.commandName, s.socketPath)
	}
	return fmt.Sprintf("cajex %s: %s", s.commandName, terminaltext.TerminalTextSanitizer{}.Sanitize(translated.Error()))
}

// reportFailure tells why the command failed and returns its exit code.
func (s commandSession) reportFailure(err error) int {
	_, _ = fmt.Fprintln(s.stderr, s.describeFailure(err))
	return 1
}

// homeOf is the Cajex Home the flags chose. Without a user's home folder the Daemon refused to start, so a command goes
// on and reports that it cannot reach it.
func homeOf(chosen string) daemon.HomeDomain {
	userHome, _ := userHomeFolder()
	return daemon.NewHomeDomain(chosen, os.Getenv(orchestrator.EnvironmentHome), userHome)
}
