package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/change"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// changeFixture is a repository on main with a Worktree folder on branch "work" cut from it.
type changeFixture struct {
	t          *testing.T
	proxy      *WorktreeProxy
	repository string
	checkout   string
}

func numberedLines(count int) string {
	var content strings.Builder
	for number := 1; number <= count; number++ {
		fmt.Fprintf(&content, "line %d\n", number)
	}
	return content.String()
}

// newChangeFixture commits the base files on main, then cuts the Worktree from it.
func newChangeFixture(t *testing.T, baseFiles map[string]string) *changeFixture {
	t.Helper()
	repository := newRepository(t)
	fixture := &changeFixture{t: t, proxy: NewWorktreeProxy(t.TempDir()), repository: repository}
	// The machine's own line-ending conversion must not decide what these tests see.
	runGit(t, repository, "config", "core.autocrlf", "false")
	for path, content := range baseFiles {
		writeIn(t, repository, path, content)
	}
	if len(baseFiles) > 0 {
		fixture.commitIn(repository, "base")
	}
	checkoutParent, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	fixture.checkout = filepath.Join(checkoutParent, "work")
	runGit(t, repository, "worktree", "add", "-b", "work", fixture.checkout, "main")
	return fixture
}

func writeIn(t *testing.T, directory, path, content string) {
	t.Helper()
	full := filepath.Join(directory, filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

func (f *changeFixture) commitIn(directory, message string) {
	f.t.Helper()
	runGit(f.t, directory, "add", "-A")
	runGit(f.t, directory, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", message)
}

func (f *changeFixture) write(path, content string) { writeIn(f.t, f.checkout, path, content) }
func (f *changeFixture) commit(message string)      { f.commitIn(f.checkout, message) }
func (f *changeFixture) git(arguments ...string) string {
	return runGit(f.t, f.checkout, arguments...)
}

func (f *changeFixture) query(changeRange change.ChangeRange, ignoreWhitespace bool) change.GitChangeQueryDto {
	return change.GitChangeQueryDto{CheckoutPath: f.checkout, BaseBranch: "main", Range: changeRange, IgnoreWhitespace: ignoreWhitespace}
}

func (f *changeFixture) list(changeRange change.ChangeRange, ignoreWhitespace bool) []change.ChangedFileDto {
	f.t.Helper()
	files, err := f.proxy.ListChangedFiles(context.Background(), f.query(changeRange, ignoreWhitespace))
	require.NoError(f.t, err)
	return files
}

func (f *changeFixture) read(changeRange change.ChangeRange, ignoreWhitespace bool, path string) change.FileDiffDto {
	f.t.Helper()
	diff, err := f.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
		GitChangeQueryDto: f.query(changeRange, ignoreWhitespace), Path: path, WithNewContent: true,
	})
	require.NoError(f.t, err)
	return diff
}

func paths(files []change.ChangedFileDto) []string {
	listed := []string{}
	for _, file := range files {
		listed = append(listed, file.Path)
	}
	return listed
}

func onlyFile(t *testing.T, files []change.ChangedFileDto) change.ChangedFileDto {
	t.Helper()
	require.Len(t, files, 1)
	return files[0]
}

func TestWorktreeProxy_ListChangedFiles_Ranges(t *testing.T) {
	t.Run("all, committed and uncommitted split the work", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.commit("change a")
		fixture.write("b.txt", "never committed\n")

		all := fixture.list(change.ChangeRangeAll, false)
		committed := fixture.list(change.ChangeRangeCommitted, false)
		uncommitted := fixture.list(change.ChangeRangeUncommitted, false)

		assert.Equal(t, []string{"a.txt", "b.txt"}, paths(all))
		assert.Equal(t, change.ChangeKindModified, all[0].Kind)
		assert.Equal(t, change.ChangeKindAdded, all[1].Kind)
		assert.Equal(t, []string{"a.txt"}, paths(committed))
		assert.Equal(t, []string{"b.txt"}, paths(uncommitted))
		assert.Equal(t, change.ChangeKindAdded, uncommitted[0].Kind)
	})

	t.Run("an unstaged edit of a committed file is uncommitted", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"c.txt": "1\n2\n3\n"})
		fixture.write("c.txt", "1\nTWO\n3\n")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, "c.txt", file.Path)
		assert.Equal(t, change.ChangeKindModified, file.Kind)
		assert.Equal(t, 1, file.AddedLines)
		assert.Equal(t, 1, file.RemovedLines)
		assert.Empty(t, fixture.list(change.ChangeRangeCommitted, false))
	})

	t.Run("a staged but uncommitted file is uncommitted and in all", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"x.txt": "x\n"})
		fixture.write("d.txt", "d\n")
		fixture.git("add", "d.txt")

		assert.Equal(t, []string{"d.txt"}, paths(fixture.list(change.ChangeRangeUncommitted, false)))
		assert.Equal(t, []string{"d.txt"}, paths(fixture.list(change.ChangeRangeAll, false)))
		assert.Empty(t, fixture.list(change.ChangeRangeCommitted, false))
	})

	t.Run("work added to the base branch after the split-off is never shown", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.commit("change a")
		writeIn(t, fixture.repository, "c.txt", "base only\n")
		fixture.commitIn(fixture.repository, "base moves on")

		for _, changeRange := range []change.ChangeRange{change.ChangeRangeAll, change.ChangeRangeCommitted, change.ChangeRangeUncommitted} {
			assert.NotContains(t, paths(fixture.list(changeRange, false)), "c.txt", "range %d", changeRange)
		}
		assert.Equal(t, []string{"a.txt"}, paths(fixture.list(change.ChangeRangeAll, false)))
	})

	t.Run("a file changed in a commit and again in the folder shows once with its final content", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.commit("two")
		fixture.write("a.txt", "three\n")

		files := fixture.list(change.ChangeRangeAll, false)
		diff := fixture.read(change.ChangeRangeAll, false, "a.txt")

		assert.Equal(t, []string{"a.txt"}, paths(files))
		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, []change.DiffHunkLineDto{
			{Kind: change.LineKindRemoved, Text: "one"},
			{Kind: change.LineKindAdded, Text: "three"},
		}, diff.Hunks[0].Lines)
	})

	t.Run("a worktree without changes lists nothing", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})

		for _, changeRange := range []change.ChangeRange{change.ChangeRangeAll, change.ChangeRangeCommitted, change.ChangeRangeUncommitted} {
			assert.Empty(t, fixture.list(changeRange, false))
		}
	})

	t.Run("files the repository ignores are not listed", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{".gitignore": "*.log\n"})
		fixture.write("debug.log", "noise\n")
		fixture.write("kept.txt", "kept\n")

		assert.Equal(t, []string{"kept.txt"}, paths(fixture.list(change.ChangeRangeAll, false)))
	})

	t.Run("a missing base branch is refused for all and committed but not for uncommitted", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("b.txt", "b\n")
		query := fixture.query(change.ChangeRangeAll, false)
		query.BaseBranch = "gone"

		_, allErr := fixture.proxy.ListChangedFiles(context.Background(), query)
		query.Range = change.ChangeRangeCommitted
		_, committedErr := fixture.proxy.ListChangedFiles(context.Background(), query)
		query.Range = change.ChangeRangeUncommitted
		uncommitted, uncommittedErr := fixture.proxy.ListChangedFiles(context.Background(), query)

		assert.ErrorIs(t, allErr, worktree.ErrBaseBranchNotFound)
		assert.ErrorIs(t, committedErr, worktree.ErrBaseBranchNotFound)
		require.NoError(t, uncommittedErr)
		assert.Equal(t, []string{"b.txt"}, paths(uncommitted))
	})

	t.Run("a base branch named like an option is refused", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		query := fixture.query(change.ChangeRangeAll, false)
		query.BaseBranch = "--all"

		_, err := fixture.proxy.ListChangedFiles(context.Background(), query)

		assert.ErrorIs(t, err, worktree.ErrBaseBranchNotFound)
	})

	t.Run("files are sorted by path in byte order and odd names survive", func(t *testing.T) {
		fixture := newChangeFixture(t, nil)
		for _, name := range []string{"z.txt", "B.txt", "名 字.txt", "dir/with space.txt", "a.txt"} {
			fixture.write(name, "x\n")
		}

		assert.Equal(t, []string{"B.txt", "a.txt", "dir/with space.txt", "z.txt", "名 字.txt"}, paths(fixture.list(change.ChangeRangeAll, false)))
	})
}

