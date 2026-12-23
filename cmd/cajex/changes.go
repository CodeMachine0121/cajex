package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/internal/daemon"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
)

var changeScopes = map[string]changev1.ChangeRange{
	"all":         changev1.ChangeRange_CHANGE_RANGE_ALL,
	"committed":   changev1.ChangeRange_CHANGE_RANGE_COMMITTED,
	"uncommitted": changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED,
}

var changeKindNames = map[changev1.ChangeKind]string{
	changev1.ChangeKind_CHANGE_KIND_ADDED:    "added",
	changev1.ChangeKind_CHANGE_KIND_MODIFIED: "modified",
	changev1.ChangeKind_CHANGE_KIND_DELETED:  "deleted",
	changev1.ChangeKind_CHANGE_KIND_RENAMED:  "renamed",
}

var lineMarkers = map[changev1.LineKind]string{
	changev1.LineKind_LINE_KIND_UNCHANGED: " ",
	changev1.LineKind_LINE_KIND_REMOVED:   "-",
	changev1.LineKind_LINE_KIND_ADDED:     "+",
}

// changedFileRecord is a file's one-line record: kind, counts ("-" for binary), path (old -> new when renamed) and its
// flags in a fixed order.
func changedFileRecord(file *changev1.ChangedFile) string {
	added, removed := strconv.Itoa(int(file.GetAddedLines())), strconv.Itoa(int(file.GetRemovedLines()))
	if file.GetBinary() {
		added, removed = "-", "-"
	}
	path := file.GetPath()
	if file.GetKind() == changev1.ChangeKind_CHANGE_KIND_RENAMED {
		path = file.GetOldPath() + " -> " + file.GetPath()
	}
	columns := []string{changeKindNames[file.GetKind()], added, removed, path}
	if file.GetBinary() {
		columns = append(columns, "binary")
	}
	if file.OldSize != nil {
		columns = append(columns, fmt.Sprintf("old-size=%d", file.GetOldSize()))
	}
	if file.NewSize != nil {
		columns = append(columns, fmt.Sprintf("new-size=%d", file.GetNewSize()))
	}
	for _, flagged := range []struct {
		name string
		set  bool
	}{
		{"whitespace-only", file.GetWhitespaceOnly()},
		{"large", file.GetLarge()},
		{"viewed", file.GetViewed()},
		{"changed-since-viewed", file.GetChangedSinceViewed()},
	} {
		if flagged.set {
			columns = append(columns, flagged.name)
		}
	}
	if agentName := file.GetViewedByAgent(); agentName != "" {
		columns = append(columns, "viewed by "+dash(agentName))
	}
	return strings.Join(columns, "\t")
}

func printChangeList(stdout io.Writer, list *changev1.ListChangesResponse) {
	if list.GetFileCount() == 0 {
		_, _ = fmt.Fprintln(stdout, "no changes")
		return
	}
	for _, file := range list.GetFiles() {
		_, _ = fmt.Fprintln(stdout, changedFileRecord(file))
	}
	_, _ = fmt.Fprintf(stdout, "%d files, +%d -%d, %d/%d viewed, %d lines left\n",
		list.GetFileCount(), list.GetAddedLines(), list.GetRemovedLines(), list.GetViewedCount(), list.GetFileCount(), list.GetLinesLeft())
}

// markedText wraps each Changed Word range of the line's text in the opening and closing marks.
func markedText(line *changev1.DiffLine) string {
	opening, closing := "[-", "-]"
	if line.GetKind() == changev1.LineKind_LINE_KIND_ADDED {
		opening, closing = "{+", "+}"
	}
	text, marked, position := line.GetText(), strings.Builder{}, 0
	for _, word := range line.GetChangedWords() {
		marked.WriteString(text[position:word.GetStart()] + opening + text[word.GetStart():word.GetEnd()] + closing)
		position = int(word.GetEnd())
	}
	marked.WriteString(text[position:])
	return marked.String()
}

func printDiffLine(stdout io.Writer, line *changev1.DiffLine) {
	oldNumber, newNumber := "", ""
	if line.GetOldNumber() != 0 {
		oldNumber = strconv.Itoa(int(line.GetOldNumber()))
	}
	if line.GetNewNumber() != 0 {
		newNumber = strconv.Itoa(int(line.GetNewNumber()))
	}
	_, _ = fmt.Fprintf(stdout, "%s\t%s\t%s%s\n", oldNumber, newNumber, lineMarkers[line.GetKind()], markedText(line))
	if line.GetNoFinalNewline() {
		_, _ = fmt.Fprintln(stdout, `\ No newline at end of file`)
	}
}

