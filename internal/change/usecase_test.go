package change

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

var errBoom = errors.New("boom")

type useCaseFixture struct {
	projects  *MockProjectReader
	worktrees *MockWorktreeReader
	agents    *MockAgentReader
	proxy     *MockWorktreeProxy
	marks     *MockViewedMarkRepository
	useCase   *ChangeUseCase
}

var fixedNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func newUseCaseFixture() *useCaseFixture {
	fixture := &useCaseFixture{
		projects: new(MockProjectReader), worktrees: new(MockWorktreeReader), agents: new(MockAgentReader),
		proxy: new(MockWorktreeProxy), marks: new(MockViewedMarkRepository),
	}
	fixture.useCase = NewChangeUseCase(fixture.projects, fixture.worktrees, fixture.agents, fixture.proxy, fixture.marks, func() time.Time { return fixedNow })
	return fixture
}

// resolves makes the Worktree "wt-1" of Project "alpha" known with its folder present.
func (f *useCaseFixture) resolves() {
	f.projects.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "p-1", Name: "alpha", RootPath: "/repo"}, nil)
	f.worktrees.On("Get", mock.Anything, "wt-1").Return(worktree.WorktreeDto{
		WorktreeID: "wt-1", ProjectID: "p-1", RepositoryPath: "/repo", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1",
	}, nil)
	f.proxy.On("PathExists", mock.Anything, "/repo/.worktrees/wt-1").Return(true)
}

func (f *useCaseFixture) assertExpectations(t *testing.T) {
	t.Helper()
	for _, double := range []interface{ AssertExpectations(mock.TestingT) bool }{f.projects, f.worktrees, f.proxy, f.marks} {
		double.AssertExpectations(t)
	}
}

func gitQuery(changeRange ChangeRange, ignoreWhitespace bool) GitChangeQueryDto {
	return GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: changeRange, IgnoreWhitespace: ignoreWhitespace}
}

func TestChangeUseCase_Resolve(t *testing.T) {
	tests := []struct {
		name          string
		setup         func(f *useCaseFixture)
		expectedError error
	}{
		{
			name: "Fail: unknown project",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "alpha").Return(nil, project.ErrProjectNotFound)
			},
			expectedError: project.ErrProjectNotFound,
		},
		{
			name: "Fail: unknown worktree",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "p-1", RootPath: "/repo"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(nil, worktree.ErrWorktreeNotFound)
			},
			expectedError: worktree.ErrWorktreeNotFound,
		},
		{
			name: "Fail: worktree of another project is reported as unknown",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "p-1", RootPath: "/repo"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(worktree.WorktreeDto{ProjectID: "p-2", RepositoryPath: "/other", CheckoutPath: "/other/.worktrees/wt-1"}, nil)
			},
			expectedError: worktree.ErrWorktreeNotFound,
		},
		{
			name: "Fail: folder deleted by hand",
			setup: func(f *useCaseFixture) {
				f.projects.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "p-1", RootPath: "/repo"}, nil)
				f.worktrees.On("Get", mock.Anything, "wt-1").Return(worktree.WorktreeDto{ProjectID: "p-1", RepositoryPath: "/repo", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
				f.proxy.On("PathExists", mock.Anything, "/repo/.worktrees/wt-1").Return(false)
			},
			expectedError: worktree.ErrWorktreeNotFound,
		},
	}
	requests := map[string]func(f *useCaseFixture) error{
		"list": func(f *useCaseFixture) error {
			_, err := f.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})
			return err
		},
		"open a file": func(f *useCaseFixture) error {
			_, err := f.useCase.GetFileChange(context.Background(), FileChangeQueryDto{ChangeQueryDto: ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"}, Path: "a.go"})
			return err
		},
		"unchanged lines": func(f *useCaseFixture) error {
			_, err := f.useCase.GetUnchangedLines(context.Background(), UnchangedLinesQueryDto{ChangeQueryDto: ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"}, Path: "a.go", FromLine: 1, ToLine: 2})
			return err
		},
		"mark": func(f *useCaseFixture) error {
			return f.useCase.MarkViewed(context.Background(), ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: "a.go"})
		},
		"unmark": func(f *useCaseFixture) error {
			return f.useCase.UnmarkViewed(context.Background(), ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: "a.go"})
		},
	}
	for _, tt := range tests {
		for requestName, request := range requests {
			t.Run(tt.name+" / "+requestName, func(t *testing.T) {
				fixture := newUseCaseFixture()
				tt.setup(fixture)

				err := request(fixture)

				assert.ErrorIs(t, err, tt.expectedError)
				fixture.proxy.AssertNotCalled(t, "ListChangedFiles", mock.Anything, mock.Anything)
				fixture.proxy.AssertNotCalled(t, "ReadFileDiff", mock.Anything, mock.Anything)
				fixture.marks.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
				fixture.marks.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
			})
		}
	}
}

