package git

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/change"
)

// storedObjectCount counts the files the repository keeps its saved contents in (loose objects and packs alike).
func storedObjectCount(t *testing.T, repository string) int {
	t.Helper()
	count := 0
	require.NoError(t, filepath.WalkDir(filepath.Join(repository, ".git", "objects"), func(_ string, entry fs.DirEntry, err error) error {
		require.NoError(t, err)
		if !entry.IsDir() {
			count++
		}
		return nil
	}))
	return count
}

// snapshotFolders lists the snapshot folders the proxy keeps right now.
func snapshotFolders(t *testing.T, proxy *WorktreeProxy) []string {
	t.Helper()
	folders, err := filepath.Glob(filepath.Join(proxy.snapshots.root, "snapshot-*"))
	require.NoError(t, err)
	return folders
}

func onlySnapshotFolder(t *testing.T, proxy *WorktreeProxy) string {
	t.Helper()
	folders := snapshotFolders(t, proxy)
	require.Len(t, folders, 1)
	return folders[0]
}

func TestWorktreeProxy_RepeatedLooksLeaveNoStoredDataBehind(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
	fixture.write("a.txt", "one\ntwo\n")
	fixture.write("new.txt", "brand new\n")
	before := storedObjectCount(t, fixture.repository)

	t.Run("listing the All changes again and again", func(t *testing.T) {
		first := fixture.list(change.ChangeRangeAll, false)
		for range 2 {
			assert.Equal(t, first, fixture.list(change.ChangeRangeAll, false))
		}
		assert.Equal(t, []string{"a.txt", "new.txt"}, paths(first))
		assert.Equal(t, before, storedObjectCount(t, fixture.repository), "the repository's stored data has not grown")
	})
	t.Run("opening one file again and again", func(t *testing.T) {
		first := fixture.read(change.ChangeRangeAll, false, "a.txt")
		for range 2 {
			assert.Equal(t, first, fixture.read(change.ChangeRangeAll, false, "a.txt"))
		}
		assert.Equal(t, 1, first.File.AddedLines)
		assert.Equal(t, before, storedObjectCount(t, fixture.repository), "the repository's stored data has not grown")
	})
	t.Run("counting the changes of the tile again and again", func(t *testing.T) {
		for range 3 {
			stats, err := fixture.proxy.DiffStats(context.Background(), fixture.checkout, "main")
			require.NoError(t, err)
			assert.Equal(t, 2, stats.FilesChanged)
		}
		assert.Equal(t, before, storedObjectCount(t, fixture.repository), "the repository's stored data has not grown")
	})
}

func TestWorktreeProxy_LooksSeeEveryChange(t *testing.T) {
	t.Run("a further edit to an already changed file shows on the next look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "one\ntwo\n")
		require.Equal(t, 1, onlyFile(t, fixture.list(change.ChangeRangeAll, false)).AddedLines)

		fixture.write("a.txt", "one\ntwo\nthree\n")

		assert.Equal(t, 2, onlyFile(t, fixture.list(change.ChangeRangeAll, false)).AddedLines)
		assert.Len(t, fixture.read(change.ChangeRangeAll, false, "a.txt").Hunks[0].Lines, 3)
	})
	t.Run("a new saved change shows on the next look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		require.Empty(t, fixture.list(change.ChangeRangeCommitted, false))

		fixture.write("b.txt", "b\n")
		fixture.commit("add b")

		file := onlyFile(t, fixture.list(change.ChangeRangeCommitted, false))
		assert.Equal(t, "b.txt", file.Path)
		assert.Equal(t, change.ChangeKindAdded, file.Kind)
	})
	t.Run("a new split-off point shows on the next look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("b.txt", "b\n")
		fixture.commit("add b")
		require.Equal(t, []string{"b.txt"}, paths(fixture.list(change.ChangeRangeCommitted, false)))

		runGit(t, fixture.repository, "cherry-pick", "work")
		fixture.git("-c", "user.name=t", "-c", "user.email=t@example.com", "merge", "--no-edit", "main")

		assert.Empty(t, fixture.list(change.ChangeRangeCommitted, false))
	})
	t.Run("a new commit shows on the next look at the uncommitted changes", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		require.Equal(t, []string{"a.txt"}, paths(fixture.list(change.ChangeRangeUncommitted, false)))

		fixture.commit("change a")

		assert.Empty(t, fixture.list(change.ChangeRangeUncommitted, false))
	})
	t.Run("a file the developer stages past its ignore rule shows as the index says", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{".gitignore": "*.log\n"})
		fixture.write("debug.log", "kept on purpose\n")
		require.Empty(t, fixture.list(change.ChangeRangeUncommitted, false))

		fixture.git("add", "-f", "debug.log")
		fixture.commit("keep the log")

		assert.Empty(t, fixture.list(change.ChangeRangeUncommitted, false), "a committed ignored file is not shown as deleted")
		assert.Equal(t, []string{"debug.log"}, paths(fixture.list(change.ChangeRangeAll, false)))
	})
	t.Run("a removed index reads as an empty one on the next look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		require.Empty(t, fixture.list(change.ChangeRangeUncommitted, false))
		indexPath := strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index"))
		require.NoError(t, os.Remove(indexPath))

		assert.Empty(t, fixture.list(change.ChangeRangeUncommitted, false), "the folder still matches its last commit")
	})
}

