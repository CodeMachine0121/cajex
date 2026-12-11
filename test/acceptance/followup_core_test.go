//go:build acceptance

package acceptance

// Acceptance tests of the core follow-ups (.sdd/2026-12-10-followup-core/PRD.md, US-01 .. US-03).
//
// US-01 restarts a real Daemon on the same Cajex Home and file record store; its shells are /bin/sh in throwaway git
// repositories. US-02 and US-03 use the fake `claude` of orchestrator_test.go, which records its arguments; US-03 points
// the Daemon at a Claude Code config folder of the test's own through CLAUDE_CONFIG_DIR.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

// ---- US-01 rig: a Daemon that can be restarted on the same home and record store -------------------------------

type fcShellRig struct {
	home      string
	daemon    *Daemon
	projects  projectv1connect.ProjectServiceClient
	shells    shellv1connect.ShellServiceClient
	worktrees worktreev1connect.WorktreeServiceClient
	repos     map[string]string
	ids       map[string]string
}

func newFcShellRig(t *testing.T) *fcShellRig {
	t.Helper()
	r := &fcShellRig{home: NewTempHome(t), repos: map[string]string{}, ids: map[string]string{}}
	r.start(t)
	return r
}

// start starts the Daemon on the rig's home with its records in a file there.
func (r *fcShellRig) start(t *testing.T) {
	t.Helper()
	r.daemon = StartDaemon(t, WithHome(r.home), WithFileDatabase(), WithEnv("SHELL=/bin/sh"))
	r.projects = NewClient(r.daemon, projectv1connect.NewProjectServiceClient)
	r.shells = NewClient(r.daemon, shellv1connect.NewShellServiceClient)
	r.worktrees = NewClient(r.daemon, worktreev1connect.NewWorktreeServiceClient)
}

// restart stops the Daemon the normal way and starts it again.
func (r *fcShellRig) restart(t *testing.T) {
	t.Helper()
	r.daemon.Stop(t)
	r.start(t)
}

// project registers a repository called name and opens it.
func (r *fcShellRig) project(t *testing.T, name string) {
	t.Helper()
	repo := newNamedRepo(t, name)
	registered := mustRegister(t, r.projects, repo, nil)
	r.repos[name] = repo
	r.ids[name] = registered.GetProjectId()
	r.open(t, name)
}

func (r *fcShellRig) open(t *testing.T, name string) {
	t.Helper()
	_, err := openProject(r.projects, r.ids[name])
	require.NoError(t, err)
}

// worktree cuts a worktree of the project owned by owner.
func (r *fcShellRig) worktree(t *testing.T, project, owner string) *worktreev1.Worktree {
	t.Helper()
	res, err := r.worktrees.CreateWorktree(agentCtx(), connect.NewRequest(&worktreev1.CreateWorktreeRequest{
		RepositoryPath: r.repos[project], OwnerName: owner,
	}))
	require.NoError(t, err)
	return res.Msg.Worktree
}

func (r *fcShellRig) tryOpenShell(project, worktreeID string) (*shellv1.Shell, error) {
	res, err := r.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
		ProjectId: r.ids[project], WorktreeId: worktreeID, Size: &shellv1.ShellSize{Columns: 120, Rows: 40},
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg.Shell, nil
}

// openShell opens a Terminal of the project in the project folder (empty worktreeID) or in a worktree; its shell is
// killed after the test even if the Daemon died without ending it.
func (r *fcShellRig) openShell(t *testing.T, project, worktreeID string) *shellv1.Shell {
	t.Helper()
	shell, err := r.tryOpenShell(project, worktreeID)
	require.NoError(t, err)
	r.shellPid(t, shell.ShellId)
	return shell
}

func (r *fcShellRig) listShells(t *testing.T, projectID string) []*shellv1.Shell {
	t.Helper()
	res, err := r.shells.ListShells(agentCtx(), connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: projectID}))
	require.NoError(t, err)
	return res.Msg.Shells
}

