package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
)

// DiffWorktreeInput is what the diff tool takes.
type DiffWorktreeInput struct {
	WorktreeID   string `json:"worktree_id" jsonschema:"worktree id of an agent below you, from cajex_list_agents"`
	Path         string `json:"path,omitempty" jsonschema:"read the changes of this file, a path as listed; omit to list the changed files"`
	IncludeLarge bool   `json:"include_large,omitempty" jsonschema:"with path: read the changes of a large file too"`
}

// ChangedFileEntry is one changed file in the diff tool's answer.
type ChangedFileEntry struct {
	Path          string `json:"path"`
	Kind          string `json:"kind" jsonschema:"added, modified, deleted or renamed"`
	AddedLines    int32  `json:"added_lines"`
	RemovedLines  int32  `json:"removed_lines"`
	Binary        bool   `json:"binary"`
	Large         bool   `json:"large" jsonschema:"its changes are read only with include_large"`
	Viewed        bool   `json:"viewed" jsonschema:"the Developer marked it viewed"`
	ViewedByAgent string `json:"viewed_by_agent" jsonschema:"name of the agent that marked it viewed; empty for none"`
}

// DiffWorktreeOutput is what the diff tool answers: the changed files, or the changes of the one named.
type DiffWorktreeOutput struct {
	Files    []ChangedFileEntry `json:"files,omitzero" jsonschema:"without path: the changed files"`
	Path     string             `json:"path,omitempty"`
	Large    bool               `json:"large"`
	Withheld bool               `json:"withheld" jsonschema:"true when the changes of a large file were left out"`
	Diff     string             `json:"diff" jsonschema:"with path: its changes as a unified diff"`
}

// MarkViewedInput is what the mark tool takes.
type MarkViewedInput struct {
	WorktreeID string `json:"worktree_id" jsonschema:"worktree id of an agent below you"`
	Path       string `json:"path" jsonschema:"the changed file, a path as listed by cajex_diff_worktree"`
	Viewed     *bool  `json:"viewed,omitempty" jsonschema:"false withdraws the mark; default true"`
}

// MarkViewedOutput is what the mark tool answers.
type MarkViewedOutput struct {
	Path   string `json:"path"`
	Viewed bool   `json:"viewed"`
}

// MergeWorktreeInput is what the merge tool takes.
type MergeWorktreeInput struct {
	WorktreeID string `json:"worktree_id" jsonschema:"worktree id of an agent below you"`
	Message    string `json:"message,omitempty" jsonschema:"commit message; omit for one naming the agent and its branch"`
	Remove     bool   `json:"remove,omitempty" jsonschema:"once merged, ask the Developer to remove the worktree and wait for the answer"`
}

// MergeWorktreeOutput is what the merge tool answers.
type MergeWorktreeOutput struct {
	Outcome          string   `json:"outcome" jsonschema:"merged, or conflict: nothing was merged"`
	BaseBranch       string   `json:"base_branch" jsonschema:"the branch it merges into"`
	MergedCommit     string   `json:"merged_commit"`
	ConflictingPaths []string `json:"conflicting_paths"`
	Removed          bool     `json:"removed"`
}

// RemoveWorktreeInput is what the remove tool takes.
type RemoveWorktreeInput struct {
	WorktreeID         string `json:"worktree_id" jsonschema:"id of a worktree of your Project, from cajex_list_agents"`
	DiscardUncommitted bool   `json:"discard_uncommitted,omitempty" jsonschema:"remove it even when that loses uncommitted changes"`
}

// RemoveWorktreeOutput is what the remove tool answers.
type RemoveWorktreeOutput struct {
	Removed bool `json:"removed"`
}

var unifiedLineMarkers = map[changev1.LineKind]string{
	changev1.LineKind_LINE_KIND_UNCHANGED: " ",
	changev1.LineKind_LINE_KIND_REMOVED:   "-",
	changev1.LineKind_LINE_KIND_ADDED:     "+",
}

