package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/change"
)

const (
	// keptSnapshotCount is how many checkouts keep a snapshot; the least recently looked at goes first.
	keptSnapshotCount = 16
	// snapshotTreeChangeLimit is how many different folder trees a snapshot may see before it is rebuilt, so its
	// private object folder stays small.
	snapshotTreeChangeLimit = 32
	// keptListingCount is how many listings are remembered before they are all forgotten.
	keptListingCount = 256
)

// errSnapshotsClosed refuses a look once the Daemon is stopping.
var errSnapshotsClosed = errors.New("change snapshots are closed")

// gitRunner runs git inside dir with extra environment settings, stdin as its input when given, and returns its raw
// output.
type gitRunner func(ctx context.Context, dir string, environment []string, stdin string, arguments ...string) (string, error)

// snapshotState is what one look at a checkout sees: the environment that points git at the snapshot's own staging
// area and object folder, and the id of the folder's tree as it is right now.
type snapshotState struct {
	environment []string
	folderTree  string
}

// listingKey names one listing by the content it was computed from, so a remembered listing is never stale.
type listingKey struct {
	checkoutPath string
	changeRange  change.ChangeRange
	revision     string
	head         string
	folderTree   string
}

// changeSnapshot is the private staging area and object folder of one checkout. Its mutex serialises the looks at
// that checkout (git's index lock); the store's mutex guards users and evicted.
type changeSnapshot struct {
	mutex     sync.Mutex
	folder    string
	indexPath string
	// seededFrom is the stamp of the checkout's index when it was last copied; a different stamp means the developer
	// staged or committed meanwhile, so the copy is taken again.
	seededFrom  indexStampVo
	environment []string
	folderTree  string
	treeChanges int

	users   int
	evicted bool
}

// IsOpen reports whether the snapshot has its folder.
func (c *changeSnapshot) IsOpen() bool {
	return c.environment != nil
}

// Open fills the folder newFolder makes: a copy of the checkout's own index, keeping its time, and an empty object
// folder in front of the repository's. A failure leaves the snapshot unopened for the next look. The caller holds the
// snapshot's mutex.
func (c *changeSnapshot) Open(ctx context.Context, git gitRunner, checkoutPath string, newFolder func() (string, error)) error {
	indexPath, err := git(ctx, checkoutPath, nil, "", "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return err
	}
	commonDirectory, err := git(ctx, checkoutPath, nil, "", "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	folder, err := newFolder()
	if err != nil {
		return err
	}
	indexPath = strings.TrimSpace(indexPath)
	stamp := stampOfIndex(indexPath)
	if err := errors.Join(os.Mkdir(filepath.Join(folder, "objects"), 0o700), seedIndex(indexPath, filepath.Join(folder, "index"))); err != nil {
		_ = os.RemoveAll(folder)
		return err
	}
	c.folder = folder
	c.indexPath = indexPath
	c.seededFrom = stamp
	c.environment = []string{
		"GIT_INDEX_FILE=" + filepath.Join(folder, "index"),
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(folder, "objects"),
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + filepath.Join(strings.TrimSpace(commonDirectory), "objects"),
	}
	return nil
}

// Refresh adds everything the checkout's folder holds now to the snapshot, on a new copy of the checkout's index when
// that changed. The caller holds the snapshot's mutex.
func (c *changeSnapshot) Refresh(ctx context.Context, git gitRunner, checkoutPath string) error {
	if stamp := stampOfIndex(c.indexPath); stamp != c.seededFrom {
		if err := seedIndex(c.indexPath, filepath.Join(c.folder, "index")); err != nil {
			return err
		}
		c.seededFrom = stamp
	}
	// A git that was killed mid-look leaves its lock beside the index; nothing else of ours can hold it now.
	_ = os.Remove(filepath.Join(c.folder, "index.lock"))
	if _, err := git(ctx, checkoutPath, c.environment, "", "add", "-A"); err != nil {
		return err
	}
	output, err := git(ctx, checkoutPath, c.environment, "", "write-tree")
	if err != nil {
		return err
	}
	if folderTree := strings.TrimSpace(output); folderTree != c.folderTree {
		c.folderTree = folderTree
		c.treeChanges++
	}
	return nil
}

// HasSeenTooManyTrees reports whether the snapshot's object folder has grown enough to begin a new one.
func (c *changeSnapshot) HasSeenTooManyTrees() bool {
	return c.treeChanges > snapshotTreeChangeLimit
}

// ChangeSnapshotStore keeps, per checkout, a staging area and an object folder of its own under its root folder, so that
// looking at a checkout's changes re-reads only the files whose stat changed and never writes into the repository. It
// also remembers listings by the content they were computed from. It is safe for concurrent use.
type ChangeSnapshotStore struct {
	git  gitRunner
	root string

	mutex     sync.Mutex
	closed    bool
	snapshots map[string]*changeSnapshot
	// recent lists the checkouts with a snapshot, least recently looked at first.
	recent   []string
	listings map[listingKey][]rawEntry
}

// NewChangeSnapshotStore creates an empty store that keeps its snapshots under root (made on first use) and runs git
// through the runner. Nothing else may use root: the store removes it when closed.
func NewChangeSnapshotStore(root string, git gitRunner) *ChangeSnapshotStore {
	return &ChangeSnapshotStore{git: git, root: root, snapshots: map[string]*changeSnapshot{}, listings: map[listingKey][]rawEntry{}}
}

// With brings the checkout's snapshot up to date with its folder (everything added, nothing ignored) and runs action
// with it. Only one look at a checkout runs at a time. A snapshot made by an earlier look that fails to come up to date
// (its folder may have been cleaned away under a long-running Daemon) is dropped and the look is tried once more on a
// new snapshot; a second failure is returned.
func (s *ChangeSnapshotStore) With(ctx context.Context, checkoutPath string, action func(state snapshotState) error) error {
	// look reports, with its error, whether a new snapshot may succeed where the dropped one failed.
	look := func() (retry bool, err error) {
		snapshot := s.acquire(checkoutPath)
		defer s.release(snapshot)
		snapshot.mutex.Lock()
		defer snapshot.mutex.Unlock()

		madeByEarlierLook := snapshot.IsOpen()
		if !madeByEarlierLook {
			if err := snapshot.Open(ctx, s.git, checkoutPath, s.newFolder); err != nil {
				return false, err
			}
		}
		if err := snapshot.Refresh(ctx, s.git, checkoutPath); err != nil {
			s.evict(checkoutPath, snapshot)
			return madeByEarlierLook, err
		}
		if snapshot.HasSeenTooManyTrees() {
			s.evict(checkoutPath, snapshot)
		}
		return false, action(snapshotState{environment: snapshot.environment, folderTree: snapshot.folderTree})
	}
	retry, err := look()
	if retry {
		_, err = look()
	}
	return err
}

// indexStampVo tells whether the checkout's index changed since it was copied.
type indexStampVo struct {
	exists bool
	stamp  fileStampVo
}

func stampOfIndex(indexPath string) indexStampVo {
	info, err := os.Stat(indexPath)
	if err != nil {
		return indexStampVo{}
	}
	return indexStampVo{exists: true, stamp: stampOf(info)}
}

// seedIndex copies the index with its modification time: git decides whether a file may have changed unnoticed (same
// size, same second) by comparing its time with the index file's own, so the copy must keep the original's time or an
// edit right after git wrote the index is missed. A missing index stays missing: git reads that as an empty index, but
// an empty file as a broken one.
func seedIndex(indexPath, copyPath string) error {
	info, statErr := os.Stat(indexPath)
	if errors.Is(statErr, os.ErrNotExist) {
		if removeErr := os.Remove(copyPath); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return removeErr
		}
		return nil
	}
	content, readErr := os.ReadFile(indexPath) // #nosec G304 -- the index path comes from git rev-parse for a registered worktree
	if err := errors.Join(statErr, readErr); err != nil {
		return err
	}
	if err := os.WriteFile(copyPath, content, 0o600); err != nil {
		return err
	}
	return os.Chtimes(copyPath, info.ModTime(), info.ModTime())
}

