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
	return u.stop(ctx, id, false)
}

func (u *AgentUseCase) stop(ctx context.Context, id string, daemonStop bool) (AgentDto, error) {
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
		case AgentStatus(record.Status) != AgentStatusQueued && !launching:
			// An agent stays launching until it is live and stays live until its exit is recorded, so a record that
			// says it runs is stale (its exit could not be stored) or was read just before the exit was: there is
			// nothing left to stop, and the record is read again to report it as it now is.
			return u.Get(ctx, id)
		case AgentStatus(record.Status) == AgentStatusQueued:
			domain := record.ToDomain()
			u.live.mutex.Lock()
			waiting, arrival, removed := u.live.queue.Take(domain.ProjectID(), id)
			var staged stagedRecord
			if removed {
				domain.MarkStoppedWhileQueued(time.Now())
				staged = u.live.records.stage(domain)
			}
			u.live.mutex.Unlock()
			if removed {
				if err := u.live.records.write(ctx, staged); err != nil {
					// The stop is not recorded, so the agent keeps waiting where it was rather than stay "queued" in
					// the store while no line holds it. A Daemon that began stopping meanwhile has drained the lines:
					// its record is fixed by the next start's recovery.
					u.live.mutex.Lock()
					if !u.live.stopping {
						u.live.queue.Restore(domain.ProjectID(), waiting, arrival)
					}
					u.live.mutex.Unlock()
					go u.startWaiting(domain.ProjectID())
					return AgentDto{}, err
				}
				return u.describe(ctx, domain)
			}
			// It was taken out of its line at this very moment and is starting.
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
	if !live.requestStop(daemonStop) {
		// The program already ended on its own; only its output is still being collected.
		select {
		case <-live.done:
		case <-ctx.Done():
		}
		return u.Get(context.WithoutCancel(ctx), id)
	}
	_ = live.process.Signal(ProcessSignalTerminate)
	if u.live.IsPaused(live) {
		// A paused group must run to act on the request.
		_ = live.process.Signal(ProcessSignalResume)
	}
	select {
	case <-live.done:
	case <-time.After(u.stopGracePeriod):
	case <-ctx.Done():
	}
	select {
	case <-live.done:
	default:
		_ = live.process.Signal(ProcessSignalKill)
		<-live.done
	}
	return u.Get(context.WithoutCancel(ctx), id)
}

// StopAll stops every running agent concurrently (recording them as ended by the Daemon stop, so resumable ones stay
// resumable) and waits for all of them, including those whose start was in progress; agents waiting in a Spawn Queue
// are drained from memory only so their records stay queued for the next start.
func (u *AgentUseCase) StopAll(ctx context.Context) {
	u.live.mutex.Lock()
	u.live.stopping = true
	u.live.queue.DrainAll()
	u.live.mutex.Unlock()
	u.live.inFlight.Wait()

	u.live.mutex.Lock()
	ids := make([]string, 0, len(u.live.running))
	for id := range u.live.running {
		ids = append(ids, id)
	}
	u.live.mutex.Unlock()

	var group sync.WaitGroup
	for _, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := u.stop(ctx, id, true); err != nil {
				slog.Error("stop agent", "agent", id, "error", err)
			}
		}()
	}
	group.Wait()
}