func TestChangeUseCase_ListChanges(t *testing.T) {
	login := ChangedFileDto{Kind: ChangeKindModified, Path: "login.go", AddedLines: 3, RemovedLines: 1, AddedLinesIgnoringWhitespace: 3, RemovedLinesIgnoringWhitespace: 1}
	other := ChangedFileDto{Kind: ChangeKindModified, Path: "other.go", AddedLines: 8, RemovedLines: 8, AddedLinesIgnoringWhitespace: 8, RemovedLinesIgnoringWhitespace: 8}

	t.Run("totals count lines left and viewed files, marks resolve against the current fingerprints", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeCommitted, true)).Return([]ChangedFileDto{other, login}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{
			{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc"},
			{WorktreeID: "wt-1", Path: "gone-from-the-list.go", Fingerprint: "zzz"},
		}, nil)
		fixture.proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"login.go"}).Return(map[string]string{"login.go": "abc"}, nil)

		list, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1", Range: ChangeRangeCommitted, IgnoreWhitespace: true})

		require.NoError(t, err)
		assert.Equal(t, 2, list.FileCount)
		assert.Equal(t, 1, list.ViewedCount)
		assert.Equal(t, 16, list.LinesLeft)
		assert.Equal(t, "login.go", list.Files[0].Path)
		assert.True(t, list.Files[0].Viewed)
		assert.False(t, list.Files[1].Viewed)
		fixture.assertExpectations(t)
	})

	t.Run("an edited marked file is flagged changed since viewed", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeAll, false)).Return([]ChangedFileDto{login}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc"}}, nil)
		fixture.proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"login.go"}).Return(map[string]string{"login.go": "edited"}, nil)

		list, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})

		require.NoError(t, err)
		assert.False(t, list.Files[0].Viewed)
		assert.True(t, list.Files[0].ChangedSinceViewed)
		assert.Equal(t, 4, list.LinesLeft)
	})

	t.Run("a marked file whose path cannot be read is listed not viewed and changed since viewed", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeAll, false)).Return([]ChangedFileDto{
			{Kind: ChangeKindDeleted, Path: "login.go", RemovedLines: 4, RemovedLinesIgnoringWhitespace: 4},
		}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc"}}, nil)
		fixture.proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"login.go"}).Return(map[string]string{"login.go": "unreadable"}, nil)

		list, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})

		require.NoError(t, err)
		assert.False(t, list.Files[0].Viewed)
		assert.True(t, list.Files[0].ChangedSinceViewed)
		assert.Equal(t, 4, list.LinesLeft)
	})

	t.Run("no marks means no fingerprints are read", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeAll, false)).Return([]ChangedFileDto{login}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, nil)

		list, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})

		require.NoError(t, err)
		assert.Equal(t, 4, list.LinesLeft)
		fixture.proxy.AssertNotCalled(t, "Fingerprints", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("an empty worktree answers an empty list", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeAll, false)).Return(nil, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, nil)

		list, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})

		require.NoError(t, err)
		assert.Equal(t, ChangeListDto{Files: []ChangedFileViewDto{}}, list)
	})

	failures := []struct {
		name  string
		setup func(f *useCaseFixture)
	}{
		{name: "proxy fails", setup: func(f *useCaseFixture) {
			f.proxy.On("ListChangedFiles", mock.Anything, mock.Anything).Return(nil, errBoom)
		}},
		{name: "base branch is gone", setup: func(f *useCaseFixture) {
			f.proxy.On("ListChangedFiles", mock.Anything, mock.Anything).Return(nil, worktree.ErrBaseBranchNotFound)
		}},
		{name: "marks fail", setup: func(f *useCaseFixture) {
			f.proxy.On("ListChangedFiles", mock.Anything, mock.Anything).Return([]ChangedFileDto{login}, nil)
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, errBoom)
		}},
		{name: "fingerprints fail", setup: func(f *useCaseFixture) {
			f.proxy.On("ListChangedFiles", mock.Anything, mock.Anything).Return([]ChangedFileDto{login}, nil)
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "login.go"}}, nil)
			f.proxy.On("Fingerprints", mock.Anything, mock.Anything, mock.Anything).Return(nil, errBoom)
		}},
	}
	for _, tt := range failures {
		t.Run("Fail: "+tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			tt.setup(fixture)

			_, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"})

			assert.Error(t, err)
		})
	}
}

