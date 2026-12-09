package change

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewFilePathVo(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		refused bool
	}{
		{name: "plain file", raw: "login.go"},
		{name: "nested file", raw: "internal/auth/login.go"},
		{name: "dotted name", raw: "a..b/c.txt"},
		{name: "empty", raw: "", refused: true},
		{name: "absolute", raw: "/etc/hosts", refused: true},
		{name: "parent", raw: "../secret.txt", refused: true},
		{name: "parent alone", raw: "..", refused: true},
		{name: "parent in the middle", raw: "a/../../b", refused: true},
		{name: "unclean double slash", raw: "a//b", refused: true},
		{name: "unclean dot segment", raw: "./a", refused: true},
		{name: "trailing slash", raw: "a/", refused: true},
		{name: "current folder", raw: ".", refused: true},
		{name: "NUL byte", raw: "a\x00b", refused: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, err := NewFilePathVo(tt.raw)

			if tt.refused {
				assert.ErrorIs(t, err, ErrPathOutsideWorktree)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.raw, path.String())
		})
	}
}

func TestViewedMarkDomain(t *testing.T) {
	path, err := NewFilePathVo("login.go")
	require.NoError(t, err)
	markedAt := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	mark := NewViewedMarkDomain("wt-1", path, "abc", markedAt)

	tests := []struct {
		name               string
		current            string
		viewed             bool
		changedSinceViewed bool
	}{
		{name: "same content is viewed", current: "abc", viewed: true},
		{name: "edited content is changed since viewed", current: "def", changedSinceViewed: true},
		{name: "deleted file is changed since viewed", current: "absent", changedSinceViewed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			viewed, changedSinceViewed := mark.State(tt.current)

			assert.Equal(t, tt.viewed, viewed)
			assert.Equal(t, tt.changedSinceViewed, changedSinceViewed)
		})
	}

	t.Run("round trips through its record", func(t *testing.T) {
		entity := mark.ToEntity()

		assert.Equal(t, ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc", MarkedAt: markedAt}, entity)
		assert.Equal(t, mark, entity.ToDomain())
	})
}

func fileWithCounts(path string, added, removed, addedIgnoring, removedIgnoring int) ChangedFileDto {
	return ChangedFileDto{
		Kind: ChangeKindModified, Path: path,
		AddedLines: added, RemovedLines: removed,
		AddedLinesIgnoringWhitespace: addedIgnoring, RemovedLinesIgnoringWhitespace: removedIgnoring,
	}
}

func TestChangedFileDomain(t *testing.T) {
	tests := []struct {
		name               string
		file               ChangedFileDto
		ignoreWhitespace   bool
		expectedAdded      int
		expectedRemoved    int
		expectedWhitespace bool
		expectedLarge      bool
	}{
		{name: "shown mode uses the shown counts", file: fileWithCounts("a", 4, 4, 0, 0), expectedAdded: 4, expectedRemoved: 4, expectedWhitespace: true},
		{name: "ignoring mode uses the ignoring counts", file: fileWithCounts("a", 4, 4, 0, 0), ignoreWhitespace: true, expectedWhitespace: true},
		{name: "a mixed file is not whitespace only", file: fileWithCounts("a", 5, 5, 1, 1), ignoreWhitespace: true, expectedAdded: 1, expectedRemoved: 1},
		{name: "a rename without content change is not whitespace only", file: fileWithCounts("a", 0, 0, 0, 0)},
		{name: "exactly 5000 changed lines is not large", file: fileWithCounts("a", 2500, 2500, 2500, 2500), expectedAdded: 2500, expectedRemoved: 2500},
		{name: "5001 changed lines is large", file: fileWithCounts("a", 2501, 2500, 2501, 2500), expectedAdded: 2501, expectedRemoved: 2500, expectedLarge: true},
		{
			name: "large is judged in the chosen mode", file: fileWithCounts("a", 3000, 3000, 10, 10), ignoreWhitespace: true,
			expectedAdded: 10, expectedRemoved: 10,
		},
		{
			name: "a binary file has no lines and is never large or whitespace only",
			file: ChangedFileDto{Kind: ChangeKindModified, Path: "logo.png", Binary: true, AddedLines: 9000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := NewChangedFileDomain(tt.file, tt.ignoreWhitespace, nil, "")

			dto := domain.ToDto()

			assert.Equal(t, tt.expectedAdded, dto.AddedLines)
			assert.Equal(t, tt.expectedRemoved, dto.RemovedLines)
			assert.Equal(t, tt.expectedAdded+tt.expectedRemoved, domain.ChangedLines())
			assert.Equal(t, tt.expectedWhitespace, dto.WhitespaceOnly)
			assert.Equal(t, tt.expectedLarge, dto.Large)
			assert.False(t, dto.Viewed)
			assert.False(t, dto.ChangedSinceViewed)
		})
	}

	t.Run("carries kind, paths and sizes", func(t *testing.T) {
		oldSize, newSize := int64(12400), int64(13100)
		file := ChangedFileDto{Kind: ChangeKindRenamed, Path: "new.png", OldPath: "old.png", Binary: true, OldSize: &oldSize, NewSize: &newSize}

		dto := NewChangedFileDomain(file, false, nil, "").ToDto()

		assert.Equal(t, ChangedFileViewDto{Kind: ChangeKindRenamed, Path: "new.png", OldPath: "old.png", Binary: true, OldSize: &oldSize, NewSize: &newSize}, dto)
	})

	t.Run("viewed state follows the mark and the current fingerprint", func(t *testing.T) {
		path, err := NewFilePathVo("a")
		require.NoError(t, err)
		mark := NewViewedMarkDomain("wt-1", path, "abc", time.Time{})

		viewed := NewChangedFileDomain(fileWithCounts("a", 1, 1, 1, 1), false, &mark, "abc").ToDto()
		edited := NewChangedFileDomain(fileWithCounts("a", 1, 1, 1, 1), false, &mark, "xyz").ToDto()

		assert.True(t, viewed.Viewed)
		assert.False(t, viewed.ChangedSinceViewed)
		assert.False(t, edited.Viewed)
		assert.True(t, edited.ChangedSinceViewed)
	})
}

