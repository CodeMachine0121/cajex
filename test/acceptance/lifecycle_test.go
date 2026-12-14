//go:build acceptance

package acceptance

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// ---- helpers (all prefixed lc to avoid clashing with other acceptance files) ----

// lcRig is a daemon with an open project "shop" whose Worktrees and Agents the scenarios work with.
type lcRig struct {
	*guardRig
	worktrees worktreev1connect.WorktreeServiceClient
	repo      string
	projectID string
}

func lcStart(t *testing.T, flags ...string) *lcRig {
	t.Helper()
	g := newGuardRig(t, flags...)
	projectID := g.project(t, "shop")
	return &lcRig{guardRig: g, worktrees: wtClient(g.daemon), repo: g.repos["shop"], projectID: projectID}
}

// developerAgentIn starts an agent named name running script in dir.
func (r *lcRig) developerAgentIn(t *testing.T, dir, name, script string) *agentv1.Agent {
	t.Helper()
	req := shRequest(dir, r.projectID, script)
	req.Name = name
	return r.rig.start(t, req)
}

// worktreeAt returns the listed Worktree whose folder is dir.
func (r *lcRig) worktreeAt(t *testing.T, dir string) *worktreev1.Worktree {
	t.Helper()
	for _, listed := range wtList(t, r.worktrees, r.repo) {
		if realPath(t, listed.CheckoutPath) == realPath(t, dir) {
			return listed
		}
	}
	t.Fatalf("no worktree listed at %s", dir)
	return nil
}

func (r *lcRig) merge(id string, remove bool) (*worktreev1.MergeWorktreeResponse, error) {
	res, err := r.worktrees.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{
		WorktreeId: id, Message: "land it", Remove: remove,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func lcRequireInUse(t *testing.T, err error, message string) {
	t.Helper()
	require.Error(t, err)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "error: %v", err)
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, message, connectErr.Message())
}

// requireStillThere checks that the Worktree's folder, branch and listing all survived.
func (r *lcRig) requireStillThere(t *testing.T, w *worktreev1.Worktree) {
	t.Helper()
	assert.DirExists(t, w.CheckoutPath)
	assert.True(t, wtBranchExists(t, r.repo, w.Branch), "branch %s still exists", w.Branch)
	assert.Contains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
}

// worktreeWithSavedChange creates a Worktree for owner with one saved change adding change.txt.
func (r *lcRig) worktreeWithSavedChange(t *testing.T, owner string) *worktreev1.Worktree {
	t.Helper()
	w := wtCreate(t, r.worktrees, r.repo, owner, "main")
	wtCommitFile(t, w.CheckoutPath, "change.txt", "saved work\n")
	return w
}

// lcStoredDataSize counts the files the repository keeps its saved file contents in.
func lcStoredDataSize(t *testing.T, repo string) int {
	t.Helper()
	count := 0
	require.NoError(t, filepath.WalkDir(filepath.Join(repo, ".git", "objects"), func(_ string, entry fs.DirEntry, err error) error {
		require.NoError(t, err)
		if !entry.IsDir() {
			count++
		}
		return nil
	}))
	return count
}

// lcEndAgent starts an agent that prints output and ends, and waits until it is exited.
func lcEndAgent(t *testing.T, rig *agentRig, dir, project, output string) *agentv1.Agent {
	t.Helper()
	started := rig.start(t, shRequest(dir, project, "printf '"+output+"'"))
	rig.waitExited(t, started.AgentId)
	return started
}

// ---- US-01 ----

