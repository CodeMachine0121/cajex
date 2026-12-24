// Package agent runs programs as agents: it starts them in their own terminal, remembers their recent output,
// lets watchers follow it and stops them with everything they started.
package agent

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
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
	ErrAgentWaiting            = domainerror.New(domainerror.FailedPrecondition, "agent is waiting in the Spawn Queue")
	ErrAgentFrozen             = domainerror.New(domainerror.FailedPrecondition, "agent is frozen")
	ErrTypingToItself          = domainerror.New(domainerror.PermissionDenied, "an agent cannot type to itself")
	ErrNothingToType           = domainerror.New(domainerror.InvalidArgument, "text is required")
	ErrWatcherTooSlow          = domainerror.New(domainerror.ResourceExhausted, "watcher fell behind and was disconnected")
	ErrDaemonStopping          = domainerror.New(domainerror.FailedPrecondition, "daemon is stopping")
	ErrProjectFrozen           = domainerror.New(domainerror.FailedPrecondition, "project is frozen")
	ErrFreezeTargetRequired    = domainerror.New(domainerror.InvalidArgument, "name a project or all projects")
	ErrAgentNotResumable       = domainerror.New(domainerror.FailedPrecondition, "agent cannot be resumed")
	ErrProgramSessionInvalid   = domainerror.New(domainerror.InvalidArgument, "program session id is not valid")
	ErrReportOriginNotProgram  = domainerror.New(domainerror.PermissionDenied, "the report does not come from the agent's own program")
)

