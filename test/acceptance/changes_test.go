//go:build acceptance

package acceptance

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	projectv1connect "github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
)

// ---- helpers (all prefixed ch to avoid clashing with other acceptance files) ----

const (
	chAll         = changev1.ChangeRange_CHANGE_RANGE_ALL
	chCommitted   = changev1.ChangeRange_CHANGE_RANGE_COMMITTED
	chUncommitted = changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED

	chAdded    = changev1.ChangeKind_CHANGE_KIND_ADDED
	chModified = changev1.ChangeKind_CHANGE_KIND_MODIFIED
	chDeleted  = changev1.ChangeKind_CHANGE_KIND_DELETED
	chRenamed  = changev1.ChangeKind_CHANGE_KIND_RENAMED
)

// chOpts is how a request is shaped; the zero value is "no Range named, whitespace shown, no large files".
type chOpts struct {
	rng          changev1.ChangeRange
	ignoreWS     bool
	includeLarge bool
}

// chEnv is a daemon with Project "alpha" and one Worktree of it.
type chEnv struct {
	t       *testing.T
	d       *Daemon
	repo    string
	project string
	wt      *worktreev1.Worktree
	dir     string
	c       changev1connect.ChangeServiceClient
}

func chWriteFile(t *testing.T, dir, name, content string) {
	t.Helper()
	full := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

// chStart starts a daemon, registers Project "alpha" over a fresh repository whose main holds seed, and creates a
// Worktree "agent" of it.
func chStart(t *testing.T, seed map[string]string, opts ...DaemonOption) *chEnv {
	t.Helper()
	d := StartDaemon(t, opts...)
	repo := NewGitRepo(t)
	mustRegister(t, NewClient(d, projectv1connect.NewProjectServiceClient), repo, strPtr("alpha"))
	if len(seed) > 0 {
		for name, content := range seed {
			chWriteFile(t, repo, name, content)
		}
		wtGit(t, repo, "add", "-A")
		wtGit(t, repo, "commit", "-m", "seed")
	}
	e := &chEnv{t: t, d: d, repo: repo, project: "alpha", c: NewClient(d, changev1connect.NewChangeServiceClient)}
	e.wt = wtCreate(t, wtClient(d), repo, "agent", "main")
	e.dir = e.wt.CheckoutPath
	return e
}

// another creates a second Worktree of the same Project.
func (e *chEnv) another(owner string) *chEnv {
	e.t.Helper()
	other := *e
	other.wt = wtCreate(e.t, wtClient(e.d), e.repo, owner, "main")
	other.dir = other.wt.CheckoutPath
	return &other
}

func (e *chEnv) write(name, content string) { chWriteFile(e.t, e.dir, name, content) }

func (e *chEnv) git(args ...string) string {
	e.t.Helper()
	return wtGit(e.t, e.dir, args...)
}

func (e *chEnv) commitAll(message string) {
	e.t.Helper()
	e.git("add", "-A")
	e.git("commit", "-m", message)
}

func (e *chEnv) tryList(o chOpts) (*changev1.ListChangesResponse, error) {
	res, err := e.c.ListChanges(context.Background(), connect.NewRequest(&changev1.ListChangesRequest{
		Project: e.project, WorktreeId: e.wt.WorktreeId, Range: o.rng, IgnoreWhitespace: o.ignoreWS,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (e *chEnv) list(o chOpts) *changev1.ListChangesResponse {
	e.t.Helper()
	res, err := e.tryList(o)
	require.NoError(e.t, err)
	return res
}

func (e *chEnv) tryFile(path string, o chOpts) (*changev1.GetFileChangeResponse, error) {
	res, err := e.c.GetFileChange(context.Background(), connect.NewRequest(&changev1.GetFileChangeRequest{
		Project: e.project, WorktreeId: e.wt.WorktreeId, Path: path,
		Range: o.rng, IgnoreWhitespace: o.ignoreWS, IncludeLarge: o.includeLarge,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (e *chEnv) file(path string, o chOpts) *changev1.GetFileChangeResponse {
	e.t.Helper()
	res, err := e.tryFile(path, o)
	require.NoError(e.t, err)
	return res
}

func (e *chEnv) tryLines(path string, from, to int32, o chOpts) ([]*changev1.DiffLine, error) {
	res, err := e.c.GetUnchangedLines(context.Background(), connect.NewRequest(&changev1.GetUnchangedLinesRequest{
		Project: e.project, WorktreeId: e.wt.WorktreeId, Path: path,
		Range: o.rng, IgnoreWhitespace: o.ignoreWS, FromLine: from, ToLine: to,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Lines, nil
}

func (e *chEnv) lines(path string, from, to int32, o chOpts) []*changev1.DiffLine {
	e.t.Helper()
	lines, err := e.tryLines(path, from, to, o)
	require.NoError(e.t, err)
	return lines
}

func (e *chEnv) tryMark(path string) error {
	_, err := e.c.MarkViewed(context.Background(), connect.NewRequest(&changev1.MarkViewedRequest{
		Project: e.project, WorktreeId: e.wt.WorktreeId, Path: path,
	}))
	return err
}

func (e *chEnv) mark(path string) {
	e.t.Helper()
	require.NoError(e.t, e.tryMark(path))
}

func (e *chEnv) tryUnmark(path string) error {
	_, err := e.c.UnmarkViewed(context.Background(), connect.NewRequest(&changev1.UnmarkViewedRequest{
		Project: e.project, WorktreeId: e.wt.WorktreeId, Path: path,
	}))
	return err
}

func (e *chEnv) unmark(path string) {
	e.t.Helper()
	require.NoError(e.t, e.tryUnmark(path))
}

func (e *chEnv) cli(args ...string) CLIResult {
	e.t.Helper()
	return RunCLI(e.t, wtCLIEnv(e.d), append([]string{"worktree"}, args...)...)
}

func chPaths(res *changev1.ListChangesResponse) []string {
	paths := make([]string, 0, len(res.Files))
	for _, f := range res.Files {
		paths = append(paths, f.Path)
	}
	return paths
}

func chEntry(t *testing.T, res *changev1.ListChangesResponse, path string) *changev1.ChangedFile {
	t.Helper()
	for _, f := range res.Files {
		if f.Path == path {
			return f
		}
	}
	require.Failf(t, "entry missing", "%q is not in %v", path, chPaths(res))
	return nil
}

// chBuild makes a file of n lines "line 1".."line n". overrides replace a line's text; insertAfter adds lines after
// the given original line number.
func chBuild(n int, overrides map[int]string, insertAfter map[int][]string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		text, ok := overrides[i]
		if !ok {
			text = fmt.Sprintf("line %d", i)
		}
		b.WriteString(text + "\n")
		for _, extra := range insertAfter[i] {
			b.WriteString(extra + "\n")
		}
	}
	return b.String()
}

// chShape renders lines as "<marker> <old> <new> <text>"; marker is space, - or +; a missing number is 0.
func chShape(lines []*changev1.DiffLine) []string {
	shape := make([]string, 0, len(lines))
	for _, l := range lines {
		marker := " "
		switch l.Kind {
		case changev1.LineKind_LINE_KIND_REMOVED:
			marker = "-"
		case changev1.LineKind_LINE_KIND_ADDED:
			marker = "+"
		}
		shape = append(shape, fmt.Sprintf("%s %d %d %s", marker, l.OldNumber, l.NewNumber, l.Text))
	}
	return shape
}

// chCtx is the expected shape of unchanged "line N" lines with old numbers from..to; new = old + offset.
func chCtx(from, to, offset int) []string {
	shape := make([]string, 0, to-from+1)
	for old := from; old <= to; old++ {
		shape = append(shape, fmt.Sprintf("  %d %d line %d", old, old+offset, old))
	}
	return shape
}

func chRem(old int, text string) string  { return fmt.Sprintf("- %d 0 %s", old, text) }
func chAdd(next int, text string) string { return fmt.Sprintf("+ 0 %d %s", next, text) }

func chJoin(parts ...[]string) []string {
	joined := []string{}
	for _, p := range parts {
		joined = append(joined, p...)
	}
	return joined
}

func chSectionShape(s *changev1.ChangedSection) []string { return chShape(s.Lines) }

func chLinesOfKind(sections []*changev1.ChangedSection, kind changev1.LineKind) []*changev1.DiffLine {
	var found []*changev1.DiffLine
	for _, s := range sections {
		for _, l := range s.Lines {
			if l.Kind == kind {
				found = append(found, l)
			}
		}
	}
	return found
}

func chRemoved(sections []*changev1.ChangedSection) []*changev1.DiffLine {
	return chLinesOfKind(sections, changev1.LineKind_LINE_KIND_REMOVED)
}

func chAddedLines(sections []*changev1.ChangedSection) []*changev1.DiffLine {
	return chLinesOfKind(sections, changev1.LineKind_LINE_KIND_ADDED)
}

func chWords(l *changev1.DiffLine) [][2]int32 {
	words := [][2]int32{}
	for _, w := range l.ChangedWords {
		words = append(words, [2]int32{w.Start, w.End})
	}
	return words
}

// chBinary makes size bytes that git treats as binary (a NUL early on), distinguished by flavour.
func chBinary(size int, flavour byte) string {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i*7) + flavour
	}
	b[1] = 0
	return string(b)
}

func chSnapshot(t *testing.T, dir string) string {
	t.Helper()
	parts := []string{
		wtGit(t, dir, "rev-parse", "HEAD"),
		wtGit(t, dir, "rev-parse", "--abbrev-ref", "HEAD"),
		wtGit(t, dir, "log", "--format=%H", "-n", "50"),
		wtGit(t, dir, "ls-files", "-s"),
		wtGit(t, dir, "status", "--porcelain"),
	}
	var files []string
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Name() == ".git" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, _ := filepath.Rel(dir, path)
		files = append(files, rel+"="+string(content))
		return nil
	}))
	sort.Strings(files)
	return strings.Join(append(parts, files...), "\n---\n")
}

// ---- US-01 ----

// chRangesSetup: saved work changed "a.txt"; the folder holds a never committed "b.txt".
func chRangesSetup(t *testing.T) *chEnv {
	t.Helper()
	e := chStart(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
	e.write("a.txt", "one\nTWO\nthree\n")
	e.commitAll("change a")
	e.write("b.txt", "new\n")
	return e
}

func TestChanges_US01_Ranges(t *testing.T) {
	t.Run("All changes hold committed and uncommitted work", func(t *testing.T) {
		e := chRangesSetup(t)

		res := e.list(chOpts{})

		assert.Equal(t, []string{"a.txt", "b.txt"}, chPaths(res))
		assert.Equal(t, chModified, chEntry(t, res, "a.txt").Kind)
		assert.Equal(t, chAdded, chEntry(t, res, "b.txt").Kind)
	})

	t.Run("Committed only", func(t *testing.T) {
		e := chRangesSetup(t)

		res := e.list(chOpts{rng: chCommitted})

		assert.Equal(t, []string{"a.txt"}, chPaths(res))
	})

	t.Run("Uncommitted only", func(t *testing.T) {
		e := chRangesSetup(t)

		res := e.list(chOpts{rng: chUncommitted})

		assert.Equal(t, []string{"b.txt"}, chPaths(res))
		assert.Equal(t, chAdded, chEntry(t, res, "b.txt").Kind)
	})

	t.Run("An edit to a committed file that is not yet committed counts as uncommitted", func(t *testing.T) {
		e := chStart(t, map[string]string{"c.txt": "one\ntwo\nthree\n"})
		e.write("c.txt", "one\nTWO\nthree\n")

		res := e.list(chOpts{rng: chUncommitted})

		require.Equal(t, []string{"c.txt"}, chPaths(res))
		entry := chEntry(t, res, "c.txt")
		assert.Equal(t, chModified, entry.Kind)
		assert.EqualValues(t, 1, entry.AddedLines)
		assert.EqualValues(t, 1, entry.RemovedLines)
	})

	t.Run("A staged but uncommitted file counts as uncommitted", func(t *testing.T) {
		e := chStart(t, nil)
		e.write("d.txt", "d\n")
		e.git("add", "d.txt")

		uncommitted := e.list(chOpts{rng: chUncommitted})
		all := e.list(chOpts{rng: chAll})
		committed := e.list(chOpts{rng: chCommitted})

		assert.Equal(t, []string{"d.txt"}, chPaths(uncommitted))
		assert.Equal(t, chAdded, chEntry(t, uncommitted, "d.txt").Kind)
		assert.Equal(t, []string{"d.txt"}, chPaths(all))
		assert.Equal(t, chAdded, chEntry(t, all, "d.txt").Kind)
		assert.Empty(t, committed.Files)
	})

	t.Run("Work added to the Base Branch after the split-off is never shown", func(t *testing.T) {
		e := chRangesSetup(t)
		wtCommitFile(t, e.repo, "c.txt", "later on main\n")

		for _, rng := range []changev1.ChangeRange{chAll, chCommitted, chUncommitted} {
			res := e.list(chOpts{rng: rng})
			assert.NotContains(t, chPaths(res), "c.txt", "range %v", rng)
		}
	})

	t.Run("A file changed in both a commit and the folder shows once with its final content", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\nB\nC\n"})
		e.write("a.txt", "two\nB\nC\n")
		e.commitAll("one to two")
		e.write("a.txt", "three\nB\nC\n")

		res := e.list(chOpts{rng: chAll})
		file := e.file("a.txt", chOpts{rng: chAll})

		assert.Equal(t, []string{"a.txt"}, chPaths(res))
		require.Len(t, file.Sections, 1)
		assert.Equal(t, []string{chRem(1, "one"), chAdd(1, "three"), "  2 2 B", "  3 3 C"},
			chSectionShape(file.Sections[0])[0:4])
		assert.Equal(t, []string{"one"}, linesText(chRemoved(file.Sections)))
		assert.Equal(t, []string{"three"}, linesText(chAddedLines(file.Sections)))
	})

	t.Run("A Worktree without changes answers an empty list", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})

		res := e.list(chOpts{})
		cli := e.cli("changes", e.project, e.wt.WorktreeId)

		assert.Empty(t, res.Files)
		assert.EqualValues(t, 0, res.FileCount)
		assert.EqualValues(t, 0, res.AddedLines)
		assert.EqualValues(t, 0, res.RemovedLines)
		assert.EqualValues(t, 0, res.ViewedCount)
		assert.EqualValues(t, 0, res.LinesLeft)
		assert.Equal(t, 0, cli.ExitCode, cli.Stderr)
		assert.Equal(t, "no changes\n", cli.Stdout)
	})

	t.Run("Files git is told to ignore are not shown", func(t *testing.T) {
		e := chStart(t, map[string]string{".gitignore": "*.log\n"})
		e.write("debug.log", "noise\n")

		res := e.list(chOpts{})

		assert.NotContains(t, chPaths(res), "debug.log")
		assert.Empty(t, res.Files)
	})
}

func linesText(lines []*changev1.DiffLine) []string {
	texts := make([]string, 0, len(lines))
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	return texts
}

// ---- US-02 ----

func TestChanges_US02_ReadLineByLine(t *testing.T) {
	t.Run("One changed line with its changed word marked", func(t *testing.T) {
		e := chStart(t, map[string]string{"config.txt": chBuild(100, map[int]string{15: "timeout = 30"}, nil)})
		e.write("config.txt", chBuild(100, map[int]string{15: "timeout = 60"}, nil))

		file := e.file("config.txt", chOpts{})

		require.Len(t, file.Sections, 1)
		assert.Equal(t, chJoin(chCtx(12, 14, 0), []string{chRem(15, "timeout = 30"), chAdd(15, "timeout = 60")}, chCtx(16, 18, 0)),
			chSectionShape(file.Sections[0]))
		assert.Equal(t, [][2]int32{{10, 12}}, chWords(chRemoved(file.Sections)[0]))
		assert.Equal(t, [][2]int32{{10, 12}}, chWords(chAddedLines(file.Sections)[0]))
	})

	t.Run("Changed words are found anywhere in the line, not only at its ends", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(5, map[int]string{3: "a := compute(x, y)"}, nil)})
		e.write("f.txt", chBuild(5, map[int]string{3: "b := compute(x, z)"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, chRemoved(file.Sections), 1)
		require.Len(t, chAddedLines(file.Sections), 1)
		assert.Equal(t, [][2]int32{{0, 1}, {16, 17}}, chWords(chRemoved(file.Sections)[0]))
		assert.Equal(t, [][2]int32{{0, 1}, {16, 17}}, chWords(chAddedLines(file.Sections)[0]))
	})

	t.Run("Words inserted into a line are marked only on the added side", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(5, map[int]string{3: "sessions.Clear(ctx)"}, nil)})
		e.write("f.txt", chBuild(5, map[int]string{3: "sessions.Clear(ctx, sessions.All)"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, chRemoved(file.Sections), 1)
		require.Len(t, chAddedLines(file.Sections), 1)
		assert.Equal(t, [][2]int32{{18, 32}}, chWords(chAddedLines(file.Sections)[0]))
		assert.Empty(t, chWords(chRemoved(file.Sections)[0]))
	})

	t.Run("Lines that share nothing are banded without Changed Words", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(5, map[int]string{3: `return errors.New("login failed")`}, nil)})
		e.write("f.txt", chBuild(5, map[int]string{3: "attempts.Record(ctx, email)"}, nil))

		file := e.file("f.txt", chOpts{})

		removed, added := chRemoved(file.Sections), chAddedLines(file.Sections)
		require.Len(t, removed, 1)
		require.Len(t, added, 1)
		assert.Equal(t, `return errors.New("login failed")`, removed[0].Text)
		assert.Equal(t, "attempts.Record(ctx, email)", added[0].Text)
		assert.Empty(t, chWords(removed[0]))
		assert.Empty(t, chWords(added[0]))
	})

	t.Run("Two changes far apart make two sections with their own line numbers", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{15: "changed 15", 60: "changed 60"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, file.Sections, 2)
		assert.Equal(t, chJoin(chCtx(12, 14, 0), []string{chRem(15, "line 15"), chAdd(15, "changed 15")}, chCtx(16, 18, 0)),
			chSectionShape(file.Sections[0]))
		assert.Equal(t, chJoin(chCtx(57, 59, 0), []string{chRem(60, "line 60"), chAdd(60, "changed 60")}, chCtx(61, 63, 0)),
			chSectionShape(file.Sections[1]))
		first, second := file.Sections[0], file.Sections[1]
		assert.EqualValues(t, []int32{12, 7, 12, 7}, []int32{first.OldStart, first.OldCount, first.NewStart, first.NewCount})
		assert.EqualValues(t, []int32{57, 7, 57, 7}, []int32{second.OldStart, second.OldCount, second.NewStart, second.NewCount})
	})

	t.Run("Line numbers follow inserted lines", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{60: "changed 60"}, map[int][]string{5: {"inserted A", "inserted B"}}))

		file := e.file("f.txt", chOpts{})

		require.Len(t, file.Sections, 2)
		assert.Equal(t,
			chJoin(chCtx(3, 5, 0), []string{chAdd(6, "inserted A"), chAdd(7, "inserted B")},
				[]string{"  6 8 line 6", "  7 9 line 7", "  8 10 line 8"}),
			chSectionShape(file.Sections[0]))
		first, second := file.Sections[0], file.Sections[1]
		assert.EqualValues(t, []int32{3, 6, 3, 8}, []int32{first.OldStart, first.OldCount, first.NewStart, first.NewCount})
		assert.Equal(t,
			chJoin(chCtx(57, 59, 2), []string{chRem(60, "line 60"), chAdd(62, "changed 60")}, chCtx(61, 63, 2)),
			chSectionShape(second))
		assert.EqualValues(t, []int32{57, 7, 59, 7}, []int32{second.OldStart, second.OldCount, second.NewStart, second.NewCount})
	})

	t.Run("Changes close together share one section", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{15: "changed 15", 22: "changed 22"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, file.Sections, 1)
		assert.Equal(t,
			chJoin(chCtx(12, 14, 0), []string{chRem(15, "line 15"), chAdd(15, "changed 15")}, chCtx(16, 21, 0),
				[]string{chRem(22, "line 22"), chAdd(22, "changed 22")}, chCtx(23, 25, 0)),
			chSectionShape(file.Sections[0]))
	})

	t.Run("Changes 7 unchanged lines apart make two sections", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{15: "changed 15", 23: "changed 23"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, file.Sections, 2)
		assert.Equal(t, chJoin(chCtx(12, 14, 0), []string{chRem(15, "line 15"), chAdd(15, "changed 15")}, chCtx(16, 18, 0)),
			chSectionShape(file.Sections[0]))
		assert.Equal(t, chJoin(chCtx(20, 22, 0), []string{chRem(23, "line 23"), chAdd(23, "changed 23")}, chCtx(24, 26, 0)),
			chSectionShape(file.Sections[1]))
	})

	t.Run("A change near the top has fewer lines before it", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{2: "changed 2"}, nil))

		file := e.file("f.txt", chOpts{})

		require.Len(t, file.Sections, 1)
		assert.Equal(t, chJoin(chCtx(1, 1, 0), []string{chRem(2, "line 2"), chAdd(2, "changed 2")}, chCtx(3, 5, 0)),
			chSectionShape(file.Sections[0]))
		assert.EqualValues(t, 1, file.Sections[0].OldStart)
		assert.EqualValues(t, 5, file.Sections[0].OldCount)
	})

	t.Run("The last line lost its final line break", func(t *testing.T) {
		e := chStart(t, map[string]string{"notes.txt": "start\nend\n"})
		e.write("notes.txt", "start\nend")

		file := e.file("notes.txt", chOpts{})

		removed, added := chRemoved(file.Sections), chAddedLines(file.Sections)
		require.Len(t, removed, 1)
		require.Len(t, added, 1)
		assert.Equal(t, "end", removed[0].Text)
		assert.Equal(t, "end", added[0].Text)
		assert.True(t, added[0].NoFinalNewline)
		assert.False(t, removed[0].NoFinalNewline)
	})

	t.Run("The last line gained a final line break", func(t *testing.T) {
		e := chStart(t, map[string]string{"notes.txt": "start\nend"})
		e.write("notes.txt", "start\nend\n")

		file := e.file("notes.txt", chOpts{})

		removed, added := chRemoved(file.Sections), chAddedLines(file.Sections)
		require.Len(t, removed, 1)
		require.Len(t, added, 1)
		assert.Equal(t, "end", removed[0].Text)
		assert.Equal(t, "end", added[0].Text)
		assert.True(t, removed[0].NoFinalNewline)
		assert.False(t, added[0].NoFinalNewline)
	})

	t.Run("Opening a file the Range did not change is refused", func(t *testing.T) {
		e := chStart(t, map[string]string{"other.txt": "same\n", "a.txt": "one\n"})
		e.write("a.txt", "two\n")

		_, err := e.tryFile("other.txt", chOpts{})

		wtRequireRefusal(t, err, connect.CodeNotFound, "file not changed")
	})
}