func TestLifecycle_US01_EndedOutputIsBounded(t *testing.T) {
	endedAfter := func(t *testing.T, others int) (*agentRig, *agentv1.Agent) {
		rig := newAgentRig(t)
		project := rig.pid(t, "shop")
		dir := NewTempHome(t)
		first := lcEndAgent(t, rig, dir, project, "hello")
		for range others {
			lcEndAgent(t, rig, dir, project, "other")
		}
		return rig, first
	}

	t.Run("An ended Agent's output is replayed", func(t *testing.T) {
		rig, first := endedAfter(t, 0)

		watcher := rig.watch(t, first.AgentId)

		watcher.waitDone(t)
		assert.Contains(t, watcher.output(), "hello")
	})

	t.Run("The 20th most recently ended Agent still has its output", func(t *testing.T) {
		rig, first := endedAfter(t, 19)

		watcher := rig.watch(t, first.AgentId)

		watcher.waitDone(t)
		assert.Contains(t, watcher.output(), "hello")
	})

	t.Run("The 21st most recently ended Agent has lost its output", func(t *testing.T) {
		rig, first := endedAfter(t, 20)

		watcher := rig.watch(t, first.AgentId)

		watcher.waitDone(t)
		replay, err := watcher.result()
		require.NoError(t, err)
		assert.Empty(t, replay, "nothing is replayed")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, rig.get(t, first.AgentId).Status, "A is still listed as exited")
	})

	t.Run("A running Agent keeps its output however many Agents end", func(t *testing.T) {
		rig := newAgentRig(t)
		project := rig.pid(t, "shop")
		dir := NewTempHome(t)
		running := rig.start(t, shRequest(dir, project, `printf first; while read line; do echo "got:$line"; done`))
		rig.watch(t, running.AgentId).waitFor(t, "first")
		for range 21 {
			lcEndAgent(t, rig, dir, project, "other")
		}

		watcher := rig.watch(t, running.AgentId)

		watcher.waitFor(t, "first")
		require.NoError(t, rig.sendInput(running.AgentId, "later\n"))
		watcher.waitFor(t, "got:later")
		assert.False(t, watcher.isDone(), "the watch of a running agent goes on")
	})

	t.Run("Watching an unknown Agent is refused", func(t *testing.T) {
		rig := newAgentRig(t)

		watcher := rig.watch(t, "ghost")

		watcher.waitDone(t)
		_, err := watcher.result()
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "error: %v", err)
	})
}

// ---- US-02 ----

func TestLifecycle_US02_WorktreeInUseCannotBeRemoved(t *testing.T) {
	t.Run("A Worktree whose Agent has ended is removed", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "coder", "main")
		coder := r.developerAgentIn(t, w.CheckoutPath, "coder", "exit 0")
		r.rig.waitExited(t, coder.AgentId)

		require.NoError(t, wtRemove(r.worktrees, w.WorktreeId, false))

		assert.NoDirExists(t, w.CheckoutPath)
		assert.False(t, wtBranchExists(t, r.repo, w.Branch))
		assert.NotContains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
	})

	t.Run("A running Agent blocks even a forced removal", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "coder", "main")
		r.developerAgentIn(t, w.CheckoutPath, "coder", "sleep 300")

		err := wtRemove(r.worktrees, w.WorktreeId, true)

		lcRequireInUse(t, err, "worktree is in use by an agent: coder")
		r.requireStillThere(t, w)
	})

	t.Run("A frozen Agent blocks removal", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "coder", "main")
		coder := r.developerAgentIn(t, w.CheckoutPath, "coder", "sleep 300")
		r.mustFreeze(t, "shop")
		r.waitStatus(t, coder.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		err := wtRemove(r.worktrees, w.WorktreeId, false)

		lcRequireInUse(t, err, "worktree is in use by an agent: coder")
	})

	t.Run("An Agent waiting in line blocks removal", func(t *testing.T) {
		r := lcStart(t, "--project-concurrency", "1")
		root := r.startRoot(t, "shop", "R1")
		next := r.spawnQueued(t, root, "next")
		require.Equal(t, "queued", next.Status)
		w := r.worktreeAt(t, next.WorkingDirectory)

		err := wtRemove(r.worktrees, w.WorktreeId, false)

		lcRequireInUse(t, err, "worktree is in use by an agent: next")
	})

	t.Run("An Agent in a folder inside the Worktree blocks removal", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "deep-work", "main")
		inside := filepath.Join(w.CheckoutPath, "src", "deep")
		require.NoError(t, os.MkdirAll(inside, 0o755))
		r.developerAgentIn(t, inside, "deep", "sleep 300")

		err := wtRemove(r.worktrees, w.WorktreeId, false)

		lcRequireInUse(t, err, "worktree is in use by an agent: deep")
	})

	t.Run("An Agent in the project folder does not block removal", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "coder", "main")
		root := r.developerAgentIn(t, r.repo, "root", "sleep 300")

		require.NoError(t, wtRemove(r.worktrees, w.WorktreeId, false))

		assert.NotContains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, root.AgentId).Status, "root is still running")
	})
}

