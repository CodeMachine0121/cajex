package worktree

import (
	"fmt"
	"slices"
	"strings"
)

// namedUncommittedFiles is the most files a refusal names.
const namedUncommittedFiles = 20

// UncommittedFilesDomain is the files whose changes would be lost with a worktree.
type UncommittedFilesDomain struct {
	paths []string
}

// NewUncommittedFilesDomain orders the paths by name.
func NewUncommittedFilesDomain(paths []string) UncommittedFilesDomain {
	return UncommittedFilesDomain{paths: slices.Sorted(slices.Values(paths))}
}

// RefuseLoss refuses with the files' names when there are any: the first of them, then how many more.
func (u UncommittedFilesDomain) RefuseLoss() error {
	if len(u.paths) == 0 {
		return nil
	}
	named := strings.Join(u.paths[:min(len(u.paths), namedUncommittedFiles)], ", ")
	if more := len(u.paths) - namedUncommittedFiles; more > 0 {
		named += fmt.Sprintf(" and %d more", more)
	}
	return ErrWorktreeHasUncommittedChanges.WithDetail(named)
}
