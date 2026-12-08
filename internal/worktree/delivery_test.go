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
	useCase := Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: proxy})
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