// ---- US-03 ----

func TestLifecycle_US03_MergeWithRemovalRespectsAWorktreeInUse(t *testing.T) {
	t.Run("Merge with removal is refused while an Agent works in the Worktree", func(t *testing.T) {
		r := lcStart(t)
		w := r.worktreeWithSavedChange(t, "coder")
		r.developerAgentIn(t, w.CheckoutPath, "coder", "sleep 300")
		baseBefore := wtGit(t, r.repo, "rev-parse", "main")

		_, err := r.merge(w.WorktreeId, true)

		lcRequireInUse(t, err, "worktree is in use by an agent: coder")
		assert.Equal(t, baseBefore, wtGit(t, r.repo, "rev-parse", "main"), "the Base Branch has not moved")
		assert.Contains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
	})

	t.Run("Merge without removal is allowed while an Agent works in the Worktree", func(t *testing.T) {
		r := lcStart(t)
		w := r.worktreeWithSavedChange(t, "coder")
		r.developerAgentIn(t, w.CheckoutPath, "coder", "sleep 300")

		_, err := r.merge(w.WorktreeId, false)

		require.NoError(t, err)
		assert.Equal(t, "saved work", wtGit(t, r.repo, "show", "main:change.txt"), "the Base Branch contains the change")
		assert.Contains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
	})

	t.Run("Merge with removal works once the Agent has ended", func(t *testing.T) {
		r := lcStart(t)
		w := r.worktreeWithSavedChange(t, "coder")
		coder := r.developerAgentIn(t, w.CheckoutPath, "coder", "exit 0")
		r.rig.waitExited(t, coder.AgentId)

		merged, err := r.merge(w.WorktreeId, true)

		require.NoError(t, err)
		assert.True(t, merged.Removed)
		assert.Equal(t, "saved work", wtGit(t, r.repo, "show", "main:change.txt"), "the Base Branch contains the change")
		assert.NotContains(t, wtListedIDs(wtList(t, r.worktrees, r.repo)), w.WorktreeId)
	})
}

// ---- US-04 ----

func TestLifecycle_US04_SpawnNeverTargetsAMissingWorktree(t *testing.T) {
	t.Run("Sharing the Worktree of an Agent whose Worktree was removed is refused", func(t *testing.T) {
		r := lcStart(t)
		root := r.startRoot(t, "shop", "R1")
		x, _ := r.spawn(t, root, "X", "coder", "build it", "")
		r.stop(t, x.ID)
		require.NoError(t, wtRemove(r.worktrees, r.worktreeAt(t, x.Directory).WorktreeId, false))
		before := teamIDs(r.list(t, root.Token))

		_, err := r.trySpawn(root.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Pair", Role: "tester", TaskPrompt: "test it", Workspace: "shared_worktree", ShareWithAgentId: x.ID,
		})

		require.Error(t, err)
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "error: %v", err)
		assert.Contains(t, err.Error(), "that agent's worktree no longer exists")
		assert.Equal(t, before, teamIDs(r.list(t, root.Token)), "no new Agent is listed")
	})
}

// ---- US-05 ----

