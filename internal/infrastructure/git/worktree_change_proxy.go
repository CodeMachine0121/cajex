package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/CodeMachine0121/cajex/internal/change"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

var _ change.IWorktreeProxy = (*WorktreeProxy)(nil)

const (
	absentFingerprint     = "absent"
	outsideFingerprint    = "outside"
	unreadableFingerprint = "unreadable"
	// contentFingerprintLength is the length of a hex SHA-256: the fingerprint of a regular file's content.
	contentFingerprintLength = 64
	hunkContextLines         = "-U3"
	utf8Replacement          = "�"
)

// readOnlyEnvironment keeps every change query from writing anything or reading the user's configuration of paths,
// quoting and blank context lines: no optional locks, paths taken literally, names never quoted, an empty context line
// always printed with its leading space.
var readOnlyEnvironment = []string{
	"GIT_OPTIONAL_LOCKS=0", "GIT_LITERAL_PATHSPECS=1",
	"GIT_CONFIG_COUNT=2",
	"GIT_CONFIG_KEY_0=core.quotepath", "GIT_CONFIG_VALUE_0=off",
	"GIT_CONFIG_KEY_1=diff.suppressBlankEmpty", "GIT_CONFIG_VALUE_1=false",
}

// fixedDiffOptions make every diff the same whatever the user's configuration says. The context options are not here:
// naming a context size turns the output into a patch, which the raw and numstat listings must not be.
var fixedDiffOptions = []string{"--no-ext-diff", "--no-textconv", "--no-color", "-M", "--histogram"}

// patchOptions give every patch the same sections: 3 lines of context, and changes 6 lines apart or less share one.
var patchOptions = []string{hunkContextLines, "--inter-hunk-context=0"}

var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// diffSides is where a Range's diff reads from: the environment of the checkout's snapshot (if any), the options that
// pick the staging area as a side, and the revisions naming the other sides. Revisions always follow --end-of-options,
// so none is ever read as an option.
type diffSides struct {
	environment []string
	options     []string
	revisions   []string
}

// rawEntry is a changed file as git's raw output lists it, with the blob ids the sizes and contents are read by.
type rawEntry struct {
	file  change.ChangedFileDto
	oldID string
	newID string
}

// readOnlyGit runs a read-only git command inside the checkout with the read-only environment.
func (p *WorktreeProxy) readOnlyGit(ctx context.Context, checkoutPath string, environment []string, stdin string, arguments ...string) (string, error) {
	output, _, err := p.captureWithEnvironment(ctx, checkoutPath, stdin, append(slices.Clone(readOnlyEnvironment), environment...), arguments...)
	return output, err
}

// withListing resolves the Range into the two sides of a diff and runs action while they exist, with the sides' listing
// of changed files sorted by path. The listing is remembered by the content ids it came from, so a look at an unchanged
// Worktree computes nothing again. All and Uncommitted read the folder through the checkout's snapshot, which has
// everything added; Committed reads two commits and never touches the folder.
func (p *WorktreeProxy) withListing(ctx context.Context, query change.GitChangeQueryDto, action func(sides diffSides, entries []rawEntry) error) error {
	key := listingKey{checkoutPath: query.CheckoutPath, changeRange: query.Range}
	if query.Range != change.ChangeRangeAll {
		head, err := p.run(ctx, query.CheckoutPath, "rev-parse", "--verify", "--end-of-options", "HEAD^{commit}")
		if err != nil {
			return err
		}
		key.head = head
	}
	if query.Range == change.ChangeRangeUncommitted {
		key.revision = key.head
	} else {
		splitOff, err := p.splitOffPoint(ctx, query)
		if err != nil {
			return err
		}
		key.revision = splitOff
	}
	run := func(sides diffSides) error {
		entries, err := p.snapshots.Listing(key, func() ([]rawEntry, error) { return p.listEntries(ctx, query.CheckoutPath, sides) })
		if err != nil {
			return err
		}
		return action(sides, entries)
	}
	if query.Range == change.ChangeRangeCommitted {
		return run(diffSides{revisions: []string{key.revision, key.head}})
	}
	return p.snapshots.With(ctx, query.CheckoutPath, func(state snapshotState) error {
		key.folderTree = state.folderTree
		return run(diffSides{environment: state.environment, options: []string{"--cached"}, revisions: []string{key.revision}})
	})
}

