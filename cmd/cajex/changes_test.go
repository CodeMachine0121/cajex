package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
)

func ptr[T any](value T) *T { return &value }

func TestChangedFileRecord(t *testing.T) {
	tests := []struct {
		name     string
		file     *changev1.ChangedFile
		expected string
	}{
		{
			name:     "a plain text file",
			file:     &changev1.ChangedFile{Path: "a.txt", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, AddedLines: 3, RemovedLines: 1},
			expected: "modified\t3\t1\ta.txt",
		},
		{
			name:     "a rename shows old -> new",
			file:     &changev1.ChangedFile{Path: "card.css", OldPath: "old.css", Kind: changev1.ChangeKind_CHANGE_KIND_RENAMED},
			expected: "renamed\t0\t0\told.css -> card.css",
		},
		{
			name:     "a changed binary file has dashes and both sizes",
			file:     &changev1.ChangedFile{Path: "logo.png", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, Binary: true, OldSize: ptr(int64(12400)), NewSize: ptr(int64(13100))},
			expected: "modified\t-\t-\tlogo.png\tbinary\told-size=12400\tnew-size=13100",
		},
		{
			name:     "an added binary file has only a new size",
			file:     &changev1.ChangedFile{Path: "icon.png", Kind: changev1.ChangeKind_CHANGE_KIND_ADDED, Binary: true, NewSize: ptr(int64(512))},
			expected: "added\t-\t-\ticon.png\tbinary\tnew-size=512",
		},
		{
			name: "every flag in its order",
			file: &changev1.ChangedFile{
				Path: "go.sum", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, AddedLines: 5001, WhitespaceOnly: true, Large: true, Viewed: true, ChangedSinceViewed: true,
			},
			expected: "modified\t5001\t0\tgo.sum\twhitespace-only\tlarge\tviewed\tchanged-since-viewed",
		},
		{
			name:     "a file an agent viewed",
			file:     &changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, AddedLines: 1, ViewedByAgent: "le\x1b[2Jad"},
			expected: "modified\t1\t0\ta.go\tviewed by lead",
		},
		{
			name:     "a deleted file",
			file:     &changev1.ChangedFile{Path: "legacy.go", Kind: changev1.ChangeKind_CHANGE_KIND_DELETED, RemovedLines: 88},
			expected: "deleted\t0\t88\tlegacy.go",
		},
		{
			name:     "names with terminal sequences",
			file:     &changev1.ChangedFile{Path: "new\x1b[2K\nname", OldPath: "old\tna\x1b[1Ame", Kind: changev1.ChangeKind_CHANGE_KIND_RENAMED},
			expected: "renamed\t0\t0\told name -> new name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, changedFileRecord(tt.file))
		})
	}
}

func TestMarkedText(t *testing.T) {
	tests := []struct {
		name     string
		line     *changev1.DiffLine
		expected string
	}{
		{
			name:     "removed words use [- -]",
			line:     &changev1.DiffLine{Kind: changev1.LineKind_LINE_KIND_REMOVED, Text: "timeout = 30", ChangedWords: []*changev1.WordRange{{Start: 10, End: 12}}},
			expected: "timeout = [-30-]",
		},
		{
			name:     "added words use {+ +}",
			line:     &changev1.DiffLine{Kind: changev1.LineKind_LINE_KIND_ADDED, Text: "b := compute(x, z)", ChangedWords: []*changev1.WordRange{{Start: 0, End: 1}, {Start: 16, End: 17}}},
			expected: "{+b+} := compute(x, {+z+})",
		},
		{name: "no words leave the text alone", line: &changev1.DiffLine{Kind: changev1.LineKind_LINE_KIND_UNCHANGED, Text: "same"}, expected: "same"},
		{name: "a tab stays a tab", line: &changev1.DiffLine{Text: "\tif a {\t// why"}, expected: "\tif a {\t// why"},
		{name: "terminal sequences are not shown", line: &changev1.DiffLine{Text: "\tgo\x1b[2K\x1b]52;c;aGk=\aod\r"}, expected: "\tgood"},
		{
			name:     "a word inside a terminal sequence keeps its marks",
			line:     &changev1.DiffLine{Kind: changev1.LineKind_LINE_KIND_ADDED, Text: "a \x1b[31mb", ChangedWords: []*changev1.WordRange{{Start: 3, End: 6}}},
			expected: "a {+[31+}mb",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, markedText(tt.line))
		})
	}
}