func TestLifecycle_US05_CleanUpNeverLosesWork(t *testing.T) {
	cleanUpEvery200ms := WithEnv("CAJEX_WORKTREE_GC_INTERVAL=200ms")

	t.Run("A vanished Worktree without unmerged work is forgotten with its branch", func(t *testing.T) {
		_, c, repo := wtStart(t, cleanUpEvery200ms)
		w := wtCreate(t, c, repo, "api", "")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		require.Eventually(t, func() bool { return len(wtList(t, c, repo)) == 0 }, 5*time.Second, 100*time.Millisecond)

		assert.False(t, wtBranchExists(t, repo, w.Branch), "its branch no longer exists")
		again, err := c.CreateWorktree(context.Background(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{RepositoryPath: repo, OwnerName: "api"}))
		require.NoError(t, err, "creating a Worktree for owner api succeeds")
		assert.Equal(t, w.Branch, again.Msg.Worktree.Branch)
	})

	t.Run("A vanished Worktree whose work was merged without removal is forgotten with its branch", func(t *testing.T) {
		_, c, repo := wtStart(t, cleanUpEvery200ms)
		w := wtCreate(t, c, repo, "api", "")
		wtCommitFile(t, w.CheckoutPath, "work.txt", "landed\n")
		_, err := c.MergeWorktree(context.Background(), connect.NewRequest(&worktreev1.MergeWorktreeRequest{WorktreeId: w.WorktreeId, Message: "land api"}))
		require.NoError(t, err)
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		require.Eventually(t, func() bool { return len(wtList(t, c, repo)) == 0 }, 5*time.Second, 100*time.Millisecond)

		assert.False(t, wtBranchExists(t, repo, w.Branch), "its branch no longer exists")
	})

	t.Run("A vanished Worktree with unmerged work is kept", func(t *testing.T) {
		_, c, repo := wtStart(t, cleanUpEvery200ms)
		w := wtCreate(t, c, repo, "api", "")
		wtCommitFile(t, w.CheckoutPath, "work.txt", "unmerged\n")
		require.NoError(t, os.RemoveAll(w.CheckoutPath))

		time.Sleep(time.Second)

		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
		assert.True(t, wtBranchExists(t, repo, w.Branch), "its branch still exists")
	})

	t.Run("The Worktrees of an unreachable repository are kept", func(t *testing.T) {
		_, c, repo := wtStart(t, cleanUpEvery200ms)
		w := wtCreate(t, c, repo, "api", "")
		away := repo + "-away"
		require.NoError(t, os.Rename(repo, away))

		time.Sleep(time.Second)

		require.NoError(t, os.Rename(away, repo))
		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
	})

	t.Run("A Worktree whose folder still exists is kept", func(t *testing.T) {
		_, c, repo := wtStart(t, cleanUpEvery200ms)
		w := wtCreate(t, c, repo, "api", "")

		time.Sleep(time.Second)

		assert.Equal(t, []string{w.WorktreeId}, wtListedIDs(wtList(t, c, repo)))
	})
}

// ---- US-06 ----

func TestLifecycle_US06_LookingAtAnUnchangedWorktreeIsCheap(t *testing.T) {
	editedAndNew := func(t *testing.T) *chEnv {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		e.write("a.txt", "one\ntwo\n")
		e.write("new.txt", "brand new\n")
		return e
	}

	t.Run("Repeated looks at an unchanged Worktree leave no stored data behind", func(t *testing.T) {
		e := editedAndNew(t)
		stored := lcStoredDataSize(t, e.repo)

		first := e.list(chOpts{rng: chAll})
		for look := 2; look <= 20; look++ {
			assert.True(t, proto.Equal(first, e.list(chOpts{rng: chAll})), "look %d answers the same", look)
		}

		assert.Equal(t, []string{"a.txt", "new.txt"}, chPaths(first))
		assert.Equal(t, stored, lcStoredDataSize(t, e.repo), "the repository's stored data has not grown")
	})

	t.Run("Opening one file repeatedly leaves no stored data behind", func(t *testing.T) {
		e := editedAndNew(t)
		stored := lcStoredDataSize(t, e.repo)

		first := e.file("a.txt", chOpts{rng: chAll})
		for look := 2; look <= 20; look++ {
			assert.True(t, proto.Equal(first, e.file("a.txt", chOpts{rng: chAll})), "look %d answers the same", look)
		}

		assert.Equal(t, stored, lcStoredDataSize(t, e.repo), "the repository's stored data has not grown")
	})

	t.Run("A further edit to an already changed file shows on the next look", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		e.write("a.txt", "one\ntwo\n")
		require.EqualValues(t, 1, chEntry(t, e.list(chOpts{}), "a.txt").AddedLines)

		e.write("a.txt", "one\ntwo\nthree\n")

		assert.EqualValues(t, 2, chEntry(t, e.list(chOpts{}), "a.txt").AddedLines)
	})

	t.Run("A new saved change shows on the next look", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		require.Empty(t, e.list(chOpts{rng: chCommitted}).Files)

		e.write("b.txt", "b\n")
		e.commitAll("add b")

		assert.Equal(t, chAdded, chEntry(t, e.list(chOpts{rng: chCommitted}), "b.txt").Kind)
	})

	t.Run("A new split-off point shows on the next look", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		e.write("b.txt", "b\n")
		e.commitAll("add b")
		require.Equal(t, []string{"b.txt"}, chPaths(e.list(chOpts{rng: chCommitted})))

		wtGit(t, e.repo, "cherry-pick", e.wt.Branch)
		e.git("merge", "--no-edit", "main")

		assert.NotContains(t, chPaths(e.list(chOpts{rng: chCommitted})), "b.txt")
	})

	t.Run("An untouched Viewed file stays Viewed", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		e.write("a.txt", "one\ntwo\n")
		e.mark("a.txt")

		for look := 1; look <= 5; look++ {
			assert.True(t, chEntry(t, e.list(chOpts{}), "a.txt").Viewed, "look %d", look)
		}
	})

	t.Run("A Viewed file edited afterwards shows as changed since viewed", func(t *testing.T) {
		e := chStart(t, map[string]string{"a.txt": "one\n"})
		e.write("a.txt", "one\ntwo\n")
		e.mark("a.txt")
		require.True(t, chEntry(t, e.list(chOpts{}), "a.txt").Viewed)

		e.write("a.txt", "one\ntwo\nthree\n")

		assert.True(t, chEntry(t, e.list(chOpts{}), "a.txt").ChangedSinceViewed)
	})
}

