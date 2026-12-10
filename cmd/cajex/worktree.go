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
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

const worktreeUsage = `usage: cajex worktree <create|list|remove|merge|diff> [flags]

  create <folder> <owner-name> [--branch <branch>] [--base <branch>]
                                                       cut a worktree of the repository holding <folder> (inside a
                                                       project): --branch starts or takes over that branch
  list <repository>                                    list the repository's worktrees
  remove <worktree-id> [--force]                       remove a worktree
  merge <worktree-id> [--message <text>] [--remove]    merge a worktree into its base branch as one change
  diff <worktree-id>                                   summarise what a worktree changed
  changes <project> <worktree-id> [--scope all|committed|uncommitted] [--ignore-whitespace]
          [--file <path> [--large] [--lines FROM-TO]]  list what a worktree changed, or read one file's changes
  viewed <project> <worktree-id> <path> [--unmark]     mark a changed file viewed, or withdraw the mark

all sub-commands accept --home <folder>
`

// mergedCommitDisplayLength is how many characters of a change id the merge command prints.
const mergedCommitDisplayLength = 12

// printDiffSummary writes one tab-separated line per file and git's closing totals line; no files print nothing.
func printDiffSummary(stdout io.Writer, files []*worktreev1.FileChange) {
	if len(files) == 0 {
		return
	}
	var added, removed int32
	for _, file := range files {
		added += file.GetAddedLines()
		removed += file.GetRemovedLines()
		if file.GetBinary() {
			_, _ = fmt.Fprintf(stdout, "-\t-\t%s\n", file.GetPath())
			continue
		}
		_, _ = fmt.Fprintf(stdout, "%d\t%d\t%s\n", file.GetAddedLines(), file.GetRemovedLines(), file.GetPath())
	}
	_, _ = fmt.Fprintf(stdout, "%s, %s, %s\n",
		pluralised(len(files), "file changed", "files changed"),
		pluralised(int(added), "insertion(+)", "insertions(+)"),
		pluralised(int(removed), "deletion(-)", "deletions(-)"))
}

func pluralised(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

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
	switch subCommand {
	case "changes":
		return runWorktreeChanges(args[1:], stdout, stderr)
	case "viewed":
		return runWorktreeViewed(args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("cajex worktree "+subCommand, flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	var baseBranch, branch *string
	var force, removeAfterMerge *bool
	var mergeMessage *string
	var wantedPositionals int
	switch subCommand {
	case "create":
		baseBranch = flags.String("base", "", "base branch (default: the repository's current branch)")
		branch = flags.String("branch", "", "branch to work on: started when missing, taken over when it exists (default: cajex/<owner>)")
		wantedPositionals = 2
	case "list":
		wantedPositionals = 1
	case "remove":
		force = flags.Bool("force", false, "discard unsaved edits")
		wantedPositionals = 1
	case "merge":
		mergeMessage = flags.String("message", "", "message of the merged change (default: names the owner)")
		removeAfterMerge = flags.Bool("remove", false, "remove the worktree after a successful merge")
		wantedPositionals = 1
	case "diff":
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

	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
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
			RepositoryPath: repositoryPath, OwnerName: positionals[1], BaseBranch: *baseBranch, Branch: *branch,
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
	case "merge":
		response, err := client.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{
			WorktreeId: positionals[0], Message: *mergeMessage, Remove: *removeAfterMerge,
		}))
		callErr = err
		if err == nil && response.Msg.GetOutcome() == worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT {
			_, _ = fmt.Fprintln(stdout, "conflict: nothing was merged")
			var sanitizer terminaltext.TerminalTextSanitizer // file names come from git and may hold terminal sequences
			for _, conflicting := range response.Msg.GetConflictingPaths() {
				_, _ = fmt.Fprintln(stdout, sanitizer.SanitizeLine(conflicting))
			}
			return 1
		}
		if err == nil {
			mergedCommit := response.Msg.GetMergedCommit()
			_, _ = fmt.Fprintf(stdout, "merged %s into %s as %s\n", positionals[0], response.Msg.GetBaseBranch(), mergedCommit[:min(len(mergedCommit), mergedCommitDisplayLength)])
			if response.Msg.GetRemoved() {
				_, _ = fmt.Fprintf(stdout, "removed %s\n", positionals[0])
			}
		}
	case "diff":
		response, err := client.DiffWorktree(ctx, connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: positionals[0]}))
		callErr = err
		if err == nil {
			printDiffSummary(stdout, response.Msg.GetFiles())
		}
	}
	return reportWorktreeCallError(callErr, socketPath, stderr)
}

// reportWorktreeCallError turns the end of a daemon call into the exit code: 0 for success, else the refusal on stderr and 1.
func reportWorktreeCallError(callErr error, socketPath string, stderr io.Writer) int {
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
