package authorization

import (
	"context"
	"errors"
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

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	startAgentProcedure  = "/cajex.agent.v1.AgentService/StartAgent"
	stopAgentProcedure   = "/cajex.agent.v1.AgentService/StopAgent"
	healthCheckProcedure = "/cajex.health.v1.HealthService/Check"
)

// guardRig serves a guarded handler that remembers the caller of the last request it was reached with.
type guardRig struct {
	server    *httptest.Server
	tree      *MockProcessTreeProxy
	directory *MockLiveAgentDirectory
	terminals *MockLiveTerminalDirectory
	tokens    *MockAgentTokenReader
	agentTree *MockAgentTreeReader
	reached   chan reachedRequest
}

// reachedRequest is what the guarded handler saw: the caller, and whether the agent it acts for may stop agent "h".
type reachedRequest struct {
	caller    CallerVo
	reachErr  error
	reachable bool
}

// testDaemonProcessID is the Daemon's process as the guard under test knows it.
const testDaemonProcessID = 60

func newGuardRig(t *testing.T, withConnContext bool) *guardRig {
	t.Helper()
	rig := &guardRig{
		tree: new(MockProcessTreeProxy), directory: new(MockLiveAgentDirectory), terminals: new(MockLiveTerminalDirectory),
		tokens: new(MockAgentTokenReader), agentTree: new(MockAgentTreeReader), reached: make(chan reachedRequest, 4),
	}
	guard := NewCallerGuard(rig.tree, rig.directory, rig.terminals, rig.tokens, NewReachUseCase(rig.agentTree, new(MockWorktreeCutReader), new(MockMergeTargetReader)),
		NewCallerPolicyDomain([]string{"cajex.health.v1.HealthService"}, []string{stopAgentProcedure}, testDaemonProcessID))
	rig.server = httptest.NewUnstartedServer(guard.Wrap(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		reached := reachedRequest{caller: CallerFromContext(request.Context())}
		if request.URL.Path == stopAgentProcedure {
			reached.reachErr = RequireAgentInReach(request.Context(), "h")
			reached.reachable = reached.reachErr == nil
		}
		rig.reached <- reached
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
	return r.reachedRequest(t).caller
}

// reachedRequest returns what the guarded handler saw, or fails when it was never reached.
func (r *guardRig) reachedRequest(t *testing.T) reachedRequest {
	t.Helper()
	select {
	case reached := <-r.reached:
		return reached
	default:
		require.Fail(t, "the guarded handler was not reached")
		return reachedRequest{}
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
	assert.Equal(t, "this action is for the Developer only", connectMessage(t, err))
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

		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}, rig.reachedWith(t))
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

		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}, rig.reachedWith(t))
	})
	t.Run("a command run by an agent reaches an allowed service as that agent", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("a1", true)

		_ = rig.call(healthCheckProcedure, "")

		assert.Equal(t, CallerVo{Kind: CallerKindAgent, AgentID: "a1", Source: CallerSourceAgentWork}, rig.reachedWith(t))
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

		assert.Equal(t, CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}, rig.reachedWith(t))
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
		assert.Equal(t, CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}, rig.reachedWith(t))
		rig.tree.AssertExpectations(t)
		rig.directory.AssertExpectations(t)
	})
}