func TestWorktreeProxy_FingerprintsOfUntouchedFiles(t *testing.T) {
	t.Run("an untouched file keeps its fingerprint without being read again", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		first, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)
		// Changing the mode keeps size, time and inode: a file that were read again would now be unreadable.
		require.NoError(t, os.Chmod(filepath.Join(fixture.checkout, "a.txt"), 0))
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(fixture.checkout, "a.txt"), 0o644) })

		for range 5 {
			again, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
			require.NoError(t, err)
			assert.Equal(t, first, again)
		}
		assert.NotEqual(t, "unreadable", first["a.txt"])
	})
	t.Run("an edited file gets a new fingerprint", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		first, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)

		fixture.write("a.txt", "one\nmore\n")

		again, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)
		assert.NotEqual(t, first["a.txt"], again["a.txt"])
	})
	t.Run("a file that could not be read is tried again", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		locked := filepath.Join(fixture.checkout, "a.txt")
		require.NoError(t, os.Chmod(locked, 0))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
		if _, readErr := os.ReadFile(locked); readErr == nil {
			t.Skip("running with rights that ignore file modes")
		}
		first, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)
		require.Equal(t, "unreadable", first["a.txt"])

		require.NoError(t, os.Chmod(locked, 0o644))

		again, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)
		assert.NotEqual(t, "unreadable", again["a.txt"])
	})
	t.Run("many files are remembered up to the bound, then forgotten together", func(t *testing.T) {
		directory := t.TempDir()
		root, err := os.OpenRoot(directory)
		require.NoError(t, err)
		defer func() { _ = root.Close() }()
		memos := newFingerprintMemoStore()
		for index := range keptFingerprintCount + 1 {
			name := fmt.Sprintf("f%d", index)
			require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(name), 0o644))
			memos.Of(root, filepath.Join(directory, name), name)
		}
		first := filepath.Join(directory, "f0")
		require.NoError(t, os.Chmod(first, 0))
		t.Cleanup(func() { _ = os.Chmod(first, 0o644) })
		if _, readErr := os.ReadFile(first); readErr == nil {
			t.Skip("running with rights that ignore file modes")
		}

		assert.Equal(t, "unreadable", memos.Of(root, first, "f0"), "the first file was forgotten and read again")
	})
}

