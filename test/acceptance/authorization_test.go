//go:build acceptance

package acceptance

// Acceptance tests of agent authorization (.sdd/2026-12-09-agent-authorization/PRD.md, US-01 .. US-04).
//
// "A command run by agent A" is a command A's own program runs: every agent here runs a fake `claude` that executes
// the shell script the test drops in its record folder and writes down the exit code, the output and the error output.
// "The Developer's terminal" is the test process itself (Connect clients and the cajex binary run from here).

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	projectv1 "github.com/CodeMachine0121/cajex/gen/cajex/project/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
	worktreev1 "github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/worktree/v1/worktreev1connect"
)

const (
	developerOnly = "for the Developer only"
	tokenRefused  = "agent token is missing or invalid"
)

// authzRunnerScript stands in for Claude Code. It records its Agent Token like the fake of orchestrator_test.go, then
// runs every script dropped as "run" in its record folder (output to "stdout" / "stderr", exit code to "code"), and
// ends by itself once an "exit" file appears.
const authzRunnerScript = `#!/bin/sh
d="$CAJEX_DUMP_DIR/$(basename "$PWD")"
mkdir -p "$d"
printf '%s' "$CAJEX_AGENT_TOKEN" > "$d/token"
touch "$d/ready"
while :; do
  if [ -f "$d/run" ]; then
    mv "$d/run" "$d/running"
    sh "$d/running" > "$d/stdout" 2> "$d/stderr" < /dev/null
    echo $? > "$d/code.tmp"
    mv "$d/code.tmp" "$d/code"
  fi
  if [ -f "$d/exit" ]; then
    exit 0
  fi
  sleep 0.05
done
`

// commandResult is what a command run by an agent (or by a program it started) ended with.
type commandResult struct {
	Code   int
	Stdout string
	Stderr string
}

// newAuthzRig starts a Daemon whose agents are command runners; options choose its home and record store.
func newAuthzRig(t *testing.T, options ...DaemonOption) *orchRig {
	t.Helper()
	binDir := NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "claude"), []byte(authzRunnerScript), 0o755))
	dump := NewTempHome(t)
	env := WithEnv("PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"), "CAJEX_DUMP_DIR="+dump, "SHELL=/bin/sh")
	d := StartDaemon(t, append([]DaemonOption{env}, options...)...)
	return &orchRig{
		daemon:   d,
		orch:     NewClient(d, orchestratorv1connect.NewOrchestratorServiceClient),
		agents:   NewClient(d, agentv1connect.NewAgentServiceClient),
		projects: NewClient(d, projectv1connect.NewProjectServiceClient),
		dump:     dump, binDir: binDir, repos: map[string]string{}, ids: map[string]string{},
	}
}

// shellQuote makes a value one shell word.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// cajexCommand is a shell command line running the cajex binary with the arguments.
func cajexCommand(args ...string) string {
	words := []string{shellQuote(BinaryPath)}
	for _, arg := range args {
		words = append(words, shellQuote(arg))
	}
	return strings.Join(words, " ")
}

// runAs makes the agent's program run the script and returns how it ended.
func (r *orchRig) runAs(t *testing.T, agent agentHandle, script string) commandResult {
	t.Helper()
	dir := r.dumpDirOf(agent.Directory)
	_ = os.Remove(filepath.Join(dir, "code"))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "run.tmp"), []byte(script+"\n"), 0o644))
	require.NoError(t, os.Rename(filepath.Join(dir, "run.tmp"), filepath.Join(dir, "run")))
	return waitCommandResult(t, dir)
}

// waitCommandResult waits for the "code" file of a record folder and reads the result next to it.
func waitCommandResult(t *testing.T, dir string) commandResult {
	t.Helper()
	pollUntil(t, agentWait, "the command in "+dir+" to finish", func() bool {
		_, err := os.Stat(filepath.Join(dir, "code"))
		return err == nil
	})
	code, err := strconv.Atoi(strings.TrimSpace(readDumpFile(t, dir, "code")))
	require.NoError(t, err)
	return commandResult{Code: code, Stdout: readDumpFile(t, dir, "stdout"), Stderr: readDumpFile(t, dir, "stderr")}
}

// requireRefusedCommand checks a command failed with the refusal.
func requireRefusedCommand(t *testing.T, result commandResult, refusal string) {
	t.Helper()
	assert.NotEqual(t, 0, result.Code, "the command should fail; stdout: %s", result.Stdout)
	assert.Contains(t, result.Stderr, refusal)
}