func TestChangeListDomain(t *testing.T) {
	path, err := NewFilePathVo("login.go")
	require.NoError(t, err)
	mark := NewViewedMarkDomain("wt-1", path, "abc", time.Time{})

	t.Run("four files, one viewed: totals and lines left", func(t *testing.T) {
		list := NewChangeListDomain([]ChangedFileDomain{
			NewChangedFileDomain(fileWithCounts("z.go", 5, 5, 5, 5), false, nil, ""),
			NewChangedFileDomain(fileWithCounts("login.go", 3, 1, 3, 1), false, &mark, "abc"),
			NewChangedFileDomain(fileWithCounts("b.go", 2, 0, 2, 0), false, nil, ""),
			NewChangedFileDomain(fileWithCounts("B.go", 0, 4, 0, 4), false, nil, ""),
		})

		dto := list.ToDto()

		paths := []string{}
		for _, file := range dto.Files {
			paths = append(paths, file.Path)
		}
		assert.Equal(t, []string{"B.go", "b.go", "login.go", "z.go"}, paths, "byte order, capitals first")
		assert.Equal(t, 4, dto.FileCount)
		assert.Equal(t, 10, dto.AddedLines)
		assert.Equal(t, 10, dto.RemovedLines)
		assert.Equal(t, 1, dto.ViewedCount)
		assert.Equal(t, 16, dto.LinesLeft)
	})

	t.Run("a file edited since viewed still counts as left", func(t *testing.T) {
		dto := NewChangeListDomain([]ChangedFileDomain{
			NewChangedFileDomain(fileWithCounts("login.go", 3, 1, 3, 1), false, &mark, "other"),
		}).ToDto()

		assert.Equal(t, 0, dto.ViewedCount)
		assert.Equal(t, 4, dto.LinesLeft)
	})

	t.Run("no files give an empty list and zero totals", func(t *testing.T) {
		dto := NewChangeListDomain(nil).ToDto()

		assert.Equal(t, ChangeListDto{Files: []ChangedFileViewDto{}}, dto)
	})
}