// ---- US-03 ----

func TestChanges_US03_UnchangedLines(t *testing.T) {
	t.Run("The unchanged lines between two sections", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{15: "changed 15", 60: "changed 60"}, nil))

		lines := e.lines("f.txt", 19, 56, chOpts{})

		assert.Equal(t, chCtx(19, 56, 0), chShape(lines))
	})

	t.Run("Unchanged lines below an insertion carry both numbers", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{60: "changed 60"}, map[int][]string{5: {"inserted A", "inserted B"}}))

		lines := e.lines("f.txt", 20, 22, chOpts{})

		assert.Equal(t, []string{"  18 20 line 18", "  19 21 line 19", "  20 22 line 20"}, chShape(lines))
	})

	t.Run("A range beyond the end of the file stops at the last line", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(100, nil, nil)})
		e.write("f.txt", chBuild(100, map[int]string{60: "changed 60"}, nil))

		lines := e.lines("f.txt", 95, 120, chOpts{})

		assert.Equal(t, chCtx(95, 100, 0), chShape(lines))
	})

	t.Run("An unusable range is refused", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(20, nil, nil)})
		e.write("f.txt", chBuild(20, map[int]string{10: "changed 10"}, nil))

		for _, r := range [][2]int32{{10, 5}, {0, 5}, {-3, 5}} {
			_, err := e.tryLines("f.txt", r[0], r[1], chOpts{})
			wtRequireRefusal(t, err, connect.CodeInvalidArgument, "line range is not valid")
		}
	})
}

