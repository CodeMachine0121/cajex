package client

import (
	"context"
	"errors"
	"math"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/internal/utilities/rpcerror"
	"github.com/CodeMachine0121/cajex/tui/review"
)

type mockChangeClient struct {
	mock.Mock
	changev1connect.ChangeServiceClient
}

func (m *mockChangeClient) ListChanges(ctx context.Context, request *connect.Request[changev1.ListChangesRequest]) (*connect.Response[changev1.ListChangesResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[changev1.ListChangesResponse])
	return response, args.Error(1)
}

func (m *mockChangeClient) GetFileChange(ctx context.Context, request *connect.Request[changev1.GetFileChangeRequest]) (*connect.Response[changev1.GetFileChangeResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[changev1.GetFileChangeResponse])
	return response, args.Error(1)
}

func (m *mockChangeClient) GetUnchangedLines(ctx context.Context, request *connect.Request[changev1.GetUnchangedLinesRequest]) (*connect.Response[changev1.GetUnchangedLinesResponse], error) {
	args := m.Called(ctx, request.Msg)
	response, _ := args.Get(0).(*connect.Response[changev1.GetUnchangedLinesResponse])
	return response, args.Error(1)
}

func (m *mockChangeClient) MarkViewed(ctx context.Context, request *connect.Request[changev1.MarkViewedRequest]) (*connect.Response[changev1.MarkViewedResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetProject(), request.Msg.GetWorktreeId(), request.Msg.GetPath()).Error(0)
}

func (m *mockChangeClient) UnmarkViewed(ctx context.Context, request *connect.Request[changev1.UnmarkViewedRequest]) (*connect.Response[changev1.UnmarkViewedResponse], error) {
	return nil, m.Called(ctx, request.Msg.GetProject(), request.Msg.GetWorktreeId(), request.Msg.GetPath()).Error(0)
}

func newChangeProxy() (*DaemonProxy, *mockChangeClient) {
	client := new(mockChangeClient)
	return &DaemonProxy{changes: client}, client
}

func TestDaemonProxy_ListChanges(t *testing.T) {
	t.Run("The Daemon's list becomes the DTOs, with sizes only where the Daemon sent them", func(t *testing.T) {
		proxy, client := newChangeProxy()
		oldSize, newSize := int64(12698), int64(13414)
		client.On("ListChanges", mock.Anything, mock.MatchedBy(func(request *changev1.ListChangesRequest) bool {
			return request.GetProject() == "p1" && request.GetWorktreeId() == "wt" && request.GetRange() == changev1.ChangeRange_CHANGE_RANGE_COMMITTED && request.GetIgnoreWhitespace()
		})).Return(connect.NewResponse(&changev1.ListChangesResponse{
			Files: []*changev1.ChangedFile{
				{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_RENAMED, OldPath: "b.go", AddedLines: 3, RemovedLines: 1, WhitespaceOnly: true, Large: true, Viewed: true, ChangedSinceViewed: true},
				{Path: "logo.png", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, Binary: true, OldSize: &oldSize, NewSize: &newSize},
			},
			FileCount: 2, AddedLines: 3, RemovedLines: 1, ViewedCount: 1, LinesLeft: 4,
		}), nil)

		list, err := proxy.ListChanges(context.Background(), review.ChangeQueryDto{ProjectID: "p1", WorktreeID: "wt", Range: review.ChangeRangeCommitted, IgnoreWhitespace: true})

		require.NoError(t, err)
		assert.Equal(t, review.ChangeListDto{
			Files: []review.ChangedFileDto{
				{Path: "a.go", OldPath: "b.go", Kind: review.ChangeKindRenamed, AddedLines: 3, RemovedLines: 1, WhitespaceOnly: true, Large: true, Viewed: true, ChangedSinceViewed: true},
				{Path: "logo.png", Kind: review.ChangeKindModified, Binary: true, OldSize: &oldSize, NewSize: &newSize},
			},
			FileCount: 2, AddedLines: 3, RemovedLines: 1, ViewedCount: 1, LinesLeft: 4,
		}, list)
	})
	t.Run("Every Range is sent as its own", func(t *testing.T) {
		tests := []struct {
			name     string
			given    review.ChangeRangeVo
			expected changev1.ChangeRange
		}{
			{"All", review.ChangeRangeAll, changev1.ChangeRange_CHANGE_RANGE_ALL},
			{"Committed", review.ChangeRangeCommitted, changev1.ChangeRange_CHANGE_RANGE_COMMITTED},
			{"Uncommitted", review.ChangeRangeUncommitted, changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				proxy, client := newChangeProxy()
				client.On("ListChanges", mock.Anything, mock.MatchedBy(func(request *changev1.ListChangesRequest) bool { return request.GetRange() == tt.expected })).Return(connect.NewResponse(&changev1.ListChangesResponse{}), nil)

				_, err := proxy.ListChanges(context.Background(), review.ChangeQueryDto{Range: tt.given})

				assert.NoError(t, err)
			})
		}
	})
	t.Run("A refusal keeps only the Daemon's reason and a lost Daemon is recognised", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("ListChanges", mock.Anything, mock.Anything).Return(nil, connect.NewError(connect.CodeNotFound, errors.New("worktree not found"))).Once()
		_, refused := proxy.ListChanges(context.Background(), review.ChangeQueryDto{})
		client.On("ListChanges", mock.Anything, mock.Anything).Return(nil, connect.NewError(connect.CodeUnavailable, errors.New("down"))).Once()
		_, lost := proxy.ListChanges(context.Background(), review.ChangeQueryDto{})

		assert.EqualError(t, refused, "worktree not found")
		assert.ErrorIs(t, lost, rpcerror.ErrUnreachable)
	})
}