func TestWorktreeProxy_ListChangedFiles_Kinds(t *testing.T) {
	t.Run("a rename with unchanged content", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"old.css": numberedLines(10)})
		fixture.git("mv", "old.css", "card.css")
		fixture.commit("rename")

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))

		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
		assert.Equal(t, "card.css", file.Path)
		assert.Equal(t, "old.css", file.OldPath)
		assert.Zero(t, file.AddedLines)
		assert.Zero(t, file.RemovedLines)
	})

	t.Run("a rename with a changed line is one entry with the line changes", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"util.go": numberedLines(20)})
		fixture.git("mv", "util.go", "helpers.go")
		fixture.write("helpers.go", strings.Replace(numberedLines(20), "line 3\n", "line three\n", 1))
		fixture.commit("rename and edit")

		files := fixture.list(change.ChangeRangeAll, false)
		diff := fixture.read(change.ChangeRangeAll, false, "helpers.go")

		file := onlyFile(t, files)
		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
		assert.Equal(t, "util.go", file.OldPath)
		assert.Equal(t, 1, file.AddedLines)
		assert.Equal(t, 1, file.RemovedLines)
		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, [4]int{1, 6, 1, 6}, [4]int{diff.Hunks[0].OldStart, diff.Hunks[0].OldCount, diff.Hunks[0].NewStart, diff.Hunks[0].NewCount})
	})

	t.Run("a rename that is only in the folder, never added to git", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"old.css": numberedLines(10)})
		require.NoError(t, os.Rename(filepath.Join(fixture.checkout, "old.css"), filepath.Join(fixture.checkout, "card.css")))

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
		assert.Equal(t, "card.css", file.Path)
		assert.Equal(t, "old.css", file.OldPath)
	})

	t.Run("a staged rename is the same entry", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"old.css": numberedLines(10)})
		fixture.git("mv", "old.css", "card.css")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
	})

	t.Run("renames are found even when the user's configuration turns detection off", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"old.css": numberedLines(10)})
		fixture.git("config", "diff.renames", "false")
		fixture.git("mv", "old.css", "card.css")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
	})

	t.Run("a deleted file has all its lines removed and a one-hunk patch", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"legacy.go": numberedLines(88)})
		fixture.git("rm", "-q", "legacy.go")
		fixture.commit("delete")

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))
		diff := fixture.read(change.ChangeRangeAll, false, "legacy.go")

		assert.Equal(t, change.ChangeKindDeleted, file.Kind)
		assert.Equal(t, "legacy.go", file.Path)
		assert.Zero(t, file.AddedLines)
		assert.Equal(t, 88, file.RemovedLines)
		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, [4]int{1, 88, 0, 0}, [4]int{diff.Hunks[0].OldStart, diff.Hunks[0].OldCount, diff.Hunks[0].NewStart, diff.Hunks[0].NewCount})
		assert.Len(t, diff.Hunks[0].Lines, 88)
		assert.Empty(t, diff.NewContent)
	})

	t.Run("an added file has all its lines added and its content", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"x": "x\n"})
		fixture.write("attempts.go", numberedLines(31))

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))
		diff := fixture.read(change.ChangeRangeAll, false, "attempts.go")

		assert.Equal(t, change.ChangeKindAdded, file.Kind)
		assert.Equal(t, 31, file.AddedLines)
		assert.Zero(t, file.RemovedLines)
		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, [4]int{0, 0, 1, 31}, [4]int{diff.Hunks[0].OldStart, diff.Hunks[0].OldCount, diff.Hunks[0].NewStart, diff.Hunks[0].NewCount})
		assert.Equal(t, numberedLines(31), string(diff.NewContent))
	})

	t.Run("an empty added file is a text file with no lines", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"x": "x\n"})
		fixture.write("empty.txt", "")

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))
		diff := fixture.read(change.ChangeRangeAll, false, "empty.txt")

		assert.False(t, file.Binary)
		assert.Equal(t, change.ChangeKindAdded, file.Kind)
		assert.Empty(t, diff.Hunks)
	})

	t.Run("an executable-bit change is a modified file with no lines", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"run.sh": "echo\n"})
		require.NoError(t, os.Chmod(filepath.Join(fixture.checkout, "run.sh"), 0o755))

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, change.ChangeKindModified, file.Kind)
		assert.Zero(t, file.AddedLines+file.RemovedLines)
		assert.False(t, file.Binary)
	})

	t.Run("a file replaced by a link is a modified file", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"target.txt": "t\n", "swap": "content\n"})
		require.NoError(t, os.Remove(filepath.Join(fixture.checkout, "swap")))
		require.NoError(t, os.Symlink("target.txt", filepath.Join(fixture.checkout, "swap")))

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, "swap", file.Path)
		assert.Equal(t, change.ChangeKindModified, file.Kind)
	})
}