// splitOffPoint is the latest change the branch and its base branch have in common; a missing base is refused.
func (p *WorktreeProxy) splitOffPoint(ctx context.Context, query change.GitChangeQueryDto) (string, error) {
	splitOff, err := p.run(ctx, query.CheckoutPath, "merge-base", "--end-of-options", "HEAD", query.BaseBranch)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", worktree.ErrBaseBranchNotFound
	}
	return splitOff, nil
}

// diff runs git diff with the fixed options, the extra options, the sides and the pathspecs.
func (p *WorktreeProxy) diff(ctx context.Context, checkoutPath string, sides diffSides, options []string, paths ...string) (string, error) {
	arguments := slices.Concat([]string{"diff"}, fixedDiffOptions, options, sides.options, []string{"--end-of-options"}, sides.revisions)
	if len(paths) > 0 {
		arguments = append(append(arguments, "--"), paths...)
	}
	return p.readOnlyGit(ctx, checkoutPath, sides.environment, "", arguments...)
}

// ListChangedFiles lists the Range's changed files by path, each with its counts with whitespace shown and ignored.
func (p *WorktreeProxy) ListChangedFiles(ctx context.Context, query change.GitChangeQueryDto) ([]change.ChangedFileDto, error) {
	var files []change.ChangedFileDto
	err := p.withListing(ctx, query, func(_ diffSides, entries []rawEntry) error {
		for _, entry := range entries {
			files = append(files, entry.file)
		}
		return nil
	})
	return files, err
}

// ReadFileDiff returns the listed file with its hunks (text files only) and, when asked, its new content. The listing
// and the patch both come from the same sides, so they agree.
func (p *WorktreeProxy) ReadFileDiff(ctx context.Context, query change.GitFileQueryDto) (change.FileDiffDto, error) {
	var diff change.FileDiffDto
	err := p.withListing(ctx, query.GitChangeQueryDto, func(sides diffSides, entries []rawEntry) error {
		index := slices.IndexFunc(entries, func(entry rawEntry) bool { return entry.file.Path == query.Path })
		if index < 0 {
			return change.ErrFileNotChanged
		}
		entry := entries[index]
		diff.File = entry.file
		if entry.file.Binary {
			return nil
		}

		options, paths := []string(nil), []string{entry.file.Path}
		if entry.file.Kind == change.ChangeKindRenamed {
			paths = []string{entry.file.OldPath, entry.file.Path}
		}
		if query.IgnoreWhitespace {
			options = []string{"-w"}
		}
		patch, err := p.diff(ctx, query.CheckoutPath, sides, append(options, patchOptions...), paths...)
		if err != nil {
			return err
		}
		if diff.Hunks, err = parseHunks(patch); err != nil {
			return err
		}
		if query.WithNewContent && !isZeroID(entry.newID) {
			content, err := p.readOnlyGit(ctx, query.CheckoutPath, sides.environment, "", "cat-file", "--end-of-options", "blob", entry.newID)
			diff.NewContent = []byte(content)
			return err
		}
		return nil
	})
	return diff, err
}

