// Package agent runs programs as agents: it starts them in their own terminal, remembers their recent output,
// lets watchers follow it and stops them with everything they started.
package agent

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

// Business errors of the agent feature.
var (
	ErrProjectRequired         = domainerror.New(domainerror.InvalidArgument, "project is required")
	ErrWorkingDirectoryMissing = domainerror.New(domainerror.InvalidArgument, "working directory does not exist")
	ErrInvalidTerminalSize     = domainerror.New(domainerror.InvalidArgument, "invalid terminal size")
	ErrCannotStart             = domainerror.New(domainerror.FailedPrecondition, "cannot start program")
	ErrProjectNotOpen          = domainerror.New(domainerror.FailedPrecondition, "project is not open")
	ErrAgentNotFound           = domainerror.New(domainerror.NotFound, "agent not found")
	ErrAgentNotRunning         = domainerror.New(domainerror.FailedPrecondition, "agent is not running")
	ErrWatcherTooSlow          = domainerror.New(domainerror.ResourceExhausted, "watcher fell behind and was disconnected")
	ErrDaemonStopping          = domainerror.New(domainerror.FailedPrecondition, "daemon is stopping")
	ErrProjectFrozen           = domainerror.New(domainerror.FailedPrecondition, "project is frozen")
	ErrFreezeTargetRequired    = domainerror.New(domainerror.InvalidArgument, "name a project or all projects")
)

const (
	// DefaultCommand is the program an agent runs when none is named.
	DefaultCommand = "claude"
	// ScrollbackCapacity is how many bytes of recent output each agent keeps.
	ScrollbackCapacity = 2 << 20
	// KeptEndedOutputCount is how many of the most recently ended agents keep their output for a later watch.
	KeptEndedOutputCount = 20

	minimumTerminalSide = 1
	maximumTerminalSide = 1000
	watcherBufferChunks = 256
	agentIdentityBytes  = 6
)

// AgentStatus is the life stage of an agent: queued (waiting for a place), starting, running (or frozen), then exited (final).
type AgentStatus string

const (
	AgentStatusStarting AgentStatus = "starting"
	AgentStatusRunning  AgentStatus = "running"
	AgentStatusExited   AgentStatus = "exited"
	AgentStatusQueued   AgentStatus = "queued"
	AgentStatusFrozen   AgentStatus = "frozen"
)

// ExitReason says why an agent is exited.
type ExitReason string

const (
	ExitReasonProcessExited        ExitReason = "process_exited"
	ExitReasonStopped              ExitReason = "stopped"
	ExitReasonInterruptedByRestart ExitReason = "interrupted_by_restart"
	ExitReasonStartFailed          ExitReason = "start_failed"
)

// TerminalSizeVo is a terminal size in columns and rows.
type TerminalSizeVo struct {
	Columns uint32
	Rows    uint32
}

// DefaultTerminalSize is the size an agent gets when none is chosen.
var DefaultTerminalSize = TerminalSizeVo{Columns: 80, Rows: 24}

// NewTerminalSizeVo validates that both sides are between 1 and 1000.
func NewTerminalSizeVo(columns, rows uint32) (TerminalSizeVo, error) {
	if columns < minimumTerminalSide || columns > maximumTerminalSide || rows < minimumTerminalSide || rows > maximumTerminalSide {
		return TerminalSizeVo{}, ErrInvalidTerminalSize
	}
	return TerminalSizeVo{Columns: columns, Rows: rows}, nil
}

// AgentDomain is one agent and the rules of its life.
type AgentDomain struct {
	id               string
	projectID        string
	name             string
	workingDirectory string
	command          string
	arguments        []string
	environment      map[string]string
	size             TerminalSizeVo
	status           AgentStatus
	exitCode         *int
	exitReason       ExitReason
	createdAt        time.Time
	exitedAt         *time.Time
	parentAgentID    string
	spawnDepth       int
	role             string
}