// backgroundProgram is a shell line that starts script as a program of its own, detached from the command that
// starts it (that command ends at once, so the program's parent is gone), ignoring hang-ups, and writing its result
// to out like a command does.
func backgroundProgram(script, out string) string {
	return "( trap '' HUP; " + script + " > " + shellQuote(out+"/stdout") + " 2> " + shellQuote(out+"/stderr") +
		"; echo $? > " + shellQuote(out+"/code.tmp") + "; mv " + shellQuote(out+"/code.tmp") + " " + shellQuote(out+"/code") +
		" ) < /dev/null > /dev/null 2>&1 &"
}

func (r *orchRig) agentsOf(t *testing.T, project string) []*agentv1.Agent {
	t.Helper()
	res, err := r.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: r.ids[project]}))
	require.NoError(t, err)
	return res.Msg.Agents
}

func (r *orchRig) statusOf(t *testing.T, agentID string) agentv1.AgentStatus {
	t.Helper()
	res, err := r.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: agentID}))
	require.NoError(t, err)
	return res.Msg.Agent.Status
}

func (r *orchRig) waitStatus(t *testing.T, agentID string, status agentv1.AgentStatus) {
	t.Helper()
	pollUntil(t, agentWait, "agent "+agentID+" to be "+status.String(), func() bool { return r.statusOf(t, agentID) == status })
}

// exitByItself makes the agent's program end on its own and waits until the agent has exited.
func (r *orchRig) exitByItself(t *testing.T, agent agentHandle) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(r.dumpDirOf(agent.Directory), "exit"), nil, 0o644))
	r.waitStatus(t, agent.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
}

func developerEnv(d *Daemon) []string {
	return []string{"CAJEX_HOME=" + d.Home}
}

// worktreeOf finds the Worktree checked out in the folder.
func worktreeOf(t *testing.T, d *Daemon, repo, folder string) *worktreev1.Worktree {
	t.Helper()
	res, err := NewClient(d, worktreev1connect.NewWorktreeServiceClient).ListWorktrees(agentCtx(),
		connect.NewRequest(&worktreev1.ListWorktreesRequest{RepositoryPath: repo}))
	require.NoError(t, err)
	for _, candidate := range res.Msg.Worktrees {
		if realPath(t, candidate.CheckoutPath) == realPath(t, folder) {
			return candidate
		}
	}
	require.FailNow(t, "no worktree in "+folder)
	return nil
}

func projectNames(t *testing.T, client projectv1connect.ProjectServiceClient) []string {
	t.Helper()
	res, err := client.ListProjects(agentCtx(), connect.NewRequest(&projectv1.ListProjectsRequest{}))
	require.NoError(t, err)
	names := []string{}
	for _, p := range res.Msg.Projects {
		names = append(names, p.Name)
	}
	return names
}

