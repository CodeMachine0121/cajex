package worktree

import (
	"path/filepath"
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
