package agent

import (
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// StartAgentDto is what a client asks for when starting an agent.
type StartAgentDto struct {
	ProjectID        string
	Name             string
	WorkingDirectory string
	// Command names the Agent Program of a Root Agent: an id, a usual name or an exact place; empty is the default.
	Command string
	// Arguments are a Root Agent's own extra options, after the Developer's options for its program.
	Arguments []string
	// PermissionLevel is a Root Agent's chosen level; empty is auto.
	PermissionLevel string
	Environment     map[string]string
	// Size is nil when the client did not choose one.
	Size *TerminalSizeVo
	// ParentAgentID, SpawnDepth and Role are set only by the orchestrator; a root agent leaves them empty.
	ParentAgentID string
	SpawnDepth    int
	Role          string
	// Launch is set only by the orchestrator, which has already checked the spawner's choice; nil makes a Root Agent
	// whose Command and PermissionLevel are checked here.
	Launch *agentprogram.ProgramLaunchVo
	// Task is set only by the orchestrator: the Sub-agent's first message, which its program receives in its own form.
	Task string
	// QueueWhenFull is set only by the orchestrator: a full project makes the agent wait instead of refusing it.
	QueueWhenFull bool
	// Board is the name of the Board the agent joins (opened when missing). A Root Agent must name one; blank puts a
	// Sub-agent on its starter's Board.
	Board string
}

// FreezeDto names what to freeze or thaw: one project (id or name) or all of them, never both.
type FreezeDto struct {
	ProjectReference string
	AllProjects      bool
}

// FreezeResultDto says which projects were frozen or thawed and how many agents changed state.
type FreezeResultDto struct {
	ProjectIDs []string
	AgentCount int
}

// ResumeOutcome says how resuming one interrupted agent of a Project ended.
type ResumeOutcome string

const (
	ResumeOutcomeResumed      ResumeOutcome = "resumed"
	ResumeOutcomeQueued       ResumeOutcome = "queued"
	ResumeOutcomeNotResumable ResumeOutcome = "not_resumable"
	ResumeOutcomeFailed       ResumeOutcome = "failed"
)

// ResumedAgentDto is one agent handled by ResumeProject.
type ResumedAgentDto struct {
	Agent   AgentDto
	Outcome ResumeOutcome
	// Reason explains why the agent was not resumable or failed to start; empty for resumed and queued.
	Reason string
}

// ResumeProjectDto lists every interrupted agent ResumeProject considered, in the order handled.
type ResumeProjectDto struct {
	Agents []ResumedAgentDto
}

// AgentDto is the agent as clients see it.
type AgentDto struct {
	ID               string
	ProjectID        string
	Name             string
	WorkingDirectory string
	Command          string
	Arguments        []string
	Status           AgentStatus
	ExitCode         *int
	ExitReason       ExitReason
	CreatedAt        time.Time
	ExitedAt         *time.Time
	ParentAgentID    string
	SpawnDepth       int
	Role             string
	// QueuePosition is the 1-based place in the Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
	// Model is the model the spawning agent chose; empty when it chose none.
	Model string
	// Program is the Agent Program's id, or for an agent with an unsupported program the name of its command.
	Program         agentprogram.AgentProgramKind
	PermissionLevel agentprogram.PermissionLevel
	// ReceivesTurnReminders is false for a Degraded Agent and for an agent with an unsupported program.
	ReceivesTurnReminders bool
	// UnsupportedProgram marks an agent that is recorded without a supported Agent Program.
	UnsupportedProgram bool
	// Resumable is true when the Developer may resume this agent into its previous conversation.
	Resumable bool
	// BoardID is the Board the agent is on; empty for an agent started before Boards became flat.
	BoardID string
	// BoardName is the name of the Board the agent is on; empty when it is on no Board.
	BoardName string
	// Task is the first message a Sub-agent was given; empty for a Root Agent.
	Task string
}

// AgentLookDto is one agent as a look at it shows.
type AgentLookDto struct {
	Agent AgentDto
	// QuietFor is how long the agent's screen has not changed; nil when it is not known, as for an agent that is not
	// running.
	QuietFor *time.Duration
	// Output is the agent's newest output as plain text; OutputKept is false when there is none to show any more.
	Output     []string
	OutputKept bool
}

// RunningProgramDto is the running program of an agent, as a way of reaching it from outside needs it.
type RunningProgramDto struct {
	// ProcessID is the process Cajex started; it leads the agent's process group.
	ProcessID int
	// Executable is the program's place.
	Executable       string
	WorkingDirectory string
	// Environment is the agent's own extra settings.
	Environment map[string]string
	// ProgramSessionID is the conversation the program last reported; empty when it has reported none.
	ProgramSessionID string
	// Resumed is true when the program was started to go on with an earlier conversation.
	Resumed bool
}

// QuietAgentDto is a running Sub-agent whose screen has not changed for a while.
type QuietAgentDto struct {
	Agent    AgentDto
	QuietFor time.Duration
	// Since is when the quiet spell began: at the last change of the screen, or when work was given after it.
	Since time.Time
	// WorkGivenAt is when its Parent Agent last gave it work since it was started or resumed; zero for never.
	WorkGivenAt time.Time
}

// EndedAgentDto is an agent that ended by itself; WorkGivenAt is as in QuietAgentDto.
type EndedAgentDto struct {
	Agent       AgentDto
	WorkGivenAt time.Time
}

// TypeDto is a text to type into an agent; Submit follows it with Enter, and TypistID is the agent that types.
type TypeDto struct {
	AgentID  string
	Text     string
	Submit   bool
	TypistID string
}

// StopAgentResultDto is what a stop did: the agent, the agents this stop ended, and those below it that still run.
type StopAgentResultDto struct {
	Agent        AgentDto
	Stopped      []AgentDto
	StillRunning []AgentDto
}

// WithStopped adds agents that the stop ended; the agent itself, when it is among them, is shown as it ended.
func (dto StopAgentResultDto) WithStopped(ended []AgentDto) StopAgentResultDto {
	for _, one := range ended {
		dto.Stopped = append(dto.Stopped, one)
		if one.ID == dto.Agent.ID {
			dto.Agent = one
		}
	}
	return dto
}

// BoardDto is one Board as clients see it.
type BoardDto struct {
	ID        string
	ProjectID string
	Name      string
	CreatedAt time.Time
	ClosedAt  *time.Time
}

// ListBoardsDto asks for the Boards of one Project.
type ListBoardsDto struct {
	ProjectID     string
	IncludeClosed bool
}

// OpenBoardDto asks to open a new Board in a Project.
type OpenBoardDto struct {
	ProjectID string
	Name      string
}

// CloseBoardDto asks to close a Board in a Project, by BoardID when set else by Name.
type CloseBoardDto struct {
	ProjectID     string
	Name          string
	BoardID       string
	Reach         authorization.ReachDomain
	CallerAgentID string
}

// CloseBoardResultDto reports which agents were stopped when closing a Board.
type CloseBoardResultDto struct {
	StoppedAgentIDs []string
}

// ProcessSpecDto is what the process proxy needs to start a program.
type ProcessSpecDto struct {
	Command          string
	Arguments        []string
	WorkingDirectory string
	// Environment holds the extra settings only; the proxy adds them to the daemon's own environment.
	Environment map[string]string
	Size        TerminalSizeVo
}

// EnvironmentOver is the base environment ("name=value" each) with the extra settings on top: they win over the base,
// and an empty one takes its name out. Each name is given once, where it first came.
func (d ProcessSpecDto) EnvironmentOver(base []string) []string {
	extras := make([]string, 0, len(d.Environment))
	for name, value := range d.Environment {
		extras = append(extras, name+"="+value)
	}
	slices.Sort(extras)
	values, names := map[string]string{}, []string{}
	for _, entry := range slices.Concat(base, extras) {
		name, value, _ := strings.Cut(entry, "=")
		if _, seen := values[name]; !seen {
			names = append(names, name)
		}
		values[name] = value
	}
	merged := make([]string, 0, len(names))
	for _, name := range names {
		if value, overridden := d.Environment[name]; overridden && value == "" {
			continue
		}
		merged = append(merged, name+"="+values[name])
	}
	return merged
}

// LaunchDto tells the launch preparer which agent is about to start.
type LaunchDto struct {
	AgentID    string
	ProjectID  string
	SpawnDepth int
	Program    agentprogram.AgentProgramKind
	// Model and PermissionLevel are what the agent runs with; Model is empty when none was chosen.
	Model           string
	PermissionLevel agentprogram.PermissionLevel
	// Task is a Sub-agent's first message; empty for a Root Agent.
	Task string
	// Arguments are the agent's own options: the Developer's options for its program, then a Root Agent's own.
	Arguments []string
	// WorkingDirectory is the folder the agent starts in.
	WorkingDirectory string
	// Environment is the agent's own extra settings, which its program sees on top of the Daemon's environment.
	Environment map[string]string
	// ProgramSessionID is the remembered conversation identifier of a Resumable Agent Program; empty on first launch.
	ProgramSessionID string
	// Resume is true when relaunching an agent into its remembered ProgramSessionID without repeating its task.
	Resume bool
}

// LaunchAdditionsDto is what the launch preparer makes of a start: settings overlaid on the agent's environment and
// the program's whole argument list (the agent's own options in its program's frame: launch files, model, level,
// task). Additions are never stored with the agent, except ProgramSessionID when fixed by a Resumable proxy.
type LaunchAdditionsDto struct {
	Environment map[string]string
	Arguments   []string
	// ProgramSessionID is the conversation identifier fixed or continued by a Resumable proxy; empty for others.
	ProgramSessionID string
	// Host, when set, is a command of Cajex that runs the program below itself: the program's place and Arguments follow.
	Host []string
}

// HookOriginVo describes the hook protocol and calling process lineage of a hook RPC.
type HookOriginVo struct {
	Protocol string
	// FromAgentWork is true when the call came from inside a live agent's process tree.
	FromAgentWork bool
	// CallerProcessID is the UDS peer's process id when known.
	CallerProcessID int
	// Ancestors lists the peer's parent chain nearest first, each with its executable identity.
	Ancestors []authorization.ProcessAncestorVo
}

// ProgramSessionReportDto is a Session Report naming the conversation a live agent is having now.
type ProgramSessionReportDto struct {
	AgentID          string
	ProgramSessionID string
	Sequence         int64
	Origin           HookOriginVo
}
