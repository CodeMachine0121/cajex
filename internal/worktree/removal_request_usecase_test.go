package worktree

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
	"github.com/CodeMachine0121/cajex/internal/agent"
)

// removalRig is the worktree wt-1 of coder on a branch Cajex started, and lead, who asks for its removal.
type removalRig struct {
	repository *MockWorktreeRepository
	proxy      *MockWorktreeProxy
	presence   *MockAgentPresenceReader
	removals   *RemovalRequestUseCase
	record     *Worktree
}

func newRemovalRig(origin BranchOrigin) removalRig {
	record := &Worktree{
		ID: "wt-1", ProjectID: "p1", RepositoryPath: "/repo", OwnerName: "coder", Branch: "cajex/coder", BranchOrigin: string(origin),
		BaseBranch: "main", CheckoutPath: "/trees/coder",
	}
	repository, proxy, presence, agents := new(MockWorktreeRepository), new(MockWorktreeProxy), new(MockAgentPresenceReader), new(MockAgentReader)
	repository.On("FindByID", mock.Anything, "wt-1").Return(record, nil)
	repository.On("ListByRepository", mock.Anything, "/repo").Return([]Worktree{*record}, nil)
	repository.On("Delete", mock.Anything, "wt-1").Return(nil)
	proxy.On("PathExists", mock.Anything, "/trees/coder").Return(true)
	proxy.On("BranchExists", mock.Anything, "/repo", mock.Anything).Return(true, nil)
	proxy.On("BranchTip", mock.Anything, "/repo", "main").Return(NewBranchTipVo("base", "base-tree"), nil)
	proxy.On("RemoveWorktree", mock.Anything, "/repo", "/trees/coder").Return(nil)
	proxy.On("RemoveEmptyFolders", mock.Anything, mock.Anything).Return()
	proxy.On("DeleteBranch", mock.Anything, "/repo", "cajex/coder").Return(nil)
	agents.On("Get", mock.Anything, "lead-id").Return(agent.AgentDto{ID: "lead-id", Name: "lead"}, nil)
	worktrees := NewWorktreeUseCase(repository, proxy, presence, noProjects(), new(MockProjectReader), testHome)
	return removalRig{repository: repository, proxy: proxy, presence: presence, record: record,
		removals: NewRemovalRequestUseCase(worktrees, agents, RemovalPatience)}
}

func (r removalRig) nobodyWorks() {
	r.presence.On("NamesWorkingIn", mock.Anything, "/trees/coder").Return([]string{}, nil)
}

// holds is what the worktree holds from now on, at every look.
func (r removalRig) holds(files []string, tip string, merged bool) {
	r.holdsOnce(files, tip, merged, 0)
}

func (r removalRig) holdsOnce(files []string, tip string, merged bool, times int) {
	tree := "other-tree"
	if merged {
		tree = "base-tree"
	}
	r.proxy.On("UncommittedFiles", mock.Anything, "/trees/coder").Return(files, nil).Times(times)
	r.proxy.On("BranchTip", mock.Anything, "/repo", "cajex/coder").Return(NewBranchTipVo(tip, "tree"), nil).Times(times)
	r.proxy.On("MergeTree", mock.Anything, "/repo", "base", "cajex/coder").Return(NewMergeTreeVo(tree, nil), nil).Times(times)
}

// ask asks for the removal in the background; inside a synctest bubble it has settled once ask returns.
func (r removalRig) ask(ctx context.Context, force bool) <-chan error {
	answered := make(chan error, 1)
	go func() {
		answered <- r.removals.Remove(ctx, AskRemovalDto{WorktreeID: "wt-1", Force: force, AgentID: "lead-id"})
	}()
	synctest.Wait()
	return answered
}

func (r removalRig) answer(t *testing.T, approved bool) {
	t.Helper()
	require.Len(t, r.removals.Waiting(), 1)
	require.NoError(t, r.removals.Answer(AnswerRemovalDto{RequestID: r.removals.Waiting()[0].RequestID, Approved: approved}))
}