func TestChangedWordsDomain_WorkedExamples(t *testing.T) {
	tests := []struct {
		name             string
		oldText          string
		newText          string
		ignoreWhitespace bool
		expectedOld      []WordRangeDto
		expectedNew      []WordRangeDto
	}{
		{
			name: "a number changes", oldText: "timeout = 30", newText: "timeout = 60",
			expectedOld: []WordRangeDto{{10, 12}}, expectedNew: []WordRangeDto{{10, 12}},
		},
		{
			name: "two words change far apart", oldText: "a := compute(x, y)", newText: "b := compute(x, z)",
			expectedOld: []WordRangeDto{{0, 1}, {16, 17}}, expectedNew: []WordRangeDto{{0, 1}, {16, 17}},
		},
		{
			name: "words inserted are marked only on the added side", oldText: "sessions.Clear(ctx)", newText: "sessions.Clear(ctx, sessions.All)",
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{{18, 32}},
		},
		{
			name: "an added tab is marked with whitespace shown", oldText: "\tx = 1", newText: "\t\tx = 1",
			expectedOld: []WordRangeDto{{0, 1}}, expectedNew: []WordRangeDto{{0, 2}},
		},
		{
			name: "an added tab is no change with whitespace ignored", oldText: "\tx = 1", newText: "\t\tx = 1", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "identical lines have no words", oldText: "end", newText: "end",
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "a space between two changed words is marked with them", oldText: "foo bar", newText: "baz qux",
			expectedOld: []WordRangeDto{{0, 7}}, expectedNew: []WordRangeDto{{0, 7}},
		},
		{
			name: "a space between two changed words is marked with them when whitespace is ignored too", oldText: "foo bar", newText: "baz qux", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{0, 7}}, expectedNew: []WordRangeDto{{0, 7}},
		},
		{
			name: "two changed words joined by a space, with whitespace shown", oldText: "result = foo bar + compute(value)", newText: "result = baz qux + compute(value)",
			expectedOld: []WordRangeDto{{9, 16}}, expectedNew: []WordRangeDto{{9, 16}},
		},
		{
			name: "two changed words joined by a space, with whitespace ignored", oldText: "result = foo bar + compute(value)", newText: "result = baz qux + compute(value)", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{9, 16}}, expectedNew: []WordRangeDto{{9, 16}},
		},
		{
			name: "whitespace at the edge of a changed stretch is not marked alone when whitespace is ignored", oldText: "x = foo  ", newText: "x = bar", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{{4, 7}}, expectedNew: []WordRangeDto{{4, 7}},
		},
		{
			name: "a word added in front and a word changed at the end", oldText: "a b c", newText: "x a b d",
			expectedOld: []WordRangeDto{{4, 5}}, expectedNew: []WordRangeDto{{0, 2}, {6, 7}},
		},
		{
			name: "a word removed in front and a word changed at the end", oldText: "x a b", newText: "a b d",
			expectedOld: []WordRangeDto{{0, 2}}, expectedNew: []WordRangeDto{{3, 5}},
		},
		{
			name: "moved words keep the long one aligned", oldText: "longidentifier x y z", newText: "x y z longidentifier",
			expectedOld: []WordRangeDto{{14, 20}}, expectedNew: []WordRangeDto{{0, 6}},
		},
		{
			name: "offsets are bytes of multi-byte text", oldText: "名字 = 1", newText: "名字 = 2",
			expectedOld: []WordRangeDto{{9, 10}}, expectedNew: []WordRangeDto{{9, 10}},
		},
		{
			name: "a trailing carriage return alone is no change when whitespace is ignored", oldText: "x = 1\r", newText: "x = 1", ignoreWhitespace: true,
			expectedOld: []WordRangeDto{}, expectedNew: []WordRangeDto{},
		},
		{
			name: "underscores belong to words", oldText: "max_value", newText: "max_values",
			expectedOld: []WordRangeDto{{0, 9}}, expectedNew: []WordRangeDto{{0, 10}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldRanges, newRanges := NewChangedWordsDomain(tt.oldText, tt.newText, tt.ignoreWhitespace).Ranges()

			assert.Equal(t, tt.expectedOld, oldRanges)
			assert.Equal(t, tt.expectedNew, newRanges)
		})
	}
}

func TestChangedWordsDomain_Similarity(t *testing.T) {
	tests := []struct {
		name             string
		oldText          string
		newText          string
		ignoreWhitespace bool
		minimum          float64
		maximum          float64
	}{
		{name: "identical", oldText: "abc def", newText: "abc def", minimum: 1, maximum: 1},
		{name: "login failed against attempts record", oldText: `return errors.New("login failed")`, newText: "attempts.Record(ctx, email)", minimum: 0.05, maximum: 0.2},
		{name: "one word of two", oldText: "abcd efgh", newText: "abcd xxxx", minimum: 0.5, maximum: 0.5},
		{name: "spaces are not counted", oldText: "a b", newText: "ab", minimum: 0, maximum: 0.5},
		{name: "two blank lines are alike", oldText: "  ", newText: "\t", minimum: 1, maximum: 1},
		{name: "one blank line against text is not alike", oldText: "", newText: "x", minimum: 0, maximum: 0},
		{name: "the whitespace mode does not change it", oldText: "a  b", newText: "a b", ignoreWhitespace: true, minimum: 1, maximum: 1},
		{name: "the most shared characters decide, not the most shared words", oldText: "longidentifier x y z", newText: "x y z longidentifier", minimum: 0.82, maximum: 0.83},
		{name: "the shown mode does not change it either", oldText: "a  b", newText: "a b", minimum: 1, maximum: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			similarity := NewChangedWordsDomain(tt.oldText, tt.newText, tt.ignoreWhitespace).Similarity()

			assert.GreaterOrEqual(t, similarity, tt.minimum)
			assert.LessOrEqual(t, similarity, tt.maximum)
		})
	}
}

func TestChangedWordsDomain_LongLinesOnlyTrimTheirEnds(t *testing.T) {
	prefix := strings.Repeat("a ", 600)
	oldText := prefix + "old" + " z"
	newText := prefix + "new" + " z"

	oldRanges, newRanges := NewChangedWordsDomain(oldText, newText, false).Ranges()

	assert.Equal(t, []WordRangeDto{{len(prefix), len(prefix) + 3}}, oldRanges)
	assert.Equal(t, []WordRangeDto{{len(prefix), len(prefix) + 3}}, newRanges)
}

// lines builds hunk lines from "marker text" strings: " ", "-" and "+" markers.
func hunkLines(raw ...string) []DiffHunkLineDto {
	lines := make([]DiffHunkLineDto, 0, len(raw))
	for _, entry := range raw {
		line := DiffHunkLineDto{Text: entry[1:]}
		switch entry[0] {
		case ' ':
			line.Kind = LineKindUnchanged
		case '-':
			line.Kind = LineKindRemoved
		case '+':
			line.Kind = LineKindAdded
		}
		lines = append(lines, line)
	}
	return lines
}

