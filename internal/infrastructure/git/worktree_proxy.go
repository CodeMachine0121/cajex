// Package git runs the git command line for the features that need a repository.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/worktree"
)

// WorktreeProxy implements worktree.IWorktreeProxy and change.IWorktreeProxy with the git command line and the
// repository's exclude file. It is safe for concurrent use.
type WorktreeProxy struct {
	snapshots    *ChangeSnapshotStore
	fingerprints *fingerprintMemoStore
}

// NewWorktreeProxy creates the proxy with empty memos; the change snapshots live under snapshotsDirectory, which the
// proxy owns and removes on Close.
func NewWorktreeProxy(snapshotsDirectory string) *WorktreeProxy {
	proxy := &WorktreeProxy{fingerprints: newFingerprintMemoStore()}
	proxy.snapshots = NewChangeSnapshotStore(snapshotsDirectory, func(ctx context.Context, dir string, environment []string, arguments ...string) (string, error) {
		return proxy.readOnlyGit(ctx, dir, environment, "", arguments...)
	})
	return proxy
}

// Close removes the snapshots of every checkout the proxy has looked at.
func (p *WorktreeProxy) Close() error {
	return p.snapshots.Close()
}

// capture executes git inside dir (never through a shell, message on stdin when given) and returns its raw output;
// an exit failure still returns what git printed so callers can read a meaningful non-zero status.
func (p *WorktreeProxy) capture(ctx context.Context, dir, stdin string, arguments ...string) (string, string, error) {
	return p.captureWithEnvironment(ctx, dir, stdin, nil, arguments...)
}

// captureWithEnvironment is capture with extra environment settings added to the daemon's own.
func (p *WorktreeProxy) captureWithEnvironment(ctx context.Context, dir, stdin string, environment []string, arguments ...string) (string, string, error) {
	command := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, arguments...)...) // #nosec G204 -- fixed git binary, arguments passed without a shell
	// Failures are told apart by git's English messages, so never let a translation change them.
	command.Env = append(append(os.Environ(), "LC_ALL=C"), environment...)
	var output, failure bytes.Buffer
	command.Stdout = &output
	command.Stderr = &failure
	if stdin != "" {
		command.Stdin = strings.NewReader(stdin)
	}
	if err := command.Run(); err != nil {
		return output.String(), failure.String(), fmt.Errorf("git %s: %w: %s", arguments[0], err, strings.TrimSpace(failure.String()))
	}
	return output.String(), failure.String(), nil
}

// run executes git inside dir and returns its trimmed output; stderr goes into the error.
func (p *WorktreeProxy) run(ctx context.Context, dir string, arguments ...string) (string, error) {
	return p.runWithEnvironment(ctx, dir, nil, arguments...)
}