// requireKept checks that nothing of the worktree was removed.
func (r removalRig) requireKept(t *testing.T) {
	t.Helper()
	r.proxy.AssertNotCalled(t, "RemoveWorktree", mock.Anything, mock.Anything, mock.Anything)
	r.repository.AssertNotCalled(t, "Delete", mock.Anything, mock.Anything)
}

func TestRemovalRequestUseCase_Remove(t *testing.T) {
	t.Run("Success: nothing is removed until the Developer approves", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.nobodyWorks()
			rig.holds([]string{"b.go", "a.go"}, "tip", false)

			answered := rig.ask(t.Context(), true)

			rig.requireKept(t)
			waiting := rig.removals.Waiting()
			require.Len(t, waiting, 1)
			assert.Equal(t, "lead", waiting[0].AgentName)
			assert.Equal(t, "cajex/coder", waiting[0].Worktree.Branch)
			assert.Equal(t, []string{"a.go", "b.go"}, waiting[0].Loss.Files())
			assert.True(t, waiting[0].Loss.HasUnmergedCommits())
			rig.answer(t, true)
			require.NoError(t, <-answered)
			rig.proxy.AssertCalled(t, "RemoveWorktree", mock.Anything, "/repo", "/trees/coder")
			assert.Empty(t, rig.removals.Waiting())
		})
	})

	t.Run("Success: a merged branch, or one that is kept, loses no commits", func(t *testing.T) {
		for origin, merged := range map[BranchOrigin]bool{BranchOriginStarted: true, BranchOriginTakenOver: false} {
			synctest.Test(t, func(t *testing.T) {
				rig := newRemovalRig(origin)
				rig.nobodyWorks()
				rig.holds(nil, "tip", merged)

				answered := rig.ask(t.Context(), false)

				require.Len(t, rig.removals.Waiting(), 1)
				assert.False(t, rig.removals.Waiting()[0].Loss.HasUnmergedCommits(), origin)
				rig.answer(t, true)
				require.NoError(t, <-answered)
			})
		}
	})

	ends := []struct {
		name     string
		end      func(t *testing.T, rig removalRig, cancel context.CancelFunc)
		expected error
	}{
		{"the Developer refuses", func(t *testing.T, rig removalRig, _ context.CancelFunc) { rig.answer(t, false) }, ErrRemovalRefused},
		{"nobody answers in time", func(*testing.T, removalRig, context.CancelFunc) { time.Sleep(5 * time.Minute) }, ErrRemovalUnanswered},
		{"the agent stops waiting", func(_ *testing.T, _ removalRig, cancel context.CancelFunc) { cancel() }, context.Canceled},
		{"the Daemon stops", func(_ *testing.T, rig removalRig, _ context.CancelFunc) { rig.removals.Stop() }, ErrRemovalDaemonStopping},
	}
	for _, tt := range ends {
		t.Run("Failure: the worktree stays when "+tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rig := newRemovalRig(BranchOriginStarted)
				rig.nobodyWorks()
				rig.holds(nil, "tip", true)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				answered := rig.ask(ctx, false)
				require.Len(t, rig.removals.Waiting(), 1)
				requestID := rig.removals.Waiting()[0].RequestID

				tt.end(t, rig, cancel)

				require.ErrorIs(t, <-answered, tt.expected)
				rig.requireKept(t)
				assert.Empty(t, rig.removals.Waiting())
				assert.ErrorIs(t, rig.removals.Answer(AnswerRemovalDto{RequestID: requestID, Approved: true}), ErrRemovalRequestNotFound)
			})
		})
	}

	t.Run("Success: a request still waits just before 5 minutes are over", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.nobodyWorks()
			rig.holds(nil, "tip", true)
			answered := rig.ask(t.Context(), false)

			time.Sleep(5*time.Minute - time.Second)

			rig.answer(t, true)
			require.NoError(t, <-answered)
		})
	})

	t.Run("Failure: new uncommitted work is named as a change since the question, also when no loss was accepted", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.nobodyWorks()
			rig.holdsOnce(nil, "tip", true, 1)
			rig.holds([]string{"a.go"}, "tip", true)
			answered := rig.ask(t.Context(), false)

			rig.answer(t, true)

			require.ErrorIs(t, <-answered, ErrRemovalLossChanged)
			rig.requireKept(t)
		})
	})

	changes := []struct {
		name  string
		files []string
		tip   string
	}{
		{"another file was changed", []string{"a.go", "b.go"}, "tip"},
		{"a commit was added", []string{"a.go"}, "newer-tip"},
	}
	for _, tt := range changes {
		t.Run("Failure: the worktree stays when after the question "+tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				rig := newRemovalRig(BranchOriginStarted)
				rig.nobodyWorks()
				rig.holdsOnce([]string{"a.go"}, "tip", false, 1)
				rig.holds(tt.files, tt.tip, false)
				answered := rig.ask(t.Context(), true)

				rig.answer(t, true)

				require.ErrorIs(t, <-answered, ErrRemovalLossChanged)
				rig.requireKept(t)
			})
		})
	}

	t.Run("Failure: the worktree stays when an agent began to work there meanwhile", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.presence.On("NamesWorkingIn", mock.Anything, "/trees/coder").Return([]string{}, nil).Once()
			rig.presence.On("NamesWorkingIn", mock.Anything, "/trees/coder").Return([]string{"late"}, nil)
			rig.holds(nil, "tip", true)
			answered := rig.ask(t.Context(), false)

			rig.answer(t, true)

			require.ErrorIs(t, <-answered, ErrWorktreeInUse)
			rig.requireKept(t)
		})
	})

	t.Run("Failure: the Developer is not asked about what is refused anyway", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			inUse := newRemovalRig(BranchOriginStarted)
			inUse.presence.On("NamesWorkingIn", mock.Anything, "/trees/coder").Return([]string{"coder"}, nil)
			dirty := newRemovalRig(BranchOriginStarted)
			dirty.nobodyWorks()
			dirty.holds([]string{"a.go"}, "tip", true)

			require.ErrorIs(t, <-inUse.ask(t.Context(), true), ErrWorktreeInUse)
			assert.EqualError(t, <-dirty.ask(t.Context(), false), "worktree has uncommitted changes: a.go")
			assert.Empty(t, inUse.removals.Waiting())
			assert.Empty(t, dirty.removals.Waiting())
		})
	})

	t.Run("Failure: a second request for the same worktree is refused, the first still waits", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.nobodyWorks()
			rig.holds(nil, "tip", true)
			first := rig.ask(t.Context(), false)

			require.ErrorIs(t, <-rig.ask(t.Context(), false), ErrRemovalAlreadyAsked)

			rig.answer(t, true)
			require.NoError(t, <-first)
		})
	})
}

