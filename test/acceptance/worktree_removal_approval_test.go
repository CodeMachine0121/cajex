//go:build acceptance

package acceptance

// Acceptance tests of Worktree Removal Approval (.sdd/2026-12-23-worktree-removal-approval/PRD.md, US-01 .. US-05), one
// subtest per scenario. The agents, their tools and the Daemon are those of agent_team_harness_test.go; the Developer
// is the test process itself, over Connect-RPC, the command line or the window.
//
// An agent's removal does not return until the Developer answers, so it is asked for in a goroutine that only reports
// how it ended; the test waits until the request shows, answers it, and then looks at that report.
//
// Left out: US-04 "Nobody answers". It takes five minutes and nothing outside the Daemon can move its clock, so a unit
// test with a fake clock covers it.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
)

const (
	removalRefused      = "the Developer refused to remove the worktree"
	removalStale        = "the worktree changed since the Developer was asked; ask again"
	removalAlreadyAsked = "the Developer is already asked about this worktree"
	removalOver         = "removal request no longer waits"

	removalPrompt = "Remove worktree?"
	removalWaits  = "! 1 worktree removal waits"

	// removalLooks is long enough for the window to refresh, and so to act on a key it should ignore.
	removalLooks = 600 * time.Millisecond
	// removalTypingPause is longer than the second without a key after which a question that interrupted typing takes an
	// answer.
	removalTypingPause = 1500 * time.Millisecond
)

// ---- the Developer's side ----------------------------------------------------------------------------

// removalRequests are the requests waiting for the Developer.
func removalRequests(t *testing.T, d *Daemon) []*worktreev1.RemovalRequest {
	t.Helper()
	res, err := wtClient(d).ListRemovalRequests(agentCtx(), connect.NewRequest(&worktreev1.ListRemovalRequestsRequest{}))
	require.NoError(t, err)
	return res.Msg.GetRequests()
}

// waitRemovalRequest waits until exactly one request waits for the Developer and returns it.
func waitRemovalRequest(t *testing.T, d *Daemon) *worktreev1.RemovalRequest {
	t.Helper()
	var waiting []*worktreev1.RemovalRequest
	pollUntil(t, agentWait, "a removal request to wait for the Developer", func() bool {
		waiting = removalRequests(t, d)
		return len(waiting) > 0
	})
	require.Len(t, waiting, 1)
	return waiting[0]
}

func waitNoRemovalRequest(t *testing.T, d *Daemon) {
	t.Helper()
	pollUntil(t, agentWait, "no removal request to wait", func() bool { return len(removalRequests(t, d)) == 0 })
}

func tryAnswerRemoval(d *Daemon, requestID string, approved bool) error {
	_, err := wtClient(d).AnswerRemovalRequest(agentCtx(),
		connect.NewRequest(&worktreev1.AnswerRemovalRequestRequest{RequestId: requestID, Approved: approved}))
	return err
}

func answerRemoval(t *testing.T, d *Daemon, request *worktreev1.RemovalRequest, approved bool) {
	t.Helper()
	require.NoError(t, tryAnswerRemoval(d, request.GetRequestId(), approved))
}

// approveNextRemoval approves, in the background, the next removal an agent asks for, so that the test itself can make
// the agent's call. The channel tells whether there was a request and it was approved.
func approveNextRemoval(t *testing.T, d *Daemon) <-chan error {
	t.Helper()
	ctx, client, approved := t.Context(), wtClient(d), make(chan error, 1)
	go func() {
		for deadline := time.Now().Add(agentWait); time.Now().Before(deadline); time.Sleep(25 * time.Millisecond) {
			listed, err := client.ListRemovalRequests(ctx, connect.NewRequest(&worktreev1.ListRemovalRequestsRequest{}))
			if err != nil {
				approved <- err
				return
			}
			if waiting := listed.Msg.GetRequests(); len(waiting) > 0 {
				_, err = client.AnswerRemovalRequest(ctx,
					connect.NewRequest(&worktreev1.AnswerRemovalRequestRequest{RequestId: waiting[0].GetRequestId(), Approved: true}))
				approved <- err
				return
			}
		}
		approved <- errors.New("the Developer was never asked to approve a removal")
	}()
	return approved
}

// ---- the agent's side ----------------------------------------------------------------------------------

type toolOutcome struct {
	result *mcp.CallToolResult
	err    error
}

