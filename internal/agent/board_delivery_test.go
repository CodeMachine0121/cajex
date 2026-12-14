package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

func TestHandler_Boards(t *testing.T) {
	t.Run("Developer opens, lists, and closes a Board", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "release").Return(nil, ErrBoardNotFound).Once()
		var created Board
		fixture.boards.On("Create", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
			created = *args.Get(1).(*Board)
		}).Return(nil).Once()

		opened, err := fixture.client.OpenBoard(context.Background(), connect.NewRequest(&agentv1.OpenBoardRequest{
			ProjectId: "shop", Name: "release",
		}))
		require.NoError(t, err)
		assert.Equal(t, "release", opened.Msg.GetBoard().GetName())
		assert.Equal(t, created.ID, opened.Msg.GetBoard().GetBoardId())

		fixture.boards.On("ListByProject", mock.Anything, "p1", false).Return([]Board{created}, nil).Once()
		listed, err := fixture.client.ListBoards(context.Background(), connect.NewRequest(&agentv1.ListBoardsRequest{
			ProjectId: "shop",
		}))
		require.NoError(t, err)
		require.Len(t, listed.Msg.GetBoards(), 2)
		assert.Equal(t, "Main", listed.Msg.GetBoards()[0].GetName())
		assert.Equal(t, "release", listed.Msg.GetBoards()[1].GetName())

		fixture.boards.On("FindOpenByKey", mock.Anything, "p1", "release").Return(&created, nil).Once()
		fixture.repository.On("FindAll", mock.Anything, "p1").Return([]Agent{}, nil).Once()
		fixture.boards.On("Update", mock.Anything, mock.Anything).Return(nil).Once()
		closed, err := fixture.client.CloseBoard(context.Background(), connect.NewRequest(&agentv1.CloseBoardRequest{
			ProjectId: "shop", Name: "release",
		}))
		require.NoError(t, err)
		assert.Empty(t, closed.Msg.GetStoppedAgentIds())
	})

	t.Run("Agent caller omits project_id and defaults to its own project, refused for another project", func(t *testing.T) {
		repository := new(MockAgentRepository)
		boards := new(MockBoardRepository)
		repository.On("FindActive", mock.Anything).Return([]Agent{}, nil)
		repository.On("FindByID", mock.Anything, "a1").Return(&Agent{ID: "a1", ProjectID: "p1", Status: "running"}, nil)
		repository.On("FindAll", mock.Anything, "p1").Return([]Agent{{ID: "a1", ProjectID: "p1", Status: "running"}}, nil)
		boards.On("ListByProject", mock.Anything, "p1", false).Return([]Board{}, nil)

		mux := http.NewServeMux()
		useCase, err := Register(mux, newDeliveryDeps(repository, boards, new(MockProcessProxy)))
		require.NoError(t, err)

		reachUseCase := authorization.NewReachUseCase(useCase, nil, nil)
		asAgent := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := authorization.ContextWithReach(r.Context(), reachUseCase)
			ctx = authorization.ContextWithCaller(ctx, authorization.CallerVo{
				Kind: authorization.CallerKindAgent, AgentID: "a1", Source: authorization.CallerSourceAgentWork,
			})
			mux.ServeHTTP(w, r.WithContext(ctx))
		})
		server := httptest.NewServer(asAgent)
		t.Cleanup(server.Close)
		client := agentv1connect.NewAgentServiceClient(server.Client(), server.URL)

		listed, err := client.ListBoards(context.Background(), connect.NewRequest(&agentv1.ListBoardsRequest{}))
		require.NoError(t, err)
		require.Len(t, listed.Msg.GetBoards(), 1)
		assert.Equal(t, "Main", listed.Msg.GetBoards()[0].GetName())

		_, err = client.ListBoards(context.Background(), connect.NewRequest(&agentv1.ListBoardsRequest{ProjectId: "docs"}))
		require.Error(t, err)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	})
}