// listEntries lists every changed file of the sides, sorted by path.
func (p *WorktreeProxy) listEntries(ctx context.Context, checkoutPath string, sides diffSides) ([]rawEntry, error) {
	raw, err := p.diff(ctx, checkoutPath, sides, []string{"--raw", "--no-abbrev", "-z"})
	if err != nil {
		return nil, err
	}
	entries, err := parseRaw(raw)
	if err != nil {
		return nil, err
	}
	shown, err := p.diff(ctx, checkoutPath, sides, []string{"--numstat", "-z"})
	if err != nil {
		return nil, err
	}
	ignoring, err := p.diff(ctx, checkoutPath, sides, []string{"--numstat", "-z", "-w"})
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
		file := &entries[index].file
		// A file git leaves out of the whitespace-ignoring numstat has no line change left in that mode.
		counts, listed := shownCounts[file.Path]
		file.Binary = listed && counts.binary
		file.AddedLines, file.RemovedLines = counts.added, counts.removed
		file.AddedLinesIgnoringWhitespace = ignoringCounts[file.Path].added
		file.RemovedLinesIgnoringWhitespace = ignoringCounts[file.Path].removed
		if file.Binary {
			file.AddedLinesIgnoringWhitespace, file.RemovedLinesIgnoringWhitespace = 0, 0
		}
	}
	if err := p.readBinarySizes(ctx, checkoutPath, sides.environment, entries); err != nil {
		return nil, err
	}
	slices.SortFunc(entries, func(a, b rawEntry) int { return strings.Compare(a.file.Path, b.file.Path) })
	return entries, nil
}

