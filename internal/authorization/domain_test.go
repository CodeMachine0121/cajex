package authorization

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProcessLineageVo_CandidateIDs(t *testing.T) {
	tests := []struct {
		name     string
		lineage  ProcessLineageVo
		expected []int
	}{
		{
			name:     "process, group, session and ancestors in that order",
			lineage:  ProcessLineageVo{ProcessID: 40, ProcessGroupID: 30, SessionID: 20, AncestorIDs: []int{35, 20, 10}, Known: true},
			expected: []int{40, 30, 20, 35, 10},
		},
		{
			name:     "a process leading its own group and session is listed once",
			lineage:  ProcessLineageVo{ProcessID: 40, ProcessGroupID: 40, SessionID: 40, Known: true},
			expected: []int{40},
		},
		{
			name:     "init, the kernel and unread identifiers are left out",
			lineage:  ProcessLineageVo{ProcessID: 40, ProcessGroupID: 0, SessionID: 1, AncestorIDs: []int{1, -1}, Known: true},
			expected: []int{40},
		},
		{
			name:     "an unknown process has none",
			lineage:  ProcessLineageVo{},
			expected: []int{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.lineage.CandidateIDs())
		})
	}
}

func TestCallerPolicyDomain_Classify(t *testing.T) {
	const daemonProcessID = 70
	known := ProcessLineageVo{ProcessID: 40, AncestorIDs: []int{30, 20}, Known: true}
	daemonHelper := ProcessLineageVo{ProcessID: 90, AncestorIDs: []int{80, daemonProcessID, 20}, Known: true}
	tests := []struct {
		name           string
		lineage        ProcessLineageVo
		workingAgentID string
		inTerminal     bool
		hasToken       bool
		expected       CallerVo
	}{
		{name: "an unknown process is an agent with no agent, even without a token", lineage: ProcessLineageVo{}, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}},
		{name: "an unknown process with a token is an agent with no agent", lineage: ProcessLineageVo{}, hasToken: true, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}},
		{name: "a process in a live agent's work is that agent", lineage: known, workingAgentID: "a1", expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1", Source: CallerSourceAgentWork}},
		{name: "a process in a live agent's work with a token is still that agent", lineage: known, workingAgentID: "a1", hasToken: true, expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1", Source: CallerSourceAgentWork}},
		{name: "a program the Daemon runs is an agent with no agent", lineage: daemonHelper, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}},
		{name: "a program the Daemon runs in an agent's work is that agent", lineage: daemonHelper, workingAgentID: "a1", expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1", Source: CallerSourceAgentWork}},
		{name: "a command run in a Terminal is the Developer", lineage: daemonHelper, inTerminal: true, expected: CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}},
		{name: "a command run in a Terminal with a token is an agent with no agent", lineage: daemonHelper, inTerminal: true, hasToken: true, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}},
		{name: "a token from outside every agent's work is an agent with no agent", lineage: known, hasToken: true, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}},
		{name: "anything else is the Developer", lineage: known, expected: CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}},
		{name: "a program the Daemon ran that its parent left behind is still a helper by its process group", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: daemonProcessID, SessionID: 10, Known: true}, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}},
		{name: "a program in the Daemon's session is a helper", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: 40, SessionID: daemonProcessID, Known: true}, expected: CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}},
		{name: "the Daemon calling itself is not its own helper", lineage: ProcessLineageVo{ProcessID: daemonProcessID, ProcessGroupID: daemonProcessID, SessionID: 10, AncestorIDs: []int{20}, Known: true}, expected: CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}},
		{name: "a left-behind program in a Terminal is the Developer", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: daemonProcessID, Known: true}, inTerminal: true, expected: CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}},
	}
	policy := NewCallerPolicyDomain(nil, nil, daemonProcessID)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, policy.Classify(CallerEvidenceVo{
				Lineage: tt.lineage, WorkingAgentID: tt.workingAgentID, InTerminal: tt.inTerminal, HasToken: tt.hasToken,
			}))
		})
	}
}