// callLater calls a tool without waiting for its answer, which arrives on the channel.
func (a teamTools) callLater(ctx context.Context, t *testing.T, tool string, input map[string]any) <-chan toolOutcome {
	t.Helper()
	require.Contains(t, a.offered, tool, "the agent is offered the tool")
	outcome := make(chan toolOutcome, 1)
	go func() {
		bounded, cancel := context.WithTimeout(ctx, teamToolWait)
		defer cancel()
		result, err := a.session.CallTool(bounded, &mcp.CallToolParams{Name: tool, Arguments: input})
		outcome <- toolOutcome{result: result, err: err}
	}()
	return outcome
}

func requireUnanswered(t *testing.T, outcome <-chan toolOutcome) {
	t.Helper()
	select {
	case early := <-outcome:
		require.FailNow(t, "the agent was answered before the Developer decided", "%+v", early)
	default:
	}
}

func waitOutcome(t *testing.T, outcome <-chan toolOutcome) *mcp.CallToolResult {
	t.Helper()
	select {
	case ended := <-outcome:
		require.NoError(t, ended.err)
		return ended.result
	case <-time.After(teamToolWait):
		require.FailNow(t, "the agent was never answered")
		return nil
	}
}

func requireRemoved(t *testing.T, outcome <-chan toolOutcome, worktree teamMember) {
	t.Helper()
	result := waitOutcome(t, outcome)
	require.False(t, result.IsError, "refused: %s", bdToolText(result))
	assert.Equal(t, map[string]any{"removed": true}, result.StructuredContent)
	assert.NoDirExists(t, worktree.Directory)
}

func requireNotRemoved(t *testing.T, outcome <-chan toolOutcome, worktree teamMember, message string) {
	t.Helper()
	result := waitOutcome(t, outcome)
	require.True(t, result.IsError, "the removal should be refused")
	assert.Equal(t, message, strings.TrimSpace(bdToolText(result)))
	assert.DirExists(t, worktree.Directory)
}

// removalTeam is lead with its tools and coder, its teammate, in a worktree of its own.
type removalTeam struct {
	*teamRig
	tools       teamTools
	lead, coder teamMember
}

func newRemovalTeam(t *testing.T) *removalTeam {
	t.Helper()
	r := newTeamRig(t, teamOptions{})
	lead, coder := r.leadAndCoder(t)
	return &removalTeam{teamRig: r, tools: r.toolsFor(t, lead.Token), lead: lead, coder: coder}
}

// newIdleRemovalTeam is newRemovalTeam once coder has ended, having left the named files uncommitted.
func newIdleRemovalTeam(t *testing.T, uncommitted ...string) *removalTeam {
	t.Helper()
	r := newRemovalTeam(t)
	for _, name := range uncommitted {
		chWriteFile(t, r.coder.Directory, name, "work\n")
	}
	r.endByItself(t, r.coder)
	return r
}

// leadAsks has lead ask to remove the worktree of member, accepting the loss of uncommitted work or not.
func (r *removalTeam) leadAsks(t *testing.T, member teamMember, acceptLoss bool) <-chan toolOutcome {
	t.Helper()
	input := map[string]any{"worktree_id": member.WorktreeID}
	if acceptLoss {
		input["discard_uncommitted"] = true
	}
	return r.tools.callLater(t.Context(), t, "cajex_remove_worktree", input)
}

// ---- US-01 ---------------------------------------------------------------------------------------------

