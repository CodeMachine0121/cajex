package job

import (
	"context"
	"time"
)

// QuietNoticeJob tells Parent Agents about Sub-agents that went quiet.
type QuietNoticeJob struct {
	giver    IQuietNoticeGiver
	interval time.Duration
}

// NewQuietNoticeJob creates the job running at the given interval.
func NewQuietNoticeJob(giver IQuietNoticeGiver, interval time.Duration) *QuietNoticeJob {
	return &QuietNoticeJob{giver: giver, interval: interval}
}

// Name identifies the job in logs.
func (j *QuietNoticeJob) Name() string { return "quiet-notice" }

// Interval is the time between runs.
func (j *QuietNoticeJob) Interval() time.Duration { return j.interval }

// Run gives every notice that is due.
func (j *QuietNoticeJob) Run(ctx context.Context) error {
	return j.giver.GiveDueNotices(ctx)
}
