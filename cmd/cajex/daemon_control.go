package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/process"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const daemonUsage = `usage: cajex daemon <start|stop> [flags]

actions:
  start  start the Cajex daemon in the background (run "cajex daemon start -h" for its settings)
  stop   stop the running Cajex daemon
`

// daemonControlTiming bounds `cajex daemon start|stop` and the start `cajex tui` makes.
var daemonControlTiming = daemon.ControlTimingVo{
	StartLimit: 15 * time.Second, StopLimit: 30 * time.Second, KillGrace: 5 * time.Second, PollInterval: 50 * time.Millisecond,
}

// daemonControl is the one way the CLI and the TUI start and stop the Daemon; the use case and its proxies are
// stateless, so one instance serves every command.
var daemonControl = daemon.NewDaemonControlUseCase(daemonclient.NewDaemonControlProxy(), process.NewDetachedProcessProxy(), daemonControlTiming)

// runDaemon dispatches `cajex daemon start|stop` (and the hidden serve the started Daemon runs) and returns the exit
// code.
func runDaemon(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, daemonUsage)
		return 2
	}
	switch args[0] {
	case "start":
		return startDaemon(args[1:], stdout, stderr)
	case "stop":
		return stopDaemon(args[1:], stdout, stderr)
	case "serve":
		return serveDaemon(args[1:], stderr)
	default:
		_, _ = io.WriteString(stderr, daemonUsage)
		return 2
	}
}

// startDaemon validates the settings, then starts the Daemon in the background with them unless one already runs.
func startDaemon(args []string, stdout, stderr io.Writer) int {
	settings, ok := parseDaemonSettings("cajex daemon start", args, stderr)
	if !ok {
		return 2
	}
	home, _, err := prepareHome(settings.chosenHome)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	}
	started, ok := startBackgroundDaemon(home, args, "cajex daemon", stderr)
	if !ok {
		return 1
	}
	if started.Status == daemon.DaemonStartStatusAlreadyRunning {
		_, _ = fmt.Fprintf(stdout, "cajex daemon is already running (home %s)\n", home.Directory())
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "cajex daemon started (pid %d, home %s, log %s)\n", started.ProcessID, home.Directory(), started.LogPath)
	return 0
}

// startBackgroundDaemon starts the home's Daemon detached, running `cajex daemon serve` with the settings, unless one
// already answers. A failure is reported on stderr after the prefix and gives false.
func startBackgroundDaemon(home daemon.HomeDomain, settings []string, prefix string, stderr io.Writer) (daemon.DaemonStartDto, bool) {
	programPath, err := runningProgramPath()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", prefix, err)
		return daemon.DaemonStartDto{}, false
	}
	started, err := daemonControl.Start(context.Background(), daemon.StartDaemonDto{
		Home: home, ProgramPath: programPath, Arguments: append([]string{"daemon", "serve"}, settings...), Environment: os.Environ(),
	})
	var exitedEarly *daemon.DaemonExitedEarlyError
	switch {
	case err == nil:
		return started, true
	case errors.As(err, &exitedEarly):
		_, _ = fmt.Fprintf(stderr, "%s: the daemon did not start (exit %d); log %s\n", prefix, exitedEarly.ExitCode, home.LogPath())
		if exitedEarly.Output != "" {
			_, _ = io.WriteString(stderr, strings.TrimSuffix(terminaltext.TerminalTextSanitizer{}.Sanitize(exitedEarly.Output), "\n")+"\n")
		}
	case errors.Is(err, daemon.ErrDaemonStartTimedOut):
		_, _ = fmt.Fprintf(stderr, "%s: the daemon did not answer within %s; log %s\n", prefix, daemonControlTiming.StartLimit, home.LogPath())
	default:
		_, _ = fmt.Fprintf(stderr, "%s: %v\n", prefix, err)
	}
	return daemon.DaemonStartDto{}, false
}

// stopDaemon asks the home's Daemon to stop and returns once it has ended.
func stopDaemon(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex daemon stop", flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so nothing answers
	home := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome)
	stopped, err := daemonControl.Stop(context.Background(), home)
	switch {
	case errors.Is(err, daemon.ErrDaemonStopTimedOut):
		_, _ = fmt.Fprintf(stderr, "cajex daemon: the daemon did not end within %s (pid %d)\n", daemonControlTiming.StopLimit, stopped.ProcessID)
		return 1
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "cajex daemon: %v\n", err)
		return 1
	case stopped.Status == daemon.DaemonStopStatusNotRunning:
		_, _ = fmt.Fprintf(stdout, "cajex daemon is not running (home %s)\n", home.Directory())
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "cajex daemon stopped (home %s)\n", home.Directory())
	return 0
}
