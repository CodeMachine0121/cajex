package change

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/change/v1/changev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

func TestRegister_ServesChangeService(t *testing.T) {
	projects, worktrees, proxy, marks := new(MockProjectReader), new(MockWorktreeReader), new(MockWorktreeProxy), new(MockViewedMarkRepository)
	projects.On("Get", mock.Anything, "alpha").Return(project.ProjectDto{ProjectID: "p-1", RootPath: "/repo"}, nil)
	projects.On("Get", mock.Anything, "nobody").Return(nil, project.ErrProjectNotFound)
	worktrees.On("Get", mock.Anything, "wt-1").Return(worktree.WorktreeDto{WorktreeID: "wt-1", ProjectID: "p-1", RepositoryPath: "/repo", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}, nil)
	proxy.On("PathExists", mock.Anything, "/repo/.worktrees/wt-1").Return(true)
	oldSize, newSize := int64(12400), int64(13100)
	proxy.On("ListChangedFiles", mock.Anything, GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: ChangeRangeUncommitted}).Return([]ChangedFileDto{
		{Kind: ChangeKindRenamed, Path: "card.css", OldPath: "old.css", AddedLines: 2, RemovedLines: 1, AddedLinesIgnoringWhitespace: 2, RemovedLinesIgnoringWhitespace: 1},
		{Kind: ChangeKindModified, Path: "logo.png", Binary: true, OldSize: &oldSize, NewSize: &newSize},
	}, nil)
	proxy.On("ListChangedFiles", mock.Anything, GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: ChangeRangeAll}).Return(nil, nil)
	proxy.On("ReadFileDiff", mock.Anything, GitFileQueryDto{GitChangeQueryDto: GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: ChangeRangeCommitted}, Path: "config.txt"}).Return(FileDiffDto{
		File:  ChangedFileDto{Kind: ChangeKindModified, Path: "config.txt", AddedLines: 1, RemovedLines: 1, AddedLinesIgnoringWhitespace: 1, RemovedLinesIgnoringWhitespace: 1},
		Hunks: []DiffHunkDto{{OldStart: 15, OldCount: 1, NewStart: 15, NewCount: 1, Lines: hunkLines("-timeout = 30", "+timeout = 60")}},
	}, nil)
	proxy.On("ReadFileDiff", mock.Anything, GitFileQueryDto{GitChangeQueryDto: GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: ChangeRangeAll}, Path: "a.txt", WithNewContent: true}).Return(FileDiffDto{
		File: ChangedFileDto{Kind: ChangeKindModified, Path: "a.txt"}, NewContent: []byte("one\ntwo\n"),
	}, nil)
	proxy.On("ReadFileDiff", mock.Anything, GitFileQueryDto{GitChangeQueryDto: GitChangeQueryDto{CheckoutPath: "/repo/.worktrees/wt-1", BaseBranch: "main", Range: ChangeRangeAll}, Path: "other.txt"}).Return(nil, ErrFileNotChanged)
	marks.On("ListByWorktree", mock.Anything, "wt-1").Return([]ViewedMark{{WorktreeID: "wt-1", Path: "card.css", Fingerprint: "abc"}}, nil)
	proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"card.css"}).Return(map[string]string{"card.css": "abc"}, nil)
	proxy.On("Fingerprints", mock.Anything, "/repo/.worktrees/wt-1", []string{"login.go"}).Return(map[string]string{"login.go": "def"}, nil)
	marks.On("Save", mock.Anything, mock.MatchedBy(func(mark *ViewedMark) bool { return mark.Path == "login.go" && mark.Fingerprint == "def" })).Return(nil)
	marks.On("Delete", mock.Anything, "wt-1", "login.go").Return(nil)

	mux := http.NewServeMux()
	Register(mux, Deps{ProjectReader: projects, WorktreeReader: worktrees, WorktreeProxy: proxy, ViewedMarkRepository: marks})
	server := httptest.NewServer(asDeveloper(mux))
	defer server.Close()
	client := changev1connect.NewChangeServiceClient(server.Client(), server.URL)
	ctx := context.Background()

	t.Run("list answers files, flags and totals", func(t *testing.T) {
		response, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
			Project: "alpha", WorktreeId: "wt-1", Range: changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED,
		}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetFiles(), 2)
		renamed, binary := response.Msg.GetFiles()[0], response.Msg.GetFiles()[1]
		assert.Equal(t, changev1.ChangeKind_CHANGE_KIND_RENAMED, renamed.GetKind())
		assert.Equal(t, "old.css", renamed.GetOldPath())
		assert.Equal(t, int32(2), renamed.GetAddedLines())
		assert.True(t, renamed.GetViewed())
		assert.True(t, binary.GetBinary())
		assert.Equal(t, int64(12400), binary.GetOldSize())
		assert.Equal(t, int64(13100), binary.GetNewSize())
		assert.Equal(t, int32(2), response.Msg.GetFileCount())
		assert.Equal(t, int32(2), response.Msg.GetAddedLines())
		assert.Equal(t, int32(1), response.Msg.GetRemovedLines())
		assert.Equal(t, int32(1), response.Msg.GetViewedCount())
		assert.Equal(t, int32(0), response.Msg.GetLinesLeft())
	})
	t.Run("an unspecified range means all", func(t *testing.T) {
		response, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{Project: "alpha", WorktreeId: "wt-1"}))

		require.NoError(t, err)
		assert.Empty(t, response.Msg.GetFiles())
	})
	t.Run("a size absent on the wire stays absent", func(t *testing.T) {
		response, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{
			Project: "alpha", WorktreeId: "wt-1", Range: changev1.ChangeRange_CHANGE_RANGE_UNCOMMITTED,
		}))

		require.NoError(t, err)
		assert.Nil(t, response.Msg.GetFiles()[0].OldSize)
		assert.Nil(t, response.Msg.GetFiles()[0].NewSize)
	})
	t.Run("list maps unknown project to not found", func(t *testing.T) {
		_, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{Project: "nobody", WorktreeId: "wt-1"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
		assert.Equal(t, "project not found", connectMessage(t, err))
	})
	t.Run("open a file answers its sections with words", func(t *testing.T) {
		response, err := client.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{
			Project: "alpha", WorktreeId: "wt-1", Path: "config.txt", Range: changev1.ChangeRange_CHANGE_RANGE_COMMITTED,
		}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetSections(), 1)
		section := response.Msg.GetSections()[0]
		assert.Equal(t, []int32{15, 1, 15, 1}, []int32{section.GetOldStart(), section.GetOldCount(), section.GetNewStart(), section.GetNewCount()})
		require.Len(t, section.GetLines(), 2)
		removed, added := section.GetLines()[0], section.GetLines()[1]
		assert.Equal(t, changev1.LineKind_LINE_KIND_REMOVED, removed.GetKind())
		assert.Equal(t, int32(15), removed.GetOldNumber())
		assert.Equal(t, int32(0), removed.GetNewNumber())
		assert.Equal(t, "timeout = 30", removed.GetText())
		assert.Equal(t, int32(10), removed.GetChangedWords()[0].GetStart())
		assert.Equal(t, int32(12), removed.GetChangedWords()[0].GetEnd())
		assert.Equal(t, changev1.LineKind_LINE_KIND_ADDED, added.GetKind())
		assert.Equal(t, int32(15), added.GetNewNumber())
		assert.False(t, response.Msg.GetLinesWithheld())
	})
	t.Run("open a file the range did not change is not found", func(t *testing.T) {
		_, err := client.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{Project: "alpha", WorktreeId: "wt-1", Path: "other.txt"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
		assert.Equal(t, "file not changed", connectMessage(t, err))
	})
	t.Run("unchanged lines answer both numbers", func(t *testing.T) {
		response, err := client.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
			Project: "alpha", WorktreeId: "wt-1", Path: "a.txt", FromLine: 2, ToLine: 5,
		}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetLines(), 1)
		line := response.Msg.GetLines()[0]
		assert.Equal(t, changev1.LineKind_LINE_KIND_UNCHANGED, line.GetKind())
		assert.Equal(t, []int32{2, 2}, []int32{line.GetOldNumber(), line.GetNewNumber()})
		assert.Equal(t, "two", line.GetText())
	})
	t.Run("an unusable line range is invalid argument", func(t *testing.T) {
		_, err := client.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{
			Project: "alpha", WorktreeId: "wt-1", Path: "a.txt", FromLine: 10, ToLine: 5,
		}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, "line range is not valid", connectMessage(t, err))
	})
	t.Run("mark and unmark answer empty successes", func(t *testing.T) {
		_, markErr := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{Project: "alpha", WorktreeId: "wt-1", Path: "login.go"}))
		_, unmarkErr := client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{Project: "alpha", WorktreeId: "wt-1", Path: "login.go"}))

		assert.NoError(t, markErr)
		assert.NoError(t, unmarkErr)
	})
	t.Run("a path outside the worktree cannot be marked or unmarked", func(t *testing.T) {
		_, markErr := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{Project: "alpha", WorktreeId: "wt-1", Path: "../secret.txt"}))
		_, unmarkErr := client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{Project: "alpha", WorktreeId: "wt-1", Path: "/etc/hosts"}))

		for _, err := range []error{markErr, unmarkErr} {
			assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
			assert.Equal(t, "path is not inside the worktree", connectMessage(t, err))
		}
	})
}