func TestCallerGuard_SubtreeActions(t *testing.T) {
	developerLineage := ProcessLineageVo{ProcessID: 500, ProcessGroupID: 500, SessionID: 400, AncestorIDs: []int{400}, Known: true}
	daemonHelperLineage := ProcessLineageVo{ProcessID: 950, ProcessGroupID: testDaemonProcessID, SessionID: 940, Known: true}
	agentChildLineage := ProcessLineageVo{ProcessID: 900, ProcessGroupID: 900, SessionID: 800, AncestorIDs: []int{800, 77}, Known: true}
	errTokenInvalid := domainerror.New(domainerror.Unauthenticated, "agent token is missing or invalid")

	t.Run("a command run by an agent reaches a Subtree Action as that agent, with its subtree", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("r", true)
		rig.agentTree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)

		_ = rig.call(stopAgentProcedure, "")

		reached := rig.reachedRequest(t)
		assert.Equal(t, CallerVo{Kind: CallerKindAgent, AgentID: "r", Source: CallerSourceAgentWork}, reached.caller)
		assert.True(t, reached.reachable)
		rig.tokens.AssertNotCalled(t, "FindAgentByToken", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a command run by an agent carrying its own token acts for that agent", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("r", true)
		caller := CallerVo{Kind: CallerKindAgent, AgentID: "r", Source: CallerSourceAgentWork}
		rig.tokens.On("FindAgentByToken", mock.Anything, "own-token", caller).Return("r", nil)
		rig.agentTree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)

		_ = rig.call(stopAgentProcedure, "own-token")

		assert.Equal(t, caller, rig.reachedRequest(t).caller)
		rig.tokens.AssertExpectations(t)
	})
	t.Run("a command run by an agent carrying a borrowed token is refused", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(agentChildLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("h", true)
		rig.tokens.On("FindAgentByToken", mock.Anything, "parent-token", mock.Anything).Return("", errTokenInvalid)

		err := rig.call(stopAgentProcedure, "parent-token")

		require.Error(t, err)
		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		assert.Equal(t, "agent token is missing or invalid", connectMessage(t, err))
		rig.notReached(t)
	})
	t.Run("a token from the Developer's terminal acts for its agent", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)
		rig.tokens.On("FindAgentByToken", mock.Anything, "root-token", CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}).Return("r", nil)
		rig.agentTree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)

		_ = rig.call(stopAgentProcedure, "root-token")

		reached := rig.reachedRequest(t)
		assert.Equal(t, CallerVo{Kind: CallerKindAgent, AgentID: "r", Source: CallerSourceToken}, reached.caller)
		assert.True(t, reached.reachable)
	})
	t.Run("a header that is not a bearer token is checked as no token", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)
		rig.tokens.On("FindAgentByToken", mock.Anything, "", mock.Anything).Return("", errTokenInvalid)
		client := connect.NewClient[emptypb.Empty, emptypb.Empty](rig.server.Client(), rig.server.URL+stopAgentProcedure)
		request := connect.NewRequest(&emptypb.Empty{})
		request.Header().Set("Authorization", "Basic abc")

		_, err := client.CallUnary(context.Background(), request)

		assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		rig.tokens.AssertExpectations(t)
	})
	t.Run("a token check that fails for another reason is internal", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)
		rig.tokens.On("FindAgentByToken", mock.Anything, "root-token", mock.Anything).Return("", errStore)

		err := rig.call(stopAgentProcedure, "root-token")

		assert.Equal(t, connect.CodeInternal, connect.CodeOf(err))
		assert.NotContains(t, err.Error(), errStore.Error())
		rig.notReached(t)
	})
	t.Run("a program the Daemon runs is refused a Subtree Action, even with a token", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(daemonHelperLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)

		err := rig.call(stopAgentProcedure, "root-token")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
		rig.tokens.AssertNotCalled(t, "FindAgentByToken", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("a caller that cannot be identified is refused a Subtree Action", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(ProcessLineageVo{})

		err := rig.call(stopAgentProcedure, "root-token")

		requireDeveloperOnly(t, err)
		rig.notReached(t)
	})
	t.Run("a token that cannot be checked gets a plain internal error outside Connect", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)
		rig.tokens.On("FindAgentByToken", mock.Anything, "root-token", mock.Anything).Return("", errors.New("database is locked"))
		request, err := http.NewRequest(http.MethodPost, rig.server.URL+stopAgentProcedure, strings.NewReader("stop"))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "text/plain")
		request.Header.Set("Authorization", "Bearer root-token")

		response, err := rig.server.Client().Do(request)

		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		assert.Equal(t, http.StatusInternalServerError, response.StatusCode)
		assert.Equal(t, "internal error", strings.TrimSpace(string(body)))
		rig.notReached(t)
	})
	t.Run("a refused token outside Connect gets a plain unauthorized answer", func(t *testing.T) {
		rig := newGuardRig(t, true)
		rig.tree.On("Lineage", mock.Anything).Return(developerLineage)
		rig.directory.On("LiveAgentByProcessIDs", mock.Anything).Return("", false)
		rig.terminals.On("HasLiveShellAmongProcessIDs", mock.Anything).Return(false)
		rig.tokens.On("FindAgentByToken", mock.Anything, "bad", mock.Anything).Return("", errTokenInvalid)
		request, err := http.NewRequest(http.MethodPost, rig.server.URL+stopAgentProcedure, strings.NewReader("stop"))
		require.NoError(t, err)
		request.Header.Set("Content-Type", "text/plain")
		request.Header.Set("Authorization", "Bearer bad")

		response, err := rig.server.Client().Do(request)

		require.NoError(t, err)
		defer func() { _ = response.Body.Close() }()
		assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
		rig.notReached(t)
	})
}

func TestCallerFromContext(t *testing.T) {
	t.Run("a context the guard never saw is an agent with no agent", func(t *testing.T) {
		assert.Equal(t, CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}, CallerFromContext(context.Background()))
	})
}

