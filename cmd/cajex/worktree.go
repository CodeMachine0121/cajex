package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"connectrpc.com/connect"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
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

// countOf is a count with the word for what is counted: "1 file changed".
func countOf(count int, singular, plural string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}
	return fmt.Sprintf("%d %s", count, plural)
}

// runWorktree runs one `cajex worktree` action against the daemon and returns the exit code.
func runWorktree(args []string, stdout, stderr io.Writer) int {
	return actionTable{
		commandName: "worktree",
		usage:       worktreeUsage,
		unreachable: unreachableDaemonVo{name: "the cajex daemon", includesBrokenConnection: true},
		actions: map[string]commandAction{
			"create":  {positionals: 2, declare: createWorktree},
			"list":    {positionals: 1, declare: listWorktrees},
			"remove":  {positionals: 1, declare: removeWorktree},
			"merge":   {positionals: 1, declare: mergeWorktree},
			"diff":    {positionals: 1, declare: diffWorktree},
			"changes": {positionals: 2, declare: showWorktreeChanges},
			"viewed":  {positionals: 3, declare: markWorktreeFileViewed},
		},
	}.run(args, stdout, stderr)
}

func createWorktree(flags *flag.FlagSet) actionRun {
	baseBranch := flags.String("base", "", "base branch (default: the repository's current branch)")
	branch := flags.String("branch", "", "branch to work on: started when missing, taken over when it exists (default: cajex/<owner>)")
	return func(session commandSession, positionals []string) error {
		repositoryPath, err := filepath.Abs(positionals[0])
		if err != nil {
			return err
		}
		client := worktreev1connect.NewWorktreeServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.CreateWorktree(context.Background(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{
			RepositoryPath: repositoryPath, OwnerName: positionals[1], BaseBranch: *baseBranch, Branch: *branch,
		}))
		if err != nil {
			return err
		}
		created := response.Msg.GetWorktree()
		var sanitizer terminaltext.TerminalTextSanitizer
		_, _ = fmt.Fprintf(session.stdout, "worktree %s\nfolder %s\nbranch %s\nbase %s\n",
			created.GetWorktreeId(), sanitizer.SanitizeLine(created.GetCheckoutPath()), sanitizer.SanitizeLine(created.GetBranch()), sanitizer.SanitizeLine(created.GetBaseBranch()))
		return nil
	}
}

func listWorktrees(*flag.FlagSet) actionRun {
	return func(session commandSession, positionals []string) error {
		repositoryPath, err := filepath.Abs(positionals[0])
		if err != nil {
			return err
		}
		client := worktreev1connect.NewWorktreeServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.ListWorktrees(context.Background(), connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repositoryPath}))
		if err != nil {
			return err
		}
		var sanitizer terminaltext.TerminalTextSanitizer
		for _, listed := range response.Msg.GetWorktrees() {
			_, _ = fmt.Fprintf(session.stdout, "%s\t%s\t%s\t%s\t%s\n",
				listed.GetWorktreeId(), sanitizer.SanitizeLine(listed.GetOwnerName()), sanitizer.SanitizeLine(listed.GetBranch()),
				sanitizer.SanitizeLine(listed.GetBaseBranch()), sanitizer.SanitizeLine(listed.GetCheckoutPath()))
		}
		return nil
	}
}

func removeWorktree(flags *flag.FlagSet) actionRun {
	force := flags.Bool("force", false, "discard unsaved edits")
	return func(session commandSession, positionals []string) error {
		client := worktreev1connect.NewWorktreeServiceClient(session.httpClient, daemonclient.BaseURL)
		if _, err := client.RemoveWorktree(context.Background(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: positionals[0], Force: *force})); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(session.stdout, "removed %s\n", positionals[0])
		return nil
	}
}

func mergeWorktree(flags *flag.FlagSet) actionRun {
	message := flags.String("message", "", "message of the merged change (default: names the owner)")
	removeAfterMerge := flags.Bool("remove", false, "remove the worktree after a successful merge")
	return func(session commandSession, positionals []string) error {
		client := worktreev1connect.NewWorktreeServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{
			WorktreeId: positionals[0], Message: *message, Remove: *removeAfterMerge,
		}))
		if err != nil {
			return err
		}
		var sanitizer terminaltext.TerminalTextSanitizer
		if response.Msg.GetOutcome() == worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT {
			_, _ = fmt.Fprintln(session.stdout, "conflict: nothing was merged")
			for _, conflicting := range response.Msg.GetConflictingPaths() {
				_, _ = fmt.Fprintln(session.stdout, sanitizer.SanitizeLine(conflicting))
			}
			return exitStatus(1)
		}
		mergedCommit := response.Msg.GetMergedCommit()
		_, _ = fmt.Fprintf(session.stdout, "merged %s into %s as %s\n", positionals[0], sanitizer.SanitizeLine(response.Msg.GetBaseBranch()), mergedCommit[:min(len(mergedCommit), mergedCommitDisplayLength)])
		if response.Msg.GetRemoved() {
			_, _ = fmt.Fprintf(session.stdout, "removed %s\n", positionals[0])
		}
		return nil
	}
}

// diffWorktree prints one tab-separated line per file and git's closing totals line; no files print nothing.
func diffWorktree(*flag.FlagSet) actionRun {
	return func(session commandSession, positionals []string) error {
		client := worktreev1connect.NewWorktreeServiceClient(session.httpClient, daemonclient.BaseURL)
		response, err := client.DiffWorktree(context.Background(), connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: positionals[0]}))
		if err != nil {
			return err
		}
		files := response.Msg.GetFiles()
		if len(files) == 0 {
			return nil
		}
		var sanitizer terminaltext.TerminalTextSanitizer
		added, removed := 0, 0
		for _, file := range files {
			added += int(file.GetAddedLines())
			removed += int(file.GetRemovedLines())
			if file.GetBinary() {
				_, _ = fmt.Fprintf(session.stdout, "-\t-\t%s\n", sanitizer.SanitizeLine(file.GetPath()))
				continue
			}
			_, _ = fmt.Fprintf(session.stdout, "%d\t%d\t%s\n", file.GetAddedLines(), file.GetRemovedLines(), sanitizer.SanitizeLine(file.GetPath()))
		}
		_, _ = fmt.Fprintf(session.stdout, "%s, %s, %s\n", countOf(len(files), "file changed", "files changed"),
			countOf(added, "insertion(+)", "insertions(+)"), countOf(removed, "deletion(-)", "deletions(-)"))
		return nil
	}
}
