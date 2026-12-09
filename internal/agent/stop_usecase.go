package agent

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

// Stop ends an agent and everything it started: a polite request first, forced after the grace period or when ctx
// ends. A queued agent leaves its line and ends as stopped without ever running; an agent that is starting (admitted,
// or just taken out of its line, and not live yet) is stopped as soon as it is live. Stopping an exited agent changes
// nothing.
func (u *AgentUseCase) Stop(ctx context.Context, id string) (AgentDto, error) {
	live, found := u.liveAgent(id)
	giveUp := time.After(u.stopGracePeriod)
	for !found {
		record, err := u.repository.FindByID(ctx, id)
		// Live and launching are read together, after the record: an agent enters the live set before it stops
		// launching, so one that is neither now was neither when its record was read.
		u.mutex.Lock()
		live, found = u.running[id]
		launching := slices.Contains(slices.Collect(maps.Values(u.starting)), id)
		u.mutex.Unlock()
		if found {
			break
		}
		switch {
		case errors.Is(err, ErrAgentNotFound) && launching:
			// Its program runs but its first record is still being written.
		case err != nil:
			return AgentDto{}, err
		case AgentStatus(record.Status) == AgentStatusExited:
			return record.ToDomain().ToDto(), nil
		case AgentStatus(record.Status) != AgentStatusQueued && !launching:
			// An agent stays launching until it is live and stays live until its exit is recorded, so a record that
			// says it runs is stale (its exit could not be stored) or was read just before the exit was: there is
			// nothing left to stop, and the record is read again to report it as it now is.
			return u.Get(ctx, id)
		case AgentStatus(record.Status) == AgentStatusQueued:
			domain := record.ToDomain()
			u.mutex.Lock()
			waiting, arrival, removed := u.queue.Take(domain.ProjectID(), id)
			var staged stagedRecord
			if removed {
				domain.MarkStoppedWhileQueued(time.Now())
				staged = u.records.stage(domain, false)
			}
			u.mutex.Unlock()
			if removed {
				if err := u.records.write(ctx, staged); err != nil {
					// The stop is not recorded, so the agent keeps waiting where it was rather than stay "queued" in
					// the store while no line holds it. A Daemon that began stopping meanwhile has drained the lines:
					// its record is fixed by the next start's recovery.
					u.mutex.Lock()
					if !u.stopping {
						u.queue.Restore(domain.ProjectID(), waiting, arrival)
					}
					u.mutex.Unlock()
					go u.startWaiting(domain.ProjectID())
					return AgentDto{}, err
				}
				return domain.ToDto(), nil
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
		live, found = u.liveAgent(id)
	}
	if !live.requestStop() {
		// The program already ended on its own; only its output is still being collected.
		select {
		case <-live.done:
		case <-ctx.Done():
		}
		return u.Get(context.WithoutCancel(ctx), id)
	}
	_ = live.process.Signal(ProcessSignalTerminate)
	u.mutex.Lock()
	frozen := live.domain.IsFrozen()
	u.mutex.Unlock()
	if frozen {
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

// StopAll stops every agent concurrently and waits for all of them, including the ones whose start was in progress;
// agents still waiting in a Spawn Queue end as stopped without ever starting.
func (u *AgentUseCase) StopAll(ctx context.Context) {
	u.mutex.Lock()
	u.stopping = true
	now := time.Now()
	drained := []stagedRecord{}
	for _, waiting := range u.queue.DrainAll() {
		waiting.MarkStoppedWhileQueued(now)
		drained = append(drained, u.records.stage(waiting, false))
	}
	u.mutex.Unlock()
	u.records.writeAll(ctx, drained, "record queued agent stop")
	u.inFlight.Wait()

	u.mutex.Lock()
	ids := make([]string, 0, len(u.running))
	for id := range u.running {
		ids = append(ids, id)
	}
	u.mutex.Unlock()

	var group sync.WaitGroup
	for _, id := range ids {
		group.Add(1)
		go func() {
			defer group.Done()
			if _, err := u.Stop(ctx, id); err != nil {
				slog.Error("stop agent", "agent", id, "error", err)
			}
		}()
	}
	group.Wait()
}
