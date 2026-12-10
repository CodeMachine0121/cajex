package orchestrator

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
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

// SpawnSettingsDomain says which program spawned agents run, with which extra options, and which models a spawning
// agent may choose for its Sub-agent (the Allowed Models).
type SpawnSettingsDomain struct {
	program       string
	arguments     []string
	allowedModels []string
}

// NewSpawnSettingsDomain picks each setting from the start-up choice, else the environment, else the default
// (program: claude, options: none, Allowed Models: none). Options are split the way a shell splits words
// (shellwords), so an option may hold blanks inside quotes; options a shell could not split are refused. The Allowed
// Models are a comma-separated list of model names, each trimmed, empty entries dropped; an entry that is not a model
// name (a blank inside, a leading "-", an "=") is refused, so a model can never be read as an option.
func NewSpawnSettingsDomain(sources SpawnSettingsSourcesDto) (SpawnSettingsDomain, error) {
	program := cmp.Or(sources.ChosenProgram, sources.EnvironmentProgram, defaultSpawnProgram)
	arguments := cmp.Or(sources.ChosenArguments, sources.EnvironmentArguments)
	words, err := shellwords.Split(arguments)
	if err != nil {
		return SpawnSettingsDomain{}, fmt.Errorf("spawn options %q: %w", arguments, err)
	}
	allowedModels := []string{}
	for entry := range strings.SplitSeq(cmp.Or(sources.ChosenModels, sources.EnvironmentModels), ",") {
		model := strings.TrimSpace(entry)
		if model == "" {
			continue
		}
		if strings.HasPrefix(model, "-") || strings.ContainsAny(model, "=") || strings.IndexFunc(model, unicode.IsSpace) >= 0 {
			return SpawnSettingsDomain{}, fmt.Errorf("allowed model %q is not a model name", model)
		}
		allowedModels = append(allowedModels, model)
	}
	return SpawnSettingsDomain{program: program, arguments: words, allowedModels: allowedModels}, nil
}

// Program is the program spawned agents run.
func (s SpawnSettingsDomain) Program() string {
	return s.program
}

// Arguments is a copy of the extra options spawned agents receive before their task.
func (s SpawnSettingsDomain) Arguments() []string {
	return append([]string(nil), s.arguments...)
}

// AllowedModels is a copy of the models a spawning agent may choose.
func (s SpawnSettingsDomain) AllowedModels() []string {
	return slices.Clone(s.allowedModels)
}

// ArgumentsFor is the options a Sub-agent on the chosen model receives: the Developer's options unchanged when no model
// is chosen; for an Allowed Model, the options without any model they name, then "--model" and the chosen model, so
// the program sees one model only. Any other model is refused, naming the Allowed Models.
func (s SpawnSettingsDomain) ArgumentsFor(model string) ([]string, error) {
	if model == "" {
		return s.Arguments(), nil
	}
	if len(s.allowedModels) == 0 {
		return nil, ErrModelNotAllowed.WithDetail("no model may be chosen")
	}
	if !slices.Contains(s.allowedModels, model) {
		return nil, ErrModelNotAllowed.WithDetail("allowed: " + strings.Join(s.allowedModels, ", "))
	}
	arguments := make([]string, 0, len(s.arguments)+2)
	for index := 0; index < len(s.arguments); index++ {
		switch argument := s.arguments[index]; {
		case argument == modelOption:
			index++ // the model it names goes with it
		case strings.HasPrefix(argument, modelOption+"="):
			// the model is part of the option itself
		default:
			arguments = append(arguments, argument)
		}
	}
	return append(arguments, modelOption, model), nil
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
	arguments        []string
	model            string
}

// NewSpawnPlanDomain trims and validates the request: name, then role, then task, then the workspace and the options
// that belong to it (a base branch, a place and a branch only for a new worktree, an agent to share with only for a
// shared worktree), then the
// model against the settings' Allowed Models, which also fixes the program and its options.
func NewSpawnPlanDomain(dto SpawnAgentDto, caller AgentTokenClaimsVo, settings SpawnSettingsDomain) (SpawnPlanDomain, error) {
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
	model := strings.TrimSpace(dto.Model)
	arguments, err := settings.ArgumentsFor(model)
	if err != nil {
		return SpawnPlanDomain{}, err
	}
	return SpawnPlanDomain{
		name: name, role: role, task: task, workspace: workspace, baseBranch: baseBranch, place: place, branch: branch,
		shareWithAgentID: shareWithAgentID, caller: caller,
		program: settings.Program(), arguments: arguments, model: model,
	}, nil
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

// AgentRequest is the Sub-agent to start in its folder: the spawn program with the Developer's options (its model
// replaced by the chosen one), then the end-of-options marker and the task as first message, one level deeper than the
// caller. The marker keeps a task that starts with "-" a message, so a task can never pass options (more privilege) to
// the program.
func (p SpawnPlanDomain) AgentRequest(workingDirectory string) agent.StartAgentDto {
	return agent.StartAgentDto{
		ProjectID:        p.caller.ProjectID,
		Name:             p.name,
		Role:             string(p.role),
		WorkingDirectory: workingDirectory,
		Command:          p.program,
		Arguments:        append(slices.Clone(p.arguments), endOfOptions, p.task),
		Model:            p.model,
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
