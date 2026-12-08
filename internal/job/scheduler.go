package job

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// JobScheduler runs every enabled job on its own interval. It knows no concrete job.
type JobScheduler struct {
	jobs     []IBackgroundJob
	settings BackgroundJobSettingsDomain
	logger   *slog.Logger
	running  sync.WaitGroup
}

// NewJobScheduler creates the scheduler over the jobs.
func NewJobScheduler(jobs []IBackgroundJob, settings BackgroundJobSettingsDomain, logger *slog.Logger) *JobScheduler {
	return &JobScheduler{jobs: jobs, settings: settings, logger: logger}
}

// Start launches one loop per job with a positive interval, unless the master switch is off. The first run comes after one
// interval. A failing run is logged and the loop carries on. The loops end when ctx ends.
func (s *JobScheduler) Start(ctx context.Context) {
	if !s.settings.Enabled() {
		return
	}
	for _, backgroundJob := range s.jobs {
		if backgroundJob.Interval() <= 0 {
			continue
		}
		s.running.Go(func() {
			ticker := time.NewTicker(backgroundJob.Interval())
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := backgroundJob.Run(ctx); err != nil {
						s.logger.Error("background job failed", "job", backgroundJob.Name(), "error", err)
					}
				}
			}
		})
	}
}

// Wait blocks until every loop has returned.
func (s *JobScheduler) Wait() {
	s.running.Wait()
}