func TestRemovalRequestUseCase_MergeAndRemove(t *testing.T) {
	mergeable := func() removalRig {
		rig := newRemovalRig(BranchOriginStarted)
		rig.nobodyWorks()
		rig.proxy.On("HasUncommittedChanges", mock.Anything, "/trees/coder").Return(false, nil)
		rig.proxy.On("CheckoutOfBranch", mock.Anything, "/repo", "main").Return("", false, nil)
		rig.proxy.On("CommitTree", mock.Anything, mock.Anything).Return("0123456789abcdef", nil)
		rig.proxy.On("UpdateBranch", mock.Anything, "/repo", "main", "0123456789abcdef", "base").Return(nil)
		rig.holds(nil, "tip", false)
		return rig
	}
	type merged struct {
		result MergeResultDto
		err    error
	}
	merge := func(ctx context.Context, rig removalRig) <-chan merged {
		done := make(chan merged, 1)
		go func() {
			result, err := rig.removals.MergeAndRemove(ctx, "lead-id", MergeWorktreeDto{WorktreeID: "wt-1"})
			done <- merged{result, err}
		}()
		synctest.Wait()
		return done
	}

	t.Run("Success: merged before the answer, removed after it", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := mergeable()

			done := merge(t.Context(), rig)

			rig.proxy.AssertCalled(t, "UpdateBranch", mock.Anything, "/repo", "main", "0123456789abcdef", "base")
			rig.requireKept(t)
			rig.answer(t, true)
			outcome := <-done
			require.NoError(t, outcome.err)
			assert.True(t, outcome.result.Removed)
		})
	})
	t.Run("Failure: a refused removal says that the work is merged and why the worktree stays", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := mergeable()
			done := merge(t.Context(), rig)

			rig.answer(t, false)

			outcome := <-done
			require.ErrorIs(t, outcome.err, ErrMergedButNotRemoved)
			assert.ErrorContains(t, outcome.err, "merged but the worktree could not be removed: 0123456789ab; the Developer refused to remove the worktree")
			rig.requireKept(t)
		})
	})
	t.Run("Failure: nothing is merged while an agent works there", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rig := newRemovalRig(BranchOriginStarted)
			rig.presence.On("NamesWorkingIn", mock.Anything, "/trees/coder").Return([]string{"coder"}, nil)

			require.ErrorIs(t, (<-merge(t.Context(), rig)).err, ErrWorktreeInUse)

			rig.proxy.AssertNotCalled(t, "CommitTree", mock.Anything, mock.Anything)
		})
	})
}