func binaryBytes(size int, fill byte) string {
	content := make([]byte, size)
	for index := range content {
		content[index] = fill
	}
	content[0] = 0
	return string(content)
}

func TestWorktreeProxy_ListChangedFiles_Binary(t *testing.T) {
	t.Run("a changed binary file shows both sizes and no lines", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"logo.png": binaryBytes(12400, 'a')})
		fixture.write("logo.png", binaryBytes(13100, 'b'))
		fixture.commit("new logo")

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))
		diff := fixture.read(change.ChangeRangeAll, false, "logo.png")

		assert.True(t, file.Binary)
		assert.Equal(t, change.ChangeKindModified, file.Kind)
		require.NotNil(t, file.OldSize)
		require.NotNil(t, file.NewSize)
		assert.Equal(t, int64(12400), *file.OldSize)
		assert.Equal(t, int64(13100), *file.NewSize)
		assert.Zero(t, file.AddedLines+file.RemovedLines+file.AddedLinesIgnoringWhitespace+file.RemovedLinesIgnoringWhitespace)
		assert.Empty(t, diff.Hunks)
		assert.Empty(t, diff.NewContent)
	})

	t.Run("an added binary file has only a new size", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"x": "x\n"})
		fixture.write("icon.png", binaryBytes(512, 'c'))

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))

		assert.True(t, file.Binary)
		assert.Equal(t, change.ChangeKindAdded, file.Kind)
		assert.Nil(t, file.OldSize)
		require.NotNil(t, file.NewSize)
		assert.Equal(t, int64(512), *file.NewSize)
	})

	t.Run("a deleted binary file has only an old size", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"icon.png": binaryBytes(700, 'c')})
		fixture.git("rm", "-q", "icon.png")
		fixture.commit("remove icon")

		file := onlyFile(t, fixture.list(change.ChangeRangeAll, false))

		assert.True(t, file.Binary)
		assert.Equal(t, change.ChangeKindDeleted, file.Kind)
		require.NotNil(t, file.OldSize)
		assert.Equal(t, int64(700), *file.OldSize)
		assert.Nil(t, file.NewSize)
	})

	t.Run("a renamed binary keeps both sizes", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.png": binaryBytes(900, 'd')})
		fixture.git("mv", "a.png", "b.png")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, change.ChangeKindRenamed, file.Kind)
		assert.True(t, file.Binary)
		require.NotNil(t, file.OldSize)
		require.NotNil(t, file.NewSize)
		assert.Equal(t, int64(900), *file.OldSize)
		assert.Equal(t, int64(900), *file.NewSize)
	})
}

func TestWorktreeProxy_ListChangedFiles_Whitespace(t *testing.T) {
	t.Run("a re-indented file has line changes shown and none ignored", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"card.tsx": "a\nb\nc\nd\ne\n"})
		fixture.write("card.tsx", "a\n  b\n\tc\n  d\n  e\n")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))
		diff := fixture.read(change.ChangeRangeUncommitted, true, "card.tsx")

		assert.Equal(t, 4, file.AddedLines)
		assert.Equal(t, 4, file.RemovedLines)
		assert.Zero(t, file.AddedLinesIgnoringWhitespace)
		assert.Zero(t, file.RemovedLinesIgnoringWhitespace)
		assert.Empty(t, diff.Hunks, "with whitespace ignored the patch is empty")
	})

	t.Run("a mixed file keeps its real change when whitespace is ignored", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"main.go": numberedLines(12)})
		content := strings.Replace(numberedLines(12), "line 3\n", "  line 3\n", 1)
		content = strings.Replace(content, "line 10\n", "line ten\n", 1)
		fixture.write("main.go", content)

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))
		diff := fixture.read(change.ChangeRangeUncommitted, true, "main.go")

		assert.Equal(t, 2, file.AddedLines)
		assert.Equal(t, 2, file.RemovedLines)
		assert.Equal(t, 1, file.AddedLinesIgnoringWhitespace)
		assert.Equal(t, 1, file.RemovedLinesIgnoringWhitespace)
		require.Len(t, diff.Hunks, 1)
		changed := []string{}
		for _, line := range diff.Hunks[0].Lines {
			if line.Kind != change.LineKindUnchanged {
				changed = append(changed, line.Text)
			}
		}
		assert.Equal(t, []string{"line 10", "line ten"}, changed)
	})

	t.Run("a file that only lost its final line break counts 1 and 1 shown, 0 and 0 ignored", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"notes.txt": "one\nend\n"})
		fixture.write("notes.txt", "one\nend")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, 1, file.AddedLines)
		assert.Equal(t, 1, file.RemovedLines)
		assert.Zero(t, file.AddedLinesIgnoringWhitespace)
		assert.Zero(t, file.RemovedLinesIgnoringWhitespace)
	})

	t.Run("a carriage return added to every line is whitespace only", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"win.txt": "a\nb\n"})
		fixture.write("win.txt", "a\r\nb\r\n")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, 2, file.AddedLines)
		assert.Zero(t, file.AddedLinesIgnoringWhitespace)
		assert.Zero(t, file.RemovedLinesIgnoringWhitespace)
	})

	t.Run("empty lines added are real changes even when whitespace is ignored", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "a\nb\n"})
		fixture.write("a.txt", "a\n\n\nb\n")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))

		assert.Equal(t, 2, file.AddedLinesIgnoringWhitespace)
	})
}