// ---- US-04 ----

func TestChanges_US04_KindsOfChange(t *testing.T) {
	t.Run("A renamed file with unchanged content", func(t *testing.T) {
		e := chStart(t, map[string]string{"old.css": "a {\n  color: red;\n}\nb {\n  color: blue;\n}\n"})
		e.git("mv", "old.css", "card.css")
		e.commitAll("rename")

		res := e.list(chOpts{})

		require.Equal(t, []string{"card.css"}, chPaths(res))
		entry := chEntry(t, res, "card.css")
		assert.Equal(t, chRenamed, entry.Kind)
		assert.Equal(t, "old.css", entry.OldPath)
		assert.EqualValues(t, 0, entry.AddedLines)
		assert.EqualValues(t, 0, entry.RemovedLines)
	})

	t.Run("A renamed file whose content also changed is one entry", func(t *testing.T) {
		e := chStart(t, map[string]string{"util.go": chBuild(20, nil, nil)})
		e.git("mv", "util.go", "helpers.go")
		e.write("helpers.go", chBuild(20, map[int]string{3: "changed 3"}, nil))
		e.commitAll("rename and edit")

		res := e.list(chOpts{})
		file := e.file("helpers.go", chOpts{})

		require.Equal(t, []string{"helpers.go"}, chPaths(res))
		entry := chEntry(t, res, "helpers.go")
		assert.Equal(t, chRenamed, entry.Kind)
		assert.Equal(t, "util.go", entry.OldPath)
		assert.EqualValues(t, 1, entry.AddedLines)
		assert.EqualValues(t, 1, entry.RemovedLines)
		require.Len(t, file.Sections, 1)
		assert.Equal(t, chJoin(chCtx(1, 2, 0), []string{chRem(3, "line 3"), chAdd(3, "changed 3")}, chCtx(4, 6, 0)),
			chSectionShape(file.Sections[0]))
	})

	t.Run("A renamed file still in the folder only", func(t *testing.T) {
		e := chStart(t, map[string]string{"old.css": "a {\n  color: red;\n}\nb {\n  color: blue;\n}\n"})
		require.NoError(t, os.Rename(filepath.Join(e.dir, "old.css"), filepath.Join(e.dir, "card.css")))

		res := e.list(chOpts{rng: chUncommitted})

		require.Equal(t, []string{"card.css"}, chPaths(res))
		entry := chEntry(t, res, "card.css")
		assert.Equal(t, chRenamed, entry.Kind)
		assert.Equal(t, "old.css", entry.OldPath)
	})

	t.Run("A deleted file", func(t *testing.T) {
		e := chStart(t, map[string]string{"legacy.go": chBuild(88, nil, nil)})
		require.NoError(t, os.Remove(filepath.Join(e.dir, "legacy.go")))

		res := e.list(chOpts{})
		file := e.file("legacy.go", chOpts{})

		require.Equal(t, []string{"legacy.go"}, chPaths(res))
		entry := chEntry(t, res, "legacy.go")
		assert.Equal(t, chDeleted, entry.Kind)
		assert.EqualValues(t, 0, entry.AddedLines)
		assert.EqualValues(t, 88, entry.RemovedLines)
		require.Len(t, file.Sections, 1)
		expected := []string{}
		for n := 1; n <= 88; n++ {
			expected = append(expected, chRem(n, fmt.Sprintf("line %d", n)))
		}
		assert.Equal(t, expected, chSectionShape(file.Sections[0]))
		assert.EqualValues(t, []int32{1, 88, 0, 0},
			[]int32{file.Sections[0].OldStart, file.Sections[0].OldCount, file.Sections[0].NewStart, file.Sections[0].NewCount})
	})

	t.Run("An added file", func(t *testing.T) {
		e := chStart(t, nil)
		e.write("attempts.go", chBuild(31, nil, nil))

		res := e.list(chOpts{})
		file := e.file("attempts.go", chOpts{})

		require.Equal(t, []string{"attempts.go"}, chPaths(res))
		entry := chEntry(t, res, "attempts.go")
		assert.Equal(t, chAdded, entry.Kind)
		assert.EqualValues(t, 31, entry.AddedLines)
		assert.EqualValues(t, 0, entry.RemovedLines)
		require.Len(t, file.Sections, 1)
		expected := []string{}
		for n := 1; n <= 31; n++ {
			expected = append(expected, chAdd(n, fmt.Sprintf("line %d", n)))
		}
		assert.Equal(t, expected, chSectionShape(file.Sections[0]))
		assert.EqualValues(t, []int32{0, 0, 1, 31},
			[]int32{file.Sections[0].OldStart, file.Sections[0].OldCount, file.Sections[0].NewStart, file.Sections[0].NewCount})
	})

	t.Run("A changed binary file shows its sizes and no lines", func(t *testing.T) {
		e := chStart(t, map[string]string{"logo.png": chBinary(12400, 1)})
		e.write("logo.png", chBinary(13100, 2))

		res := e.list(chOpts{})
		file := e.file("logo.png", chOpts{})

		entry := chEntry(t, res, "logo.png")
		assert.True(t, entry.Binary)
		assert.Equal(t, chModified, entry.Kind)
		require.NotNil(t, entry.OldSize)
		require.NotNil(t, entry.NewSize)
		assert.EqualValues(t, 12400, *entry.OldSize)
		assert.EqualValues(t, 13100, *entry.NewSize)
		assert.EqualValues(t, 0, entry.AddedLines)
		assert.EqualValues(t, 0, entry.RemovedLines)
		assert.True(t, file.File.Binary)
		assert.Empty(t, file.Sections)
	})

	t.Run("An added binary file has only a new size", func(t *testing.T) {
		e := chStart(t, nil)
		e.write("icon.png", chBinary(512, 3))

		res := e.list(chOpts{})

		entry := chEntry(t, res, "icon.png")
		assert.True(t, entry.Binary)
		assert.Equal(t, chAdded, entry.Kind)
		require.NotNil(t, entry.NewSize)
		assert.EqualValues(t, 512, *entry.NewSize)
		assert.Nil(t, entry.OldSize)
	})
}