func TestChangeUseCase_GetFileChange(t *testing.T) {
	hunks := []DiffHunkDto{{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-timeout = 30", "+timeout = 60")}}
	textFile := ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", AddedLines: 1, RemovedLines: 1, AddedLinesIgnoringWhitespace: 1, RemovedLinesIgnoringWhitespace: 1}
	query := FileChangeQueryDto{ChangeQueryDto: ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"}, Path: "config.txt"}
	gitFile := func(ignoreWhitespace bool) GitFileQueryDto {
		return GitFileQueryDto{GitChangeQueryDto: gitQuery(ChangeRangeAll, ignoreWhitespace), Path: "config.txt"}
	}

	tests := []struct {
		name             string
		query            FileChangeQueryDto
		diff             FileDiffDto
		expectedSections int
		expectedWithheld bool
	}{
		{name: "a text file comes with its sections", query: query, diff: FileDiffDto{File: textFile, Hunks: hunks}, expectedSections: 1},
		{
			name: "a binary file has none", query: query,
			diff: FileDiffDto{File: ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", Binary: true}, Hunks: hunks},
		},
		{
			name: "a large file is withheld", query: query,
			diff: FileDiffDto{
				File:  ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", AddedLines: 2501, RemovedLines: 2500, AddedLinesIgnoringWhitespace: 2501, RemovedLinesIgnoringWhitespace: 2500},
				Hunks: hunks,
			},
			expectedWithheld: true,
		},
		{
			name: "a large file is given when asked for", query: FileChangeQueryDto{ChangeQueryDto: query.ChangeQueryDto, Path: "config.txt", IncludeLarge: true},
			diff: FileDiffDto{
				File:  ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", AddedLines: 2501, RemovedLines: 2500, AddedLinesIgnoringWhitespace: 2501, RemovedLinesIgnoringWhitespace: 2500},
				Hunks: hunks,
			},
			expectedSections: 1,
		},
		{
			name: "exactly 5000 changed lines is not withheld", query: query,
			diff: FileDiffDto{
				File:  ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", AddedLines: 2500, RemovedLines: 2500, AddedLinesIgnoringWhitespace: 2500, RemovedLinesIgnoringWhitespace: 2500},
				Hunks: hunks,
			},
			expectedSections: 1,
		},
		{name: "a file with no hunks has no sections", query: query, diff: FileDiffDto{File: textFile}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile(false)).Return(tt.diff, nil)
			fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, nil)

			answer, err := fixture.useCase.GetFileChange(context.Background(), tt.query)

			require.NoError(t, err)
			assert.Len(t, answer.Sections, tt.expectedSections)
			assert.Equal(t, tt.expectedWithheld, answer.LinesWithheld)
			assert.Equal(t, tt.diff.File.Path, answer.File.Path)
			assert.NotNil(t, answer.Sections)
		})
	}

	t.Run("sections carry numbers and changed words", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile(false)).Return(FileDiffDto{File: textFile, Hunks: hunks}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, nil)

		answer, err := fixture.useCase.GetFileChange(context.Background(), query)

		require.NoError(t, err)
		assert.Equal(t, []DiffLineDto{
			{Kind: LineKindRemoved, OldNumber: 1, Text: "timeout = 30", ChangedWords: []WordRangeDto{{10, 12}}},
			{Kind: LineKindAdded, NewNumber: 1, Text: "timeout = 60", ChangedWords: []WordRangeDto{{10, 12}}},
		}, answer.Sections[0].Lines)
	})

	t.Run("the whitespace mode reaches both the proxy and the words", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile(true)).Return(FileDiffDto{File: textFile, Hunks: []DiffHunkDto{
			{OldStart: 1, OldCount: 1, NewStart: 1, NewCount: 1, Lines: hunkLines("-\tx = 1", "+\t\tx = 2")},
		}}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, nil)
		ignoring := query
		ignoring.IgnoreWhitespace = true

		answer, err := fixture.useCase.GetFileChange(context.Background(), ignoring)

		require.NoError(t, err)
		assert.Equal(t, []WordRangeDto{{5, 6}}, answer.Sections[0].Lines[0].ChangedWords)
		fixture.assertExpectations(t)
	})

	t.Run("a file's viewed state comes from its mark", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile(false)).Return(FileDiffDto{File: textFile, Hunks: hunks}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "config.txt", Fingerprint: "abc"}}, nil)
		fixture.proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"config.txt"}).Return(map[string]string{"config.txt": "abc"}, nil)

		answer, err := fixture.useCase.GetFileChange(context.Background(), query)

		require.NoError(t, err)
		assert.True(t, answer.File.Viewed)
	})

	t.Run("Fail: a path outside the worktree never reaches git", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()

		_, err := fixture.useCase.GetFileChange(context.Background(), FileChangeQueryDto{ChangeQueryDto: query.ChangeQueryDto, Path: "../secret"})

		assert.ErrorIs(t, err, ErrPathOutsideWorktree)
		fixture.proxy.AssertNotCalled(t, "ReadFileDiff", mock.Anything, mock.Anything)
	})

	failures := map[string]func(f *useCaseFixture) error{
		"file not changed": func(f *useCaseFixture) error {
			f.proxy.On("ReadFileDiff", mock.Anything, mock.Anything).Return(nil, ErrFileNotChanged)
			return ErrFileNotChanged
		},
		"marks fail": func(f *useCaseFixture) error {
			f.proxy.On("ReadFileDiff", mock.Anything, mock.Anything).Return(FileDiffDto{File: textFile}, nil)
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, errBoom)
			return errBoom
		},
	}
	for name, setup := range failures {
		t.Run("Fail: "+name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			expected := setup(fixture)

			_, err := fixture.useCase.GetFileChange(context.Background(), query)

			assert.ErrorIs(t, err, expected)
		})
	}
}