// newFolder makes a folder for one snapshot under the store's root, making the root (again) when it is not there.
func (s *ChangeSnapshotStore) newFolder() (string, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed {
		return "", errSnapshotsClosed
	}
	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(s.root, "snapshot-*")
}

// acquire returns the checkout's snapshot, making an empty one when there is none, marks it most recently used and
// evicts the least recently used beyond the bound.
func (s *ChangeSnapshotStore) acquire(checkoutPath string) *changeSnapshot {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	snapshot, found := s.snapshots[checkoutPath]
	if !found {
		snapshot = &changeSnapshot{}
		s.snapshots[checkoutPath] = snapshot
	}
	snapshot.users++
	s.recent = append(slices.DeleteFunc(s.recent, func(candidate string) bool { return candidate == checkoutPath }), checkoutPath)
	for len(s.recent) > keptSnapshotCount {
		oldest := s.recent[0]
		s.evictLocked(oldest, s.snapshots[oldest])
	}
	return snapshot
}

// release ends one use; the folder of an evicted snapshot goes with its last user.
func (s *ChangeSnapshotStore) release(snapshot *changeSnapshot) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	snapshot.users--
	if snapshot.evicted && snapshot.users == 0 && snapshot.folder != "" {
		_ = os.RemoveAll(snapshot.folder)
	}
}

func (s *ChangeSnapshotStore) evict(checkoutPath string, snapshot *changeSnapshot) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.evictLocked(checkoutPath, snapshot)
}

// evictLocked forgets the snapshot; its folder is removed now when nobody uses it, else by its last user. The caller
// holds the store's mutex.
func (s *ChangeSnapshotStore) evictLocked(checkoutPath string, snapshot *changeSnapshot) {
	if s.snapshots[checkoutPath] == snapshot {
		delete(s.snapshots, checkoutPath)
		s.recent = slices.DeleteFunc(s.recent, func(candidate string) bool { return candidate == checkoutPath })
	}
	snapshot.evicted = true
	if snapshot.users == 0 && snapshot.folder != "" {
		_ = os.RemoveAll(snapshot.folder)
	}
}

// Close removes every snapshot together with the root, so no copy of a checkout's files stays behind once the Daemon
// stops. A look still running, or made afterwards, fails instead of making the root again.
func (s *ChangeSnapshotStore) Close() error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.closed = true
	for checkoutPath, snapshot := range s.snapshots {
		s.evictLocked(checkoutPath, snapshot)
	}
	return os.RemoveAll(s.root)
}

// Listing returns the listing remembered under the key, or computes and remembers it.
func (s *ChangeSnapshotStore) Listing(key listingKey, compute func() ([]rawEntry, error)) ([]rawEntry, error) {
	s.mutex.Lock()
	remembered, found := s.listings[key]
	s.mutex.Unlock()
	if found {
		return slices.Clone(remembered), nil
	}
	entries, err := compute()
	if err != nil {
		return nil, err
	}
	s.mutex.Lock()
	if len(s.listings) >= keptListingCount {
		clear(s.listings)
	}
	s.listings[key] = slices.Clone(entries)
	s.mutex.Unlock()
	return entries, nil
}
