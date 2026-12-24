package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/tui"
)

// runTui opens the terminal UI against the daemon and returns the process exit code.
func runTui(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex tui", flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", homeFlagUsage)
	if err := flags.Parse(args); err != nil {
		return 2
	}

	// The UI opens on a running Daemon: one is started in the background when none answers, and it keeps running
	// after the UI ends. It inherits the environment, so every CAJEX_* setting applies to it.
	home, _, err := prepareHome(*chosenHome)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex tui: %v\n", err)
		return 1
	}
	settings := []string{}
	if *chosenHome != "" {
		settings = append(settings, "--home", *chosenHome)
	}
	started, ok := startBackgroundDaemon(home, settings, "cajex tui", stderr)
	if !ok {
		return 1
	}
	if started.Status == daemon.DaemonStartStatusStarted {
		_, _ = fmt.Fprintf(stderr, "cajex tui: started the daemon (pid %d, log %s)\n", started.ProcessID, started.LogPath)
	}
	model := tui.New(tui.Config{
		HTTPClient:    uds.NewHTTPClient(home.SocketPath()),
		BaseURL:       daemonclient.BaseURL,
		SocketPath:    home.SocketPath(),
		MacOptionKeys: runtime.GOOS == "darwin",
	})
	// The output keeps the cursor hidden over a program that draws its own (Junie) while still moving it to the cell
	// where an input method composes.
	output := tui.NewTerminalCursorVisibilityOutput(os.Stdout, model)
	if _, err := tea.NewProgram(model, tea.WithOutput(output)).Run(); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex tui: %v\n", err)
		return 1
	}
	return 0
}