func TestChangeUseCase_GetUnchangedLines(t *testing.T) {
	var content strings.Builder
	for _, line := range []string{"one", "two", "three", "four"} {
		content.WriteString(line + "\n")
	}
	textFile := ChangedFileDto{Kind: ChangeKindModified, Path: "a.txt"}
	query := UnchangedLinesQueryDto{ChangeQueryDto: ChangeQueryDto{Project: "alpha", WorktreeID: "wt-1"}, Path: "a.txt", FromLine: 2, ToLine: 9}
	gitFile := GitFileQueryDto{GitChangeQueryDto: gitQuery(ChangeRangeAll, false), Path: "a.txt", WithNewContent: true}

	t.Run("the range is clipped to the new content and numbered", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile).Return(FileDiffDto{File: textFile, NewContent: []byte(content.String())}, nil)

		lines, err := fixture.useCase.GetUnchangedLines(context.Background(), query)

		require.NoError(t, err)
		assert.Equal(t, []DiffLineDto{
			{Kind: LineKindUnchanged, OldNumber: 2, NewNumber: 2, Text: "two"},
			{Kind: LineKindUnchanged, OldNumber: 3, NewNumber: 3, Text: "three"},
			{Kind: LineKindUnchanged, OldNumber: 4, NewNumber: 4, Text: "four"},
		}, lines)
	})

	t.Run("a binary file has no lines", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile).Return(FileDiffDto{File: ChangedFileDto{Path: "a.txt", Binary: true}, NewContent: []byte("\x00bin\n")}, nil)

		lines, err := fixture.useCase.GetUnchangedLines(context.Background(), query)

		require.NoError(t, err)
		assert.Equal(t, []DiffLineDto{}, lines)
	})

	t.Run("an unusable range is still refused for a binary file", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile).Return(FileDiffDto{File: ChangedFileDto{Path: "a.txt", Binary: true}}, nil)
		bad := query
		bad.FromLine, bad.ToLine = 10, 5

		_, err := fixture.useCase.GetUnchangedLines(context.Background(), bad)

		assert.ErrorIs(t, err, ErrLineRangeNotValid)
	})

	t.Run("Fail: a range before line 1 is refused", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile).Return(FileDiffDto{File: textFile, NewContent: []byte(content.String())}, nil)
		bad := query
		bad.FromLine = 0

		_, err := fixture.useCase.GetUnchangedLines(context.Background(), bad)

		assert.ErrorIs(t, err, ErrLineRangeNotValid)
	})

	t.Run("Fail: file not changed and bad paths", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.proxy.On("ReadFileDiff", mock.Anything, gitFile).Return(nil, ErrFileNotChanged)
		escaping := query
		escaping.Path = "/etc/hosts"

		_, notChanged := fixture.useCase.GetUnchangedLines(context.Background(), query)
		_, outside := fixture.useCase.GetUnchangedLines(context.Background(), escaping)

		assert.ErrorIs(t, notChanged, ErrFileNotChanged)
		assert.ErrorIs(t, outside, ErrPathOutsideWorktree)
	})
}