func TestFileDiffDomain_Sections(t *testing.T) {
	t.Run("one changed line with its word, numbered on both sides", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 12, OldCount: 7, NewStart: 12, NewCount: 7, Lines: hunkLines(
			" line 12", " line 13", " line 14", "-timeout = 30", "+timeout = 60", " line 16", " line 17", " line 18")}

		sections := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()

		require.Len(t, sections, 1)
		assert.Equal(t, []DiffLineDto{
			{Kind: LineKindUnchanged, OldNumber: 12, NewNumber: 12, Text: "line 12"},
			{Kind: LineKindUnchanged, OldNumber: 13, NewNumber: 13, Text: "line 13"},
			{Kind: LineKindUnchanged, OldNumber: 14, NewNumber: 14, Text: "line 14"},
			{Kind: LineKindRemoved, OldNumber: 15, Text: "timeout = 30", ChangedWords: []WordRangeDto{{10, 12}}},
			{Kind: LineKindAdded, NewNumber: 15, Text: "timeout = 60", ChangedWords: []WordRangeDto{{10, 12}}},
			{Kind: LineKindUnchanged, OldNumber: 16, NewNumber: 16, Text: "line 16"},
			{Kind: LineKindUnchanged, OldNumber: 17, NewNumber: 17, Text: "line 17"},
			{Kind: LineKindUnchanged, OldNumber: 18, NewNumber: 18, Text: "line 18"},
		}, sections[0].Lines)
		assert.Equal(t, [4]int{12, 7, 12, 7}, [4]int{sections[0].OldStart, sections[0].OldCount, sections[0].NewStart, sections[0].NewCount})
	})

	t.Run("lines that share nothing are banded without words", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines(
			`-return errors.New("login failed")`, "+attempts.Record(ctx, email)")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Empty(t, lines[0].ChangedWords)
		assert.Empty(t, lines[1].ChangedWords)
	})

	t.Run("inserted lines are numbered on the new side only", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 3, OldCount: 6, NewStart: 3, NewCount: 8, Lines: hunkLines(
			" l3", " l4", " l5", "+new one", "+new two", " l6", " l7", " l8")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		numbers := [][2]int{}
		for _, line := range lines {
			numbers = append(numbers, [2]int{line.OldNumber, line.NewNumber})
		}
		assert.Equal(t, [][2]int{{3, 3}, {4, 4}, {5, 5}, {0, 6}, {0, 7}, {6, 8}, {7, 9}, {8, 10}}, numbers)
	})

	t.Run("a whole added file starts at new line 1 with no old start", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 0, OldCount: 0, NewStart: 1, NewCount: 2, Lines: hunkLines("+a", "+b")}

		section := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0]

		assert.Equal(t, [4]int{0, 0, 1, 2}, [4]int{section.OldStart, section.OldCount, section.NewStart, section.NewCount})
		assert.Equal(t, 1, section.Lines[0].NewNumber)
		assert.Equal(t, 0, section.Lines[0].OldNumber)
	})

	t.Run("a deleted file ends at old line N with no new start", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 2, NewStart: 0, NewCount: 0, Lines: hunkLines("-a", "-b")}

		section := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0]

		assert.Equal(t, [4]int{1, 2, 0, 0}, [4]int{section.OldStart, section.OldCount, section.NewStart, section.NewCount})
		assert.Equal(t, 2, section.Lines[1].OldNumber)
		assert.Equal(t, 0, section.Lines[1].NewNumber)
	})

	t.Run("git's start line before an empty side is not a line number", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 5, OldCount: 0, NewStart: 6, NewCount: 1, Lines: hunkLines("+x")}

		section := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0]

		assert.Equal(t, 0, section.OldStart)
	})

	t.Run("pairing is in order and keeps only lines at least half alike", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 3, NewStart: 1, NewCount: 3, Lines: hunkLines(
			"-alpha = 1", "-zzzzzz yyyyyy", "-gamma = 3", "+alpha = 2", "+gamma = 4", "+qqqqqq wwwwww")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Equal(t, []WordRangeDto{{8, 9}}, lines[0].ChangedWords, "alpha pairs with the first added line")
		assert.Empty(t, lines[1].ChangedWords, "nothing resembles the second removed line")
		assert.Equal(t, []WordRangeDto{{8, 9}}, lines[2].ChangedWords, "gamma pairs with the second added line, never earlier than alpha's partner")
		assert.Equal(t, []WordRangeDto{{8, 9}}, lines[3].ChangedWords)
		assert.Equal(t, []WordRangeDto{{8, 9}}, lines[4].ChangedWords)
		assert.Empty(t, lines[5].ChangedWords)
	})

	t.Run("lines exactly half alike are two versions of one line, a little less are not", func(t *testing.T) {
		half := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-abcd efgh", "+abcd xxxx")}
		lessThanHalf := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-abcd efgh", "+abcd xxxxx")}

		paired := NewFileDiffDomain([]DiffHunkDto{half}, false).Sections()[0].Lines
		unpaired := NewFileDiffDomain([]DiffHunkDto{lessThanHalf}, false).Sections()[0].Lines

		assert.Equal(t, []WordRangeDto{{5, 9}}, paired[0].ChangedWords)
		assert.Equal(t, []WordRangeDto{{5, 9}}, paired[1].ChangedWords)
		assert.Empty(t, unpaired[0].ChangedWords)
		assert.Empty(t, unpaired[1].ChangedWords)

		// 24 of 48 and 24 of 49 visible characters shared: 48/97 is a little under half.
		almost := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines(
			"-"+strings.Repeat("a", 24)+" "+strings.Repeat("b", 24), "+"+strings.Repeat("a", 24)+" "+strings.Repeat("c", 25))}
		almostLines := NewFileDiffDomain([]DiffHunkDto{almost}, false).Sections()[0].Lines
		assert.Empty(t, almostLines[0].ChangedWords)
		assert.Empty(t, almostLines[1].ChangedWords)
	})

	t.Run("a run beyond 100 by 100 lines pairs line i with line i, even when a shifted pairing would fit better", func(t *testing.T) {
		raw := []string{"-zzzz yyyy"}
		for i := 0; i < 100; i++ {
			raw = append(raw, "-value = 1")
		}
		for i := 0; i < 100; i++ {
			raw = append(raw, "+value = 2")
		}
		raw = append(raw, "+qqqq wwww")
		hunk := DiffHunkDto{OldStart: 1, OldCount: 101, NewStart: 1, NewCount: 101, Lines: hunkLines(raw...)}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Empty(t, lines[100].ChangedWords, "the last removed line meets the unlike last added line; no shifting")
		assert.NotEmpty(t, lines[99].ChangedWords)
	})

	t.Run("moved words still make two versions of one line when they share most characters", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-longidentifier x y z", "+x y z longidentifier")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Equal(t, []WordRangeDto{{14, 20}}, lines[0].ChangedWords)
		assert.Equal(t, []WordRangeDto{{0, 6}}, lines[1].ChangedWords)
	})

	t.Run("an unpaired added line before the partner is skipped", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 2, Lines: hunkLines("-zzzz = 1", "+aaaa", "+zzzz = 2")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Equal(t, []WordRangeDto{{7, 8}}, lines[0].ChangedWords)
		assert.Empty(t, lines[1].ChangedWords)
		assert.Equal(t, []WordRangeDto{{7, 8}}, lines[2].ChangedWords)
	})

	t.Run("the pairing with the highest total similarity wins", func(t *testing.T) {
		// "one two three" resembles both added lines; the better partner of the second removed line decides.
		hunk := DiffHunkDto{OldStart: 1, OldCount: 2, NewStart: 1, NewCount: 2, Lines: hunkLines(
			"-one two three", "-one two four", "+one two three", "+one two five")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Empty(t, lines[0].ChangedWords, "identical to its partner")
		assert.Equal(t, []WordRangeDto{{8, 12}}, lines[1].ChangedWords)
		assert.Empty(t, lines[2].ChangedWords)
		assert.Equal(t, []WordRangeDto{{8, 12}}, lines[3].ChangedWords)
	})

	t.Run("a line that only lost its final line break has no words but keeps the note", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: []DiffHunkLineDto{
			{Kind: LineKindRemoved, Text: "end"},
			{Kind: LineKindAdded, Text: "end", NoFinalNewline: true},
		}}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Empty(t, lines[0].ChangedWords)
		assert.Empty(t, lines[1].ChangedWords)
		assert.False(t, lines[0].NoFinalNewline)
		assert.True(t, lines[1].NoFinalNewline)
	})

	t.Run("a line with more than 1000 tokens only trims its common start and end", func(t *testing.T) {
		prefix := strings.Repeat("a ", 600)
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines(
			"-"+prefix+"alpha beta gamma delta", "+"+prefix+"alpha BETA gamma DELTA")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		start := len(prefix) + len("alpha ")
		assert.Equal(t, []WordRangeDto{{start, len(prefix) + len("alpha beta gamma delta")}}, lines[0].ChangedWords)
	})

	t.Run("whitespace ignored never marks whitespace", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-\tx = 1", "+\t\tx = 2")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, true).Sections()[0].Lines

		assert.Equal(t, []WordRangeDto{{5, 6}}, lines[0].ChangedWords)
		assert.Equal(t, []WordRangeDto{{6, 7}}, lines[1].ChangedWords)
	})

	t.Run("runs too big for the best alignment pair line i with line i", func(t *testing.T) {
		raw := []string{}
		for i := 0; i < 101; i++ {
			raw = append(raw, "-value = 1")
		}
		for i := 0; i < 101; i++ {
			raw = append(raw, "+value = 2")
		}
		hunk := DiffHunkDto{OldStart: 1, OldCount: 101, NewStart: 1, NewCount: 101, Lines: hunkLines(raw...)}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		for _, line := range lines {
			assert.Equal(t, []WordRangeDto{{8, 9}}, line.ChangedWords)
		}
	})

	t.Run("in-order pairing of a big run still needs half alike", func(t *testing.T) {
		raw := []string{}
		for i := 0; i < 101; i++ {
			raw = append(raw, "-aaaa bbbb")
		}
		for i := 0; i < 101; i++ {
			raw = append(raw, "+cccc dddd")
		}
		hunk := DiffHunkDto{OldStart: 1, OldCount: 101, NewStart: 1, NewCount: 101, Lines: hunkLines(raw...)}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		for _, line := range lines {
			assert.Empty(t, line.ChangedWords)
		}
	})

	t.Run("removed lines with no added partner and added lines alone get no words", func(t *testing.T) {
		hunk := DiffHunkDto{OldStart: 1, OldCount: 3, NewStart: 1, NewCount: 3, Lines: hunkLines("-gone", " keep", "+new")}

		lines := NewFileDiffDomain([]DiffHunkDto{hunk}, false).Sections()[0].Lines

		assert.Empty(t, lines[0].ChangedWords)
		assert.Empty(t, lines[2].ChangedWords)
	})

	t.Run("no hunks give no sections", func(t *testing.T) {
		assert.Empty(t, NewFileDiffDomain(nil, false).Sections())
	})
}