// ---- US-05 ----

// chReindentSeed: card.tsx has lines 3 to 6 indented by 2 spaces.
func chReindentSeed() (before, after string) {
	before = chBuild(10, map[int]string{3: "  l3", 4: "  l4", 5: "  l5", 6: "  l6"}, nil)
	after = chBuild(10, map[int]string{3: "    l3", 4: "    l4", 5: "    l5", 6: "    l6"}, nil)
	return before, after
}

func TestChanges_US05_Whitespace(t *testing.T) {
	t.Run("A re-indented file is flagged whitespace only", func(t *testing.T) {
		before, after := chReindentSeed()
		e := chStart(t, map[string]string{"card.tsx": before})
		e.write("card.tsx", after)

		res := e.list(chOpts{})

		entry := chEntry(t, res, "card.tsx")
		assert.Equal(t, chModified, entry.Kind)
		assert.EqualValues(t, 4, entry.AddedLines)
		assert.EqualValues(t, 4, entry.RemovedLines)
		assert.True(t, entry.WhitespaceOnly)
	})

	t.Run("With whitespace ignored a re-indented file shows no line changes", func(t *testing.T) {
		before, after := chReindentSeed()
		e := chStart(t, map[string]string{"card.tsx": before})
		e.write("card.tsx", after)

		res := e.list(chOpts{ignoreWS: true})
		file := e.file("card.tsx", chOpts{ignoreWS: true})

		entry := chEntry(t, res, "card.tsx")
		assert.True(t, entry.WhitespaceOnly)
		assert.EqualValues(t, 0, entry.AddedLines)
		assert.EqualValues(t, 0, entry.RemovedLines)
		assert.Empty(t, file.Sections)
	})

	t.Run("Ignoring whitespace keeps the real changes of a mixed file", func(t *testing.T) {
		e := chStart(t, map[string]string{"main.go": chBuild(20, map[int]string{3: "  indented", 10: "return alpha"}, nil)})
		e.write("main.go", chBuild(20, map[int]string{3: "      indented", 10: "return beta"}, nil))

		file := e.file("main.go", chOpts{ignoreWS: true})
		res := e.list(chOpts{ignoreWS: true})

		assert.Equal(t, []string{"return alpha"}, linesText(chRemoved(file.Sections)))
		assert.Equal(t, []string{"return beta"}, linesText(chAddedLines(file.Sections)))
		assert.Equal(t, []int32{10}, chOldNumbers(chRemoved(file.Sections)))
		assert.Equal(t, []int32{10}, chNewNumbers(chAddedLines(file.Sections)))
		assert.False(t, chEntry(t, res, "main.go").WhitespaceOnly)
		assert.False(t, file.File.WhitespaceOnly)
	})

	t.Run("A file that only lost its final line break is whitespace only", func(t *testing.T) {
		e := chStart(t, map[string]string{"notes.txt": "start\nend\n"})
		e.write("notes.txt", "start\nend")

		shown := chEntry(t, e.list(chOpts{}), "notes.txt")
		ignored := chEntry(t, e.list(chOpts{ignoreWS: true}), "notes.txt")

		assert.EqualValues(t, 1, shown.AddedLines)
		assert.EqualValues(t, 1, shown.RemovedLines)
		assert.True(t, shown.WhitespaceOnly)
		assert.EqualValues(t, 0, ignored.AddedLines)
		assert.EqualValues(t, 0, ignored.RemovedLines)
		assert.True(t, ignored.WhitespaceOnly)
	})

	t.Run("With whitespace shown a changed indentation is marked", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": "first\n\tx = 1\nlast\n"})
		e.write("f.txt", "first\n\t\tx = 1\nlast\n")

		file := e.file("f.txt", chOpts{})

		removed, added := chRemoved(file.Sections), chAddedLines(file.Sections)
		require.Len(t, removed, 1)
		require.Len(t, added, 1)
		assert.Equal(t, "\tx = 1", removed[0].Text)
		assert.Equal(t, "\t\tx = 1", added[0].Text)
		assert.Equal(t, [][2]int32{{0, 1}}, chWords(removed[0]))
		assert.Equal(t, [][2]int32{{0, 2}}, chWords(added[0]))
	})
}

