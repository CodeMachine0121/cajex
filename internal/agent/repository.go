package agent

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
)

// IAgentRepository stores agent records.
type IAgentRepository interface {
	Create(ctx context.Context, record *Agent) error
	Update(ctx context.Context, record *Agent) error
	// FindByID returns ErrAgentNotFound when the agent does not exist.
	FindByID(ctx context.Context, id string) (*Agent, error)
	// FindAll lists agents oldest first; an empty projectID lists every project.
	FindAll(ctx context.Context, projectID string) ([]Agent, error)
	// FindActive lists the agents recorded as queued, starting, running or frozen, oldest first.
	FindActive(ctx context.Context) ([]Agent, error)
	// DeleteByProject removes every agent record of the project; a project without agents is fine.
	DeleteByProject(ctx context.Context, projectID string) error
}

// IFolderProxy checks folders on disk.
type IFolderProxy interface {
	Exists(folder string) bool
}

// IBoardRepository stores Board records.
type IBoardRepository interface {
	Create(ctx context.Context, record *Board) error
	Update(ctx context.Context, record *Board) error
	// Delete removes a Board record by identifier (used to roll back a Board created for a start that failed).
	Delete(ctx context.Context, boardID string) error
	// FindOpenByKey returns the open Board of the project with the lower-case key, or ErrBoardNotFound.
	FindOpenByKey(ctx context.Context, projectID, nameKey string) (*Board, error)
	// ListByProject lists the project's persisted Boards, open and closed, oldest first.
	ListByProject(ctx context.Context, projectID string) ([]Board, error)
	// ListOpenByProject lists the project's open Boards oldest first.
	ListOpenByProject(ctx context.Context, projectID string) ([]Board, error)
	// FindByIDs returns the persisted Boards (open or closed) with the given identifiers.
	FindByIDs(ctx context.Context, ids []string) ([]Board, error)
}

// ProcessSignal is a request to end or interrupt a process group.
type ProcessSignal int

const (
	// ProcessSignalTerminate politely asks the process group to end.
	ProcessSignalTerminate ProcessSignal = iota + 1
	// ProcessSignalKill forces the process group to end.
	ProcessSignalKill
	// ProcessSignalPause freezes the whole process group in place.
	ProcessSignalPause
	// ProcessSignalResume lets a paused process group run again.
	ProcessSignalResume
	// ProcessSignalHangUp tells the process group its terminal is gone; an interactive shell passes it on to its jobs.
	ProcessSignalHangUp
)

// IProcessProxy starts programs in their own terminal and session.
type IProcessProxy interface {
	// Start returns ErrWorkingDirectoryMissing when the folder is missing and a wrapped ErrCannotStart for any other failure.
	Start(spec ProcessSpecDto) (IRunningProcess, error)
}

// IRunningProcess is a started program with its terminal.
type IRunningProcess interface {
	// Read returns terminal output and io.EOF once the output is finished.
	Read(p []byte) (int, error)
	// Write sends keystrokes.
	Write(p []byte) (int, error)
	Resize(size TerminalSizeVo) error
	// Signal reaches the whole process group.
	Signal(signal ProcessSignal) error
	// HangUpSession sends a hang-up to every process still in the program's session, as a terminal that goes away
	// does; meant for right after the program ended. Only a hang-up: a job that ignores it on purpose (nohup) keeps
	// running. Nothing is sent while a process leads the session (the program itself, or one that took its number).
	HangUpSession()
	// Wait blocks until the program ends and returns its exit code (128 + signal number when killed by a signal).
	Wait() int
	// Close releases the terminal and unblocks Read.
	Close() error
	// ProcessID is the operating system's identifier of the program; it also leads its session and process group.
	ProcessID() int
}

// IScreenProxy opens the screens agents' output is drawn on, as a terminal would show it.
type IScreenProxy interface {
	Open(size TerminalSizeVo) IScreen
}

// IScreen is one screen with the lines that scrolled off it. It answers nothing the program asks its terminal. Its owner
// guards it; its text is plain, without control sequences.
type IScreen interface {
	// Write draws a program's output.
	Write(output []byte)
	Resize(size TerminalSizeVo)
	// Shown is the text on the screen right now.
	Shown() string
	// Lines is every line kept, oldest first: those that scrolled off, then the screen's rows.
	Lines() []string
	// TakesPastes reports whether the program asked for pasted text to be marked as pasted.
	TakesPastes() bool
	Close()
}

// IAgentEndListener is told that an agent ended by itself, once its exit is recorded. It is not told of agents that were
// stopped, nor while the Daemon is stopping.
type IAgentEndListener interface {
	AgentEnded(ctx context.Context, ended EndedAgentDto)
}

// IAgentActivityListener is told what decides whether an agent can be woken, once it has happened and is recorded.
type IAgentActivityListener interface {
	// AgentThawed: the agent's program runs again after a freeze.
	AgentThawed(ctx context.Context, thawed AgentDto)
	// AgentCameToRest: the agent waits, though its program told no hook of it. Since is when that began to show; a turn
	// begun later overrules it.
	AgentCameToRest(ctx context.Context, resting AgentDto, since time.Time)
	// AgentGone: the agent has ended, by itself or not.
	AgentGone(agentID string)
}

// IWakeOutlookReader tells whether what arrives for an agent wakes it when it is idle.
type IWakeOutlookReader interface {
	Outlook(dto AgentDto) agentprogram.WakeOutlook
}

// IProjectReader finds a project by identifier or name and says whether it is open.
type IProjectReader interface {
	// Get returns project.ErrProjectNotFound for an unknown reference.
	Get(ctx context.Context, reference string) (project.ProjectDto, error)
}

// IAgentLaunchPreparer decides what an agent gets on top of what its starter asked for (its token, its tool set-up).
type IAgentLaunchPreparer interface {
	Prepare(ctx context.Context, dto LaunchDto) (LaunchAdditionsDto, error)
	// Release removes whatever Prepare made for the agent (dto is the same agent's launch) once it has ended.
	Release(ctx context.Context, dto LaunchDto) error
}

// IAgentProgramChooser checks the Agent Program, model and Permission Level an agent is started with.
type IAgentProgramChooser interface {
	// Choose returns agentprogram's refusals (unsupported, not installed, model not allowed, level too high or not
	// offered).
	Choose(dto agentprogram.ProgramChoiceDto) (agentprogram.ProgramLaunchVo, error)
}