func (r *fcShellRig) closeShell(t *testing.T, shellID string) {
	t.Helper()
	_, err := r.shells.CloseShell(agentCtx(), connect.NewRequest(&shellv1.CloseShellRequest{ShellId: shellID}))
	require.NoError(t, err)
}

func (r *fcShellRig) input(t *testing.T, shellID, text string) {
	t.Helper()
	_, err := r.shells.SendShellInput(agentCtx(), connect.NewRequest(&shellv1.SendShellInputRequest{ShellId: shellID, Data: []byte(text)}))
	require.NoError(t, err)
}

// shellPid makes the shell write its own pid into a file and returns it (killed on cleanup).
func (r *fcShellRig) shellPid(t *testing.T, shellID string) int {
	t.Helper()
	file := filepath.Join(NewTempHome(t), "pid")
	r.input(t, shellID, "echo $$ > "+file+"\n")
	return waitPidFile(t, file)
}

// shellFolder makes the shell write the folder it works in (symlinks resolved) and returns it.
func (r *fcShellRig) shellFolder(t *testing.T, shellID string) string {
	t.Helper()
	file := filepath.Join(NewTempHome(t), "pwd")
	r.input(t, shellID, "pwd -P > "+file+"\n")
	folder := ""
	pollUntil(t, wsShowsWithin, "the shell to record its folder", func() bool {
		content, err := os.ReadFile(file)
		folder = strings.TrimSpace(string(content))
		return err == nil && folder != ""
	})
	return folder
}

func (r *fcShellRig) waitShellExited(t *testing.T, project, shellID string) {
	t.Helper()
	pollUntil(t, agentWait, "the shell "+shellID+" to have exited", func() bool {
		for _, s := range r.listShells(t, r.ids[project]) {
			if s.ShellId == shellID {
				return s.Status == shellv1.ShellStatus_SHELL_STATUS_EXITED
			}
		}
		return false
	})
}

func shellNames(shells []*shellv1.Shell) []string {
	names := make([]string, 0, len(shells))
	for _, s := range shells {
		names = append(names, s.Name)
	}
	return names
}

// shellStream collects what a shell prints from the moment it is attached.
type shellStream struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *shellStream) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

func (r *fcShellRig) stream(t *testing.T, shellID string) *shellStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	stream, err := r.shells.StreamShellOutput(ctx, connect.NewRequest(&shellv1.StreamShellOutputRequest{ShellId: shellID}))
	require.NoError(t, err)
	collected := &shellStream{}
	go func() {
		for stream.Receive() {
			collected.mu.Lock()
			collected.buf.Write(stream.Msg().Data)
			collected.mu.Unlock()
		}
	}()
	return collected
}

// requireRunningShells checks the project lists exactly the named Terminals, in order, all running.
func requireRunningShells(t *testing.T, shells []*shellv1.Shell, names ...string) {
	t.Helper()
	require.Equal(t, names, shellNames(shells))
	for _, s := range shells {
		assert.Equal(t, shellv1.ShellStatus_SHELL_STATUS_RUNNING, s.Status, "terminal %q", s.Name)
	}
}

// ---- US-01 -------------------------------------------------------------------------------------

