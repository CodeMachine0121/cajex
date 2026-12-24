package agent

import (
	"slices"
	"time"
)

// Admission is what a project's Spawn Queue decides about a new agent.
type Admission int

const (
	// AdmissionStart means the agent may start now; it already counts as live.
	AdmissionStart Admission = iota + 1
	// AdmissionQueue means the agent must wait for a place.
	AdmissionQueue
)

type projectBook struct {
	live    int
	frozen  bool
	waiting []*AgentDomain
	// arrivals numbers the waiting agents in the order they joined the line; arrived is the last number given.
	arrivals map[string]uint64
	arrived  uint64
}

// SpawnQueueDomain is the admission book of every project: how many agents are live, which projects are frozen and
// who waits for a place, first in first out. It is not safe for concurrent use; its owner guards it.
type SpawnQueueDomain struct {
	capacity int
	books    map[string]*projectBook
	// lastQueuedAt is the latest moment at which an agent joined a line.
	lastQueuedAt time.Time
}

// NewSpawnQueueDomain creates an empty book; capacity is the most live agents a project may have, 0 for no limit.
func NewSpawnQueueDomain(capacity int) *SpawnQueueDomain {
	return &SpawnQueueDomain{capacity: capacity, books: map[string]*projectBook{}}
}

func (q *SpawnQueueDomain) book(projectID string) *projectBook {
	book, found := q.books[projectID]
	if !found {
		book = &projectBook{arrivals: map[string]uint64{}}
		q.books[projectID] = book
	}
	return book
}

func (q *SpawnQueueDomain) hasRoom(book *projectBook) bool {
	return q.capacity == 0 || book.live < q.capacity
}

// Admit decides about a new agent: a frozen project refuses it, a full project makes it wait; otherwise it starts and
// counts as live at once.
func (q *SpawnQueueDomain) Admit(projectID string) (Admission, error) {
	if book := q.book(projectID); !book.frozen && !q.hasRoom(book) {
		return AdmissionQueue, nil
	}
	return q.AdmitNow(projectID)
}

// AdmitNow decides about a new agent that does not wait: only a frozen project refuses it, a full one takes it too.
func (q *SpawnQueueDomain) AdmitNow(projectID string) (Admission, error) {
	book := q.book(projectID)
	if book.frozen {
		return 0, ErrProjectFrozen
	}
	book.live++
	return AdmissionStart, nil
}

// NextQueuedAt is the moment an agent joins a line now: later than that of every agent before it, even within the same
// clock tick, so the order of a line survives a restart.
func (q *SpawnQueueDomain) NextQueuedAt() time.Time {
	now := time.Now()
	if !now.After(q.lastQueuedAt) {
		return q.lastQueuedAt.Add(time.Nanosecond)
	}
	return now
}

// Enqueue puts the agent at the end of its project's line and returns its 1-based position.
func (q *SpawnQueueDomain) Enqueue(projectID string, agent *AgentDomain) int {
	if agent.queuedAt != nil && agent.queuedAt.After(q.lastQueuedAt) {
		q.lastQueuedAt = *agent.queuedAt
	}
	book := q.book(projectID)
	book.arrived++
	book.arrivals[agent.id] = book.arrived
	book.waiting = append(book.waiting, agent)
	return len(book.waiting)
}

// Release records that a live agent of the project ended or never started.
func (q *SpawnQueueDomain) Release(projectID string) {
	book := q.book(projectID)
	book.live = max(book.live-1, 0)
}

// NextToStart hands out the head of the line when the project is not frozen and has room; it then counts as live.
func (q *SpawnQueueDomain) NextToStart(projectID string) (*AgentDomain, bool) {
	book := q.book(projectID)
	if book.frozen || len(book.waiting) == 0 || !q.hasRoom(book) {
		return nil, false
	}
	next := book.waiting[0]
	book.waiting = book.waiting[1:]
	delete(book.arrivals, next.id)
	book.live++
	return next, true
}

// Remove takes the agent out of its line and reports whether it was waiting.
func (q *SpawnQueueDomain) Remove(projectID, agentID string) bool {
	_, _, removed := q.Take(projectID, agentID)
	return removed
}

// Take takes the agent out of its line and returns it with the number of its arrival in the line, which Restore
// needs; found is false when it was not waiting.
func (q *SpawnQueueDomain) Take(projectID, agentID string) (agent *AgentDomain, arrival uint64, found bool) {
	book := q.book(projectID)
	index := slices.IndexFunc(book.waiting, func(waiting *AgentDomain) bool { return waiting.id == agentID })
	if index < 0 {
		return nil, 0, false
	}
	agent, arrival = book.waiting[index], book.arrivals[agentID]
	book.waiting = slices.Delete(book.waiting, index, index+1)
	delete(book.arrivals, agentID)
	return agent, arrival, true
}

// Restore puts an agent that was taken out of its line back where its arrival places it: behind everyone who
// arrived before it and still waits, ahead of everyone who arrived after it.
func (q *SpawnQueueDomain) Restore(projectID string, agent *AgentDomain, arrival uint64) {
	book := q.book(projectID)
	index := slices.IndexFunc(book.waiting, func(waiting *AgentDomain) bool { return book.arrivals[waiting.id] > arrival })
	if index < 0 {
		index = len(book.waiting)
	}
	book.arrivals[agent.id] = arrival
	book.waiting = slices.Insert(book.waiting, index, agent)
}

// Position is the 1-based place of the agent in its line, 0 when it is not waiting.
func (q *SpawnQueueDomain) Position(projectID, agentID string) int {
	index := slices.IndexFunc(q.book(projectID).waiting, func(waiting *AgentDomain) bool { return waiting.id == agentID })
	return index + 1
}

// LiveOrWaitingCount is how many agents of the project are currently admitted (launching, running or frozen) or waiting
// in the Spawn Queue.
func (q *SpawnQueueDomain) LiveOrWaitingCount(projectID string) int {
	book, found := q.books[projectID]
	if !found {
		return 0
	}
	return book.live + len(book.waiting)
}

// Freeze marks the project frozen: it admits nothing and starts nobody from its line.
func (q *SpawnQueueDomain) Freeze(projectID string) {
	q.book(projectID).frozen = true
}

// Thaw lifts the freeze mark.
func (q *SpawnQueueDomain) Thaw(projectID string) {
	q.book(projectID).frozen = false
}

// IsFrozen reports whether the project is frozen.
func (q *SpawnQueueDomain) IsFrozen(projectID string) bool {
	return q.book(projectID).frozen
}

// FrozenProjectIDs lists the frozen projects, sorted.
func (q *SpawnQueueDomain) FrozenProjectIDs() []string {
	ids := []string{}
	for id, book := range q.books {
		if book.frozen {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// ProjectIDsWithAgents lists the projects that have live or waiting agents, sorted.
func (q *SpawnQueueDomain) ProjectIDsWithAgents() []string {
	ids := []string{}
	for id, book := range q.books {
		if book.live > 0 || len(book.waiting) > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// DrainAll empties every line and returns everyone who was waiting.
func (q *SpawnQueueDomain) DrainAll() []*AgentDomain {
	drained := []*AgentDomain{}
	for _, book := range q.books {
		drained = append(drained, book.waiting...)
		book.waiting = nil
		clear(book.arrivals)
	}
	return drained
}
