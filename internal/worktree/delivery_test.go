package worktree

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

func TestRegister_ServesWorktreeService(t *testing.T) {
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
	proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
	proxy.On("BranchExists", mock.Anything, "/repo", "cajex/alice").Return(false, nil)
	proxy.On("ReadExcludeList", mock.Anything, "/repo").Return(".worktrees/\n", nil)
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{{ID: "wt-1", OwnerName: "Alice", Branch: "cajex/alice"}}, nil)
	repository.On("FindByID", mock.Anything, "wt-missing").Return(nil, ErrWorktreeNotFound)
	repository.On("FindByID", mock.Anything, "wt-1").Return(&Worktree{ID: "wt-1", RepositoryPath: "/repo", CheckoutPath: "/repo/.worktrees/wt-1", Branch: "cajex/alice"}, nil)
	proxy.On("RemoveWorktree", mock.Anything, "/repo", "/repo/.worktrees/wt-1").Return(nil)
	proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)

	mux := http.NewServeMux()
	useCase := Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: proxy, AgentPresenceReader: nobodyWorking()})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)
	ctx := context.Background()

	assert.NotNil(t, useCase)

	t.Run("create answers the new worktree", func(t *testing.T) {
		response, err := client.CreateWorktree(ctx, connect.NewRequest(&worktreev1.CreateWorktreeRequest{RepositoryPath: "/repo", OwnerName: "Alice"}))

		require.NoError(t, err)
		assert.Equal(t, "cajex/alice", response.Msg.GetWorktree().GetBranch())
		assert.Equal(t, "main", response.Msg.GetWorktree().GetBaseBranch())
	})
	t.Run("create maps a refusal to its Connect code and message", func(t *testing.T) {
		_, err := client.CreateWorktree(ctx, connect.NewRequest(&worktreev1.CreateWorktreeRequest{RepositoryPath: "/repo", OwnerName: "!!"}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, "owner name is not usable", err.(*connect.Error).Message())
	})
	t.Run("list answers the repository's worktrees", func(t *testing.T) {
		response, err := client.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: "/repo"}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetWorktrees(), 1)
		assert.Equal(t, "wt-1", response.Msg.GetWorktrees()[0].GetWorktreeId())
		assert.Equal(t, "Alice", response.Msg.GetWorktrees()[0].GetOwnerName())
	})
	t.Run("list maps a refusal", func(t *testing.T) {
		_, err := client.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: "relative"}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	})
	t.Run("remove answers an empty success", func(t *testing.T) {
		_, err := client.RemoveWorktree(ctx, connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: "wt-1", Force: true}))

		assert.NoError(t, err)
	})
	t.Run("remove maps an unknown identifier to not found", func(t *testing.T) {
		_, err := client.RemoveWorktree(ctx, connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: "wt-missing"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})
}

func TestHandler_MergeAndDiff(t *testing.T) {
	record := &Worktree{ID: "wt-1", RepositoryPath: "/repo", OwnerName: "Alice", Branch: "cajex/alice", BaseBranch: "main", CheckoutPath: "/repo/.worktrees/wt-1"}
	repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	repository.On("FindByID", mock.Anything, "wt-missing").Return(nil, ErrWorktreeNotFound)
	proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
	proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(false, nil)
	proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
	proxy.On("MergeTree", mock.Anything, "/repo", "tip", "cajex/alice").Return(NewMergeTreeVo("t", []string{"shared.txt"}), nil).Once()
	proxy.On("MergeTree", mock.Anything, "/repo", "tip", "cajex/alice").Return(NewMergeTreeVo("new-tree", nil), nil)
	proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(NewBranchTipVo("tip", "tip-tree"), nil)
	proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
	proxy.On("CommitTree", mock.Anything, mock.Anything).Return("new-commit", nil)
	proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "new-commit", "tip").Return(nil)
	proxy.On("DiffStat", mock.Anything, "/repo", "main", "cajex/alice").Return([]FileChangeDto{{Path: "a.txt", AddedLines: 3}, {Path: "blob", Binary: true}}, nil)

	mux := http.NewServeMux()
	Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: proxy, AgentPresenceReader: nobodyWorking()})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)
	ctx := context.Background()

	t.Run("a conflict is an answer that lists the files", func(t *testing.T) {
		response, err := client.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-1"}))

		require.NoError(t, err)
		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, response.Msg.GetOutcome())
		assert.Equal(t, []string{"shared.txt"}, response.Msg.GetConflictingPaths())
		assert.Empty(t, response.Msg.GetMergedCommit())
	})
	t.Run("a merge answers the merged change", func(t *testing.T) {
		response, err := client.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-1", Message: "m"}))

		require.NoError(t, err)
		assert.Equal(t, worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, response.Msg.GetOutcome())
		assert.Equal(t, "main", response.Msg.GetBaseBranch())
		assert.Equal(t, "new-commit", response.Msg.GetMergedCommit())
		assert.False(t, response.Msg.GetRemoved())
	})
	t.Run("a merge of an unknown worktree is not found", func(t *testing.T) {
		_, err := client.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-missing"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})
	t.Run("a refusal is a failed precondition", func(t *testing.T) {
		proxy.ExpectedCalls = nil
		proxy.On("PathExists", mock.Anything, record.CheckoutPath).Return(true)
		proxy.On("HasUncommittedChanges", mock.Anything, record.CheckoutPath).Return(true, nil)

		_, err := client.MergeWorktree(ctx, connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-1"}))

		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		assert.Equal(t, "worktree has uncommitted changes", err.(*connect.Error).Message())
	})
	t.Run("a diff answers every file", func(t *testing.T) {
		proxy.ExpectedCalls = nil
		proxy.On("BranchExists", mock.Anything, "/repo", "main").Return(true, nil)
		proxy.On("DiffStat", mock.Anything, "/repo", "main", "cajex/alice").Return([]FileChangeDto{{Path: "a.txt", AddedLines: 3}, {Path: "blob", Binary: true}}, nil)

		response, err := client.DiffWorktree(ctx, connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: "wt-1"}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetFiles(), 2)
		assert.Equal(t, "a.txt", response.Msg.GetFiles()[0].GetPath())
		assert.Equal(t, int32(3), response.Msg.GetFiles()[0].GetAddedLines())
		assert.True(t, response.Msg.GetFiles()[1].GetBinary())
	})
	t.Run("a diff of an unknown worktree is not found", func(t *testing.T) {
		_, err := client.DiffWorktree(ctx, connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: "wt-missing"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})
}
