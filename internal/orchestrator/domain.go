package orchestrator

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

const (
	// TokenLifetime is how long an Agent Token stays valid after it is issued.
	TokenLifetime = 7 * 24 * time.Hour
	// EnvironmentToken and EnvironmentHome are the settings every agent receives.
	EnvironmentToken = "CAJEX_AGENT_TOKEN" // #nosec G101 -- the name of an environment variable, not a credential
	EnvironmentHome  = "CAJEX_HOME"
	// BridgeName is the name of the MCP tool server agents load.
	BridgeName = "cajex-orchestrator"

	defaultSpawnProgram     = "claude"
	endOfOptions            = "--" // everything after it reaches the program as a positional argument
	tokenVersion            = "v1"
	tokenParts              = 3
	minimumSecretBytes      = 32
	maximumMessageBodyBytes = 64 << 10
	messageIdentityBytes    = 6
	messageIDPrefix         = "msg-"
	messageRateWindow       = time.Minute
)

// Business errors of the orchestrator feature.
var (
	ErrAgentTokenInvalid     = domainerror.New(domainerror.Unauthenticated, "agent token is missing or invalid")
	ErrNameRequired          = domainerror.New(domainerror.InvalidArgument, "name is required")
	ErrRoleUnknown           = domainerror.New(domainerror.InvalidArgument, "role must be one of architect, coder, reviewer, tester, researcher")
	ErrTaskRequired          = domainerror.New(domainerror.InvalidArgument, "task is required")
	ErrMessageBodyRequired   = domainerror.New(domainerror.InvalidArgument, "message body is required")
	ErrMessageBodyTooLong    = domainerror.New(domainerror.InvalidArgument, "message body is too long")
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
	ErrNoWorktreeToShare     = domainerror.New(domainerror.FailedPrecondition, "that agent works in no worktree; use workspace new_worktree or project_folder")
	ErrSharedWorktreeGone    = domainerror.New(domainerror.FailedPrecondition, "that agent's worktree no longer exists; use workspace new_worktree or project_folder")
)

// AgentTokenClaimsVo is what a verified Agent Token says: whose agent it is and until when it counts.
type AgentTokenClaimsVo struct {
	ProjectID  string
	AgentID    string
	SpawnDepth int
	ExpiresAt  time.Time
}

// tokenPayload is the signed content of an Agent Token.
type tokenPayload struct {
	ProjectID  string `json:"p"`
	AgentID    string `json:"a"`
	SpawnDepth int    `json:"d"`
	ExpiresAt  int64  `json:"e"`
}

// AgentTokenKeyDomain signs and verifies Agent Tokens. It never changes after creation, so it is safe to share.
type AgentTokenKeyDomain struct {
	secret []byte
}

// NewAgentTokenKeyDomain keeps the secret; one shorter than 32 bytes is refused.
func NewAgentTokenKeyDomain(secret []byte) (AgentTokenKeyDomain, error) {
	if len(secret) < minimumSecretBytes {
		return AgentTokenKeyDomain{}, ErrSecretTooShort
	}
	return AgentTokenKeyDomain{secret: append([]byte(nil), secret...)}, nil
}

// Issue signs the claims into a token: "v1.<payload>.<signature>" (URL-safe base64 without padding).
func (k AgentTokenKeyDomain) Issue(claims AgentTokenClaimsVo) string {
	// A struct of strings and numbers always encodes, so there is no failure to report.
	content, _ := json.Marshal(tokenPayload{
		ProjectID: claims.ProjectID, AgentID: claims.AgentID, SpawnDepth: claims.SpawnDepth, ExpiresAt: claims.ExpiresAt.Unix(),
	})
	signedPart := tokenVersion + "." + base64.RawURLEncoding.EncodeToString(content)
	return signedPart + "." + base64.RawURLEncoding.EncodeToString(k.sign(signedPart))
}