func TestFollowupCore_US01_TerminalsComeBack(t *testing.T) {
	t.Run("Terminals left open come back when the Project is next opened", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		worktree := r.worktree(t, "shop", "auth-worker")
		main := r.openShell(t, "shop", "")
		worker := r.openShell(t, "shop", worktree.WorktreeId)
		requireRunningShells(t, r.listShells(t, r.ids["shop"]), "main", "auth-worker")
		before := r.stream(t, main.ShellId)
		r.input(t, main.ShellId, "echo OLD$((1+2))OUTPUT\n")
		r.input(t, worker.ShellId, "echo OLD$((1+2))OUTPUT\n")
		pollUntil(t, wsShowsWithin, "the old output", func() bool { return strings.Contains(before.String(), "OLD3OUTPUT") })

		r.restart(t)
		r.open(t, "shop")

		shells := r.listShells(t, r.ids["shop"])
		requireRunningShells(t, shells, "main", "auth-worker")
		assert.Equal(t, main.ShellId, shells[0].ShellId, "main keeps its identity")
		assert.Equal(t, worker.ShellId, shells[1].ShellId, "auth-worker keeps its identity")
		assert.Equal(t, "", shells[0].WorktreeId)
		assert.Equal(t, worktree.WorktreeId, shells[1].WorktreeId)
		assert.Equal(t, realPath(t, r.repos["shop"]), r.shellFolder(t, shells[0].ShellId))
		assert.Equal(t, realPath(t, worktree.CheckoutPath), r.shellFolder(t, shells[1].ShellId))
		for _, s := range shells {
			out := r.stream(t, s.ShellId)
			r.input(t, s.ShellId, "echo NEW$((4+5))OUTPUT\n")
			pollUntil(t, wsShowsWithin, "the new output of "+s.Name, func() bool { return strings.Contains(out.String(), "NEW9OUTPUT") })
			assert.NotContains(t, out.String(), "OLD3OUTPUT", "%s shows output from before the restart", s.Name)
		}
	})

	t.Run("Numbered Terminals keep their names", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")
		r.openShell(t, "shop", "")
		require.Equal(t, []string{"main", "main (2)"}, shellNames(r.listShells(t, r.ids["shop"])))

		r.restart(t)
		r.open(t, "shop")

		assert.Equal(t, []string{"main", "main (2)"}, shellNames(r.listShells(t, r.ids["shop"])))
	})

	t.Run("Nothing comes back before the Project is opened", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")

		r.restart(t)

		assert.False(t, getProject(t, r.projects, r.ids["shop"]).GetOpen(), "shop should be closed")
		res, err := r.shells.ListShells(agentCtx(), connect.NewRequest(&shellv1.ListShellsRequest{ProjectId: r.ids["shop"]}))
		if err == nil { // a closed Project may also refuse the listing: either way it has no Terminals
			assert.Empty(t, res.Msg.Shells)
		}
		_, err = r.tryOpenShell("shop", "")
		requireRefused(t, err, connect.CodeFailedPrecondition, "project is not open")
	})

	t.Run("Terminals come back after the Daemon ended unexpectedly", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")

		r.daemon.Kill(t)
		r.start(t)
		r.open(t, "shop")

		requireRunningShells(t, r.listShells(t, r.ids["shop"]), "main")
	})

	t.Run("A restored Terminal comes back again after another restart", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		r.restart(t)
		r.open(t, "shop")
		requireRunningShells(t, r.listShells(t, r.ids["shop"]), "main")

		r.restart(t)
		r.open(t, "shop")

		shells := r.listShells(t, r.ids["shop"])
		requireRunningShells(t, shells, "main")
		assert.Equal(t, main.ShellId, shells[0].ShellId)
	})

	t.Run("A closed tab does not come back", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")
		second := r.openShell(t, "shop", "")
		require.Equal(t, "main (2)", second.Name)
		r.closeShell(t, second.ShellId)

		r.restart(t)
		r.open(t, "shop")

		assert.Equal(t, []string{"main"}, shellNames(r.listShells(t, r.ids["shop"])))
	})

	t.Run("A Terminal whose shell ended by itself does not come back", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		main := r.openShell(t, "shop", "")
		r.input(t, main.ShellId, "exit\n")
		r.waitShellExited(t, "shop", main.ShellId)

		r.restart(t)
		r.open(t, "shop")

		assert.Empty(t, r.listShells(t, r.ids["shop"]))
	})

	t.Run("Terminals of a closed Project do not come back", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")
		_, err := closeProject(r.projects, r.ids["shop"])
		require.NoError(t, err)

		r.restart(t)
		r.open(t, "shop")

		assert.Empty(t, r.listShells(t, r.ids["shop"]))
	})

	t.Run("A Terminal whose worktree is gone is forgotten", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		worktree := r.worktree(t, "shop", "auth-worker")
		r.openShell(t, "shop", "")
		r.openShell(t, "shop", worktree.WorktreeId)
		require.Equal(t, []string{"main", "auth-worker"}, shellNames(r.listShells(t, r.ids["shop"])))
		r.daemon.Stop(t)
		gitOutput(t, r.repos["shop"], "worktree", "remove", "--force", worktree.CheckoutPath)
		require.NoDirExists(t, worktree.CheckoutPath)

		r.start(t)
		r.open(t, "shop")

		requireRunningShells(t, r.listShells(t, r.ids["shop"]), "main")

		_, err := closeProject(r.projects, r.ids["shop"])
		require.NoError(t, err)
		r.restart(t)
		r.open(t, "shop")
		assert.NotContains(t, shellNames(r.listShells(t, r.ids["shop"])), "auth-worker")
	})

	t.Run("Forgetting a Project forgets its Terminals", func(t *testing.T) {
		r := newFcShellRig(t)
		r.project(t, "shop")
		r.openShell(t, "shop", "")
		r.restart(t)

		require.NoError(t, unregisterProject(r.projects, r.ids["shop"]))
		registered := mustRegister(t, r.projects, r.repos["shop"], nil)
		r.ids["shop"] = registered.GetProjectId()
		r.open(t, "shop")

		assert.Empty(t, r.listShells(t, r.ids["shop"]))
	})
}