// ---- US-06: change-look copies ----

// lcSnapshotFolders lists the copies kept for change looks in the Cajex home.
func lcSnapshotFolders(t *testing.T, home string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(home, "snapshots"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// lcLookedAt starts a Daemon on home whose changes of a Worktree with a new file were listed.
func lcLookedAt(t *testing.T, home, temporary string) *chEnv {
	t.Helper()
	e := chStart(t, map[string]string{"a.txt": "one\n"}, WithHome(home), WithFileDatabase(), WithEnv("TMPDIR="+temporary))
	e.write("new.txt", "brand new\n")
	e.list(chOpts{rng: chAll})
	require.NotEmpty(t, lcSnapshotFolders(t, home), "the look kept its copy in the Cajex home")
	return e
}

func TestLifecycle_US06_ChangeLookCopiesLeaveNothingBehind(t *testing.T) {
	t.Run("A Daemon that was killed leaves no change-look copies behind after it restarts", func(t *testing.T) {
		home, temporary := NewTempHome(t), NewTempHome(t)
		e := lcLookedAt(t, home, temporary)
		previous := lcSnapshotFolders(t, home)
		e.d.Kill(t)

		StartDaemon(t, WithHome(home), WithFileDatabase(), WithEnv("TMPDIR="+temporary))

		for _, name := range previous {
			assert.NotContains(t, lcSnapshotFolders(t, home), name, "no copy of the previous run's change looks remains")
		}
		inTemporary, err := os.ReadDir(temporary)
		require.NoError(t, err)
		assert.Empty(t, inTemporary, "nothing is kept in the temporary folder either")
	})

	t.Run("A Daemon that stops normally leaves no change-look copies behind", func(t *testing.T) {
		home, temporary := NewTempHome(t), NewTempHome(t)
		e := lcLookedAt(t, home, temporary)

		require.Equal(t, 0, e.d.Stop(t))

		assert.Empty(t, lcSnapshotFolders(t, home), "no copy of its change looks remains in the Cajex home")
		inTemporary, err := os.ReadDir(temporary)
		require.NoError(t, err)
		assert.Empty(t, inTemporary, "nothing is kept in the temporary folder either")
	})
}

// ---- review follow-up: an agent started from a linked folder is still seen ----

func TestLifecycle_AgentStartedThroughALinkBlocksRemoval(t *testing.T) {
	t.Run("An Agent started from a link to a folder inside the Worktree blocks removal", func(t *testing.T) {
		r := lcStart(t)
		w := wtCreate(t, r.worktrees, r.repo, "linked-work", "main")
		link := filepath.Join(NewTempHome(t), "shortcut")
		require.NoError(t, os.Symlink(w.CheckoutPath, link))

		started := RunCLI(t, []string{"CAJEX_HOME=" + r.daemon.Home}, "agent", "start", "--project", r.projectID, "--dir", link, "--name", "linked", "--board", "work", "--", "claude", "sleep", "300")
		require.Equal(t, 0, started.ExitCode, started.Stderr)
		r.rig.stopOnCleanup(t, strings.TrimSpace(started.Stdout))

		err := wtRemove(r.worktrees, w.WorktreeId, true)

		lcRequireInUse(t, err, "worktree is in use by an agent: linked")
	})
}