func TestChangeUseCase_MarkViewed(t *testing.T) {
	query := ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: "login.go"}
	unmarked := func(fixture *useCaseFixture) {
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "other.go"}}, nil).Maybe()
	}

	t.Run("the mark remembers the folder's fingerprint and the time", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		unmarked(fixture)
		fixture.proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"login.go"}).Return(map[string]string{"login.go": "abc"}, nil)
		fixture.marks.On("Save", mock.Anything, &ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "abc", MarkedAt: fixedNow}).Return(nil)

		err := fixture.useCase.MarkViewed(context.Background(), query)

		require.NoError(t, err)
		fixture.assertExpectations(t)
	})

	t.Run("marking a file that is absent remembers that it is absent", func(t *testing.T) {
		fixture := newUseCaseFixture()
		fixture.resolves()
		unmarked(fixture)
		fixture.proxy.On("Fingerprints", mock.Anything, mock.Anything, mock.Anything).Return(map[string]string{"login.go": "absent"}, nil)
		fixture.marks.On("Save", mock.Anything, &ViewedMark{WorktreeID: "wt-1", Path: "login.go", Fingerprint: "absent", MarkedAt: fixedNow}).Return(nil)

		require.NoError(t, fixture.useCase.MarkViewed(context.Background(), query))

		fixture.assertExpectations(t)
	})

	failures := []struct {
		name          string
		path          string
		setup         func(f *useCaseFixture)
		expectedError error
	}{
		{name: "path outside the worktree", path: "../secret.txt", setup: func(*useCaseFixture) {}, expectedError: ErrPathOutsideWorktree},
		{name: "absolute path", path: "/etc/hosts", setup: func(*useCaseFixture) {}, expectedError: ErrPathOutsideWorktree},
		{name: "fingerprint fails", path: "login.go", expectedError: errBoom, setup: func(f *useCaseFixture) {
			f.proxy.On("Fingerprints", mock.Anything, mock.Anything, mock.Anything).Return(nil, errBoom)
		}},
		{name: "marks cannot be read", path: "login.go", expectedError: errBoom, setup: func(f *useCaseFixture) {
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(nil, errBoom).Once()
		}},
		{name: "store fails", path: "login.go", expectedError: errBoom, setup: func(f *useCaseFixture) {
			f.proxy.On("Fingerprints", mock.Anything, mock.Anything, mock.Anything).Return(map[string]string{"login.go": "abc"}, nil)
			f.marks.On("Save", mock.Anything, mock.Anything).Return(errBoom)
		}},
	}
	for _, tt := range failures {
		t.Run("Fail: "+tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			tt.setup(fixture)
			unmarked(fixture)

			err := fixture.useCase.MarkViewed(context.Background(), ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: tt.path})

			assert.ErrorIs(t, err, tt.expectedError)
		})
	}
}

func TestChangeUseCase_UnmarkViewed(t *testing.T) {
	tests := []struct {
		name          string
		path          string
		setup         func(f *useCaseFixture)
		expectedError error
	}{
		{name: "Success: the mark is deleted", path: "login.go", setup: func(f *useCaseFixture) {
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "login.go"}}, nil)
			f.marks.On("Delete", mock.Anything, "wt-1", "login.go").Return(nil)
		}},
		{name: "Success: a file without a mark stays as it is", path: "login.go", setup: func(f *useCaseFixture) {
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{}, nil)
		}},
		{name: "Fail: path outside the worktree", path: "../x", setup: func(*useCaseFixture) {}, expectedError: ErrPathOutsideWorktree},
		{name: "Fail: store fails", path: "login.go", expectedError: errBoom, setup: func(f *useCaseFixture) {
			f.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "login.go"}}, nil)
			f.marks.On("Delete", mock.Anything, "wt-1", "login.go").Return(errBoom)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			tt.setup(fixture)

			err := fixture.useCase.UnmarkViewed(context.Background(), ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: tt.path})

			assert.ErrorIs(t, err, tt.expectedError)
			fixture.marks.AssertExpectations(t)
		})
	}
}