func TestWorktreeProxy_ReadFileDiff_FinalLineBreak(t *testing.T) {
	t.Run("the last line lost its final line break: only the added line carries the note", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"notes.txt": "one\nend\n"})
		fixture.write("notes.txt", "one\nend")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "notes.txt")

		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, []change.DiffHunkLineDto{
			{Kind: change.LineKindUnchanged, Text: "one"},
			{Kind: change.LineKindRemoved, Text: "end"},
			{Kind: change.LineKindAdded, Text: "end", NoFinalNewline: true},
		}, diff.Hunks[0].Lines)
	})

	t.Run("the last line gained a final line break: only the removed line carries the note", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"notes.txt": "one\nend"})
		fixture.write("notes.txt", "one\nend\n")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "notes.txt")

		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, []change.DiffHunkLineDto{
			{Kind: change.LineKindUnchanged, Text: "one"},
			{Kind: change.LineKindRemoved, Text: "end", NoFinalNewline: true},
			{Kind: change.LineKindAdded, Text: "end"},
		}, diff.Hunks[0].Lines)
	})

	t.Run("a context last line without break on both sides carries the note", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"n.txt": "first\nlast"})
		fixture.write("n.txt", "FIRST\nlast")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "n.txt")

		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, change.DiffHunkLineDto{Kind: change.LineKindUnchanged, Text: "last", NoFinalNewline: true}, diff.Hunks[0].Lines[2])
	})

	t.Run("with whitespace ignored a lost final line break leaves no hunk", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"notes.txt": "one\nend\n"})
		fixture.write("notes.txt", "one\nend")

		diff := fixture.read(change.ChangeRangeUncommitted, true, "notes.txt")

		assert.Empty(t, diff.Hunks)
	})
}

func hunkRanges(hunks []change.DiffHunkDto) [][4]int {
	ranges := [][4]int{}
	for _, hunk := range hunks {
		ranges = append(ranges, [4]int{hunk.OldStart, hunk.OldCount, hunk.NewStart, hunk.NewCount})
	}
	return ranges
}

func TestWorktreeProxy_ReadFileDiff_Hunks(t *testing.T) {
	// A 100-line file whose given lines are changed.
	changed := func(numbers ...int) string {
		content := numberedLines(100)
		for _, number := range numbers {
			content = strings.Replace(content, fmt.Sprintf("line %d\n", number), fmt.Sprintf("changed %d\n", number), 1)
		}
		return content
	}
	tests := []struct {
		name           string
		changedLines   []int
		expectedRanges [][4]int
	}{
		{name: "one change has 3 lines around it", changedLines: []int{15}, expectedRanges: [][4]int{{12, 7, 12, 7}}},
		{name: "two changes far apart are two sections", changedLines: []int{15, 60}, expectedRanges: [][4]int{{12, 7, 12, 7}, {57, 7, 57, 7}}},
		{name: "6 unchanged lines between changes share one section", changedLines: []int{15, 22}, expectedRanges: [][4]int{{12, 14, 12, 14}}},
		{name: "7 unchanged lines between changes make two sections", changedLines: []int{15, 23}, expectedRanges: [][4]int{{12, 7, 12, 7}, {20, 7, 20, 7}}},
		{name: "a change near the top has fewer lines before it", changedLines: []int{2}, expectedRanges: [][4]int{{1, 5, 1, 5}}},
		{name: "a change on the first line has none before it", changedLines: []int{1}, expectedRanges: [][4]int{{1, 4, 1, 4}}},
		{name: "a change on the last line has none after it", changedLines: []int{100}, expectedRanges: [][4]int{{97, 4, 97, 4}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newChangeFixture(t, map[string]string{"f.txt": numberedLines(100)})
			fixture.write("f.txt", changed(tt.changedLines...))

			diff := fixture.read(change.ChangeRangeUncommitted, false, "f.txt")

			assert.Equal(t, tt.expectedRanges, hunkRanges(diff.Hunks))
		})
	}

	t.Run("inserted lines shift the new side only", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"f.txt": numberedLines(100)})
		content := strings.Replace(numberedLines(100), "line 5\n", "line 5\ninserted one\ninserted two\n", 1)
		content = strings.Replace(content, "line 60\n", "changed 60\n", 1)
		fixture.write("f.txt", content)

		diff := fixture.read(change.ChangeRangeUncommitted, false, "f.txt")

		assert.Equal(t, [][4]int{{3, 6, 3, 8}, {57, 7, 59, 7}}, hunkRanges(diff.Hunks))
	})

	t.Run("the user's diff configuration cannot change the sections", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"f.txt": numberedLines(100)})
		fixture.write("f.txt", changed(15, 23))
		fixture.git("config", "diff.context", "10")
		fixture.git("config", "diff.interHunkContext", "20")
		fixture.git("config", "diff.algorithm", "patience")
		fixture.git("config", "diff.noprefix", "true")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "f.txt")

		assert.Equal(t, [][4]int{{12, 7, 12, 7}, {20, 7, 20, 7}}, hunkRanges(diff.Hunks))
	})

	t.Run("text that is not valid UTF-8 is replaced and a file named like a hunk header is read literally", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"bad.txt": "ok\n", "@@ -1 +1 @@": "x\n"})
		fixture.write("bad.txt", "b\xffd\n")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "bad.txt")

		require.Len(t, diff.Hunks, 1)
		assert.Equal(t, "b�d", diff.Hunks[0].Lines[1].Text)
	})

	t.Run("a line that looks like a hunk header or a marker is content", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"t.txt": "a\n"})
		fixture.write("t.txt", "a\n@@ -1 +1 @@\n\\ No newline at end of file\n--- x\n+++ y\n")

		diff := fixture.read(change.ChangeRangeUncommitted, false, "t.txt")

		require.Len(t, diff.Hunks, 1)
		texts := []string{}
		for _, line := range diff.Hunks[0].Lines {
			assert.False(t, line.NoFinalNewline)
			texts = append(texts, line.Text)
		}
		assert.Equal(t, []string{"a", "@@ -1 +1 @@", "\\ No newline at end of file", "--- x", "+++ y"}, texts)
	})

	t.Run("a file the range did not change is refused", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"other.txt": "o\n", "a.txt": "a\n"})
		fixture.write("a.txt", "b\n")

		_, err := fixture.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
			GitChangeQueryDto: fixture.query(change.ChangeRangeAll, false), Path: "other.txt",
		})
		_, committedErr := fixture.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
			GitChangeQueryDto: fixture.query(change.ChangeRangeCommitted, false), Path: "a.txt",
		})

		assert.ErrorIs(t, err, change.ErrFileNotChanged)
		assert.ErrorIs(t, committedErr, change.ErrFileNotChanged, "a.txt is only changed in the folder")
	})

	t.Run("the old path of a rename is not a listed path", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"old.css": numberedLines(10)})
		fixture.git("mv", "old.css", "card.css")

		_, err := fixture.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
			GitChangeQueryDto: fixture.query(change.ChangeRangeUncommitted, false), Path: "old.css",
		})

		assert.ErrorIs(t, err, change.ErrFileNotChanged)
	})

	t.Run("new content is only read when asked", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "a\n"})
		fixture.write("a.txt", "b\n")

		withoutContent, err := fixture.proxy.ReadFileDiff(context.Background(), change.GitFileQueryDto{
			GitChangeQueryDto: fixture.query(change.ChangeRangeAll, false), Path: "a.txt",
		})

		require.NoError(t, err)
		assert.Empty(t, withoutContent.NewContent)
		assert.Equal(t, "b\n", string(fixture.read(change.ChangeRangeAll, false, "a.txt").NewContent))
	})

	t.Run("the new content is the folder's, not the last commit's", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"a.txt": "one\n"})
		fixture.write("a.txt", "two\n")
		fixture.commit("two")
		fixture.write("a.txt", "three\n")

		assert.Equal(t, "three\n", string(fixture.read(change.ChangeRangeAll, false, "a.txt").NewContent))
		assert.Equal(t, "two\n", string(fixture.read(change.ChangeRangeCommitted, false, "a.txt").NewContent))
	})
}