func TestFileDiffDomain_UnchangedLines(t *testing.T) {
	// The new file inserted 2 lines after old line 5 and changed old line 60 (now line 62): new line n >= 8 is old n-2
	// below the insertion; the new file therefore has 102 lines.
	insertion := DiffHunkDto{OldStart: 3, OldCount: 6, NewStart: 3, NewCount: 8, Lines: hunkLines(
		" l3", " l4", " l5", "+new one", "+new two", " l6", " l7", " l8")}
	change := DiffHunkDto{OldStart: 57, OldCount: 7, NewStart: 59, NewCount: 7, Lines: hunkLines(
		" l57", " l58", " l59", "-old", "+new", " l61", " l62", " l63")}
	newContent := func(lineCount int) []byte {
		lines := make([]string, 0, lineCount)
		for number := 1; number <= lineCount; number++ {
			lines = append(lines, fmt.Sprintf("text %d", number))
		}
		return []byte(strings.Join(lines, "\n") + "\n")
	}

	tests := []struct {
		name          string
		hunks         []DiffHunkDto
		content       []byte
		from, to      int
		expected      [][2]int
		expectedTexts []string
		expectedError error
	}{
		{
			name: "lines between two sections carry equal numbers when nothing was inserted above", content: newContent(100), from: 19, to: 21,
			hunks:         []DiffHunkDto{{OldStart: 12, OldCount: 7, NewStart: 12, NewCount: 7, Lines: hunkLines(" a", " a", " a", "-x", "+y", " a", " a", " a")}},
			expected:      [][2]int{{19, 19}, {20, 20}, {21, 21}},
			expectedTexts: []string{"text 19", "text 20", "text 21"},
		},
		{
			name: "lines below an insertion carry the old numbers shifted", content: newContent(102), from: 20, to: 22,
			hunks:         []DiffHunkDto{insertion, change},
			expected:      [][2]int{{18, 20}, {19, 21}, {20, 22}},
			expectedTexts: []string{"text 20", "text 21", "text 22"},
		},
		{
			name: "lines above every section are not shifted", content: newContent(102), from: 1, to: 2,
			hunks:         []DiffHunkDto{insertion, change},
			expected:      [][2]int{{1, 1}, {2, 2}},
			expectedTexts: []string{"text 1", "text 2"},
		},
		{
			name: "lines inside a section take their numbers from the section", content: newContent(102), from: 6, to: 9,
			hunks:         []DiffHunkDto{insertion, change},
			expected:      [][2]int{{0, 6}, {0, 7}, {6, 8}, {7, 9}},
			expectedTexts: []string{"text 6", "text 7", "text 8", "text 9"},
		},
		{
			name: "lines after the last section keep the net shift", content: newContent(102), from: 100, to: 102,
			hunks:         []DiffHunkDto{insertion, change},
			expected:      [][2]int{{98, 100}, {99, 101}, {100, 102}},
			expectedTexts: []string{"text 100", "text 101", "text 102"},
		},
		{
			name: "a range beyond the end stops at the last line", content: newContent(100), from: 95, to: 120,
			hunks:         []DiffHunkDto{{OldStart: 57, OldCount: 7, NewStart: 57, NewCount: 7, Lines: hunkLines(" a", " a", " a", "-x", "+y", " a", " a", " a")}},
			expected:      [][2]int{{95, 95}, {96, 96}, {97, 97}, {98, 98}, {99, 99}, {100, 100}},
			expectedTexts: []string{"text 95", "text 96", "text 97", "text 98", "text 99", "text 100"},
		},
		{name: "a range starting past the end has no lines", content: newContent(10), from: 11, to: 20, expected: [][2]int{}, expectedTexts: []string{}},
		{
			name: "a deleted block shifts the lines after it up", content: newContent(97), from: 50, to: 50,
			hunks:         []DiffHunkDto{{OldStart: 10, OldCount: 4, NewStart: 10, NewCount: 1, Lines: hunkLines(" a", "-b", "-c", "-d")}},
			expected:      [][2]int{{53, 50}},
			expectedTexts: []string{"text 50"},
		},
		{
			name: "a deletion with no new line before it counts from its start line", content: newContent(10), from: 5, to: 6,
			hunks:         []DiffHunkDto{{OldStart: 5, OldCount: 2, NewStart: 5, NewCount: 0, Lines: hunkLines("-a", "-b")}},
			expected:      [][2]int{{5, 5}, {8, 6}},
			expectedTexts: []string{"text 5", "text 6"},
		},
		{name: "from before line 1 is refused", content: newContent(10), from: 0, to: 5, expectedError: ErrLineRangeNotValid},
		{name: "a negative start is refused", content: newContent(10), from: -3, to: 5, expectedError: ErrLineRangeNotValid},
		{name: "an end before the start is refused", content: newContent(10), from: 10, to: 5, expectedError: ErrLineRangeNotValid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines, err := NewFileDiffDomain(tt.hunks, false).UnchangedLines(tt.content, tt.from, tt.to)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			numbers := [][2]int{}
			texts := []string{}
			for _, line := range lines {
				numbers = append(numbers, [2]int{line.OldNumber, line.NewNumber})
				texts = append(texts, line.Text)
			}
			assert.Equal(t, tt.expected, numbers)
			assert.Equal(t, tt.expectedTexts, texts)
		})
	}

	t.Run("an added line inside the range has no old number and kind added", func(t *testing.T) {
		lines, err := NewFileDiffDomain([]DiffHunkDto{insertion}, false).UnchangedLines(newContent(102), 5, 7)

		require.NoError(t, err)
		require.Len(t, lines, 3)
		assert.Equal(t, LineKindUnchanged, lines[0].Kind)
		assert.Equal(t, LineKindAdded, lines[1].Kind)
		assert.Equal(t, 0, lines[1].OldNumber)
		assert.Equal(t, LineKindAdded, lines[2].Kind)
	})

	t.Run("text keeps carriage returns, replaces invalid UTF-8 and marks a last line without break", func(t *testing.T) {
		lines, err := NewFileDiffDomain(nil, false).UnchangedLines([]byte("a\r\nb\xffc\nlast"), 1, 3)

		require.NoError(t, err)
		require.Len(t, lines, 3)
		assert.Equal(t, "a\r", lines[0].Text)
		assert.Equal(t, "b�c", lines[1].Text)
		assert.Equal(t, "last", lines[2].Text)
		assert.False(t, lines[1].NoFinalNewline)
		assert.True(t, lines[2].NoFinalNewline)
	})

	t.Run("an empty file has no lines", func(t *testing.T) {
		lines, err := NewFileDiffDomain(nil, false).UnchangedLines(nil, 1, 10)

		require.NoError(t, err)
		assert.Empty(t, lines)
	})
}

