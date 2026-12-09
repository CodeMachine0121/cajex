package worktree

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
)

const (
	branchPrefix       = "cajex/"
	checkoutFolderName = ".worktrees"
	excludeLine        = ".worktrees/"
	slugSeparator      = '-'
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

	ErrNothingToMerge                    = domainerror.New(domainerror.FailedPrecondition, "nothing to merge")
	ErrBaseCheckoutHasUncommittedChanges = domainerror.New(domainerror.FailedPrecondition, "base branch is checked out with uncommitted changes")
	ErrUntrackedFileWouldBeOverwritten   = domainerror.New(domainerror.FailedPrecondition, "merge would overwrite untracked files in the base branch folder")
	ErrBaseBranchMoved                   = domainerror.New(domainerror.FailedPrecondition, "base branch moved during the merge; try again")
	ErrMergedButNotRemoved               = domainerror.New(domainerror.FailedPrecondition, "merged but the worktree could not be removed")
	// ErrMergeBaseChanged is refused with the new base branch as its detail.
	ErrMergeBaseChanged = domainerror.New(domainerror.FailedPrecondition, "base branch changed since the merge was allowed; try again")
	// ErrWorktreeInUse is refused with the names of the agents as its detail.
	ErrWorktreeInUse = domainerror.New(domainerror.FailedPrecondition, "worktree is in use by an agent")
)

// WorktreeDomain is one worktree: whose it is, which branch it works on, and where its folder lives.
type WorktreeDomain struct {
	worktreeID     string
	repositoryPath string
	ownerName      string
	branch         string
	baseBranch     string
	checkoutPath   string
}

// NewWorktreeDomain derives the branch from the owner name and the folder from the identifier.
// An owner name with no letter or digit in it cannot name a branch and is refused.
func NewWorktreeDomain(worktreeID, repositoryPath, ownerName, baseBranch string) (WorktreeDomain, error) {
	slug := strings.Builder{}
	pendingSeparator := false
	for _, character := range strings.ToLower(ownerName) {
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
		return WorktreeDomain{}, ErrOwnerNameNotUsable
	}
	return WorktreeDomain{
		worktreeID:     worktreeID,
		repositoryPath: repositoryPath,
		ownerName:      ownerName,
		branch:         branchPrefix + slug.String(),
		baseBranch:     baseBranch,
		checkoutPath:   filepath.Join(repositoryPath, checkoutFolderName, worktreeID),
	}, nil
}

// WorktreeID is the identifier of the worktree.
func (w WorktreeDomain) WorktreeID() string { return w.worktreeID }

// RepositoryPath is the repository top folder.
func (w WorktreeDomain) RepositoryPath() string { return w.repositoryPath }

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
		ID:             w.worktreeID,
		RepositoryPath: w.repositoryPath,
		OwnerName:      w.ownerName,
		Branch:         w.branch,
		BaseBranch:     w.baseBranch,
		CheckoutPath:   w.checkoutPath,
	}
}

// ToDto is the shape handed to callers.
func (w WorktreeDomain) ToDto() WorktreeDto {
	return WorktreeDto{
		WorktreeID:     w.worktreeID,
		RepositoryPath: w.repositoryPath,
		OwnerName:      w.ownerName,
		Branch:         w.branch,
		BaseBranch:     w.baseBranch,
		CheckoutPath:   w.checkoutPath,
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

// ExcludeListDomain is the repository's private ignore list.
type ExcludeListDomain struct {
	content string
}

// NewExcludeListDomain wraps the current content of the list ("" when there is none yet).
func NewExcludeListDomain(content string) ExcludeListDomain {
	return ExcludeListDomain{content: content}
}

// WithLine returns the list content with the line present, and whether it changed.
// Other lines are kept, and the line is never added twice.
func (e ExcludeListDomain) WithLine(line string) (string, bool) {
	for _, existing := range strings.Split(e.content, "\n") {
		if strings.TrimSpace(existing) == line {
			return e.content, false
		}
	}
	content := e.content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + line + "\n", true
}

// MergeMessage is the message of the merged change: the given one trimmed, else one that names the owner and branch.
func (w WorktreeDomain) MergeMessage(given string) string {
	if trimmed := strings.TrimSpace(given); trimmed != "" {
		return trimmed
	}
	return fmt.Sprintf("Merge work of %s (%s)", w.ownerName, w.branch)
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
