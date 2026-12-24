package job

import (
	"context"
	"time"
)

// AgentWakeJob tries again to wake agents that did not begin, and gives up on those that cannot be woken.
type AgentWakeJob struct {
	checker  IAgentWakeChecker
	interval time.Duration
}

// NewAgentWakeJob creates the job running at the given interval.
func NewAgentWakeJob(checker IAgentWakeChecker, interval time.Duration) *AgentWakeJob {
	return &AgentWakeJob{checker: checker, interval: interval}
}

// Name identifies the job in logs.
func (j *AgentWakeJob) Name() string { return "agent-wake" }

// Interval is the time between runs.
func (j *AgentWakeJob) Interval() time.Duration { return j.interval }

// Run looks at every agent being woken.
func (j *AgentWakeJob) Run(ctx context.Context) error {
	return j.checker.FollowUpTries(ctx)
}
