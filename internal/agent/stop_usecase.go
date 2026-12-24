package agent

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Stop ends an agent and everything it started: a polite request first, forced after the grace period or when ctx
// ends. A queued agent leaves its line and ends as stopped without ever running; an agent that is starting (admitted,
// or just taken out of its line, and not live yet) is stopped as soon as it is live. Stopping an exited agent changes
// nothing.
func (u *AgentUseCase) Stop(ctx context.Context, id string) (AgentDto, error) {
	live, _ := u.live.Lookup(id)
	giveUp := time.After(u.stopGracePeriod)
	for live == nil {
		record, err := u.repository.FindByID(ctx, id)
		// An agent enters the live set before it stops launching, so one that is neither after its record was read was
		// neither when it was read.
		nowLive, launching := u.live.Lookup(id)
		if nowLive != nil {
			live = nowLive
			break
		}
		switch {
		case errors.Is(err, ErrAgentNotFound) && launching:
			// Its program runs but its first record is still being written.
		case err != nil:
			return AgentDto{}, err
		case AgentStatus(record.Status) == AgentStatusExited:
			return u.describe(ctx, record.ToDomain())
		case AgentStatus(record.Status) == AgentStatusQueued:
			domain := record.ToDomain()
			withdrawn, err := u.live.Withdraw(ctx, domain)
			if err != nil {
				go u.startWaiting(domain.ProjectID())
				return AgentDto{}, err
			}
			if withdrawn {
				return u.describe(ctx, domain)
			}
			// It was taken out of its line at this very moment and is starting.
		case !launching:
			// An agent stays launching until it is live and stays live until its exit is recorded, so a record that
			// says it runs is stale (its exit could not be stored) or was read just before the exit was: there is
			// nothing left to stop, and the record is read again to report it as it now is.
			return u.Get(ctx, id)
		}
		// The agent is starting: stop it once it is live, or report it when its start failed. A queued record that does
		// not settle within the grace period (its state could not be stored) is reported as it is.
		select {
		case <-ctx.Done():
			return u.Get(context.WithoutCancel(ctx), id)
		case <-giveUp:
			return u.Get(ctx, id)
		case <-time.After(startRaceInterval):
		}
		live, _ = u.live.Lookup(id)
	}
	return u.stopLive(ctx, live, programStopRequested)
}

// stopLive ends a live agent, politely first, and returns it as recorded then. When the program already ended on its own,
// only its last output is awaited, or the end of ctx.
func (u *AgentUseCase) stopLive(ctx context.Context, live *runningAgent, kind programState) (AgentDto, error) {
	if live.RequestStop(kind) {
		_ = live.process.Signal(ProcessSignalTerminate)
		if u.live.IsPaused(live) {
			// A paused group must run to act on the request.
			_ = live.process.Signal(ProcessSignalResume)
		}
		live.AwaitEnd(ctx, u.stopGracePeriod)
	} else {
		select {
		case <-live.done:
		case <-ctx.Done():
		}
	}
	return u.Get(context.WithoutCancel(ctx), live.domain.ID())
}

// StopAll stops every running agent concurrently (recording them as ended by the Daemon stop, so resumable ones stay
// resumable) and waits for all of them, including those whose start was in progress; agents waiting in a Spawn Queue
// are drained from memory only so their records stay queued for the next start.
func (u *AgentUseCase) StopAll(ctx context.Context) {
	group := sync.WaitGroup{}
	for _, live := range u.live.BeginStopping() {
		group.Go(func() {
			if _, err := u.stopLive(ctx, live, programDaemonStopRequested); err != nil {
				slog.Error("stop agent", "agent", live.domain.ID(), "error", err)
			}
		})
	}
	group.Wait()
}
