package authorization

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"connectrpc.com/connect"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const bearerPrefix = "Bearer "

type lineageContextKey struct{}

type callerContextKey struct{}

type reachContextKey struct{}

// CallerGuard stands in front of every service of the daemon: it identifies the caller of each request, refuses agents
// everything but the services the policy lets them use, and lets an agent that belongs to a known agent through to the
// Subtree Actions, whose handlers check the target against its Agent Subtree.
type CallerGuard struct {
	processTree IProcessTreeProxy
	directory   ILiveAgentDirectory
	terminals   ILiveTerminalDirectory
	tokens      IAgentTokenReader
	reach       *ReachUseCase
	policy      CallerPolicyDomain
}

// NewCallerGuard creates the guard.
func NewCallerGuard(processTree IProcessTreeProxy, directory ILiveAgentDirectory, terminals ILiveTerminalDirectory,
	tokens IAgentTokenReader, reach *ReachUseCase, policy CallerPolicyDomain,
) *CallerGuard {
	return &CallerGuard{processTree: processTree, directory: directory, terminals: terminals, tokens: tokens, reach: reach, policy: policy}
}

// ConnContext identifies the process at the other end of a new connection, once for the whole connection.
func (g *CallerGuard) ConnContext(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, lineageContextKey{}, g.processTree.Lineage(conn))
}

// Wrap guards next: an agent calling a service it may not use is refused before anything runs; every other request
// reaches next with its caller in the context. Whether the process belongs to an agent or a Terminal is looked up per
// request, so one that has ended no longer counts.
func (g *CallerGuard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		ctx := request.Context()
		authorizationHeader := request.Header.Get("Authorization")
		// A connection that was never identified has the zero lineage, which is unknown: fail closed.
		evidence := CallerEvidenceVo{Lineage: LineageFromContext(ctx), HasToken: authorizationHeader != ""}
		if evidence.Lineage.Known {
			candidates := evidence.Lineage.CandidateIDs()
			agentID, found := g.directory.LiveAgentByProcessIDs(candidates)
			evidence.WorkingAgentID = agentID
			evidence.InTerminal = !found && g.terminals.HasLiveShellAmongProcessIDs(candidates)
		}
		caller := g.policy.Classify(evidence)
		verdict := g.policy.Decide(caller, request.URL.Path)
		if verdict == AccessDenied {
			g.refuse(writer, request, connect.NewError(connect.CodePermissionDenied, ErrDeveloperOnly))
			return
		}
		if verdict == AccessSubtree {
			ctx = ContextWithReach(ctx, g.reach)
		}
		// On a Subtree Action the call acts for the agent of its work; a token it carries must be that agent's (no
		// borrowing), and from outside every agent's work the token names the agent.
		if verdict == AccessSubtree && evidence.HasToken {
			token, isBearer := strings.CutPrefix(authorizationHeader, bearerPrefix)
			if !isBearer {
				token = ""
			}
			tokenAgentID, err := g.tokens.FindAgentByToken(ctx, token, caller)
			var domainError *domainerror.Error
			if errors.As(err, &domainError) && domainError.Kind == domainerror.Unauthenticated {
				g.refuse(writer, request, connect.NewError(connect.CodeUnauthenticated, domainError))
				return
			}
			if err != nil {
				slog.Error("check agent token", "error", err)
				g.refuse(writer, request, connect.NewError(connect.CodeInternal, errors.New("internal error")))
				return
			}
			caller.AgentID = tokenAgentID
		}
		next.ServeHTTP(writer, request.WithContext(ContextWithCaller(ctx, caller)))
	})
}

// refuse answers a refused request with a Connect error, or, when it is not a Connect call, with the plain
// HTTP status that fits it.
func (g *CallerGuard) refuse(writer http.ResponseWriter, request *http.Request, refusal *connect.Error) {
	errorWriter := connect.NewErrorWriter()
	if errorWriter.IsSupported(request) {
		_ = errorWriter.Write(writer, request, refusal)
		return
	}
	status := http.StatusForbidden
	if refusal.Code() == connect.CodeUnauthenticated {
		status = http.StatusUnauthorized
	}
	if refusal.Code() == connect.CodeInternal {
		status = http.StatusInternalServerError
	}
	http.Error(writer, refusal.Message(), status)
}