func TestParseHunks(t *testing.T) {
	t.Run("a header without counts means one line each", func(t *testing.T) {
		hunks, err := parseHunks("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -3 +3 @@\n-old\n+new\n")

		require.NoError(t, err)
		assert.Equal(t, [][4]int{{3, 1, 3, 1}}, hunkRanges(hunks))
	})

	tests := []struct {
		name  string
		patch string
	}{
		{name: "a hunk longer than its header", patch: "@@ -1 +1 @@\n-a\n+b\n+c\n"},
		{name: "a hunk shorter than its header", patch: "@@ -1,2 +1,2 @@\n-a\n"},
		{name: "a line with no marker inside a hunk", patch: "@@ -1 +1 @@\n-a\nXb\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseHunks(tt.patch)

			assert.Error(t, err)
		})
	}
}

func TestParseRawAndNumstat(t *testing.T) {
	t.Run("raw records of every status", func(t *testing.T) {
		zero := strings.Repeat("0", 40)
		raw := ":000000 100644 " + zero + " aaa A\x00new.txt\x00" +
			":100644 100644 bbb ccc M\x00mod.txt\x00" +
			":100644 000000 ddd " + zero + " D\x00gone.txt\x00" +
			":100644 100644 eee eee R100\x00old.txt\x00moved.txt\x00" +
			":100644 120000 fff ggg T\x00typed\x00"

		entries, err := parseRaw(raw)

		require.NoError(t, err)
		kinds := []change.ChangeKind{}
		for _, entry := range entries {
			kinds = append(kinds, entry.file.Kind)
		}
		assert.Equal(t, []change.ChangeKind{change.ChangeKindAdded, change.ChangeKindModified, change.ChangeKindDeleted, change.ChangeKindRenamed, change.ChangeKindModified}, kinds)
		assert.Equal(t, "old.txt", entries[3].file.OldPath)
		assert.Equal(t, "moved.txt", entries[3].file.Path)
		assert.Equal(t, "aaa", entries[0].newID)
	})

	t.Run("a raw record with a missing path is refused", func(t *testing.T) {
		_, err := parseRaw(":100644 100644 bbb ccc M\x00")

		assert.Error(t, err)
	})

	t.Run("a garbled raw record is refused", func(t *testing.T) {
		_, err := parseRaw("garbage\x00x\x00")

		assert.Error(t, err)
	})

	t.Run("numstat reads renames by their new path and binary by dashes", func(t *testing.T) {
		counts, err := parseNumstat("1\t2\tplain.txt\x00" + "0\t0\t\x00old.txt\x00new.txt\x00" + "-\t-\tlogo.png\x00")

		require.NoError(t, err)
		assert.Equal(t, lineCounts{added: 1, removed: 2}, counts["plain.txt"])
		assert.Contains(t, counts, "new.txt")
		assert.NotContains(t, counts, "old.txt")
		assert.True(t, counts["logo.png"].binary)
	})

	for name, output := range map[string]string{
		"a numstat record without tabs":    "garbage\x00",
		"a numstat rename without paths":   "0\t0\t\x00old.txt\x00",
		"a numstat record with odd counts": "x\ty\tfile\x00",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parseNumstat(output)

			assert.Error(t, err)
		})
	}
}

func TestWorktreeProxy_Fingerprints(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"a.txt": "alpha\n"})
	outside := t.TempDir()
	writeIn(t, outside, "secret.txt", "secret\n")
	require.NoError(t, os.Symlink(outside, filepath.Join(fixture.checkout, "escape")))
	require.NoError(t, os.Symlink("a.txt", filepath.Join(fixture.checkout, "link")))
	require.NoError(t, os.MkdirAll(filepath.Join(fixture.checkout, "dir"), 0o755))
	fixture.write("dir/file.txt", "inner\n")

	targetHash := sha256.Sum256([]byte("a.txt"))
	contentHash := sha256.Sum256([]byte("alpha\n"))
	got, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout,
		[]string{"a.txt", "missing.txt", "link", "dir", "dir/file.txt", "escape", "escape/secret.txt", "a.txt/below", "dir/nope/deeper"})

	require.NoError(t, err)
	assert.Equal(t, hex.EncodeToString(contentHash[:]), got["a.txt"], "a file is its content hash")
	assert.Equal(t, "absent", got["missing.txt"])
	assert.Equal(t, "link:"+hex.EncodeToString(targetHash[:]), got["link"], "a link is its target, never followed")
	assert.Equal(t, "directory", got["dir"])
	assert.NotEqual(t, "absent", got["dir/file.txt"])
	assert.True(t, strings.HasPrefix(got["escape"], "link:"), "a link to a folder outside stays a link")
	assert.Equal(t, "outside", got["escape/secret.txt"], "nothing behind a link that leaves the folder is read")
	assert.Equal(t, "absent", got["a.txt/below"], "a file has nothing below it")
	assert.Equal(t, "absent", got["dir/nope/deeper"])

	t.Run("editing a file changes its fingerprint and restoring it brings it back", func(t *testing.T) {
		fixture.write("a.txt", "beta\n")
		edited, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)
		fixture.write("a.txt", "alpha\n")
		restored, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"a.txt"})
		require.NoError(t, err)

		assert.NotEqual(t, got["a.txt"], edited["a.txt"])
		assert.Equal(t, got["a.txt"], restored["a.txt"])
	})

	t.Run("a pipe is special and is never read", func(t *testing.T) {
		pipePath := filepath.Join(fixture.checkout, "pipe")
		require.NoError(t, runMkfifo(pipePath))

		special, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"pipe"})

		require.NoError(t, err)
		assert.Equal(t, "special", special["pipe"])
	})
}

