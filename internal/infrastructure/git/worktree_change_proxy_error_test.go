package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/change"
)

// breakGit puts a git in front of the real one on PATH that fails, or prints garbage, for the commands whose arguments
// contain the given text. Everything else runs the real git, so only the answer under test is broken.
func breakGit(t *testing.T, failing, garbage string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	require.NoError(t, err)
	directory := t.TempDir()
	script := "#!/bin/sh\n" +
		"args=\"$*\"\n" +
		"if [ -n \"$CAJEX_TEST_FAIL\" ]; then case \"$args\" in *\"$CAJEX_TEST_FAIL\"*) echo injected failure >&2; exit 3;; esac; fi\n" +
		"if [ -n \"$CAJEX_TEST_LOCK\" ]; then case \"$args\" in *\"$CAJEX_TEST_LOCK\"*) : > \"$GIT_INDEX_FILE.lock\"; echo killed >&2; exit 3;; esac; fi\n" +
		"if [ -n \"$CAJEX_TEST_GARBAGE\" ]; then case \"$args\" in *\"$CAJEX_TEST_GARBAGE\"*) printf garbage; exit 0;; esac; fi\n" +
		"exec " + realGit + " \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(directory, "git"), []byte(script), 0o755))
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CAJEX_TEST_FAIL", failing)
	t.Setenv("CAJEX_TEST_GARBAGE", garbage)
}

func TestWorktreeProxy_AnswersGitFailuresAsErrors(t *testing.T) {
	tests := []struct {
		name    string
		failing string
		garbage string
		binary  string
		read    string
	}{
		{name: "the index cannot be located", failing: "--git-path"},
		{name: "adding the folder to the throw-away index fails", failing: "add -A"},
		{name: "the raw listing fails", failing: "--raw"},
		{name: "the raw listing is garbage", garbage: "--raw"},
		{name: "the numstat with whitespace shown fails", failing: "--numstat -z --cached"},
		{name: "the numstat with whitespace shown is garbage", garbage: "--numstat -z --cached"},
		{name: "the numstat with whitespace ignored fails", failing: "--numstat -z -w"},
		{name: "the numstat with whitespace ignored is garbage", garbage: "--numstat -z -w"},
		{name: "the patch fails", failing: "-U3", read: "a.txt"},
		{name: "the new content cannot be read", failing: "cat-file --end-of-options blob", read: "a.txt"},
		{name: "binary sizes cannot be read", failing: "--batch-check", binary: "modified"},
		{name: "binary sizes are garbage for one blob", garbage: "--batch-check", binary: "added"},
		{name: "binary sizes come back short", garbage: "--batch-check", binary: "modified"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n", "logo.png": binaryBytes(100, 'a')})
			fixture.write("a.txt", "two\n")
			switch tt.binary {
			case "modified":
				fixture.write("logo.png", binaryBytes(120, 'b'))
			case "added":
				fixture.write("icon.png", binaryBytes(50, 'c'))
			}
			breakGit(t, tt.failing, tt.garbage)

			var err error
			if tt.read == "" {
				_, err = fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeUncommitted, false))
			} else {
				_, err = fixture.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
					GitChangeQueryDto: fixture.query(change.ChangeRangeUncommitted, false), Path: tt.read, WithNewContent: true,
				})
			}

			assert.Error(t, err)
		})
	}

	t.Run("a cancelled request stops with its own error, not as a missing base branch", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := fixture.proxy.ListChangedFiles(ctx, fixture.query(change.ChangeRangeAll, false))

		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestWorktreeProxy_DiffStatsAnswersGitFailuresAsErrors(t *testing.T) {
	for name, failing := range map[string]string{
		"adding the folder fails": "add -A",
		"counting fails":          "--shortstat",
	} {
		t.Run(name, func(t *testing.T) {
			fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
			breakGit(t, failing, "")

			_, err := fixture.proxy.DiffStats(context.Background(), fixture.checkout, "main")

			assert.Error(t, err)
		})
	}
}

func TestWorktreeProxy_ThrowawayIndexFailures(t *testing.T) {
	t.Run("the snapshot folder cannot be made", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		blocker := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(blocker, nil, 0o600))
		fixture.proxy = NewWorktreeProxy(filepath.Join(blocker, "snapshots"))

		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeUncommitted, false))

		assert.Error(t, err)
	})

	t.Run("an index that cannot be read is an error, a missing one is an empty index", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("b.txt", "b\n")
		indexPath := fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index")
		indexPath = indexPath[:len(indexPath)-1]
		require.NoError(t, os.Remove(indexPath))

		withoutIndex := fixture.list(change.ChangeRangeUncommitted, false)

		assert.Equal(t, []string{"b.txt"}, paths(withoutIndex), "with no index the folder's real changes are still found")
		require.NoError(t, os.Mkdir(indexPath, 0o755))
		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeUncommitted, false))
		assert.Error(t, err)
	})

	t.Run("a file git cannot read stops the listing", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("locked.txt", "secret\n")
		require.NoError(t, os.Chmod(filepath.Join(fixture.checkout, "locked.txt"), 0))
		t.Cleanup(func() { _ = os.Chmod(filepath.Join(fixture.checkout, "locked.txt"), 0o644) })
		if _, readErr := os.ReadFile(filepath.Join(fixture.checkout, "locked.txt")); readErr == nil {
			t.Skip("running with rights that ignore file modes")
		}

		_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeAll, false))

		assert.Error(t, err)
	})
}

func TestWorktreeProxy_FingerprintsAreTotal(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
	fixture.write("locked/file.txt", "x\n")
	fixture.write("unreadable.txt", "x\n")
	require.NoError(t, os.Chmod(filepath.Join(fixture.checkout, "locked"), 0))
	require.NoError(t, os.Chmod(filepath.Join(fixture.checkout, "unreadable.txt"), 0))
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Join(fixture.checkout, "locked"), 0o755)
		_ = os.Chmod(filepath.Join(fixture.checkout, "unreadable.txt"), 0o644)
	})
	if _, readErr := os.ReadFile(filepath.Join(fixture.checkout, "unreadable.txt")); readErr == nil {
		t.Skip("running with rights that ignore file modes")
	}

	got, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"locked/file.txt", "unreadable.txt", "a.txt"})

	require.NoError(t, err, "one path that cannot be read never fails the request")
	assert.Equal(t, "unreadable", got["locked/file.txt"])
	assert.Equal(t, "unreadable", got["unreadable.txt"])
	assert.NotEqual(t, "unreadable", got["a.txt"])
}

func TestWorktreeProxy_ACancelledGitDoesNotBlockTheNextLook(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
	fixture.write("a.txt", "two\n")
	breakGit(t, "", "")
	t.Setenv("CAJEX_TEST_LOCK", "add -A")

	_, err := fixture.proxy.ListChangedFiles(context.Background(), fixture.query(change.ChangeRangeUncommitted, false))
	require.Error(t, err)
	t.Setenv("CAJEX_TEST_LOCK", "")

	assert.Equal(t, []string{"a.txt"}, paths(fixture.list(change.ChangeRangeUncommitted, false)), "the lock the killed git left is gone")
}
