package worktree

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	// branchPrefix is where the branches Cajex makes up live.
	branchPrefix  = "cajex/"
	slugSeparator = '-'
)

// Refusals the worktree feature raises.
var (
	ErrOwnerNameNotUsable            = domainerror.New(domainerror.InvalidArgument, "owner name is not usable")
	ErrRepositoryPathNotAbsolute     = domainerror.New(domainerror.InvalidArgument, "repository path must be absolute")
	ErrNotARepository                = domainerror.New(domainerror.InvalidArgument, "not a git repository")
	ErrBaseBranchNotFound            = domainerror.New(domainerror.NotFound, "base branch not found")
	ErrNoCurrentBranch               = domainerror.New(domainerror.FailedPrecondition, "repository has no current branch; name a base branch")
	ErrWorktreeBranchExists          = domainerror.New(domainerror.AlreadyExists, "worktree branch already exists")
	ErrWorktreeNotFound              = domainerror.New(domainerror.NotFound, "worktree not found")
	ErrWorktreeHasUncommittedChanges = domainerror.New(domainerror.FailedPrecondition, "worktree has uncommitted changes")
	ErrBranchNameInvalid             = domainerror.New(domainerror.InvalidArgument, "not a valid branch name")
	// ErrBranchInUse is refused with "<branch> is in use in <folder>" as its detail.
	ErrBranchInUse          = domainerror.New(domainerror.FailedPrecondition, "branch is in use elsewhere")
	ErrWorktreeFolderExists = domainerror.New(domainerror.AlreadyExists, "worktree folder already exists")
	ErrNotInProject         = domainerror.New(domainerror.FailedPrecondition, "folder is not inside a Project")

	ErrNothingToMerge                    = domainerror.New(domainerror.FailedPrecondition, "nothing to merge")
	ErrBaseCheckoutHasUncommittedChanges = domainerror.New(domainerror.FailedPrecondition, "base branch is checked out with uncommitted changes")
	ErrUntrackedFileWouldBeOverwritten   = domainerror.New(domainerror.FailedPrecondition, "merge would overwrite untracked files in the base branch folder")
	ErrBaseBranchMoved                   = domainerror.New(domainerror.FailedPrecondition, "base branch moved during the merge; try again")
	ErrMergedButNotRemoved               = domainerror.New(domainerror.FailedPrecondition, "merged but the worktree could not be removed")
	// ErrMergeBaseChanged is refused with the new base branch as its detail.
	ErrMergeBaseChanged = domainerror.New(domainerror.FailedPrecondition, "base branch changed since the merge was allowed; try again")
	// ErrWorktreeInUse is refused with the names of the agents as its detail.
	ErrWorktreeInUse = domainerror.New(domainerror.FailedPrecondition, "worktree is in use by an agent")

	ErrRemovalRefused         = domainerror.New(domainerror.PermissionDenied, "the Developer refused to remove the worktree")
	ErrRemovalUnanswered      = domainerror.New(domainerror.FailedPrecondition, "the Developer did not answer in time")
	ErrRemovalAlreadyAsked    = domainerror.New(domainerror.FailedPrecondition, "the Developer is already asked about this worktree")
	ErrRemovalLossChanged     = domainerror.New(domainerror.FailedPrecondition, "the worktree changed since the Developer was asked; ask again")
	ErrRemovalRequestNotFound = domainerror.New(domainerror.NotFound, "removal request no longer waits")
	ErrRemovalDaemonStopping  = domainerror.New(domainerror.FailedPrecondition, "the Daemon is stopping; the worktree was not removed")
)

// BranchOrigin says whether Cajex started a worktree's branch (and may delete it) or took it over (and never does).
type BranchOrigin string

const (
	// BranchOriginStarted is a branch Cajex started (made up or named); records made before origins were kept read "".
	BranchOriginStarted BranchOrigin = "started"
	// BranchOriginTakenOver is a branch that existed (on this machine or on the shared remote) and was taken over.
	BranchOriginTakenOver BranchOrigin = "taken_over"
)

// WorktreeDomain is one worktree: whose it is, which branch it works on, and where its folder lives.
type WorktreeDomain struct {
	worktreeID      string
	projectID       string
	repositoryPath  string
	repositoryPlace string
	ownerName       string
	branch          string
	branchOrigin    BranchOrigin
	baseBranch      string
	checkoutPath    string
}