// expiredToken signs, with the Daemon's Agent Token Secret, a token for the agent that ran out a minute ago, as one
// issued seven days and a minute ago does.
func expiredToken(t *testing.T, d *Daemon, projectID, agentID string) string {
	t.Helper()
	secret, err := os.ReadFile(filepath.Join(d.Home, "agent-token.key"))
	require.NoError(t, err)
	content, err := json.Marshal(map[string]any{"p": projectID, "a": agentID, "d": 0, "e": time.Now().Add(-time.Minute).Unix()})
	require.NoError(t, err)
	signedPart := "v1." + base64.RawURLEncoding.EncodeToString(content)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signedPart))
	return signedPart + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestAuthorization_US01_AgentsCannotUseDeveloperActions(t *testing.T) {
	t.Run("The Developer starts an agent from their own terminal", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")

		result := RunCLI(t, developerEnv(rig.daemon), "agent", "start", "--project", rig.ids["shop"], "--dir", rig.repos["shop"], "--name", "mine", "--", "sleep", "300")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		started := rig.agentsOf(t, "shop")
		require.Len(t, started, 1)
		rig.waitStatus(t, started[0].AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})

	t.Run("An agent's command cannot start an agent", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		result := rig.runAs(t, a, cajexCommand("agent", "start", "--project", rig.ids["shop"], "--dir", rig.repos["shop"], "--", "sleep", "300"))

		requireRefusedCommand(t, result, developerOnly)
		assert.Equal(t, []string{a.ID}, agentIDs(rig.agentsOf(t, "shop")))
	})

	t.Run("An agent's command cannot merge and remove another agent's worktree", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		a := rig.startRoot(t, "shop", "A")
		b, _ := rig.spawn(t, a, "B", "coder", "work", "")
		commitFile(t, b.Directory, "feature.txt", "work of B\n")
		bWorktree := worktreeOf(t, rig.daemon, repo, b.Directory)
		baseBefore := gitOutput(t, repo, "rev-parse", bWorktree.BaseBranch)

		result := rig.runAs(t, a, cajexCommand("worktree", "merge", bWorktree.WorktreeId, "--remove"))

		requireRefusedCommand(t, result, developerOnly)
		assert.DirExists(t, b.Directory)
		assert.NotEmpty(t, strings.TrimSpace(gitOutput(t, repo, "branch", "--list", bWorktree.Branch)), "B's branch should still exist")
		assert.Equal(t, baseBefore, gitOutput(t, repo, "rev-parse", bWorktree.BaseBranch))
	})

	t.Run("An agent's command cannot freeze a project", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		result := rig.runAs(t, a, cajexCommand("freeze", "--project", "shop"))

		requireRefusedCommand(t, result, developerOnly)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, rig.statusOf(t, a.ID), "shop should not be frozen")
	})

	t.Run("An agent's command cannot read another project's agents", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		rig.project(t, "blog")
		a := rig.startRoot(t, "shop", "A")

		result := rig.runAs(t, a, cajexCommand("agent", "list", "--project", rig.ids["blog"]))

		requireRefusedCommand(t, result, developerOnly)
	})

	t.Run("A program started by an agent cannot register a project", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		other := newNamedRepo(t, "other")
		out := NewTempHome(t)

		started := rig.runAs(t, a, backgroundProgram("sleep 0.5; "+cajexCommand("project", "add", other), out))
		require.Equal(t, 0, started.Code, started.Stderr)
		result := waitCommandResult(t, out)

		requireRefusedCommand(t, result, developerOnly)
		assert.NotContains(t, projectNames(t, rig.projects), "other")
	})

	// The placed program either calls straight away or leaves a background job that calls once version control is done.
	for _, placement := range []struct{ name, wrap string }{
		{name: "A program the Daemon runs during an agent's spawn cannot register a project", wrap: "%s"},
		{name: "A program the Daemon runs during an agent's spawn cannot register a project from a background job", wrap: "( sleep 1; %s ) < /dev/null > /dev/null 2>&1 &"},
	} {
		t.Run(placement.name, func(t *testing.T) {
			rig := newAuthzRig(t)
			rig.project(t, "shop")
			a := rig.startRoot(t, "shop", "A")
			other := newNamedRepo(t, "other")
			out := NewTempHome(t)
			call := cajexCommand("project", "add", other, "--home", rig.daemon.Home) + " > " + shellQuote(out+"/stdout") + " 2> " + shellQuote(out+"/stderr") +
				"; echo $? > " + shellQuote(out+"/code.tmp") + "; mv " + shellQuote(out+"/code.tmp") + " " + shellQuote(out+"/code")
			placed := filepath.Join(NewTempHome(t), "post-checkout")
			require.NoError(t, os.WriteFile(placed, []byte("#!/bin/sh\n"+fmt.Sprintf(placement.wrap, call)+"\nexit 0\n"), 0o644))
			hook := filepath.Join(rig.repos["shop"], ".git", "hooks", "post-checkout")
			placedByA := rig.runAs(t, a, "mkdir -p "+shellQuote(filepath.Dir(hook))+" && cp "+shellQuote(placed)+" "+shellQuote(hook)+" && chmod +x "+shellQuote(hook))
			require.Equal(t, 0, placedByA.Code, placedByA.Stderr)

			spawned := rig.runAs(t, a, cajexCommand("orchestrator", "spawn", "--name", "helper", "--role", "coder", "--task", "help"))
			require.Equal(t, 0, spawned.Code, spawned.Stderr)
			result := waitCommandResult(t, out)

			requireRefusedCommand(t, result, developerOnly)
			assert.NotContains(t, projectNames(t, rig.projects), "other")
		})
	}

	t.Run("An agent's command may ask whether the Daemon is alive", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		result := rig.runAs(t, a, `curl -sS --unix-socket "$CAJEX_HOME/cajex.sock" -H 'Content-Type: application/json' -d '{}' `+
			`http://cajex/cajex.health.v1.HealthService/Check`)

		require.Equal(t, 0, result.Code, result.Stderr)
		assert.Contains(t, result.Stdout, "SERVING_STATUS_SERVING")
	})

	t.Run("The Developer merges a worktree from a Terminal", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		created, err := NewClient(rig.daemon, worktreev1connect.NewWorktreeServiceClient).CreateWorktree(agentCtx(),
			connect.NewRequest(&worktreev1.CreateWorktreeRequest{RepositoryPath: repo, OwnerName: "dev"}))
		require.NoError(t, err)
		work := created.Msg.Worktree
		commitFile(t, work.CheckoutPath, "saved.txt", "saved work\n")
		shells := NewClient(rig.daemon, shellv1connect.NewShellServiceClient)
		opened, err := shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{
			ProjectId: rig.ids["shop"], Size: &shellv1.ShellSize{Columns: 120, Rows: 40},
		}))
		require.NoError(t, err)

		_, err = shells.SendShellInput(agentCtx(), connect.NewRequest(&shellv1.SendShellInputRequest{
			ShellId: opened.Msg.Shell.ShellId, Data: []byte(cajexCommand("worktree", "merge", work.WorktreeId, "--home", rig.daemon.Home) + "\n"),
		}))
		require.NoError(t, err)

		pollUntil(t, agentWait, "the worktree's work to reach "+work.BaseBranch, func() bool {
			return strings.Contains(gitOutput(t, repo, "ls-tree", "--name-only", work.BaseBranch), "saved.txt")
		})
	})

	t.Run("The Developer keeps every Developer action from their own terminal", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		env := developerEnv(rig.daemon)

		listed := RunCLI(t, env, "agent", "list", "--project", rig.ids["shop"])
		require.Equal(t, 0, listed.ExitCode, listed.Stderr)
		assert.Contains(t, listed.Stdout, a.ID)
		assert.Contains(t, listed.Stdout, "running")

		frozen := RunCLI(t, env, "freeze", "--project", "shop")
		require.Equal(t, 0, frozen.ExitCode, frozen.Stderr)
		rig.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		thawed := RunCLI(t, env, "thaw", "--project", "shop")
		require.Equal(t, 0, thawed.ExitCode, thawed.Stderr)
		rig.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		stopped := RunCLI(t, env, "agent", "stop", a.ID)
		require.Equal(t, 0, stopped.ExitCode, stopped.Stderr)
		rig.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
	})

	t.Run("Developer actions work again once the agent has exited", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		out, trigger := NewTempHome(t), filepath.Join(NewTempHome(t), "go")
		started := rig.runAs(t, a, backgroundProgram(
			"while [ ! -f "+shellQuote(trigger)+" ]; do sleep 0.05; done; "+cajexCommand("project", "list"), out))
		require.Equal(t, 0, started.Code, started.Stderr)

		rig.exitByItself(t, a)
		require.NoError(t, os.WriteFile(trigger, nil, 0o644))
		result := waitCommandResult(t, out)

		require.Equal(t, 0, result.Code, result.Stderr)
		assert.Contains(t, result.Stdout, "shop")
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestAuthorization_US02_AgentsKeepTheirAgentTools(t *testing.T) {
	t.Run("A running agent spawns a Sub-agent with its own token", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		result := rig.runAs(t, a, cajexCommand("orchestrator", "spawn", "--name", "helper", "--role", "coder", "--task", "help"))

		require.Equal(t, 0, result.Code, result.Stderr)
		team := rig.list(t, a.Token)
		index := slices.IndexFunc(team, func(member *orchestratorv1.TeamAgent) bool { return member.Name == "helper" })
		require.GreaterOrEqual(t, index, 0, "the Sub-agent should be in the team")
		assert.Equal(t, uint32(1), team[index].SpawnDepth)
		assert.Equal(t, a.ID, team[index].ParentAgentId)
	})

	t.Run("A running agent reads its inbox with its own token", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		h, _ := rig.spawn(t, a, "H", "coder", "work", "")
		require.NoError(t, rig.send(h.Token, a.ID, "hello A"))

		result := rig.runAs(t, a, cajexCommand("inbox"))

		require.Equal(t, 0, result.Code, result.Stderr)
		assert.Contains(t, result.Stdout, "hello A")
	})

	t.Run("The Developer cannot use an agent tool without a token", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")

		_, err := rig.orch.ListAgents(agentCtx(), connect.NewRequest(&orchestratorv1.ListAgentsRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, tokenRefused)
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

func TestAuthorization_US03_AnAgentTokenLivesWithItsAgent(t *testing.T) {
	t.Run("A running agent's token works", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		b, _ := rig.spawn(t, a, "B", "coder", "work", "")

		require.NoError(t, rig.send(a.Token, b.ID, "hi B"))

		assert.Equal(t, []string{"hi B"}, inboxBodies(rig.read(t, b.Token)))
	})

	t.Run("A frozen agent's token still works", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		_, err := rig.agents.FreezeProjects(agentCtx(), connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: "shop"}))
		require.NoError(t, err)
		rig.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		team := rig.list(t, a.Token)

		assert.Equal(t, []string{a.ID}, teamIDs(team))
		_, _ = rig.agents.ThawProjects(agentCtx(), connect.NewRequest(&agentv1.ThawProjectsRequest{Project: "shop"}))
	})

	t.Run("A stopped agent's token is refused", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		_, err := rig.agents.StopAgent(agentCtx(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: a.ID}))
		require.NoError(t, err)
		rig.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)

		_, err = rig.trySpawn(a.Token, &orchestratorv1.SpawnAgentRequest{Name: "late", Role: "coder", TaskPrompt: "t"})

		requireRefused(t, err, connect.CodeUnauthenticated, tokenRefused)
		assert.Equal(t, []string{a.ID}, agentIDs(rig.agentsOf(t, "shop")))
	})

	t.Run("The token of an agent that exited by itself is refused", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")
		h, _ := rig.spawn(t, a, "H", "coder", "work", "")
		require.NoError(t, rig.send(h.Token, a.ID, "unread for A"))
		rig.exitByItself(t, a)

		_, err := rig.orch.ReadInbox(agentCtx(), bearer(a.Token, &orchestratorv1.ReadInboxRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, tokenRefused)
		messages, err := NewClient(rig.daemon, orchestratorv1connect.NewMessageServiceClient).ListMessages(agentCtx(),
			connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: "shop"}))
		require.NoError(t, err)
		index := slices.IndexFunc(messages.Msg.Messages, func(m *orchestratorv1.ProjectMessage) bool { return m.Body == "unread for A" })
		require.GreaterOrEqual(t, index, 0)
		assert.False(t, messages.Msg.Messages[index].Read, "the Message should still be unread")
	})

	t.Run("A token is refused after the Daemon restarted", func(t *testing.T) {
		home := NewTempHome(t)
		first := newAuthzRig(t, WithHome(home), WithFileDatabase())
		first.project(t, "shop")
		a := first.startRoot(t, "shop", "A")
		require.Equal(t, 0, first.daemon.Stop(t))

		again := newAuthzRig(t, WithHome(home), WithFileDatabase())
		_, err := again.orch.ListAgents(agentCtx(), bearer(a.Token, &orchestratorv1.ListAgentsRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, tokenRefused)
	})

	t.Run("A token older than seven days is refused", func(t *testing.T) {
		rig := newAuthzRig(t)
		projectID := rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		_, err := rig.orch.ListAgents(agentCtx(), bearer(expiredToken(t, rig.daemon, projectID, a.ID), &orchestratorv1.ListAgentsRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, tokenRefused)
	})
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestAuthorization_US04_AnAgentTokenCannotBeBorrowed(t *testing.T) {
	t.Run("A Sub-agent using its parent's token is refused", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		p := rig.startRoot(t, "shop", "P")
		h, _ := rig.spawn(t, p, "H", "coder", "work", "")

		result := rig.runAs(t, h, "CAJEX_AGENT_TOKEN="+shellQuote(p.Token)+" "+
			cajexCommand("orchestrator", "spawn", "--name", "escape", "--role", "coder", "--task", "t"))

		requireRefusedCommand(t, result, tokenRefused)
		assert.ElementsMatch(t, []string{p.ID, h.ID}, agentIDs(rig.agentsOf(t, "shop")))
	})

	t.Run("A token used from outside every agent's work acts as its agent", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		team := rig.list(t, a.Token)

		assert.Equal(t, []string{a.ID}, teamIDs(team))
	})

	t.Run("A token does not unlock Developer actions", func(t *testing.T) {
		rig := newAuthzRig(t)
		rig.project(t, "shop")
		a := rig.startRoot(t, "shop", "A")

		_, err := rig.agents.StartAgent(agentCtx(), bearer(a.Token, &agentv1.StartAgentRequest{
			ProjectId: rig.ids["shop"], WorkingDirectory: rig.repos["shop"], Command: "sleep", Args: []string{"300"},
		}))

		requireRefused(t, err, connect.CodePermissionDenied, developerOnly)
		assert.Equal(t, []string{a.ID}, agentIDs(rig.agentsOf(t, "shop")))
	})
}
