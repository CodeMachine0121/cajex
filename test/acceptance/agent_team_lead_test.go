//go:build acceptance

package acceptance

// Agent Team Tools, US-05 (stop), US-06 (type), US-07 (worktrees), US-09 (Boards) and US-10 (Developer Actions), one
// subtest per scenario, plus the same rules on the command line and a Daemon that cannot be reached.

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

type namedAgent struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
}

type stopAnswer struct {
	AgentID      string       `json:"agent_id"`
	Status       string       `json:"status"`
	Stopped      []namedAgent `json:"stopped"`
	StillRunning []namedAgent `json:"still_running"`
}

// team is lead → coder → tester, with lead's tools.
func team(t *testing.T) (r *teamRig, tools teamTools, lead, coder, tester teamMember) {
	t.Helper()
	r = newTeamRig(t, teamOptions{})
	lead, coder = r.leadAndCoder(t)
	tester = r.mate(t, coder, "tester", "test the login page", "")
	return r, r.toolsFor(t, lead.Token), lead, coder, tester
}

func TestAgentTeam_US05_StopItsOwnTeammates(t *testing.T) {
	t.Parallel()

	t.Run("Stopping an agent with nobody running below it", func(t *testing.T) {
		t.Parallel()
		r, tools, _, coder, tester := team(t)
		r.endByItself(t, tester)

		answer := ask[stopAnswer](t, tools, "cajex_stop_agent", map[string]any{"agent_id": coder.ID})

		assert.Equal(t, coder.ID, answer.AgentID)
		assert.Equal(t, "exited", answer.Status)
		assert.Empty(t, answer.StillRunning)
		r.requireEnded(t, coder)
	})

	t.Run("Agents below it keep running", func(t *testing.T) {
		t.Parallel()
		r, tools, _, coder, tester := team(t)

		answer := ask[stopAnswer](t, tools, "cajex_stop_agent", map[string]any{"agent_id": coder.ID})

		assert.Equal(t, []namedAgent{{AgentID: tester.ID, Name: "tester"}}, answer.StillRunning)
		r.requireEnded(t, coder)
		r.requireStillRunning(t, tester)
	})

	t.Run("Stopping an agent and everyone below it", func(t *testing.T) {
		t.Parallel()
		r, tools, lead, coder, tester := team(t)

		answer := ask[stopAnswer](t, tools, "cajex_stop_agent", map[string]any{"agent_id": coder.ID, "with_team": true})

		assert.ElementsMatch(t, []namedAgent{{AgentID: coder.ID, Name: "coder"}, {AgentID: tester.ID, Name: "tester"}}, answer.Stopped)
		assert.Empty(t, answer.StillRunning)
		r.requireEnded(t, coder, tester)
		r.requireStillRunning(t, lead)
	})

	t.Run("The agent has already ended", func(t *testing.T) {
		t.Parallel()
		r, tools, _, coder, _ := team(t)
		r.endByItself(t, coder)

		answer := ask[stopAnswer](t, tools, "cajex_stop_agent", map[string]any{"agent_id": coder.ID})

		assert.Equal(t, "exited", answer.Status)
	})

	t.Run("Outside its Agent Subtree", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, other := r.root(t, "shop", "lead", "work"), r.outsider(t, "")

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_stop_agent", map[string]any{"agent_id": other.ID}, teamOutside)

		r.requireStillRunning(t, other)
	})
}

