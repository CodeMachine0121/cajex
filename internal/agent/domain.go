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
)

const (
	// DefaultCommand is the program an agent runs when none is named.
	DefaultCommand = "claude"
	// ScrollbackCapacity is how many bytes of recent output each agent keeps.
	ScrollbackCapacity = 2 << 20

	minimumTerminalSide = 1
	maximumTerminalSide = 1000
	watcherBufferChunks = 256
	agentIdentityBytes  = 6
)

// AgentStatus is the life stage of an agent: starting, then running, then exited (final).
type AgentStatus string

const (
	AgentStatusStarting AgentStatus = "starting"
	AgentStatusRunning  AgentStatus = "running"
	AgentStatusExited   AgentStatus = "exited"
)

// ExitReason says why an agent is exited.
type ExitReason string

const (
	ExitReasonProcessExited        ExitReason = "process_exited"
	ExitReasonStopped              ExitReason = "stopped"
	ExitReasonInterruptedByRestart ExitReason = "interrupted_by_restart"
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