func TestCallerPolicyDomain_Decide(t *testing.T) {
	agentServices := []string{"cajex.health.v1.HealthService", "cajex.orchestrator.v1.OrchestratorService"}
	subtreeProcedures := []string{"/cajex.agent.v1.AgentService/StopAgent", "/cajex.worktree.v1.WorktreeService/MergeWorktree"}
	developer := CallerVo{Kind: CallerKindDeveloper, Source: CallerSourceDeveloper}
	agentCaller := CallerVo{Kind: CallerKindAgent, AgentID: "a1", Source: CallerSourceAgentWork}
	tokenCaller := CallerVo{Kind: CallerKindAgent, Source: CallerSourceToken}
	daemonHelper := CallerVo{Kind: CallerKindAgent, Source: CallerSourceDaemonHelper}
	unknownCaller := CallerVo{Kind: CallerKindAgent, Source: CallerSourceUnknown}

	tests := []struct {
		name      string
		caller    CallerVo
		procedure string
		expected  AccessVerdict
	}{
		{name: "the Developer may start an agent", caller: developer, procedure: "/cajex.agent.v1.AgentService/StartAgent", expected: AccessAllowed},
		{name: "the Developer may stop any agent without a subtree check", caller: developer, procedure: "/cajex.agent.v1.AgentService/StopAgent", expected: AccessAllowed},
		{name: "the Developer may call anything, even an odd path", caller: developer, procedure: "/whatever", expected: AccessAllowed},
		{name: "an agent may ask for a Health Check", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/Check", expected: AccessAllowed},
		{name: "an agent may use an agent tool", caller: agentCaller, procedure: "/cajex.orchestrator.v1.OrchestratorService/SpawnAgent", expected: AccessAllowed},
		{name: "an agent with no agent may use an agent tool", caller: unknownCaller, procedure: "/cajex.orchestrator.v1.OrchestratorService/ReadInbox", expected: AccessAllowed},
		{name: "an agent may stop an agent of its subtree", caller: agentCaller, procedure: "/cajex.agent.v1.AgentService/StopAgent", expected: AccessSubtree},
		{name: "an agent may merge a worktree of its subtree", caller: agentCaller, procedure: "/cajex.worktree.v1.WorktreeService/MergeWorktree", expected: AccessSubtree},
		{name: "a token from outside every agent's work may act on its agent's subtree", caller: tokenCaller, procedure: "/cajex.agent.v1.AgentService/StopAgent", expected: AccessSubtree},
		{name: "a program the Daemon runs has no subtree", caller: daemonHelper, procedure: "/cajex.agent.v1.AgentService/StopAgent", expected: AccessDenied},
		{name: "a caller that cannot be identified has no subtree", caller: unknownCaller, procedure: "/cajex.agent.v1.AgentService/StopAgent", expected: AccessDenied},
		{name: "an agent may not start an agent", caller: agentCaller, procedure: "/cajex.agent.v1.AgentService/StartAgent", expected: AccessDenied},
		{name: "an agent may not freeze a project", caller: agentCaller, procedure: "/cajex.agent.v1.AgentService/FreezeProjects", expected: AccessDenied},
		{name: "an agent may not read the Developer's messages", caller: agentCaller, procedure: "/cajex.orchestrator.v1.MessageService/ListMessages", expected: AccessDenied},
		{name: "a subtree procedure with a trailing segment is refused", caller: agentCaller, procedure: "/cajex.agent.v1.AgentService/StopAgent/x", expected: AccessDenied},
		{name: "a service name that only starts like an allowed one is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthServiceX/Check", expected: AccessDenied},
		{name: "a path without a method is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/", expected: AccessDenied},
		{name: "a path with only a service is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService", expected: AccessDenied},
		{name: "a path with more segments is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/Check/more", expected: AccessDenied},
		{name: "a path climbing out of the service is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/..", expected: AccessDenied},
		{name: "a relative path is refused", caller: agentCaller, procedure: "cajex.health.v1.HealthService/Check", expected: AccessDenied},
		{name: "the root is refused", caller: agentCaller, procedure: "/", expected: AccessDenied},
	}
	policy := NewCallerPolicyDomain(agentServices, subtreeProcedures, 70)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, policy.Decide(tt.caller, tt.procedure))
		})
	}

	t.Run("the lists given are copied, so changing them later grants nothing", func(t *testing.T) {
		services := []string{"cajex.health.v1.HealthService"}
		procedures := []string{"/cajex.agent.v1.AgentService/StopAgent"}
		copied := NewCallerPolicyDomain(services, procedures, 70)
		services[0] = "cajex.agent.v1.AgentService"
		procedures[0] = "/cajex.agent.v1.AgentService/FreezeProjects"

		assert.Equal(t, AccessDenied, copied.Decide(agentCaller, "/cajex.agent.v1.AgentService/StartAgent"))
		assert.Equal(t, AccessDenied, copied.Decide(agentCaller, "/cajex.agent.v1.AgentService/FreezeProjects"))
	})
}

