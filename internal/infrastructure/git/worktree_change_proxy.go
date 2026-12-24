package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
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

// patchOptions give every patch the same sections: 3 lines of context, and changes 6 lines apart or less share one.
var patchOptions = []string{hunkContextLines, "--inter-hunk-context=0"}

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
		splitOff, err := p.splitOffPoint(ctx, query.CheckoutPath, query.BaseBranch)
		if err != nil {
			return err
		}
		key.revision = splitOff
	}
	run := func(sides diffSides) error {
		entries, err := p.snapshots.Listing(key, func() ([]rawEntry, error) { return sides.Entries(ctx) })
		if err != nil {
			return err
		}
		return action(sides, entries)
	}
	if query.Range == change.ChangeRangeCommitted {
		return run(diffSides{git: p.readOnlyGit, checkoutPath: query.CheckoutPath, revisions: []string{key.revision, key.head}})
	}
	return p.snapshots.With(ctx, query.CheckoutPath, func(state snapshotState) error {
		key.folderTree = state.folderTree
		return run(diffSides{
			git: p.readOnlyGit, checkoutPath: query.CheckoutPath, environment: state.environment,
			options: []string{"--cached"}, revisions: []string{key.revision},
		})
	})
}

// splitOffPoint is the latest change the branch and its base branch have in common; a missing base is refused.
func (p *WorktreeProxy) splitOffPoint(ctx context.Context, checkoutPath, baseBranch string) (string, error) {
	splitOff, err := p.run(ctx, checkoutPath, "merge-base", "--end-of-options", "HEAD", baseBranch)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", worktree.ErrBaseBranchNotFound
	}
	return splitOff, nil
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
		patch, err := sides.Diff(ctx, append(options, patchOptions...), paths...)
		if err != nil {
			return err
		}
		if diff.Hunks, err = parseHunks(patch); err != nil {
			return err
		}
		if query.WithNewContent && !isZeroID(entry.newID) {
			content, err := sides.Git(ctx, "", "cat-file", "--end-of-options", "blob", entry.newID)
			diff.NewContent = []byte(content)
			return err
		}
		return nil
	})
	return diff, err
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
