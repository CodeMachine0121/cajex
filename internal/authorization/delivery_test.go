package authorization

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	startAgentProcedure  = "/cajex.agent.v1.AgentService/StartAgent"
	healthCheckProcedure = "/cajex.health.v1.HealthService/Check"
)

// guardRig serves a guarded handler that remembers the caller of the last request it was reached with.
type guardRig struct {
	server    *httptest.Server
	tree      *MockProcessTreeProxy
	directory *MockLiveAgentDirectory
	terminals *MockLiveTerminalDirectory
	reached   chan CallerVo
}

// testDaemonProcessID is the Daemon's process as the guard under test knows it.
const testDaemonProcessID = 60

func newGuardRig(t *testing.T, withConnContext bool) *guardRig {
	t.Helper()
	rig := &guardRig{
		tree: new(MockProcessTreeProxy), directory: new(MockLiveAgentDirectory), terminals: new(MockLiveTerminalDirectory),
		reached: make(chan CallerVo, 4),
	}
	guard := NewCallerGuard(rig.tree, rig.directory, rig.terminals,
		NewCallerPolicyDomain([]string{"cajex.health.v1.HealthService"}, testDaemonProcessID))
	rig.server = httptest.NewUnstartedServer(guard.Wrap(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		rig.reached <- CallerFromContext(request.Context())
		writer.WriteHeader(http.StatusTeapot)
	})))
	if withConnContext {
		rig.server.Config.ConnContext = guard.ConnContext
	}
	rig.server.Start()
	t.Cleanup(rig.server.Close)
	return rig
}

// call makes a Connect call to the procedure, with an Authorization header when token is not empty.
func (r *guardRig) call(procedure, token string) error {
	client := connect.NewClient[emptypb.Empty, emptypb.Empty](r.server.Client(), r.server.URL+procedure)
	request := connect.NewRequest(&emptypb.Empty{})
	if token != "" {
		request.Header().Set("Authorization", "Bearer "+token)
	}
	_, err := client.CallUnary(context.Background(), request)
	return err
}

// reachedWith returns the caller the guarded handler saw, or fails when it was never reached.
func (r *guardRig) reachedWith(t *testing.T) CallerVo {
	t.Helper()
	select {
	case caller := <-r.reached:
		return caller
	default:
		require.Fail(t, "the guarded handler was not reached")
		return CallerVo{}
	}
}

func (r *guardRig) notReached(t *testing.T) {
	t.Helper()
	assert.Empty(t, r.reached, "the guarded handler must not be reached")
}

func requireDeveloperOnly(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	assert.Equal(t, "this action is for the Developer only", err.(*connect.Error).Message())
}

func TestCallerGuard(t *testing.T) {
	developerLineage := ProcessLineageVo{ProcessID: 500, ProcessGroupID: 500, SessionID: 400, AncestorIDs: []int{400}, Known: true}
	daemonHelperLineage := ProcessLineageVo{ProcessID: 950, ProcessGroupID: 950, SessionID: 940, AncestorIDs: []int{940, testDaemonProcessID}, Known: true}
	agentChildLineage := ProcessLineageVo{ProcessID: 900, ProcessGroupID: 900, SessionID: 800, AncestorIDs: []int{800, 77}, Known: true}

	t.Run("the Developer reaches a Developer action as the Developer", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", []int{500, 400}).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", []int{500, 400}).Return(false)

		_ = rig.call(startAgentProcedure, "")

		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper}, rig.reachedWith(t))
		rig.directory.AssertExpectations(t)
		rig.terminals.AssertExpectations(t)
	})
	t.Run("a command run by an agent is refused a Developer action", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", []int{900, 800, 77}).Return("a1", true)

		err := rig.call(startAgentProcedure, "")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
		rig.terminals.AssertNotCalled(t, "HasLiveShellAmongProcessIDs", mock.Anything)
	})
	t.Run("a program the Daemon runs outside every Terminal is refused a Developer action", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(daemonHelperLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", []int{950, 940, testDaemonProcessID}).Return(false)

		err := rig.call(startAgentProcedure, "")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
		rig.terminals.AssertExpectations(t)
	})
	t.Run("a command run in a Terminal reaches a Developer action as the Developer", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(daemonHelperLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(true)

		_ = rig.call(startAgentProcedure, "")

		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper}, rig.reachedWith(t))
	})
	t.Run("a command run by an agent reaches an allowed service as that agent", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("a1", true)

		_ = rig.call(healthCheckProcedure, "")

		assert.Equal(t, CallerVo{Kind: CallerKindAgent, AgentID: "a1"}, rig.reachedWith(t))
	})
	t.Run("a token sent from the Developer's terminal does not unlock a Developer action", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)

		err := rig.call(startAgentProcedure, "some-token")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
	})
	t.Run("a token sent from the Developer's terminal reaches an allowed service as an agent with no agent", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)

		_ = rig.call(healthCheckProcedure, "some-token")

		assert.Equal(t, CallerVo{Kind: CallerKindAgent}, rig.reachedWith(t))
	})
	t.Run("a caller that cannot be identified is refused a Developer action without asking for agents", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(ProcessLineageVo{})

		err := rig.call(startAgentProcedure, "")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
		rig.directory.AssertNotCalled(t, "LiveAgentByProcessIDs", mock.Anything)
	})
	t.Run("a connection the guard never saw is refused a Developer action", func(t *testing.T) {
		rig := newGuardRig(t, false)

		err := rig.call(startAgentProcedure, "")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
	})
	t.Run("a refused request that is not a Connect call gets a plain refusal", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("a1", true)

		response, err := rig.server.Client().Post(rig.server.URL+startAgentProcedure, "text/plain", strings.NewReader("start"))

		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		assert.Equal(t, http.StatusForbidden, response.StatusCode)
		assert.Equal(t, "this action is for the Developer only", strings.TrimSpace(string(body)))
		rig.notReached(t)
	})
	t.Run("the connection is identified once and the agent looked up on every request", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage).Once()
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("a1", true).Once()
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false).Once()
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false).Once()

		refused := rig.call(startAgentProcedure, "")
		_ = rig.call(startAgentProcedure, "")

		requireDeveloperOnly(t, refused)
		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper}, rig.reachedWith(t))
		rig.tree.AssertExpectations(t)
		rig.directory.AssertExpectations(t)
	})
}

func TestCallerFromContext(t *testing.T) {
	t.Run("a context the guard never saw is an agent with no agent", func(t *testing.T) {
		assert.Equal(t, CallerVo{Kind: CallerKindAgent}, CallerFromContext(context.Background()))
	})
}