// snapshotOf is everything reading Changes must leave alone: the folder's index file, status, branch, commits and files.
func snapshotOf(t *testing.T, fixture *changeFixture) string {
	t.Helper()
	index, err := os.ReadFile(strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index")))
	require.NoError(t, err)
	indexSum := sha256.Sum256(index)
	files := []string{}
	require.NoError(t, filepath.WalkDir(fixture.checkout, func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		if entry.IsDir() || strings.Contains(path, string(filepath.Separator)+".git") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		sum := sha256.Sum256(content)
		files = append(files, path+"="+hex.EncodeToString(sum[:]))
		return nil
	}))
	return strings.Join([]string{
		hex.EncodeToString(indexSum[:]),
		fixture.git("rev-parse", "HEAD", "work", "main"),
		fixture.git("symbolic-ref", "HEAD"),
		strings.Join(files, "\n"),
	}, "\n--\n")
}

func TestWorktreeProxy_ReadingLeavesTheFolderUntouched(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"committed.txt": "c\n", "edited.txt": numberedLines(30), "old.css": numberedLines(10)})
	fixture.write("committed.txt", "changed in commit\n")
	fixture.commit("saved work")
	fixture.write("staged.txt", "staged\n")
	fixture.git("add", "staged.txt")
	fixture.write("edited.txt", strings.Replace(numberedLines(30), "line 5\n", "edited\n", 1))
	fixture.write("never-added.txt", "untracked\n")
	fixture.git("mv", "old.css", "card.css")
	require.NoError(t, os.Remove(filepath.Join(fixture.checkout, "committed.txt")))
	before := snapshotOf(t, fixture)
	statusBefore := fixture.git("status", "--porcelain=v2")
	storedBefore := storedObjectCount(t, fixture.repository)

	for _, changeRange := range []change.ChangeRange{change.ChangeRangeAll, change.ChangeRangeCommitted, change.ChangeRangeUncommitted} {
		for _, ignoreWhitespace := range []bool{false, true} {
			for _, file := range fixture.list(changeRange, ignoreWhitespace) {
				fixture.read(changeRange, ignoreWhitespace, file.Path)
			}
		}
	}
	_, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"edited.txt", "staged.txt", "never-added.txt"})
	require.NoError(t, err)

	assert.Equal(t, before, snapshotOf(t, fixture), "index file, refs, branch and files are byte-identical")
	assert.Equal(t, statusBefore, fixture.git("status", "--porcelain=v2"), "what is staged and unstaged is unchanged")
	assert.Equal(t, "R  old.css -> card.css\nA  staged.txt", strings.Join(stagedLines(fixture.git("status", "--porcelain")), "\n"))
	assert.Equal(t, storedBefore, storedObjectCount(t, fixture.repository), "nothing is stored in the repository")
}

func stagedLines(status string) []string {
	lines := []string{}
	for _, line := range strings.Split(strings.TrimSpace(status), "\n") {
		if len(line) > 1 && line[0] != ' ' && line[0] != '?' {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestWorktreeProxy_PathExists(t *testing.T) {
	fixture := newChangeFixture(t, nil)

	assert.True(t, fixture.proxy.PathExists(context.Background(), fixture.checkout))
	assert.False(t, fixture.proxy.PathExists(context.Background(), filepath.Join(fixture.checkout, "nope")))
}

func runMkfifo(path string) error {
	return syscall.Mkfifo(path, 0o600)
}

func TestWorktreeProxy_AnEditRightAfterGitWroteTheIndexIsNotMissed(t *testing.T) {
	// Same size and same file time as the staged entry, in the very second the index was written: git can only tell by
	// the "racily clean" rule, which compares with the index file's time — so the throw-away copy must keep that time.
	fixture := newChangeFixture(t, map[string]string{"a.txt": "aaaa\n"})
	past := time.Now().Add(-time.Hour).Truncate(time.Second)
	touch := func(path string) { require.NoError(t, os.Chtimes(path, past, past)) }
	file := filepath.Join(fixture.checkout, "a.txt")
	touch(file)
	fixture.git("add", "--renormalize", "a.txt")
	fixture.git("update-index", "--really-refresh")
	touch(strings.TrimSpace(fixture.git("rev-parse", "--path-format=absolute", "--git-path", "index")))
	fixture.write("a.txt", "bbbb\n")
	touch(file)

	files := fixture.list(change.ChangeRangeUncommitted, false)
	stats, err := fixture.proxy.DiffStats(context.Background(), fixture.checkout, "main")

	assert.Equal(t, []string{"a.txt"}, paths(files))
	require.NoError(t, err)
	assert.Equal(t, 1, stats.FilesChanged)
}

func TestWorktreeProxy_TypeChangesOpen(t *testing.T) {
	t.Run("a symlink replaced by a regular file", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"target.txt": "t\n"})
		require.NoError(t, os.Symlink("target.txt", filepath.Join(fixture.checkout, "l")))
		fixture.commit("add link")
		require.NoError(t, os.Remove(filepath.Join(fixture.checkout, "l")))
		fixture.write("l", "now a file\nsecond\n")

		file := onlyFile(t, fixture.list(change.ChangeRangeUncommitted, false))
		diff := fixture.read(change.ChangeRangeUncommitted, false, "l")

		assert.Equal(t, change.ChangeKindModified, file.Kind)
		assert.Equal(t, "l", file.Path)
		require.Len(t, diff.Hunks, 2, "the old version is removed, then the new version is added")
		assert.Equal(t, [4]int{1, 1, 0, 0}, hunkRanges(diff.Hunks)[0])
		assert.Equal(t, []change.DiffHunkLineDto{{Kind: change.LineKindRemoved, Text: "target.txt", NoFinalNewline: true}}, diff.Hunks[0].Lines)
		assert.Equal(t, [4]int{0, 0, 1, 2}, hunkRanges(diff.Hunks)[1])
		assert.Equal(t, []change.DiffHunkLineDto{
			{Kind: change.LineKindAdded, Text: "now a file"},
			{Kind: change.LineKindAdded, Text: "second"},
		}, diff.Hunks[1].Lines)
		assert.Equal(t, "now a file\nsecond\n", string(diff.NewContent))
	})

	t.Run("a regular file replaced by a symlink", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"target.txt": "t\n", "swap": "content\n"})
		require.NoError(t, os.Remove(filepath.Join(fixture.checkout, "swap")))
		require.NoError(t, os.Symlink("target.txt", filepath.Join(fixture.checkout, "swap")))

		diff := fixture.read(change.ChangeRangeUncommitted, false, "swap")

		require.Len(t, diff.Hunks, 2)
		assert.Equal(t, []change.DiffHunkLineDto{{Kind: change.LineKindRemoved, Text: "content"}}, diff.Hunks[0].Lines)
		assert.Equal(t, []change.DiffHunkLineDto{{Kind: change.LineKindAdded, Text: "target.txt", NoFinalNewline: true}}, diff.Hunks[1].Lines)
	})

	t.Run("a type change in a commit opens too", func(t *testing.T) {
		fixture := newChangeFixture(t, map[string]string{"target.txt": "t\n", "swap": "content\n"})
		require.NoError(t, os.Remove(filepath.Join(fixture.checkout, "swap")))
		require.NoError(t, os.Symlink("target.txt", filepath.Join(fixture.checkout, "swap")))
		fixture.commit("swap for a link")

		diff := fixture.read(change.ChangeRangeCommitted, false, "swap")

		assert.Len(t, diff.Hunks, 2)
	})
}

