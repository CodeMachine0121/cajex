package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	changev1 "github.com/CodeMachine0121/cajex/gen/cajex/change/v1"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

func TestNewToolServer_ProgramsAndAgents(t *testing.T) {
	opened := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	child := agent.AgentDto{ID: "c1", ProjectID: "p1", Name: "Coder", ParentAgentID: "h1", Status: agent.AgentStatusRunning, Task: "add login"}
	tests := []struct {
		name      string
		tool      string
		arguments map[string]any
		setup     func(f *deliveryFixture)
		expected  map[string]any
	}{
		{
			name: "programs show their models and allowance", tool: "cajex_list_programs", arguments: map[string]any{"fresh": true},
			setup: func(f *deliveryFixture) {
				f.reports.On("LookAfresh", mock.Anything).Return(agentprogram.ProgramReportsDto{HighestLevel: "auto", Programs: []agentprogram.ProgramReportDto{
					{
						AgentProgramDto: agentprogram.AgentProgramDto{ID: "antigravity", DisplayName: "Antigravity", Installed: true, IsDefault: true, OfferedLevels: []agentprogram.PermissionLevel{"auto"}, Wake: "woken", WasWakeTried: true},
						Models:          agentprogram.ModelsReportDto{State: "listed", Names: []string{"m-1"}},
						Allowance: agentprogram.AllowanceReportDto{State: "known", LearnedAgo: 40*time.Minute + 900*time.Millisecond, Limits: []agentprogram.AllowanceLimitVo{
							{Name: "Weekly limit", PercentLeft: 22, ResetsAt: opened}, {Name: "Other limit", PercentLeft: 100},
						}},
					},
					{
						AgentProgramDto: agentprogram.AgentProgramDto{ID: "junie", DisplayName: "Junie", Wake: "not_woken"},
						Models:          agentprogram.ModelsReportDto{State: "failed", Reason: "no answer"}, Allowance: agentprogram.AllowanceReportDto{State: "unknown"},
					},
				}}, nil)
			},
			expected: map[string]any{"highest_permission_level": "auto", "programs": []any{
				map[string]any{
					"id": "antigravity", "name": "Antigravity", "installed": true, "is_default": true, "default": true, "permission_levels": []any{"auto"}, "wake": "woken", "was_wake_tried": true, "wake_tried": true,
					"models": map[string]any{"state": "listed", "reason": "", "names": []any{"m-1"}},
					"allowance": map[string]any{"state": "known", "reason": "", "learned_seconds_ago": float64(2400), "limits": []any{
						map[string]any{"name": "Weekly limit", "percent_left": float64(22), "resets_at": "2026-12-01T09:30:00Z"},
						map[string]any{"name": "Other limit", "percent_left": float64(100), "resets_at": ""},
					}},
				},
				map[string]any{
					"id": "junie", "name": "Junie", "installed": false, "is_default": false, "default": false, "permission_levels": []any{}, "wake": "not_woken", "was_wake_tried": false, "wake_tried": false,
					"models":    map[string]any{"state": "failed", "reason": "no answer", "names": []any{}},
					"allowance": map[string]any{"state": "unknown", "reason": "", "limits": []any{}},
				},
			}},
		},
		{
			name: "a look shows the agent and its newest lines", tool: "cajex_get_agent", arguments: map[string]any{"agent_id": "c1", "lines": 2},
			setup: func(f *deliveryFixture) {
				f.callerHasBelow("c1")
				f.agents.On("Look", mock.Anything, "c1").Return(agent.AgentLookDto{Agent: child, QuietFor: new(61500 * time.Millisecond), Output: []string{"a", "b", "c"}, OutputKept: true}, nil)
				f.messages.On("FindLastBetween", mock.Anything, "p1", "c1", "h1", MessageKindResultReport).Return(&Message{Body: "half done", CreatedAt: opened}, nil)
			},
			expected: map[string]any{
				"agent_id": "c1", "name": "Coder", "status": "running", "exit_reason": "", "task": "add login", "last_report": "half done",
				"last_report_at": "2026-12-01T09:30:00Z", "quiet_seconds": float64(61), "wake": "not_woken", "output_state": "shown", "output": "b\nc",
			},
		},
		{
			name: "a look without lines shows all there is", tool: "cajex_get_agent", arguments: map[string]any{"agent_id": "c1"},
			setup: func(f *deliveryFixture) {
				f.callerHasBelow("c1")
				f.agents.On("Look", mock.Anything, "c1").Return(agent.AgentLookDto{Agent: child, Output: []string{"a", "b", "c"}, OutputKept: true}, nil)
				f.messages.On("FindLastBetween", mock.Anything, "p1", "c1", "h1", MessageKindResultReport).Return(nil, ErrMessageNotFound)
			},
			expected: map[string]any{
				"agent_id": "c1", "name": "Coder", "status": "running", "exit_reason": "", "task": "add login", "last_report": "",
				"last_report_at": "", "wake": "not_woken", "output_state": "shown", "output": "a\nb\nc",
			},
		},
		{
			name: "typing submits unless told otherwise", tool: "cajex_type_to_agent", arguments: map[string]any{"agent_id": "c1", "text": "continue"},
			setup: func(f *deliveryFixture) {
				f.callerHasBelow("c1")
				f.agents.On("Type", mock.Anything, agent.TypeDto{AgentID: "c1", Text: "continue", Submit: true, TypistID: "h1"}).Return(nil)
			},
			expected: map[string]any{"typed": true},
		},
		{
			name: "typing without submitting", tool: "cajex_type_to_agent", arguments: map[string]any{"agent_id": "c1", "text": "y", "submit": false},
			setup: func(f *deliveryFixture) {
				f.callerHasBelow("c1")
				f.agents.On("Type", mock.Anything, agent.TypeDto{AgentID: "c1", Text: "y", TypistID: "h1"}).Return(nil)
			},
			expected: map[string]any{"typed": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newDeliveryFixture(t)
			fixture.callerIsLive()
			tt.setup(fixture)
			session := connectBridge(t, fixture, fixture.client, fixture.token)

			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.arguments})

			require.NoError(t, err)
			require.False(t, result.IsError, "%v", result.Content)
			assert.Equal(t, tt.expected, result.StructuredContent)
		})
	}
}