// ---- US-02 helpers -----------------------------------------------------------------------------

const fcModelNotAllowed = "model not allowed"

// fcModelsOf lists the models named in the arguments ("--model X" or "--model=X"), before the end of the options.
func fcModelsOf(arguments []string) []string {
	models := []string{}
	for i, argument := range arguments {
		if argument == "--" {
			break
		}
		if argument == "--model" && i+1 < len(arguments) {
			models = append(models, arguments[i+1])
		}
		if value, ok := strings.CutPrefix(argument, "--model="); ok {
			models = append(models, value)
		}
	}
	return models
}

// requireTaskLast checks the task is the last argument, right after the end of the options.
func requireTaskLast(t *testing.T, arguments []string, task string) {
	t.Helper()
	require.GreaterOrEqual(t, len(arguments), 2, "arguments: %v", arguments)
	assert.Equal(t, task, arguments[len(arguments)-1], "arguments: %v", arguments)
	assert.Equal(t, "--", arguments[len(arguments)-2], "arguments: %v", arguments)
}

// requireOption checks the option is given with the value before the end of the options.
func requireOption(t *testing.T, arguments []string, option, value string) {
	t.Helper()
	at := indexOf(arguments, option)
	require.GreaterOrEqual(t, at, 0, "arguments: %v", arguments)
	require.Less(t, at+1, len(arguments), "arguments: %v", arguments)
	assert.Equal(t, value, arguments[at+1], "arguments: %v", arguments)
	assert.Less(t, at, indexOf(arguments, "--"), "arguments: %v", arguments)
}

func teamAgentNamed(agents []*orchestratorv1.TeamAgent, name string) *orchestratorv1.TeamAgent {
	for _, a := range agents {
		if a.Name == name {
			return a
		}
	}
	return nil
}

// spawnWithModel spawns a Sub-agent through the agent tools with the given model and waits for its program to start.
func (g *guardRig) spawnWithModel(t *testing.T, caller agentHandle, name, model string) (*orchestratorv1.TeamAgent, []string) {
	t.Helper()
	team, err := g.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{Name: name, Role: "coder", TaskPrompt: "work", Model: model})
	require.NoError(t, err)
	return team, dumpedArguments(t, g.waitDump(t, team.WorkingDirectory))
}

// cliListModel is the last column (MODEL) of the agent's line in `cajex orchestrator list`.
func cliListModel(t *testing.T, env []string, agentID string) string {
	t.Helper()
	listed := RunCLI(t, env, "orchestrator", "list")
	require.Equal(t, 0, listed.ExitCode, "stderr: %s", listed.Stderr)
	for _, line := range strings.Split(listed.Stdout, "\n") {
		if strings.Contains(line, agentID) {
			fields := strings.Fields(line)
			return fields[len(fields)-1]
		}
	}
	t.Fatalf("agent %s not in the list:\n%s", agentID, listed.Stdout)
	return ""
}

