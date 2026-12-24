package agentprogram

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentprogramv1 "github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1/agentprogramv1connect"
)

func TestHandler_ListAgentPrograms(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, Deps{UseCase: newUseCase(t, AgentProgramSettingsSourcesDto{}, []string{"claude", "codex"}, nil)})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client := agentprogramv1connect.NewAgentProgramServiceClient(server.Client(), server.URL)

	response, err := client.ListAgentPrograms(context.Background(), connect.NewRequest(&agentprogramv1.ListAgentProgramsRequest{}))

	require.NoError(t, err)
	assert.Equal(t, "auto", response.Msg.GetHighestPermissionLevel())
	programs := response.Msg.GetPrograms()
	require.Len(t, programs, 5)
	assert.Equal(t, "claude-code", programs[0].GetId())
	assert.Equal(t, "Claude Code", programs[0].GetDisplayName())
	assert.True(t, programs[0].GetInstalled())
	assert.True(t, programs[0].GetIsDefault())
	assert.True(t, programs[0].GetDefault(), "the old name says the same")
	assert.True(t, programs[0].GetReceivesTurnReminders())
	assert.True(t, programs[0].GetTurnReminder(), "the old name says the same")
	assert.Equal(t, []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}, programs[0].GetOfferedLevels())
	assert.Equal(t, "opencode", programs[2].GetId())
	assert.False(t, programs[2].GetInstalled())
	assert.False(t, programs[2].GetIsDefault() || programs[2].GetDefault())
	assert.True(t, programs[2].GetReceivesTurnReminders())
	wakes, tried := []string{}, []bool{}
	for _, program := range programs {
		wakes, tried = append(wakes, program.GetWake()), append(tried, program.GetWasWakeTried())
		assert.Equal(t, program.GetWasWakeTried(), program.GetWakeTried(), "the old name says the same")
	}
	assert.Equal(t, []string{"woken", "woken", "woken", "not_woken", "woken"}, wakes, "all but Junie")
	assert.Equal(t, []bool{true, false, true, true, true}, tried, "waking Codex was never tried")
}