// NewAgentDomain validates the request, fills in the defaults and gives the agent a new identity; it starts as starting.
func NewAgentDomain(dto StartAgentDto, now time.Time) (*AgentDomain, error) {
	if dto.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	command := dto.Command
	if command == "" {
		command = DefaultCommand
	}
	name := dto.Name
	if name == "" {
		name = filepath.Base(command)
	}
	size := DefaultTerminalSize
	if dto.Size != nil {
		size = *dto.Size
	}
	identity := make([]byte, agentIdentityBytes)
	if _, err := rand.Read(identity); err != nil {
		return nil, fmt.Errorf("generate agent identity: %w", err)
	}
	return &AgentDomain{
		id:               hex.EncodeToString(identity),
		projectID:        dto.ProjectID,
		name:             name,
		workingDirectory: dto.WorkingDirectory,
		command:          command,
		arguments:        dto.Arguments,
		environment:      dto.Environment,
		size:             size,
		status:           AgentStatusStarting,
		createdAt:        now,
		parentAgentID:    dto.ParentAgentID,
		spawnDepth:       dto.SpawnDepth,
		role:             dto.Role,
	}, nil
}

// AssignProject records the project the agent belongs to once it has been resolved to its identifier.
func (a *AgentDomain) AssignProject(projectID string) {
	a.projectID = projectID
}

// LaunchRequest is what the launch preparer needs to know about this agent.
func (a *AgentDomain) LaunchRequest() LaunchDto {
	return LaunchDto{AgentID: a.id, ProjectID: a.projectID, SpawnDepth: a.spawnDepth, Command: a.command}
}

// ProcessSpecWith is what the process proxy needs to start this agent: the additions' arguments come before the
// agent's own, and the additions' environment wins over the agent's.
func (a *AgentDomain) ProcessSpecWith(additions LaunchAdditionsDto) ProcessSpecDto {
	environment := make(map[string]string, len(a.environment)+len(additions.Environment))
	maps.Copy(environment, a.environment)
	maps.Copy(environment, additions.Environment)
	return ProcessSpecDto{
		Command:          a.command,
		Arguments:        append(slices.Clone(additions.Arguments), a.arguments...),
		WorkingDirectory: a.workingDirectory,
		Environment:      environment,
		Size:             a.size,
	}
}

// ID is the agent's identifier.
func (a *AgentDomain) ID() string {
	return a.id
}

// ProjectID is the identifier of the project the agent belongs to.
func (a *AgentDomain) ProjectID() string {
	return a.projectID
}

// MarkQueued records that the agent waits in its project's Spawn Queue.
func (a *AgentDomain) MarkQueued() {
	a.status = AgentStatusQueued
}

// MarkFrozen records that the agent's program is paused.
func (a *AgentDomain) MarkFrozen() {
	a.status = AgentStatusFrozen
}

// MarkThawed records that a paused program runs again.
func (a *AgentDomain) MarkThawed() {
	a.status = AgentStatusRunning
}

// IsFrozen reports whether the agent's program is paused.
func (a *AgentDomain) IsFrozen() bool {
	return a.status == AgentStatusFrozen
}

// IsQueued reports whether the agent still waits for a place.
func (a *AgentDomain) IsQueued() bool {
	return a.status == AgentStatusQueued
}

// MarkStoppedWhileQueued records that a waiting agent was stopped before its program ever ran.
func (a *AgentDomain) MarkStoppedWhileQueued(now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = nil
	a.exitReason = ExitReasonStopped
	a.exitedAt = &now
}

// MarkStartFailed records that a waiting agent's program could not be started.
func (a *AgentDomain) MarkStartFailed(now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = nil
	a.exitReason = ExitReasonStartFailed
	a.exitedAt = &now
}

// MarkRunning records that the program has started.
func (a *AgentDomain) MarkRunning() {
	a.status = AgentStatusRunning
}

// MarkExited records the end of the program with its exit code.
func (a *AgentDomain) MarkExited(code int, reason ExitReason, now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = &code
	a.exitReason = reason
	a.exitedAt = &now
}

// MarkInterrupted records that the daemon went away while the agent was active; there is no exit code.
func (a *AgentDomain) MarkInterrupted(now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = nil
	a.exitReason = ExitReasonInterruptedByRestart
	a.exitedAt = &now
}

// IsExited reports whether the agent has reached its final status.
func (a *AgentDomain) IsExited() bool {
	return a.status == AgentStatusExited
}

// WorksIn reports whether the agent starts in the folder or in a folder inside it.
func (a *AgentDomain) WorksIn(folder string) bool {
	workingDirectory, folder := filepath.Clean(a.workingDirectory), filepath.Clean(folder)
	return workingDirectory == folder || strings.HasPrefix(workingDirectory, strings.TrimSuffix(folder, string(filepath.Separator))+string(filepath.Separator))
}

