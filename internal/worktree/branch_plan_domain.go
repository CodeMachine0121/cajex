package worktree

// AddWorktreeMode is how the worktree's branch comes to be.
type AddWorktreeMode string

const (
	// AddWorktreeModeStart starts a new branch from the base branch.
	AddWorktreeModeStart AddWorktreeMode = "start"
	// AddWorktreeModeCheckout checks out a branch that exists on this machine, as it is.
	AddWorktreeModeCheckout AddWorktreeMode = "checkout"
	// AddWorktreeModeTrack makes a local branch following a branch of the shared remote.
	AddWorktreeModeTrack AddWorktreeMode = "track"
)

// BranchChoiceVo is the branch a worktree is asked for: the caller's own name for it, or one Cajex made up.
type BranchChoiceVo struct {
	Branch   string
	IsMadeUp bool
}

// WorktreeBranchesVo is the settled branch of a new worktree, its base branch, and how the branch comes to be.
type WorktreeBranchesVo struct {
	RepositoryPath string
	Branch         string
	Origin         BranchOrigin
	Mode           AddWorktreeMode
	BaseBranch     string
	// RemoteRef is the remote branch a tracked branch follows; empty for the other modes.
	RemoteRef string
}

// BranchStateVo is what the repository knows of a branch: whether it exists on this machine, the remote branch of
// the same name (empty when none), and the folder where it is checked out (empty when nowhere).
type BranchStateVo struct {
	LocalExists bool
	RemoteRef   string
	InUseAt     string
}

// BranchPlanDomain is the decision how a worktree gets onto its branch.
type BranchPlanDomain struct {
	mode      AddWorktreeMode
	remoteRef string
}

// NewBranchPlanDomain decides from the branch's state: a branch in use somewhere is refused, naming where; one on this
// machine is taken over as it is; one only on the shared remote is tracked; anything else is started from the base.
func NewBranchPlanDomain(branch string, state BranchStateVo) (BranchPlanDomain, error) {
	switch {
	case state.LocalExists && state.InUseAt != "":
		return BranchPlanDomain{}, ErrBranchInUse.WithDetail(branch + " is in use in " + state.InUseAt)
	case state.LocalExists:
		return BranchPlanDomain{mode: AddWorktreeModeCheckout}, nil
	case state.RemoteRef != "":
		return BranchPlanDomain{mode: AddWorktreeModeTrack, remoteRef: state.RemoteRef}, nil
	default:
		return BranchPlanDomain{mode: AddWorktreeModeStart}, nil
	}
}

// Mode is how the worktree is added.
func (p BranchPlanDomain) Mode() AddWorktreeMode { return p.mode }

// RemoteRef is the remote branch a tracked branch follows; empty for the other modes.
func (p BranchPlanDomain) RemoteRef() string { return p.remoteRef }

// Origin is whether Cajex starts the branch or takes it over.
func (p BranchPlanDomain) Origin() BranchOrigin {
	if p.mode == AddWorktreeModeStart {
		return BranchOriginStarted
	}
	return BranchOriginTakenOver
}