func TestReachFromContext(t *testing.T) {
	developerContext := ContextWithCaller(context.Background(), CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper})
	agentContext := ContextWithCaller(context.Background(), CallerVo{Kind: CallerKindAgent, AgentID: "r", Source: CallerSourceAgentWork})

	t.Run("the Developer reaches everything without the guard's reach", func(t *testing.T) {
		reach, err := AgentReachFromContext(developerContext)

		require.NoError(t, err)
		assert.True(t, reach.IncludesAgent("anyone"))
		assert.True(t, reach.IncludesProject("any"))
		assert.True(t, reach.IncludesWorktree(CutWorktreeVo{}, []string{"anyone"}))
		assert.NoError(t, RequireAgentInReach(developerContext, "anyone"))
		assert.NoError(t, RequireWorktreeInReach(developerContext, "any"))
		approved, err := RequireMergeInReach(developerContext, "any")
		assert.NoError(t, err)
		assert.Empty(t, approved, "the Developer may merge into any base branch")
	})
	t.Run("an agent's call the guard did not let through to a Subtree Action reaches nothing", func(t *testing.T) {
		_, err := AgentReachFromContext(agentContext)

		assert.ErrorIs(t, err, ErrDeveloperOnly)
		assert.ErrorIs(t, RequireAgentInReach(agentContext, "r"), ErrDeveloperOnly)
		assert.ErrorIs(t, RequireWorktreeInReach(agentContext, "wt"), ErrDeveloperOnly)
		_, err = RequireMergeInReach(agentContext, "wt")
		assert.ErrorIs(t, err, ErrDeveloperOnly)
	})
	t.Run("a context the guard never saw reaches nothing", func(t *testing.T) {
		assert.ErrorIs(t, RequireAgentInReach(context.Background(), "r"), ErrDeveloperOnly)
	})
	t.Run("an agent let through reaches its Agent Subtree", func(t *testing.T) {
		tree, cuts := new(MockAgentTreeReader), new(MockWorktreeCutReader)
		tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, nil)
		cuts.On("WorktreeCutFor", mock.Anything, "wt").Return(cutForSister, true, nil)
		ctx := ContextWithReach(agentContext, NewReachUseCase(tree, cuts, new(MockMergeTargetReader)))

		reach, err := AgentReachFromContext(ctx)

		require.NoError(t, err)
		assert.True(t, reach.IncludesAgent("h"))
		assert.False(t, reach.IncludesAgent("s"))
		assert.NoError(t, RequireAgentInReach(ctx, "h"))
		assert.ErrorIs(t, RequireAgentInReach(ctx, "s"), ErrOutsideReach)
		assert.ErrorIs(t, RequireWorktreeInReach(ctx, "wt"), ErrOutsideReach)
		_, err = RequireMergeInReach(ctx, "wt")
		assert.ErrorIs(t, err, ErrOutsideReach)
	})
}

// connectMessage is the message of the Connect error err is, or wraps.
func connectMessage(t *testing.T, err error) string {
	t.Helper()
	var connectError *connect.Error
	require.ErrorAs(t, err, &connectError)
	return connectError.Message()
}

func TestLineageFromContext(t *testing.T) {
	lineage := ProcessLineageVo{ProcessID: 500, AncestorIDs: []int{400}, Known: true}

	assert.Equal(t, lineage, LineageFromContext(ContextWithLineage(context.Background(), lineage)))
	assert.False(t, LineageFromContext(context.Background()).Known, "a connection never looked at is unknown")
}

func TestRequireDeveloper(t *testing.T) {
	assert.NoError(t, RequireDeveloper(ContextWithCaller(context.Background(), developer)))
	assert.ErrorIs(t, RequireDeveloper(ContextWithCaller(context.Background(), rootAgent)), ErrDeveloperOnly)
	assert.ErrorIs(t, RequireDeveloper(context.Background()), ErrDeveloperOnly)
}

func TestRequireWorktreeInProject(t *testing.T) {
	tests := []struct {
		name        string
		caller      CallerVo
		projectID   string
		treeErr     error
		expectedErr error
	}{
		{name: "Success: the Developer reaches every project", caller: developer, projectID: "other"},
		{name: "Success: an agent reaches its own project", caller: rootAgent, projectID: "shop"},
		{name: "Fail: an agent does not reach another project", caller: rootAgent, projectID: "other", expectedErr: ErrOutsideReach},
		{name: "Fail: an unknown project is out of reach", caller: rootAgent, projectID: "", expectedErr: ErrOutsideReach},
		{name: "Fail: a tree that cannot be read is reported", caller: rootAgent, projectID: "shop", treeErr: errStore, expectedErr: errStore},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tree := new(MockAgentTreeReader)
			tree.On("ProjectAgentsOf", mock.Anything, "r").Return(shopAgents, tt.treeErr).Maybe()
			ctx := ContextWithCaller(context.Background(), tt.caller)
			ctx = ContextWithReach(ctx, NewReachUseCase(tree, new(MockWorktreeCutReader), new(MockMergeTargetReader)))

			assert.ErrorIs(t, RequireWorktreeInProject(ctx, tt.projectID), tt.expectedErr)
		})
	}
}