// ---- US-02 -------------------------------------------------------------------------------------

func TestFollowupCore_US02_SubAgentModel(t *testing.T) {
	t.Run("An allowed model is used for the Sub-agent", func(t *testing.T) {
		g := newGuardRig(t, "--spawn-models", "opus,sonnet")
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		env := agentEnv(g.daemon, r1.Token)

		spawned := RunCLI(t, env, "orchestrator", "spawn", "--name", "reviewer", "--role", "reviewer", "--task", "review it", "--model", "sonnet")

		require.Equal(t, 0, spawned.ExitCode, "stderr: %s", spawned.Stderr)
		fields := strings.Split(strings.TrimSpace(spawned.Stdout), "\t")
		require.GreaterOrEqual(t, len(fields), 3, "stdout: %q", spawned.Stdout)
		reviewerID, folder := fields[0], fields[2]
		arguments := dumpedArguments(t, g.waitDump(t, folder))
		assert.Equal(t, []string{"sonnet"}, fcModelsOf(arguments), "arguments: %v", arguments)
		requireTaskLast(t, arguments, "review it")
		reviewer := teamAgentNamed(g.list(t, r1.Token), "reviewer")
		require.NotNil(t, reviewer)
		assert.Equal(t, reviewerID, reviewer.AgentId)
		assert.Equal(t, "sonnet", reviewer.Model)
		assert.Equal(t, "sonnet", cliListModel(t, env, reviewerID))
	})

	t.Run("A model not on the list is refused", func(t *testing.T) {
		cfg := newGuardConfig()
		cfg.env = []string{"CAJEX_SPAWN_MODELS=opus,sonnet"}
		g := cfg.start(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		_, err := g.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Role: "reviewer", TaskPrompt: "review", Model: "haiku"})

		requireRefused(t, err, connect.CodeInvalidArgument, fcModelNotAllowed)
		assert.Contains(t, err.Error(), "opus")
		assert.Contains(t, err.Error(), "sonnet")
		assert.Nil(t, teamAgentNamed(g.list(t, r1.Token), "reviewer"))
		requireNothingCreated(t, g.orchRig, g.repos["shop"], r1)
	})

	t.Run("No model may be chosen when the Developer allows none", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		_, err := g.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Role: "reviewer", TaskPrompt: "review", Model: "sonnet"})

		requireRefused(t, err, connect.CodeInvalidArgument, fcModelNotAllowed)
		assert.Contains(t, err.Error(), "no model may be chosen")
		assert.Nil(t, teamAgentNamed(g.list(t, r1.Token), "reviewer"))
		requireNothingCreated(t, g.orchRig, g.repos["shop"], r1)
	})

	for _, allowed := range []struct {
		scenario string
		flags    []string
	}{
		{"No model named, none allowed: unchanged spawn", nil},
		{"No model named, some allowed: unchanged spawn", []string{"--spawn-models", "opus"}},
	} {
		t.Run(allowed.scenario, func(t *testing.T) {
			cfg := newGuardConfig(allowed.flags...)
			cfg.env = []string{"CAJEX_SPAWN_ARGS=--permission-mode acceptEdits"}
			g := cfg.start(t)
			g.project(t, "shop")
			r1 := g.startRoot(t, "shop", "R1")

			coder, arguments := g.spawnWithModel(t, r1, "coder", "")

			assert.Empty(t, fcModelsOf(arguments), "arguments: %v", arguments)
			requireOption(t, arguments, "--permission-mode", "acceptEdits")
			requireTaskLast(t, arguments, "work")
			listed := teamAgentNamed(g.list(t, r1.Token), "coder")
			require.NotNil(t, listed)
			assert.Equal(t, "", listed.Model)
			assert.Equal(t, "-", cliListModel(t, agentEnv(g.daemon, r1.Token), coder.AgentId))
		})
	}

	t.Run("Blanks around the model are ignored", func(t *testing.T) {
		g := newGuardRig(t, "--spawn-models", "opus")
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		_, arguments := g.spawnWithModel(t, r1, "reviewer", " opus ")

		assert.Equal(t, []string{"opus"}, fcModelsOf(arguments), "arguments: %v", arguments)
		assert.Equal(t, "opus", teamAgentNamed(g.list(t, r1.Token), "reviewer").GetModel())
	})

	t.Run("A chosen model replaces the spawn options' model only", func(t *testing.T) {
		for _, options := range []string{"--model sonnet --permission-mode acceptEdits", "--model=sonnet --permission-mode acceptEdits"} {
			t.Run(options, func(t *testing.T) {
				cfg := newGuardConfig("--spawn-models", "opus")
				cfg.env = []string{"CAJEX_SPAWN_ARGS=" + options}
				g := cfg.start(t)
				g.project(t, "shop")
				r1 := g.startRoot(t, "shop", "R1")

				_, arguments := g.spawnWithModel(t, r1, "reviewer", "opus")

				assert.Equal(t, []string{"opus"}, fcModelsOf(arguments), "the model is named once; arguments: %v", arguments)
				assert.NotContains(t, arguments, "sonnet")
				requireOption(t, arguments, "--permission-mode", "acceptEdits")
				requireTaskLast(t, arguments, "work")
			})
		}
	})

	t.Run("The next spawn without a model uses the spawn options again", func(t *testing.T) {
		cfg := newGuardConfig("--spawn-models", "opus")
		cfg.env = []string{"CAJEX_SPAWN_ARGS=--model sonnet"}
		g := cfg.start(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		_, reviewerArguments := g.spawnWithModel(t, r1, "reviewer", "opus")
		require.Equal(t, []string{"opus"}, fcModelsOf(reviewerArguments))

		_, arguments := g.spawnWithModel(t, r1, "coder", "")

		assert.Equal(t, []string{"sonnet"}, fcModelsOf(arguments), "arguments: %v", arguments)
	})

	t.Run("The Daemon refuses an unusable allow-list", func(t *testing.T) {
		for _, start := range []struct {
			name string
			env  []string
			args []string
		}{
			{"start option", nil, []string{"--spawn-models=--dangerous"}},
			{"environment setting", []string{"CAJEX_SPAWN_MODELS=--dangerous"}, nil},
		} {
			t.Run(start.name, func(t *testing.T) {
				home := NewTempHome(t)
				StopDaemonOnCleanup(t, home, nil)
				args := append([]string{"daemon", "start", "--home", home, "--database", "file::memory:"}, start.args...)

				res := RunCLI(t, append([]string{"CLAUDE_CONFIG_DIR=" + NewTempHome(t)}, start.env...), args...)

				assert.NotEqual(t, 0, res.ExitCode)
				assert.Contains(t, res.Stderr, "--dangerous")
				assert.Contains(t, res.Stderr, "model")
			})
		}
	})
}

