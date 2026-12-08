package job

import (
	"context"
	"time"
)

// WorktreeGarbageCollectionJob forgets worktrees whose folder disappeared.
type WorktreeGarbageCollectionJob struct {
	collector IWorktreeGarbageCollector
	interval  time.Duration
}

// NewWorktreeGarbageCollectionJob creates the job running at the given interval.
func NewWorktreeGarbageCollectionJob(collector IWorktreeGarbageCollector, interval time.Duration) *WorktreeGarbageCollectionJob {
	return &WorktreeGarbageCollectionJob{collector: collector, interval: interval}
}

// Name identifies the job in logs.
func (j *WorktreeGarbageCollectionJob) Name() string { return "worktree-garbage-collection" }

// Interval is the time between runs.
func (j *WorktreeGarbageCollectionJob) Interval() time.Duration { return j.interval }

// Run does one clean-up pass.
func (j *WorktreeGarbageCollectionJob) Run(ctx context.Context) error {
	_, err := j.collector.CollectGarbage(ctx)
	return err
}