func TestWorktreeRemoval_US01_AskBeforeRemoving(t *testing.T) {
	t.Parallel()

	t.Run("The Developer approves", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)

		outcome := r.leadAsks(t, r.coder, false)

		request := waitRemovalRequest(t, r.daemon)
		assert.DirExists(t, r.coder.Directory)
		requireUnanswered(t, outcome)
		assert.NotEmpty(t, request.GetRequestId())
		assert.Equal(t, r.lead.ID, request.GetAgentId())
		assert.Equal(t, "lead", request.GetAgentName())
		assert.Equal(t, r.coder.WorktreeID, request.GetWorktree().GetWorktreeId())
		assert.Equal(t, r.coder.Branch, request.GetWorktree().GetBranch())
		assert.Equal(t, realPath(t, r.coder.Directory), realPath(t, request.GetWorktree().GetCheckoutPath()))
		assert.Equal(t, r.ids["shop"], request.GetWorktree().GetProjectId())
		assert.Empty(t, request.GetLostFiles())
		assert.False(t, request.GetLosesUnmergedCommits())
		assert.Positive(t, request.GetRequestedAtUnixMilli())

		answerRemoval(t, r.daemon, request, true)

		requireRemoved(t, outcome, r.coder)
		assert.False(t, wtBranchExists(t, r.repos["shop"], r.coder.Branch))
		waitNoRemovalRequest(t, r.daemon)
	})

	t.Run("The Developer refuses", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)
		outcome := r.leadAsks(t, r.coder, false)
		request := waitRemovalRequest(t, r.daemon)

		answerRemoval(t, r.daemon, request, false)

		requireNotRemoved(t, outcome, r.coder, removalRefused)
		waitNoRemovalRequest(t, r.daemon)
		requireRefused(t, tryAnswerRemoval(r.daemon, request.GetRequestId(), true), connect.CodeNotFound, removalOver)
		assert.DirExists(t, r.coder.Directory)
	})

	t.Run("A worktree of another team", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)
		other := r.outsider(t, "")
		r.endByItself(t, other)

		outcome := r.leadAsks(t, other, false)
		request := waitRemovalRequest(t, r.daemon)
		assert.Equal(t, other.WorktreeID, request.GetWorktree().GetWorktreeId())
		answerRemoval(t, r.daemon, request, true)

		requireRemoved(t, outcome, other)
	})

	// Both are refused in the same words, so an agent cannot learn which worktrees other Projects have.
	t.Run("A worktree of another Project", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)
		r.project(t, "blog")
		writer := r.mate(t, r.root(t, "blog", "editor", "work"), "writer", "write a post", "")
		r.endByItself(t, writer)

		requireToolRefused(t, r.tools, "cajex_remove_worktree", map[string]any{"worktree_id": writer.WorktreeID}, teamOutside)

		assert.Empty(t, removalRequests(t, r.daemon))
		assert.DirExists(t, writer.Directory)
	})

	t.Run("An unknown worktree", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)

		requireToolRefused(t, r.tools, "cajex_remove_worktree", map[string]any{"worktree_id": "wt-00000000"}, teamOutside)

		assert.Empty(t, removalRequests(t, r.daemon))
	})

	t.Run("The command line asks too", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t, "a.go")
		// Run by lead's own program; the result is read once the Developer has answered.
		remove := cajexCommand("worktree", "remove", r.coder.WorktreeID, "--force") + "\n"

		r.lead.drop(t, "run", remove)
		request := waitRemovalRequest(t, r.daemon)
		assert.Equal(t, r.lead.ID, request.GetAgentId())
		assert.Equal(t, []string{"a.go"}, request.GetLostFiles())
		assert.NoFileExists(t, filepath.Join(r.lead.run, "code"), "the command still waits")
		answerRemoval(t, r.daemon, request, false)
		requireRefusedCommand(t, waitCommandResult(t, r.lead.run), removalRefused)
		assert.DirExists(t, r.coder.Directory)

		approved := approveNextRemoval(t, r.daemon)
		result := r.lead.beneath(t, remove)
		require.NoError(t, <-approved)
		require.Equal(t, 0, result.Code, result.Stderr)
		assert.NoDirExists(t, r.coder.Directory)
	})

	t.Run("The Developer's own removal", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)

		// Nobody answers here: a removal that waited would not end in time.
		result := RunCLI(t, developerEnv(r.daemon), "worktree", "remove", r.coder.WorktreeID)

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.NoDirExists(t, r.coder.Directory)
		assert.Empty(t, removalRequests(t, r.daemon))
	})
}

// ---- US-02 ---------------------------------------------------------------------------------------------