// ToEntity turns the agent into its record.
func (a *AgentDomain) ToEntity() Agent {
	return Agent{
		ID:               a.id,
		ProjectID:        a.projectID,
		Name:             a.name,
		WorkingDirectory: a.workingDirectory,
		Command:          a.command,
		Arguments:        a.arguments,
		Status:           string(a.status),
		ExitCode:         a.exitCode,
		ExitReason:       string(a.exitReason),
		CreatedAt:        a.createdAt,
		ExitedAt:         a.exitedAt,
		ParentAgentID:    a.parentAgentID,
		SpawnDepth:       a.spawnDepth,
		Role:             a.role,
	}
}

// ToDto turns the agent into the shape clients see.
func (a *AgentDomain) ToDto() AgentDto {
	return AgentDto{
		ID:               a.id,
		ProjectID:        a.projectID,
		Name:             a.name,
		WorkingDirectory: a.workingDirectory,
		Command:          a.command,
		Arguments:        a.arguments,
		Status:           a.status,
		ExitCode:         a.exitCode,
		ExitReason:       a.exitReason,
		CreatedAt:        a.createdAt,
		ExitedAt:         a.exitedAt,
		ParentAgentID:    a.parentAgentID,
		SpawnDepth:       a.spawnDepth,
		Role:             a.role,
	}
}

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
}

// SpawnQueueDomain is the admission book of every project: how many agents are live, which projects are frozen and
// who waits for a place, first in first out. It is not safe for concurrent use; its owner guards it.
type SpawnQueueDomain struct {
	capacity int
	books    map[string]*projectBook
}

// NewSpawnQueueDomain creates an empty book; capacity is the most live agents a project may have, 0 for no limit.
func NewSpawnQueueDomain(capacity int) *SpawnQueueDomain {
	return &SpawnQueueDomain{capacity: capacity, books: map[string]*projectBook{}}
}

func (q *SpawnQueueDomain) book(projectID string) *projectBook {
	book, found := q.books[projectID]
	if !found {
		book = &projectBook{}
		q.books[projectID] = book
	}
	return book
}

func (q *SpawnQueueDomain) hasRoom(book *projectBook) bool {
	return q.capacity == 0 || book.live < q.capacity
}

// Admit decides about a new agent: a frozen project refuses it; a full project queues it when the caller allows
// waiting; otherwise it starts and counts as live at once.
func (q *SpawnQueueDomain) Admit(projectID string, queueWhenFull bool) (Admission, error) {
	book := q.book(projectID)
	if book.frozen {
		return 0, ErrProjectFrozen
	}
	if queueWhenFull && !q.hasRoom(book) {
		return AdmissionQueue, nil
	}
	book.live++
	return AdmissionStart, nil
}

// Enqueue puts the agent at the end of its project's line and returns its 1-based position.
func (q *SpawnQueueDomain) Enqueue(projectID string, agent *AgentDomain) int {
	book := q.book(projectID)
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
	book.live++
	return next, true
}

// Remove takes the agent out of its line and reports whether it was waiting.
func (q *SpawnQueueDomain) Remove(projectID, agentID string) bool {
	book := q.book(projectID)
	index := slices.IndexFunc(book.waiting, func(waiting *AgentDomain) bool { return waiting.id == agentID })
	if index < 0 {
		return false
	}
	book.waiting = slices.Delete(book.waiting, index, index+1)
	return true
}

// Position is the 1-based place of the agent in its line, 0 when it is not waiting.
func (q *SpawnQueueDomain) Position(projectID, agentID string) int {
	index := slices.IndexFunc(q.book(projectID).waiting, func(waiting *AgentDomain) bool { return waiting.id == agentID })
	return index + 1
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
	}
	return drained
}

// EndedOutputsDomain keeps the output of the most recently ended agents only, so a long-running daemon does not grow
// without limit. It is not safe for concurrent use; its owner guards it.
type EndedOutputsDomain struct {
	capacity int
	// order lists the kept agents oldest ended first.
	order []string
	byID  map[string]*ScrollbackDomain
}