func TestWorktreeProxy_BlankContextLinesDoNotDependOnUserConfiguration(t *testing.T) {
	// A stock git option prints an empty context line as an empty line; the answer must not change with it.
	globalConfig := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(globalConfig, []byte("[diff]\n\tsuppressBlankEmpty = true\n"), 0o644))
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	fixture := newChangeFixture(t, map[string]string{"f.txt": "a\n\nb\nc\nd\n"})
	fixture.git("config", "diff.suppressBlankEmpty", "true")
	fixture.write("f.txt", "a\n\nb\nC\nd\n")

	diff := fixture.read(change.ChangeRangeUncommitted, false, "f.txt")

	require.Len(t, diff.Hunks, 1)
	assert.Equal(t, []change.DiffHunkLineDto{
		{Kind: change.LineKindUnchanged, Text: "a"},
		{Kind: change.LineKindUnchanged, Text: ""},
		{Kind: change.LineKindUnchanged, Text: "b"},
		{Kind: change.LineKindRemoved, Text: "c"},
		{Kind: change.LineKindAdded, Text: "C"},
		{Kind: change.LineKindUnchanged, Text: "d"},
	}, diff.Hunks[0].Lines)
}

func TestParseHunks_ReadsWhatGitCanPrint(t *testing.T) {
	t.Run("an empty line inside a hunk is an empty unchanged line", func(t *testing.T) {
		hunks, err := parseHunks("@@ -1,3 +1,3 @@\n a\n\n-b\n+c\n")

		require.NoError(t, err)
		assert.Equal(t, []change.DiffHunkLineDto{
			{Kind: change.LineKindUnchanged, Text: "a"},
			{Kind: change.LineKindUnchanged, Text: ""},
			{Kind: change.LineKindRemoved, Text: "b"},
			{Kind: change.LineKindAdded, Text: "c"},
		}, hunks[0].Lines)
	})

	t.Run("a type change's two diff blocks become consecutive hunks", func(t *testing.T) {
		patch := "diff --git a/l b/l\ndeleted file mode 120000\nindex 1..0\n--- a/l\n+++ /dev/null\n@@ -1 +0,0 @@\n-target\n\\ No newline at end of file\n" +
			"diff --git a/l b/l\nnew file mode 100644\nindex 0..2\n--- /dev/null\n+++ b/l\n@@ -0,0 +1 @@\n+content\n"

		hunks, err := parseHunks(patch)

		require.NoError(t, err)
		assert.Equal(t, [][4]int{{1, 1, 0, 0}, {0, 0, 1, 1}}, hunkRanges(hunks))
		assert.True(t, hunks[0].Lines[0].NoFinalNewline)
		assert.False(t, hunks[1].Lines[0].NoFinalNewline)
	})

	t.Run("an empty line where a removed or added line is still due is refused", func(t *testing.T) {
		_, err := parseHunks("@@ -1,2 +0,0 @@\n-a\n\n")

		assert.Error(t, err)
	})
}

func TestFingerprintIn_NeverFollowsOrWaits(t *testing.T) {
	directory := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.txt")
	require.NoError(t, os.WriteFile(outside, []byte("not the folder's\n"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(directory, "swapped-for-link")))
	require.NoError(t, runMkfifo(filepath.Join(directory, "swapped-for-pipe")))
	require.NoError(t, os.Mkdir(filepath.Join(directory, "swapped-for-folder"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "regular"), []byte("alpha\n"), 0o644))
	linkTarget := sha256.Sum256([]byte(outside))
	outsideContent := sha256.Sum256([]byte("not the folder's\n"))
	regularContent := sha256.Sum256([]byte("alpha\n"))

	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{name: "a link is its target's hash, not the linked content", path: "swapped-for-link", expected: "link:" + hex.EncodeToString(linkTarget[:])},
		{name: "a pipe is special", path: "swapped-for-pipe", expected: "special"},
		{name: "a folder is a directory", path: "swapped-for-folder", expected: "directory"},
		{name: "a regular file is its content hash", path: "regular", expected: hex.EncodeToString(regularContent[:])},
		{name: "nothing is absent", path: "gone", expected: "absent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answered := make(chan string, 1)
			go func() {
				root, err := os.OpenRoot(directory)
				require.NoError(t, err)
				defer func() { _ = root.Close() }()
				answered <- fingerprintIn(root, tt.path)
			}()

			select {
			case fingerprint := <-answered:
				assert.Equal(t, tt.expected, fingerprint)
				assert.NotEqual(t, hex.EncodeToString(outsideContent[:]), fingerprint)
			case <-time.After(5 * time.Second):
				t.Fatal("fingerprinting waited on the file")
			}
		})
	}
}

