package orchestrator

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/project"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// workspaceVo is where a Sub-agent works: a folder, and the worktree that holds it unless it is the project folder.
type workspaceVo struct {
	directory string
	worktree  worktree.WorktreeDto
	// createdForAgent is true only for a worktree that was cut for this very Sub-agent.
	createdForAgent bool
}

// ToLink is the record of an agent working here since now; nil in the project folder, which needs none.
func (w workspaceVo) ToLink(agentID, projectID string, now time.Time) *AgentWorktree {
	if w.worktree.WorktreeID == "" {
		return nil
	}
	return &AgentWorktree{
		AgentID: agentID, ProjectID: projectID, WorktreeID: w.worktree.WorktreeID,
		Branch: w.worktree.Branch, BaseBranch: w.worktree.BaseBranch, CheckoutPath: w.worktree.CheckoutPath, CreatedForAgent: w.createdForAgent, CreatedAt: now,
	}
}

// workspaceProvisioner finds the place a Sub-agent works in, and takes back what it made for one that did not start.
type workspaceProvisioner struct {
	links     IAgentWorktreeRepository
	worktrees IWorktreeProvisioner
	projects  IProjectReader
	agents    IAgentRunner
}

// Cut cuts a worktree of its own for the Sub-agent, from the place the plan names, else from where the caller works.
func (p *workspaceProvisioner) Cut(ctx context.Context, plan SpawnPlanDomain, caller agent.AgentDto) (workspaceVo, error) {
	callerWorktree, inWorktree, err := p.worktreeOf(ctx, caller)
	// A caller whose own worktree is gone works in no worktree: it names a place or is refused by Locate.
	if err != nil && !errors.Is(err, ErrSharedWorktreeGone) {
		return workspaceVo{}, err
	}
	requested := plan.Place()
	if requested == "" && inWorktree {
		// A worktree lies outside the Project Folder: the caller works in its repository.
		requested = callerWorktree.RepositoryPlace
	}
	located, err := p.projects.Locate(ctx, project.LocatePlaceDto{ProjectID: caller.ProjectID, Place: requested, From: caller.WorkingDirectory})
	if err != nil {
		return workspaceVo{}, err
	}
	// The caller's branch is a base only in its own repository.
	callerBranch := ""
	if inWorktree && filepath.Clean(callerWorktree.RepositoryPath) == filepath.Clean(located.RepositoryFolder) {
		callerBranch = callerWorktree.Branch
	}
	created, err := p.worktrees.Create(ctx, plan.WorktreeRequest(located, callerBranch))
	if err != nil {
		return workspaceVo{}, err
	}
	return workspaceVo{directory: filepath.Join(created.CheckoutPath, located.SubFolder), worktree: created, createdForAgent: true}, nil
}

// Join finds the worktree another agent of the Project works in.
func (p *workspaceProvisioner) Join(ctx context.Context, owner project.ProjectDto, agentID string) (workspaceVo, error) {
	target, err := p.agents.Get(ctx, agentID)
	if err != nil {
		return workspaceVo{}, err
	}
	if target.ProjectID != owner.ProjectID {
		return workspaceVo{}, ErrAgentNotFound
	}
	shared, found, err := p.worktreeOf(ctx, target)
	if err != nil {
		return workspaceVo{}, err
	}
	if !found {
		// A spawned agent works in the project folder or in a worktree; elsewhere, its worktree was removed
		// (and its link with it). An agent the Developer started may work in any folder.
		if target.ParentAgentID != "" && filepath.Clean(target.WorkingDirectory) != filepath.Clean(owner.RootPath) {
			return workspaceVo{}, ErrSharedWorktreeGone
		}
		return workspaceVo{}, ErrNoWorktreeToShare
	}
	return workspaceVo{directory: shared.CheckoutPath, worktree: shared}, nil
}

// TakeBack removes a worktree that was cut for a Sub-agent that does not work in it after all; any other workspace stays.
func (p *workspaceProvisioner) TakeBack(ctx context.Context, workspace workspaceVo) error {
	if !workspace.createdForAgent {
		return nil
	}
	return p.worktrees.Remove(ctx, worktree.RemoveWorktreeDto{WorktreeID: workspace.worktree.WorktreeID, Force: true})
}

// worktreeOf finds the worktree an agent of the Project works in: the one it was spawned into (or given to share),
// else, for an agent the Developer started, the one whose folder it starts in. found is false when it works in none.
// A linked worktree that is gone is ErrSharedWorktreeGone: it must not be handed out as a place to start in.
func (p *workspaceProvisioner) worktreeOf(ctx context.Context, member agent.AgentDto) (worktree.WorktreeDto, bool, error) {
	link, err := p.links.FindByAgentID(ctx, member.ID)
	switch {
	case err == nil:
		linked, err := p.worktrees.Get(ctx, link.WorktreeID)
		if errors.Is(err, worktree.ErrWorktreeNotFound) {
			return worktree.WorktreeDto{}, false, ErrSharedWorktreeGone
		}
		return linked, err == nil, err
	case !errors.Is(err, ErrAgentWorktreeNotFound):
		return worktree.WorktreeDto{}, false, err
	}
	worktrees, err := p.worktrees.ListByProject(ctx, member.ProjectID)
	if err != nil {
		return worktree.WorktreeDto{}, false, err
	}
	index := slices.IndexFunc(worktrees, func(candidate worktree.WorktreeDto) bool {
		return candidate.CheckoutPath != "" && filepath.Clean(candidate.CheckoutPath) == filepath.Clean(member.WorkingDirectory)
	})
	if index < 0 {
		return worktree.WorktreeDto{}, false, nil
	}
	return worktrees[index], true, nil
}
