// Command cajex is the single Cajex binary: the Daemon, and every client of it (the terminal UI, the commands for the
// Developer, and those an agent's program runs).
package main

import (
	"fmt"
	"io"
	"os"
	"os/user"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
)

const usage = `usage: cajex <command>

commands:
  daemon    start or stop the Cajex daemon
  tui       open the terminal UI
  worktree  manage git worktrees
  agent     manage agents (start, list, stop, logs)
  board     manage boards (list, open, close)
  attach    attach to an agent session
  mcp       run the agent bridge (stdio MCP server)
  inbox     show the calling agent's unread messages
  orchestrator  act as an agent: spawn, list, send, report
  project   manage registered projects
  remote    manage Tailscale remote access and paired mobile devices
  freeze    freeze agents (kill switch)
  thaw      resume frozen agents
  messages  list a project's agent messages
  version   print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches the sub-command and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, usage)
		return 2
	}
	switch command := args[0]; command {
	case "daemon":
		return runDaemon(args[1:], stdout, stderr)
	case "project":
		return runProject(args[1:], stdout, stderr)
	case "remote":
		return runRemote(args[1:], stdout, stderr)
	case "worktree":
		return runWorktree(args[1:], stdout, stderr)
	case "agent":
		return runAgent(args[1:], os.Stdin, stdout, stderr)
	case "board":
		return runBoard(args[1:], stdout, stderr)
	case "mcp":
		return runMcp(args[1:], os.Stdin, stdout, stderr)
	case "inbox":
		return runInbox(args[1:], os.Stdin, stdout, stderr)
	case "orchestrator":
		return runOrchestrator(args[1:], stdout, stderr)
	case "freeze":
		return runFreeze(args[1:], stdout, stderr)
	case "thaw":
		return runThaw(args[1:], stdout, stderr)
	case "messages":
		return runMessages(args[1:], stdout, stderr)
	case "tui":
		return runTui(args[1:], stderr)
	case "version":
		_, _ = fmt.Fprintf(stdout, "cajex %s\n", version)
		return 0
	case "attach":
		return runAttach(args[1:], os.Stdin, os.Stdout, stderr)
	case codex.HostCommand:
		// Run by Cajex itself for a Codex agent, so it is not part of the usage.
		return runCodexHost(args[1:], stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "cajex: unknown command %q\n\n%s", command, usage)
		return 2
	}
}

// userHomeFolder is the Developer's home folder: $HOME, else the account's home folder from the system. Every
// sub-command finds the default Cajex home through it, so the CLI and the daemon always agree on it.
func userHomeFolder() (string, error) {
	home, err := os.UserHomeDir()
	if err == nil {
		return home, nil
	}
	account, accountErr := user.Current()
	if accountErr != nil || account.HomeDir == "" {
		return "", err
	}
	return account.HomeDir, nil
}