func TestWorktreeRemoval_US02_LosingWork(t *testing.T) {
	t.Parallel()

	t.Run("Uncommitted work without accepting the loss", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t, "a.go")

		requireToolRefused(t, r.tools, "cajex_remove_worktree", map[string]any{"worktree_id": r.coder.WorktreeID},
			"worktree has uncommitted changes: a.go")

		assert.Empty(t, removalRequests(t, r.daemon))
		assert.FileExists(t, filepath.Join(r.coder.Directory, "a.go"))
	})

	t.Run("Uncommitted work, accepting the loss", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t, "a.go")

		outcome := r.leadAsks(t, r.coder, true)
		request := waitRemovalRequest(t, r.daemon)
		assert.Equal(t, []string{"a.go"}, request.GetLostFiles())
		assert.FileExists(t, filepath.Join(r.coder.Directory, "a.go"))
		answerRemoval(t, r.daemon, request, true)

		requireRemoved(t, outcome, r.coder)
	})

	t.Run("Commits that were never merged", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)
		commitFile(t, r.coder.Directory, "a.go", "work\n")
		r.endByItself(t, r.coder)

		outcome := r.leadAsks(t, r.coder, false)
		request := waitRemovalRequest(t, r.daemon)
		assert.True(t, request.GetLosesUnmergedCommits())
		assert.Empty(t, request.GetLostFiles(), "the work is committed")
		answerRemoval(t, r.daemon, request, true)

		requireRemoved(t, outcome, r.coder)
	})

	t.Run("The worktree changed after the request", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t, "a.go")
		outcome := r.leadAsks(t, r.coder, true)
		request := waitRemovalRequest(t, r.daemon)
		require.Equal(t, []string{"a.go"}, request.GetLostFiles())

		chWriteFile(t, r.coder.Directory, "b.go", "more work\n")
		answerRemoval(t, r.daemon, request, true)

		requireNotRemoved(t, outcome, r.coder, removalStale)
		assert.FileExists(t, filepath.Join(r.coder.Directory, "a.go"))
		assert.FileExists(t, filepath.Join(r.coder.Directory, "b.go"))

		// Asked again, the Developer sees both files and the approval counts.
		waitNoRemovalRequest(t, r.daemon)
		again := r.leadAsks(t, r.coder, true)
		renewed := waitRemovalRequest(t, r.daemon)
		assert.Equal(t, []string{"a.go", "b.go"}, renewed.GetLostFiles())
		answerRemoval(t, r.daemon, renewed, true)
		requireRemoved(t, again, r.coder)
	})

	t.Run("An agent still works there", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)

		requireToolRefused(t, r.tools, "cajex_remove_worktree",
			map[string]any{"worktree_id": r.coder.WorktreeID, "discard_uncommitted": true}, "worktree is in use by an agent: coder")

		assert.Empty(t, removalRequests(t, r.daemon))
		assert.DirExists(t, r.coder.Directory)
		r.requireStillRunning(t, r.coder)
	})
}

// ---- US-03 ---------------------------------------------------------------------------------------------

func TestWorktreeRemoval_US03_MergeAndRemove(t *testing.T) {
	t.Parallel()

	// merging is lead merging coder's commit of a.go and asking to remove the worktree, up to the Developer's question.
	merging := func(t *testing.T) (*removalTeam, <-chan toolOutcome, *worktreev1.RemovalRequest) {
		t.Helper()
		r := newRemovalTeam(t)
		commitFile(t, r.coder.Directory, "a.go", "work\n")
		r.endByItself(t, r.coder)
		outcome := r.tools.callLater(t.Context(), t, "cajex_merge_worktree", map[string]any{"worktree_id": r.coder.WorktreeID, "remove": true})
		return r, outcome, waitRemovalRequest(t, r.daemon)
	}
	mainLine := func(t *testing.T, r *removalTeam) string {
		t.Helper()
		return gitOutput(t, r.repos["shop"], "ls-tree", "--name-only", "main")
	}

	t.Run("The merge does not wait", func(t *testing.T) {
		t.Parallel()
		r, outcome, request := merging(t)

		assert.Contains(t, mainLine(t, r), "a.go", "the work is merged before the Developer answers")
		assert.DirExists(t, r.coder.Directory)
		requireUnanswered(t, outcome)
		assert.False(t, request.GetLosesUnmergedCommits(), "the commit has just been merged")

		answerRemoval(t, r.daemon, request, true)

		result := waitOutcome(t, outcome)
		require.False(t, result.IsError, "refused: %s", bdToolText(result))
		told, _ := result.StructuredContent.(map[string]any)
		assert.Equal(t, "merged", told["outcome"])
		assert.Equal(t, true, told["removed"])
		assert.NoDirExists(t, r.coder.Directory)
	})

	t.Run("Merged, removal refused", func(t *testing.T) {
		t.Parallel()
		r, outcome, request := merging(t)

		answerRemoval(t, r.daemon, request, false)

		result := waitOutcome(t, outcome)
		require.True(t, result.IsError, "the worktree was not removed")
		commit := gitOutput(t, r.repos["shop"], "rev-parse", "--short=7", "main")
		assert.Contains(t, bdToolText(result), "merged but the worktree could not be removed: "+strings.TrimSpace(commit))
		assert.Contains(t, bdToolText(result), removalRefused)
		assert.Contains(t, mainLine(t, r), "a.go", "the work stays merged")
		assert.DirExists(t, r.coder.Directory)
	})
}

// ---- US-04 ---------------------------------------------------------------------------------------------

