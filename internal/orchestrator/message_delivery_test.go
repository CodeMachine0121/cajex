package orchestrator

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
)

func TestInboxMessageDto_ToProto_ARequestInJSON(t *testing.T) {
	encoded, err := protojson.Marshal(InboxMessageDto{Kind: MessageKindRequest}.ToProto())
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"MESSAGE_KIND_MESSAGE"`, "a client that reads JSON still gets the name it knows")

	for _, name := range []string{"MESSAGE_KIND_MESSAGE", "MESSAGE_KIND_REQUEST"} {
		read := &orchestratorv1.InboxMessage{}
		require.NoError(t, protojson.Unmarshal([]byte(`{"kind":"`+name+`"}`), read), name)
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_REQUEST, read.GetKind(), name)
	}
}

func TestMessageHandler_ListMessages(t *testing.T) {
	ctx := context.Background()
	sent := time.UnixMilli(1700000000000)
	records := []Message{
		{ID: "m1", ProjectID: "p1", SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: "h1", Kind: "request", Body: "use JWT", CreatedAt: sent},
		{ID: "m2", ProjectID: "p1", SenderAgentID: "h1", SenderName: "H1", RecipientAgentID: "r1", Kind: "result_report", Body: "login done", CreatedAt: sent.Add(time.Second)},
	}
	t.Run("Messages and reports come back oldest first; the default limit is 200", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
		fixture.messages.On("ListByProject", mock.Anything, "p1", 200).Return(records, nil)
		fixture.agents.On("List", mock.Anything, "p1").Return([]agent.AgentDto{{ID: "r1", Name: "R1"}, {ID: "h1", Name: "H1"}}, nil)

		response, err := fixture.messageClient.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: "shop"}))

		require.NoError(t, err)
		require.Len(t, response.Msg.GetMessages(), 2)
		first, second := response.Msg.GetMessages()[0], response.Msg.GetMessages()[1]
		assert.Equal(t, "use JWT", first.GetBody())
		assert.Equal(t, "H1", first.GetRecipientName())
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_REQUEST, first.GetKind())
		assert.Equal(t, int64(1700000000000), first.GetSentAtUnixMilli())
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, second.GetKind())
		assert.Nil(t, response.Msg.GetWarning())
	})
	t.Run("The limit is capped at 1000", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
		fixture.messages.On("ListByProject", mock.Anything, "p1", 1000).Return(nil, nil)
		fixture.agents.On("List", mock.Anything, "p1").Return(nil, nil)

		response, err := fixture.messageClient.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: "shop", Limit: 5000}))

		require.NoError(t, err)
		assert.Empty(t, response.Msg.GetMessages())
	})
	t.Run("An unknown project is not found", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		fixture.projects.On("Get", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)

		_, err := fixture.messageClient.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: "ghost"}))

		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})
}

func TestMessageHandler_WarningsFlowThroughTheServices(t *testing.T) {
	ctx := context.Background()
	fixture := newDeliveryFixture(t)
	fixture.agents.On("Get", mock.Anything, "h1").Return(agent.AgentDto{ID: "h1", ProjectID: "p1", Name: "H1"}, nil)
	fixture.agents.On("Get", mock.Anything, "r1").Return(agent.AgentDto{ID: "r1", ProjectID: "p1", Name: "R1"}, nil)
	fixture.messages.On("Create", mock.Anything, mock.Anything).Return(nil).Once()
	fixture.projects.On("Get", mock.Anything, "shop").Return(project.ProjectDto{ProjectID: "p1"}, nil)
	fixture.messages.On("ListByProject", mock.Anything, "p1", 200).Return(nil, nil)
	fixture.agents.On("List", mock.Anything, "p1").Return(nil, nil)
	_, err := fixture.client.SendMessage(ctx, authorized(fixture, &orchestratorv1.SendMessageRequest{TargetAgentId: "r1", Body: "one"}))
	require.NoError(t, err)
	_, err = fixture.client.SendMessage(ctx, authorized(fixture, &orchestratorv1.SendMessageRequest{TargetAgentId: "r1", Body: "two"}))
	require.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))

	warnings, err := fixture.messageClient.ListRateLimitWarnings(ctx, connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
	require.NoError(t, err)
	require.Len(t, warnings.Msg.GetWarnings(), 1)
	assert.Equal(t, "p1", warnings.Msg.GetWarnings()[0].GetProjectId())
	assert.Equal(t, uint32(1), warnings.Msg.GetWarnings()[0].GetRefusedCount())
	assert.Equal(t, uint32(1), warnings.Msg.GetWarnings()[0].GetLimitPerMinute())
	assert.NotZero(t, warnings.Msg.GetWarnings()[0].GetLastRefusedAtUnixMilli())

	listed, err := fixture.messageClient.ListMessages(ctx, connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: "shop"}))
	require.NoError(t, err)
	assert.Equal(t, uint32(1), listed.Msg.GetWarning().GetRefusedCount())

	_, err = fixture.messageClient.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: "shop"}))
	require.NoError(t, err)
	warnings, err = fixture.messageClient.ListRateLimitWarnings(ctx, connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
	require.NoError(t, err)
	assert.Empty(t, warnings.Msg.GetWarnings())

	fixture.projects.On("Get", mock.Anything, "ghost").Return(nil, project.ErrProjectNotFound)
	_, err = fixture.messageClient.ClearRateLimitWarning(ctx, connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: "ghost"}))
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestTeamAgentDto_ToProto_CarriesTheQueuePosition(t *testing.T) {
	assert.Equal(t, uint32(2), TeamAgentDto{Status: "queued", QueuePosition: 2}.ToProto().GetQueuePosition())
}