// Verify returns the claims of a token that is well formed, signed with this key and not expired at now.
// Every failure is the same ErrAgentTokenInvalid, so a caller learns nothing about what was wrong.
func (k AgentTokenKeyDomain) Verify(raw string, now time.Time) (AgentTokenClaimsVo, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != tokenParts || parts[0] != tokenVersion {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	content, err := base64.RawURLEncoding.Strict().DecodeString(parts[1])
	if err != nil {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	signature, err := base64.RawURLEncoding.Strict().DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, k.sign(parts[0]+"."+parts[1])) {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	var payload tokenPayload
	if err := json.Unmarshal(content, &payload); err != nil || payload.ProjectID == "" || payload.AgentID == "" {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	expiresAt := time.Unix(payload.ExpiresAt, 0)
	if !now.Before(expiresAt) {
		return AgentTokenClaimsVo{}, ErrAgentTokenInvalid
	}
	return AgentTokenClaimsVo{ProjectID: payload.ProjectID, AgentID: payload.AgentID, SpawnDepth: payload.SpawnDepth, ExpiresAt: expiresAt}, nil
}

func (k AgentTokenKeyDomain) sign(signedPart string) []byte {
	mac := hmac.New(sha256.New, k.secret)
	mac.Write([]byte(signedPart))
	return mac.Sum(nil)
}

// AgentRole is the kind of work a Sub-agent is spawned for. It is recorded only.
type AgentRole string

const (
	AgentRoleArchitect  AgentRole = "architect"
	AgentRoleCoder      AgentRole = "coder"
	AgentRoleReviewer   AgentRole = "reviewer"
	AgentRoleTester     AgentRole = "tester"
	AgentRoleResearcher AgentRole = "researcher"
)

// IsKnown reports whether the role is one of the five.
func (r AgentRole) IsKnown() bool {
	switch r {
	case AgentRoleArchitect, AgentRoleCoder, AgentRoleReviewer, AgentRoleTester, AgentRoleResearcher:
		return true
	default:
		return false
	}
}

// AgentWorkspace is where a Sub-agent works. The caller chooses; nothing forces a worktree.
type AgentWorkspace string

const (
	// AgentWorkspaceNewWorktree cuts a worktree and branch of its own for the Sub-agent: isolated work, mergeable on its own.
	AgentWorkspaceNewWorktree AgentWorkspace = "new_worktree"
	// AgentWorkspaceSharedWorktree puts the Sub-agent in the worktree another agent of the project works in.
	AgentWorkspaceSharedWorktree AgentWorkspace = "shared_worktree"
	// AgentWorkspaceProjectFolder puts the Sub-agent in the project folder itself, on whatever branch is checked out there.
	AgentWorkspaceProjectFolder AgentWorkspace = "project_folder"
)

// NewAgentWorkspace trims the choice; an empty choice is a new worktree, anything unknown is refused.
func NewAgentWorkspace(choice string) (AgentWorkspace, error) {
	workspace := AgentWorkspace(strings.TrimSpace(choice))
	switch workspace {
	case "":
		return AgentWorkspaceNewWorktree, nil
	case AgentWorkspaceNewWorktree, AgentWorkspaceSharedWorktree, AgentWorkspaceProjectFolder:
		return workspace, nil
	default:
		return "", ErrWorkspaceUnknown
	}
}

// SpawnSettingsDomain says which program spawned agents run and with which extra options.
type SpawnSettingsDomain struct {
	program   string
	arguments []string
}

// NewSpawnSettingsDomain picks each setting from the start-up choice, else the environment, else the default
// (program: claude, options: none). Options are split on white space.
func NewSpawnSettingsDomain(chosenProgram, environmentProgram, chosenArguments, environmentArguments string) SpawnSettingsDomain {
	program := defaultSpawnProgram
	switch {
	case chosenProgram != "":
		program = chosenProgram
	case environmentProgram != "":
		program = environmentProgram
	}
	arguments := environmentArguments
	if chosenArguments != "" {
		arguments = chosenArguments
	}
	return SpawnSettingsDomain{program: program, arguments: strings.Fields(arguments)}
}

// Program is the program spawned agents run.
func (s SpawnSettingsDomain) Program() string {
	return s.program
}

// Arguments is a copy of the extra options spawned agents receive before their task.
func (s SpawnSettingsDomain) Arguments() []string {
	return append([]string(nil), s.arguments...)
}

// SpawnPlanDomain is a validated request to spawn a Sub-agent for a caller.
type SpawnPlanDomain struct {
	name             string
	role             AgentRole
	task             string
	workspace        AgentWorkspace
	baseBranch       string
	shareWithAgentID string
	caller           AgentTokenClaimsVo
}

// NewSpawnPlanDomain trims and validates the request: name, then role, then task, then the workspace and the options
// that belong to it (a base branch only for a new worktree, an agent to share with only for a shared worktree).
func NewSpawnPlanDomain(dto SpawnAgentDto, caller AgentTokenClaimsVo) (SpawnPlanDomain, error) {
	name := strings.TrimSpace(dto.Name)
	if name == "" {
		return SpawnPlanDomain{}, ErrNameRequired
	}
	role := AgentRole(strings.TrimSpace(dto.Role))
	if !role.IsKnown() {
		return SpawnPlanDomain{}, ErrRoleUnknown
	}
	task := strings.TrimSpace(dto.TaskPrompt)
	if task == "" {
		return SpawnPlanDomain{}, ErrTaskRequired
	}
	workspace, err := NewAgentWorkspace(dto.Workspace)
	if err != nil {
		return SpawnPlanDomain{}, err
	}
	baseBranch, shareWithAgentID := strings.TrimSpace(dto.BaseBranch), strings.TrimSpace(dto.ShareWithAgentID)
	if baseBranch != "" && workspace != AgentWorkspaceNewWorktree {
		return SpawnPlanDomain{}, ErrBaseBranchUnexpected
	}
	if shareWithAgentID == "" && workspace == AgentWorkspaceSharedWorktree {
		return SpawnPlanDomain{}, ErrShareTargetRequired
	}
	if shareWithAgentID != "" && workspace != AgentWorkspaceSharedWorktree {
		return SpawnPlanDomain{}, ErrShareTargetUnexpected
	}
	return SpawnPlanDomain{
		name: name, role: role, task: task, workspace: workspace, baseBranch: baseBranch, shareWithAgentID: shareWithAgentID, caller: caller,
	}, nil
}

// Workspace is where the Sub-agent works.
func (p SpawnPlanDomain) Workspace() AgentWorkspace { return p.workspace }

// ShareWithAgentID is the agent whose worktree a shared-worktree Sub-agent joins; empty for the other workspaces.
func (p SpawnPlanDomain) ShareWithAgentID() string { return p.shareWithAgentID }

// BaseBranch is the branch to cut from: the requested one, else the caller's own, else empty (the repository's
// current branch).
func (p SpawnPlanDomain) BaseBranch(callerBranch string) string {
	if p.baseBranch != "" {
		return p.baseBranch
	}
	return callerBranch
}

// WorktreeRequest is the worktree to cut for a new-worktree Sub-agent.
func (p SpawnPlanDomain) WorktreeRequest(repositoryPath, callerBranch string) worktree.CreateWorktreeDto {
	return worktree.CreateWorktreeDto{RepositoryPath: repositoryPath, OwnerName: p.name, BaseBranch: p.BaseBranch(callerBranch)}
}

// AgentRequest is the Sub-agent to start in its folder: the spawn program with the Developer's options, then the
// end-of-options marker and the task as first message, one level deeper than the caller. The marker keeps a task that
// starts with "-" a message, so a task can never pass options (more privilege) to the program.
func (p SpawnPlanDomain) AgentRequest(settings SpawnSettingsDomain, workingDirectory string) agent.StartAgentDto {
	return agent.StartAgentDto{
		ProjectID:        p.caller.ProjectID,
		Name:             p.name,
		Role:             string(p.role),
		WorkingDirectory: workingDirectory,
		Command:          settings.Program(),
		Arguments:        append(settings.Arguments(), endOfOptions, p.task),
		ParentAgentID:    p.caller.AgentID,
		SpawnDepth:       p.caller.SpawnDepth + 1,
		QueueWhenFull:    true,
	}
}

// TeamMemberDomain is an agent together with the worktree it was spawned into (none for a root agent or an agent
// spawned into the project folder).
type TeamMemberDomain struct {
	member agent.AgentDto
	link   *AgentWorktree
}

// NewTeamMemberDomain joins an agent with its worktree link, which may be nil.
func NewTeamMemberDomain(member agent.AgentDto, link *AgentWorktree) TeamMemberDomain {
	return TeamMemberDomain{member: member, link: link}
}

// ToDto is the member as the team sees it.
func (t TeamMemberDomain) ToDto() TeamAgentDto {
	dto := TeamAgentDto{
		AgentID:          t.member.ID,
		Name:             t.member.Name,
		Role:             t.member.Role,
		Status:           string(t.member.Status),
		QueuePosition:    t.member.QueuePosition,
		ParentAgentID:    t.member.ParentAgentID,
		SpawnDepth:       t.member.SpawnDepth,
		WorkingDirectory: t.member.WorkingDirectory,
		CreatedAt:        t.member.CreatedAt,
	}
	if t.link != nil {
		dto.Branch = t.link.Branch
		dto.BaseBranch = t.link.BaseBranch
		dto.WorktreeID = t.link.WorktreeID
	}
	return dto
}

// MessageKind tells a plain message from a Result Report.
type MessageKind string

const (
	MessageKindMessage      MessageKind = "message"
	MessageKindResultReport MessageKind = "result_report"
)

// MessageDomain is one message from an agent to another agent of the same project.
type MessageDomain struct {
	id          string
	projectID   string
	senderID    string
	senderName  string
	recipientID string
	kind        MessageKind
	body        string
	createdAt   time.Time
}

// NewMessageDomain validates the body (not blank, at most 64 KiB) and gives the message a new identity.
func NewMessageDomain(projectID string, sender agent.AgentDto, recipientID string, kind MessageKind, body string, now time.Time) (MessageDomain, error) {
	if strings.TrimSpace(body) == "" {
		return MessageDomain{}, ErrMessageBodyRequired
	}
	if len(body) > maximumMessageBodyBytes {
		return MessageDomain{}, ErrMessageBodyTooLong
	}
	identity := make([]byte, messageIdentityBytes)
	if _, err := rand.Read(identity); err != nil {
		return MessageDomain{}, fmt.Errorf("generate message identity: %w", err)
	}
	return MessageDomain{
		id:          messageIDPrefix + hex.EncodeToString(identity),
		projectID:   projectID,
		senderID:    sender.ID,
		senderName:  sender.Name,
		recipientID: recipientID,
		kind:        kind,
		body:        body,
		createdAt:   now,
	}, nil
}

// ID is the identity of the message.
func (m MessageDomain) ID() string { return m.id }

// ToEntity is the record to store; it starts unread.
func (m MessageDomain) ToEntity() *Message {
	return &Message{
		ID:               m.id,
		ProjectID:        m.projectID,
		SenderAgentID:    m.senderID,
		SenderName:       m.senderName,
		RecipientAgentID: m.recipientID,
		Kind:             string(m.kind),
		Body:             m.body,
		CreatedAt:        m.createdAt,
	}
}

// ResultReportDomain is a Sub-agent's report of finished work.
type ResultReportDomain struct {
	sender       agent.AgentDto
	link         *AgentWorktree
	stats        worktree.DiffStatsDto
	countFailure error
	summary      string
}

// NewResultReportDomain gathers what the report says; link is nil for an agent that was not spawned into a worktree.
// The counts are the worktree's, so they include the work of every agent sharing it. countFailure is why the changes
// could not be counted, nil when stats holds the counts.
func NewResultReportDomain(sender agent.AgentDto, link *AgentWorktree, stats worktree.DiffStatsDto, countFailure error, summary string) ResultReportDomain {
	return ResultReportDomain{sender: sender, link: link, stats: stats, countFailure: countFailure, summary: summary}
}

// Body is the text the parent agent reads. The base named is the one the changes were counted against when known,
// since the one recorded at spawn time may have been deleted since.
func (r ResultReportDomain) Body() string {
	heading := fmt.Sprintf("Result report from %s (%s)", r.sender.Name, r.sender.ID)
	if r.link != nil {
		baseBranch := r.link.BaseBranch
		if r.stats.BaseBranch != "" {
			baseBranch = r.stats.BaseBranch
		}
		heading += fmt.Sprintf(" on branch %s (base %s)", r.link.Branch, baseBranch)
	}
	counts := fmt.Sprintf("%d files changed, %d insertions(+), %d deletions(-)", r.stats.FilesChanged, r.stats.Insertions, r.stats.Deletions)
	if r.countFailure != nil {
		counts = fmt.Sprintf("change counts unavailable: %v", r.countFailure)
	}
	return fmt.Sprintf("%s\n%s\n\n%s", heading, counts, r.summary)
}

// claudeServerConfig is one MCP server entry of Claude Code's configuration.
type claudeServerConfig struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type claudeMcpConfig struct {
	McpServers map[string]claudeServerConfig `json:"mcpServers"`
}

type claudeHookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type claudeHookGroup struct {
	Hooks []claudeHookCommand `json:"hooks"`
}

type claudeSettings struct {
	Hooks                   map[string][]claudeHookGroup `json:"hooks"`
	PromptSuggestionEnabled bool                         `json:"promptSuggestionEnabled"`
}

// ClaudeLaunchFilesDomain is the set-up Claude Code is given: the bridge to load and the turn reminders.
type ClaudeLaunchFilesDomain struct {
	programPath   string
	token         string
	homeDirectory string
}

// NewClaudeLaunchFilesDomain keeps what the files are built from.
func NewClaudeLaunchFilesDomain(programPath, token, homeDirectory string) ClaudeLaunchFilesDomain {
	return ClaudeLaunchFilesDomain{programPath: programPath, token: token, homeDirectory: homeDirectory}
}

// McpConfig is the content of the file named by --mcp-config: the bridge runs "<program> mcp" with the agent's token.
func (c ClaudeLaunchFilesDomain) McpConfig() []byte {
	content, _ := json.Marshal(claudeMcpConfig{McpServers: map[string]claudeServerConfig{
		BridgeName: {
			Type: "stdio", Command: c.programPath, Args: []string{"mcp"},
			Env: map[string]string{EnvironmentToken: c.token, EnvironmentHome: c.homeDirectory},
		},
	}})
	return content
}

// Settings is the content of the file named by --settings: unread messages are shown when a turn begins and when the
// agent is about to stop, and the prompt stays empty instead of suggesting what to type next.
func (c ClaudeLaunchFilesDomain) Settings() []byte {
	hook := []claudeHookGroup{{Hooks: []claudeHookCommand{{
		Type: "command", Command: "'" + strings.ReplaceAll(c.programPath, "'", `'\''`) + "' inbox --hook",
	}}}}
	content, _ := json.Marshal(claudeSettings{Hooks: map[string][]claudeHookGroup{"UserPromptSubmit": hook, "Stop": hook}, PromptSuggestionEnabled: false})
	return content
}

// SpawnDepthLimitDomain is the rule that agents may only spawn down to a fixed depth.
type SpawnDepthLimitDomain struct {
	maximum int
}

// NewSpawnDepthLimitDomain creates the rule; maximum is the deepest Spawn Depth an agent may have, 0 for no limit.
func NewSpawnDepthLimitDomain(maximum int) SpawnDepthLimitDomain {
	return SpawnDepthLimitDomain{maximum: maximum}
}

// Check refuses a spawn by an agent at callerDepth when the new Sub-agent would be deeper than the maximum.
func (d SpawnDepthLimitDomain) Check(callerDepth int) error {
	if d.maximum > 0 && callerDepth+1 > d.maximum {
		return ErrSpawnDepthLimit.WithDetail(fmt.Sprintf("max %d, finish the task yourself instead of spawning another agent", d.maximum))
	}
	return nil
}

type projectMessageWindow struct {
	sentAt  []time.Time
	warning *RateLimitWarningDto
}

// MessageRateDomain counts the messages each project's agents sent in the last minute and remembers which projects
// hit the limit. It is safe for concurrent use.
type MessageRateDomain struct {
	mutex    sync.Mutex
	limit    int
	projects map[string]*projectMessageWindow
}

// NewMessageRateDomain creates the counter; limit is the most messages a project may send per minute, 0 for no limit.
func NewMessageRateDomain(limit int) *MessageRateDomain {
	return &MessageRateDomain{limit: limit, projects: map[string]*projectMessageWindow{}}
}

// Limit is the most messages a project may send per minute; 0 means no limit.
func (r *MessageRateDomain) Limit() int {
	return r.limit
}

// Allow counts one message of the project sent at now and reports whether it may be delivered. A refused message is
// not counted; it raises the project's warning instead.
func (r *MessageRateDomain) Allow(projectID string, now time.Time) bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.limit == 0 {
		return true
	}
	window, found := r.projects[projectID]
	if !found {
		window = &projectMessageWindow{}
		r.projects[projectID] = window
	}
	cutoff := now.Add(-messageRateWindow)
	window.sentAt = slices.DeleteFunc(window.sentAt, func(sentAt time.Time) bool { return !sentAt.After(cutoff) })
	if len(window.sentAt) < r.limit {
		window.sentAt = append(window.sentAt, now)
		return true
	}
	if window.warning == nil {
		window.warning = &RateLimitWarningDto{ProjectID: projectID, LimitPerMinute: r.limit}
	}
	window.warning.RefusedCount++
	window.warning.LastRefusedAt = now
	return false
}

// Withdraw takes back the slot Allow counted for a message sent at sentAt, for a message that was not delivered after all.
func (r *MessageRateDomain) Withdraw(projectID string, sentAt time.Time) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if window, found := r.projects[projectID]; found {
		if index := slices.IndexFunc(window.sentAt, sentAt.Equal); index >= 0 {
			window.sentAt = slices.Delete(window.sentAt, index, index+1)
		}
	}
}

// Warning returns the project's warning, if it carries one.
func (r *MessageRateDomain) Warning(projectID string) (RateLimitWarningDto, bool) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	window, found := r.projects[projectID]
	if !found || window.warning == nil {
		return RateLimitWarningDto{}, false
	}
	return *window.warning, true
}

// Warnings lists every project's warning, sorted by project.
func (r *MessageRateDomain) Warnings() []RateLimitWarningDto {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	warnings := []RateLimitWarningDto{}
	for _, window := range r.projects {
		if window.warning != nil {
			warnings = append(warnings, *window.warning)
		}
	}
	slices.SortFunc(warnings, func(left, right RateLimitWarningDto) int { return strings.Compare(left.ProjectID, right.ProjectID) })
	return warnings
}

// Clear removes the project's warning; the messages already counted stay counted.
func (r *MessageRateDomain) Clear(projectID string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if window, found := r.projects[projectID]; found {
		window.warning = nil
	}
}