func TestWorktreeRemoval_US04_OnlyTheDeveloperAnswers(t *testing.T) {
	t.Parallel()

	t.Run("An agent tries to answer", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)
		outcome := r.leadAsks(t, r.coder, false)
		request := waitRemovalRequest(t, r.daemon)

		_, listErr := wtClient(r.daemon).ListRemovalRequests(agentCtx(), bearer(r.lead.Token, &worktreev1.ListRemovalRequestsRequest{}))
		_, answerErr := wtClient(r.daemon).AnswerRemovalRequest(agentCtx(),
			bearer(r.lead.Token, &worktreev1.AnswerRemovalRequestRequest{RequestId: request.GetRequestId(), Approved: true}))
		// A program of the agent that hides whose it is.
		body := fmt.Sprintf(`{"requestId":%q,"approved":true}`, request.GetRequestId())
		hidden := r.lead.beneath(t, "unset CAJEX_AGENT_TOKEN; curl -sS --max-time 10 --unix-socket "+shellQuote(r.daemon.SocketPath)+
			" -H 'Content-Type: application/json' -d "+shellQuote(body)+" http://cajex/cajex.worktree.v1.WorktreeService/AnswerRemovalRequest")

		requireRefused(t, listErr, connect.CodePermissionDenied, developerOnly)
		requireRefused(t, answerErr, connect.CodePermissionDenied, developerOnly)
		assert.Contains(t, hidden.Stdout, developerOnly, hidden.Stderr)
		assert.Equal(t, request.GetRequestId(), waitRemovalRequest(t, r.daemon).GetRequestId(), "the request still waits")
		requireUnanswered(t, outcome)
		assert.DirExists(t, r.coder.Directory)

		answerRemoval(t, r.daemon, request, true)
		requireRemoved(t, outcome, r.coder)
	})

	for asker, start := range map[string]func(ctx context.Context, t *testing.T, r *removalTeam) <-chan error{
		"its tool call is cancelled": func(ctx context.Context, t *testing.T, r *removalTeam) <-chan error {
			ended := make(chan error, 1)
			outcome := r.tools.callLater(ctx, t, "cajex_remove_worktree", map[string]any{"worktree_id": r.coder.WorktreeID})
			go func() { ended <- (<-outcome).err }()
			return ended
		},
		"its connection closes": func(ctx context.Context, _ *testing.T, r *removalTeam) <-chan error {
			ended := make(chan error, 1)
			go func() {
				_, err := wtClient(r.daemon).RemoveWorktree(ctx, bearer(r.lead.Token, &worktreev1.RemoveWorktreeRequest{WorktreeId: r.coder.WorktreeID}))
				ended <- err
			}()
			return ended
		},
	} {
		t.Run("The asking agent goes away: "+asker, func(t *testing.T) {
			t.Parallel()
			r := newIdleRemovalTeam(t)
			ctx, goAway := context.WithCancel(t.Context())
			defer goAway()
			ended := start(ctx, t, r)
			request := waitRemovalRequest(t, r.daemon)

			goAway()

			require.Error(t, <-ended)
			waitNoRemovalRequest(t, r.daemon)
			requireRefused(t, tryAnswerRemoval(r.daemon, request.GetRequestId(), true), connect.CodeNotFound, removalOver)
			assert.DirExists(t, r.coder.Directory)

			// The worktree can be asked for again.
			again := r.leadAsks(t, r.coder, false)
			answerRemoval(t, r.daemon, waitRemovalRequest(t, r.daemon), true)
			requireRemoved(t, again, r.coder)
		})
	}

	t.Run("Asked twice", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)
		first := r.leadAsks(t, r.coder, false)
		request := waitRemovalRequest(t, r.daemon)

		requireToolRefused(t, r.toolsFor(t, r.lead.Token), "cajex_remove_worktree",
			map[string]any{"worktree_id": r.coder.WorktreeID}, removalAlreadyAsked)

		assert.Equal(t, request.GetRequestId(), waitRemovalRequest(t, r.daemon).GetRequestId(), "the first request still waits")
		requireUnanswered(t, first)
		answerRemoval(t, r.daemon, request, true)
		requireRemoved(t, first, r.coder)
	})

	// Section 4: a request lives in memory only.
	t.Run("The Daemon stops while a request waits", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)
		outcome := r.leadAsks(t, r.coder, false)
		waitRemovalRequest(t, r.daemon)

		require.Equal(t, 0, r.daemon.Stop(t))

		assert.True(t, waitOutcome(t, outcome).IsError, "the waiting agent is answered")
		assert.DirExists(t, r.coder.Directory)
	})
}