// ---- US-03 helpers -----------------------------------------------------------------------------

// fcTrustClaudeScript is the fake Claude Code of guardrails_test.go that also copies Claude Code's user config, as it
// is the moment the program starts, to "config-at-start".
var fcTrustClaudeScript = strings.Replace(guardClaudeScript, `touch "$d/ready"`,
	`if [ -f "$CLAUDE_CONFIG_DIR/.claude.json" ]; then cp "$CLAUDE_CONFIG_DIR/.claude.json" "$d/config-at-start"; fi`+"\n"+`touch "$d/ready"`, 1)

type fcTrustRig struct {
	*guardRig
	configDir string
}

func (r *fcTrustRig) configFile() string { return filepath.Join(r.configDir, ".claude.json") }
func (r *fcTrustRig) backupFile() string { return r.configFile() + ".cajex-backup" }

// newFcTrustRig starts a Daemon whose Claude Code config folder is a temp folder holding config (none when nil).
func newFcTrustRig(t *testing.T, config []byte, flags []string, env ...string) *fcTrustRig {
	t.Helper()
	configDir := NewTempHome(t)
	if config != nil {
		require.NoError(t, os.WriteFile(filepath.Join(configDir, ".claude.json"), config, 0o600))
	}
	cfg := newGuardConfig(flags...)
	cfg.binDir = NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(cfg.binDir, "claude"), []byte(fcTrustClaudeScript), 0o755))
	cfg.dump = NewTempHome(t)
	cfg.home = NewTempHome(t)
	cfg.env = append([]string{"CLAUDE_CONFIG_DIR=" + configDir}, env...)
	return &fcTrustRig{guardRig: cfg.start(t), configDir: configDir}
}