func TestHandler_RemovalRequests(t *testing.T) {
	repository := new(MockWorktreeRepository)
	repository.On("FindByID", mock.Anything, "wt-elsewhere").Return(&Worktree{ID: "wt-elsewhere", ProjectID: "p2"}, nil)
	repository.On("FindByID", mock.Anything, "wt-unknown").Return(nil, ErrWorktreeNotFound)
	mux := http.NewServeMux()
	Register(mux, Deps{WorktreeRepository: repository, WorktreeProxy: new(MockWorktreeProxy), AgentPresenceReader: nobodyWorking()})
	serve := func(handler http.Handler) worktreev1connect.WorktreeServiceClient {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return worktreev1connect.NewWorktreeServiceClient(server.Client(), server.URL)
	}
	asAgent, asOwner := serve(asRootAgent(mux)), serve(asDeveloper(mux))
	ctx := context.Background()

	t.Run("a worktree of another Project and an unknown one are refused alike", func(t *testing.T) {
		_, elsewhere := asAgent.RemoveWorktree(ctx, connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: "wt-elsewhere", Force: true}))
		_, unknown := asAgent.RemoveWorktree(ctx, connect.NewRequest(&worktreev1.RemoveWorktreeRequest{WorktreeId: "wt-unknown", Force: true}))

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(elsewhere))
		assert.Equal(t, connectMessage(t, elsewhere), connectMessage(t, unknown))
	})
	t.Run("an agent neither lists nor answers", func(t *testing.T) {
		_, listing := asAgent.ListRemovalRequests(ctx, connect.NewRequest(&worktreev1.ListRemovalRequestsRequest{}))
		_, answering := asAgent.AnswerRemovalRequest(ctx, connect.NewRequest(&worktreev1.AnswerRemovalRequestRequest{RequestId: "r", Approved: true}))

		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(listing))
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(answering))
	})
	t.Run("the Developer lists, and an answer to nothing is not found", func(t *testing.T) {
		listed, err := asOwner.ListRemovalRequests(ctx, connect.NewRequest(&worktreev1.ListRemovalRequestsRequest{}))
		_, answering := asOwner.AnswerRemovalRequest(ctx, connect.NewRequest(&worktreev1.AnswerRemovalRequestRequest{RequestId: "r", Approved: true}))

		require.NoError(t, err)
		assert.Empty(t, listed.Msg.GetRequests())
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(answering))
	})
}
