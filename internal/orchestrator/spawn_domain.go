package orchestrator

import (
	"fmt"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/project"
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

// SpawnPlanDomain is a validated request to spawn a Sub-agent for a caller.
type SpawnPlanDomain struct {
	name             string
	role             AgentRole
	task             string
	workspace        AgentWorkspace
	baseBranch       string
	place            string
	branch           string
	shareWithAgentID string
	caller           AgentTokenClaimsVo
	program          string
	model            string
	permissionLevel  string
	board            string
}

// NewSpawnPlanDomain trims and validates the request: name, then role, then task, then the workspace and the options
// that belong to it (a base branch, a place and a branch only for a new worktree, an agent to share with only for a
// shared worktree). The program, model and level are kept as asked; the Agent Program chooser checks them.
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
	place, branch := strings.TrimSpace(dto.Place), strings.TrimSpace(dto.Branch)
	if place != "" && workspace != AgentWorkspaceNewWorktree {
		return SpawnPlanDomain{}, ErrPlaceUnexpected
	}
	if branch != "" && workspace != AgentWorkspaceNewWorktree {
		return SpawnPlanDomain{}, ErrBranchUnexpected
	}
	if shareWithAgentID == "" && workspace == AgentWorkspaceSharedWorktree {
		return SpawnPlanDomain{}, ErrShareTargetRequired
	}
	if shareWithAgentID != "" && workspace != AgentWorkspaceSharedWorktree {
		return SpawnPlanDomain{}, ErrShareTargetUnexpected
	}
	board := strings.TrimSpace(dto.Board)
	if board != "" {
		if _, err := agent.NewBoardNameVo(board); err != nil {
			return SpawnPlanDomain{}, err
		}
	}
	return SpawnPlanDomain{
		name: name, role: role, task: task, workspace: workspace, baseBranch: baseBranch, place: place, branch: branch,
		shareWithAgentID: shareWithAgentID, caller: caller,
		program: strings.TrimSpace(dto.Program), model: strings.TrimSpace(dto.Model), permissionLevel: strings.TrimSpace(dto.PermissionLevel),
		board: board,
	}, nil
}

// ProgramChoice is the spawner's choice of Agent Program, model and level, capped by the spawner's own level.
func (p SpawnPlanDomain) ProgramChoice(spawnerLevel agentprogram.PermissionLevel) agentprogram.ProgramChoiceDto {
	return agentprogram.ProgramChoiceDto{Program: p.program, Model: p.model, PermissionLevel: p.permissionLevel, SpawnerLevel: spawnerLevel}
}

// Workspace is where the Sub-agent works.
func (p SpawnPlanDomain) Workspace() AgentWorkspace { return p.workspace }

// ShareWithAgentID is the agent whose worktree a shared-worktree Sub-agent joins; empty for the other workspaces.
func (p SpawnPlanDomain) ShareWithAgentID() string { return p.shareWithAgentID }

// Place is where in the Project the new worktree is cut; empty means where the caller works.
func (p SpawnPlanDomain) Place() string { return p.place }

// BaseBranch is the branch to cut from: the requested one, else the caller's own, else empty (the repository's
// current branch).
func (p SpawnPlanDomain) BaseBranch(callerBranch string) string {
	if p.baseBranch != "" {
		return p.baseBranch
	}
	return callerBranch
}

// WorktreeRequest is the worktree to cut for a new-worktree Sub-agent, of the located Project Repository.
func (p SpawnPlanDomain) WorktreeRequest(place project.ProjectPlaceDto, callerBranch string) worktree.CreateWorktreeDto {
	return worktree.CreateWorktreeDto{
		ProjectID: place.ProjectID, ProjectName: place.ProjectName, RepositoryPath: place.RepositoryFolder,
		RepositoryPlace: place.RepositoryPlace, OwnerName: p.name, Branch: p.branch, BaseBranch: p.BaseBranch(callerBranch),
	}
}

// AgentRequest is the Sub-agent to start in its folder with its checked launch and its task as first message, one level
// deeper than the caller. The task is handed to the program's proxy, which gives it in a form the program can never
// read as an option.
func (p SpawnPlanDomain) AgentRequest(workingDirectory string, launch agentprogram.ProgramLaunchVo) agent.StartAgentDto {
	return agent.StartAgentDto{
		ProjectID:        p.caller.ProjectID,
		Name:             p.name,
		Role:             string(p.role),
		WorkingDirectory: workingDirectory,
		Launch:           &launch,
		Task:             p.task,
		ParentAgentID:    p.caller.AgentID,
		SpawnDepth:       p.caller.SpawnDepth + 1,
		QueueWhenFull:    true,
		Board:            p.board,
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

// CheckDepth refuses a spawn by an agent at callerDepth when the new Sub-agent would be deeper than the maximum.
func (d SpawnDepthLimitDomain) CheckDepth(callerDepth int) error {
	if d.maximum > 0 && callerDepth+1 > d.maximum {
		return ErrSpawnDepthLimit.WithDetail(fmt.Sprintf("max %d, finish the task yourself instead of spawning another agent", d.maximum))
	}
	return nil
}
