// Package authorization decides, for every request reaching the daemon, whether the Developer or an agent is calling,
// and keeps agents away from everything but the services they are allowed to use.
package authorization

import "slices"

// CallerKind says who is calling: the Developer or an agent.
type CallerKind string

const (
	// CallerKindDeveloper is any call that does not come from an agent's work and carries no Agent Token.
	CallerKindDeveloper CallerKind = "developer"
	// CallerKindAgent is a call from inside an agent's work, one carrying an Agent Token, or one of unknown origin.
	CallerKindAgent CallerKind = "agent"
)

// CallerVo is what the gate decided about one request.
type CallerVo struct {
	Kind CallerKind
	// AgentID is the agent whose work the call came from; empty when the call is an agent's call only because it
	// carries a token or because its origin is unknown.
	AgentID string
}

// ProcessLineageVo is what the operating system tells about the process at the other end of a connection.
type ProcessLineageVo struct {
	ProcessID      int
	ProcessGroupID int
	SessionID      int
	// AncestorIDs are the parent, the parent's parent and so on.
	AncestorIDs []int
	// Known is false when the process could not be identified.
	Known bool
}

// CandidateIDs are the process identifiers that may belong to an agent's program: the process, its group, its session
// and its ancestors, each once; identifiers of 1 and below (init, the kernel, unknown) are left out.
func (l ProcessLineageVo) CandidateIDs() []int {
	candidates := make([]int, 0, 3+len(l.AncestorIDs))
	for _, id := range append([]int{l.ProcessID, l.ProcessGroupID, l.SessionID}, l.AncestorIDs...) {
		if id > 1 && !slices.Contains(candidates, id) {
			candidates = append(candidates, id)
		}
	}
	return candidates
}
