package orchestrator

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	// TokenLifetime is how long an Agent Token stays valid after it is issued.
	TokenLifetime = 7 * 24 * time.Hour
	// EnvironmentHome is the setting, next to agent.EnvironmentToken, every agent receives.
	EnvironmentHome = "CAJEX_HOME"
	// BridgeName is the name of the MCP tool server agents load.
	BridgeName = "cajex-orchestrator"

	tokenVersion            = "v1"
	tokenParts              = 3
	minimumSecretBytes      = 32
	maximumMessageBodyBytes = 64 << 10
	// maximumResultSummaryBytes leaves room in a Result Report's message for its heading and change counts.
	maximumResultSummaryBytes = 48 << 10
	messageIdentityBytes      = 6
	messageIDPrefix           = "msg-"
	messageRateWindow         = time.Minute
	// excerptCharacters is how much of an answered message a Reply shows.
	excerptCharacters = 80
)

// Business errors of the orchestrator feature.
var (
	ErrAgentTokenInvalid     = domainerror.New(domainerror.Unauthenticated, "agent token is missing or invalid")
	ErrNameRequired          = domainerror.New(domainerror.InvalidArgument, "name is required")
	ErrRoleUnknown           = domainerror.New(domainerror.InvalidArgument, "role must be one of architect, coder, reviewer, tester, researcher")
	ErrTaskRequired          = domainerror.New(domainerror.InvalidArgument, "task is required")
	ErrMessageBodyRequired   = domainerror.New(domainerror.InvalidArgument, "message body is required")
	ErrMessageBodyTooLong    = domainerror.New(domainerror.InvalidArgument, "message body is too long")
	ErrMessageNotFound       = domainerror.New(domainerror.NotFound, "message not found")
	ErrMessageNotReceived    = domainerror.New(domainerror.InvalidArgument, "the sender did not receive that message")
	ErrReplyAddress          = domainerror.New(domainerror.InvalidArgument, "a reply goes to the agent that sent the message, without a kind")
	ErrMessageKindUnknown    = domainerror.New(domainerror.InvalidArgument, "kind must be request or note")
	ErrTurnMomentUnknown     = domainerror.New(domainerror.InvalidArgument, "turn_moment must be one of session_started, turn_began, turn_ended, interrupted, hand_out_refused")
	ErrNoConversation        = domainerror.New(domainerror.FailedPrecondition, "the agent's program has not told its conversation yet")
	ErrNoWayToWake           = domainerror.New(domainerror.FailedPrecondition, "there is no way to wake agents on this program")
	ErrLinesOutOfRange       = domainerror.New(domainerror.InvalidArgument, "lines must be from 1 to 100")
	ErrAllowanceNotUsable    = domainerror.New(domainerror.InvalidArgument, "allowance report cannot be used")
	ErrResultSummaryTooLong  = domainerror.New(domainerror.InvalidArgument, "result summary is too long")
	ErrProjectNotOpen        = domainerror.New(domainerror.FailedPrecondition, "project is not open")
	ErrAgentNotFound         = domainerror.New(domainerror.NotFound, "agent not found")
	ErrNoParent              = domainerror.New(domainerror.FailedPrecondition, "agent has no parent to report to")
	ErrAgentWorktreeNotFound = domainerror.New(domainerror.NotFound, "agent has no worktree")
	ErrSecretTooShort        = domainerror.New(domainerror.InvalidArgument, "agent token secret is too short")
	ErrSpawnDepthLimit       = domainerror.New(domainerror.ResourceExhausted, "spawn depth limit reached")
	ErrMessageRateLimit      = domainerror.New(domainerror.ResourceExhausted, "message rate limit reached")
	ErrWorkspaceUnknown      = domainerror.New(domainerror.InvalidArgument, "workspace must be one of new_worktree, shared_worktree, project_folder")
	ErrShareTargetRequired   = domainerror.New(domainerror.InvalidArgument, "share_with_agent_id is required for workspace shared_worktree")
	ErrShareTargetUnexpected = domainerror.New(domainerror.InvalidArgument, "share_with_agent_id is only for workspace shared_worktree")
	ErrBaseBranchUnexpected  = domainerror.New(domainerror.InvalidArgument, "base_branch is only for workspace new_worktree")
	ErrPlaceUnexpected       = domainerror.New(domainerror.InvalidArgument, "place is only for workspace new_worktree")
	ErrBranchUnexpected      = domainerror.New(domainerror.InvalidArgument, "branch is only for workspace new_worktree")
	ErrNoWorktreeToShare     = domainerror.New(domainerror.FailedPrecondition, "that agent works in no worktree; use workspace new_worktree or project_folder")
	ErrSharedWorktreeGone    = domainerror.New(domainerror.FailedPrecondition, "that agent's worktree no longer exists; use workspace new_worktree or project_folder")
	// ErrFolderTrustUnavailable means the program's own settings could not be used to trust a folder; they are left
	// alone and the program asks its trust question as before.
	ErrFolderTrustUnavailable = domainerror.New(domainerror.FailedPrecondition, "folder trust unavailable")
)

// TeamMemberDomain is an agent together with the worktree it was spawned into (none for a root agent or an agent
// spawned into the project folder).
type TeamMemberDomain struct {
	member agent.AgentDto
	link   *AgentWorktree
	wake   agentprogram.WakeOutlook
}

// NewTeamMemberDomain joins an agent with its worktree link, which may be nil, and whether it is woken.
func NewTeamMemberDomain(member agent.AgentDto, link *AgentWorktree, wake agentprogram.WakeOutlook) TeamMemberDomain {
	return TeamMemberDomain{member: member, link: link, wake: wake}
}

// ToDto is the member as the team sees it.
func (t TeamMemberDomain) ToDto() TeamAgentDto {
	dto := TeamAgentDto{
		AgentID:               t.member.ID,
		Name:                  t.member.Name,
		Role:                  t.member.Role,
		Status:                string(t.member.Status),
		QueuePosition:         t.member.QueuePosition,
		ParentAgentID:         t.member.ParentAgentID,
		SpawnDepth:            t.member.SpawnDepth,
		WorkingDirectory:      t.member.WorkingDirectory,
		CreatedAt:             t.member.CreatedAt,
		Model:                 t.member.Model,
		Program:               string(t.member.Program),
		PermissionLevel:       string(t.member.PermissionLevel),
		ReceivesTurnReminders: t.member.ReceivesTurnReminders,
		Board:                 t.member.BoardName,
		Wake:                  t.wake,
	}
	if t.link != nil {
		dto.Branch = t.link.Branch
		dto.BaseBranch = t.link.BaseBranch
		dto.WorktreeID = t.link.WorktreeID
	}
	return dto
}