// readBinarySizes sets the sizes of the binary files from their blobs; an absent side has no size.
func (p *WorktreeProxy) readBinarySizes(ctx context.Context, checkoutPath string, environment []string, entries []rawEntry) error {
	type request struct {
		entry int
		old   bool
	}
	var requests []request
	var identifiers strings.Builder
	for index, entry := range entries {
		if !entry.file.Binary {
			continue
		}
		if !isZeroID(entry.oldID) {
			requests = append(requests, request{entry: index, old: true})
			identifiers.WriteString(entry.oldID + "\n")
		}
		if !isZeroID(entry.newID) {
			requests = append(requests, request{entry: index})
			identifiers.WriteString(entry.newID + "\n")
		}
	}
	if len(requests) == 0 {
		return nil
	}
	output, err := p.readOnlyGit(ctx, checkoutPath, environment, identifiers.String(), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return err
	}
	sizes := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(sizes) != len(requests) {
		return fmt.Errorf("git cat-file: expected %d sizes, got %d", len(requests), len(sizes))
	}
	for index, request := range requests {
		size, err := strconv.ParseInt(sizes[index], 10, 64)
		if err != nil {
			return fmt.Errorf("git cat-file: size %q: %w", sizes[index], err)
		}
		if request.old {
			entries[request.entry].file.OldSize = &size
		} else {
			entries[request.entry].file.NewSize = &size
		}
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

// parseHunks reads a one-file patch: each "@@ -a,b +c,d @@" header (a missing count is 1) followed by exactly that many
// old and new lines; "\ No newline at end of file" marks the line before it. A type change (symlink and file) is
// printed by git as two diff blocks, a deletion then an addition: their hunks follow each other. An empty line inside a
// hunk is an empty unchanged line.
func parseHunks(patch string) ([]change.DiffHunkDto, error) {
	hunks := []change.DiffHunkDto{}
	oldRemaining, newRemaining, inFileHeader := 0, 0, true
	for _, line := range strings.Split(patch, "\n") {
		if oldRemaining == 0 && newRemaining == 0 {
			match := hunkHeader.FindStringSubmatch(line)
			switch {
			case match != nil:
				hunk := change.DiffHunkDto{OldStart: atoiOr(match[1], 0), OldCount: atoiOr(match[2], 1), NewStart: atoiOr(match[3], 0), NewCount: atoiOr(match[4], 1)}
				hunks = append(hunks, hunk)
				oldRemaining, newRemaining, inFileHeader = hunk.OldCount, hunk.NewCount, false
			case strings.HasPrefix(line, "diff --git "):
				inFileHeader = true
			case inFileHeader || line == "":
			case strings.HasPrefix(line, `\`):
				markNoFinalNewline(&hunks[len(hunks)-1])
			default:
				return nil, fmt.Errorf("git diff: hunk longer than its header says")
			}
			continue
		}
		hunk := &hunks[len(hunks)-1]
		switch {
		case strings.HasPrefix(line, `\`):
			markNoFinalNewline(hunk)
		case strings.HasPrefix(line, " "):
			hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindUnchanged, Text: validText(line)})
			oldRemaining--
			newRemaining--
		case line == "" && oldRemaining > 0 && newRemaining > 0:
			hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindUnchanged})
			oldRemaining--
			newRemaining--
		case strings.HasPrefix(line, "-"):
			hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindRemoved, Text: validText(line)})
			oldRemaining--
		case strings.HasPrefix(line, "+"):
			hunk.Lines = append(hunk.Lines, change.DiffHunkLineDto{Kind: change.LineKindAdded, Text: validText(line)})
			newRemaining--
		default:
			return nil, fmt.Errorf("git diff: unexpected patch line %q", line)
		}
		if oldRemaining < 0 || newRemaining < 0 {
			return nil, fmt.Errorf("git diff: hunk longer than its header says")
		}
	}
	if oldRemaining != 0 || newRemaining != 0 {
		return nil, fmt.Errorf("git diff: hunk shorter than its header says")
	}
	return hunks, nil
}

func markNoFinalNewline(hunk *change.DiffHunkDto) {
	if len(hunk.Lines) > 0 {
		hunk.Lines[len(hunk.Lines)-1].NoFinalNewline = true
	}
}

func validText(line string) string {
	return strings.ToValidUTF8(line[1:], utf8Replacement)
}

func atoiOr(text string, fallback int) int {
	if text == "" {
		return fallback
	}
	number, _ := strconv.Atoi(text)
	return number
}

// Fingerprints fingerprints each relative path inside the folder. A fingerprint is total: any error resolving or reading
// one path gives "unreadable" (a looping link, permission denied, a read error, a link swapped back to a file while it was
// read), a path that leads out of the folder gives "outside", and only failing to open the folder itself fails the call.
// Otherwise: "absent" when missing, "link:<hash of the target>" for a link, "directory", "special" for devices and pipes,
// else the hash of the content. All access goes through one os.Root on the folder, so no component of a path (not only
// the last) can lead outside it, even when the agent swaps a folder for a link meanwhile; files are never waited on.
func (p *WorktreeProxy) Fingerprints(_ context.Context, checkoutPath string, paths []string) (map[string]string, error) {
	root, err := os.OpenRoot(checkoutPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	fingerprints := make(map[string]string, len(paths))
	for _, path := range paths {
		fingerprints[path] = p.fingerprints.Of(root, filepath.Join(checkoutPath, path), path)
	}
	return fingerprints, nil
}

// pathEscapesRoot tells os.Root's refusal to leave the folder. The standard library does not export that error, so it is
// recognised by its message (Go 1.27); TestFingerprintIn_AnEscapingLinkIsOutside builds an escaping link, so a reworded
// message fails that test instead of silently turning "outside" into "unreadable".
func pathEscapesRoot(err error) bool {
	return err != nil && strings.Contains(err.Error(), "path escapes from parent")
}

// fingerprintOfError is the fingerprint of a path that could not be resolved or read.
func fingerprintOfError(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
		return absentFingerprint
	case pathEscapesRoot(err):
		return outsideFingerprint
	}
	return unreadableFingerprint
}

func fingerprintIn(root *os.Root, path string) string {
	info, err := root.Lstat(path)
	switch {
	case err != nil:
		return fingerprintOfError(err)
	case info.Mode()&os.ModeSymlink != 0:
		return linkFingerprint(root, path)
	case info.IsDir():
		return "directory"
	}
	// The file may have been swapped for a pipe since it was looked at: the opened descriptor decides. os.Root adds
	// O_NOFOLLOW itself and follows a link swapped in meanwhile only inside the folder, so the content of such a link's
	// target (inside the folder) may be hashed; it never leaves the folder and never blocks (O_NONBLOCK).
	file, err := root.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fingerprintOfError(err)
	}
	defer func() { _ = file.Close() }()
	opened, err := file.Stat()
	switch {
	case err != nil:
		return unreadableFingerprint
	case opened.IsDir():
		return "directory"
	case !opened.Mode().IsRegular():
		return "special"
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return unreadableFingerprint
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func linkFingerprint(root *os.Root, path string) string {
	target, err := root.Readlink(path)
	if err != nil {
		return fingerprintOfError(err)
	}
	sum := sha256.Sum256([]byte(target))
	return "link:" + hex.EncodeToString(sum[:])
}