func TestChangeSnapshotStore_Bounds(t *testing.T) {
	t.Run("at most 16 checkouts keep a snapshot", func(t *testing.T) {
		repository := newRepository(t)
		proxy := NewWorktreeProxy(t.TempDir())
		checkouts := []string{}
		for index := range keptSnapshotCount + 1 {
			checkout := filepath.Join(t.TempDir(), "work")
			runGit(t, repository, "worktree", "add", "-b", fmt.Sprintf("work-%d", index), checkout, "main")
			checkouts = append(checkouts, checkout)
			_, err := proxy.ListChangedFiles(context.Background(), change.GitChangeQueryDto{CheckoutPath: checkout, BaseBranch: "main", Range: change.ChangeRangeAll})
			require.NoError(t, err)
		}

		assert.Len(t, snapshotFolders(t, proxy), keptSnapshotCount)
		_, err := proxy.ListChangedFiles(context.Background(), change.GitChangeQueryDto{CheckoutPath: checkouts[0], BaseBranch: "main", Range: change.ChangeRangeAll})
		require.NoError(t, err, "a checkout whose snapshot went is looked at again from scratch")
		assert.Len(t, snapshotFolders(t, proxy), keptSnapshotCount)
	})
	t.Run("a snapshot that saw too many folder trees is rebuilt", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		first := snapshotFolders(t, fixture.proxy)
		require.Len(t, first, 1)

		for index := range snapshotTreeChangeLimit {
			fixture.write("a.txt", fmt.Sprintf("version %d\n", index))
			file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))
			assert.Equal(t, 1, file.AddedLines)
		}

		assert.Empty(t, snapshotFolders(t, fixture.proxy), "the snapshot that saw too many trees is gone")
		fixture.write("a.txt", "last\n")
		assert.Equal(t, "a.txt", onlyFile(t, fixture.list(change.ChangeRangeAll, false)).Path)
		assert.NotEqual(t, first, snapshotFolders(t, fixture.proxy), "the next look builds a new snapshot")
	})
	t.Run("a root folder cleaned away meanwhile is made again", func(t *testing.T) {
		repository := newRepository(t)
		proxy := NewWorktreeProxy(t.TempDir())
		looks := []string{}
		for index := range 2 {
			checkout := filepath.Join(t.TempDir(), "work")
			runGit(t, repository, "worktree", "add", "-b", fmt.Sprintf("again-%d", index), checkout, "main")
			looks = append(looks, checkout)
		}
		_, err := proxy.ListChangedFiles(context.Background(), change.GitChangeQueryDto{CheckoutPath: looks[0], BaseBranch: "main", Range: change.ChangeRangeAll})
		require.NoError(t, err)
		require.NoError(t, os.RemoveAll(proxy.snapshots.root))

		_, err = proxy.ListChangedFiles(context.Background(), change.GitChangeQueryDto{CheckoutPath: looks[1], BaseBranch: "main", Range: change.ChangeRangeAll})

		require.NoError(t, err)
		assert.Len(t, snapshotFolders(t, proxy), 1)
	})
	t.Run("listings are remembered up to the bound, then forgotten together", func(t *testing.T) {
		store := NewChangeSnapshotStore(t.TempDir(), nil)
		computed := 0
		compute := func() ([]rawEntry, error) {
			computed++
			return []rawEntry{{oldID: "a"}}, nil
		}
		for index := range keptListingCount + 1 {
			_, err := store.Listing(listingKey{revision: fmt.Sprint(index)}, compute)
			require.NoError(t, err)
		}
		_, err := store.Listing(listingKey{revision: fmt.Sprint(keptListingCount)}, compute)
		require.NoError(t, err)
		require.Equal(t, keptListingCount+1, computed, "a remembered listing is not computed again")

		entries, err := store.Listing(listingKey{revision: "0"}, compute)

		require.NoError(t, err)
		assert.Equal(t, []rawEntry{{oldID: "a"}}, entries)
		assert.Equal(t, keptListingCount+2, computed, "the first listing was forgotten")
	})
}