func TestReachDomain(t *testing.T) {
	shop := []AgentNodeVo{
		{AgentID: "r", ProjectID: "shop"},
		{AgentID: "h1", ParentAgentID: "r", ProjectID: "shop"},
		{AgentID: "h2", ParentAgentID: "r", ProjectID: "shop"},
		{AgentID: "g", ParentAgentID: "h1", ProjectID: "shop"},
		{AgentID: "s", ProjectID: "shop"},
		{AgentID: "t", ParentAgentID: "s", ProjectID: "shop"},
		// A record naming a parent of another project never joins the subtree.
		{AgentID: "x", ParentAgentID: "r", ProjectID: "blog"},
	}
	tests := []struct {
		name     string
		root     string
		nodes    []AgentNodeVo
		agents   map[string]bool
		projects map[string]bool
	}{
		{
			name: "a Root Agent reaches itself and every agent below it",
			root: "r", nodes: shop,
			agents:   map[string]bool{"r": true, "h1": true, "h2": true, "g": true, "s": false, "t": false, "x": false, "": false},
			projects: map[string]bool{"shop": true, "blog": false, "": false},
		},
		{
			name: "a Sub-agent reaches itself and its own Sub-agents, not its sibling or its parent",
			root: "h1", nodes: shop,
			agents: map[string]bool{"h1": true, "g": true, "h2": false, "r": false},
		},
		{
			name: "an agent that spawned nobody reaches only itself",
			root: "h2", nodes: shop,
			agents: map[string]bool{"h2": true, "r": false, "h1": false},
		},
		{
			name: "an unknown agent reaches nothing",
			root: "ghost", nodes: shop,
			agents:   map[string]bool{"ghost": false, "r": false},
			projects: map[string]bool{"shop": false},
		},
		{
			name: "no agent reaches nothing",
			root: "", nodes: shop,
			agents: map[string]bool{"": false, "r": false},
		},
		{
			name:   "links that loop do not loop the walk",
			root:   "a",
			nodes:  []AgentNodeVo{{AgentID: "a", ParentAgentID: "b", ProjectID: "p"}, {AgentID: "b", ParentAgentID: "a", ProjectID: "p"}},
			agents: map[string]bool{"a": true, "b": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reach := NewReachDomain(tt.root, tt.nodes)

			for agentID, expected := range tt.agents {
				assert.Equal(t, expected, reach.IncludesAgent(agentID), "agent %q", agentID)
			}
			for projectID, expected := range tt.projects {
				assert.Equal(t, expected, reach.IncludesProject(projectID), "project %q", projectID)
			}
		})
	}
}

func TestReachDomain_IncludesWorktree(t *testing.T) {
	nodes := []AgentNodeVo{
		{AgentID: "r", ProjectID: "shop"},
		{AgentID: "h", ParentAgentID: "r", ProjectID: "shop"},
		{AgentID: "s", ProjectID: "shop"},
	}
	cutForChild := CutWorktreeVo{AgentID: "h", CheckoutPath: "/repo/.worktrees/wt-1"}
	tests := []struct {
		name     string
		cut      CutWorktreeVo
		workers  []string
		expected bool
	}{
		{name: "cut for a Sub-agent nobody works in", cut: cutForChild, workers: []string{}, expected: true},
		{name: "cut for a Sub-agent that still works in it", cut: cutForChild, workers: []string{"h"}, expected: true},
		{name: "cut for a Sub-agent and shared with an agent outside the subtree", cut: cutForChild, workers: []string{"h", "s"}, expected: false},
		{name: "cut for an agent outside the subtree", cut: CutWorktreeVo{AgentID: "s", CheckoutPath: "/w"}, workers: []string{}, expected: false},
		{name: "cut for nobody", cut: CutWorktreeVo{}, workers: []string{}, expected: false},
	}
	reach := NewReachDomain("r", nodes)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, reach.IncludesWorktree(tt.cut, tt.workers))
		})
	}
}