func TestDaemonProxy_FileChange(t *testing.T) {
	t.Run("Sections, lines and Changed Words become DTOs", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("GetFileChange", mock.Anything, mock.MatchedBy(func(request *changev1.GetFileChangeRequest) bool {
			return request.GetPath() == "a.go" && request.GetIncludeLarge() && request.GetRange() == changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED && request.GetProject() == "p1"
		})).Return(connect.NewResponse(&changev1.GetFileChangeResponse{
			File: &changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_ADDED},
			Sections: []*changev1.ChangedSection{{OldStart: 1, OldCount: 2, NewStart: 3, NewCount: 4, Lines: []*changev1.DiffLine{
				{Kind: changev1.LineKind_LINE_KIND_REMOVED, OldNumber: 5, Text: "old"},
				{Kind: changev1.LineKind_LINE_KIND_ADDED, NewNumber: 5, Text: "new", ChangedWords: []*changev1.WordRange{{Start: 0, End: 3}}, NoFinalNewline: true},
				{Kind: changev1.LineKind_LINE_KIND_UNCHANGED, OldNumber: 6, NewNumber: 6, Text: "same"},
			}}},
			LinesWithheld: true,
		}), nil)

		change, err := proxy.GetFileChange(context.Background(), review.FileChangeQueryDto{ChangeQueryDto: review.ChangeQueryDto{ProjectID: "p1", Range: review.ChangeRangeUncommitted}, Path: "a.go", IncludeLarge: true})

		require.NoError(t, err)
		assert.Equal(t, review.FileChangeDto{
			File: review.ChangedFileDto{Path: "a.go", Kind: review.ChangeKindAdded}, LinesWithheld: true,
			Sections: []review.ChangedSectionDto{{OldStart: 1, OldCount: 2, NewStart: 3, NewCount: 4, Lines: []review.DiffLineDto{
				{Kind: review.LineRemoved, OldNumber: 5, Text: "old"},
				{Kind: review.LineAdded, NewNumber: 5, Text: "new", ChangedWords: []review.WordRangeDto{{Start: 0, End: 3}}, NoFinalNewline: true},
				{Kind: review.LineUnchanged, OldNumber: 6, NewNumber: 6, Text: "same"},
			}}},
		}, change)
	})
	t.Run("A failure is translated", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("GetFileChange", mock.Anything, mock.Anything).Return(nil, connect.NewError(connect.CodeNotFound, errors.New("no such file")))

		_, err := proxy.GetFileChange(context.Background(), review.FileChangeQueryDto{})

		assert.EqualError(t, err, "no such file")
	})
}

func TestDaemonProxy_NewVersion(t *testing.T) {
	t.Run("The whole new version is one request from line 1 to the end", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("GetUnchangedLines", mock.Anything, mock.MatchedBy(func(request *changev1.GetUnchangedLinesRequest) bool {
			return request.GetFromLine() == 1 && request.GetToLine() == math.MaxInt32 && request.GetPath() == "a.go" && request.GetWorktreeId() == "wt"
		})).Return(connect.NewResponse(&changev1.GetUnchangedLinesResponse{Lines: []*changev1.DiffLine{
			{Kind: changev1.LineKind_LINE_KIND_UNCHANGED, OldNumber: 1, NewNumber: 1, Text: "x"},
		}}), nil)

		lines, err := proxy.GetNewVersion(context.Background(), review.FileChangeQueryDto{ChangeQueryDto: review.ChangeQueryDto{WorktreeID: "wt"}, Path: "a.go"})

		require.NoError(t, err)
		assert.Equal(t, []review.DiffLineDto{{Kind: review.LineUnchanged, OldNumber: 1, NewNumber: 1, Text: "x"}}, lines)
	})
	t.Run("A failure is translated", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("GetUnchangedLines", mock.Anything, mock.Anything).Return(nil, connect.NewError(connect.CodeUnavailable, errors.New("down")))

		_, err := proxy.GetNewVersion(context.Background(), review.FileChangeQueryDto{})

		assert.ErrorIs(t, err, rpcerror.ErrUnreachable)
	})
}

func TestDaemonProxy_ViewedMarks(t *testing.T) {
	query := review.ViewedQueryDto{ProjectID: "p1", WorktreeID: "wt", Path: "a.go"}
	t.Run("Marking and unmarking send the file", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("MarkViewed", mock.Anything, "p1", "wt", "a.go").Return(nil)
		client.On("UnmarkViewed", mock.Anything, "p1", "wt", "a.go").Return(nil)

		assert.NoError(t, proxy.MarkViewed(context.Background(), query))
		assert.NoError(t, proxy.UnmarkViewed(context.Background(), query))
		client.AssertExpectations(t)
	})
	t.Run("A refusal keeps only the reason", func(t *testing.T) {
		proxy, client := newChangeProxy()
		client.On("MarkViewed", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(connect.NewError(connect.CodeNotFound, errors.New("file is not changed")))
		client.On("UnmarkViewed", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(connect.NewError(connect.CodeNotFound, errors.New("file is not changed")))

		assert.EqualError(t, proxy.MarkViewed(context.Background(), query), "file is not changed")
		assert.EqualError(t, proxy.UnmarkViewed(context.Background(), query), "file is not changed")
	})
}