// NewEndedOutputsDomain keeps the output of at most capacity ended agents.
func NewEndedOutputsDomain(capacity int) *EndedOutputsDomain {
	return &EndedOutputsDomain{capacity: capacity, byID: map[string]*ScrollbackDomain{}}
}

// Keep remembers the output of an agent that just ended and drops the oldest kept outputs beyond the capacity.
func (e *EndedOutputsDomain) Keep(id string, scrollback *ScrollbackDomain) {
	if _, kept := e.byID[id]; kept {
		e.order = slices.DeleteFunc(e.order, func(candidate string) bool { return candidate == id })
	}
	e.byID[id] = scrollback
	e.order = append(e.order, id)
	for len(e.order) > e.capacity {
		delete(e.byID, e.order[0])
		e.order = e.order[1:]
	}
}

// Find returns the kept output of an ended agent.
func (e *EndedOutputsDomain) Find(id string) (*ScrollbackDomain, bool) {
	scrollback, kept := e.byID[id]
	return scrollback, kept
}

// ScrollbackDomain keeps the newest output of one agent and fans live output out to its watchers.
type ScrollbackDomain struct {
	mutex    sync.Mutex
	capacity int
	ring     []byte
	start    int
	watchers map[*WatchDomain]struct{}
	closed   bool
}

// NewScrollbackDomain creates an empty scrollback that keeps at most capacity bytes.
func NewScrollbackDomain(capacity int) *ScrollbackDomain {
	return &ScrollbackDomain{capacity: capacity, watchers: map[*WatchDomain]struct{}{}}
}

// Write keeps the output (dropping the oldest bytes past capacity) and hands a copy to every watcher.
// A watcher whose buffer is full is disconnected with ErrWatcherTooSlow instead of slowing the others.
func (s *ScrollbackDomain) Write(p []byte) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed {
		return
	}
	switch room := s.capacity - len(s.ring); {
	case len(p) >= s.capacity:
		s.ring = append(s.ring[:0], p[len(p)-s.capacity:]...)
		s.start = 0
	case room >= len(p):
		s.ring = append(s.ring, p...)
	default:
		s.ring = append(s.ring, p[:room]...)
		overflow := p[room:]
		copied := copy(s.ring[s.start:], overflow)
		copy(s.ring, overflow[copied:])
		s.start = (s.start + len(overflow)) % s.capacity
	}
	for watcher := range s.watchers {
		chunk := append([]byte(nil), p...)
		select {
		case watcher.output <- chunk:
		default:
			watcher.err = ErrWatcherTooSlow
			close(watcher.output)
			delete(s.watchers, watcher)
		}
	}
}

// Watch returns the output kept so far and a watcher for what comes next, with no gap and no duplicate between them.
// Watching a closed scrollback returns the replay and an already ended watcher.
func (s *ScrollbackDomain) Watch() ([]byte, *WatchDomain) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	replay := append(append([]byte(nil), s.ring[s.start:]...), s.ring[:s.start]...)
	watcher := &WatchDomain{scrollback: s, output: make(chan []byte, watcherBufferChunks)}
	if s.closed {
		close(watcher.output)
		return replay, watcher
	}
	s.watchers[watcher] = struct{}{}
	return replay, watcher
}

// Close ends every watcher; the kept output stays available for later watchers.
func (s *ScrollbackDomain) Close() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for watcher := range s.watchers {
		close(watcher.output)
		delete(s.watchers, watcher)
	}
}

// WatchDomain is one watcher following an agent's live output.
type WatchDomain struct {
	scrollback *ScrollbackDomain
	output     chan []byte
	err        error
}

// Output delivers live chunks and is closed when the agent exits, the watcher stops or it falls behind.
func (w *WatchDomain) Output() <-chan []byte {
	return w.output
}

// Err explains why Output was closed: ErrWatcherTooSlow, or nil for a normal end. Read it after Output is closed.
func (w *WatchDomain) Err() error {
	w.scrollback.mutex.Lock()
	defer w.scrollback.mutex.Unlock()
	return w.err
}

// Stop leaves the watch; it never affects the agent.
func (w *WatchDomain) Stop() {
	w.scrollback.mutex.Lock()
	defer w.scrollback.mutex.Unlock()
	if _, watching := w.scrollback.watchers[w]; watching {
		delete(w.scrollback.watchers, w)
		close(w.output)
	}
}