func TestParseLineRange(t *testing.T) {
	tests := []struct {
		text     string
		from, to int32
		ok       bool
	}{
		{text: "19-56", from: 19, to: 56, ok: true},
		{text: "10-5", from: 10, to: 5, ok: true},
		{text: "0-5", from: 0, to: 5, ok: true},
		{text: "5", ok: false},
		{text: "a-b", ok: false},
		{text: "-5-3", ok: false},
		{text: "", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			from, to, ok := parseLineRange(tt.text)

			assert.Equal(t, tt.ok, ok)
			if tt.ok {
				assert.Equal(t, tt.from, from)
				assert.Equal(t, tt.to, to)
			}
		})
	}
}

func TestRunWorktree_ChangesUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "changes without arguments", args: []string{"changes"}},
		{name: "changes without a worktree", args: []string{"changes", "alpha"}},
		{name: "changes with an unknown range", args: []string{"changes", "alpha", "wt-1", "--range", "everything"}},
		{name: "changes with an unknown range by its old name", args: []string{"changes", "alpha", "wt-1", "--scope", "everything"}},
		{name: "--show-large without --file", args: []string{"changes", "alpha", "wt-1", "--show-large"}},
		{name: "--large, its old name, without --file", args: []string{"changes", "alpha", "wt-1", "--large"}},
		{name: "--lines without --file", args: []string{"changes", "alpha", "wt-1", "--lines", "1-3"}},
		{name: "--lines that is not a range", args: []string{"changes", "alpha", "wt-1", "--file", "a.txt", "--lines", "abc"}},
		{name: "changes with an unknown flag", args: []string{"changes", "alpha", "wt-1", "--nope"}},
		{name: "viewed without a path", args: []string{"viewed", "alpha", "wt-1"}},
		{name: "viewed with too many arguments", args: []string{"viewed", "alpha", "wt-1", "a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runWorktree(tt.args, &stdout, &stderr)

			assert.Equal(t, 2, code)
			assert.Empty(t, stdout.String())
			assert.True(t, strings.HasPrefix(stderr.String(), "usage: cajex worktree <create|list|remove|merge|diff>"))
			assert.Contains(t, stderr.String(), "changes <project> <worktree-id>")
			assert.Contains(t, stderr.String(), "viewed <project> <worktree-id> <path>")
		})
	}
}

func TestRunWorktree_ChangesNoDaemon(t *testing.T) {
	home := shortHome(t)
	for _, args := range [][]string{
		{"changes", "alpha", "wt-1", "--home", home},
		{"changes", "alpha", "wt-1", "--file", "a.txt", "--home", home},
		{"changes", "alpha", "wt-1", "--file", "a.txt", "--lines", "1-2", "--home", home},
		{"viewed", "alpha", "wt-1", "a.txt", "--home", home},
		{"viewed", "alpha", "wt-1", "a.txt", "--unmark", "--home", home},
	} {
		t.Run(strings.Join(args[:2], " ")+fmt.Sprint(len(args)), func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runWorktree(args, &stdout, &stderr)

			assert.Equal(t, 1, code)
			assert.Equal(t, "cajex worktree: cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock")+"\n", stderr.String())
		})
	}
}