const (
	// EnvironmentToken is the setting that carries an agent's Agent Token. Every agent receives it; every other program
	// the Daemon starts (a Terminal's shell) has it cleared, so it can never act as an agent.
	EnvironmentToken = "CAJEX_AGENT_TOKEN" // #nosec G101 -- the name of an environment variable, not a credential
	// ScrollbackCapacity is how many bytes of recent output each agent keeps.
	ScrollbackCapacity = 2 << 20
	// KeptEndedOutputCount is how many of the most recently ended agents keep their output for a later watch.
	KeptEndedOutputCount = 20

	minimumTerminalSide           = 1
	maximumTerminalSide           = 1000
	watcherBufferChunks           = 256
	agentIdentityBytes            = 6
	maximumProgramSessionIDLength = 128
	// scriptInterpreter runs an Agent Program that is installed as a script starting the real one.
	scriptInterpreter = "node"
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
	ExitReasonDaemonStopped        ExitReason = "daemon_stopped"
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

// ProgramSessionIDVo is a conversation id a program reported: 1–128 ASCII chars, [A-Za-z0-9] first, then [A-Za-z0-9._:-].
type ProgramSessionIDVo struct {
	value string
}

// NewProgramSessionIDVo validates a reported Program Session id; anything that could look like a flag or is empty/too
// long is refused with ErrProgramSessionInvalid.
func NewProgramSessionIDVo(raw string) (ProgramSessionIDVo, error) {
	if len(raw) == 0 || len(raw) > maximumProgramSessionIDLength {
		return ProgramSessionIDVo{}, ErrProgramSessionInvalid
	}
	for index := range len(raw) {
		ch := raw[index]
		alnum := ('A' <= ch && ch <= 'Z') || ('a' <= ch && ch <= 'z') || ('0' <= ch && ch <= '9')
		extra := index > 0 && (ch == '.' || ch == '_' || ch == ':' || ch == '-')
		if !alnum && !extra {
			return ProgramSessionIDVo{}, ErrProgramSessionInvalid
		}
	}
	return ProgramSessionIDVo{value: raw}, nil
}

// String is the validated conversation id.
func (v ProgramSessionIDVo) String() string {
	return v.value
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
	queuedAt         *time.Time
	exitedAt         *time.Time
	parentAgentID    string
	spawnDepth       int
	role             string
	model            string
	program          agentprogram.AgentProgramKind
	// unsupportedProgram marks an agent recorded before Agent Programs were known that ran none of them.
	unsupportedProgram bool
	permissionLevel    agentprogram.PermissionLevel
	task               string
	programSessionID   string
	boardID            string
	// hosted is true while the agent's process is a host of Cajex that runs the program below itself.
	hosted bool
}

// NewAgentDomain validates the request, takes the checked launch (program, options, model, level), fills in the
// defaults and gives the agent a new identity; it starts as starting. The agent runs the launch's program with the
// Developer's options for it, then its own arguments.
func NewAgentDomain(dto StartAgentDto, launch agentprogram.ProgramLaunchVo, now time.Time) (*AgentDomain, error) {
	if dto.ProjectID == "" {
		return nil, ErrProjectRequired
	}
	name := dto.Name
	if name == "" {
		name = filepath.Base(launch.Executable)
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
		command:          launch.Executable,
		arguments:        append(slices.Clone(launch.Options), dto.Arguments...),
		environment:      dto.Environment,
		size:             size,
		status:           AgentStatusStarting,
		createdAt:        now,
		parentAgentID:    dto.ParentAgentID,
		spawnDepth:       dto.SpawnDepth,
		role:             dto.Role,
		model:            launch.Model,
		program:          launch.Kind,
		permissionLevel:  launch.PermissionLevel,
		task:             dto.Task,
	}, nil
}

// AssignProject records the project the agent belongs to once it has been resolved to its identifier.
func (a *AgentDomain) AssignProject(projectID string) {
	a.projectID = projectID
}

// AssignBoard records the Board the agent belongs to.
func (a *AgentDomain) AssignBoard(boardID string) {
	a.boardID = boardID
}

// BoardID is the identifier of the Board the agent is on; empty for an agent started before Boards became flat.
func (a *AgentDomain) BoardID() string {
	return a.boardID
}

// LaunchRequest is what the launch preparer needs to know about this agent. An agent that already fixed a Program
// Session (so it has launched before and is now resuming, directly or after waiting in the queue) launches with
// Resume=true so its program continues that conversation without repeating its first task.
func (a *AgentDomain) LaunchRequest() LaunchDto {
	return LaunchDto{
		AgentID: a.id, ProjectID: a.projectID, SpawnDepth: a.spawnDepth, Program: a.program, Model: a.model,
		PermissionLevel: a.permissionLevel, Task: a.task, Arguments: slices.Clone(a.arguments), WorkingDirectory: a.workingDirectory, Environment: maps.Clone(a.environment),
		ProgramSessionID: a.programSessionID, Resume: a.programSessionID != "",
	}
}

// ProcessSpecWith is what the process proxy needs to start this agent: its program, or the host that runs it, with the
// additions' argument list;
// the additions' environment wins over the agent's.
func (a *AgentDomain) ProcessSpecWith(additions LaunchAdditionsDto) ProcessSpecDto {
	environment := make(map[string]string, len(a.environment)+len(additions.Environment))
	maps.Copy(environment, a.environment)
	maps.Copy(environment, additions.Environment)
	command, arguments := a.command, additions.Arguments
	if len(additions.Host) > 0 {
		command, arguments = additions.Host[0], slices.Concat(additions.Host[1:], []string{a.command}, additions.Arguments)
	}
	return ProcessSpecDto{
		Command:          command,
		Arguments:        arguments,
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

// Size is the terminal size the agent starts with.
func (a *AgentDomain) Size() TerminalSizeVo {
	return a.size
}

// ParentAgentID is the agent that started this one; empty for a Root Agent.
func (a *AgentDomain) ParentAgentID() string {
	return a.parentAgentID
}

// WorkingDirectory is the folder the agent runs in.
func (a *AgentDomain) WorkingDirectory() string {
	return a.workingDirectory
}

// IsActive reports whether the agent has not exited (queued, starting, running or frozen).
func (a *AgentDomain) IsActive() bool {
	return a.status == AgentStatusQueued || a.status == AgentStatusStarting ||
		a.status == AgentStatusRunning || a.status == AgentStatusFrozen
}

// IsInterrupted reports whether the agent exited because of a restart or Daemon stop.
func (a *AgentDomain) IsInterrupted() bool {
	return a.status == AgentStatusExited &&
		(a.exitReason == ExitReasonInterruptedByRestart || a.exitReason == ExitReasonDaemonStopped)
}

// IsResumable reports whether the Developer may resume this agent: exited due to a restart or Daemon stop, running a
// Resumable Agent Program, with a remembered Program Session.
func (a *AgentDomain) IsResumable() bool {
	return a.IsInterrupted() &&
		!a.unsupportedProgram &&
		a.program.Capabilities().Resumable &&
		a.programSessionID != ""
}

// NotResumableReason explains why an interrupted agent cannot be resumed; empty when it is resumable.
func (a *AgentDomain) NotResumableReason() string {
	if a.IsResumable() {
		return ""
	}
	if a.unsupportedProgram || !a.program.Capabilities().Resumable {
		name := cmp.Or(a.program.DisplayName(), string(a.program), "this program")
		return name + " cannot be resumed"
	}
	if a.programSessionID == "" {
		return "no conversation was recorded"
	}
	return "cannot be resumed"
}

// CompareResumeOrder orders parents before Sub-agents (lower Spawn Depth first), then oldest first, then by id.
func (a *AgentDomain) CompareResumeOrder(other *AgentDomain) int {
	if order := cmp.Compare(a.spawnDepth, other.spawnDepth); order != 0 {
		return order
	}
	if order := a.createdAt.Compare(other.createdAt); order != 0 {
		return order
	}
	return cmp.Compare(a.id, other.id)
}

func (a *AgentDomain) queueTime() time.Time {
	if a.queuedAt != nil {
		return *a.queuedAt
	}
	return a.createdAt
}

// CompareQueueOrder orders waiting agents by when they joined the Spawn Queue, then creation time, then id.
func (a *AgentDomain) CompareQueueOrder(other *AgentDomain) int {
	if order := a.queueTime().Compare(other.queueTime()); order != 0 {
		return order
	}
	if order := a.createdAt.Compare(other.createdAt); order != 0 {
		return order
	}
	return cmp.Compare(a.id, other.id)
}

// FixProgramSession records the Program Session fixed at the first launch; an already fixed session never changes.
func (a *AgentDomain) FixProgramSession(id string) {
	if a.programSessionID == "" && id != "" {
		a.programSessionID = id
	}
}

// ReportProgramSession takes a reported session when seq is newer than lastSeq (kept by the caller for the live
// agent). It returns changed=true only when the id differs from the current one; an older or equal seq is ignored
// (changed=false). Unsupported and non-Resumable programs ignore the report.
func (a *AgentDomain) ReportProgramSession(id ProgramSessionIDVo, seq, lastSeq int64) (changed bool) {
	if a.unsupportedProgram || !a.program.Capabilities().Resumable || seq <= lastSeq || a.programSessionID == id.value {
		return false
	}
	a.programSessionID = id.value
	return true
}

// RunBelowHost records whether the program was started below a host of Cajex instead of being the agent's process.
func (a *AgentDomain) RunBelowHost(hosted bool) {
	a.hosted = hosted
}

// HidesIdleness reports whether the agent's program has no hook for every way it comes to wait.
func (a *AgentDomain) HidesIdleness() bool {
	return !a.unsupportedProgram && a.program.Capabilities().HidesIdleness
}

// VerifyHookOrigin checks that a hook call came from this agent's own Agent Program. A named hook protocol must match
// the agent's Agent Program, and inside an agent's work a protocol is required. There the caller must be the agent's
// process (agentProcessID) itself, or be started by the agent's own program and not by a copy of it run beneath the
// agent; anything else is refused with ErrReportOriginNotProgram. Which process is the agent's own program:
//   - the agent's process, for most programs;
//   - for a program that runs its hooks in a second process of its own, also that one: a direct child of the agent's
//     process that runs the same executable;
//   - below a host, the host's direct child, or what a script launcher in that place started directly.
func (a *AgentDomain) VerifyHookOrigin(origin HookOriginVo, agentProcessID int) error {
	if origin.Protocol != "" && agentprogram.AgentProgramKind(origin.Protocol) != a.program {
		return ErrReportOriginNotProgram
	}
	if !origin.FromAgentWork {
		return nil
	}
	if origin.Protocol == "" {
		return ErrReportOriginNotProgram
	}
	if origin.CallerProcessID == agentProcessID && agentProcessID > 0 {
		return nil
	}
	agentIndex := slices.IndexFunc(origin.Ancestors, func(ancestor authorization.ProcessAncestorVo) bool {
		return ancestor.ProcessID == agentProcessID
	})
	if agentIndex < 0 || origin.Ancestors[agentIndex].Executable == "" {
		return ErrReportOriginNotProgram
	}
	// between are the processes from the caller's parent up to, not including, the agent's own program.
	between, program := origin.Ancestors[:agentIndex], origin.Ancestors[agentIndex]
	ownExecutables := []string{program.Executable}
	child := len(between) - 1
	switch {
	case a.hosted:
		ownExecutables = nil
		if child > 0 && filepath.Base(between[child].Executable) == scriptInterpreter {
			ownExecutables = append(ownExecutables, between[child].Executable)
			child--
		}
		if child < 0 || !a.program.IsRunBy(between[child].Executable) {
			return ErrReportOriginNotProgram
		}
		ownExecutables = append(ownExecutables, between[child].Executable, "")
		between = between[:child]
	case a.program.Capabilities().HookServer && child >= 0 && between[child].Executable == program.Executable:
		ownExecutables = append(ownExecutables, "")
		between = between[:child]
	}
	// A copy of the program further down is not the agent's; neither is, below a second process, what nobody can name.
	if slices.ContainsFunc(between, func(nearer authorization.ProcessAncestorVo) bool {
		return slices.Contains(ownExecutables, nearer.Executable) || (a.hosted && a.program.IsRunBy(nearer.Executable))
	}) {
		return ErrReportOriginNotProgram
	}
	return nil
}

// Resume turns a resumable agent back into a starting one: clears exit code, exit reason and exit time.
func (a *AgentDomain) Resume() error {
	if !a.IsResumable() {
		return a.notResumableError()
	}
	a.status = AgentStatusStarting
	a.exitCode = nil
	a.exitReason = ""
	a.exitedAt = nil
	return nil
}

func (a *AgentDomain) notResumableError() error {
	return ErrAgentNotResumable.Reworded(fmt.Sprintf("agent %s cannot be resumed", a.name))
}

// MarkQueued records that the agent waits in its project's Spawn Queue since now.
func (a *AgentDomain) MarkQueued(now time.Time) {
	a.status = AgentStatusQueued
	queuedAt := now
	a.queuedAt = &queuedAt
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
	a.queuedAt = nil
	a.exitedAt = &now
}

// MarkStartFailed records that a waiting agent's program could not be started.
func (a *AgentDomain) MarkStartFailed(now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = nil
	a.exitReason = ExitReasonStartFailed
	a.queuedAt = nil
	a.exitedAt = &now
}

// MarkRunning records that the program has started.
func (a *AgentDomain) MarkRunning() {
	a.status = AgentStatusRunning
	a.queuedAt = nil
}

// MarkExited records the end of the program with its exit code.
func (a *AgentDomain) MarkExited(code int, reason ExitReason, now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = &code
	a.exitReason = reason
	a.queuedAt = nil
	a.exitedAt = &now
}

// MarkInterrupted records that the daemon went away while the agent was active; there is no exit code.
func (a *AgentDomain) MarkInterrupted(now time.Time) {
	a.status = AgentStatusExited
	a.exitCode = nil
	a.exitReason = ExitReasonInterruptedByRestart
	a.queuedAt = nil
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
		QueuedAt:         a.queuedAt,
		ExitedAt:         a.exitedAt,
		ParentAgentID:    a.parentAgentID,
		SpawnDepth:       a.spawnDepth,
		Role:             a.role,
		Model:            a.model,
		Program:          a.recordedProgram(),
		PermissionLevel:  string(a.permissionLevel),
		Task:             a.task,
		ProgramSessionID: a.programSessionID,
		BoardID:          a.boardID,
	}
}

// ToDto turns the agent into the shape clients see.
func (a *AgentDomain) ToDto() AgentDto {
	return AgentDto{
		ID:                 a.id,
		ProjectID:          a.projectID,
		Name:               a.name,
		WorkingDirectory:   a.workingDirectory,
		Command:            a.command,
		Arguments:          a.arguments,
		Status:             a.status,
		ExitCode:           a.exitCode,
		ExitReason:         a.exitReason,
		CreatedAt:          a.createdAt,
		ExitedAt:           a.exitedAt,
		ParentAgentID:      a.parentAgentID,
		SpawnDepth:         a.spawnDepth,
		Role:               a.role,
		Model:              a.model,
		Program:            a.program,
		PermissionLevel:    a.permissionLevel,
		TurnReminder:       !a.unsupportedProgram && a.program.Capabilities().TurnReminder,
		UnsupportedProgram: a.unsupportedProgram,
		Resumable:          a.IsResumable(),
		BoardID:            a.boardID,
		Task:               a.task,
	}
}

// recordedProgram is the program id kept in the record; an unsupported program keeps none, so it is recognised from
// the command again.
func (a *AgentDomain) recordedProgram() string {
	if a.unsupportedProgram {
		return ""
	}
	return string(a.program)
}
