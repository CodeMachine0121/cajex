package authorization

import "context"

// ReachUseCase finds what a caller may act on and refuses Subtree Actions outside it.
type ReachUseCase struct {
	agents    IAgentTreeReader
	worktrees IWorktreeCutReader
	merges    IMergeTargetReader
}

// NewReachUseCase creates the use case around the readers of the agent tree, of the Worktrees cut for agents and of
// the Worktrees merges write into.
func NewReachUseCase(agents IAgentTreeReader, worktrees IWorktreeCutReader, merges IMergeTargetReader) *ReachUseCase {
	return &ReachUseCase{agents: agents, worktrees: worktrees, merges: merges}
}

// Reach is everything for the Developer and the Agent Subtree of the agent the call acts for; a call that belongs to
// no agent reaches nothing and is refused as for the Developer only.
func (u *ReachUseCase) Reach(ctx context.Context, caller CallerVo) (ReachDomain, error) {
	if caller.Kind == CallerKindDeveloper {
		return ReachDomain{everything: true}, nil
	}
	if caller.AgentID == "" {
		return ReachDomain{}, ErrDeveloperOnly
	}
	projectAgents, err := u.agents.ProjectAgentsOf(ctx, caller.AgentID)
	if err != nil {
		return ReachDomain{}, err
	}
	return NewReachDomain(caller.AgentID, projectAgents), nil
}

// RequireAgent refuses with ErrOutsideReach when the agent is outside the caller's reach.
func (u *ReachUseCase) RequireAgent(ctx context.Context, caller CallerVo, agentID string) error {
	reach, err := u.Reach(ctx, caller)
	if err != nil {
		return err
	}
	if !reach.IncludesAgent(agentID) {
		return ErrOutsideReach
	}
	return nil
}

// RequireWorktree refuses with ErrOutsideReach when the Worktree was not cut for the caller's Agent Subtree or a live
// agent outside it works there.
func (u *ReachUseCase) RequireWorktree(ctx context.Context, caller CallerVo, worktreeID string) error {
	reach, err := u.Reach(ctx, caller)
	if err != nil || reach.everything {
		return err
	}
	cut, found, err := u.worktrees.WorktreeCutFor(ctx, worktreeID)
	if err != nil {
		return err
	}
	if !found || cut.CheckoutPath == "" || !reach.IncludesAgent(cut.AgentID) {
		return ErrOutsideReach
	}
	workers, err := u.agents.LiveAgentIDsWorkingIn(ctx, cut.CheckoutPath)
	if err != nil {
		return err
	}
	if !reach.IncludesWorktree(cut, workers) {
		return ErrOutsideReach
	}
	return nil
}

// RequireMerge refuses with ErrOutsideReach a merge of a Worktree outside the caller's reach, or one whose base branch
// is the branch of a Worktree outside it: a merge writes into its base branch, so an agent may only write into its
// own Agent Subtree's Worktrees or into a branch no Worktree owns, such as the project folder's. It returns the base
// branch it approved, which the merge must still find under its lock; empty for the Developer, who may merge anywhere.
func (u *ReachUseCase) RequireMerge(ctx context.Context, caller CallerVo, worktreeID string) (string, error) {
	if err := u.RequireWorktree(ctx, caller, worktreeID); err != nil || caller.Kind == CallerKindDeveloper {
		return "", err
	}
	target, err := u.merges.MergeTargetOf(ctx, worktreeID)
	if err != nil {
		return "", err
	}
	if target.BaseBranch == "" {
		return "", ErrOutsideReach
	}
	if target.WorktreeID != "" {
		if err := u.RequireWorktree(ctx, caller, target.WorktreeID); err != nil {
			return "", err
		}
	}
	return target.BaseBranch, nil
}