// ContextWithCaller is the context of a request made by the caller.
func ContextWithCaller(ctx context.Context, caller CallerVo) context.Context {
	return context.WithValue(ctx, callerContextKey{}, caller)
}

// ContextWithLineage attaches a connection's process lineage to ctx.
func ContextWithLineage(ctx context.Context, lineage ProcessLineageVo) context.Context {
	return context.WithValue(ctx, lineageContextKey{}, lineage)
}

// LineageFromContext returns the process lineage recorded for the connection, or the zero value when unknown.
func LineageFromContext(ctx context.Context) ProcessLineageVo {
	lineage, _ := ctx.Value(lineageContextKey{}).(ProcessLineageVo)
	return lineage
}

// ContextWithReach is the context of a request let through to a Subtree Action, whose handler checks its target with
// the reach use case.
func ContextWithReach(ctx context.Context, reach *ReachUseCase) context.Context {
	return context.WithValue(ctx, reachContextKey{}, reach)
}

// CallerFromContext is the caller the guard decided on; without one the call is an agent's call with no agent
// (fail closed).
func CallerFromContext(ctx context.Context) CallerVo {
	caller, found := ctx.Value(callerContextKey{}).(CallerVo)
	if !found {
		return CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}
	}
	return caller
}

// RequireDeveloper refuses a request that is not the Developer's.
func RequireDeveloper(ctx context.Context) error {
	if CallerFromContext(ctx).Kind != CallerKindDeveloper {
		return ErrDeveloperOnly
	}
	return nil
}

// reachOf is the reach use case of the request and its caller. The Developer needs no lookup; an agent's call the
// guard did not let through to a Subtree Action has none and is refused (fail closed).
func reachOf(ctx context.Context) (*ReachUseCase, CallerVo, error) {
	caller := CallerFromContext(ctx)
	reach, found := ctx.Value(reachContextKey{}).(*ReachUseCase)
	switch {
	case found:
		return reach, caller, nil
	case caller.Kind == CallerKindDeveloper:
		return &ReachUseCase{}, caller, nil
	default:
		return nil, caller, ErrDeveloperOnly
	}
}

// AgentReachFromContext is what the caller of the request may act on: everything for the Developer, its Agent Subtree
// for an agent.
func AgentReachFromContext(ctx context.Context) (ReachDomain, error) {
	reach, caller, err := reachOf(ctx)
	if err != nil {
		return ReachDomain{}, err
	}
	return reach.Reach(ctx, caller)
}

// RequireAgentInReach refuses, before anything changes, a request about an agent outside the caller's reach.
func RequireAgentInReach(ctx context.Context, agentID string) error {
	reach, caller, err := reachOf(ctx)
	if err != nil {
		return err
	}
	return reach.RequireAgent(ctx, caller, agentID)
}

// RequireWorktreeInReach refuses, before anything changes, a request about a Worktree outside the caller's reach.
func RequireWorktreeInReach(ctx context.Context, worktreeID string) error {
	reach, caller, err := reachOf(ctx)
	if err != nil {
		return err
	}
	return reach.RequireWorktree(ctx, caller, worktreeID)
}

// RequireWorktreeInProject refuses, before anything changes, an agent's request about a Worktree outside its Project;
// projectID is the Worktree's Project, empty when it is unknown.
func RequireWorktreeInProject(ctx context.Context, projectID string) error {
	reach, err := AgentReachFromContext(ctx)
	if err != nil {
		return err
	}
	if !reach.IncludesProject(projectID) {
		return ErrOutsideReach
	}
	return nil
}

// RequireMergeInReach refuses, before anything changes, a merge of a Worktree outside the caller's reach or into the
// branch of a Worktree outside it, and returns the base branch it approved (empty for the Developer): the merge refuses
// when, under its lock, the Worktree's base branch is no longer that one.
func RequireMergeInReach(ctx context.Context, worktreeID string) (string, error) {
	reach, caller, err := reachOf(ctx)
	if err != nil {
		return "", err
	}
	return reach.RequireMerge(ctx, caller, worktreeID)
}
