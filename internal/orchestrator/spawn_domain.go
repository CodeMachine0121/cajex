package orchestrator

import (
	"fmt"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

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
// (program: claude, options: none). Options are split the way a shell splits words (shellwords), so an option may
// hold blanks inside quotes; options a shell could not split are refused.
func NewSpawnSettingsDomain(chosenProgram, environmentProgram, chosenArguments, environmentArguments string) (SpawnSettingsDomain, error) {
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
	words, err := shellwords.Split(arguments)
	if err != nil {
		return SpawnSettingsDomain{}, fmt.Errorf("spawn options %q: %w", arguments, err)
	}
	return SpawnSettingsDomain{program: program, arguments: words}, nil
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