// ---- US-05 ---------------------------------------------------------------------------------------------

// solidPage is the page without blanks and frames, so that a text the window wrapped is found as one.
func (w *window) solidPage() string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || (r >= '─' && r <= '▟') {
			return -1
		}
		return r
	}, w.pageText())
}

func TestWorktreeRemoval_US05_TheWindowAsks(t *testing.T) {
	t.Parallel()

	// quietWindow is the window on the empty Terminals page, where nothing names the worktree.
	quietWindow := func(t *testing.T, r *removalTeam) *window {
		t.Helper()
		w := openWindow(t, r.daemon)
		w.waitTop("shop ▾")
		w.alt(2)
		w.waitShows("No terminals")
		return w
	}
	requireStillWaits := func(t *testing.T, r *removalTeam, outcome <-chan toolOutcome) {
		t.Helper()
		assert.Len(t, removalRequests(t, r.daemon), 1, "the request still waits")
		requireUnanswered(t, outcome)
		assert.DirExists(t, r.coder.Directory)
	}

	// The scenarios "The question", "Enter is no answer", "Later" and "Answering" with y, in the order the Developer
	// meets them.
	t.Run("The question stays through enter, closes for later and is answered with y", func(t *testing.T) {
		t.Parallel()
		r := newRemovalTeam(t)
		commitFile(t, r.coder.Directory, "saved.go", "work\n")
		chWriteFile(t, r.coder.Directory, "a.go", "work\n")
		r.endByItself(t, r.coder)
		w := quietWindow(t, r)
		before := w.solidPage()

		outcome := r.leadAsks(t, r.coder, true)

		request := waitRemovalRequest(t, r.daemon)
		w.waitShows(removalPrompt)
		folder := request.GetWorktree().GetCheckoutPath()
		w.waitFor("the question to show the folder "+folder, func() bool { return strings.Contains(w.solidPage(), folder) })
		// The folder holds the names of the Project and the branch: they must be shown apart from it.
		times := func(page, fact string) int { return strings.Count(strings.ReplaceAll(page, folder, ""), fact) }
		for what, fact := range map[string]string{
			"who asks": "lead", "the branch": r.coder.Branch, "the Project": "shop", "the lost file": "a.go", "the lost commits": "merged",
		} {
			w.waitFor("the question to show "+what+" ("+fact+")", func() bool { return times(w.solidPage(), fact) > times(before, fact) })
		}

		w.enter()
		time.Sleep(removalLooks)
		assert.Contains(t, w.text(), removalPrompt, "enter is no answer")
		requireStillWaits(t, r, outcome)

		w.escape()
		w.waitGone(removalPrompt)
		w.waitTop(removalWaits)
		time.Sleep(removalLooks)
		assert.NotContains(t, w.text(), removalPrompt, "the question stays closed")
		requireStillWaits(t, r, outcome)

		w.palette("Answer worktree", "Answer worktree removal")
		w.waitShows(removalPrompt)
		w.typeText("y")

		requireRemoved(t, outcome, r.coder)
		w.waitGone(removalPrompt)
		w.waitTopGone("removal wait")
	})

	// The scenarios "Another pop-up is open", "While typing" in a terminal, and "Answering" with n.
	t.Run("The question opens while typing, no typed word answers it, and n refuses after a pause", func(t *testing.T) {
		t.Parallel()
		r := newIdleRemovalTeam(t)
		w := quietWindow(t, r)
		w.raw(keyCtrlT)
		w.waitShows("New terminal")

		outcome := r.leadAsks(t, r.coder, false)

		waitRemovalRequest(t, r.daemon)
		w.waitTop(removalWaits)
		assert.NotContains(t, w.text(), removalPrompt, "another pop-up is open")
		w.enter() // chooses the project folder
		w.waitTyping()

		w.waitShows(removalPrompt)
		w.typeText("any")
		time.Sleep(removalTypingPause)
		assert.Contains(t, w.text(), removalPrompt, "a typed word is no answer")
		requireStillWaits(t, r, outcome)
		w.typeText("n")

		requireNotRemoved(t, outcome, r.coder, removalRefused)
		w.waitGone(removalPrompt)
		w.waitTopGone("removal wait")
		assert.True(t, w.isTyping(), "the Developer types on")
		w.run("echo typed-on")
		w.waitShellLine("typed-on")
	})
}