// fcConfig is a Claude Code user config with preferences and other folders; trusted folders get the trust mark.
func fcConfig(t *testing.T, trusted ...string) []byte {
	t.Helper()
	projects := map[string]any{
		"/elsewhere/other": map[string]any{"hasTrustDialogAccepted": true, "allowedTools": []string{"Bash(ls)"}},
		"/elsewhere/new":   map[string]any{"hasTrustDialogAccepted": false, "history": []string{"hello"}},
	}
	for _, folder := range trusted {
		projects[folder] = map[string]any{"hasTrustDialogAccepted": true}
	}
	content, err := json.MarshalIndent(map[string]any{
		"numStartups": 42, "theme": "dark", "userID": "abc", "projects": projects,
	}, "", "  ")
	require.NoError(t, err)
	return content
}

func readJSONObject(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var object map[string]any
	require.NoError(t, json.Unmarshal(content, &object), "content: %s", content)
	return object
}

func (r *fcTrustRig) readConfig(t *testing.T) []byte {
	t.Helper()
	content, err := os.ReadFile(r.configFile())
	require.NoError(t, err)
	return content
}

// requireConfigUnchanged checks the config file still holds exactly the given bytes and no copy was made.
func (r *fcTrustRig) requireConfigUnchanged(t *testing.T, original []byte) {
	t.Helper()
	assert.Equal(t, string(original), string(r.readConfig(t)), "Claude Code's settings changed")
	assert.NoFileExists(t, r.backupFile())
}

// rootIn starts a Claude Code Root Agent of the project in dir and waits for its program to start.
func (r *fcTrustRig) rootIn(t *testing.T, project, dir string) agentHandle {
	t.Helper()
	return r.startRootIn(t, project, "R1", dir)
}

func trusts(t *testing.T, config []byte, folder string) bool {
	t.Helper()
	projects, _ := readJSONObject(t, config)["projects"].(map[string]any)
	entry, _ := projects[folder].(map[string]any)
	accepted, _ := entry["hasTrustDialogAccepted"].(bool)
	return accepted
}

// ---- US-03 -------------------------------------------------------------------------------------

