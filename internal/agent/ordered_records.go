package agent

import (
	"context"
	"log/slog"
	"sync"
)

// orderedRecords writes agent records outside the use case's lock and still keeps, per agent, the order in which the
// agent reached its states. A state is staged (numbered) while the use case's lock is held, so the numbers follow the
// order of the changes, and written after the lock is released; a write that finds a later state of the same agent
// already stored is skipped, so an older state never overwrites a newer one. Agents never wait for each other.
type orderedRecords struct {
	repository IAgentRepository
	mutex      sync.Mutex
	logs       map[string]*agentRecordLog
}

// agentRecordLog is the write order of one agent: the last number staged, the last number stored, whether the stored
// state is final, and how many staged states are not written yet. writeMutex lets one write of the agent run at a time.
type agentRecordLog struct {
	writeMutex sync.Mutex
	lastStaged uint64
	lastStored uint64
	isFinal    bool
	pending    int
}

// stagedRecord is one state of an agent waiting to be written; create is true for the agent's first record.
type stagedRecord struct {
	log    *agentRecordLog
	number uint64
	record Agent
	create bool
}

// unrecordedError says that an agent's state could not be stored, so the change was taken back; it reads like its cause.
type unrecordedError struct {
	cause error
}

func (e unrecordedError) Error() string { return e.cause.Error() }

func (e unrecordedError) Unwrap() error { return e.cause }

func newOrderedRecords(repository IAgentRepository) *orderedRecords {
	return &orderedRecords{repository: repository, logs: map[string]*agentRecordLog{}}
}

// stage numbers the agent's current state; the first state of an agent without a record creates it. The caller holds the
// lock that guards the agent's changes.
func (o *orderedRecords) stage(domain *AgentDomain) stagedRecord {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	log, found := o.logs[domain.ID()]
	if !found {
		log = &agentRecordLog{}
		o.logs[domain.ID()] = log
	}
	log.lastStaged++
	log.pending++
	create := !domain.recorded
	domain.recorded = true
	return stagedRecord{log: log, number: log.lastStaged, record: domain.ToEntity(), create: create}
}

// write stores the staged state unless a later state of the same agent is stored already. The agent's log is
// forgotten once nothing is pending and the agent has ended (or nothing of it was ever stored).
func (o *orderedRecords) write(ctx context.Context, staged stagedRecord) error {
	staged.log.writeMutex.Lock()
	var err error
	if staged.number > staged.log.lastStored {
		record := staged.record
		if staged.create {
			err = o.repository.Create(ctx, &record)
		} else {
			err = o.repository.Update(ctx, &record)
		}
		if err == nil {
			staged.log.lastStored = staged.number
			staged.log.isFinal = AgentStatus(record.Status) == AgentStatusExited
		}
	}
	staged.log.writeMutex.Unlock()

	o.mutex.Lock()
	defer o.mutex.Unlock()
	staged.log.pending--
	if staged.log.pending > 0 || o.logs[staged.record.ID] != staged.log {
		return err
	}
	// Nothing else of this agent is being written, so its write mutex is free.
	staged.log.writeMutex.Lock()
	forgettable := staged.log.isFinal || staged.log.lastStored == 0
	staged.log.writeMutex.Unlock()
	if forgettable {
		delete(o.logs, staged.record.ID)
	}
	return err
}

// writeAll writes states whose programs have already changed, so a failure can only be logged.
func (o *orderedRecords) writeAll(ctx context.Context, staged []stagedRecord, what string) {
	for _, one := range staged {
		if err := o.write(ctx, one); err != nil {
			slog.Error(what, "agent", one.record.ID, "error", err)
		}
	}
}
