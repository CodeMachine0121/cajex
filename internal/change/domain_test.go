package change

import (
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
	mark := NewViewedMarkDomain("wt-1", path, "abc", markedAt, MarkerVo{})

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

	t.Run("who may replace and withdraw a mark", func(t *testing.T) {
		developer, lead, coder := MarkerVo{}, MarkerVo{AgentID: "l", AgentName: "lead"}, MarkerVo{AgentID: "c", AgentName: "coder"}
		tests := []struct {
			name    string
			setBy   MarkerVo
			asker   MarkerVo
			allowed bool
		}{
			{name: "the Developer their own", setBy: developer, asker: developer, allowed: true},
			{name: "the Developer an agent's", setBy: lead, asker: developer, allowed: true},
			{name: "an agent its own", setBy: lead, asker: lead, allowed: true},
			{name: "an agent another agent's", setBy: lead, asker: coder, allowed: true},
			{name: "an agent never the Developer's", setBy: developer, asker: lead},
		}
		for _, tt := range tests {
			held := NewViewedMarkDomain("wt-1", path, "abc", markedAt, tt.setBy)

			assert.Equal(t, tt.allowed, held.CanBeReplacedBy(tt.asker), tt.name)
			err := held.CanBeWithdrawnBy(tt.asker)
			if tt.allowed {
				assert.NoError(t, err, tt.name)
				continue
			}
			require.ErrorIs(t, err, ErrMarkedByDeveloper, tt.name)
			assert.EqualError(t, err, "login.go was marked by the Developer")
		}
	})

	t.Run("an agent's mark round trips through its record", func(t *testing.T) {
		byAgent := NewViewedMarkDomain("wt-1", path, "abc", markedAt, MarkerVo{AgentID: "l", AgentName: "lead"})

		assert.Equal(t, ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc", MarkedAt: markedAt, AgentID: "l", AgentName: "lead"}, byAgent.ToEntity())
		assert.Equal(t, byAgent, byAgent.ToEntity().ToDomain())
	})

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
		mark := NewViewedMarkDomain("wt-1", path, "abc", time.Time{}, MarkerVo{})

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
	mark := NewViewedMarkDomain("wt-1", path, "abc", time.Time{}, MarkerVo{})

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

	t.Run("an agent's mark carries its name and is not progress", func(t *testing.T) {
		byAgent := NewViewedMarkDomain("wt-1", path, "abc", time.Time{}, MarkerVo{AgentID: "l", AgentName: "lead"})
		dto := NewChangeListDomain([]ChangedFileDomain{
			NewChangedFileDomain(fileWithCounts("login.go", 7, 3, 7, 3), false, &byAgent, "abc"),
			NewChangedFileDomain(fileWithCounts("m.go", 1, 0, 1, 0), false, &byAgent, "edited since"),
			NewChangedFileDomain(fileWithCounts("n.go", 1, 0, 1, 0), false, nil, ""),
		}).ToDto()

		assert.Equal(t, 0, dto.ViewedCount)
		assert.Equal(t, 12, dto.LinesLeft)
		assert.Equal(t, "lead", dto.Files[0].ViewedByAgent)
		assert.False(t, dto.Files[0].Viewed)
		assert.Empty(t, dto.Files[1].ViewedByAgent, "the content changed since")
		assert.False(t, dto.Files[1].ChangedSinceViewed, "the Developer has not viewed it")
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

func TestViewedMarksDomain_ChangedFile(t *testing.T) {
	path, err := NewFilePathVo("a.go")
	require.NoError(t, err)
	marks := NewViewedMarksDomain(
		map[string]ViewedMarkDomain{"a.go": NewViewedMarkDomain("wt-1", path, "fp-1", time.Now(), MarkerVo{})},
		map[string]string{"a.go": "fp-1"},
	)
	tests := []struct {
		name               string
		file               ChangedFileDto
		marks              ViewedMarksDomain
		viewed             bool
		changedSinceViewed bool
	}{
		{name: "a file whose mark still holds is viewed", file: ChangedFileDto{Path: "a.go"}, marks: marks, viewed: true},
		{name: "a file without a mark is not viewed", file: ChangedFileDto{Path: "b.go"}, marks: marks},
		{
			name: "a file changed since its mark is changed since viewed", file: ChangedFileDto{Path: "a.go"},
			marks:              NewViewedMarksDomain(map[string]ViewedMarkDomain{"a.go": NewViewedMarkDomain("wt-1", path, "fp-1", time.Now(), MarkerVo{})}, map[string]string{"a.go": "fp-2"}),
			changedSinceViewed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			view := tt.marks.ChangedFile(tt.file, false).ToDto()

			assert.Equal(t, tt.viewed, view.Viewed)
			assert.Equal(t, tt.changedSinceViewed, view.ChangedSinceViewed)
		})
	}
}