func TestFollowupCore_US03_FolderTrust(t *testing.T) {
	t.Run("A new folder is trusted before Claude Code starts in it", func(t *testing.T) {
		original := fcConfig(t)
		r := newFcTrustRig(t, original, nil)
		r.project(t, "blog")
		blog := realPath(t, r.repos["blog"])

		root := r.rootIn(t, "blog", r.repos["blog"])

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.waitStatus(t, root.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING).Status)
		after := r.readConfig(t)
		assert.True(t, trusts(t, after, blog), "blog should be trusted; config: %s", after)
		assert.True(t, trusts(t, []byte(readDumpFile(t, r.dumpDirOf(blog), "config-at-start")), blog),
			"blog should be trusted before Claude Code starts")
		backup, err := os.ReadFile(r.backupFile())
		require.NoError(t, err, "a copy of the settings should be kept")
		assert.Equal(t, string(original), string(backup))
		info, err := os.Stat(r.backupFile())
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the copy is the owner's only")
		info, err = os.Stat(r.configFile())
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "the settings stay the owner's only")

		want := readJSONObject(t, original)
		got := readJSONObject(t, after)
		gotProjects := got["projects"].(map[string]any)
		delete(gotProjects, blog)
		assert.Equal(t, want, got, "every other folder and preference is unchanged")
	})

	t.Run("A folder inside a trusted folder is left alone", func(t *testing.T) {
		r := newFcTrustRig(t, nil, nil)
		r.project(t, "shop")
		original := fcConfig(t, realPath(t, r.repos["shop"]))
		require.NoError(t, os.WriteFile(r.configFile(), original, 0o600))
		inside := filepath.Join(r.repos["shop"], "src")
		require.NoError(t, os.MkdirAll(inside, 0o755))

		r.rootIn(t, "shop", inside)

		r.requireConfigUnchanged(t, original)
	})

	t.Run("An already trusted folder is left alone", func(t *testing.T) {
		r := newFcTrustRig(t, nil, nil)
		r.project(t, "blog")
		original := fcConfig(t, realPath(t, r.repos["blog"]))
		require.NoError(t, os.WriteFile(r.configFile(), original, 0o600))

		r.rootIn(t, "blog", r.repos["blog"])

		r.requireConfigUnchanged(t, original)
	})

	t.Run("Missing settings stay missing", func(t *testing.T) {
		r := newFcTrustRig(t, nil, nil)
		r.project(t, "blog")

		root := r.rootIn(t, "blog", r.repos["blog"])

		r.waitStatus(t, root.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		assert.NoFileExists(t, r.configFile())
		assert.NoFileExists(t, r.backupFile())
	})

	t.Run("Unreadable settings are left alone", func(t *testing.T) {
		original := []byte(`{"projects": {"/elsewhere": {"hasTrustDialogAccepted": true}`)
		r := newFcTrustRig(t, original, nil)
		r.project(t, "blog")

		root := r.rootIn(t, "blog", r.repos["blog"])

		r.waitStatus(t, root.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.requireConfigUnchanged(t, original)
	})

	t.Run("The Developer turned the behaviour off", func(t *testing.T) {
		for _, start := range []struct {
			name  string
			flags []string
			env   []string
		}{
			{"start option", []string{"--claude-folder-trust", "off"}, nil},
			{"environment setting", nil, []string{"CAJEX_CLAUDE_FOLDER_TRUST=off"}},
		} {
			t.Run(start.name, func(t *testing.T) {
				original := fcConfig(t)
				r := newFcTrustRig(t, original, start.flags, start.env...)
				r.project(t, "blog")

				r.rootIn(t, "blog", r.repos["blog"])

				r.requireConfigUnchanged(t, original)
			})
		}
	})

	t.Run("Programs other than Claude Code are not affected", func(t *testing.T) {
		original := fcConfig(t)
		r := newFcTrustRig(t, original, nil)
		r.project(t, "blog")
		marker := filepath.Join(NewTempHome(t), "started")

		started := r.rig.start(t, shRequest(r.repos["blog"], r.ids["blog"], "touch "+marker+"; sleep 300"))

		pollUntil(t, agentWait, "the program to start", func() bool { _, err := os.Stat(marker); return err == nil })
		r.waitStatus(t, started.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.requireConfigUnchanged(t, original)
	})

	t.Run("Sub-agents are covered too", func(t *testing.T) {
		original := fcConfig(t)
		r := newFcTrustRig(t, original, nil)
		r.project(t, "blog")
		blog := realPath(t, r.repos["blog"])
		root := r.rootIn(t, "blog", NewTempHome(t))
		require.False(t, trusts(t, r.readConfig(t), blog), "the root agent's own folder is not blog")

		team, err := r.trySpawn(root.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "writer", Role: "coder", TaskPrompt: "write", Workspace: "project_folder",
		})
		require.NoError(t, err)
		dump := r.waitDump(t, team.WorkingDirectory)

		assert.Equal(t, blog, realPath(t, team.WorkingDirectory))
		assert.True(t, trusts(t, r.readConfig(t), blog), "blog should be trusted")
		assert.True(t, trusts(t, []byte(readDumpFile(t, dump, "config-at-start")), blog),
			"blog should be trusted before the Sub-agent starts")
	})
}