func chOldNumbers(lines []*changev1.DiffLine) []int32 {
	numbers := []int32{}
	for _, l := range lines {
		numbers = append(numbers, l.OldNumber)
	}
	return numbers
}

func chNewNumbers(lines []*changev1.DiffLine) []int32 {
	numbers := []int32{}
	for _, l := range lines {
		numbers = append(numbers, l.NewNumber)
	}
	return numbers
}

// ---- US-06 ----

// chLargeFiles makes a 2500-line file whose every line differs between the two versions.
func chLargeFiles(extra bool) (before, after string) {
	var b, a strings.Builder
	for i := 1; i <= 2500; i++ {
		b.WriteString(fmt.Sprintf("h%04d old\n", i))
		a.WriteString(fmt.Sprintf("h%04d new\n", i))
	}
	if extra {
		a.WriteString("one more\n")
	}
	return b.String(), a.String()
}

func TestChanges_US06_Large(t *testing.T) {
	t.Run("Exactly 5000 changed lines is not large", func(t *testing.T) {
		before, after := chLargeFiles(false)
		e := chStart(t, map[string]string{"go.sum": before})
		e.write("go.sum", after)

		file := e.file("go.sum", chOpts{})

		assert.False(t, file.File.Large)
		assert.False(t, file.LinesWithheld)
		assert.EqualValues(t, 2500, file.File.AddedLines)
		assert.EqualValues(t, 2500, file.File.RemovedLines)
		assert.Len(t, chRemoved(file.Sections), 2500)
		assert.Len(t, chAddedLines(file.Sections), 2500)
		assert.False(t, chEntry(t, e.list(chOpts{}), "go.sum").Large)
	})

	t.Run("5001 changed lines is large and held back", func(t *testing.T) {
		before, after := chLargeFiles(true)
		e := chStart(t, map[string]string{"go.sum": before})
		e.write("go.sum", after)

		res := e.list(chOpts{})
		file := e.file("go.sum", chOpts{})

		assert.True(t, chEntry(t, res, "go.sum").Large)
		assert.True(t, file.File.Large)
		assert.True(t, file.LinesWithheld)
		assert.EqualValues(t, 2501, file.File.AddedLines)
		assert.EqualValues(t, 2500, file.File.RemovedLines)
		assert.Empty(t, file.Sections)
	})

	t.Run("Asking explicitly returns a large file's lines", func(t *testing.T) {
		before, after := chLargeFiles(true)
		e := chStart(t, map[string]string{"go.sum": before})
		e.write("go.sum", after)

		file := e.file("go.sum", chOpts{includeLarge: true})

		assert.True(t, file.File.Large)
		assert.False(t, file.LinesWithheld)
		assert.Len(t, chRemoved(file.Sections), 2500)
		assert.Len(t, chAddedLines(file.Sections), 2501)
	})
}

