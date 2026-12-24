package orchestrator

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// callerHasBelow puts the agents under the token's agent h1.
func (f *deliveryFixture) callerHasBelow(agentIDs ...string) {
	nodes := []authorization.AgentNodeVo{{AgentID: "h1", ParentAgentID: "r1", ProjectID: "p1"}}
	for _, id := range agentIDs {
		nodes = append(nodes, authorization.AgentNodeVo{AgentID: id, ParentAgentID: "h1", ProjectID: "p1"})
	}
	f.tree.On("ProjectAgentsOf", mock.Anything, "h1").Return(nodes, nil)
}

func TestHandler_LookAtAgent(t *testing.T) {
	ctx := context.Background()
	reportedAt := time.UnixMilli(1_760_000_000_123)
	fixture := newDeliveryFixture(t)
	fixture.callerIsLive()
	fixture.callerHasBelow("c1")
	child := agent.AgentDto{ID: "c1", ProjectID: "p1", Name: "Coder", ParentAgentID: "h1", Status: agent.AgentStatusRunning, Task: "add login"}
	fixture.agents.On("Look", mock.Anything, "c1").Return(agent.AgentLookDto{Agent: child, QuietFor: new(1500 * time.Millisecond), Output: []string{"a", "b"}, OutputKept: true}, nil)
	fixture.messages.On("FindLastBetween", mock.Anything, "p1", "c1", "h1", MessageKindResultReport).Return(&Message{Body: "done", CreatedAt: reportedAt}, nil)
	ended := agent.AgentDto{ID: "x1", ProjectID: "p1", Name: "Other", Status: agent.AgentStatusExited, ExitReason: agent.ExitReasonProcessExited}
	fixture.agents.On("Look", mock.Anything, "x1").Return(agent.AgentLookDto{Agent: ended}, nil)

	t.Run("everything known is on the wire", func(t *testing.T) {
		response, err := fixture.client.LookAtAgent(ctx, authorized(fixture, &orchestratorv1.LookAtAgentRequest{AgentId: "c1", Lines: new(int32(1))}))

		require.NoError(t, err)
		seen := response.Msg
		assert.Equal(t, []string{"c1", "Coder", "running", "", "add login", "done", "shown"},
			[]string{seen.GetAgentId(), seen.GetName(), seen.GetStatus(), seen.GetExitReason(), seen.GetTask(), seen.GetLastReport(), seen.GetOutputState()})
		assert.Equal(t, reportedAt.UnixMilli(), seen.GetLastReportAtUnixMilli())
		assert.Equal(t, int64(1500), seen.GetQuietMilli())
		assert.Equal(t, []string{"b"}, seen.GetOutput())
	})
	t.Run("what is not known is left out", func(t *testing.T) {
		response, err := fixture.client.LookAtAgent(ctx, authorized(fixture, &orchestratorv1.LookAtAgentRequest{AgentId: "x1"}))

		require.NoError(t, err)
		assert.Equal(t, "process_exited", response.Msg.GetExitReason())
		assert.Equal(t, "withheld", response.Msg.GetOutputState())
		assert.Zero(t, response.Msg.GetLastReportAtUnixMilli())
		assert.Nil(t, response.Msg.QuietMilli)
	})
	t.Run("a refusal keeps its meaning", func(t *testing.T) {
		_, err := fixture.client.LookAtAgent(ctx, authorized(fixture, &orchestratorv1.LookAtAgentRequest{AgentId: "c1", Lines: new(int32(0))}))

		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		assert.Equal(t, "lines must be from 1 to 100", connectMessage(t, err))
	})
}