// asDeveloper serves next as the authorization guard does for the Developer's calls.
func asDeveloper(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		developer := authorization.CallerVo{Kind: authorization.CallerKindDeveloper, Source: authorization.CallerSourceDeveloper}
		next.ServeHTTP(writer, request.WithContext(authorization.ContextWithCaller(request.Context(), developer)))
	})
}

// asRootAgent serves next as the authorization guard does for Root Agent r let through to a Subtree Action: r spawned
// h, whose worktree wt-h was cut for it; s is another Root Agent, whose worktree wt-s was cut for it.
func asRootAgent(next http.Handler) http.Handler {
	tree, cuts, merges := new(authorization.MockAgentTreeReader), new(authorization.MockWorktreeCutReader), new(authorization.MockMergeTargetReader)
	tree.On("ProjectAgentsOf", mock.Anything, "r").Return([]authorization.AgentNodeVo{
		{AgentID: "r", ProjectID: "p1"}, {AgentID: "h", ParentAgentID: "r", ProjectID: "p1"}, {AgentID: "s", ProjectID: "p1"},
	}, nil)
	tree.On("LiveAgentIDsWorkingIn", mock.Anything, mock.Anything).Return([]string{}, nil)
	cuts.On("WorktreeCutFor", mock.Anything, "wt-h").Return(authorization.CutWorktreeVo{AgentID: "h", CheckoutPath: "/repo/.worktrees/wt-h"}, true, nil)
	cuts.On("WorktreeCutFor", mock.Anything, "wt-s").Return(authorization.CutWorktreeVo{AgentID: "s", CheckoutPath: "/repo/.worktrees/wt-s"}, true, nil)
	reach := authorization.NewReachUseCase(tree, cuts, merges)
	caller := authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: "r", Source: authorization.CallerSourceAgentWork}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := authorization.ContextWithReach(authorization.ContextWithCaller(request.Context(), caller), reach)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func TestHandler_AnAgentLooksOnlyAtWorktreesOfItsAgentSubtree(t *testing.T) {
	ctx := context.Background()
	calls := []struct {
		name string
		call func(client changev1connect.ChangeServiceClient, worktreeID string) error
	}{
		{name: "list changes", call: func(client changev1connect.ChangeServiceClient, worktreeID string) error {
			_, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{Project: "shop", WorktreeId: worktreeID}))
			return err
		}},
		{name: "read a file's change", call: func(client changev1connect.ChangeServiceClient, worktreeID string) error {
			_, err := client.GetFileChange(ctx, connect.NewRequest(&changev1.GetFileChangeRequest{Project: "shop", WorktreeId: worktreeID, Path: "a.txt"}))
			return err
		}},
		{name: "read unchanged lines", call: func(client changev1connect.ChangeServiceClient, worktreeID string) error {
			_, err := client.GetUnchangedLines(ctx, connect.NewRequest(&changev1.GetUnchangedLinesRequest{Project: "shop", WorktreeId: worktreeID, Path: "a.txt", FromLine: 1, ToLine: 2}))
			return err
		}},
		{name: "mark viewed", call: func(client changev1connect.ChangeServiceClient, worktreeID string) error {
			_, err := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{Project: "shop", WorktreeId: worktreeID, Path: "a.txt"}))
			return err
		}},
		{name: "unmark viewed", call: func(client changev1connect.ChangeServiceClient, worktreeID string) error {
			_, err := client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{Project: "shop", WorktreeId: worktreeID, Path: "a.txt"}))
			return err
		}},
	}
	for _, tt := range calls {
		t.Run(tt.name, func(t *testing.T) {
			projects := new(MockProjectReader)
			projects.On("Get", mock.Anything, "shop").Return(nil, project.ErrProjectNotFound)
			mux := http.NewServeMux()
			Register(mux, Deps{ProjectReader: projects, WorktreeReader: new(MockWorktreeReader), WorktreeProxy: new(MockWorktreeProxy), ViewedMarkRepository: new(MockViewedMarkRepository)})
			server := httptest.NewServer(asRootAgent(mux))
			defer server.Close()
			client := changev1connect.NewChangeServiceClient(server.Client(), server.URL)

			refused := tt.call(client, "wt-s")
			projects.AssertNotCalled(t, "Get", mock.Anything, mock.Anything)
			reached := tt.call(client, "wt-h")

			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(refused), "a sibling's worktree is refused")
			assert.Equal(t, connect.CodeNotFound, connect.CodeOf(reached), "a Sub-agent's worktree reaches the use case")
		})
	}
}

