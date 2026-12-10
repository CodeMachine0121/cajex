package worktree

import (
	"path/filepath"
	"strings"
)

// WorktreeHomeDomain is the folder new worktrees are kept in, sorted by Project, then Repository Place, then branch.
type WorktreeHomeDomain struct {
	home string
}

// NewWorktreeHomeDomain wraps the Worktree Home (absolute, links resolved).
func NewWorktreeHomeDomain(home string) WorktreeHomeDomain {
	return WorktreeHomeDomain{home: filepath.Clean(home)}
}

// FoldersAbove lists the folders between a worktree's folder and the home, deepest first: the folders a removed
// worktree may leave empty (a branch "feature/login" leaves "feature"). A folder outside the home lists nothing.
func (h WorktreeHomeDomain) FoldersAbove(checkoutPath string) []string {
	folders := []string{}
	if !strings.HasPrefix(filepath.Clean(checkoutPath), h.home+string(filepath.Separator)) {
		return folders
	}
	for folder := filepath.Dir(filepath.Clean(checkoutPath)); folder != h.home; folder = filepath.Dir(folder) {
		folders = append(folders, folder)
	}
	return folders
}

// CheckoutPath is where a worktree of the Project's repository on the branch is kept:
// <home>/<project>/<repository place>/<branch> (place "." adds nothing). A result that does not lie inside the
// repository's own folder under the home (a branch that climbs out of it) is refused with ErrBranchNameInvalid.
func (h WorktreeHomeDomain) CheckoutPath(projectName, repositoryPlace, branch string) (string, error) {
	repositoryFolder := filepath.Join(h.home, projectName, repositoryPlace)
	checkoutPath := filepath.Join(repositoryFolder, branch)
	if !strings.HasPrefix(repositoryFolder, h.home+string(filepath.Separator)) ||
		!strings.HasPrefix(checkoutPath, repositoryFolder+string(filepath.Separator)) {
		return "", ErrBranchNameInvalid
	}
	return checkoutPath, nil
}