func TestHandler_TypeToAgent(t *testing.T) {
	ctx := context.Background()
	fixture := newDeliveryFixture(t)
	fixture.callerIsLive()
	fixture.callerHasBelow("c1")
	fixture.agents.On("Type", mock.Anything, agent.TypeDto{AgentID: "c1", Text: "continue", Submit: true, TypistID: "h1"}).Return(nil)

	_, err := fixture.client.TypeToAgent(ctx, authorized(fixture, &orchestratorv1.TypeToAgentRequest{AgentId: "c1", Text: "continue", Submit: true}))
	require.NoError(t, err)

	_, err = fixture.client.TypeToAgent(ctx, authorized(fixture, &orchestratorv1.TypeToAgentRequest{AgentId: "h1", Text: "continue"}))
	assert.Equal(t, "an agent cannot type to itself", connectMessage(t, err))
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestHandler_LookAtPrograms(t *testing.T) {
	ctx := context.Background()
	resetsAt := time.UnixMilli(1_760_000_000_000)
	fixture := newDeliveryFixture(t)
	fixture.callerIsLive()
	fixture.reports.On("LookAfresh", mock.Anything).Return(agentprogram.ProgramReportsDto{
		HighestLevel: agentprogram.PermissionLevelAuto,
		Programs: []agentprogram.ProgramReportDto{{
			AgentProgramDto: agentprogram.AgentProgramDto{ID: agentprogram.AgentProgramAntigravity, DisplayName: "Antigravity", Installed: true, IsDefault: true, OfferedLevels: []agentprogram.PermissionLevel{agentprogram.PermissionLevelAuto}},
			Models:          agentprogram.ModelsReportDto{State: agentprogram.ModelsStateListed, Names: []string{"m-1"}},
			Allowance: agentprogram.AllowanceReportDto{State: agentprogram.AllowanceStateKnown, LearnedAgo: 40 * time.Minute, Limits: []agentprogram.AllowanceLimitVo{
				{Group: "Group A", Name: "Weekly limit", PercentLeft: 22, ResetsAt: resetsAt}, {Name: "Alone", PercentLeft: 100},
			}},
		}, {
			AgentProgramDto: agentprogram.AgentProgramDto{ID: agentprogram.AgentProgramJunie, DisplayName: "Junie"},
			Models:          agentprogram.ModelsReportDto{State: agentprogram.ModelsStateFailed, Reason: "no answer"},
			Allowance:       agentprogram.AllowanceReportDto{State: agentprogram.AllowanceStateFailed, Reason: "not signed in"},
		}},
	}, nil)
	fixture.reports.On("Look", mock.Anything).Return(agentprogram.ProgramReportsDto{}, errBoom)

	response, err := fixture.client.LookAtPrograms(ctx, authorized(fixture, &orchestratorv1.LookAtProgramsRequest{Fresh: true}))

	require.NoError(t, err)
	assert.Equal(t, "auto", response.Msg.GetHighestPermissionLevel())
	require.Len(t, response.Msg.GetPrograms(), 2)
	antigravity, junie := response.Msg.GetPrograms()[0], response.Msg.GetPrograms()[1]
	assert.Equal(t, []string{"antigravity", "Antigravity"}, []string{antigravity.GetId(), antigravity.GetName()})
	assert.True(t, antigravity.GetInstalled() && antigravity.GetIsDefault())
	assert.True(t, antigravity.GetDefault(), "the old name says the same")
	assert.Equal(t, []string{"auto"}, antigravity.GetPermissionLevels())
	assert.Equal(t, "listed", antigravity.GetModels().GetState())
	assert.Equal(t, []string{"m-1"}, antigravity.GetModels().GetNames())
	assert.Equal(t, "known", antigravity.GetAllowance().GetState())
	assert.Equal(t, int64(2_400_000), antigravity.GetAllowance().GetLearnedAgoMilli())
	limits := antigravity.GetAllowance().GetLimits()
	require.Len(t, limits, 2)
	assert.Equal(t, "Group A: Weekly limit", limits[0].GetName())
	assert.InDelta(t, 22, limits[0].GetPercentLeft(), 0)
	assert.Equal(t, resetsAt.UnixMilli(), limits[0].GetResetsAtUnixMilli())
	assert.Equal(t, "Alone", limits[1].GetName())
	assert.Zero(t, limits[1].GetResetsAtUnixMilli())
	assert.False(t, junie.GetInstalled() || junie.GetIsDefault() || junie.GetDefault())
	assert.Equal(t, []string{"failed", "no answer"}, []string{junie.GetModels().GetState(), junie.GetModels().GetReason()})
	assert.Equal(t, []string{"failed", "not signed in"}, []string{junie.GetAllowance().GetState(), junie.GetAllowance().GetReason()})

	_, err = fixture.client.LookAtPrograms(ctx, authorized(fixture, &orchestratorv1.LookAtProgramsRequest{}))
	assert.Error(t, err)
}

func TestHandler_ReportAllowance(t *testing.T) {
	ctx := context.Background()
	fixture := newDeliveryFixture(t)
	fixture.callerIsLive()
	fixture.agents.On("CheckHookOrigin", "h1", mock.MatchedBy(func(origin agent.HookOriginVo) bool { return origin.Protocol == "claude-code" })).Return(nil)
	fixture.reports.On("RecordAllowance", mock.Anything, agentprogram.AllowanceVo{Limits: []agentprogram.AllowanceLimitVo{
		{Name: "Five hour limit", PercentLeft: 60, ResetsAt: time.UnixMilli(1_760_000_000_000)}, {Name: "Weekly limit", PercentLeft: 90},
	}}).Return(nil)

	_, err := fixture.client.ReportAllowance(ctx, authorized(fixture, &orchestratorv1.ReportAllowanceRequest{HookProtocol: "claude-code", Limits: []*orchestratorv1.AllowanceLimit{
		{Name: "Five hour limit", PercentLeft: 60, ResetsAtUnixMilli: 1_760_000_000_000}, {Name: "Weekly limit", PercentLeft: 90},
	}}))

	require.NoError(t, err)
	fixture.reports.AssertExpectations(t)

	_, err = fixture.client.ReportAllowance(ctx, authorized(fixture, &orchestratorv1.ReportAllowanceRequest{HookProtocol: "claude-code"}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