// NewWorktreeDomain is a new worktree of the requested repository on the settled branches, at its folder.
func NewWorktreeDomain(worktreeID string, request CreateWorktreeDto, branches WorktreeBranchesVo, checkoutPath string) WorktreeDomain {
	return WorktreeDomain{
		worktreeID: worktreeID, projectID: request.ProjectID, repositoryPath: branches.RepositoryPath, repositoryPlace: request.RepositoryPlace,
		ownerName: request.OwnerName, branch: branches.Branch, branchOrigin: branches.Origin, baseBranch: branches.BaseBranch, checkoutPath: checkoutPath,
	}
}

// ToAddWorktree is what cuts the worktree on disk.
func (w WorktreeDomain) ToAddWorktree(branches WorktreeBranchesVo) AddWorktreeDto {
	return AddWorktreeDto{
		RepositoryPath: w.repositoryPath, CheckoutPath: w.checkoutPath, Branch: w.branch,
		Mode: branches.Mode, BaseBranch: w.baseBranch, RemoteRef: branches.RemoteRef,
	}
}

// OwnerNameDomain is the name of the agent a worktree is for.
type OwnerNameDomain struct {
	name string
}

// NewOwnerNameDomain wraps the owner name as given.
func NewOwnerNameDomain(name string) OwnerNameDomain {
	return OwnerNameDomain{name: name}
}

// MadeUpBranch is the branch Cajex makes up for the owner: "cajex/" and the name in lower case, letters and digits
// only, runs of anything else joined by "-". A name with no letter or digit cannot name a branch and is refused.
func (o OwnerNameDomain) MadeUpBranch() (string, error) {
	slug := strings.Builder{}
	pendingSeparator := false
	for _, character := range strings.ToLower(o.name) {
		if (character >= 'a' && character <= 'z') || (character >= '0' && character <= '9') {
			if pendingSeparator && slug.Len() > 0 {
				slug.WriteRune(slugSeparator)
			}
			pendingSeparator = false
			slug.WriteRune(character)
			continue
		}
		pendingSeparator = true
	}
	if slug.Len() == 0 {
		return "", ErrOwnerNameNotUsable
	}
	return branchPrefix + slug.String(), nil
}

// WorktreeID is the identifier of the worktree.
func (w WorktreeDomain) WorktreeID() string { return w.worktreeID }

// RepositoryPath is the repository top folder.
func (w WorktreeDomain) RepositoryPath() string { return w.repositoryPath }

// ProjectID is the Project the worktree belongs to; empty for a record not adopted yet.
func (w WorktreeDomain) ProjectID() string { return w.projectID }

// RepositoryPlace is the repository's place inside the Project Folder.
func (w WorktreeDomain) RepositoryPlace() string { return w.repositoryPlace }

// OwnsBranch reports whether Cajex started the branch and so may delete it. Only a branch recorded as taken over is
// never deleted; records made before origins were kept only ever held branches Cajex started.
func (w WorktreeDomain) OwnsBranch() bool { return w.branchOrigin != BranchOriginTakenOver }

// OwnerName is the name the caller gave.
func (w WorktreeDomain) OwnerName() string { return w.ownerName }

// Branch is the branch the worktree works on.
func (w WorktreeDomain) Branch() string { return w.branch }

// BaseBranch is the branch the worktree was cut from.
func (w WorktreeDomain) BaseBranch() string { return w.baseBranch }

// CheckoutPath is the worktree's folder.
func (w WorktreeDomain) CheckoutPath() string { return w.checkoutPath }

// WithBaseBranch is the same worktree cut from another base branch.
func (w WorktreeDomain) WithBaseBranch(baseBranch string) WorktreeDomain {
	w.baseBranch = baseBranch
	return w
}

// RepointedPast is the worktree with its base moved past the removed one: a worktree cut from the removed worktree's
// branch now counts from where that branch was cut, so the chain of bases stays unbroken. It reports false for a
// worktree that was not cut from the removed one.
func (w WorktreeDomain) RepointedPast(removed WorktreeDomain) (WorktreeDomain, bool) {
	if w.worktreeID == removed.worktreeID || w.repositoryPath != removed.repositoryPath || w.baseBranch != removed.branch {
		return w, false
	}
	return w.WithBaseBranch(removed.baseBranch), true
}

// ToEntity is the record to store.
func (w WorktreeDomain) ToEntity() *Worktree {
	return &Worktree{
		ID:              w.worktreeID,
		ProjectID:       w.projectID,
		RepositoryPath:  w.repositoryPath,
		RepositoryPlace: w.repositoryPlace,
		OwnerName:       w.ownerName,
		Branch:          w.branch,
		BranchOrigin:    string(w.branchOrigin),
		BaseBranch:      w.baseBranch,
		CheckoutPath:    w.checkoutPath,
	}
}

