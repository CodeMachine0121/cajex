package git

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/change"
)

// fixedDiffOptions make every diff the same whatever the user's configuration says. The context options are not here:
// naming a context size turns the output into a patch, which the raw and numstat listings must not be.
var fixedDiffOptions = []string{"--no-ext-diff", "--no-textconv", "--no-color", "-M", "--histogram"}

// diffSides is where a Range's diff reads from: the checkout with the environment of its snapshot (if any), the options
// that pick the staging area as a side, and the revisions naming the other sides. Revisions always follow
// --end-of-options, so none is ever read as an option.
type diffSides struct {
	git          gitRunner
	checkoutPath string
	environment  []string
	options      []string
	revisions    []string
}

// Git runs a git command where the sides are read.
func (s diffSides) Git(ctx context.Context, stdin string, arguments ...string) (string, error) {
	return s.git(ctx, s.checkoutPath, s.environment, stdin, arguments...)
}

// Diff runs git diff with the fixed options, the extra options, the sides and the pathspecs.
func (s diffSides) Diff(ctx context.Context, options []string, paths ...string) (string, error) {
	arguments := slices.Concat([]string{"diff"}, fixedDiffOptions, options, s.options, []string{"--end-of-options"}, s.revisions)
	if len(paths) > 0 {
		arguments = append(append(arguments, "--"), paths...)
	}
	return s.Git(ctx, "", arguments...)
}