func TestAgentTeam_US06_TypeToItsOwnTeammates(t *testing.T) {
	t.Parallel()

	for situation, screen := range map[string]string{
		"idle":                            "ready",
		"waiting for a permission answer": "Do you want to run this command?\n 1. Yes\n 2. No",
	} {
		t.Run("The agent below receives the text when it is "+situation, func(t *testing.T) {
			t.Parallel()
			r := newTeamRig(t, teamOptions{})
			lead, coder := r.leadAndCoder(t)
			coder.settle(t, screen)

			answer := ask[struct {
				Typed bool `json:"typed"`
			}](t, r.toolsFor(t, lead.Token), "cajex_type_to_agent", map[string]any{"agent_id": coder.ID, "text": "continue"})

			assert.True(t, answer.Typed)
			pollUntil(t, agentWait, "coder to receive the text and Enter", func() bool { return coder.typed(t) == "continue\r" })
		})
	}

	t.Run("The text is not submitted when asked not to", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		tools := r.toolsFor(t, lead.Token)

		tools.call(t, "cajex_type_to_agent", map[string]any{"agent_id": coder.ID, "text": "con", "submit": false})
		tools.call(t, "cajex_type_to_agent", map[string]any{"agent_id": coder.ID, "text": "tinue"})

		pollUntil(t, agentWait, "coder to receive both texts and one Enter", func() bool { return coder.typed(t) == "continue\r" })
	})

	t.Run("Typing to itself", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "work")

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_type_to_agent",
			map[string]any{"agent_id": lead.ID, "text": "continue"}, "an agent cannot type to itself")

		assert.Empty(t, lead.typed(t))
	})

	t.Run("Outside its Agent Subtree", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, other := r.root(t, "shop", "lead", "work"), r.outsider(t, "")

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_type_to_agent",
			map[string]any{"agent_id": other.ID, "text": "continue"}, teamOutside)

		assert.Empty(t, other.typed(t))
	})

	t.Run("The agent cannot receive text because it has ended", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		r.endByItself(t, coder)

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_type_to_agent",
			map[string]any{"agent_id": coder.ID, "text": "continue"}, "agent is not running")
	})

	t.Run("The agent cannot receive text because it is waiting in the Spawn Queue", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{flags: []string{"--project-concurrency", "1"}})
		lead := r.root(t, "shop", "lead", "work")
		coder := r.spawnQueued(t, lead.agentHandle, "coder")
		require.Equal(t, "queued", coder.GetStatus())

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_type_to_agent",
			map[string]any{"agent_id": coder.GetAgentId(), "text": "continue"}, "agent is waiting in the Spawn Queue")
	})

	t.Run("The agent cannot receive text because it is frozen", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		tools := r.toolsFor(t, lead.Token)
		r.mustFreeze(t, "shop")

		requireToolRefused(t, tools, "cajex_type_to_agent", map[string]any{"agent_id": coder.ID, "text": "continue"}, "agent is frozen")
	})
}

type changedFile struct {
	Path          string `json:"path"`
	AddedLines    int    `json:"added_lines"`
	RemovedLines  int    `json:"removed_lines"`
	Large         bool   `json:"large"`
	Viewed        bool   `json:"viewed"`
	ViewedByAgent string `json:"viewed_by_agent"`
}

type changeAnswer struct {
	Files    []changedFile `json:"files"`
	Path     string        `json:"path"`
	Large    bool          `json:"large"`
	Withheld bool          `json:"withheld"`
	Diff     string        `json:"diff"`
}

type mergeAnswer struct {
	Outcome          string   `json:"outcome"`
	BaseBranch       string   `json:"base_branch"`
	MergedCommit     string   `json:"merged_commit"`
	ConflictingPaths []string `json:"conflicting_paths"`
}

