// Package job runs the daemon's periodic background work.
package job

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// IBackgroundJob is one periodic piece of work.
type IBackgroundJob interface {
	Name() string
	// Interval is the time between runs; zero or negative means the job is off.
	Interval() time.Duration
	Run(ctx context.Context) error
}

// IWorktreeGarbageCollector forgets worktrees whose folder is gone.
type IWorktreeGarbageCollector interface {
	CollectGarbage(ctx context.Context) (worktree.GarbageCollectionDto, error)
}

// IQuietNoticeGiver tells Parent Agents about Sub-agents that have just been quiet for too long.
type IQuietNoticeGiver interface {
	GiveDueNotices(ctx context.Context) error
}

// IAgentWakeChecker looks at the agents being woken: it ends tries that came to nothing and begins the next ones.
type IAgentWakeChecker interface {
	FollowUpTries(ctx context.Context) error
}
