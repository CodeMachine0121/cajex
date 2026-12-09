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
		processAgentID string
		found          bool
		inTerminal     bool
		hasToken       bool
		expected       CallerVo
	}{
		{name: "an unknown process is an agent with no agent, even without a token", lineage: ProcessLineageVo{}, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "an unknown process with a token is an agent with no agent", lineage: ProcessLineageVo{}, hasToken: true, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "a process in a live agent's work is that agent", lineage: known, processAgentID: "a1", found: true, expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1"}},
		{name: "a process in a live agent's work with a token is still that agent", lineage: known, processAgentID: "a1", found: true, hasToken: true, expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1"}},
		{name: "a program the Daemon runs is an agent with no agent", lineage: daemonHelper, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "a program the Daemon runs in an agent's work is that agent", lineage: daemonHelper, processAgentID: "a1", found: true, expected: CallerVo{Kind: CallerKindAgent, AgentID: "a1"}},
		{name: "a command run in a Terminal is the Developer", lineage: daemonHelper, inTerminal: true, expected: CallerVo{Kind: CallerKindDeveloper}},
		{name: "a command run in a Terminal with a token is an agent with no agent", lineage: daemonHelper, inTerminal: true, hasToken: true, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "a token from outside every agent's work is an agent with no agent", lineage: known, hasToken: true, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "anything else is the Developer", lineage: known, expected: CallerVo{Kind: CallerKindDeveloper}},
		{name: "a program the Daemon ran that its parent left behind is still a helper by its process group", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: daemonProcessID, SessionID: 10, Known: true}, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "a program in the Daemon's session is a helper", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: 40, SessionID: daemonProcessID, Known: true}, expected: CallerVo{Kind: CallerKindAgent}},
		{name: "the Daemon calling itself is not its own helper", lineage: ProcessLineageVo{ProcessID: daemonProcessID, ProcessGroupID: daemonProcessID, SessionID: 10, AncestorIDs: []int{20}, Known: true}, expected: CallerVo{Kind: CallerKindDeveloper}},
		{name: "a left-behind program in a Terminal is the Developer", lineage: ProcessLineageVo{ProcessID: 40, ProcessGroupID: daemonProcessID, Known: true}, inTerminal: true, expected: CallerVo{Kind: CallerKindDeveloper}},
	}
	policy := NewCallerPolicyDomain(nil, daemonProcessID)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, policy.Classify(tt.lineage, tt.processAgentID, tt.found, tt.inTerminal, tt.hasToken))
		})
	}
}

func TestCallerPolicyDomain_Allows(t *testing.T) {
	agentServices := []string{"cajex.health.v1.HealthService", "cajex.orchestrator.v1.OrchestratorService"}
	developer := CallerVo{Kind: CallerKindDeveloper}
	agentCaller := CallerVo{Kind: CallerKindAgent, AgentID: "a1"}
	anonymousAgent := CallerVo{Kind: CallerKindAgent}

	tests := []struct {
		name      string
		caller    CallerVo
		procedure string
		expected  bool
	}{
		{name: "the Developer may start an agent", caller: developer, procedure: "/cajex.agent.v1.AgentService/StartAgent", expected: true},
		{name: "the Developer may call anything, even an odd path", caller: developer, procedure: "/whatever", expected: true},
		{name: "an agent may ask for a Health Check", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/Check", expected: true},
		{name: "an agent may use an agent tool", caller: agentCaller, procedure: "/cajex.orchestrator.v1.OrchestratorService/SpawnAgent", expected: true},
		{name: "an agent with no agent may use an agent tool", caller: anonymousAgent, procedure: "/cajex.orchestrator.v1.OrchestratorService/ReadInbox", expected: true},
		{name: "an agent may not start an agent", caller: agentCaller, procedure: "/cajex.agent.v1.AgentService/StartAgent", expected: false},
		{name: "an agent may not merge a worktree", caller: agentCaller, procedure: "/cajex.worktree.v1.WorktreeService/MergeWorktree", expected: false},
		{name: "an agent may not read the Developer's messages", caller: agentCaller, procedure: "/cajex.orchestrator.v1.MessageService/ListMessages", expected: false},
		{name: "a service name that only starts like an allowed one is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthServiceX/Check", expected: false},
		{name: "a path without a method is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/", expected: false},
		{name: "a path with only a service is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService", expected: false},
		{name: "a path with more segments is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/Check/more", expected: false},
		{name: "a path climbing out of the service is refused", caller: agentCaller, procedure: "/cajex.health.v1.HealthService/..", expected: false},
		{name: "a relative path is refused", caller: agentCaller, procedure: "cajex.health.v1.HealthService/Check", expected: false},
		{name: "the root is refused", caller: agentCaller, procedure: "/", expected: false},
	}
	policy := NewCallerPolicyDomain(agentServices, 70)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, policy.Allows(tt.caller, tt.procedure))
		})
	}

	t.Run("the list given is copied, so changing it later grants nothing", func(t *testing.T) {
		services := []string{"cajex.health.v1.HealthService"}
		copied := NewCallerPolicyDomain(services, 70)
		services[0] = "cajex.agent.v1.AgentService"

		assert.False(t, copied.Allows(agentCaller, "/cajex.agent.v1.AgentService/StartAgent"))
	})
}