func TestAgentTeam_US07_ReviewMergeAndRemoveItsTeamsWorktrees(t *testing.T) {
	t.Parallel()

	// work is lead's tools and coder in a worktree cut from a main line holding login.go.
	work := func(t *testing.T) (*teamRig, teamTools, teamMember, string) {
		t.Helper()
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		repo := r.repos["shop"]
		commitFile(t, repo, "login.go", "one\ntwo\nthree\n")
		lead, coder := r.leadAndCoder(t)
		return r, r.toolsFor(t, lead.Token), coder, repo
	}
	of := func(coder teamMember, more map[string]any) map[string]any {
		input := map[string]any{"worktree_id": coder.WorktreeID}
		for name, value := range more {
			input[name] = value
		}
		return input
	}

	t.Run("Reviewing a worktree", func(t *testing.T) {
		_, tools, coder, _ := work(t)
		commitFile(t, coder.Directory, "login.go", "one\n2\nthree\n")
		chWriteFile(t, coder.Directory, "logout.go", "a\nb\n")
		chWriteFile(t, coder.Directory, "session.go", "a\nb\nc\n")

		answer := ask[changeAnswer](t, tools, "cajex_diff_worktree", of(coder, nil))

		assert.ElementsMatch(t, []changedFile{
			{Path: "login.go", AddedLines: 1, RemovedLines: 1}, {Path: "logout.go", AddedLines: 2}, {Path: "session.go", AddedLines: 3},
		}, answer.Files)
	})

	t.Run("Reading one file's changes", func(t *testing.T) {
		_, tools, coder, _ := work(t)
		chWriteFile(t, coder.Directory, "login.go", "one\n2\nthree\n")

		answer := ask[changeAnswer](t, tools, "cajex_diff_worktree", of(coder, map[string]any{"path": "login.go"}))

		assert.Equal(t, "login.go", answer.Path)
		lines := strings.Split(answer.Diff, "\n")
		assert.Contains(t, lines, "-two")
		assert.Contains(t, lines, "+2")
		assert.False(t, answer.Withheld)
	})

	t.Run("A Large File is shown only when asked for", func(t *testing.T) {
		_, tools, coder, _ := work(t)
		chWriteFile(t, coder.Directory, "data.txt", strings.Repeat("row\n", 5000)+"last row\n")

		held := ask[changeAnswer](t, tools, "cajex_diff_worktree", of(coder, map[string]any{"path": "data.txt"}))
		accepted := ask[changeAnswer](t, tools, "cajex_diff_worktree", of(coder, map[string]any{"path": "data.txt", "include_large": true}))

		assert.True(t, held.Large)
		assert.True(t, held.Withheld)
		assert.Empty(t, held.Diff)
		assert.True(t, accepted.Large)
		assert.Contains(t, strings.Split(accepted.Diff, "\n"), "+last row")
	})

	t.Run("Merging into the main line", func(t *testing.T) {
		_, tools, coder, repo := work(t)
		commitFile(t, coder.Directory, "logout.go", "a\n")
		commitFile(t, coder.Directory, "session.go", "b\n")
		before := gitOutput(t, repo, "rev-parse", "main")

		answer := ask[mergeAnswer](t, tools, "cajex_merge_worktree", of(coder, nil))

		assert.Equal(t, "merged", answer.Outcome)
		assert.Equal(t, "main", answer.BaseBranch)
		assert.Equal(t, gitOutput(t, repo, "rev-parse", "main"), answer.MergedCommit)
		assert.Equal(t, "1", gitOutput(t, repo, "rev-list", "--count", before+"..main"), "the main line gains one Merged Change")
		assert.Contains(t, gitOutput(t, repo, "ls-tree", "--name-only", "main"), "session.go")
	})

	t.Run("The work conflicts", func(t *testing.T) {
		_, tools, coder, repo := work(t)
		commitFile(t, coder.Directory, "login.go", "one\ncoder\nthree\n")
		commitFile(t, repo, "login.go", "one\nmain\nthree\n")
		before := gitOutput(t, repo, "rev-parse", "main")

		answer := ask[mergeAnswer](t, tools, "cajex_merge_worktree", of(coder, nil))

		assert.Equal(t, "conflict", answer.Outcome)
		assert.Equal(t, []string{"login.go"}, answer.ConflictingPaths)
		assert.Equal(t, before, gitOutput(t, repo, "rev-parse", "main"))
	})

	t.Run("Merging with uncommitted changes", func(t *testing.T) {
		_, tools, coder, repo := work(t)
		chWriteFile(t, coder.Directory, "login.go", "one\n2\nthree\n")
		before := gitOutput(t, repo, "rev-parse", "main")

		requireToolRefused(t, tools, "cajex_merge_worktree", of(coder, nil), "worktree has uncommitted changes")

		assert.Equal(t, before, gitOutput(t, repo, "rev-parse", "main"))
	})

	type removeAnswer struct {
		Removed bool `json:"removed"`
	}

	t.Run("Removing a clean worktree", func(t *testing.T) {
		r, tools, coder, _ := work(t)
		r.endByItself(t, coder)
		approved := approveNextRemoval(t, r.daemon)

		assert.True(t, ask[removeAnswer](t, tools, "cajex_remove_worktree", of(coder, nil)).Removed)

		require.NoError(t, <-approved)
		assert.NoDirExists(t, coder.Directory)
	})

	t.Run("Removing would lose work, unless the loss is accepted", func(t *testing.T) {
		r, tools, coder, _ := work(t)
		chWriteFile(t, coder.Directory, "b.go", "b\n")
		chWriteFile(t, coder.Directory, "a.go", "a\n")
		r.endByItself(t, coder)

		requireToolRefused(t, tools, "cajex_remove_worktree", of(coder, nil), "worktree has uncommitted changes: a.go, b.go")
		assert.FileExists(t, filepath.Join(coder.Directory, "a.go"))

		approved := approveNextRemoval(t, r.daemon)
		assert.True(t, ask[removeAnswer](t, tools, "cajex_remove_worktree", of(coder, map[string]any{"discard_uncommitted": true})).Removed)
		require.NoError(t, <-approved)
		assert.NoDirExists(t, coder.Directory)
	})

	t.Run("An agent still works there", func(t *testing.T) {
		_, tools, coder, _ := work(t)

		requireToolRefused(t, tools, "cajex_remove_worktree", of(coder, map[string]any{"discard_uncommitted": true}),
			"worktree is in use by an agent: coder")

		assert.DirExists(t, coder.Directory)
	})

	// Removing is not among them: an agent may ask for any worktree of its Project (worktree_removal_approval_test.go).
	for _, action := range []struct {
		name, tool string
		more       map[string]any
	}{
		{"reviews", "cajex_diff_worktree", nil},
		{"reads a file of", "cajex_diff_worktree", map[string]any{"path": "a.go"}},
		{"marks a file viewed in", "cajex_mark_viewed", map[string]any{"path": "a.go"}},
		{"merges", "cajex_merge_worktree", nil},
	} {
		t.Run("Refused when lead "+action.name+" a worktree outside its Agent Subtree", func(t *testing.T) {
			t.Parallel()
			r := newTeamRig(t, teamOptions{})
			lead, other := r.root(t, "shop", "lead", "work"), r.outsider(t, "")
			commitFile(t, other.Directory, "a.go", "a\n")
			before := gitOutput(t, r.repos["shop"], "rev-parse", "main")

			requireToolRefused(t, r.toolsFor(t, lead.Token), action.tool, of(other, action.more), teamOutside)

			assert.DirExists(t, other.Directory)
			assert.Equal(t, before, gitOutput(t, r.repos["shop"], "rev-parse", "main"))
		})
	}
}