func TestChangeUseCase_MarksOfAnAgent(t *testing.T) {
	const checkout = "/repo/.worktrees/wt-1"
	byLead := ViewedMark{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "old", AgentID: "l", AgentName: "lead"}
	byDeveloper := ViewedMark{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "old"}
	tests := []struct {
		name          string
		held          []ViewedMark
		caller        string
		withdraw      bool
		expectedSaved *ViewedMark
		deleted       bool
		expectedError error
	}{
		{name: "Success: an agent marks a file under its name", held: []ViewedMark{{WorktreeID: "wt-1", Path: "z.go"}}, caller: "c", expectedSaved: &ViewedMark{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "now", MarkedAt: fixedNow, AgentID: "c", AgentName: "coder"}},
		{name: "Success: an agent takes over another agent's mark", held: []ViewedMark{byLead}, caller: "c", expectedSaved: &ViewedMark{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "now", MarkedAt: fixedNow, AgentID: "c", AgentName: "coder"}},
		{name: "Success: the Developer takes over an agent's mark", held: []ViewedMark{byLead}, expectedSaved: &ViewedMark{WorktreeID: "wt-1", Path: "a.go", Fingerprint: "now", MarkedAt: fixedNow}},
		{name: "Success: the Developer's mark stays when an agent marks the file", held: []ViewedMark{byDeveloper}, caller: "c"},
		{name: "Success: an agent withdraws an agent's mark", held: []ViewedMark{byLead}, caller: "c", withdraw: true, deleted: true},
		{name: "Fail: an agent withdraws the Developer's mark", held: []ViewedMark{byDeveloper}, caller: "c", withdraw: true, expectedError: ErrMarkedByDeveloper},
		{name: "Fail: an agent nobody knows", caller: "ghost", expectedError: agent.ErrAgentNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newUseCaseFixture()
			fixture.resolves()
			fixture.agents.On("Get", mock.Anything, "c").Return(agent.AgentDto{ID: "c", Name: "coder"}, nil)
			fixture.agents.On("Get", mock.Anything, "ghost").Return(nil, agent.ErrAgentNotFound)
			fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return(tt.held, nil)
			fixture.proxy.On("Fingerprints", mock.Anything, checkout, []string{"a.go"}).Return(map[string]string{"a.go": "now"}, nil)
			fixture.marks.On("Save", mock.Anything, mock.Anything).Return(nil)
			fixture.marks.On("Delete", mock.Anything, "wt-1", "a.go").Return(nil)
			change := fixture.useCase.MarkViewed
			if tt.withdraw {
				change = fixture.useCase.UnmarkViewed
			}

			err := change(context.Background(), ViewedMarkQueryDto{Project: "alpha", WorktreeID: "wt-1", Path: "a.go", CallerAgentID: tt.caller})

			require.ErrorIs(t, err, tt.expectedError)
			if tt.expectedSaved != nil {
				fixture.marks.AssertCalled(t, "Save", mock.Anything, tt.expectedSaved)
			} else {
				fixture.marks.AssertNotCalled(t, "Save", mock.Anything, mock.Anything)
			}
			if !tt.deleted {
				fixture.marks.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything, mock.Anything)
			} else {
				fixture.marks.AssertCalled(t, "Delete", mock.Anything, "wt-1", "a.go")
			}
		})
	}
}

func TestChangeUseCase_OnlyAnAgentMayLeaveTheProjectOut(t *testing.T) {
	for caller, expectedError := range map[string]error{"l": nil, "": project.ErrProjectNotFound} {
		fixture := newUseCaseFixture()
		fixture.resolves()
		fixture.projects.On("Get", mock.Anything, "").Return(project.ProjectDto{}, project.ErrProjectNotFound)
		fixture.proxy.On("ListChangedFiles", mock.Anything, gitQuery(ChangeRangeAll, false)).Return([]ChangedFileDto{}, nil)
		fixture.marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{}, nil)

		_, err := fixture.useCase.ListChanges(context.Background(), ChangeQueryDto{WorktreeID: "wt-1", CallerAgentID: caller})

		assert.ErrorIs(t, err, expectedError, "caller %q", caller)
	}
}
