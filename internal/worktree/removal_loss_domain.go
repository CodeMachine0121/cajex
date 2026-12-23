package worktree

import "slices"

// RemovalLossVo is what removing a worktree loses: its uncommitted files and, when its branch goes with it, the commits
// its base branch does not hold.
type RemovalLossVo struct {
	files           []string
	branchTip       string
	unmergedCommits bool
}

// NewRemovalLossVo orders the files by name. branchTip is the latest change of a branch that is deleted with the
// worktree, empty for a branch that is kept.
func NewRemovalLossVo(files []string, branchTip string, unmergedCommits bool) RemovalLossVo {
	return RemovalLossVo{files: slices.Sorted(slices.Values(files)), branchTip: branchTip, unmergedCommits: unmergedCommits}
}

// Files lists the files whose uncommitted changes are lost, sorted.
func (l RemovalLossVo) Files() []string { return slices.Clone(l.files) }

// HasUnmergedCommits reports whether commits are lost with the branch.
func (l RemovalLossVo) HasUnmergedCommits() bool { return l.unmergedCommits }

// Equals reports whether the same files and the same commits are lost.
func (l RemovalLossVo) Equals(other RemovalLossVo) bool {
	return slices.Equal(l.files, other.files) && l.branchTip == other.branchTip && l.unmergedCommits == other.unmergedCommits
}
