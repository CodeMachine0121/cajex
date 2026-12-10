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
	"github.com/CodeMachine0121/cajex/internal/authorization"
	"github.com/CodeMachine0121/cajex/internal/project"
)

func TestRegister_ServesWorktreeService(t *testing.T) {
	repository, proxy, projects := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockProjectReader)
	workspace := project.ProjectDto{ProjectID: "id-workspace", Name: "workspace", RootPath: "/w"}
	projects.On("ContainingProject", mock.Anything, "/w/frontend").Return(workspace, nil)
	projects.On("ContainingProject", mock.Anything, "/elsewhere").Return(project.ProjectDto{}, project.ErrProjectNotFound)
	projects.On("ContainingProject", mock.Anything, "/broken").Return(project.ProjectDto{}, errBoom)
	projects.On("ContainingProject", mock.Anything, "/w/notes").Return(workspace, nil)
	projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "id-workspace", Place: "/w/frontend"}).Return(project.ProjectPlaceDto{
		ProjectID: "id-workspace", ProjectName: "workspace", RepositoryFolder: "/repo", RepositoryPlace: "frontend", SubFolder: ".",
	}, nil)
	projects.On("Locate", mock.Anything, project.LocatePlaceDto{ProjectID: "id-workspace", Place: "/w/notes"}).Return(project.ProjectPlaceDto{}, project.ErrPlaceNotInRepository)
	projects.On("Get", mock.Anything, "workspace").Return(workspace, nil)
	projects.On("Get", mock.Anything, "ghost").Return(project.ProjectDto{}, project.ErrProjectNotFound)
	proxy.On("RepositoryRoot", mock.Anything, "/repo").Return("/repo", nil)
	proxy.On("CurrentBranch", mock.Anything, "/repo").Return("main", nil)
	proxy.On("IsValidBranchName", mock.Anything, "feature/login").Return(true, nil)
	proxy.On("BranchExists", mock.Anything, "/repo", "feature/login").Return(false, nil)
	proxy.On("RemoteBranch", mock.Anything, "/repo", "feature/login").Return("", false, nil)
	proxy.On("FolderIsTaken", mock.Anything, "/trees/workspace/frontend/feature/login").Return(false)
	proxy.On("AddWorktree", mock.Anything, mock.Anything).Return(nil)
	repository.On("Create", mock.Anything, mock.Anything).Return(nil)
	repository.On("ListByProject", mock.Anything, "id-workspace").Return([]Worktree{{ID: "wt-7", ProjectID: "id-workspace", RepositoryPlace: "frontend"}}, nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{{ID: "wt-1", OwnerName: "Alice", Branch: "cajex/alice"}}, nil)
	repository.On("FindByID", mock.Anything, "wt-missing").Return(nil, ErrWorktreeNotFound)
	repository.On("FindByID", mock.Anything, "wt-1").Return(&Worktree{ID: "wt-1", RepositoryPath: "/repo", CheckoutPath: "/repo/.worktrees/wt-1", Branch: "cajex/alice"}, nil)
	proxy.On("RemoveWorktree", mock.Anything, "/repo", "/repo/.worktrees/wt-1").Return(nil)
	proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return().Maybe()
	proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/alice").Return(nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)

	mux := http.NewServeMux()
	useCase := Register(mux, Deps{
		WorktreeRepository: repository, WorktreeProxy: proxy, AgentPresenceReader: nobodyWorking(), ProjectReader: projects, WorktreeHome: "/trees",
	})
	server := httptest.NewServer(asDeveloper(mux))
	defer server.Close()
	client := worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)
	ctx := context.Background()

	assert.NotNil(t, useCase)

	t.Run("create cuts a worktree of the Project Repository at the place, on the branch", func(t *testing.T) {
		response, err := client.CreateWorktree(ctx, connect.NewRequest(&worktreev1.CreateWorktreeRequest{
			RepositoryPath: "/w/frontend", OwnerName: "Alice", Branch: "feature/login",
		}))

		require.NoError(t, err)
		created := response.Msg.GetWorktree()
		assert.Equal(t, "feature/login", created.GetBranch())
		assert.Equal(t, "main", created.GetBaseBranch())
		assert.Equal(t, "frontend", created.GetRepositoryPlace())
		assert.Equal(t, "id-workspace", created.GetProjectId())
		assert.Equal(t, "started", created.GetBranchOrigin())
		assert.Equal(t, "/trees/workspace/frontend/feature/login", created.GetCheckoutPath())
	})
	refusals := []struct {
		name            string
		request         *worktreev1.CreateWorktreeRequest
		expectedCode    connect.Code
		expectedMessage string
	}{
		{name: "a relative folder", request: &worktreev1.CreateWorktreeRequest{RepositoryPath: "relative", OwnerName: "Alice"}, expectedCode: connect.CodeInvalidArgument, expectedMessage: "repository path must be absolute"},
		{name: "a folder in no Project", request: &worktreev1.CreateWorktreeRequest{RepositoryPath: "/elsewhere", OwnerName: "Alice"}, expectedCode: connect.CodeFailedPrecondition, expectedMessage: "folder is not inside a Project"},
		{name: "a failing Project lookup", request: &worktreev1.CreateWorktreeRequest{RepositoryPath: "/broken", OwnerName: "Alice"}, expectedCode: connect.CodeInternal},
		{name: "a place in no repository", request: &worktreev1.CreateWorktreeRequest{RepositoryPath: "/w/notes", OwnerName: "Alice"}, expectedCode: connect.CodeFailedPrecondition, expectedMessage: "this place is not in a repository; name one"},
		{name: "an unusable owner name", request: &worktreev1.CreateWorktreeRequest{RepositoryPath: "/w/frontend", OwnerName: "!!"}, expectedCode: connect.CodeInvalidArgument, expectedMessage: "owner name is not usable"},
	}
	for _, tt := range refusals {
		t.Run("create refuses "+tt.name, func(t *testing.T) {
			_, err := client.CreateWorktree(ctx, connect.NewRequest(tt.request))

			assert.Equal(t, tt.expectedCode, connect.CodeOf(err))
			if tt.expectedMessage != "" {
				assert.Equal(t, tt.expectedMessage, connectMessage(t, err))
			}
		})
	}
	t.Run("list answers a Project's worktrees", func(t *testing.T) {
		response, err := client.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{Project: "workspace"}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetWorktrees(), 1)
		assert.Equal(t, "wt-7", response.Msg.GetWorktrees()[0].GetWorktreeId())
		assert.Equal(t, "frontend", response.Msg.GetWorktrees()[0].GetRepositoryPlace())
	})
	t.Run("list refuses an unknown Project", func(t *testing.T) {
		_, err := client.ListWorktrees(ctx, connect.NewRequest(&worktreev1.ListWorktreesRequest{Project: "ghost"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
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
	server := httptest.NewServer(asDeveloper(mux))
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
		assert.Equal(t, "worktree has uncommitted changes", connectMessage(t, err))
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
	// A merge of wt-h writes into the project folder's branch; one of wt-h2 writes into the branch of s's wt-s.
	merges.On("MergeTargetOf", mock.Anything, "wt-h").Return(authorization.MergeTargetVo{BaseBranch: "main"}, nil)
	merges.On("MergeTargetOf", mock.Anything, "wt-h2").Return(authorization.MergeTargetVo{BaseBranch: "cajex/s", WorktreeID: "wt-s"}, nil)
	tree.On("ProjectAgentsOf", mock.Anything, "r").Return([]authorization.AgentNodeVo{
		{AgentID: "r", ProjectID: "p1"}, {AgentID: "h", ParentAgentID: "r", ProjectID: "p1"}, {AgentID: "s", ProjectID: "p1"},
	}, nil)
	tree.On("LiveAgentIDsWorkingIn", mock.Anything, mock.Anything).Return([]string{}, nil)
	cuts.On("WorktreeCutFor", mock.Anything, "wt-h").Return(authorization.CutWorktreeVo{AgentID: "h", CheckoutPath: "/repo/.worktrees/wt-h"}, true, nil)
	cuts.On("WorktreeCutFor", mock.Anything, "wt-h2").Return(authorization.CutWorktreeVo{AgentID: "h", CheckoutPath: "/repo/.worktrees/wt-h2"}, true, nil)
	cuts.On("WorktreeCutFor", mock.Anything, "wt-s").Return(authorization.CutWorktreeVo{AgentID: "s", CheckoutPath: "/repo/.worktrees/wt-s"}, true, nil)
	reach := authorization.NewReachUseCase(tree, cuts, merges)
	caller := authorization.CallerVo{Kind: authorization.CallerKindAgent, AgentID: "r", Source: authorization.CallerSourceAgentWork}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := authorization.ContextWithReach(authorization.ContextWithCaller(request.Context(), caller), reach)
		next.ServeHTTP(writer, request.WithContext(ctx))
	})
}

func TestHandler_AnAgentActsOnlyOnWorktreesOfItsAgentSubtree(t *testing.T) {
	calls := []struct {
		name string
		call func(client worktreev1connect.WorktreeServiceClient, worktreeID string) error
	}{
		{name: "merge", call: func(client worktreev1connect.WorktreeServiceClient, worktreeID string) error {
			_, err := client.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: worktreeID, Remove: true}))
			return err
		}},
		{name: "remove", call: func(client worktreev1connect.WorktreeServiceClient, worktreeID string) error {
			_, err := client.RemoveWorktree(context.Background(), connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: worktreeID, Force: true}))
			return err
		}},
		{name: "diff", call: func(client worktreev1connect.WorktreeServiceClient, worktreeID string) error {
			_, err := client.DiffWorktree(context.Background(), connect.NewRequest(&worktreev1.DiffWorktreeRequest{WorktreeId: worktreeID}))
			return err
		}},
	}
	for _, tt := range calls {
		t.Run(tt.name, func(t *testing.T) {
			repository, proxy := new(MockWorktreeRepository), new(MockWorktreeProxy)
			repository.On("FindByID", mock.Anything, "wt-h").Return(nil, ErrWorktreeNotFound)
			mux := http.NewServeMux()
			Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: proxy, AgentPresenceReader: nobodyWorking()})
			server := httptest.NewServer(asRootAgent(mux))
			defer server.Close()
			client := worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)

			refused := tt.call(client, "wt-s")
			reached := tt.call(client, "wt-h")

			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(refused), "a sibling's worktree is refused")
			repository.AssertNotCalled(t, "FindByID", mock.Anything, "wt-s")
			assert.Equal(t, connect.CodeNotFound, connect.CodeOf(reached), "a Sub-agent's worktree reaches the use case")
			proxy.AssertExpectations(t)
		})
	}
}

func TestHandler_AnAgentMergesOnlyIntoItsAgentSubtree(t *testing.T) {
	repository := new(MockWorktreeRepository)
	mux := http.NewServeMux()
	Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: new(MockWorktreeProxy), AgentPresenceReader: nobodyWorking()})
	server := httptest.NewServer(asRootAgent(mux))
	defer server.Close()
	client := worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)

	_, err := client.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-h2"}))

	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "a merge into a sibling's branch is refused")
	repository.AssertNotCalled(t, "FindByID", mock.Anything, mock.Anything)
}

// connectMessage is the message of the Connect error err is, or wraps.
func connectMessage(t *testing.T, err error) string {
	t.Helper()
	var connectError *connect.Error
	require.ErrorAs(t, err, &connectError)
	return connectError.Message()
}