func TestAgentTeam_US09_SeeBoardsAndCloseItsOwn(t *testing.T) {
	t.Parallel()

	type closeAnswer struct {
		Name            string   `json:"name"`
		StoppedAgentIDs []string `json:"stopped_agent_ids"`
	}

	t.Run("Listing the Boards", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "login")
		r.bdOpen(t, r.ids["shop"], "search")

		answer := ask[struct {
			Boards []struct {
				Name     string `json:"name"`
				OpenedAt string `json:"opened_at"`
			} `json:"boards"`
		}](t, r.toolsFor(t, lead.Token), "cajex_list_boards", nil)

		names := []string{}
		for _, board := range answer.Boards {
			names = append(names, board.Name)
			assert.NotEmpty(t, board.OpenedAt)
		}
		assert.ElementsMatch(t, []string{"login", "search"}, names)
	})

	t.Run("Closing its team's Board", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "work")
		coder := r.mate(t, lead, "coder", "work", "login")
		tester := r.mate(t, coder, "tester", "work", "")

		answer := ask[closeAnswer](t, r.toolsFor(t, lead.Token), "cajex_close_board", map[string]any{"name": "login"})

		assert.Equal(t, "login", answer.Name)
		assert.ElementsMatch(t, []string{coder.ID, tester.ID}, answer.StoppedAgentIDs)
		assert.Equal(t, []string{"work"}, r.bdBoards(t, r.ids["shop"]))
		r.requireEnded(t, coder, tester)
		r.requireStillRunning(t, lead)
	})

	t.Run("Closing the Board it is on", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "login")
		coder := r.mate(t, lead, "coder", "work", "")

		answer := ask[closeAnswer](t, r.toolsFor(t, lead.Token), "cajex_close_board", map[string]any{"name": "login"})

		assert.Equal(t, "login", answer.Name)
		assert.Contains(t, answer.StoppedAgentIDs, coder.ID)
		assert.Empty(t, r.bdBoards(t, r.ids["shop"]))
		leadEnded := r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED).GetExitedAtUnixMilli()
		r.requireEnded(t, coder)
		assert.GreaterOrEqual(t, leadEnded, r.get(t, coder.ID).GetExitedAtUnixMilli(), "lead ends last")
	})

	for situation, bring := range map[string]func(t *testing.T, r *teamRig) []teamMember{
		"holds other": func(t *testing.T, r *teamRig) []teamMember { return []teamMember{r.outsider(t, "search")} },
		"has never held an agent": func(t *testing.T, r *teamRig) []teamMember {
			r.bdOpen(t, r.ids["shop"], "search")
			return nil
		},
	} {
		t.Run("A Board it may not close: it "+situation, func(t *testing.T) {
			t.Parallel()
			r := newTeamRig(t, teamOptions{})
			lead := r.root(t, "shop", "lead", "work")
			on := bring(t, r)

			requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_close_board", map[string]any{"name": "search"}, teamOutside)

			assert.Contains(t, r.bdBoards(t, r.ids["shop"]), "search")
			r.requireStillRunning(t, on...)
		})
	}
}