// calledWith matches a request of a mocked service by its text form, as messages hold hidden state.
func calledWith[Message interface{ String() string }](expected Message) any {
	return mock.MatchedBy(func(actual Message) bool { return actual.String() == expected.String() })
}

func TestNewToolServer_TeamActions(t *testing.T) {
	opened := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	section := &changev1.ChangedSection{OldStart: 1, OldCount: 2, NewStart: 1, NewCount: 2, Lines: []*changev1.DiffLine{
		{Kind: changev1.LineKind_LINE_KIND_UNCHANGED, Text: "same"},
		{Kind: changev1.LineKind_LINE_KIND_REMOVED, Text: "old"},
		{Kind: changev1.LineKind_LINE_KIND_ADDED, Text: "new", NoFinalNewline: true},
	}}
	const hunk = "@@ -1,2 +1,2 @@\n same\n-old\n+new\n\\ No newline at end of file\n"
	diffOf := func(file *changev1.ChangedFile, sections ...*changev1.ChangedSection) func(f *deliveryFixture, bearer string) {
		return func(f *deliveryFixture, bearer string) {
			f.changeCalls.On("GetFileChange", bearer, calledWith(&changev1.GetFileChangeRequest{WorktreeId: "wt-1", Path: "a.go"})).Return(&changev1.GetFileChangeResponse{File: file, Sections: sections}, nil)
		}
	}
	readA := map[string]any{"worktree_id": "wt-1", "path": "a.go"}
	diffAnswer := func(diff string) map[string]any {
		return map[string]any{"path": "a.go", "large": false, "withheld": false, "diff": diff}
	}
	tests := []struct {
		name      string
		tool      string
		arguments map[string]any
		setup     func(f *deliveryFixture, bearer string)
		expected  map[string]any
	}{
		{
			name: "stop an agent and everyone below it", tool: "cajex_stop_agent", arguments: map[string]any{"agent_id": "c1", "with_team": true},
			setup: func(f *deliveryFixture, bearer string) {
				coder, tester := &agentv1.Agent{AgentId: "c1", Name: "coder", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED}, &agentv1.Agent{AgentId: "t1", Name: "tester"}
				f.agentCalls.On("StopAgent", bearer, calledWith(&agentv1.StopAgentRequest{AgentId: "c1", WithTeam: true})).Return(&agentv1.StopAgentResponse{Agent: coder, Stopped: []*agentv1.Agent{tester, coder}}, nil)
			},
			expected: map[string]any{"agent_id": "c1", "status": "exited", "still_running": []any{}, "stopped": []any{
				map[string]any{"agent_id": "t1", "name": "tester"}, map[string]any{"agent_id": "c1", "name": "coder"},
			}},
		},
		{
			name: "stop names the agents still running", tool: "cajex_stop_agent", arguments: map[string]any{"agent_id": "c1"},
			setup: func(f *deliveryFixture, bearer string) {
				f.agentCalls.On("StopAgent", bearer, calledWith(&agentv1.StopAgentRequest{AgentId: "c1"})).Return(&agentv1.StopAgentResponse{
					Agent: &agentv1.Agent{AgentId: "c1", Status: agentv1.AgentStatus_AGENT_STATUS_EXITED}, StillRunning: []*agentv1.Agent{{AgentId: "t1", Name: "tester"}},
				}, nil)
			},
			expected: map[string]any{"agent_id": "c1", "status": "exited", "stopped": []any{}, "still_running": []any{map[string]any{"agent_id": "t1", "name": "tester"}}},
		},
		{
			name: "the changed files", tool: "cajex_diff_worktree", arguments: map[string]any{"worktree_id": "wt-1"},
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("ListChanges", bearer, calledWith(&changev1.ListChangesRequest{WorktreeId: "wt-1"})).Return(&changev1.ListChangesResponse{Files: []*changev1.ChangedFile{
					{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, AddedLines: 3, RemovedLines: 1, ViewedByAgent: "lead"},
					{Path: "b.png", Kind: changev1.ChangeKind_CHANGE_KIND_ADDED, Binary: true, Large: true, Viewed: true},
				}}, nil)
			},
			expected: map[string]any{"large": false, "withheld": false, "diff": "", "files": []any{
				map[string]any{"path": "a.go", "kind": "modified", "added_lines": float64(3), "removed_lines": float64(1), "binary": false, "large": false, "viewed": false, "viewed_by_agent": "lead"},
				map[string]any{"path": "b.png", "kind": "added", "added_lines": float64(0), "removed_lines": float64(0), "binary": true, "large": true, "viewed": true, "viewed_by_agent": ""},
			}},
		},
		{
			name: "a worktree without changes", tool: "cajex_diff_worktree", arguments: map[string]any{"worktree_id": "wt-1"},
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("ListChanges", bearer, mock.Anything).Return(&changev1.ListChangesResponse{}, nil)
			},
			expected: map[string]any{"large": false, "withheld": false, "diff": "", "files": []any{}},
		},
		{
			name: "a modified file as a unified diff", tool: "cajex_diff_worktree", arguments: readA,
			setup:    diffOf(&changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED}, section),
			expected: diffAnswer("--- a/a.go\n+++ b/a.go\n" + hunk),
		},
		{
			name: "an added file", tool: "cajex_diff_worktree", arguments: readA,
			setup:    diffOf(&changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_ADDED}),
			expected: diffAnswer("--- /dev/null\n+++ b/a.go\n"),
		},
		{
			name: "a deleted file", tool: "cajex_diff_worktree", arguments: readA,
			setup:    diffOf(&changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_DELETED}),
			expected: diffAnswer("--- a/a.go\n+++ /dev/null\n"),
		},
		{
			name: "a renamed file", tool: "cajex_diff_worktree", arguments: readA,
			setup:    diffOf(&changev1.ChangedFile{Path: "a.go", OldPath: "old.go", Kind: changev1.ChangeKind_CHANGE_KIND_RENAMED}),
			expected: diffAnswer("--- a/old.go\n+++ b/a.go\n"),
		},
		{
			name: "a binary file", tool: "cajex_diff_worktree", arguments: readA,
			setup:    diffOf(&changev1.ChangedFile{Path: "a.go", Kind: changev1.ChangeKind_CHANGE_KIND_MODIFIED, Binary: true}),
			expected: diffAnswer("Binary files a/a.go and b/a.go differ\n"),
		},
		{
			name: "a large file is withheld", tool: "cajex_diff_worktree", arguments: readA,
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("GetFileChange", bearer, mock.Anything).Return(&changev1.GetFileChangeResponse{File: &changev1.ChangedFile{Path: "a.go", Large: true}, LinesWithheld: true}, nil)
			},
			expected: map[string]any{"path": "a.go", "large": true, "withheld": true, "diff": ""},
		},
		{
			name: "a large file asked for", tool: "cajex_diff_worktree", arguments: map[string]any{"worktree_id": "wt-1", "path": "a.go", "include_large": true},
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("GetFileChange", bearer, calledWith(&changev1.GetFileChangeRequest{WorktreeId: "wt-1", Path: "a.go", IncludeLarge: true})).
					Return(&changev1.GetFileChangeResponse{File: &changev1.ChangedFile{Path: "a.go", Large: true}, Sections: []*changev1.ChangedSection{section}}, nil)
			},
			expected: map[string]any{"path": "a.go", "large": true, "withheld": false, "diff": "--- a/a.go\n+++ b/a.go\n" + hunk},
		},
		{
			name: "mark a file saying so", tool: "cajex_mark_viewed", arguments: map[string]any{"worktree_id": "wt-1", "path": "a.go", "viewed": true},
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("MarkViewed", bearer, mock.Anything).Return(&changev1.MarkViewedResponse{}, nil)
			},
			expected: map[string]any{"path": "a.go", "viewed": true},
		},
		{
			name: "mark a file", tool: "cajex_mark_viewed", arguments: readA,
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("MarkViewed", bearer, calledWith(&changev1.MarkViewedRequest{WorktreeId: "wt-1", Path: "a.go"})).Return(&changev1.MarkViewedResponse{}, nil)
			},
			expected: map[string]any{"path": "a.go", "viewed": true},
		},
		{
			name: "withdraw a mark", tool: "cajex_mark_viewed", arguments: map[string]any{"worktree_id": "wt-1", "path": "a.go", "viewed": false},
			setup: func(f *deliveryFixture, bearer string) {
				f.changeCalls.On("UnmarkViewed", bearer, calledWith(&changev1.UnmarkViewedRequest{WorktreeId: "wt-1", Path: "a.go"})).Return(&changev1.UnmarkViewedResponse{}, nil)
			},
			expected: map[string]any{"path": "a.go", "viewed": false},
		},
		{
			name: "merge and remove", tool: "cajex_merge_worktree", arguments: map[string]any{"worktree_id": "wt-1", "message": "add login", "remove": true},
			setup: func(f *deliveryFixture, bearer string) {
				f.worktreeCalls.On("MergeWorktree", bearer, calledWith(&worktreev1.MergeWorktreeRequest{WorktreeId: "wt-1", Message: "add login", Remove: true})).
					Return(&worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_MERGED, BaseBranch: "main", MergedCommit: "abc", Removed: true}, nil)
			},
			expected: map[string]any{"outcome": "merged", "base_branch": "main", "merged_commit": "abc", "conflicting_paths": []any{}, "removed": true},
		},
		{
			name: "a merge that conflicts", tool: "cajex_merge_worktree", arguments: map[string]any{"worktree_id": "wt-1"},
			setup: func(f *deliveryFixture, bearer string) {
				f.worktreeCalls.On("MergeWorktree", bearer, mock.Anything).
					Return(&worktreev1.MergeWorktreeResponse{Outcome: worktreev1.MergeOutcome_MERGE_OUTCOME_CONFLICT, BaseBranch: "main", ConflictingPaths: []string{"a.go"}}, nil)
			},
			expected: map[string]any{"outcome": "conflict", "base_branch": "main", "merged_commit": "", "conflicting_paths": []any{"a.go"}, "removed": false},
		},
		{
			name: "remove a worktree accepting the loss", tool: "cajex_remove_worktree", arguments: map[string]any{"worktree_id": "wt-1", "discard_uncommitted": true},
			setup: func(f *deliveryFixture, bearer string) {
				f.worktreeCalls.On("RemoveWorktree", bearer, calledWith(&worktreev1.RemoveWorktreeRequest{WorktreeId: "wt-1", Force: true})).Return(&worktreev1.RemoveWorktreeResponse{}, nil)
			},
			expected: map[string]any{"removed": true},
		},
		{
			name: "the boards", tool: "cajex_list_boards",
			setup: func(f *deliveryFixture, bearer string) {
				f.agentCalls.On("ListBoards", bearer, calledWith(&agentv1.ListBoardsRequest{})).Return(&agentv1.ListBoardsResponse{Boards: []*agentv1.Board{{Name: "search", CreatedAtUnixMilli: opened.UnixMilli()}}}, nil)
			},
			expected: map[string]any{"boards": []any{map[string]any{"name": "search", "opened_at": "2026-12-01T09:30:00Z"}}},
		},
		{
			name: "close a board", tool: "cajex_close_board", arguments: map[string]any{"name": "search"},
			setup: func(f *deliveryFixture, bearer string) {
				f.agentCalls.On("CloseBoard", bearer, calledWith(&agentv1.CloseBoardRequest{Name: "search"})).Return(&agentv1.CloseBoardResponse{StoppedAgentIds: []string{"c1"}}, nil)
			},
			expected: map[string]any{"name": "search", "stopped_agent_ids": []any{"c1"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newDeliveryFixture(t)
			tt.setup(fixture, "Bearer "+fixture.token)
			session := connectBridge(t, fixture, fixture.client, fixture.token)

			result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tt.tool, Arguments: tt.arguments})

			require.NoError(t, err)
			require.False(t, result.IsError, "%v", result.Content)
			assert.Equal(t, tt.expected, result.StructuredContent)
		})
	}

	t.Run("a refusal of every tool is told in the daemon's words", func(t *testing.T) {
		fixture := newDeliveryFixture(t)
		refusal := connect.NewError(connect.CodePermissionDenied, errors.New("outside your team"))
		for client, methods := range map[*mock.Mock][]string{
			&fixture.agentCalls.Mock: {"StopAgent", "ListBoards", "CloseBoard"}, &fixture.worktreeCalls.Mock: {"MergeWorktree", "RemoveWorktree"},
			&fixture.changeCalls.Mock: {"ListChanges", "GetFileChange", "MarkViewed", "UnmarkViewed"},
		} {
			for _, method := range methods {
				client.On(method, mock.Anything, mock.Anything).Return(nil, refusal)
			}
		}
		session := connectBridge(t, fixture, fixture.client, fixture.token)
		for _, call := range []mcp.CallToolParams{
			{Name: "cajex_stop_agent", Arguments: map[string]any{"agent_id": "x"}},
			{Name: "cajex_list_boards"},
			{Name: "cajex_close_board", Arguments: map[string]any{"name": "x"}},
			{Name: "cajex_merge_worktree", Arguments: map[string]any{"worktree_id": "x"}},
			{Name: "cajex_remove_worktree", Arguments: map[string]any{"worktree_id": "x"}},
			{Name: "cajex_diff_worktree", Arguments: map[string]any{"worktree_id": "x"}},
			{Name: "cajex_diff_worktree", Arguments: readA},
			{Name: "cajex_mark_viewed", Arguments: readA},
			{Name: "cajex_mark_viewed", Arguments: map[string]any{"worktree_id": "x", "path": "a.go", "viewed": false}},
		} {
			result, err := session.CallTool(context.Background(), &call)

			require.NoError(t, err, call.Name)
			require.True(t, result.IsError, call.Name)
			assert.Equal(t, "outside your team", result.Content[0].(*mcp.TextContent).Text, call.Name)
		}
	})
}
