package authorization

import (
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// ErrDeveloperOnly refuses an agent's call to a Developer action.
var ErrDeveloperOnly = domainerror.New(domainerror.PermissionDenied, "this action is for the Developer only")

// CallerPolicyDomain decides who is calling and what that caller may reach. Agents may reach only the listed
// services; the Developer may reach everything.
type CallerPolicyDomain struct {
	agentServices   []string
	daemonProcessID int
}

// NewCallerPolicyDomain creates the policy; agentServices are the full Connect service names agents may call and
// daemonProcessID is the Daemon's own process, whose helpers are never the Developer.
func NewCallerPolicyDomain(agentServices []string, daemonProcessID int) CallerPolicyDomain {
	return CallerPolicyDomain{agentServices: append([]string(nil), agentServices...), daemonProcessID: daemonProcessID}
}

// Classify decides who made a call: an unidentified process is treated as an agent (fail closed); a process in a live
// agent's work is that agent; a program the Daemon runs outside a live Terminal (the Daemon is its ancestor, process
// group or session) is an agent, as it runs repository content agents control, though the Daemon itself is not; a call
// carrying an Agent Token is an agent; anything else is the Developer.
func (p CallerPolicyDomain) Classify(lineage ProcessLineageVo, processAgentID string, found bool, inTerminal bool, hasToken bool) CallerVo {
	switch {
	case !lineage.Known:
		return CallerVo{Kind: CallerKindAgent}
	case found:
		return CallerVo{Kind: CallerKindAgent, AgentID: processAgentID}
	case lineage.ProcessID != p.daemonProcessID && slices.Contains(lineage.CandidateIDs(), p.daemonProcessID) && !inTerminal:
		return CallerVo{Kind: CallerKindAgent}
	case hasToken:
		return CallerVo{Kind: CallerKindAgent}
	default:
		return CallerVo{Kind: CallerKindDeveloper}
	}
}

// Allows reports whether the caller may call the procedure, a request path of the form /<service>/<method>.
func (p CallerPolicyDomain) Allows(caller CallerVo, procedure string) bool {
	if caller.Kind == CallerKindDeveloper {
		return true
	}
	segments := strings.Split(procedure, "/")
	if len(segments) != 3 || segments[0] != "" || slices.Contains([]string{"", ".", ".."}, segments[2]) {
		return false
	}
	return slices.Contains(p.agentServices, segments[1])
}