// everyAgentTool is each Agent Tool with an input it accepts for agent and worktree ids.
func everyAgentTool(agentID, worktreeID string) map[string]map[string]any {
	return map[string]map[string]any{
		"cajex_spawn_agent":     {"name": "late", "role": "coder", "task_prompt": "work"},
		"cajex_list_agents":     {},
		"cajex_send_message":    {"target_agent_id": agentID, "body": "hello"},
		"cajex_read_inbox":      {},
		"cajex_report_result":   {"summary": "done"},
		"cajex_list_programs":   {},
		"cajex_get_agent":       {"agent_id": agentID},
		"cajex_stop_agent":      {"agent_id": agentID},
		"cajex_type_to_agent":   {"agent_id": agentID, "text": "continue"},
		"cajex_diff_worktree":   {"worktree_id": worktreeID},
		"cajex_mark_viewed":     {"worktree_id": worktreeID, "path": "a.go"},
		"cajex_merge_worktree":  {"worktree_id": worktreeID},
		"cajex_remove_worktree": {"worktree_id": worktreeID},
		"cajex_list_boards":     {},
		"cajex_close_board":     {"name": "work"},
	}
}

func TestAgentTeam_US10_DeveloperActionsStayWithTheDeveloper(t *testing.T) {
	t.Parallel()
	offered := []string{}
	for tool := range everyAgentTool("", "") {
		offered = append(offered, tool)
	}

	// These tools and no other: none to freeze or thaw a Project, start or stop the Daemon, register or unregister a
	// Project, pair or revoke a device, turn remote access on or off, or clear a Rate-limit Warning.
	t.Run("No such Agent Tool", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "work")

		assert.ElementsMatch(t, offered, r.toolsFor(t, lead.Token).offered)
	})

	t.Run("A program run without an Agent Token", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})

		assert.Empty(t, r.toolsFor(t, "").offered)
	})
}

func TestAgentTeam_TheDaemonCannotBeReached(t *testing.T) {
	t.Parallel()
	r := newTeamRig(t, teamOptions{})
	lead, coder := r.leadAndCoder(t)
	tools := r.toolsFor(t, lead.Token)
	require.Equal(t, 0, r.daemon.Stop(t))

	for tool, input := range everyAgentTool(coder.ID, coder.WorktreeID) {
		t.Run(tool, func(t *testing.T) {
			result := tools.call(t, tool, input)

			assert.True(t, result.IsError)
			assert.Contains(t, bdToolText(result), "cannot reach the cajex daemon")
		})
	}
}

func TestAgentTeam_TheCommandLineOffersTheSame(t *testing.T) {
	t.Parallel()
	command := func(t *testing.T, r *teamRig, caller teamMember, args ...string) CLIResult {
		t.Helper()
		return runCLIWithin(t, teamToolWait, agentEnv(r.daemon, caller.Token), args...)
	}

	t.Run("Looking at the Agent Programs", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "work")

		shown := command(t, r, lead, "orchestrator", "programs", "--fresh")

		require.Equal(t, 0, shown.ExitCode, shown.Stderr)
		assert.Contains(t, shown.Stdout, "gemini-4-neon-high")
		assert.Contains(t, shown.Stdout, "22%")
	})

	t.Run("Looking at one agent", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		coder.settle(t, "shall I go on?")

		shown := command(t, r, lead, "orchestrator", "look", coder.ID, "--lines", "5")

		require.Equal(t, 0, shown.ExitCode, shown.Stderr)
		assert.Contains(t, shown.Stdout, "add the login page")
		assert.Contains(t, shown.Stdout, "shall I go on?")
	})

	t.Run("Typing", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)

		typed := command(t, r, lead, "orchestrator", "type", coder.ID, "continue")
		itself := command(t, r, lead, "orchestrator", "type", lead.ID, "continue")

		require.Equal(t, 0, typed.ExitCode, typed.Stderr)
		pollUntil(t, agentWait, "coder to receive the text and Enter", func() bool { return coder.typed(t) == "continue\r" })
		assert.NotEqual(t, 0, itself.ExitCode)
		assert.Contains(t, itself.Stderr, "an agent cannot type to itself")
	})

	t.Run("Stopping an agent and everyone below it", func(t *testing.T) {
		t.Parallel()
		r, _, lead, coder, tester := team(t)

		stopped := command(t, r, lead, "agent", "stop", "--with-team", coder.ID)

		require.Equal(t, 0, stopped.ExitCode, stopped.Stderr)
		r.requireEnded(t, coder, tester)
	})
}