func TestChangeSnapshotStore_Failures(t *testing.T) {
	for name, failing := range map[string]string{
		"the repository's object folder cannot be located": "--git-common-dir",
		"the folder tree cannot be written":                "write-tree",
		"the current commit cannot be read":                "HEAD^{commit}",
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
			breakGit(t, failing, "")

			_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeUncommitted, false))

			assert.Error(t, err)
		})
	}
	t.Run("an index that cannot be read at the first look fails it", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		indexPath := strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index"))
		require.NoError(t, os.Remove(indexPath))
		require.NoError(t, os.Mkdir(indexPath, 0o755))

		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		assert.Error(t, err)
		assert.Empty(t, snapshotFolders(t, fixture.proxy), "a snapshot that could not be made leaves no folder")
	})
	t.Run("a copy of a changed index that cannot be written is replaced by a new snapshot", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		folder := onlySnapshotFolder(t, fixture.proxy)
		require.NoError(t, os.Chmod(filepath.Join(folder, "index"), 0o400))
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(folder, "index"), 0o600) })
		fixture.write("b.txt", "b\n")
		fixture.git("add", "b.txt")
		if probe, probeErr := os.OpenFile(filepath.Join(folder, "index"), os.O_WRONLY, 0); probeErr == nil {
			_ = probe.Close()
			t.Skip("running with rights that ignore file modes")
		}

		files, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		require.NoError(t, err)
		assert.Equal(t, []string{"b.txt"}, paths(files))
		assert.NotEqual(t, folder, onlySnapshotFolder(t, fixture.proxy), "the look ran on a new snapshot")
	})
	t.Run("a copy of an index that went which cannot be removed is replaced by a new snapshot", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		folder := onlySnapshotFolder(t, fixture.proxy)
		indexPath := strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index"))
		require.NoError(t, os.Chmod(folder, 0o500))
		t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
		if probe, probeErr := os.MkdirTemp(folder, "probe-*"); probeErr == nil {
			_ = os.Remove(probe)
			t.Skip("running with rights that ignore folder modes")
		}
		require.NoError(t, os.Remove(indexPath))

		files, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		require.NoError(t, err)
		assert.Empty(t, files)
	})
	t.Run("a snapshot folder cleaned away under the Daemon is rebuilt by the same look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.list(change.ChangeRangeAll, false)
		require.NoError(t, os.RemoveAll(onlySnapshotFolder(t, fixture.proxy)))

		files, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		require.NoError(t, err)
		assert.Equal(t, []string{"a.txt"}, paths(files))
	})
	t.Run("a snapshot that fails again on a new one returns the failure", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		breakGit(t, "write-tree", "")

		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		assert.Error(t, err)
	})
	t.Run("an index that becomes unreadable fails the look and a readable one recovers it", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		indexPath := strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index"))
		content, err := os.ReadFile(indexPath)
		require.NoError(t, err)
		require.NoError(t, os.Remove(indexPath))
		require.NoError(t, os.Mkdir(indexPath, 0o755))

		_, err = fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))
		assert.Error(t, err)

		require.NoError(t, os.Remove(indexPath))
		require.NoError(t, os.WriteFile(indexPath, content, 0o644))
		fixture.write("b.txt", "b\n")
		assert.Equal(t, []string{"b.txt"}, paths(fixture.list(change.ChangeRangeAll, false)))
	})
	t.Run("a snapshot folder that cannot be made fails the look", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.list(change.ChangeRangeAll, false)
		other := filepath.Join(t.TempDir(), "other")
		runGit(t, fixture.repository, "worktree", "add", "-b", "other", other, "main")
		require.NoError(t, os.Chmod(fixture.proxy.snapshots.root, 0o500))
		t.Cleanup(func() { _ = os.Chmod(fixture.proxy.snapshots.root, 0o700) })
		if probe, probeErr := os.MkdirTemp(fixture.proxy.snapshots.root, "probe-*"); probeErr == nil {
			_ = os.Remove(probe)
			t.Skip("running with rights that ignore folder modes")
		}

		_, err := fixture.proxy.ListChangedFiles(context.Background(), change.GitChangeQueryDto{CheckoutPath: other, BaseBranch: "main", Range: change.ChangeRangeAll})

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_Close(t *testing.T) {
	t.Run("closing removes every snapshot and refuses later looks", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.list(change.ChangeRangeAll, false)
		root := fixture.proxy.snapshots.root
		require.DirExists(t, root)

		require.NoError(t, fixture.proxy.Close())

		assert.NoDirExists(t, root)
		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))
		assert.ErrorIs(t, err, errSnapshotsClosed)
		assert.NoDirExists(t, root, "no new root is made after closing")
	})
	t.Run("closing a proxy that never looked is fine", func(t *testing.T) {
		assert.NoError(t, NewWorktreeProxy(filepath.Join(t.TempDir(), "never-made")).Close())
	})
}