// longLine is a line of 300 words, each followed by a comma and a space: 900 tokens. Every seventh word differs by variant.
func longLine(variant int) string {
	var line strings.Builder
	for word := 0; word < 300; word++ {
		if word%7 == 0 {
			fmt.Fprintf(&line, "w%d_%d, ", word, variant)
			continue
		}
		fmt.Fprintf(&line, "w%d, ", word)
	}
	return line.String()
}

func TestFileDiffDomain_Sections_LongLinesStayFast(t *testing.T) {
	// A re-generated block: 100 removed and 100 added lines of 900 tokens each. Well under the large-file bar, so it must
	// open in under a second.
	raw := make([]string, 0, 200)
	for line := 0; line < 100; line++ {
		raw = append(raw, "-"+longLine(0))
	}
	for line := 0; line < 100; line++ {
		raw = append(raw, "+"+longLine(1))
	}
	hunk := DiffHunkDto{OldStart: 1, OldCount: 100, NewStart: 1, NewCount: 100, Lines: hunkLines(raw...)}
	diff := NewFileDiffDomain([]DiffHunkDto{hunk}, false)

	started := time.Now()
	sections := diff.Sections()
	elapsed := time.Since(started)

	assert.Less(t, elapsed, time.Second*raceDetectorSlowdown)
	require.Len(t, sections, 1)
	assert.NotEmpty(t, sections[0].Lines[0].ChangedWords, "the first pairs, within the file's budget, get their Changed Words")
	// Once the budget is spent, scattered changes leave too little in common at the line's ends: those rows are unpaired.
}