// ---- US-07 ----

// chViewedSetup: 4 changed files, none viewed, 20 changed lines: login.go (+3 -1), util.go (+2 -2), api.go (+7),
// docs.md (+5).
func chViewedSetup(t *testing.T, opts ...DaemonOption) *chEnv {
	t.Helper()
	e := chStart(t, map[string]string{
		"login.go": "l1\nl2\nl3\nl4\nl5\n",
		"util.go":  "u1\nu2\nu3\nu4\nu5\n",
	}, opts...)
	e.write("login.go", "l1\nn2a\nn2b\nn2c\nl3\nl4\nl5\n")
	e.write("util.go", "u1\nx2\nx3\nu4\nu5\n")
	e.commitAll("edit login and util")
	e.write("api.go", "a1\na2\na3\na4\na5\na6\na7\n")
	e.write("docs.md", "d1\nd2\nd3\nd4\nd5\n")
	return e
}

func TestChanges_US07_ViewedMarks(t *testing.T) {
	t.Run("Marking a file viewed updates the counts", func(t *testing.T) {
		e := chViewedSetup(t)
		before := e.list(chOpts{})
		require.EqualValues(t, 4, before.FileCount)
		require.EqualValues(t, 20, before.AddedLines+before.RemovedLines)
		require.EqualValues(t, 0, before.ViewedCount)
		require.EqualValues(t, 20, before.LinesLeft)
		login := chEntry(t, before, "login.go")
		require.EqualValues(t, 3, login.AddedLines)
		require.EqualValues(t, 1, login.RemovedLines)

		e.mark("login.go")
		res := e.list(chOpts{})

		assert.True(t, chEntry(t, res, "login.go").Viewed)
		assert.EqualValues(t, 4, res.FileCount)
		assert.EqualValues(t, 1, res.ViewedCount)
		assert.EqualValues(t, 16, res.LinesLeft)
	})

	t.Run("A Viewed Mark survives a Daemon restart", func(t *testing.T) {
		home := NewTempHome(t)
		e := chViewedSetup(t, WithHome(home), WithFileDatabase())
		e.mark("login.go")
		require.Equal(t, 0, e.d.Stop(t))

		second := StartDaemon(t, WithHome(home), WithFileDatabase())
		restarted := *e
		restarted.d = second
		restarted.c = NewClient(second, changev1connect.NewChangeServiceClient)

		res := restarted.list(chOpts{})

		assert.True(t, chEntry(t, res, "login.go").Viewed)
		assert.False(t, chEntry(t, res, "login.go").ChangedSinceViewed)
		assert.EqualValues(t, 1, res.ViewedCount)
	})

	t.Run("An edit by the agent withdraws the mark", func(t *testing.T) {
		e := chViewedSetup(t)
		e.mark("login.go")

		e.write("login.go", "l1\nn2a\nn2b\nn2c\nl3\nl4\nl5\nagain\n")
		res := e.list(chOpts{})

		entry := chEntry(t, res, "login.go")
		assert.False(t, entry.Viewed)
		assert.True(t, entry.ChangedSinceViewed)
		assert.EqualValues(t, 0, res.ViewedCount)
	})

	t.Run("Deleting a viewed file withdraws the mark", func(t *testing.T) {
		e := chStart(t, map[string]string{"legacy.go": "g1\ng2\ng3\n"})
		e.write("legacy.go", "g1\nchanged\ng3\n")
		e.commitAll("edit legacy")
		e.mark("legacy.go")

		require.NoError(t, os.Remove(filepath.Join(e.dir, "legacy.go")))
		res := e.list(chOpts{})

		entry := chEntry(t, res, "legacy.go")
		assert.Equal(t, chDeleted, entry.Kind)
		assert.False(t, entry.Viewed)
		assert.True(t, entry.ChangedSinceViewed)
	})

	t.Run("Marking again clears the flag", func(t *testing.T) {
		e := chViewedSetup(t)
		e.mark("login.go")
		e.write("login.go", "l1\nn2a\nn2b\nn2c\nl3\nl4\nl5\nagain\n")
		require.True(t, chEntry(t, e.list(chOpts{}), "login.go").ChangedSinceViewed)

		e.mark("login.go")
		entry := chEntry(t, e.list(chOpts{}), "login.go")

		assert.True(t, entry.Viewed)
		assert.False(t, entry.ChangedSinceViewed)
	})

	t.Run("Unmarking", func(t *testing.T) {
		e := chViewedSetup(t)
		e.mark("login.go")

		e.unmark("login.go")
		entry := chEntry(t, e.list(chOpts{}), "login.go")

		assert.False(t, entry.Viewed)
		assert.False(t, entry.ChangedSinceViewed)
	})

	t.Run("The mark belongs to the file, not to the Range", func(t *testing.T) {
		e := chStart(t, map[string]string{"login.go": chBuild(20, nil, nil)})
		e.write("login.go", chBuild(20, map[int]string{2: "committed edit"}, nil))
		e.commitAll("committed edit")
		e.write("login.go", chBuild(20, map[int]string{2: "committed edit", 18: "folder edit"}, nil))
		e.mark("login.go")

		committed := e.list(chOpts{rng: chCommitted})
		uncommitted := e.list(chOpts{rng: chUncommitted})

		assert.True(t, chEntry(t, committed, "login.go").Viewed)
		assert.True(t, chEntry(t, uncommitted, "login.go").Viewed)
	})

	t.Run("Marks are kept per Worktree", func(t *testing.T) {
		first := chStart(t, map[string]string{"login.go": "l1\nl2\nl3\n"})
		second := first.another("agent two")
		first.write("login.go", "l1\nfirst\nl3\n")
		second.write("login.go", "l1\nsecond\nl3\n")

		first.mark("login.go")

		assert.True(t, chEntry(t, first.list(chOpts{}), "login.go").Viewed)
		other := chEntry(t, second.list(chOpts{}), "login.go")
		assert.False(t, other.Viewed)
		assert.False(t, other.ChangedSinceViewed)
	})

	t.Run("A path outside the Worktree cannot be marked", func(t *testing.T) {
		e := chViewedSetup(t)

		for _, path := range []string{"../secret.txt", "/etc/hosts"} {
			err := e.tryMark(path)
			wtRequireRefusal(t, err, connect.CodeInvalidArgument, "path is not inside the worktree")
		}
	})
}

