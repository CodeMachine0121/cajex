// Package git runs the git command line for the features that need a repository.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// WorktreeProxy implements worktree.IWorktreeProxy with the git command line and the repository's exclude file.
type WorktreeProxy struct{}

// NewWorktreeProxy creates the proxy.
func NewWorktreeProxy() *WorktreeProxy {
	return &WorktreeProxy{}
}

// run executes git inside dir (never through a shell) and returns its trimmed output; stderr goes into the error.
func (p *WorktreeProxy) run(ctx context.Context, dir string, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, arguments...)...)
	var output, failure bytes.Buffer
	command.Stdout = &output
	command.Stderr = &failure
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", arguments[0], err, strings.TrimSpace(failure.String()))
	}
	return strings.TrimSpace(output.String()), nil
}

func exitedWith(err error, code int) bool {
	var exitError *exec.ExitError
	return errors.As(err, &exitError) && exitError.ExitCode() == code
}

// RepositoryRoot returns the repository top folder as git reports it.
func (p *WorktreeProxy) RepositoryRoot(ctx context.Context, path string) (string, error) {
	root, err := p.run(ctx, path, "rev-parse", "--show-toplevel")
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", worktree.ErrNotARepository
	}
	return root, nil
}

// CurrentBranch returns the checked-out branch, or ErrNoCurrentBranch when HEAD is detached.
func (p *WorktreeProxy) CurrentBranch(ctx context.Context, repositoryPath string) (string, error) {
	branch, err := p.run(ctx, repositoryPath, "symbolic-ref", "--quiet", "--short", "HEAD")
	if exitedWith(err, 1) {
		return "", worktree.ErrNoCurrentBranch
	}
	return branch, err
}

// BranchExists reports whether a local branch of that name exists.
func (p *WorktreeProxy) BranchExists(ctx context.Context, repositoryPath, branch string) (bool, error) {
	_, err := p.run(ctx, repositoryPath, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
	if exitedWith(err, 1) {
		return false, nil
	}
	return err == nil, err
}

// ReadExcludeList returns the private ignore list, "" when the file does not exist.
func (p *WorktreeProxy) ReadExcludeList(ctx context.Context, repositoryPath string) (string, error) {
	excludePath, err := p.excludePath(ctx, repositoryPath)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(excludePath)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(content), err
}

// WriteExcludeList replaces the private ignore list, creating its folder when needed.
func (p *WorktreeProxy) WriteExcludeList(ctx context.Context, repositoryPath, content string) error {
	excludePath, err := p.excludePath(ctx, repositoryPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(excludePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(excludePath, []byte(content), 0o644)
}

func (p *WorktreeProxy) excludePath(ctx context.Context, repositoryPath string) (string, error) {
	excludePath, err := p.run(ctx, repositoryPath, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return "", err
	}
	if filepath.IsAbs(excludePath) {
		return excludePath, nil
	}
	return filepath.Join(repositoryPath, excludePath), nil
}

// AddWorktree cuts the new branch from the base branch and checks it out in the new folder.
func (p *WorktreeProxy) AddWorktree(ctx context.Context, dto worktree.AddWorktreeDto) error {
	_, err := p.run(ctx, dto.RepositoryPath, "worktree", "add", "-b", dto.Branch, "--", dto.CheckoutPath, dto.BaseBranch)
	return err
}

// PathExists reports whether something exists at the path.
func (p *WorktreeProxy) PathExists(_ context.Context, path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// HasUncommittedChanges reports changed tracked files and untracked files alike.
func (p *WorktreeProxy) HasUncommittedChanges(ctx context.Context, checkoutPath string) (bool, error) {
	status, err := p.run(ctx, checkoutPath, "status", "--porcelain")
	return status != "", err
}

// RemoveWorktree force-removes the worktree folder, or prunes the repository's record of it when the folder is gone.
func (p *WorktreeProxy) RemoveWorktree(ctx context.Context, repositoryPath, checkoutPath string) error {
	if !p.PathExists(ctx, checkoutPath) {
		return p.Prune(ctx, repositoryPath)
	}
	_, err := p.run(ctx, repositoryPath, "worktree", "remove", "--force", "--", checkoutPath)
	return err
}

// DeleteBranch deletes the branch even when unmerged; a branch that is already gone is fine.
func (p *WorktreeProxy) DeleteBranch(ctx context.Context, repositoryPath, branch string) error {
	exists, err := p.BranchExists(ctx, repositoryPath, branch)
	if err != nil || !exists {
		return err
	}
	_, err = p.run(ctx, repositoryPath, "branch", "-D", "--", branch)
	return err
}

// Prune drops the repository's records of worktree folders that no longer exist.
func (p *WorktreeProxy) Prune(ctx context.Context, repositoryPath string) error {
	_, err := p.run(ctx, repositoryPath, "worktree", "prune")
	return err
}