func TestWorktreeProxy_FingerprintsNeverLeaveTheFolder(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"src/login.go": "inside\n"})
	outside := t.TempDir()
	writeIn(t, outside, "login.go", "outside\n")
	outsideHash := sha256.Sum256([]byte("outside\n"))
	insideHash := sha256.Sum256([]byte("inside\n"))
	ctx := context.Background()

	t.Run("an intermediate folder that is a link to an outside folder is not entered", func(t *testing.T) {
		require.NoError(t, os.Symlink(outside, filepath.Join(fixture.checkout, "lnk")))

		got, err := fixture.proxy.Fingerprints(ctx, fixture.checkout, []string{"lnk/login.go", "lnk", "lnk/nope.go"})

		require.NoError(t, err)
		assert.Equal(t, "outside", got["lnk/login.go"])
		assert.NotEqual(t, hex.EncodeToString(outsideHash[:]), got["lnk/login.go"])
		assert.True(t, strings.HasPrefix(got["lnk"], "link:"), "the link itself is fingerprinted as a link")
		assert.Equal(t, "outside", got["lnk/nope.go"], "the refusal comes before the lookup")
	})

	t.Run("a link to a folder inside stays inside", func(t *testing.T) {
		require.NoError(t, os.Symlink("src", filepath.Join(fixture.checkout, "inner")))

		got, err := fixture.proxy.Fingerprints(ctx, fixture.checkout, []string{"inner/login.go"})

		require.NoError(t, err)
		assert.Equal(t, hex.EncodeToString(insideHash[:]), got["inner/login.go"])
	})

	t.Run("a folder swapped for a link to an outside folder while fingerprinting never reads the outside file", func(t *testing.T) {
		swapping := filepath.Join(fixture.checkout, "swapping")
		spare := filepath.Join(fixture.checkout, "spare")
		require.NoError(t, os.MkdirAll(swapping, 0o755))
		writeIn(t, fixture.checkout, "swapping/login.go", "inside\n")
		stop := make(chan struct{})
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			for {
				select {
				case <-stop:
					return
				default:
				}
				// Move the real folder aside, put a link to the outside folder in its place, then put the folder back.
				_ = os.Rename(swapping, spare)
				_ = os.Symlink(outside, swapping)
				_ = os.Remove(swapping)
				_ = os.Rename(spare, swapping)
			}
		}()
		defer func() { close(stop); <-finished }()

		deadline := time.Now().Add(300 * time.Millisecond)
		for time.Now().Before(deadline) {
			got, err := fixture.proxy.Fingerprints(ctx, fixture.checkout, []string{"swapping/login.go"})

			require.NoError(t, err)
			require.NotEqual(t, hex.EncodeToString(outsideHash[:]), got["swapping/login.go"], "the outside file was hashed")
		}
	})

	t.Run("a folder that does not exist cannot be opened", func(t *testing.T) {
		_, err := fixture.proxy.Fingerprints(ctx, filepath.Join(fixture.checkout, "nowhere"), []string{"a"})

		assert.Error(t, err)
	})
}

func TestFingerprintIn_AnEscapingLinkIsOutside(t *testing.T) {
	// os.Root does not export its escape error, so it is recognised by its message; this test builds real escaping links so
	// that a Go release that rewords the message fails here instead of silently turning "outside" into "unreadable".
	directory := t.TempDir()
	outside := t.TempDir()
	writeIn(t, outside, "login.go", "outside\n")
	require.NoError(t, os.Symlink(outside, filepath.Join(directory, "lnk")))
	require.NoError(t, os.Symlink("../outside-name", filepath.Join(directory, "up")))
	require.NoError(t, os.Mkdir(filepath.Join(directory, "sub"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(outside, "login.go"), filepath.Join(directory, "sub", "file")))
	root, err := os.OpenRoot(directory)
	require.NoError(t, err)
	defer func() { _ = root.Close() }()

	assert.Equal(t, "outside", fingerprintIn(root, "lnk/login.go"))
	assert.Equal(t, "outside", fingerprintIn(root, "up/x/y"))
	assert.True(t, strings.HasPrefix(fingerprintIn(root, "sub/file"), "link:"), "the link itself is a link, whatever it points to")
}

func TestFingerprintIn_ALinkSwappedForSomethingElseBeforeItIsReadIsUnreadable(t *testing.T) {
	// The path is a link when it is looked at and none any more when the link is read, which then fails with EINVAL. A
	// folder takes its place, not a file: a folder is never opened, so only a look that falls between the two gives
	// "unreadable", and the swapping goes on until one does.
	directory := t.TempDir()
	path := filepath.Join(directory, "swapping")
	root, err := os.OpenRoot(directory)
	require.NoError(t, err)
	defer func() { _ = root.Close() }()
	stop := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.Symlink("target", path)
			_ = os.Remove(path)
			_ = os.Mkdir(path, 0o700)
			_ = os.Remove(path)
		}
	}()
	defer func() { close(stop); <-finished }()

	for deadline := time.Now().Add(30 * time.Second); fingerprintIn(root, "swapping") != "unreadable"; {
		require.True(t, time.Now().Before(deadline), "no look fell between the link and what took its place")
	}
}

func TestWorktreeProxy_ALoopingLinkedFolderDoesNotFailTheList(t *testing.T) {
	fixture := newChangeFixture(t, map[string]string{"pkg/a.go": "package pkg\n"})
	before, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"pkg/a.go"})
	require.NoError(t, err)
	require.NotContains(t, []string{"absent", "outside", "unreadable"}, before["pkg/a.go"])
	// The agent replaces the folder by a link to itself.
	require.NoError(t, os.RemoveAll(filepath.Join(fixture.checkout, "pkg")))
	require.NoError(t, os.Symlink("pkg", filepath.Join(fixture.checkout, "pkg")))

	files := fixture.list(change.ChangeRangeUncommitted, false)
	after, err := fixture.proxy.Fingerprints(context.Background(), fixture.checkout, []string{"pkg/a.go", "pkg"})

	require.NoError(t, err)
	assert.Equal(t, []string{"pkg", "pkg/a.go"}, paths(files), "git lists the link as added and the file as deleted")
	assert.Equal(t, "unreadable", after["pkg/a.go"])
	assert.NotEqual(t, before["pkg/a.go"], after["pkg/a.go"], "so a mark taken before reads as changed since viewed")
	assert.True(t, strings.HasPrefix(after["pkg"], "link:"))
}