// ---- US-08 ----

func TestChanges_US08_ScopeAndSafety(t *testing.T) {
	t.Run("A Worktree of another Project is refused as unknown", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
		betaRepo := NewGitRepo(t)
		mustRegister(t, NewClient(e.d, projectv1connect.NewProjectServiceClient), betaRepo, strPtr("beta"))
		wtCommitFile(t, betaRepo, "a.txt", "one\ntwo\nthree\n")
		w := wtCreate(t, wtClient(e.d), betaRepo, "agent", "main")
		require.NoError(t, os.WriteFile(filepath.Join(w.CheckoutPath, "a.txt"), []byte("one\nTWO\nthree\n"), 0o644))
		foreign := *e
		foreign.wt = w
		foreign.dir = w.CheckoutPath

		_, listErr := foreign.tryList(chOpts{})
		_, fileErr := foreign.tryFile("a.txt", chOpts{})
		_, linesErr := foreign.tryLines("a.txt", 1, 3, chOpts{})
		markErr := foreign.tryMark("a.txt")
		unmarkErr := foreign.tryUnmark("a.txt")

		for _, err := range []error{listErr, fileErr, linesErr, markErr, unmarkErr} {
			wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
		}
	})

	t.Run("A removed Worktree is refused", func(t *testing.T) {
		e := chStart(t, nil)
		require.NoError(t, wtRemove(wtClient(e.d), e.wt.WorktreeId, true))

		_, err := e.tryList(chOpts{})

		wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
	})

	t.Run("A Worktree whose folder was deleted by hand is refused", func(t *testing.T) {
		e := chStart(t, nil)
		require.NoError(t, os.RemoveAll(e.dir))

		_, err := e.tryList(chOpts{})

		wtRequireRefusal(t, err, connect.CodeNotFound, "worktree not found")
	})

	t.Run("An unknown Project is refused", func(t *testing.T) {
		e := chStart(t, nil)
		e.project = "nobody"

		_, err := e.tryList(chOpts{})

		wtRequireRefusal(t, err, connect.CodeNotFound, "project not found")
	})

	t.Run("Reading changes leaves the Worktree untouched", func(t *testing.T) {
		e := chStart(t, map[string]string{"committed.txt": "a\nb\nc\n", "edit.txt": "x\ny\nz\n"})
		e.write("committed.txt", "a\nB\nc\n")
		e.commitAll("saved work")
		e.write("staged.txt", "staged\n")
		e.git("add", "staged.txt")
		e.write("edit.txt", "x\nY\nz\n")
		e.write("fresh.txt", "never added\n")
		before := chSnapshot(t, e.dir)

		for _, rng := range []changev1.ChangeRange{chAll, chCommitted, chUncommitted} {
			for _, ignore := range []bool{false, true} {
				o := chOpts{rng: rng, ignoreWS: ignore}
				res := e.list(o)
				for _, path := range chPaths(res) {
					e.file(path, o)
				}
				_, _ = e.tryLines("edit.txt", 1, 3, o)
				_, _ = e.tryLines("committed.txt", 1, 3, o)
			}
		}

		assert.Equal(t, before, chSnapshot(t, e.dir))
	})
}

