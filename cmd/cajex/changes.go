package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"connectrpc.com/connect"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/daemonclient"
	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
	"github.com/CodeMachine0121/cajex/internal/utilities/terminaltext"
)

var changeRanges = map[string]changev1.ChangeRange{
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
	var sanitizer terminaltext.TerminalTextSanitizer
	path := sanitizer.SanitizeLine(file.GetPath())
	if file.GetKind() == changev1.ChangeKind_CHANGE_KIND_RENAMED {
		path = sanitizer.SanitizeLine(file.GetOldPath()) + " -> " + path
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

// markedText wraps each Changed Word range of the line's text in the opening and closing marks. What a terminal would act
// on is left out between the marks, so that no mark is taken for a part of it.
func markedText(line *changev1.DiffLine) string {
	opening, closing := "[-", "-]"
	if line.GetKind() == changev1.LineKind_LINE_KIND_ADDED {
		opening, closing = "{+", "+}"
	}
	var sanitizer terminaltext.TerminalTextSanitizer
	text, marked, position := line.GetText(), strings.Builder{}, 0
	for _, word := range line.GetChangedWords() {
		marked.WriteString(sanitizer.SanitizeLineKeepingTabs(text[position:word.GetStart()]) + opening +
			sanitizer.SanitizeLineKeepingTabs(text[word.GetStart():word.GetEnd()]) + closing)
		position = int(word.GetEnd())
	}
	marked.WriteString(sanitizer.SanitizeLineKeepingTabs(text[position:]))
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

// parseLineRange reads "FROM-TO".
func parseLineRange(text string) (from, to int32, ok bool) {
	fromText, toText, found := strings.Cut(text, "-")
	fromNumber, fromErr := strconv.ParseInt(fromText, 10, 32)
	toNumber, toErr := strconv.ParseInt(toText, 10, 32)
	return int32(fromNumber), int32(toNumber), found && fromErr == nil && toErr == nil
}

// changesQuestion is what every question about one Worktree's Changes names, and where its answer goes.
type changesQuestion struct {
	client           changev1connect.ChangeServiceClient
	stdout           io.Writer
	project          string
	worktreeID       string
	changeRange      changev1.ChangeRange
	ignoreWhitespace bool
}

// PrintList prints one line per changed file and the totals.
func (q changesQuestion) PrintList(ctx context.Context) error {
	response, err := q.client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
		Project: q.project, WorktreeId: q.worktreeID, Range: q.changeRange, IgnoreWhitespace: q.ignoreWhitespace,
	}))
	if err != nil {
		return err
	}
	list := response.Msg
	if list.GetFileCount() == 0 {
		_, _ = fmt.Fprintln(q.stdout, "no changes")
		return nil
	}
	for _, file := range list.GetFiles() {
		_, _ = fmt.Fprintln(q.stdout, changedFileRecord(file))
	}
	_, _ = fmt.Fprintf(q.stdout, "%s, +%d -%d, %d/%d viewed, %s left\n", plural.Count(int(list.GetFileCount()), "file", "files"),
		list.GetAddedLines(), list.GetRemovedLines(), list.GetViewedCount(), list.GetFileCount(), plural.Count(int(list.GetLinesLeft()), "line", "lines"))
	return nil
}

// PrintUnchangedLines prints a range of the unchanged lines of the file's new version.
func (q changesQuestion) PrintUnchangedLines(ctx context.Context, file string, fromLine, toLine int32) error {
	response, err := q.client.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
		Project: q.project, WorktreeId: q.worktreeID, Path: file, Range: q.changeRange, IgnoreWhitespace: q.ignoreWhitespace,
		FromLine: fromLine, ToLine: toLine,
	}))
	if err != nil {
		return err
	}
	for _, line := range response.Msg.GetLines() {
		printDiffLine(q.stdout, line)
	}
	return nil
}

// PrintFile prints the file's changed sections; the lines of a large file only when they are asked for.
func (q changesQuestion) PrintFile(ctx context.Context, file string, includeLarge bool) error {
	response, err := q.client.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{
		Project: q.project, WorktreeId: q.worktreeID, Path: file, Range: q.changeRange, IgnoreWhitespace: q.ignoreWhitespace, IncludeLarge: includeLarge,
	}))
	if err != nil {
		return err
	}
	change := response.Msg
	_, _ = fmt.Fprintln(q.stdout, changedFileRecord(change.GetFile()))
	if change.GetLinesWithheld() {
		_, _ = fmt.Fprintf(q.stdout, "large: %d changed lines, pass --show-large to show them\n", change.GetFile().GetAddedLines()+change.GetFile().GetRemovedLines())
		return nil
	}
	for _, section := range change.GetSections() {
		_, _ = fmt.Fprintf(q.stdout, "@@ -%d,%d +%d,%d @@\n", section.GetOldStart(), section.GetOldCount(), section.GetNewStart(), section.GetNewCount())
		for _, line := range section.GetLines() {
			printDiffLine(q.stdout, line)
		}
	}
	return nil
}

// showWorktreeChanges lists a Worktree's Changes, or prints one file's sections or a range of its unchanged lines.
func showWorktreeChanges(flags *flag.FlagSet) actionRun {
	chosenRange := flags.String("range", "all", "all, committed or uncommitted")
	ignoreWhitespace := flags.Bool("ignore-whitespace", false, "ignore changes of spaces and tabs")
	file := flags.String("file", "", "open this changed file")
	includeLarge := flags.Bool("show-large", false, "with --file: show the lines of a large file too")
	lines := flags.String("lines", "", "with --file: show the unchanged lines FROM-TO of the new version")
	renamedFlags{"scope": "range", "large": "show-large"}.DeclareOn(flags)
	return func(session commandSession, positionals []string) error {
		changeRange, knownRange := changeRanges[*chosenRange]
		fromLine, toLine, validLines := parseLineRange(*lines)
		if !knownRange || (*file == "" && (*includeLarge || *lines != "")) || (*lines != "" && !validLines) {
			return usageError{worktreeUsage}
		}
		ctx := context.Background()
		question := changesQuestion{
			client: changev1connect.NewChangeServiceClient(session.httpClient, daemonclient.BaseURL), stdout: session.stdout,
			project: positionals[0], worktreeID: positionals[1], changeRange: changeRange, ignoreWhitespace: *ignoreWhitespace,
		}
		switch {
		case *file == "":
			return question.PrintList(ctx)
		case *lines != "":
			return question.PrintUnchangedLines(ctx, *file, fromLine, toLine)
		}
		return question.PrintFile(ctx, *file, *includeLarge)
	}
}

// markWorktreeFileViewed marks a file of a Worktree viewed, or withdraws the mark.
func markWorktreeFileViewed(flags *flag.FlagSet) actionRun {
	unmark := flags.Bool("unmark", false, "withdraw the mark")
	return func(session commandSession, positionals []string) error {
		client := changev1connect.NewChangeServiceClient(session.httpClient, daemonclient.BaseURL)
		ctx := context.Background()
		project, worktreeID, path := positionals[0], positionals[1], positionals[2]
		shownPath := terminaltext.TerminalTextSanitizer{}.SanitizeLine(path)
		if *unmark {
			if _, err := client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{Project: project, WorktreeId: worktreeID, Path: path})); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(session.stdout, "unmarked %s\n", shownPath)
			return nil
		}
		if _, err := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{Project: project, WorktreeId: worktreeID, Path: path})); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(session.stdout, "viewed %s\n", shownPath)
		return nil
	}
}