// unifiedDiff is the change of one file as git would print it: empty when its lines were withheld.
func unifiedDiff(change *changev1.GetFileChangeResponse) string {
	if change.GetLinesWithheld() {
		return ""
	}
	file := change.GetFile()
	oldName, newName := "a/"+file.GetPath(), "b/"+file.GetPath()
	switch file.GetKind() {
	case changev1.ChangeKind_CHANGE_KIND_ADDED:
		oldName = "/dev/null"
	case changev1.ChangeKind_CHANGE_KIND_DELETED:
		newName = "/dev/null"
	case changev1.ChangeKind_CHANGE_KIND_RENAMED:
		oldName = "a/" + file.GetOldPath()
	}
	if file.GetBinary() {
		return fmt.Sprintf("Binary files %s and %s differ\n", oldName, newName)
	}
	diff := strings.Builder{}
	_, _ = fmt.Fprintf(&diff, "--- %s\n+++ %s\n", oldName, newName)
	for _, section := range change.GetSections() {
		_, _ = fmt.Fprintf(&diff, "@@ -%d,%d +%d,%d @@\n", section.GetOldStart(), section.GetOldCount(), section.GetNewStart(), section.GetNewCount())
		for _, line := range section.GetLines() {
			diff.WriteString(unifiedLineMarkers[line.GetKind()] + line.GetText() + "\n")
			if line.GetNoFinalNewline() {
				diff.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return diff.String()
}

// addWorktreeTools gives the agent the tools it reviews, merges and removes its team's worktrees with.
func addWorktreeTools(server *mcp.Server, services ToolServices, token string) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_diff_worktree",
		Description: "Review the worktree of an agent below you: without path, the files it changed against its base branch, uncommitted changes " +
			"included; with path, that file's changes as a unified diff.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input DiffWorktreeInput) (*mcp.CallToolResult, DiffWorktreeOutput, error) {
		if input.Path != "" {
			change, err := callDaemon(ctx, token, &changev1.GetFileChangeRequest{WorktreeId: input.WorktreeID, Path: input.Path, IncludeLarge: input.IncludeLarge}, services.Changes.GetFileChange)
			if err != nil {
				return nil, DiffWorktreeOutput{}, err
			}
			return nil, DiffWorktreeOutput{Path: change.GetFile().GetPath(), Large: change.GetFile().GetLarge(), Withheld: change.GetLinesWithheld(), Diff: unifiedDiff(change)}, nil
		}
		response, err := callDaemon(ctx, token, &changev1.ListChangesRequest{WorktreeId: input.WorktreeID}, services.Changes.ListChanges)
		if err != nil {
			return nil, DiffWorktreeOutput{}, err
		}
		output := DiffWorktreeOutput{Files: make([]ChangedFileEntry, 0, len(response.GetFiles()))}
		for _, file := range response.GetFiles() {
			output.Files = append(output.Files, ChangedFileEntry{
				Path: file.GetPath(), Kind: wireName(file.GetKind(), "CHANGE_KIND_"), AddedLines: file.GetAddedLines(), RemovedLines: file.GetRemovedLines(),
				Binary: file.GetBinary(), Large: file.GetLarge(), Viewed: file.GetViewed(), ViewedByAgent: file.GetViewedByAgent(),
			})
		}
		return nil, output, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_mark_viewed",
		Description: "Mark a changed file of a worktree below you as viewed by you, or withdraw your mark. The Developer sees who viewed it; their " +
			"own marks stay theirs. A mark is gone once the file changes again.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input MarkViewedInput) (*mcp.CallToolResult, MarkViewedOutput, error) {
		if input.Viewed != nil && !*input.Viewed {
			_, err := callDaemon(ctx, token, &changev1.UnmarkViewedRequest{WorktreeId: input.WorktreeID, Path: input.Path}, services.Changes.UnmarkViewed)
			return nil, MarkViewedOutput{Path: input.Path}, err
		}
		_, err := callDaemon(ctx, token, &changev1.MarkViewedRequest{WorktreeId: input.WorktreeID, Path: input.Path}, services.Changes.MarkViewed)
		return nil, MarkViewedOutput{Path: input.Path, Viewed: true}, err
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_merge_worktree",
		Description: "Merge the committed work in a worktree below you into its base branch. It is refused while the worktree has uncommitted " +
			"changes; on a conflict nothing is merged and the conflicting files are named.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input MergeWorktreeInput) (*mcp.CallToolResult, MergeWorktreeOutput, error) {
		merged, err := callDaemon(ctx, token, &worktreev1.MergeWorktreeRequest{WorktreeId: input.WorktreeID, Message: input.Message, Remove: input.Remove}, services.Worktrees.MergeWorktree)
		if err != nil {
			return nil, MergeWorktreeOutput{}, err
		}
		return nil, MergeWorktreeOutput{
			Outcome: wireName(merged.GetOutcome(), "MERGE_OUTCOME_"), BaseBranch: merged.GetBaseBranch(), MergedCommit: merged.GetMergedCommit(),
			ConflictingPaths: append([]string{}, merged.GetConflictingPaths()...), Removed: merged.GetRemoved(),
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name: "cajex_remove_worktree",
		Description: "Ask the Developer to remove a worktree of your Project that nobody works in any more, and wait (at most 5 minutes) for " +
			"the answer; the Developer answers in the Cajex window. It is refused without asking while an agent works there, and when it holds " +
			"uncommitted changes, naming the files, unless discard_uncommitted is true. When the Developer refuses, do not ask again and do " +
			"not remove it another way.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input RemoveWorktreeInput) (*mcp.CallToolResult, RemoveWorktreeOutput, error) {
		if _, err := callDaemon(ctx, token, &worktreev1.RemoveWorktreeRequest{WorktreeId: input.WorktreeID, Force: input.DiscardUncommitted}, services.Worktrees.RemoveWorktree); err != nil {
			return nil, RemoveWorktreeOutput{}, err
		}
		return nil, RemoveWorktreeOutput{Removed: true}, nil
	})
}