// Entries lists every changed file of the sides, sorted by path.
func (s diffSides) Entries(ctx context.Context) ([]rawEntry, error) {
	raw, err := s.Diff(ctx, []string{"--raw", "--no-abbrev", "-z"})
	if err != nil {
		return nil, err
	}
	entries, err := parseRaw(raw)
	if err != nil {
		return nil, err
	}
	shown, err := s.Diff(ctx, []string{"--numstat", "-z"})
	if err != nil {
		return nil, err
	}
	ignoring, err := s.Diff(ctx, []string{"--numstat", "-z", "-w"})
	if err != nil {
		return nil, err
	}
	shownCounts, err := parseNumstat(shown)
	if err != nil {
		return nil, err
	}
	ignoringCounts, err := parseNumstat(ignoring)
	if err != nil {
		return nil, err
	}
	for index := range entries {
		path := entries[index].file.Path
		entries[index].Count(shownCounts[path], ignoringCounts[path])
	}
	if question := newBlobSizeQuestion(entries); !question.IsEmpty() {
		output, err := s.Git(ctx, question.Input(), "cat-file", "--batch-check=%(objectsize)")
		if err != nil {
			return nil, err
		}
		if err := question.Answer(output); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(entries, func(a, b rawEntry) int { return strings.Compare(a.file.Path, b.file.Path) })
	return entries, nil
}

// rawEntry is a changed file as git's raw output lists it, with the blob ids the sizes and contents are read by.
type rawEntry struct {
	file  change.ChangedFileDto
	oldID string
	newID string
}

// Count sets the file's changed lines with whitespace shown and ignored. A file git leaves out of a count has no line
// change in it, and a binary file has none at all.
func (e *rawEntry) Count(shown, ignoringWhitespace lineCounts) {
	e.file.Binary = shown.binary
	e.file.AddedLines, e.file.RemovedLines = shown.added, shown.removed
	if !shown.binary {
		e.file.AddedLinesIgnoringWhitespace, e.file.RemovedLinesIgnoringWhitespace = ignoringWhitespace.added, ignoringWhitespace.removed
	}
}

// blobSizeQuestion asks git for the sizes of the binary files among some entries, all at once.
type blobSizeQuestion struct {
	identifiers []string
	// sizes are the places of the answers, one per identifier.
	sizes []**int64
}

// newBlobSizeQuestion asks about both sides of every binary file; an absent side has no size. The answers go into the
// entries themselves.
func newBlobSizeQuestion(entries []rawEntry) blobSizeQuestion {
	question := blobSizeQuestion{}
	for index := range entries {
		entry := &entries[index]
		if !entry.file.Binary {
			continue
		}
		if !isZeroID(entry.oldID) {
			question.identifiers, question.sizes = append(question.identifiers, entry.oldID), append(question.sizes, &entry.file.OldSize)
		}
		if !isZeroID(entry.newID) {
			question.identifiers, question.sizes = append(question.identifiers, entry.newID), append(question.sizes, &entry.file.NewSize)
		}
	}
	return question
}

// IsEmpty reports whether there is nothing to ask.
func (q blobSizeQuestion) IsEmpty() bool {
	return len(q.identifiers) == 0
}

// Input is the question as git reads it, one identifier per line.
func (q blobSizeQuestion) Input() string {
	return strings.Join(q.identifiers, "\n") + "\n"
}

// Answer sets the sizes git printed, one per line in the order they were asked.
func (q blobSizeQuestion) Answer(output string) error {
	sizes := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(sizes) != len(q.sizes) {
		return fmt.Errorf("git cat-file: expected %d sizes, got %d", len(q.sizes), len(sizes))
	}
	for index, place := range q.sizes {
		size, err := strconv.ParseInt(sizes[index], 10, 64)
		if err != nil {
			return fmt.Errorf("git cat-file: size %q: %w", sizes[index], err)
		}
		*place = &size
	}
	return nil
}

func isZeroID(identifier string) bool {
	return strings.Trim(identifier, "0") == ""
}

// parseRaw reads `git diff --raw --no-abbrev -z`: ":<modes> <old id> <new id> <status>" then one path, or two for a rename.
func parseRaw(output string) ([]rawEntry, error) {
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	entries := []rawEntry{}
	for index := 0; index < len(fields); index++ {
		if fields[index] == "" {
			continue
		}
		meta := strings.Fields(strings.TrimPrefix(fields[index], ":"))
		if !strings.HasPrefix(fields[index], ":") || len(meta) != 5 {
			return nil, fmt.Errorf("git diff: unexpected raw record %q", fields[index])
		}
		entry := rawEntry{oldID: meta[2], newID: meta[3]}
		paths := 1
		switch meta[4][0] {
		case 'A':
			entry.file.Kind = change.ChangeKindAdded
		case 'D':
			entry.file.Kind = change.ChangeKindDeleted
		case 'R':
			entry.file.Kind = change.ChangeKindRenamed
			paths = 2
		default:
			entry.file.Kind = change.ChangeKindModified
		}
		if index+paths >= len(fields) {
			return nil, fmt.Errorf("git diff: raw record %q has no path", fields[index])
		}
		if paths == 2 {
			entry.file.OldPath = fields[index+1]
		}
		entry.file.Path = fields[index+paths]
		index += paths
		entries = append(entries, entry)
	}
	return entries, nil
}

type lineCounts struct {
	added, removed int
	binary         bool
}

// parseNumstat reads `git diff --numstat -z` by the file's (new) path; "-" counts mark a binary file.
func parseNumstat(output string) (map[string]lineCounts, error) {
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	counts := map[string]lineCounts{}
	for index := 0; index < len(fields); index++ {
		if fields[index] == "" {
			continue
		}
		columns := strings.SplitN(fields[index], "\t", 3)
		if len(columns) != 3 {
			return nil, fmt.Errorf("git diff: unexpected numstat record %q", fields[index])
		}
		path := columns[2]
		if path == "" {
			// A rename: the old and the new path follow as their own fields.
			if index+2 >= len(fields) {
				return nil, fmt.Errorf("git diff: numstat rename %q has no paths", fields[index])
			}
			path = fields[index+2]
			index += 2
		}
		if columns[0] == "-" {
			counts[path] = lineCounts{binary: true}
			continue
		}
		added, addedErr := strconv.Atoi(columns[0])
		removed, removedErr := strconv.Atoi(columns[1])
		if addedErr != nil || removedErr != nil {
			return nil, fmt.Errorf("git diff: unexpected numstat counts %q", fields[index])
		}
		counts[path] = lineCounts{added: added, removed: removed}
	}
	return counts, nil
}