// csvRow is a row of 300 comma-separated fields: the first 240 are the same in every row of a file, the last 60 carry
// the variant. 80% of the row is unchanged between two variants.
func csvRow(row, variant int) string {
	fields := make([]string, 0, 300)
	for field := 0; field < 240; field++ {
		fields = append(fields, fmt.Sprintf("f%d_%d", row, field))
	}
	for field := 240; field < 300; field++ {
		fields = append(fields, fmt.Sprintf("v%d_%d_%d", variant, row, field))
	}
	return strings.Join(fields, ",")
}

func TestFileDiffDomain_Sections_AFileAtTheLargeBarStaysFast(t *testing.T) {
	// A regenerated fixture: one run of 2500 removed and 2500 added rows (exactly 5000 changed lines, not large). The
	// file's comparison budget runs out early; the rest of the rows are paired and marked by their common start.
	raw := make([]string, 0, 5000)
	for row := 0; row < 2500; row++ {
		raw = append(raw, "-"+csvRow(row, 0))
	}
	for row := 0; row < 2500; row++ {
		raw = append(raw, "+"+csvRow(row, 1))
	}
	hunk := DiffHunkDto{OldStart: 1, OldCount: 2500, NewStart: 1, NewCount: 2500, Lines: hunkLines(raw...)}
	diff := NewFileDiffDomain([]DiffHunkDto{hunk}, false)

	started := time.Now()
	sections := diff.Sections()
	elapsed := time.Since(started)

	assert.Less(t, elapsed, time.Second*raceDetectorSlowdown)
	require.Len(t, sections, 1)
	for _, index := range []int{0, 1000, 2499, 2500, 4999} {
		row := index % 2500
		unchanged := strings.Index(csvRow(row, 0), fmt.Sprintf(",v0_%d_240", row)) + 1
		words := sections[0].Lines[index].ChangedWords
		require.NotEmpty(t, words, "line %d is paired and marked", index)
		assert.Equal(t, unchanged, words[0].Start, "only the tail of line %d changed", index)
	}
}

