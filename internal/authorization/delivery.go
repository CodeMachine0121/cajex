package authorization

import (
	"context"
	"net"
	"net/http"

	"connectrpc.com/connect"
)

type lineageContextKey struct{}

type callerContextKey struct{}

// CallerGuard stands in front of every service of the daemon: it identifies the caller of each request and refuses
// agents everything but the services the policy lets them use.
type CallerGuard struct {
	processTree IProcessTreeProxy
	directory   ILiveAgentDirectory
	terminals   ILiveTerminalDirectory
	policy      CallerPolicyDomain
}

// NewCallerGuard creates the guard.
func NewCallerGuard(processTree IProcessTreeProxy, directory ILiveAgentDirectory, terminals ILiveTerminalDirectory, policy CallerPolicyDomain) *CallerGuard {
	return &CallerGuard{processTree: processTree, directory: directory, terminals: terminals, policy: policy}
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
		// A connection that was never identified has the zero lineage, which is unknown: fail closed.
		lineage, _ := request.Context().Value(lineageContextKey{}).(ProcessLineageVo)
		agentID, found, inTerminal := "", false, false
		if lineage.Known {
			candidates := lineage.CandidateIDs()
			agentID, found = g.directory.LiveAgentByProcessIDs(candidates)
			inTerminal = !found && g.terminals.HasLiveShellAmongProcessIDs(candidates)
		}
		caller := g.policy.Classify(lineage, agentID, found, inTerminal, request.Header.Get("Authorization") != "")
		if !g.policy.Allows(caller, request.URL.Path) {
			refusal := connect.NewError(connect.CodePermissionDenied, ErrDeveloperOnly)
			errorWriter := connect.NewErrorWriter()
			if errorWriter.IsSupported(request) {
				_ = errorWriter.Write(writer, request, refusal)
				return
			}
			http.Error(writer, ErrDeveloperOnly.Error(), http.StatusForbidden)
			return
		}
		next.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), callerContextKey{}, caller)))
	})
}

// CallerFromContext is the caller the guard decided on; without one the call is an agent's call with no agent
// (fail closed).
func CallerFromContext(ctx context.Context) CallerVo {
	caller, found := ctx.Value(callerContextKey{}).(CallerVo)
	if !found {
		return CallerVo{Kind: CallerKindAgent}
	}
	return caller
}
