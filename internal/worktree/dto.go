package worktree

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CodeMachine0121/cajex/internal/domainerror"
	"github.com/CodeMachine0121/cajex/internal/utilities/plural"
)

// CreateWorktreeDto is what a caller gives to create a worktree of a Project Repository. Branch may be empty: Cajex
// makes one up for the owner. BaseBranch may be empty: the branch the repository is on is used.
type CreateWorktreeDto struct {
	ProjectID       string
	ProjectName     string
	RepositoryPath  string
	RepositoryPlace string
	OwnerName       string
	Branch          string
	BaseBranch      string
}

// ChooseBranch is the branch named, else one made up for the owner. Only then must the owner's name make one.
func (d CreateWorktreeDto) ChooseBranch() (BranchChoiceVo, error) {
	if named := strings.TrimSpace(d.Branch); named != "" {
		return BranchChoiceVo{Branch: named}, nil
	}
	madeUp, err := NewOwnerNameDomain(d.OwnerName).MadeUpBranch()
	if err != nil {
		return BranchChoiceVo{}, err
	}
	return BranchChoiceVo{Branch: madeUp, IsMadeUp: true}, nil
}

// CreateAtPlaceDto is what the Developer gives to cut a worktree at a folder inside a Project. Branch and BaseBranch
// may be empty, as for CreateWorktreeDto.
type CreateAtPlaceDto struct {
	Folder     string
	OwnerName  string
	Branch     string
	BaseBranch string
}

// RemoveWorktreeDto is what a caller gives to remove a worktree. Force discards unsaved edits.
type RemoveWorktreeDto struct {
	WorktreeID string
	Force      bool
	// ApprovedLoss, when set, is the only loss the removal may cause: what the Developer saw when approving it. Nil for
	// the Developer's own removal.
	ApprovedLoss *RemovalLossVo
}

// AskRemovalDto is what an agent gives to have a worktree removed once the Developer approves.
type AskRemovalDto struct {
	WorktreeID string
	// Force accepts that uncommitted work is lost.
	Force   bool
	AgentID string
}

// AnswerRemovalDto is the Developer's answer to a removal request.
type AnswerRemovalDto struct {
	RequestID string
	Approved  bool
}

// RemovalRequestDto is a removal that waits for the Developer.
type RemovalRequestDto struct {
	RequestID   string
	Worktree    WorktreeDto
	AgentID     string
	AgentName   string
	Loss        RemovalLossVo
	RequestedAt time.Time
}

// WorktreeDto is a worktree as callers see it.
type WorktreeDto struct {
	WorktreeID      string
	ProjectID       string
	RepositoryPath  string
	RepositoryPlace string
	OwnerName       string
	Branch          string
	// BranchOrigin is "started" or "taken_over".
	BranchOrigin string
	BaseBranch   string
	CheckoutPath string
}

// AddWorktreeDto is what the proxy needs to cut a new worktree: start Branch from BaseBranch, check out the existing
// Branch, or make Branch follow RemoteRef, as Mode says.
type AddWorktreeDto struct {
	RepositoryPath string
	CheckoutPath   string
	Branch         string
	Mode           AddWorktreeMode
	BaseBranch     string
	RemoteRef      string
}

// GarbageCollectionDto reports one clean-up pass: how many worktrees were forgotten.
type GarbageCollectionDto struct {
	ForgottenCount int
}

// MergeWorktreeDto is what a caller gives to merge a worktree. Message may be empty.
type MergeWorktreeDto struct {
	WorktreeID string
	Message    string
	// ApprovedBaseBranch, when set, is the only base branch the merge may write into: the one the caller was allowed
	// to write into when it was checked. Empty for the Developer.
	ApprovedBaseBranch string
}

// MergeOutcome tells how a merge ended.
type MergeOutcome int

const (
	// MergeOutcomeMerged means the base branch received the merged change.
	MergeOutcomeMerged MergeOutcome = iota + 1
	// MergeOutcomeConflict means nothing changed because files conflict.
	MergeOutcomeConflict
)

// MergeResultDto is the answer of a merge.
type MergeResultDto struct {
	Outcome          MergeOutcome
	BaseBranch       string
	MergedCommitID   string
	ConflictingPaths []string
	Removed          bool
}

// NotRemoved is the refusal of a merge that landed while its worktree could not be removed: it names the merged change
// and, when the reason is a refusal of its own, that reason too.
func (d MergeResultDto) NotRemoved(reason error) error {
	detail := d.MergedCommitID[:min(len(d.MergedCommitID), mergedCommitDisplayLength)]
	var refusal *domainerror.Error
	if errors.As(reason, &refusal) {
		detail += "; " + refusal.Error()
	}
	return errors.Join(ErrMergedButNotRemoved.WithDetail(detail), reason)
}

// CommitTreeDto is what the proxy needs to make one change from a tree on top of a parent change.
type CommitTreeDto struct {
	RepositoryPath string
	TreeID         string
	ParentCommitID string
	Message        string
}

// FileChangeDto is one file of a diff summary. Binary files count as zero lines.
type FileChangeDto struct {
	Path         string
	AddedLines   int
	RemovedLines int
	Binary       bool
}

// DiffStatsDto counts what a worktree changed against the point where its branch left the base branch.
type DiffStatsDto struct {
	// BaseBranch is the branch the counts were taken against.
	BaseBranch   string
	FilesChanged int
	Insertions   int
	Deletions    int
}

// Summary is the counts in git's words: "1 file changed, 3 insertions(+), 0 deletions(-)".
func (s DiffStatsDto) Summary() string {
	return fmt.Sprintf("%s, %s, %s", plural.Count(s.FilesChanged, "file changed", "files changed"),
		plural.Count(s.Insertions, "insertion(+)", "insertions(+)"), plural.Count(s.Deletions, "deletion(-)", "deletions(-)"))
}
