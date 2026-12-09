// Package git runs the developer's git program for features that need repository facts.
package git

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/project"
)

// RepositoryProxy finds a repository's top folder with the git program.
type RepositoryProxy struct{}

// NewRepositoryProxy creates the proxy.
func NewRepositoryProxy() *RepositoryProxy {
	return &RepositoryProxy{}
}

// TopLevel returns the top folder of the repository containing path, links resolved.
func (p *RepositoryProxy) TopLevel(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--show-toplevel").Output() // #nosec G204 -- fixed git binary, arguments passed without a shell
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return "", project.ErrNotARepository
		}
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(strings.TrimSpace(string(output)))
	if err != nil {
		return "", project.ErrNotARepository
	}
	return filepath.Clean(resolved), nil
}

// CurrentBranch returns the branch checked out at path; a detached HEAD has none.
func (p *RepositoryProxy) CurrentBranch(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "symbolic-ref", "--short", "-q", "HEAD").Output() // #nosec G204 -- fixed git binary, arguments passed without a shell
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