func printFileChange(stdout io.Writer, change *changev1.GetFileChangeResponse) {
	_, _ = fmt.Fprintln(stdout, changedFileRecord(change.GetFile()))
	if change.GetLinesWithheld() {
		_, _ = fmt.Fprintf(stdout, "large: %d changed lines, pass --large to show them\n", change.GetFile().GetAddedLines()+change.GetFile().GetRemovedLines())
		return
	}
	for _, section := range change.GetSections() {
		_, _ = fmt.Fprintf(stdout, "@@ -%d,%d +%d,%d @@\n", section.GetOldStart(), section.GetOldCount(), section.GetNewStart(), section.GetNewCount())
		for _, line := range section.GetLines() {
			printDiffLine(stdout, line)
		}
	}
}

// parseLineRange reads "FROM-TO".
func parseLineRange(text string) (from, to int32, ok bool) {
	fromText, toText, found := strings.Cut(text, "-")
	fromNumber, fromErr := strconv.ParseInt(fromText, 10, 32)
	toNumber, toErr := strconv.ParseInt(toText, 10, 32)
	return int32(fromNumber), int32(toNumber), found && fromErr == nil && toErr == nil
}

// changeClientOf is the daemon's change service client for the home the flags chose, and the socket it talks to.
func changeClientOf(chosenHome string) (changev1connect.ChangeServiceClient, string) {
	userHome, _ := userHomeFolder() // without one, the daemon refused to start, so the client reports it cannot reach it
	socketPath := daemon.NewHomeDomain(chosenHome, os.Getenv("CAJEX_HOME"), userHome).SocketPath()
	return changev1connect.NewChangeServiceClient(uds.NewHTTPClient(socketPath), "http://cajex"), socketPath
}

// runWorktreeChanges lists a Worktree's Changes, or prints one file's sections or a range of its unchanged lines.
func runWorktreeChanges(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex worktree changes", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	scope := flags.String("scope", "all", "all, committed or uncommitted")
	ignoreWhitespace := flags.Bool("ignore-whitespace", false, "ignore changes of spaces and tabs")
	file := flags.String("file", "", "open this changed file")
	includeLarge := flags.Bool("large", false, "with --file: show the lines of a large file too")
	lines := flags.String("lines", "", "with --file: show the unchanged lines FROM-TO of the new version")
	positionals, err := parseInterspersed(flags, args)
	changeRange, knownScope := changeScopes[*scope]
	fromLine, toLine, validLines := parseLineRange(*lines)
	if err != nil || len(positionals) != 2 || !knownScope ||
		(*file == "" && (*includeLarge || *lines != "")) || (*lines != "" && !validLines) {
		_, _ = io.WriteString(stderr, worktreeUsage)
		return 2
	}

	client, socketPath := changeClientOf(*chosenHome)
	ctx := context.Background()
	project, worktreeID := positionals[0], positionals[1]
	switch {
	case *file == "":
		response, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
			Project: project, WorktreeId: worktreeID, Range: changeRange, IgnoreWhitespace: *ignoreWhitespace,
		}))
		if err != nil {
			return reportWorktreeCallError(err, socketPath, stderr)
		}
		printChangeList(stdout, response.Msg)
	case *lines != "":
		response, err := client.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
			Project: project, WorktreeId: worktreeID, Path: *file, Range: changeRange, IgnoreWhitespace: *ignoreWhitespace,
			FromLine: fromLine, ToLine: toLine,
		}))
		if err != nil {
			return reportWorktreeCallError(err, socketPath, stderr)
		}
		for _, line := range response.Msg.GetLines() {
			printDiffLine(stdout, line)
		}
	default:
		response, err := client.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{
			Project: project, WorktreeId: worktreeID, Path: *file, Range: changeRange, IgnoreWhitespace: *ignoreWhitespace, IncludeLarge: *includeLarge,
		}))
		if err != nil {
			return reportWorktreeCallError(err, socketPath, stderr)
		}
		printFileChange(stdout, response.Msg)
	}
	return 0
}

// runWorktreeViewed marks a file of a Worktree viewed, or withdraws the mark.
func runWorktreeViewed(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cajex worktree viewed", flag.ContinueOnError)
	chosenHome := flags.String("home", "", "Cajex home folder (default $CAJEX_HOME, else ~/.cajex)")
	unmark := flags.Bool("unmark", false, "withdraw the mark")
	positionals, err := parseInterspersed(flags, args)
	if err != nil || len(positionals) != 3 {
		_, _ = io.WriteString(stderr, worktreeUsage)
		return 2
	}

	client, socketPath := changeClientOf(*chosenHome)
	ctx := context.Background()
	project, worktreeID, path := positionals[0], positionals[1], positionals[2]
	if *unmark {
		if _, err := client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{Project: project, WorktreeId: worktreeID, Path: path})); err != nil {
			return reportWorktreeCallError(err, socketPath, stderr)
		}
		_, _ = fmt.Fprintf(stdout, "unmarked %s\n", path)
		return 0
	}
	if _, err := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{Project: project, WorktreeId: worktreeID, Path: path})); err != nil {
		return reportWorktreeCallError(err, socketPath, stderr)
	}
	_, _ = fmt.Fprintf(stdout, "viewed %s\n", path)
	return 0
}