// ToDto is the shape handed to callers.
func (w WorktreeDomain) ToDto() WorktreeDto {
	origin := w.branchOrigin
	if origin == "" {
		origin = BranchOriginStarted
	}
	return WorktreeDto{
		WorktreeID:      w.worktreeID,
		ProjectID:       w.projectID,
		RepositoryPath:  w.repositoryPath,
		RepositoryPlace: w.repositoryPlace,
		OwnerName:       w.ownerName,
		Branch:          w.branch,
		BranchOrigin:    string(origin),
		BaseBranch:      w.baseBranch,
		CheckoutPath:    w.checkoutPath,
	}
}

// BaseLineageDomain knows, for the recorded worktrees of one repository, which branch each worktree branch was cut from.
type BaseLineageDomain struct {
	baseOf map[string]string
}

// NewBaseLineageDomain reads the lineage off the repository's worktrees.
func NewBaseLineageDomain(worktrees []WorktreeDomain) BaseLineageDomain {
	baseOf := make(map[string]string, len(worktrees))
	for _, recorded := range worktrees {
		baseOf[recorded.branch] = recorded.baseBranch
	}
	return BaseLineageDomain{baseOf: baseOf}
}

// Candidates lists the branch, then the branch it was cut from, and so on up the recorded chain, each branch once.
// The first one that still exists is the base to count from.
func (l BaseLineageDomain) Candidates(branch string) []string {
	candidates := []string{}
	seen := map[string]bool{}
	for branch != "" && !seen[branch] {
		seen[branch] = true
		candidates = append(candidates, branch)
		branch = l.baseOf[branch]
	}
	return candidates
}

// MergeMessage is the message of the merged change: the given one trimmed, else one that names the owner and branch.
func (w WorktreeDomain) MergeMessage(given string) string {
	if trimmed := strings.TrimSpace(given); trimmed != "" {
		return trimmed
	}
	return fmt.Sprintf("Merge work of %s (%s)", w.ownerName, w.branch)
}

// ToCommitTree is the change that lands the tried merge on the base branch.
func (w WorktreeDomain) ToCommitTree(trial mergeTrialVo, message string) CommitTreeDto {
	return CommitTreeDto{
		RepositoryPath: w.repositoryPath, TreeID: trial.merge.TreeID(), ParentCommitID: trial.base.CommitID(), Message: w.MergeMessage(message),
	}
}

// MergeTreeVo is the outcome of a dry-run merge: the tree the merge would produce and the files that conflict.
type MergeTreeVo struct {
	treeID           string
	conflictingPaths []string
}

// NewMergeTreeVo sorts and de-duplicates the conflicting paths.
func NewMergeTreeVo(treeID string, conflictingPaths []string) MergeTreeVo {
	paths := slices.Clone(conflictingPaths)
	slices.Sort(paths)
	return MergeTreeVo{treeID: treeID, conflictingPaths: slices.Compact(paths)}
}

// TreeID is the tree the merge produces.
func (m MergeTreeVo) TreeID() string { return m.treeID }

// ConflictingPaths lists the conflicting files, sorted and unique.
func (m MergeTreeVo) ConflictingPaths() []string { return slices.Clone(m.conflictingPaths) }

// HasConflicts reports whether any file conflicts.
func (m MergeTreeVo) HasConflicts() bool { return len(m.conflictingPaths) > 0 }

// BranchTipVo is the latest change of a branch and the tree it holds.
type BranchTipVo struct {
	commitID string
	treeID   string
}

// NewBranchTipVo wraps a branch's latest change and its tree.
func NewBranchTipVo(commitID, treeID string) BranchTipVo {
	return BranchTipVo{commitID: commitID, treeID: treeID}
}

// CommitID is the branch's latest change.
func (b BranchTipVo) CommitID() string { return b.commitID }

// TreeID is the tree of the latest change.
func (b BranchTipVo) TreeID() string { return b.treeID }

// AlreadyContains reports whether the merge would leave the branch's files as they are, so there is nothing to merge.
func (b BranchTipVo) AlreadyContains(merge MergeTreeVo) bool {
	return b.treeID == merge.treeID
}

// mergeTrialVo is a merge tried in memory: the base branch's tip it was made against, and what it would give.
type mergeTrialVo struct {
	base  BranchTipVo
	merge MergeTreeVo
}

// ChangesNothing reports whether the base branch already holds all of the work; work that conflicts is not in it.
func (t mergeTrialVo) ChangesNothing() bool {
	return !t.merge.HasConflicts() && t.base.AlreadyContains(t.merge)
}
