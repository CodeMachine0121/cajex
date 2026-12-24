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

// CallerSource says why the caller is what it is; only a call from an agent's work or one carrying a token from
// outside every agent's work may act for an agent on its Agent Subtree.
type CallerSource string

const (
	// CallerSourceUnknown is a call whose process could not be identified.
	CallerSourceUnknown CallerSource = "unknown"
	// CallerSourceAgentWork is a call from inside a live agent's work.
	CallerSourceAgentWork CallerSource = "agentWork"
	// CallerSourceDaemonHelper is a call from a program the Daemon runs, outside every Terminal.
	CallerSourceDaemonHelper CallerSource = "daemonHelper"
	// CallerSourceToken is a call from outside every agent's work that carries an Agent Token.
	CallerSourceToken CallerSource = "token"
	// CallerSourceDeveloper is any other call.
	CallerSourceDeveloper CallerSource = "developer"
	// CallerSourceRemoteDevice is an authenticated call from a paired remote device over Tailscale.
	CallerSourceRemoteDevice CallerSource = "remoteDevice"
)

// CallerVo is what the gate decided about one request.
type CallerVo struct {
	Kind CallerKind
	// AgentID is the agent the call acts for: the agent whose work it came from, or, on a Subtree Action, the agent of
	// the token it carries. Empty when the call is an agent's call that belongs to no known agent.
	AgentID string
	Source  CallerSource
}

// CallerEvidenceVo is what is known about where a call came from.
type CallerEvidenceVo struct {
	Lineage ProcessLineageVo
	// WorkingAgentID is the live agent whose work the process is in; empty when it is in none.
	WorkingAgentID string
	// InTerminal is whether the process runs in one of the Developer's Terminals.
	InTerminal bool
	// HasToken is whether the call carries an Agent Token, valid or not.
	HasToken bool
}

// AccessVerdict is what the policy lets a caller do with one procedure.
type AccessVerdict int

const (
	// AccessDenied refuses the call before anything runs.
	AccessDenied AccessVerdict = iota
	// AccessAllowed lets the call through.
	AccessAllowed
	// AccessSubtree lets the call through only for a target in the caller's Agent Subtree; the handler checks it.
	AccessSubtree
)

// AgentNodeVo is one agent of a project as the agent tree knows it.
type AgentNodeVo struct {
	AgentID       string
	ParentAgentID string
	ProjectID     string
}

// MergeTargetVo is where a merge of a Worktree writes: its base branch, and the Worktree whose branch that is (empty
// when no Worktree owns it, as for the project folder's branch).
type MergeTargetVo struct {
	BaseBranch string
	WorktreeID string
}

// CutWorktreeVo is the agent a spawn cut a Worktree for, and the Worktree's folder.
type CutWorktreeVo struct {
	AgentID      string
	CheckoutPath string
}

// ProcessAncestorVo is one ancestor of a calling process, with its resolved executable identity (empty when unknown).
type ProcessAncestorVo struct {
	ProcessID  int
	Executable string
}

// ProcessLineageVo is what the operating system tells about the process at the other end of a connection.
type ProcessLineageVo struct {
	ProcessID      int
	ProcessGroupID int
	SessionID      int
	// AncestorIDs are the parent, the parent's parent and so on.
	AncestorIDs []int
	// Ancestors lists the same parent chain nearest first with each ancestor's executable identity.
	Ancestors []ProcessAncestorVo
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