// runWithEnvironment is run with extra environment settings added to the daemon's own.
func (p *WorktreeProxy) runWithEnvironment(ctx context.Context, dir string, environment []string, arguments ...string) (string, error) {
	output, _, err := p.captureWithEnvironment(ctx, dir, "", environment, arguments...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(output), nil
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

// BranchExists reports whether a local branch of exactly that name exists. The names are compared as git stores them,
// so on a file system that ignores letter case "CAJEX/H2" is not taken for the branch "cajex/h2" (git would otherwise
// resolve one through the other, and anything checked against the stored name would be bypassed).
func (p *WorktreeProxy) BranchExists(ctx context.Context, repositoryPath, branch string) (bool, error) {
	output, err := p.run(ctx, repositoryPath, "for-each-ref", "--format=%(refname)", "refs/heads/")
	if err != nil {
		return false, err
	}
	return slices.Contains(strings.Split(output, "\n"), "refs/heads/"+branch), nil
}

// DefaultBranch returns the local branch origin/HEAD names, else main or master, else the branch checked out in the
// repository folder; ErrBaseBranchNotFound when there is none.
func (p *WorktreeProxy) DefaultBranch(ctx context.Context, repositoryPath string) (string, error) {
	candidates := []string{}
	if remoteHead, err := p.run(ctx, repositoryPath, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		candidates = append(candidates, strings.TrimPrefix(remoteHead, "origin/"))
	} else if ctx.Err() != nil {
		return "", ctx.Err()
	}
	candidates = append(candidates, "main", "master")
	for _, candidate := range candidates {
		exists, err := p.BranchExists(ctx, repositoryPath, candidate)
		if err != nil {
			return "", err
		}
		if exists {
			return candidate, nil
		}
	}
	current, err := p.CurrentBranch(ctx, repositoryPath)
	if errors.Is(err, worktree.ErrNoCurrentBranch) {
		return "", worktree.ErrBaseBranchNotFound
	}
	return current, err
}

// IsValidBranchName asks git whether the name is a valid branch name; a name starting with "-" never is.
func (p *WorktreeProxy) IsValidBranchName(ctx context.Context, branch string) (bool, error) {
	if branch == "" || strings.HasPrefix(branch, "-") {
		return false, nil
	}
	command := exec.CommandContext(ctx, "git", "check-ref-format", "refs/heads/"+branch) // #nosec G204 -- fixed git binary, arguments passed without a shell
	err := command.Run()
	if exitedWith(err, 1) {
		return false, nil
	}
	return err == nil, err
}

// RemoteBranch finds refs/remotes/<remote>/<branch> for each remote; origin wins when several have it.
func (p *WorktreeProxy) RemoteBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error) {
	remotes, err := p.run(ctx, repositoryPath, "remote")
	if err != nil {
		return "", false, err
	}
	references, err := p.run(ctx, repositoryPath, "for-each-ref", "--format=%(refname)", "refs/remotes/")
	if err != nil {
		return "", false, err
	}
	known := strings.Split(references, "\n")
	found := []string{}
	for _, remote := range strings.Fields(remotes) {
		if reference := "refs/remotes/" + remote + "/" + branch; slices.Contains(known, reference) {
			if remote == "origin" {
				return remote + "/" + branch, true, nil
			}
			found = append(found, remote+"/"+branch)
		}
	}
	if len(found) == 0 {
		return "", false, nil
	}
	return found[0], true, nil
}

// AddWorktree checks the branch out in the new folder (git makes the folder and its parents): started from the base
// branch, the existing branch as it is, or a new local branch following the remote one.
func (p *WorktreeProxy) AddWorktree(ctx context.Context, dto worktree.AddWorktreeDto) error {
	arguments := []string{"worktree", "add", "-b", dto.Branch, "--", dto.CheckoutPath, dto.BaseBranch}
	switch dto.Mode {
	case worktree.AddWorktreeModeCheckout:
		arguments = []string{"worktree", "add", "--", dto.CheckoutPath, dto.Branch}
	case worktree.AddWorktreeModeTrack:
		arguments = []string{"worktree", "add", "--track", "-b", dto.Branch, "--", dto.CheckoutPath, dto.RemoteRef}
	}
	_, failure, err := p.capture(ctx, dto.RepositoryPath, "", arguments...)
	// A branch whose name differs only in letter case is the same file on a disk that ignores case: git refuses it.
	if err != nil && strings.Contains(failure, "already exists") {
		return worktree.ErrWorktreeBranchExists
	}
	return err
}

// PathExists reports whether something exists at the path.
func (p *WorktreeProxy) PathExists(_ context.Context, path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// FolderIsTaken reports whether a file, a link, or a folder with anything in it is at the path.
func (p *WorktreeProxy) FolderIsTaken(_ context.Context, path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if !info.IsDir() {
		return true
	}
	entries, err := os.ReadDir(path)
	return err != nil || len(entries) > 0
}

// RemoveEmptyFolders removes each folder in order while it is empty; os.Remove refuses a folder with anything in it.
func (p *WorktreeProxy) RemoveEmptyFolders(_ context.Context, folders []string) {
	for _, folder := range folders {
		if os.Remove(folder) != nil {
			return
		}
	}
}

// HasUncommittedChanges reports changed tracked files and untracked files alike.
func (p *WorktreeProxy) HasUncommittedChanges(ctx context.Context, checkoutPath string) (bool, error) {
	status, err := p.run(ctx, checkoutPath, "status", "--porcelain")
	return status != "", err
}

// UncommittedFiles lists changed tracked files and untracked files alike; a renamed file is listed under both names.
func (p *WorktreeProxy) UncommittedFiles(ctx context.Context, checkoutPath string) ([]string, error) {
	output, _, err := p.capture(ctx, checkoutPath, "", "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for entry := range strings.SplitSeq(output, "\x00") {
		// Two letters of state, a blank, then the path as it is.
		if len(entry) > 3 {
			paths = append(paths, entry[3:])
		}
	}
	return paths, nil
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

// BranchTip returns the latest change of the branch and its tree.
func (p *WorktreeProxy) BranchTip(ctx context.Context, repositoryPath, branch string) (worktree.BranchTipVo, error) {
	commitID, err := p.run(ctx, repositoryPath, "rev-parse", "--verify", "--end-of-options", branch+"^{commit}")
	if err != nil {
		return worktree.BranchTipVo{}, err
	}
	treeID, err := p.run(ctx, repositoryPath, "rev-parse", "--verify", "--end-of-options", branch+"^{tree}")
	if err != nil {
		return worktree.BranchTipVo{}, err
	}
	return worktree.NewBranchTipVo(commitID, treeID), nil
}

// MergeTree merges the branch into the base revision (a branch name or a change id) in memory: git writes objects only and exits 1 on conflict, with the
// tree id and then every conflicting file name as NUL-terminated fields.
func (p *WorktreeProxy) MergeTree(ctx context.Context, repositoryPath, baseRevision, branch string) (worktree.MergeTreeVo, error) {
	output, _, err := p.capture(ctx, repositoryPath, "", "merge-tree", "--write-tree", "--name-only", "--no-messages", "-z", "--end-of-options", baseRevision, branch)
	// Exit 1 also reports an unusable branch, but then git prints no tree id.
	if err != nil && (!exitedWith(err, 1) || output == "") {
		return worktree.MergeTreeVo{}, err
	}
	fields := strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
	return worktree.NewMergeTreeVo(fields[0], slices.DeleteFunc(fields[1:], func(field string) bool { return field == "" })), nil
}

// CommitTree writes one change holding the tree on top of the parent, with the message read from stdin.
func (p *WorktreeProxy) CommitTree(ctx context.Context, dto worktree.CommitTreeDto) (string, error) {
	output, _, err := p.capture(ctx, dto.RepositoryPath, dto.Message, "commit-tree", "-p", dto.ParentCommitID, "-F", "-", "--end-of-options", dto.TreeID)
	return strings.TrimSpace(output), err
}

// CheckoutOfBranch finds the folder (the repository folder or any worktree) whose current branch is the branch.
func (p *WorktreeProxy) CheckoutOfBranch(ctx context.Context, repositoryPath, branch string) (string, bool, error) {
	output, _, err := p.capture(ctx, repositoryPath, "", "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", false, err
	}
	folder, matches, prunable := "", false, false
	// A block ends with an empty field; a trailing sentinel flushes the last block.
	for _, field := range append(strings.Split(output, "\x00"), "") {
		switch {
		case strings.HasPrefix(field, "worktree "):
			folder, matches, prunable = strings.TrimPrefix(field, "worktree "), false, false
		case field == "branch refs/heads/"+branch:
			matches = true
		case strings.HasPrefix(field, "prunable"):
			prunable = true
		case field == "" && matches && !prunable && p.PathExists(ctx, folder):
			return folder, true, nil
		}
	}
	return "", false, nil
}

// HasUncommittedTrackedChanges reports changed or staged tracked files, ignoring untracked ones.
func (p *WorktreeProxy) HasUncommittedTrackedChanges(ctx context.Context, checkoutPath string) (bool, error) {
	status, err := p.run(ctx, checkoutPath, "status", "--porcelain", "--untracked-files=no")
	return status != "", err
}

// FastForwardCheckout moves the folder forward to the change; git refuses atomically when it would lose files.
func (p *WorktreeProxy) FastForwardCheckout(ctx context.Context, checkoutPath, commitID string) error {
	_, failure, err := p.capture(ctx, checkoutPath, "", "merge", "--ff-only", "--no-edit", "--end-of-options", commitID)
	switch {
	case err == nil:
		return nil
	case strings.Contains(failure, "would be overwritten"):
		return worktree.ErrUntrackedFileWouldBeOverwritten
	case strings.Contains(failure, "Not possible to fast-forward"):
		return worktree.ErrBaseBranchMoved
	}
	return err
}

// UpdateBranch moves the branch only while it still points at oldCommitID.
func (p *WorktreeProxy) UpdateBranch(ctx context.Context, repositoryPath, branch, newCommitID, oldCommitID string) error {
	_, failure, err := p.capture(ctx, repositoryPath, "", "update-ref", "--end-of-options", "refs/heads/"+branch, newCommitID, oldCommitID)
	if err != nil && strings.Contains(failure, "cannot lock ref") {
		return worktree.ErrBaseBranchMoved
	}
	return err
}

// DiffStat lists, per file in path order, the lines the branch added and removed since it left the base branch.
func (p *WorktreeProxy) DiffStat(ctx context.Context, repositoryPath, baseBranch, branch string) ([]worktree.FileChangeDto, error) {
	output, _, err := p.capture(ctx, repositoryPath, "", "diff", "--numstat", "-z", "--no-renames", "--end-of-options", baseBranch+"..."+branch)
	if err != nil {
		return nil, err
	}
	changes := []worktree.FileChangeDto{}
	for _, record := range strings.Split(output, "\x00") {
		if record == "" {
			continue
		}
		columns := strings.SplitN(record, "\t", 3)
		if len(columns) != 3 {
			return nil, fmt.Errorf("git diff: unexpected numstat record %q", record)
		}
		change := worktree.FileChangeDto{Path: columns[2], Binary: columns[0] == "-"}
		if !change.Binary {
			if change.AddedLines, err = strconv.Atoi(columns[0]); err != nil {
				return nil, fmt.Errorf("git diff: %w", err)
			}
			if change.RemovedLines, err = strconv.Atoi(columns[1]); err != nil {
				return nil, fmt.Errorf("git diff: %w", err)
			}
		}
		changes = append(changes, change)
	}
	return changes, nil
}

var shortStatCount = regexp.MustCompile(`(\d+) (file|insertion|deletion)`)

// DiffStats counts everything the checkout changed since its branch left baseBranch. Uncommitted and new files are
// counted through the checkout's snapshot, so neither its own staging area nor the repository is ever written.
func (p *WorktreeProxy) DiffStats(ctx context.Context, checkoutPath, baseBranch string) (worktree.DiffStatsDto, error) {
	mergeBase, err := p.run(ctx, checkoutPath, "merge-base", "--end-of-options", "HEAD", baseBranch)
	if err != nil {
		if ctx.Err() != nil {
			return worktree.DiffStatsDto{}, ctx.Err()
		}
		return worktree.DiffStatsDto{}, worktree.ErrBaseBranchNotFound
	}
	stats := worktree.DiffStatsDto{}
	err = p.snapshots.With(ctx, checkoutPath, func(state snapshotState) error {
		summary, err := p.runWithEnvironment(ctx, checkoutPath, state.environment, "diff", "--cached", "--shortstat", "--end-of-options", mergeBase)
		if err != nil {
			return err
		}
		for _, match := range shortStatCount.FindAllStringSubmatch(summary, -1) {
			count, err := strconv.Atoi(match[1])
			if err != nil {
				return fmt.Errorf("git diff: %w", err)
			}
			switch match[2] {
			case "file":
				stats.FilesChanged = count
			case "insertion":
				stats.Insertions = count
			case "deletion":
				stats.Deletions = count
			}
		}
		return nil
	})
	return stats, err
}