func TestComparisonBudgetDomain(t *testing.T) {
	budget := NewComparisonBudgetDomain(100)

	assert.True(t, budget.Spend(60))
	assert.True(t, budget.Spend(40))
	assert.False(t, budget.Spend(1), "nothing is left")
	assert.True(t, NewComparisonBudgetDomain(100).Spend(100), "spending exactly what is left is affordable")

	t.Run("an unaffordable spend takes nothing, so smaller ones can still be afforded", func(t *testing.T) {
		budget := NewComparisonBudgetDomain(100)

		assert.False(t, budget.Spend(101))
		assert.True(t, budget.Spend(100))
		assert.False(t, budget.Spend(1))
	})
}

// fieldRow is a row of comma-separated fields; changed says which of them differ in the given variant.
func fieldRow(row, variant, fields int, changed func(field int) bool) string {
	values := make([]string, 0, fields)
	for field := 0; field < fields; field++ {
		if changed(field) {
			values = append(values, fmt.Sprintf("v%d_%d_%d", variant, row, field))
			continue
		}
		values = append(values, fmt.Sprintf("f%d_%d", row, field))
	}
	return strings.Join(values, ",")
}

func TestFileDiffDomain_Sections_OneBudgetBoundsTheWholeFile(t *testing.T) {
	// The probe hunk changes two words of one line of 999 tokens (500 words and their commas), so aligning it costs
	// 999 × 999 comparisons: more than any filler leaves over (its costliest comparison is 979 × 979) and far less than a
	// fresh budget. With budget left both words are marked on their own; once the file's budget is spent the line is only
	// trimmed to its common start and end, so one range spans both words.
	probeWords := func(first, second string) string {
		words := make([]string, 0, 500)
		for index := 0; index < 500; index++ {
			words = append(words, fmt.Sprintf("w%d", index))
		}
		words[240], words[260] = first, second
		return strings.Join(words, ",")
	}
	probe := DiffHunkDto{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-"+probeWords("old", "old"), "+"+probeWords("new", "new"))}
	exactProbe := NewFileDiffDomain([]DiffHunkDto{probe}, false).Sections()[0].Lines
	require.Len(t, exactProbe[0].ChangedWords, 2, "alone, the probe is aligned exactly")
	cheapProbe := []DiffLineDto{
		{Kind: LineKindRemoved, OldNumber: 1, Text: exactProbe[0].Text, ChangedWords: []WordRangeDto{{exactProbe[0].ChangedWords[0].Start, exactProbe[0].ChangedWords[1].End}}},
		{Kind: LineKindAdded, NewNumber: 1, Text: exactProbe[1].Text, ChangedWords: []WordRangeDto{{exactProbe[1].ChangedWords[0].Start, exactProbe[1].ChangedWords[1].End}}},
	}
	tests := []struct {
		name    string
		hunks   int
		rows    int
		fields  int
		changed func(field int) bool
	}{
		{name: "changes scattered through 2500 + 2500 rows", hunks: 1, rows: 2500, fields: 300, changed: func(field int) bool { return field%5 == 0 }},
		{name: "a wide changed middle between unchanged ends of 5000 + 5000 rows", hunks: 1, rows: 5000, fields: 490, changed: func(field int) bool { return field >= 150 && field < 340 }},
		{name: "many runs that each fit a budget of their own", hunks: 60, rows: 20, fields: 200, changed: func(field int) bool { return field%2 == 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hunks := make([]DiffHunkDto, 0, tt.hunks)
			for hunk := 0; hunk < tt.hunks; hunk++ {
				raw := make([]string, 0, 2*tt.rows)
				for row := 0; row < tt.rows; row++ {
					raw = append(raw, "-"+fieldRow(row, 0, tt.fields, tt.changed))
				}
				for row := 0; row < tt.rows; row++ {
					raw = append(raw, "+"+fieldRow(row, 1, tt.fields, tt.changed))
				}
				hunks = append(hunks, DiffHunkDto{OldStart: 1, OldCount: tt.rows, NewStart: 1, NewCount: tt.rows, Lines: hunkLines(raw...)})
			}
			hunks = append(hunks, probe)

			sections := NewFileDiffDomain(hunks, false).Sections()

			require.Len(t, sections, tt.hunks+1)
			assert.Equal(t, cheapProbe, sections[tt.hunks].Lines, "the earlier hunks spent the file's budget, so the last one is only trimmed")
		})
	}
}
