package orchestrator

import (
	"context"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// IMessageRepository stores messages between agents.
type IMessageRepository interface {
	Create(ctx context.Context, record *Message) error
	// TakeUnread returns, in one transaction, the recipient's unread messages of that project oldest first and marks
	// them read at readAt.
	TakeUnread(ctx context.Context, projectID, recipientAgentID string, readAt time.Time) ([]Message, error)
	// MarkUnread makes those of the messages unread again that are the recipient's in that project.
	MarkUnread(ctx context.Context, projectID, recipientAgentID string, ids []string) error
	// FindByID returns ErrMessageNotFound when there is no such message.
	FindByID(ctx context.Context, id string) (*Message, error)
	// HasUnreadWakingMessage reports whether something that wakes its recipient is unread in the recipient's Inbox.
	HasUnreadWakingMessage(ctx context.Context, projectID, recipientAgentID string) (bool, error)
	// ListByProject returns the newest limit messages of the project, oldest first, without marking anything read.
	ListByProject(ctx context.Context, projectID string, limit int) ([]Message, error)
	// FindLastBetween returns the newest message of the kind the sender sent to the recipient, or ErrMessageNotFound.
	FindLastBetween(ctx context.Context, projectID, senderAgentID, recipientAgentID string, kind MessageKind) (*Message, error)
	// DeleteByProject removes every message of the project; a project without messages is fine.
	DeleteByProject(ctx context.Context, projectID string) error
}

// IAgentWorktreeRepository stores which worktree each spawned agent works in; several agents may share one.
type IAgentWorktreeRepository interface {
	Create(ctx context.Context, record *AgentWorktree) error
	// FindByAgentID returns ErrAgentWorktreeNotFound for an agent that was not spawned.
	FindByAgentID(ctx context.Context, agentID string) (*AgentWorktree, error)
	// FindCutByWorktreeID returns the link of the agent a spawn cut the worktree for, or ErrAgentWorktreeNotFound.
	FindCutByWorktreeID(ctx context.Context, worktreeID string) (*AgentWorktree, error)
	ListByProject(ctx context.Context, projectID string) ([]AgentWorktree, error)
	// DeleteByWorktreeID deletes the links of every agent that worked in the worktree.
	DeleteByWorktreeID(ctx context.Context, worktreeID string) error
	// DeleteByProject deletes the links of every agent of the project; a project without links is fine.
	DeleteByProject(ctx context.Context, projectID string) error
}

// IPrivateFileProxy writes files only their owner can read.
type IPrivateFileProxy interface {
	// WriteFile replaces the file, creating its folders (0700); the file is 0600.
	WriteFile(path string, content []byte) error
	// ReadOrCreateSecret returns the secret kept at path, creating 32 random bytes (0600) when there is none.
	ReadOrCreateSecret(path string) ([]byte, error)
	// RemoveDirectory deletes the folder with everything in it; a missing folder is not an error.
	RemoveDirectory(path string) error
}

// IAgentProgramProxy turns one agent's launch into what its Agent Program needs: its owner-only launch files, the
// arguments around the Developer's options and the environment overlay. Folder trust is applied here when asked and
// the program asks about trust; a trust that cannot be written is only logged.
type IAgentProgramProxy interface {
	Prepare(ctx context.Context, dto ProgramLaunchDto) (ProgramLaunchAdditionsDto, error)
	// Release undoes, once the agent has ended, what Prepare left outside the agent's own files folder (dto carries
	// the agent's id, files folder and working directory); it runs before that folder is removed.
	Release(ctx context.Context, dto ProgramLaunchDto) error
}

// IAgentProgramChooser checks a spawner's choice of Agent Program, model and Permission Level.
type IAgentProgramChooser interface {
	// Choose returns agentprogram's refusals (unsupported, not installed, model not allowed, level too high or not
	// offered).
	Choose(dto agentprogram.ProgramChoiceDto) (agentprogram.ProgramLaunchVo, error)
}

// IProjectReader finds a project by identifier or name, and the Project Repository a place belongs to.
type IProjectReader interface {
	Get(ctx context.Context, reference string) (project.ProjectDto, error)
	Locate(ctx context.Context, dto project.LocatePlaceDto) (project.ProjectPlaceDto, error)
	// RepositoryPlaces maps each folder lying in a Project Repository to its Repository Place, with one search.
	RepositoryPlaces(ctx context.Context, reference string, folders []string) (map[string]string, error)
}

// IWorktreeProvisioner cuts, finds, lists and removes the worktrees spawned agents work in.
type IWorktreeProvisioner interface {
	Create(ctx context.Context, dto worktree.CreateWorktreeDto) (worktree.WorktreeDto, error)
	Remove(ctx context.Context, dto worktree.RemoveWorktreeDto) error
	// Get returns worktree.ErrWorktreeNotFound for a worktree that was removed or forgotten.
	Get(ctx context.Context, worktreeID string) (worktree.WorktreeDto, error)
	// ListByProject returns the worktrees of every repository of the Project.
	ListByProject(ctx context.Context, projectID string) ([]worktree.WorktreeDto, error)
}

// IWorktreeChangeCounter counts what a worktree changed, for a Result Report.
type IWorktreeChangeCounter interface {
	// DiffStats returns worktree.ErrWorktreeNotFound for a worktree that was removed or forgotten.
	DiffStats(ctx context.Context, worktreeID string) (worktree.DiffStatsDto, error)
}

// IAgentRunner is what the orchestrator needs from the agent runtime.
type IAgentRunner interface {
	Start(ctx context.Context, dto agent.StartAgentDto) (agent.AgentDto, error)
	Get(ctx context.Context, id string) (agent.AgentDto, error)
	List(ctx context.Context, projectID string) ([]agent.AgentDto, error)
	Stop(ctx context.Context, id string) (agent.AgentDto, error)
	// HasProgramEnded reports whether the agent's program has ended though its exit is not recorded yet.
	HasProgramEnded(agentID string) bool
	// IsProjectFrozen reports whether the project is frozen, so a spawn can be refused before anything is created.
	IsProjectFrozen(projectID string) bool
	// CheckHookOrigin checks that a hook call came from the agent's own Agent Program process.
	CheckHookOrigin(agentID string, origin agent.HookOriginVo) error
	// RunningProgram tells which process an agent's program is, or agent.ErrAgentNotRunning.
	RunningProgram(id string) (agent.RunningProgramDto, error)
	// Look shows the agent with its newest output and how long it has been quiet.
	Look(ctx context.Context, id string) (agent.AgentLookDto, error)
	// Type types to the agent as if at its screen; it refuses one that cannot receive text.
	Type(ctx context.Context, dto agent.TypeDto) error
	// RememberWorkGiven remembers that the Parent Agent just gave the agent work; an agent that is not running is ignored.
	RememberWorkGiven(id string)
	// QuietSubAgents lists the running Sub-agents quiet for at least the time given, in a spell not settled yet.
	QuietSubAgents(atLeast time.Duration) []agent.QuietAgentDto
	// SettleQuietSpell keeps the quiet spell that began at the moment given out of QuietSubAgents from now on.
	SettleQuietSpell(id string, since time.Time)
}

// IProgramReporter tells what the Agent Programs report about themselves, and keeps what a running agent told.
type IProgramReporter interface {
	// Look asks the installed programs whose answers are too old.
	Look(ctx context.Context) (agentprogram.ProgramReportsDto, error)
	// LookAfresh asks every installed program again.
	LookAfresh(ctx context.Context) (agentprogram.ProgramReportsDto, error)
	// Reminders tells what may keep an agent started on the program, on the model named (empty for none), from working.
	Reminders(ctx context.Context, kind agentprogram.AgentProgramKind, model string) []string
	// RecordAllowance keeps what a running agent of the program told; it refuses a program whose Allowance is not
	// learned from its agents.
	RecordAllowance(kind agentprogram.AgentProgramKind, allowance agentprogram.AllowanceVo) error
}

// IWakeOutlookReader tells whether agents on a program, as installed, can be woken.
type IWakeOutlookReader interface {
	WakeOutlook(kind agentprogram.AgentProgramKind) agentprogram.WakeOutlook
}

// IAgentWakeProxy makes one idle agent start a turn, the way its Agent Program takes it. It never goes through the
// agent's terminal.
type IAgentWakeProxy interface {
	// Wake hands the text to the agent. No error means it was handed over, not that the agent works.
	Wake(ctx context.Context, dto WakeAgentDto) error
}

// IWaitingLine holds the calls of the commands that wait for their agent to be woken, one per agent.
type IWaitingLine interface {
	// Await returns when the agent is to be woken; a newer call for the same agent takes the older one's place.
	Await(ctx context.Context, agentID string) (WakeCallVo, error)
	// Dismiss lets the call of an agent that has ended go.
	Dismiss(agentID string)
	// Close lets every call go, now and from now on.
	Close()
}

// IProgramSessionRecorder records an agent's hook-reported Program Session.
type IProgramSessionRecorder interface {
	RecordProgramSession(ctx context.Context, dto agent.ProgramSessionReportDto) (bool, error)
}
