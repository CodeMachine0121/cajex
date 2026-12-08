package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"

	"connectrpc.com/connect"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

const worktreeUsage = `usage: cajex worktree <create|list|remove> [flags]

  create <repository> <owner-name> [--base <branch>]   cut a new worktree
  list <repository>                                    list the repository's worktrees
  remove <worktree-id> [--force]                       remove a worktree

all sub-commands accept --home <folder>
`

// parseInterspersed parses flags that may sit before or after the positional arguments and returns the positionals.
func parseInterspersed(flags *flag.FlagSet, args []string) ([]string, error) {
	flags.SetOutput(io.Discard)
	positionals := []string{}
	for {
		if err := flags.Parse(args); err != nil {
			return nil, err
		}
		if flags.NArg() == 0 {
			return positionals, nil
		}
		positionals = append(positionals, flags.Arg(0))
		args = flags.Args()[1:]
	}
}

// runWorktree is the client of the daemon's worktree service and returns the exit code.
func runWorktree(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, worktreeUsage)
		return 2
	}
	subCommand := args[0]
	flags := flag.NewFlagSet("cajex worktree "+subCommand, flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	var baseBranch *string
	var force *bool
	var wantedPositionals int
	switch subCommand {
	case "create":
		baseBranch = flags.String("base", "", "base branch (default: the repository's current branch)")
		wantedPositionals = 2
	case "list":
		wantedPositionals = 1
	case "remove":
		force = flags.Bool("force", false, "discard unsaved edits")
		wantedPositionals = 1
	default:
		_, _ = io.WriteString(stderr, worktreeUsage)
		return 2
	}
	positionals, err := parseInterspersed(flags, args[1:])
	if err != nil || len(positionals) != wantedPositionals {
		_, _ = io.WriteString(stderr, worktreeUsage)
		return 2
	}

	userHome, _ := os.UserHomeDir()
	socketPath := daemon.NewHomeDomain(*chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	client := worktreev1connect.NewWorktreeServiceClient(uds.NewHTTPClient(socketPath), "http://cajex")
	ctx := context.Background()

	var callErr error
	switch subCommand {
	case "create":
		repositoryPath, absErr := filepath.Abs(positionals[0])
		if absErr != nil {
			_, _ = fmt.Fprintf(stderr, "cajex worktree: %v\n", absErr)
			return 1
		}
		response, err := client.CreateWorktree(ctx, connect.NewRequest(&worktreev1.CreateWorktreeRequest{
			RepositoryPath: repositoryPath, OwnerName: positionals[1], BaseBranch: *baseBranch,
		}))
		callErr = err
		if err == nil {
			created := response.Msg.GetWorktree()
			_, _ = fmt.Fprintf(stdout, "worktree %s\nfolder %s\nbranch %s\nbase %s\n",
				created.GetWorktreeId(), created.GetCheckoutPath(), created.GetBranch(), created.GetBaseBranch())
		}
	case "list":
		repositoryPath, absErr := filepath.Abs(positionals[0])
		if absErr != nil {
			_, _ = fmt.Fprintf(stderr, "cajex worktree: %v\n", absErr)
			return 1
		}
		response, err := client.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repositoryPath}))
		callErr = err
		if err == nil {
			for _, listed := range response.Msg.GetWorktrees() {
				_, _ = fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n",
					listed.GetWorktreeId(), listed.GetOwnerName(), listed.GetBranch(), listed.GetBaseBranch(), listed.GetCheckoutPath())
			}
		}
	case "remove":
		_, err := client.RemoveWorktree(ctx, connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: positionals[0], Force: *force}))
		callErr = err
		if err == nil {
			_, _ = fmt.Fprintf(stdout, "removed %s\n", positionals[0])
		}
	}
	if callErr == nil {
		return 0
	}

	var dialErr *net.OpError
	if connect.CodeOf(callErr) == connect.CodeUnavailable || errors.As(callErr, &dialErr) {
		_, _ = fmt.Fprintf(stderr, "cajex worktree: cannot reach the cajex daemon at %s\n", socketPath)
		return 1
	}
	var connectErr *connect.Error
	if errors.As(callErr, &connectErr) {
		_, _ = fmt.Fprintf(stderr, "cajex worktree: %s\n", connectErr.Message())
		return 1
	}
	_, _ = fmt.Fprintf(stderr, "cajex worktree: %v\n", callErr)
	return 1
}
