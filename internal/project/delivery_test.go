package project

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

func TestHandler_MapsRequestsAndRefusals(t *testing.T) {
	ctx := context.Background()
	repository := new(MockProjectRepository)
	proxy := new(MockRepositoryProxy)
	repository.On("FindByID", mock.Anything, "id-shop").Return(shopRecord, nil)
	repository.On("FindByID", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
	repository.On("FindByName", mock.Anything, "ghost").Return(nil, ErrProjectNotFound)
	repository.On("List", mock.Anything).Return([]Project{*shopRecord}, nil)
	proxy.On("ResolveFolder", mock.Anything, "/w/shop").Return("/w/shop", nil)
	proxy.On("TopLevel", mock.Anything, "/w/shop").Return("/w/shop", nil)
	proxy.On("CurrentBranch", mock.Anything, "/w/shop").Return("main", nil)
	mux := http.NewServeMux()
	useCase := Register(mux, Deps{ProjectRepository: repository, RepositoryProxy: proxy})
	counter := new(MockActiveAgentCounter)
	counter.On("CountActive", mock.Anything, "id-shop").Return(1, nil).Once()
	counter.On("CountActive", mock.Anything, "id-shop").Return(0, nil)
	useCase.UseActiveAgentCounter(counter)
	server := httptest.NewUnstartedServer(mux)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	client := projectv1connect.NewProjectServiceClient(server.Client(), server.URL)

	opened, err := client.OpenProject(ctx, connect.NewRequest(&projectv1.OpenProjectRequest{Project: "id-shop"}))
	require.NoError(t, err)
	assert.True(t, opened.Msg.GetProject().GetOpen())
	assert.NotNil(t, opened.Msg.GetProject().GetOpenedAt())

	got, err := client.GetProject(ctx, connect.NewRequest(&projectv1.GetProjectRequest{Project: "id-shop"}))
	require.NoError(t, err)
	assert.Equal(t, "shop", got.Msg.GetProject().GetName())
	assert.Equal(t, "main", got.Msg.GetProject().GetCurrentBranch())

	repositories, err := client.ListProjectRepositories(ctx, connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: "id-shop"}))
	require.NoError(t, err)
	require.Len(t, repositories.Msg.GetRepositories(), 1)
	assert.Equal(t, ".", repositories.Msg.GetRepositories()[0].GetPlace())
	assert.Equal(t, "/w/shop", repositories.Msg.GetRepositories()[0].GetFolder())
	_, err = client.ListProjectRepositories(ctx, connect.NewRequest(&projectv1.ListProjectRepositoriesRequest{Project: "ghost"}))
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	listed, err := client.ListProjects(ctx, connect.NewRequest(&projectv1.ListProjectsRequest{}))
	require.NoError(t, err)
	require.Len(t, listed.Msg.GetProjects(), 1)
	assert.True(t, listed.Msg.GetProjects()[0].GetOpen())

	_, err = client.UnregisterProject(ctx, connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: "id-shop"}))
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	closed, err := client.CloseProject(ctx, connect.NewRequest(&projectv1.CloseProjectRequest{Project: "id-shop"}))
	require.NoError(t, err)
	assert.False(t, closed.Msg.GetProject().GetOpen())
	assert.Nil(t, closed.Msg.GetProject().GetOpenedAt())

	repository.On("Delete", mock.Anything, "id-shop").Return(nil)
	_, err = client.UnregisterProject(ctx, connect.NewRequest(&projectv1.UnregisterProjectRequest{Project: "id-shop"}))
	assert.NoError(t, err)

	_, err = client.GetProject(ctx, connect.NewRequest(&projectv1.GetProjectRequest{Project: "ghost"}))
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	_, err = client.RegisterProject(ctx, connect.NewRequest(&projectv1.RegisterProjectRequest{}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