// ---- Command line ----

func TestChanges_CommandLine(t *testing.T) {
	t.Run("The list prints one record per file and a totals line", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\ntimeout = 30\nthree\n"})
		e.write("a.txt", "one\ntimeout = 60\nthree\n")
		e.commitAll("edit a")
		e.write("b.txt", "x\ny\n")

		res := e.cli("changes", e.project, e.wt.WorktreeId)

		assert.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Equal(t, "modified\t1\t1\ta.txt\nadded\t2\t0\tb.txt\n2 files, +3 -1, 0/2 viewed, 4 lines left\n", res.Stdout)
	})

	t.Run("The scope option narrows the list", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
		e.write("a.txt", "one\nTWO\nthree\n")
		e.commitAll("edit a")
		e.write("b.txt", "x\ny\n")

		committed := e.cli("changes", e.project, e.wt.WorktreeId, "--scope", "committed")
		uncommitted := e.cli("changes", e.project, e.wt.WorktreeId, "--scope", "uncommitted")

		assert.Equal(t, "modified\t1\t1\ta.txt\n1 files, +1 -1, 0/1 viewed, 2 lines left\n", committed.Stdout)
		assert.Equal(t, "added\t2\t0\tb.txt\n1 files, +2 -0, 0/1 viewed, 2 lines left\n", uncommitted.Stdout)
	})

	t.Run("Marking and unmarking a file shows in the list", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\ntwo\nthree\n"})
		e.write("a.txt", "one\nTWO\nthree\n")
		e.commitAll("edit a")
		e.write("b.txt", "x\ny\n")

		marked := e.cli("viewed", e.project, e.wt.WorktreeId, "a.txt")
		afterMark := e.cli("changes", e.project, e.wt.WorktreeId)
		unmarked := e.cli("viewed", e.project, e.wt.WorktreeId, "a.txt", "--unmark")
		afterUnmark := e.cli("changes", e.project, e.wt.WorktreeId)

		assert.Equal(t, 0, marked.ExitCode, marked.Stderr)
		assert.Equal(t, "viewed a.txt\n", marked.Stdout)
		assert.Equal(t, "modified\t1\t1\ta.txt\tviewed\nadded\t2\t0\tb.txt\n2 files, +3 -1, 1/2 viewed, 2 lines left\n", afterMark.Stdout)
		assert.Equal(t, 0, unmarked.ExitCode, unmarked.Stderr)
		assert.Equal(t, "unmarked a.txt\n", unmarked.Stdout)
		assert.Equal(t, "modified\t1\t1\ta.txt\nadded\t2\t0\tb.txt\n2 files, +3 -1, 0/2 viewed, 4 lines left\n", afterUnmark.Stdout)
	})

	t.Run("Opening a file prints its sections with changed words", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\ntimeout = 30\nthree\n"})
		e.write("a.txt", "one\ntimeout = 60\nthree\n")

		res := e.cli("changes", e.project, e.wt.WorktreeId, "--file", "a.txt")

		assert.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Equal(t, "modified\t1\t1\ta.txt\n"+
			"@@ -1,3 +1,3 @@\n"+
			"1\t1\t one\n"+
			"2\t\t-timeout = [-30-]\n"+
			"\t2\t+timeout = {+60+}\n"+
			"3\t3\t three\n", res.Stdout)
	})

	t.Run("A line without a final line break is noted", func(t *testing.T) {
		e := chStart(t, map[string]string{"notes.txt": "start\nend\n"})
		e.write("notes.txt", "start\nend")

		res := e.cli("changes", e.project, e.wt.WorktreeId, "--file", "notes.txt")

		assert.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Contains(t, res.Stdout, "\\ No newline at end of file")
	})

	t.Run("Unchanged lines can be fetched by number", func(t *testing.T) {
		e := chStart(t, map[string]string{"f.txt": chBuild(10, nil, nil)})
		e.write("f.txt", chBuild(10, map[int]string{8: "changed 8"}, nil))

		res := e.cli("changes", e.project, e.wt.WorktreeId, "--file", "f.txt", "--lines", "1-3")

		assert.Equal(t, 0, res.ExitCode, res.Stderr)
		assert.Equal(t, "1\t1\t line 1\n2\t2\t line 2\n3\t3\t line 3\n", res.Stdout)
	})

	t.Run("A file the Range did not change is refused with exit 1", func(t *testing.T) {
		e := chStart(t, map[string]string{"other.txt": "same\n", "a.txt": "one\n"})
		e.write("a.txt", "two\n")

		res := e.cli("changes", e.project, e.wt.WorktreeId, "--file", "other.txt")

		assert.Equal(t, 1, res.ExitCode)
		assert.Contains(t, res.Stderr, "cajex worktree: file not changed")
	})

	t.Run("Missing arguments print usage with exit 2", func(t *testing.T) {
		e := chStart(t, nil)

		res := e.cli("changes")

		assert.Equal(t, 2, res.ExitCode)
		assert.NotEmpty(t, res.Stderr)
	})
}
