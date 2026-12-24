package job

import (
	"context"
	"log/slog"
	"time"
)

// scheduledJob is one job on its interval.
type scheduledJob struct {
	job    IBackgroundJob
	logger *slog.Logger
}

// RunUntilDone runs the job after every interval until ctx ends. A failing run is logged and the next one still comes.
func (s scheduledJob) RunUntilDone(ctx context.Context) {
	ticker := time.NewTicker(s.job.Interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.job.Run(ctx); err != nil {
				s.logger.Error("background job failed", "job", s.job.Name(), "error", err)
			}
		}
	}
}
