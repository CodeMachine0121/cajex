package orchestrator

import (
	"slices"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// SpawnAgentDto is what an agent asks for when it spawns a Sub-agent.
type SpawnAgentDto struct {
	Name       string
	Role       string
	TaskPrompt string
	// Workspace is new_worktree (also when empty), shared_worktree or project_folder.
	Workspace string
	// BaseBranch is only for a new worktree and may be empty: the caller's branch when the caller works in a worktree of
	// the same repository, else the branch the repository is on.
	BaseBranch string
	// Place is only for a new worktree and may be empty (where the caller works): a folder inside the Project, absolute
	// or relative to the Project Folder, whose repository the worktree is cut from.
	Place string
	// Branch is only for a new worktree and may be empty (a branch made up under "cajex/").
	Branch string
	// ShareWithAgentID is only for a shared worktree: the agent of the same project whose worktree the Sub-agent joins.
	ShareWithAgentID string
	// Model is optional: any model name, within the chosen Agent Program's Allowed Models when it has any; empty keeps the
	// Developer's options.
	Model string
	// Program is optional: the Agent Program's id; empty is the Default Agent Program.
	Program string
	// PermissionLevel is optional: empty is the program's highest level above neither auto nor the caller's own.
	PermissionLevel string
	// Board is optional: Board the new agent joins (opened when missing); empty joins the caller's own Board.
	Board string
}

// TeamAgentDto is an agent of the caller's project as the team sees it.
type TeamAgentDto struct {
	AgentID       string
	Name          string
	Role          string
	Status        string
	ParentAgentID string
	SpawnDepth    int
	// Branch and BaseBranch are empty unless the agent was spawned into a worktree (its own or a shared one).
	Branch           string
	BaseBranch       string
	WorkingDirectory string
	// WorktreeID is the worktree the agent works in, its own or a shared one; empty for the project folder.
	WorktreeID string
	CreatedAt  time.Time
	// QueuePosition is the 1-based place in the Spawn Queue; 0 unless the agent is queued.
	QueuePosition int
	// Model is the model the spawning agent chose; empty when it chose none.
	Model string
	// Repository is the Repository Place of the repository the agent works in; empty when it works in none.
	Repository string
	// Program is the Agent Program's id; PermissionLevel the level the agent runs at.
	Program         string
	PermissionLevel string
	// ReceivesTurnReminders is false for a Degraded Agent.
	ReceivesTurnReminders bool
	// Board is the name of the Board the agent is on; empty when it is on no Board.
	Board string
	// Wake tells whether what arrives wakes the agent when it is idle.
	Wake agentprogram.WakeOutlook
}

// SpawnedAgentDto is the Sub-agent a spawn started, with what may keep it from working.
type SpawnedAgentDto struct {
	TeamAgentDto
	Reminders []string
}

// OutputState tells whether a look at an agent shows its output.
type OutputState string

const (
	OutputStateShown OutputState = "shown"
	// OutputStateWithheld: the agent is outside the Agent Subtree of the one that looks.
	OutputStateWithheld OutputState = "withheld"
	// OutputStateNotKept: the agent has ended and its output is no longer kept.
	OutputStateNotKept OutputState = "not_kept"
)

// LookAtAgentDto asks for one agent; Lines is how many of its newest lines of output to show, nil for all there are.
type LookAtAgentDto struct {
	AgentID string
	Lines   *int
}

// AgentViewDto is one agent as another agent of its project sees it.
type AgentViewDto struct {
	AgentID    string
	Name       string
	Status     string
	ExitReason string
	Task       string
	// LastReport is the newest Result Report, sent at LastReportAt; empty and zero when there is none.
	LastReport   string
	LastReportAt time.Time
	// QuietFor is nil when it is not known, as for an agent that is not running.
	QuietFor    *time.Duration
	OutputState OutputState
	Output      []string
	// Wake is as in TeamAgentDto.
	Wake agentprogram.WakeOutlook
}

// TypeToAgentDto is a text to type to an agent, with or without Enter after it.
type TypeToAgentDto struct {
	AgentID string
	Text    string
	Submit  bool
}

// AllowanceReportDto is the Allowance an agent's own program told; Origin tells where the call comes from.
type AllowanceReportDto struct {
	Origin    agent.HookOriginVo
	Allowance agentprogram.AllowanceVo
}

// InboxMessageDto is one message handed to its recipient.
type InboxMessageDto struct {
	MessageID     string
	SenderAgentID string
	SenderName    string
	Kind          MessageKind
	Body          string
	SentAt        time.Time
	// ReplyToMessageID is the message a Reply answers and ReplyToExcerpt how that one begins; empty for other kinds.
	ReplyToMessageID string
	ReplyToExcerpt   string
}

// SendMessageDto is what an agent sends to another: a Request (also when Kind is empty) or a note, or a Reply when it
// names the message it answers.
type SendMessageDto struct {
	TargetAgentID    string
	Body             string
	Kind             string
	ReplyToMessageID string
}

// MessageKind is the kind the sender chose: a Request unless it says otherwise. A Reply takes no kind.
func (d SendMessageDto) MessageKind() (MessageKind, error) {
	kinds := map[MessageKind]MessageKind{"": MessageKindRequest, MessageKindRequest: MessageKindRequest, MessageKindNote: MessageKindNote}
	kind, known := kinds[MessageKind(d.Kind)]
	switch {
	case !known:
		return "", ErrMessageKindUnknown
	case d.ReplyToMessageID != "" && d.Kind != "":
		return "", ErrReplyAddress
	}
	return kind, nil
}

// MessageDraftDto is what a message is made of.
type MessageDraftDto struct {
	ProjectID   string
	Sender      agent.AgentDto
	RecipientID string
	Kind        MessageKind
	Body        string
}

// SentMessageDto is the message sent, with what its sender should know about the recipient; Notice is empty when there
// is nothing.
type SentMessageDto struct {
	MessageID string
	Notice    string
}

// TurnMoment is what a hook of an agent's program saw of the agent's turns.
type TurnMoment string

const (
	// TurnMomentNone: the agent reads its Inbox by itself.
	TurnMomentNone           TurnMoment = ""
	TurnMomentSessionStarted TurnMoment = "session_started"
	TurnMomentTurnBegan      TurnMoment = "turn_began"
	TurnMomentTurnEnded      TurnMoment = "turn_ended"
	// TurnMomentInterrupted: the Developer ended the turn.
	TurnMomentInterrupted TurnMoment = "interrupted"
	// TurnMomentHandOutRefused: the agent's conversation did not take what was just handed out.
	TurnMomentHandOutRefused TurnMoment = "hand_out_refused"
)

// IsKnown reports whether the moment is one of those above.
func (m TurnMoment) IsKnown() bool {
	return slices.Contains([]TurnMoment{TurnMomentNone, TurnMomentSessionStarted, TurnMomentTurnBegan, TurnMomentTurnEnded, TurnMomentInterrupted, TurnMomentHandOutRefused}, m)
}

// HandOutDto asks for what an agent is to see now; Origin tells where the call comes from.
type HandOutDto struct {
	Origin agent.HookOriginVo
	Moment TurnMoment
}

// IsHookCall reports whether a hook asks, or says it does, rather than the agent by itself.
func (d HandOutDto) IsHookCall() bool {
	return d.Origin.Protocol != "" || d.Moment != TurnMomentNone
}

// EffectiveMoment is the moment as far as the caller can know it: whoever only holds the token may read the Inbox, but
// knows nothing about the agent's turns.
func (d HandOutDto) EffectiveMoment() TurnMoment {
	if !d.Origin.FromAgentWork {
		return TurnMomentNone
	}
	return d.Moment
}

// AgentWakeSettingsVo says whether idle agents are woken, how long a woken one may take to begin its turn, and whether
// anybody checks on the tries, so that a failed one can be followed by another.
type AgentWakeSettingsVo struct {
	Enabled  bool
	WakeWait time.Duration
	Retries  bool
}

// WakeAgentDto is what a way of waking needs: the agent, its running program and the text its turn is to begin with.
type WakeAgentDto struct {
	AgentID string
	Program agent.RunningProgramDto
	Text    string
}

// Conversation is the identifier of the program's conversation, fit to stand on a command line, or ErrNoConversation
// when the program has told none: one that starts with a dash would be read as an option.
func (d WakeAgentDto) Conversation() (string, error) {
	if d.Program.ProgramSessionID == "" || strings.HasPrefix(d.Program.ProgramSessionID, "-") {
		return "", ErrNoConversation
	}
	return d.Program.ProgramSessionID, nil
}

// WakeCallOutcome is how a waiting call ends.
type WakeCallOutcome string

const (
	WakeCallWake WakeCallOutcome = "wake"
	// WakeCallReplaced: a newer waiting call took over, the agent has ended, or nobody is woken.
	WakeCallReplaced WakeCallOutcome = "replaced"
)

// WakeCallVo is the answer to a waiting call; Text is set only for WakeCallWake.
type WakeCallVo struct {
	Outcome WakeCallOutcome
	Text    string
}

// ReportResultDto is what a Sub-agent learns after reporting to its parent.
type ReportResultDto struct {
	MessageID     string
	ParentAgentID string
	Stats         worktree.DiffStatsDto
}

// ProgramSessionReportDto is the Session Report an agent sends for its own conversation.
type ProgramSessionReportDto struct {
	ProgramSessionID string
	Seq              int64
	Origin           agent.HookOriginVo
}

// LaunchSettingsVo says where the launch preparer finds the running Cajex program and keeps agent files.
type LaunchSettingsVo struct {
	ProgramPath         string
	HomeDirectory       string
	AgentFilesDirectory string
	// TrustFolders marks each agent's starting folder trusted, for every Agent Program that asks, before it starts.
	TrustFolders bool
	// WakeAgents tells whether idle agents are woken.
	WakeAgents bool
}

// ProgramLaunchDto is what an Agent Program's proxy needs to turn one agent's launch into what its program takes.
type ProgramLaunchDto struct {
	AgentID string
	// Token is the agent's Agent Token: it may reach the program only through its environment or owner-only files.
	Token string
	// CajexProgram is the absolute place of the running cajex program (its "mcp" and "inbox --hook" commands).
	CajexProgram string
	CajexHome    string
	// AgentFilesFolder is the agent's own owner-only folder (<home>/agents/<id>/), removed when the agent ends.
	AgentFilesFolder string
	WorkingDirectory string
	// Environment is the agent's own extra settings, which its program sees on top of the Daemon's environment.
	Environment map[string]string
	// Options are the agent's own options: the Developer's options for its program, then a Root Agent's own.
	Options         []string
	Model           string
	PermissionLevel agentprogram.PermissionLevel
	// Task is a Sub-agent's first message; empty for a Root Agent.
	Task string
	// TrustFolders asks the proxy to mark the working directory trusted when its program asks about folder trust.
	TrustFolders bool
	// ProgramSessionID is the remembered conversation identifier of a Resumable program; empty on first launch.
	ProgramSessionID string
	// Resume is true when continuing ProgramSessionID without repeating Task.
	Resume bool
	// Wake is true when idle agents are woken, so the program is started in a way it can be.
	Wake bool
}

// BridgeEnvironment is what the bridge has to be told when its program does not hand it the agent's environment.
func (d ProgramLaunchDto) BridgeEnvironment() map[string]string {
	return map[string]string{agent.EnvironmentToken: d.Token, EnvironmentHome: d.CajexHome}
}

// ProgramLaunchAdditionsDto is what a proxy makes of the start: the program's whole argument list (the agent's options
// in the program's frame), settings overlaid on the environment and, for a Resumable program, its ProgramSessionID.
type ProgramLaunchAdditionsDto struct {
	Arguments        []string
	Environment      map[string]string
	ProgramSessionID string
	// Host, when set, is a command that runs the program instead of being it: the program's place and Arguments follow.
	Host []string
}

// GuardrailLimitsVo are the two limits the orchestrator enforces; 0 means no limit.
type GuardrailLimitsVo struct {
	MaxSpawnDepth        int
	MessageRatePerMinute int
}

// RateLimitWarningDto says that a project's agents hit the message rate limit.
type RateLimitWarningDto struct {
	ProjectID      string
	RefusedCount   int
	LastRefusedAt  time.Time
	LimitPerMinute int
}

// ProjectMessageDto is one message of a project as the Developer reads it.
type ProjectMessageDto struct {
	MessageID        string
	SenderAgentID    string
	SenderName       string
	RecipientAgentID string
	RecipientName    string
	Kind             MessageKind
	Body             string
	SentAt           time.Time
	Read             bool
	// ReplyToMessageID is the message a Reply answers; empty for other kinds.
	ReplyToMessageID string
}

// ProjectMessagesDto is a project's messages, oldest first, with its rate-limit warning when it has one.
type ProjectMessagesDto struct {
	ProjectID string
	Messages  []ProjectMessageDto
	Warning   *RateLimitWarningDto
}
