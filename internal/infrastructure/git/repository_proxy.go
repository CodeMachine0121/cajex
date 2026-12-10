// Package git runs the developer's git program for features that need repository facts.
package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/project"
)

// RepositoryProxy finds folders, and repositories with the git program and by looking for their ".git" entry.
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

// ResolveFolder returns the absolute path's folder with links resolved; nothing there, or something that is not a
// folder, is project.ErrFolderMissing.
func (p *RepositoryProxy) ResolveFolder(_ context.Context, path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", project.ErrFolderMissing
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", project.ErrFolderMissing
	}
	return filepath.Clean(resolved), nil
}

// FindRepositories walks down from the start folder without following links and returns, sorted, every folder that is
// a repository of its own (a ".git" folder, or a ".git" file that does not belong to a linked worktree). It never goes
// into a hidden or skipped folder, the excluded folder, or a repository already found. A folder it cannot read is
// passed over.
func (p *RepositoryProxy) FindRepositories(ctx context.Context, search project.RepositorySearchVo) ([]string, error) {
	start, err := filepath.EvalSymlinks(search.StartFolder)
	if err != nil {
		return nil, project.ErrFolderMissing
	}
	excluded := ""
	if search.ExcludedFolder != "" {
		excluded = filepath.Clean(search.ExcludedFolder)
		if resolved, err := filepath.EvalSymlinks(excluded); err == nil {
			excluded = resolved
		}
	}
	found := []string{}
	walkErr := filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			// Only a folder fails to be read here: it is passed over.
			return fs.SkipDir
		}
		if !entry.IsDir() || path == start {
			return nil
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || slices.Contains(search.SkippedNames, name) || path == excluded {
			return fs.SkipDir
		}
		if isOwnRepository(path) {
			found = append(found, path)
			return fs.SkipDir
		}
		return nil
	})
	if walkErr != nil {
		return nil, walkErr
	}
	slices.Sort(found)
	return found, nil
}

// isOwnRepository reports whether the folder holds a repository of its own: a ".git" folder, or a ".git" file pointing
// anywhere but into another repository's linked worktrees.
func isOwnRepository(folder string) bool {
	marker := filepath.Join(folder, ".git")
	info, err := os.Lstat(marker)
	if err != nil {
		return false
	}
	if info.IsDir() {
		return true
	}
	content, err := os.ReadFile(marker) // #nosec G304 -- a .git file inside a folder of a registered Project
	if err != nil {
		return false
	}
	gitDirectory, isLink := strings.CutPrefix(strings.TrimSpace(string(content)), "gitdir:")
	return isLink && filepath.Base(filepath.Dir(strings.TrimSpace(gitDirectory))) != "worktrees"
}
