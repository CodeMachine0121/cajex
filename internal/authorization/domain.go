package authorization

import (
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// ErrDeveloperOnly refuses an agent's call to a Developer action.
var ErrDeveloperOnly = domainerror.New(domainerror.PermissionDenied, "this action is for the Developer only")

// ErrOutsideReach refuses an agent's Subtree Action whose target is outside its Agent Subtree. Unknown targets read
// the same, so nothing is revealed about what lies outside.
var ErrOutsideReach = domainerror.New(domainerror.PermissionDenied, "this action is for the Developer only, or for an agent on itself and the agents it started")

// CallerPolicyDomain decides who is calling and what that caller may reach. Agents may reach the listed services, and
// the listed subtree procedures on their own Agent Subtree; the Developer may reach everything.
type CallerPolicyDomain struct {
	agentServices     []string
	subtreeProcedures []string
	daemonProcessID   int
}

// NewCallerPolicyDomain creates the policy; agentServices are the full Connect service names agents may call,
// subtreeProcedures the full procedures (/<service>/<method>) an agent may call on its own Agent Subtree, and
// daemonProcessID the Daemon's own process, whose helpers are never the Developer.
func NewCallerPolicyDomain(agentServices, subtreeProcedures []string, daemonProcessID int) CallerPolicyDomain {
	return CallerPolicyDomain{
		agentServices:     slices.Clone(agentServices),
		subtreeProcedures: slices.Clone(subtreeProcedures),
		daemonProcessID:   daemonProcessID,
	}
}

// Classify decides who made a call: an unidentified process is treated as an agent (fail closed); a process in a live
// agent's work is that agent; a program the Daemon runs outside a live Terminal (the Daemon is its ancestor, process
// group or session) is an agent, as it runs repository content agents control, though the Daemon itself is not; a call
// carrying an Agent Token is an agent; anything else is the Developer.
func (p CallerPolicyDomain) Classify(evidence CallerEvidenceVo) CallerVo {
	lineage := evidence.Lineage
	switch {
	case !lineage.Known:
		return CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}
	case evidence.WorkingAgentID != "":
		return CallerVo{Kind: CallerKindAgent, AgentID: evidence.WorkingAgentID, Source: CallerSourceAgentWork}
	case lineage.ProcessID != p.daemonProcessID && slices.Contains(lineage.CandidateIDs(), p.daemonProcessID) && !evidence.InTerminal:
		return CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}
	case evidence.HasToken:
		return CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}
	default:
		return CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}
	}
}

// Decide says what the caller may do with the procedure, a request path of the form /<service>/<method>: the
// Developer anything; an agent its services, and the subtree procedures only when the call can belong to a known
// agent (from its work, or by a token from outside every agent's work); everything else is denied.
func (p CallerPolicyDomain) Decide(caller CallerVo, procedure string) AccessVerdict {
	if caller.Kind == CallerKindDeveloper {
		return AccessAllowed
	}
	segments := strings.Split(procedure, "/")
	if len(segments) != 3 || segments[0] != "" || slices.Contains([]string{"", ".", ".."}, segments[2]) {
		return AccessDenied
	}
	switch {
	case slices.Contains(p.agentServices, segments[1]):
		return AccessAllowed
	case slices.Contains(p.subtreeProcedures, procedure) && slices.Contains([]CallerSource{CallerSourceAgentWork, CallerSourceToken}, caller.Source):
		return AccessSubtree
	default:
		return AccessDenied
	}
}

// ReachDomain is what a caller may act on: everything for the Developer; for an agent, its Agent Subtree — itself and
// every agent it spawned, transitively — and the Worktrees cut for that subtree that no live outsider works in.
type ReachDomain struct {
	everything bool
	projectID  string
	members    []string
}

// NewReachDomain walks the Parent Agent links of the project's agents down from the root agent. An unknown root
// reaches nothing; a malformed cycle in the links cannot loop.
func NewReachDomain(rootAgentID string, projectAgents []AgentNodeVo) ReachDomain {
	rootIndex := slices.IndexFunc(projectAgents, func(node AgentNodeVo) bool { return node.AgentID == rootAgentID })
	if rootAgentID == "" || rootIndex < 0 {
		return ReachDomain{}
	}
	projectID := projectAgents[rootIndex].ProjectID
	members := []string{rootAgentID}
	for next := 0; next < len(members); next++ {
		for _, node := range projectAgents {
			if node.ParentAgentID == members[next] && node.ProjectID == projectID && !slices.Contains(members, node.AgentID) {
				members = append(members, node.AgentID)
			}
		}
	}
	return ReachDomain{projectID: projectID, members: members}
}

// IncludesAgent reports whether the caller may act on the agent.
func (r ReachDomain) IncludesAgent(agentID string) bool {
	return r.everything || (agentID != "" && slices.Contains(r.members, agentID))
}

// IncludesProject reports whether the caller may look into the project.
func (r ReachDomain) IncludesProject(projectID string) bool {
	return r.everything || (projectID != "" && projectID == r.projectID)
}

// IncludesWorktree reports whether the caller may act on a Worktree: it was cut for an agent of the subtree and every
// live agent working in it belongs to the subtree.
func (r ReachDomain) IncludesWorktree(cut CutWorktreeVo, liveWorkerIDs []string) bool {
	if r.everything {
		return true
	}
	return r.IncludesAgent(cut.AgentID) && !slices.ContainsFunc(liveWorkerIDs, func(worker string) bool { return !r.IncludesAgent(worker) })
}
