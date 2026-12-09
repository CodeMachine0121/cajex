package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/tui"
)

// runTui opens the terminal UI against the daemon and returns the process exit code.
func runTui(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex tui", flag.ContinueOnError)
	flags.SetOutput(stderr)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	userHome, _ := os.UserHomeDir()
	home := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome)
	executable, err := os.Executable()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex tui: %v\n", err)
		return 1
	}

	model := tui.New(tui.Config{
		HTTPClient:     uds.NewHTTPClient(home.SocketPath()),
		BaseURL:        "http://cajex",
		SocketPath:     home.SocketPath(),
		Home:           home.Directory(),
		ExecutablePath: executable,
		MergeEnabled:   true,
		MacOptionKeys:  runtime.GOOS == "darwin",
	})
	if _, err := tea.NewProgram(model).Run(); err != nil {
		_, _ = fmt.Fprintf(stderr, "cajex tui: %v\n", err)
		return 1
	}
	return 0
}