func TestRunWorktree_ChangesAgainstDaemon(t *testing.T) {
	home := shortHome(t)
	var daemonStderr lockedBuffer
	exit := make(chan int, 1)
	go func() {
		exit <- serveDaemon([]string{"--home", home, "--database", "file::memory:", "--background-jobs", "off"}, &daemonStderr)
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(home, "cajex.sock")); return err == nil }, 5*time.Second, 10*time.Millisecond)
	t.Cleanup(func() {
		require.NoError(t, syscall.Kill(os.Getpid(), syscall.SIGTERM))
		assert.Equal(t, 0, <-exit)
	})

	repository, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	gitIn(t, repository, "init", "-b", "main")
	gitIn(t, repository, "config", "core.autocrlf", "false")
	for name, content := range map[string]string{"a.txt": "one\ntimeout = 30\nthree\n", "notes.txt": "start\nend\n", "big.txt": strings.Repeat("x\n", 3)} {
		require.NoError(t, os.WriteFile(filepath.Join(repository, name), []byte(content), 0o644))
	}
	gitIn(t, repository, "add", "-A")
	gitIn(t, repository, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "initial")

	run := func(command func([]string, *bytes.Buffer, *bytes.Buffer) int, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := command(append(args, "--home", home), &out, &errOut)
		return code, out.String(), errOut.String()
	}
	worktreeCommand := func(args []string, out, errOut *bytes.Buffer) int { return runWorktree(args, out, errOut) }
	projectCommand := func(args []string, out, errOut *bytes.Buffer) int { return runProject(args, out, errOut) }

	code, _, errOut := run(projectCommand, "add", repository, "--name", "alpha")
	require.Equal(t, 0, code, errOut)
	code, out, errOut := run(worktreeCommand, "create", repository, "Reader")
	require.Equal(t, 0, code, errOut)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	identifier, folder := strings.TrimPrefix(lines[0], "worktree "), strings.TrimPrefix(lines[1], "folder ")
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), []byte(content), 0o644))
	}

	t.Run("a worktree without changes prints no changes", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier)

		assert.Equal(t, 0, code, errOut)
		assert.Equal(t, "no changes\n", out)
	})

	write("single.txt", "x\n")
	t.Run("one file and one line are counted in the singular", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier)

		assert.Equal(t, 0, code, errOut)
		assert.Equal(t, "added\t1\t0\tsingle.txt\n1 file, +1 -0, 0/1 viewed, 1 line left\n", out)
	})
	require.NoError(t, os.Remove(filepath.Join(folder, "single.txt")))

	write("a.txt", "one\ntimeout = 60\nthree\n")
	write("notes.txt", "start\nend")
	write("new.txt", "n1\nn2\n")

	t.Run("the list has a record per file and the totals", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier)

		assert.Equal(t, 0, code, errOut)
		assert.Equal(t, "modified\t1\t1\ta.txt\nadded\t2\t0\tnew.txt\nmodified\t1\t1\tnotes.txt\twhitespace-only\n3 files, +4 -2, 0/3 viewed, 6 lines left\n", out)
	})
	t.Run("whitespace ignored keeps the whitespace-only file listed with no lines", func(t *testing.T) {
		code, out, _ := run(worktreeCommand, "changes", "alpha", identifier, "--ignore-whitespace")

		assert.Equal(t, 0, code)
		assert.Equal(t, "modified\t1\t1\ta.txt\nadded\t2\t0\tnew.txt\nmodified\t0\t0\tnotes.txt\twhitespace-only\n3 files, +3 -1, 0/3 viewed, 4 lines left\n", out)
	})
	t.Run("a file prints its sections with the changed words", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier, "--file", "a.txt")

		assert.Equal(t, 0, code, errOut)
		assert.Equal(t, "modified\t1\t1\ta.txt\n@@ -1,3 +1,3 @@\n1\t1\t one\n2\t\t-timeout = [-30-]\n\t2\t+timeout = {+60+}\n3\t3\t three\n", out)
	})
	t.Run("a line without a final line break is followed by the note", func(t *testing.T) {
		code, out, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "notes.txt")

		assert.Equal(t, 0, code)
		assert.Equal(t, "modified\t1\t1\tnotes.txt\twhitespace-only\n@@ -1,2 +1,2 @@\n1\t1\t start\n2\t\t-end\n\t2\t+end\n\\ No newline at end of file\n", out)
	})
	t.Run("a whitespace-only file opened with whitespace ignored has no sections", func(t *testing.T) {
		code, out, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "notes.txt", "--ignore-whitespace")

		assert.Equal(t, 0, code)
		assert.Equal(t, "modified\t0\t0\tnotes.txt\twhitespace-only\n", out)
	})
	t.Run("lines of the new version print both numbers; an added line has no old number", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier, "--file", "a.txt", "--lines", "1-9")

		assert.Equal(t, 0, code, errOut)
		assert.Equal(t, "1\t1\t one\n\t2\t+timeout = 60\n3\t3\t three\n", out)
	})
	t.Run("an unusable line range is refused with exit 1", func(t *testing.T) {
		code, out, errOut := run(worktreeCommand, "changes", "alpha", identifier, "--file", "a.txt", "--lines", "10-5")

		assert.Equal(t, 1, code)
		assert.Empty(t, out)
		assert.Equal(t, "cajex worktree: line range is not valid\n", errOut)
	})
	t.Run("a file the range did not change is refused", func(t *testing.T) {
		code, _, errOut := run(worktreeCommand, "changes", "alpha", identifier, "--file", "big.txt")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: file not changed\n", errOut)
	})
	t.Run("the range is picked by the new and the old name, and the later one counts", func(t *testing.T) {
		for _, tt := range []struct {
			args     []string
			expected string
		}{
			{args: []string{"--range", "committed"}, expected: "no changes\n"},
			{args: []string{"--range", "uncommitted"}, expected: "3 files"},
			{args: []string{"--scope", "committed"}, expected: "no changes\n"},
			{args: []string{"--scope", "uncommitted"}, expected: "3 files"},
			{args: []string{"--scope", "uncommitted", "--range", "committed"}, expected: "no changes\n"},
			{args: []string{"--range", "committed", "--scope", "uncommitted"}, expected: "3 files"},
		} {
			code, out, errOut := run(worktreeCommand, append([]string{"changes", "alpha", identifier}, tt.args...)...)

			assert.Equal(t, 0, code, errOut)
			assert.Contains(t, out, tt.expected, tt.args)
		}
	})
	t.Run("marking a file viewed shows in the list and unmarking takes it away", func(t *testing.T) {
		_, marked, markErr := run(worktreeCommand, "viewed", "alpha", identifier, "a.txt")
		_, afterMark, _ := run(worktreeCommand, "changes", "alpha", identifier)
		_, unmarked, unmarkErr := run(worktreeCommand, "viewed", "alpha", identifier, "a.txt", "--unmark")
		_, afterUnmark, _ := run(worktreeCommand, "changes", "alpha", identifier)

		assert.Empty(t, markErr)
		assert.Empty(t, unmarkErr)
		assert.Equal(t, "viewed a.txt\n", marked)
		assert.Equal(t, "modified\t1\t1\ta.txt\tviewed\nadded\t2\t0\tnew.txt\nmodified\t1\t1\tnotes.txt\twhitespace-only\n3 files, +4 -2, 1/3 viewed, 4 lines left\n", afterMark)
		assert.Equal(t, "unmarked a.txt\n", unmarked)
		assert.Contains(t, afterUnmark, "0/3 viewed, 6 lines left")
	})
	t.Run("an edit after viewing flags the file", func(t *testing.T) {
		run(worktreeCommand, "viewed", "alpha", identifier, "a.txt")
		write("a.txt", "one\ntimeout = 90\nthree\n")

		_, out, _ := run(worktreeCommand, "changes", "alpha", identifier)

		assert.Contains(t, out, "modified\t1\t1\ta.txt\tchanged-since-viewed\n")
	})
	t.Run("a path outside the worktree is refused", func(t *testing.T) {
		code, _, errOut := run(worktreeCommand, "viewed", "alpha", identifier, "../secret.txt")

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: path is not inside the worktree\n", errOut)
	})
	t.Run("an unknown project is refused", func(t *testing.T) {
		code, _, errOut := run(worktreeCommand, "changes", "nobody", identifier)

		assert.Equal(t, 1, code)
		assert.Equal(t, "cajex worktree: project not found\n", errOut)
	})
	t.Run("a large file is withheld and given with --show-large, or --large as it was called", func(t *testing.T) {
		write("big.txt", strings.Repeat("y\n", 3000))
		gitIn(t, folder, "add", "big.txt")
		gitIn(t, folder, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "big")
		write("big.txt", strings.Repeat("z\n", 3000))

		_, withheld, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "big.txt", "--range", "uncommitted")
		_, given, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "big.txt", "--range", "uncommitted", "--show-large")
		_, givenByOldName, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "big.txt", "--range", "uncommitted", "--large")
		_, withheldAgain, _ := run(worktreeCommand, "changes", "alpha", identifier, "--file", "big.txt", "--range", "uncommitted", "--large", "--show-large=false")

		assert.Equal(t, "modified\t3000\t3000\tbig.txt\tlarge\nlarge: 6000 changed lines, pass --show-large to show them\n", withheld)
		assert.Equal(t, withheld, withheldAgain, "the later one counts")
		assert.Equal(t, given, givenByOldName)
		assert.True(t, strings.HasPrefix(given, "modified\t3000\t3000\tbig.txt\tlarge\n@@ -1,3000 +1,3000 @@\n"))
	})
}