func TestHandler_AnAgentMarksUnderItsName(t *testing.T) {
	ctx := context.Background()
	worktrees, agents, proxy, marks := new(MockWorktreeReader), new(MockAgentReader), new(MockWorktreeProxy), new(MockViewedMarkRepository)
	worktrees.On("Get", mock.Anything, "wt-h").Return(worktree.WorktreeDto{WorktreeID: "wt-h", ProjectID: "p1", CheckoutPath: "/w"}, nil)
	agents.On("Get", mock.Anything, "r").Return(agent.AgentDto{ID: "r", Name: "lead"}, nil)
	proxy.On("PathExists", mock.Anything, "/w").Return(true)
	proxy.On("Fingerprints", mock.Anything, "/w", []string{"a.go"}).Return(map[string]string{"a.go": "now"}, nil)
	proxy.On("ListChangedFiles", mock.Anything, mock.Anything).Return([]ChangedFileDto{{Path: "a.go", Kind: ChangeKindAdded, AddedLines: 10}}, nil)
	marks.On("ListByWorktree", mock.Anything, "wt-h").Return([]ViewedMark{}, nil).Once()
	marks.On("Save", mock.Anything, mock.MatchedBy(func(mark *ViewedMark) bool { return mark.AgentID == "r" && mark.AgentName == "lead" })).Return(nil).Once()
	marks.On("ListByWorktree", mock.Anything, "wt-h").Return([]ViewedMark{{WorktreeID: "wt-h", Path: "a.go", Fingerprint: "now", AgentID: "r", AgentName: "lead"}}, nil).Once()
	marks.On("ListByWorktree", mock.Anything, "wt-h").Return([]ViewedMark{{WorktreeID: "wt-h", Path: "a.go", Fingerprint: "now"}}, nil)
	mux := http.NewServeMux()
	Register(mux, Deps{ProjectReader: new(MockProjectReader), WorktreeReader: worktrees, AgentReader: agents, WorktreeProxy: proxy, ViewedMarkRepository: marks})
	server := httptest.NewServer(asRootAgent(mux))
	defer server.Close()
	client := changev1connect.NewChangeServiceClient(server.Client(), server.URL)

	_, err := client.MarkViewed(ctx, connect.NewRequest(&changev1.MarkViewedRequest{WorktreeId: "wt-h", Path: "a.go"}))
	require.NoError(t, err)
	listed, err := client.ListChanges(ctx, connect.NewRequest(&changev1.ListChangesRequest{WorktreeId: "wt-h"}))
	require.NoError(t, err)
	assert.Equal(t, "lead", listed.Msg.GetFiles()[0].GetViewedByAgent())
	assert.False(t, listed.Msg.GetFiles()[0].GetViewed())
	_, err = client.UnmarkViewed(ctx, connect.NewRequest(&changev1.UnmarkViewedRequest{WorktreeId: "wt-h", Path: "a.go"}))

	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.Equal(t, "a.go was marked by the Developer", connectMessage(t, err))
	marks.AssertExpectations(t)
}

// connectMessage is the message of the Connect error err is, or wraps.
func connectMessage(t *testing.T, err error) string {
	t.Helper()
	var connectError *connect.Error
	require.ErrorAs(t, err, &connectError)
	return connectError.Message()
}
