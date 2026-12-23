//go:build acceptance

package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

// Scenarios the architecture marks as unit-only (no clock control from outside) and therefore skipped here:
//   - US-01 "An expired Agent Token is refused"
//   - US-01 "An Agent Token six days old is still accepted"

// fakeClaudeScript stands in for Claude Code. It records its arguments (one per line), its Agent Token, the Cajex
// Home, its folder and the files named after --mcp-config / --settings under $CAJEX_DUMP_DIR/<folder name>/, writes
// the "ready" marker last, then sleeps.
// fakeClaudeScript records what it was started with in the dump folder, then runs as the stand-in does.
var fakeClaudeScript = `#!/bin/sh
d="$CAJEX_DUMP_DIR/$(basename "$PWD")"
mkdir -p "$d"
: > "$d/args"
prev=""
for a in "$@"; do
  printf '%s\n' "$a" >> "$d/args"
  case "$prev" in
    --mcp-config) cp "$a" "$d/mcp.json" ;;
    --settings) cp "$a" "$d/settings.json" ;;
  esac
  prev="$a"
done
printf '%s' "$CAJEX_AGENT_TOKEN" > "$d/token"
printf '%s' "$CAJEX_HOME" > "$d/home"
printf '%s' "$PWD" > "$d/pwd"
touch "$d/ready"
` + standInFraming

// ---- helpers ---------------------------------------------------------------------------------

type orchRig struct {
	daemon   *Daemon
	orch     orchestratorv1connect.OrchestratorServiceClient
	agents   agentv1connect.AgentServiceClient
	projects projectv1connect.ProjectServiceClient
	dump     string
	binDir   string
	repos    map[string]string
	ids      map[string]string
}

// newOrchRig starts a Daemon whose PATH holds a fake `claude` (never the real one).
func newOrchRig(t *testing.T, extraEnv ...string) *orchRig {
	t.Helper()
	binDir := NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "claude"), []byte(fakeClaudeScript), 0o755))
	dump := NewTempHome(t)
	env := append([]string{
		"PATH=" + binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"CAJEX_DUMP_DIR=" + dump,
	}, extraEnv...)
	d := StartDaemon(t, WithEnv(env...))
	return &orchRig{
		daemon:   d,
		orch:     NewClient(d, orchestratorv1connect.NewOrchestratorServiceClient),
		agents:   NewClient(d, agentv1connect.NewAgentServiceClient),
		projects: NewClient(d, projectv1connect.NewProjectServiceClient),
		dump:     dump,
		binDir:   binDir,
		repos:    map[string]string{},
		ids:      map[string]string{},
	}
}

// project registers a repository called name and opens it; every agent of the project is stopped on cleanup.
func (r *orchRig) project(t *testing.T, name string) string {
	t.Helper()
	repo := newNamedRepo(t, name)
	registered := mustRegister(t, r.projects, repo, nil)
	_, err := openProject(r.projects, name)
	require.NoError(t, err)
	r.repos[name] = repo
	r.ids[name] = registered.GetProjectId()
	t.Cleanup(func() { r.stopAll(registered.GetProjectId()) })
	return registered.GetProjectId()
}

func (r *orchRig) stopAll(projectID string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	listed, err := r.agents.ListAgents(ctx, connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: projectID}))
	if err != nil {
		return
	}
	for _, a := range listed.Msg.Agents {
		_, _ = r.agents.StopAgent(ctx, connect.NewRequest(&agentv1.StopAgentRequest{AgentId: a.AgentId}))
	}
}

// agentHandle is a running agent together with the Agent Token it was started with.
type agentHandle struct {
	ID        string
	Name      string
	Token     string
	Directory string
}

func (r *orchRig) dumpDirOf(directory string) string {
	return filepath.Join(r.dump, filepath.Base(directory))
}

func (r *orchRig) waitDump(t *testing.T, directory string) string {
	t.Helper()
	dir := r.dumpDirOf(directory)
	pollUntil(t, agentWait, "the fake agent in "+directory+" to record its start", func() bool {
		_, err := os.Stat(filepath.Join(dir, "ready"))
		return err == nil
	})
	return dir
}

func readDumpFile(t *testing.T, dir, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(content)
}

// startRoot starts a Claude Code (fake) root agent of the named project, in dir, and reads its Agent Token.
func (r *orchRig) startRootIn(t *testing.T, project, name, dir string) agentHandle {
	t.Helper()
	res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		Board:     "work",
		ProjectId: project, Name: name, WorkingDirectory: dir,
	}))
	require.NoError(t, err)
	dumpDir := r.waitDump(t, dir)
	return agentHandle{
		ID: res.Msg.Agent.AgentId, Name: name, Directory: dir,
		Token: readDumpFile(t, dumpDir, "token"),
	}
}

func (r *orchRig) startRoot(t *testing.T, project, name string) agentHandle {
	t.Helper()
	return r.startRootIn(t, project, name, r.repos[project])
}

func bearer[T any](token string, message *T) *connect.Request[T] {
	request := connect.NewRequest(message)
	if token != "" {
		request.Header().Set("Authorization", "Bearer "+token)
	}
	return request
}

func (r *orchRig) trySpawn(token string, request *orchestratorv1.SpawnAgentRequest) (*orchestratorv1.TeamAgent, error) {
	res, err := r.orch.SpawnAgent(agentCtx(), bearer(token, request))
	if err != nil {
		return nil, err
	}
	return res.Msg.Agent, nil
}

// spawn spawns a Sub-agent and returns it with its own Agent Token read from its fake program's record.
func (r *orchRig) spawn(t *testing.T, caller agentHandle, name, role, task, base string) (agentHandle, *orchestratorv1.TeamAgent) {
	t.Helper()
	team, err := r.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{
		Name: name, Role: role, TaskPrompt: task, BaseBranch: base,
	})
	require.NoError(t, err)
	dumpDir := r.waitDump(t, team.WorkingDirectory)
	return agentHandle{
		ID: team.AgentId, Name: name, Directory: team.WorkingDirectory,
		Token: readDumpFile(t, dumpDir, "token"),
	}, team
}

func (r *orchRig) list(t *testing.T, token string) []*orchestratorv1.TeamAgent {
	t.Helper()
	res, err := r.orch.ListAgents(agentCtx(), bearer(token, &orchestratorv1.ListAgentsRequest{}))
	require.NoError(t, err)
	return res.Msg.Agents
}

func (r *orchRig) send(token, target, body string) error {
	_, err := r.orch.SendMessage(agentCtx(), bearer(token, &orchestratorv1.SendMessageRequest{TargetAgentId: target, Body: body}))
	return err
}

func (r *orchRig) read(t *testing.T, token string) []*orchestratorv1.InboxMessage {
	t.Helper()
	res, err := r.orch.ReadInbox(agentCtx(), bearer(token, &orchestratorv1.ReadInboxRequest{}))
	require.NoError(t, err)
	return res.Msg.Messages
}

func teamIDs(agents []*orchestratorv1.TeamAgent) []string {
	ids := make([]string, 0, len(agents))
	for _, a := range agents {
		ids = append(ids, a.AgentId)
	}
	return ids
}

func inboxBodies(messages []*orchestratorv1.InboxMessage) []string {
	bodies := make([]string, 0, len(messages))
	for _, m := range messages {
		bodies = append(bodies, m.Body)
	}
	return bodies
}

func dumpedArguments(t *testing.T, dir string) []string {
	t.Helper()
	content := strings.TrimRight(readDumpFile(t, dir, "args"), "\n")
	if content == "" {
		return nil
	}
	return strings.Split(content, "\n")
}

func indexOf(items []string, want string) int {
	for i, item := range items {
		if item == want {
			return i
		}
	}
	return -1
}

// worktreeFolders returns the checkout folders git lists for repo (symlinks resolved), main checkout included.
func worktreeFolders(t *testing.T, repo string) []string {
	t.Helper()
	var folders []string
	for _, line := range strings.Split(gitOutput(t, repo, "worktree", "list", "--porcelain"), "\n") {
		if folder, ok := strings.CutPrefix(line, "worktree "); ok {
			folders = append(folders, realPath(t, folder))
		}
	}
	return folders
}

func requireNothingCreated(t *testing.T, r *orchRig, repo string, caller agentHandle) {
	t.Helper()
	assert.Equal(t, []string{realPath(t, repo)}, worktreeFolders(t, repo), "no Worktree should exist besides the main checkout")
	assert.Equal(t, []string{caller.ID}, teamIDs(r.list(t, caller.Token)), "no agent should be recorded besides the caller")
}

func commitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	gitOutput(t, dir, "add", name)
	gitOutput(t, dir, "commit", "-m", "add "+name)
}

// runCLIStdin runs the cajex binary feeding stdin, like a Claude Code hook does.
func runCLIStdin(t *testing.T, env []string, stdin string, args ...string) CLIResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, BinaryPath, args...)
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoError(t, ctx.Err(), "cli %v timed out", args)
	return CLIResult{ExitCode: exitCodeOf(err), Stdout: stdout.String(), Stderr: stderr.String()}
}

func agentEnv(d *Daemon, token string) []string {
	return []string{"CAJEX_HOME=" + d.Home, "CAJEX_AGENT_TOKEN=" + token}
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestOrchestrator_US01_AgentToken(t *testing.T) {
	t.Run("A started agent receives its Agent Token and the Cajex Home", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		out := NewTempHome(t)
		script := `printf '%s' "$CAJEX_HOME" > ` + out + `/home; printf '%s' "$CAJEX_AGENT_TOKEN" > ` + out + `/token; sleep 300`
		_, err := rig.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: "shop", WorkingDirectory: rig.repos["shop"], Command: "claude", Args: []string{"sh", scriptFile(script)},
		}))
		require.NoError(t, err)

		pollUntil(t, agentWait, "the program to record its settings", func() bool {
			token, tokenErr := os.ReadFile(filepath.Join(out, "token"))
			home, homeErr := os.ReadFile(filepath.Join(out, "home"))
			return tokenErr == nil && homeErr == nil && len(token) > 0 && len(home) > 0
		})
		assert.NotEmpty(t, readDumpFile(t, out, "token"))
		assert.Equal(t, realPath(t, rig.daemon.Home), realPath(t, readDumpFile(t, out, "home")))
	})

	t.Run("Each agent receives its own Agent Token", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		first := rig.startRoot(t, "shop", "R1")
		second := rig.startRootIn(t, "shop", "R2", NewTempHome(t))

		assert.NotEmpty(t, first.Token)
		assert.NotEmpty(t, second.Token)
		assert.NotEqual(t, first.Token, second.Token)
	})

	t.Run("A request without an Agent Token is refused", func(t *testing.T) {
		rig := newOrchRig(t)

		_, err := rig.orch.ListAgents(agentCtx(), connect.NewRequest(&orchestratorv1.ListAgentsRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, "agent token is missing or invalid")
	})

	t.Run("An altered Agent Token is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		parts := strings.Split(r1.Token, ".")
		require.GreaterOrEqual(t, len(parts), 2)
		payload := []byte(parts[1])
		payload[len(payload)/2] ^= 1
		parts[1] = string(payload)

		_, err := rig.orch.ListAgents(agentCtx(), bearer(strings.Join(parts, "."), &orchestratorv1.ListAgentsRequest{}))

		requireRefused(t, err, connect.CodeUnauthenticated, "agent token is missing or invalid")
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestOrchestrator_US02_AgentsBelongToOpenProjects(t *testing.T) {
	t.Run("An agent is started for an open project named by its Display Name", func(t *testing.T) {
		rig := newOrchRig(t)
		projectID := rig.project(t, "shop")

		res, err := rig.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: "shop", WorkingDirectory: rig.repos["shop"], Command: "claude", Args: []string{"sleep", "300"},
		}))

		require.NoError(t, err)
		assert.Equal(t, projectID, res.Msg.Agent.ProjectId)
		assert.Equal(t, uint32(0), res.Msg.Agent.SpawnDepth)
		assert.Empty(t, res.Msg.Agent.ParentAgentId)
	})

	t.Run("An agent for an unknown project is refused", func(t *testing.T) {
		rig := newOrchRig(t)

		_, err := rig.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: "ghost", WorkingDirectory: NewTempHome(t), Command: "claude", Args: []string{"sleep", "300"},
		}))

		requireRefused(t, err, connect.CodeNotFound, "project not found")
		listed, listErr := rig.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{}))
		require.NoError(t, listErr)
		assert.Empty(t, listed.Msg.Agents)
	})

	t.Run("An agent for a closed project is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		repo := newNamedRepo(t, "shop")
		mustRegister(t, rig.projects, repo, nil)

		_, err := rig.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: "shop", WorkingDirectory: repo, Command: "claude", Args: []string{"sleep", "300"},
		}))

		requireRefused(t, err, connect.CodeFailedPrecondition, "project is not open")
		listed, listErr := rig.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{}))
		require.NoError(t, listErr)
		assert.Empty(t, listed.Msg.Agents)
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

func TestOrchestrator_US03_Spawn(t *testing.T) {
	t.Run("A root agent spawns a Sub-agent from the current branch", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		r1 := rig.startRoot(t, "shop", "R1")

		sub, team := rig.spawn(t, r1, "Worker Auth", "coder", "add login", "")

		assert.Equal(t, "cajex/worker-auth", team.Branch)
		assert.Equal(t, "main", team.BaseBranch)
		assert.Contains(t, worktreeFolders(t, repo), realPath(t, team.WorkingDirectory))
		assert.Equal(t, "cajex/worker-auth", gitOutput(t, team.WorkingDirectory, "rev-parse", "--abbrev-ref", "HEAD"))
		assert.Equal(t, gitOutput(t, repo, "rev-parse", "main"), gitOutput(t, repo, "rev-parse", "cajex/worker-auth"))
		assert.Equal(t, "Worker Auth", team.Name)
		assert.Equal(t, "coder", team.Role)
		assert.Equal(t, r1.ID, team.ParentAgentId)
		assert.Equal(t, uint32(1), team.SpawnDepth)

		recorded, err := rig.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: sub.ID}))
		require.NoError(t, err)
		assert.Equal(t, r1.ID, recorded.Msg.Agent.ParentAgentId)
		assert.Equal(t, uint32(1), recorded.Msg.Agent.SpawnDepth)
		assert.Equal(t, "coder", recorded.Msg.Agent.Role)
		assert.Equal(t, realPath(t, team.WorkingDirectory), realPath(t, recorded.Msg.Agent.WorkingDirectory))

		dumpDir := rig.dumpDirOf(team.WorkingDirectory)
		assert.Equal(t, realPath(t, team.WorkingDirectory), realPath(t, readDumpFile(t, dumpDir, "pwd")))
		arguments := dumpedArguments(t, dumpDir)
		require.NotEmpty(t, arguments)
		assert.Equal(t, "add login", arguments[len(arguments)-1], "the task is the first message")
		require.GreaterOrEqual(t, len(arguments), 2)
		assert.Equal(t, "--", arguments[len(arguments)-2], "the options end right before the task")
	})

	t.Run("Without a Base Branch a Sub-agent's Sub-agent starts from its parent's branch", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		r1 := rig.startRoot(t, "shop", "R1")
		h1, _ := rig.spawn(t, r1, "H1", "coder", "build it", "")
		commitFile(t, h1.Directory, "work.txt", "work\n")

		tester, team := rig.spawn(t, h1, "Tester", "tester", "write tests", "")

		assert.Equal(t, "cajex/h1", team.BaseBranch)
		assert.Equal(t, gitOutput(t, repo, "rev-parse", "cajex/h1"), gitOutput(t, repo, "rev-parse", "cajex/tester"),
			"the new Worktree is made from the parent's branch")
		assert.FileExists(t, filepath.Join(tester.Directory, "work.txt"))
		assert.Equal(t, h1.ID, team.ParentAgentId)
		assert.Equal(t, uint32(2), team.SpawnDepth)
	})

	t.Run("A named Base Branch is used", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		repo := rig.repos["shop"]
		gitOutput(t, repo, "checkout", "-b", "develop")
		commitFile(t, repo, "dev.txt", "dev\n")
		gitOutput(t, repo, "checkout", "main")
		r1 := rig.startRoot(t, "shop", "R1")

		sub, team := rig.spawn(t, r1, "Worker Docs", "coder", "write docs", "develop")

		assert.Equal(t, "develop", team.BaseBranch)
		assert.Equal(t, gitOutput(t, repo, "rev-parse", "develop"), gitOutput(t, repo, "rev-parse", "cajex/worker-docs"))
		assert.FileExists(t, filepath.Join(sub.Directory, "dev.txt"))
	})

	t.Run("An unknown role is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "Boss", Role: "manager", TaskPrompt: "rule"})

		requireRefused(t, err, connect.CodeInvalidArgument, "role must be one of architect, coder, reviewer, tester, researcher")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	t.Run("An empty task is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "Worker", Role: "coder", TaskPrompt: ""})

		requireRefused(t, err, connect.CodeInvalidArgument, "task is required")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	t.Run("An empty name is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "", Role: "coder", TaskPrompt: "work"})

		requireRefused(t, err, connect.CodeInvalidArgument, "name is required")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	t.Run("A name whose branch already exists is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		first, _ := rig.spawn(t, r1, "Worker Auth", "coder", "add login", "")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "Worker Auth", Role: "coder", TaskPrompt: "again"})

		requireRefused(t, err, connect.CodeAlreadyExists, "worktree branch already exists")
		assert.ElementsMatch(t, []string{r1.ID, first.ID}, teamIDs(rig.list(t, r1.Token)))
	})

	t.Run("An unknown Base Branch is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, err := rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "Worker", Role: "coder", TaskPrompt: "work", BaseBranch: "nope",
		})

		requireRefused(t, err, connect.CodeNotFound, "base branch not found")
		requireNothingCreated(t, rig, rig.repos["shop"], r1)
	})

	t.Run("Spawning in a closed project is refused", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		_, err := closeProject(rig.projects, "shop")
		require.NoError(t, err)

		_, err = rig.trySpawn(r1.Token, &orchestratorv1.SpawnAgentRequest{Name: "Worker", Role: "coder", TaskPrompt: "work"})

		requireRefused(t, err, connect.CodeFailedPrecondition, "project is not open")
		assert.Equal(t, []string{realPath(t, rig.repos["shop"])}, worktreeFolders(t, rig.repos["shop"]))
		assert.Equal(t, []string{r1.ID}, rig.agentIDsOfProject(t, "shop"))
	})

	t.Run("The Developer's extra start options reach spawned Claude Code agents", func(t *testing.T) {
		rig := newOrchRig(t, "CAJEX_PROGRAM_ARGS_CLAUDE_CODE=--effort high")
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, team := rig.spawn(t, r1, "Worker", "coder", "work", "")

		arguments := dumpedArguments(t, rig.dumpDirOf(team.WorkingDirectory))
		effort := indexOf(arguments, "--effort")
		require.GreaterOrEqual(t, effort, 0, "arguments: %v", arguments)
		require.Less(t, effort+1, len(arguments))
		assert.Equal(t, "high", arguments[effort+1])
		assert.Equal(t, "work", arguments[len(arguments)-1])
		assert.Less(t, effort+1, len(arguments)-1, "the options come before the first message")
	})

	t.Run("A task that looks like an option stays the first message", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		_, team := rig.spawn(t, r1, "Worker", "coder", "--dangerously-skip-permissions", "")

		arguments := dumpedArguments(t, rig.dumpDirOf(team.WorkingDirectory))
		require.GreaterOrEqual(t, len(arguments), 2, "arguments: %v", arguments)
		assert.Equal(t, "--dangerously-skip-permissions", arguments[len(arguments)-1], "the task is the first message")
		assert.Equal(t, "--", arguments[len(arguments)-2], "the options end right before the task")
		assert.Equal(t, len(arguments)-1, indexOf(arguments, "--dangerously-skip-permissions"), "the task appears only as the message")
	})

	t.Run("The Developer can point Claude Code to another place", func(t *testing.T) {
		fakeAgent := filepath.Join(NewTempHome(t), "fake-agent")
		require.NoError(t, os.WriteFile(fakeAgent, []byte(fakeClaudeScript), 0o755))
		rig := newOrchRig(t, "CAJEX_PROGRAM_PATH_CLAUDE_CODE="+fakeAgent)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		sub, team := rig.spawn(t, r1, "Worker", "coder", "work", "")

		recorded, err := rig.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: sub.ID}))
		require.NoError(t, err)
		assert.Equal(t, fakeAgent, recorded.Msg.Agent.Command)
		assert.Contains(t, dumpedArguments(t, rig.dumpDirOf(team.WorkingDirectory)), "work")
	})
}

func (r *orchRig) agentIDsOfProject(t *testing.T, name string) []string {
	t.Helper()
	listed, err := r.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: r.ids[name]}))
	require.NoError(t, err)
	return agentIDs(listed.Msg.Agents)
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestOrchestrator_US04_ListAgents(t *testing.T) {
	t.Run("Listing shows the caller's project only", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		rig.project(t, "blog")
		r1 := rig.startRoot(t, "shop", "R1")
		h1, _ := rig.spawn(t, r1, "H1", "coder", "build", "")
		b1 := rig.startRoot(t, "blog", "B1")

		listed := rig.list(t, r1.Token)

		assert.Equal(t, []string{r1.ID, h1.ID}, teamIDs(listed), "oldest first")
		assert.NotContains(t, teamIDs(listed), b1.ID)
		sub := listed[1]
		assert.Equal(t, "coder", sub.Role)
		assert.Contains(t, []string{"starting", "running"}, sub.Status)
		assert.Equal(t, r1.ID, sub.ParentAgentId)
		assert.Equal(t, uint32(1), sub.SpawnDepth)
		assert.Equal(t, "cajex/h1", sub.Branch)
	})
}

// ---- US-05 -----------------------------------------------------------------------------------

type crew struct {
	rig *orchRig
	r1  agentHandle
	h1  agentHandle
}

func newTeam(t *testing.T) crew {
	t.Helper()
	rig := newOrchRig(t)
	rig.project(t, "shop")
	r1 := rig.startRoot(t, "shop", "R1")
	h1, _ := rig.spawn(t, r1, "H1", "coder", "build", "")
	return crew{rig: rig, r1: r1, h1: h1}
}

func TestOrchestrator_US05_Messages(t *testing.T) {
	t.Run("A message reaches the target's Inbox", func(t *testing.T) {
		tm := newTeam(t)

		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "use JWT"))
		messages := tm.rig.read(t, tm.h1.Token)

		require.Len(t, messages, 1)
		assert.Equal(t, "use JWT", messages[0].Body)
		assert.Equal(t, tm.r1.ID, messages[0].SenderAgentId)
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE, messages[0].Kind)
	})

	t.Run("A read message is not handed out again", func(t *testing.T) {
		tm := newTeam(t)
		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "use JWT"))
		require.Len(t, tm.rig.read(t, tm.h1.Token), 1)

		assert.Empty(t, tm.rig.read(t, tm.h1.Token))
	})

	t.Run("Messages arrive oldest first", func(t *testing.T) {
		tm := newTeam(t)
		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "a"))
		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "b"))

		assert.Equal(t, []string{"a", "b"}, inboxBodies(tm.rig.read(t, tm.h1.Token)))
	})

	t.Run("A message to another project's agent is refused as unknown", func(t *testing.T) {
		tm := newTeam(t)
		tm.rig.project(t, "blog")
		b1 := tm.rig.startRoot(t, "blog", "B1")

		err := tm.rig.send(tm.r1.Token, b1.ID, "hello")

		requireRefused(t, err, connect.CodeNotFound, "agent not found")
		assert.Empty(t, tm.rig.read(t, b1.Token))
	})

	t.Run("A message to an unknown agent is refused", func(t *testing.T) {
		tm := newTeam(t)

		err := tm.rig.send(tm.r1.Token, "agent-does-not-exist", "hello")

		requireRefused(t, err, connect.CodeNotFound, "agent not found")
	})

	t.Run("An empty message is refused", func(t *testing.T) {
		tm := newTeam(t)

		err := tm.rig.send(tm.r1.Token, tm.h1.ID, "")

		requireRefused(t, err, connect.CodeInvalidArgument, "message body is required")
	})
}

// ---- US-06 -----------------------------------------------------------------------------------

func TestOrchestrator_US06_ReportResult(t *testing.T) {
	report := func(tm crew, summary string) (*orchestratorv1.ReportResultResponse, error) {
		res, err := tm.rig.orch.ReportResult(agentCtx(), bearer(tm.h1.Token, &orchestratorv1.ReportResultRequest{Summary: summary}))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}

	t.Run("A Sub-agent reports with its change counts", func(t *testing.T) {
		tm := newTeam(t)
		require.NoError(t, os.WriteFile(filepath.Join(tm.h1.Directory, "login.txt"), []byte("one\ntwo\nthree\n"), 0o644))

		reported, err := report(tm, "login done")

		require.NoError(t, err)
		assert.Equal(t, tm.r1.ID, reported.ParentAgentId)
		require.NotNil(t, reported.Stats)
		assert.Equal(t, uint32(1), reported.Stats.FilesChanged)
		assert.Equal(t, uint32(3), reported.Stats.Insertions)
		assert.Equal(t, uint32(0), reported.Stats.Deletions)

		inbox := tm.rig.read(t, tm.r1.Token)
		require.Len(t, inbox, 1)
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, inbox[0].Kind)
		assert.Equal(t, tm.h1.ID, inbox[0].SenderAgentId)
		assert.Contains(t, inbox[0].Body, "login done")
		assert.Contains(t, inbox[0].Body, "1 files changed, 3 insertions(+), 0 deletions(-)")
	})

	t.Run("A Sub-agent that changed nothing reports zero changes", func(t *testing.T) {
		tm := newTeam(t)

		reported, err := report(tm, "nothing to do")

		require.NoError(t, err)
		require.NotNil(t, reported.Stats)
		assert.Equal(t, uint32(0), reported.Stats.FilesChanged)
		assert.Equal(t, uint32(0), reported.Stats.Insertions)
		assert.Equal(t, uint32(0), reported.Stats.Deletions)
		inbox := tm.rig.read(t, tm.r1.Token)
		require.Len(t, inbox, 1)
		assert.Contains(t, inbox[0].Body, "0 files changed, 0 insertions(+), 0 deletions(-)")
	})

	t.Run("A root agent cannot report", func(t *testing.T) {
		tm := newTeam(t)

		_, err := tm.rig.orch.ReportResult(agentCtx(), bearer(tm.r1.Token, &orchestratorv1.ReportResultRequest{Summary: "done"}))

		requireRefused(t, err, connect.CodeFailedPrecondition, "agent has no parent to report to")
	})
}

// ---- US-07 -----------------------------------------------------------------------------------

type mcpConfigFile struct {
	McpServers map[string]struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	} `json:"mcpServers"`
}

type settingsFile struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// requireWiredForClaude checks a fake Claude Code's record: the bridge config, the turn reminders and the
// arguments that point at them.
func requireWiredForClaude(t *testing.T, rig *orchRig, dumpDir, token string) {
	t.Helper()
	arguments := dumpedArguments(t, dumpDir)
	assert.GreaterOrEqual(t, indexOf(arguments, "--mcp-config"), 0, "arguments: %v", arguments)
	assert.GreaterOrEqual(t, indexOf(arguments, "--settings"), 0, "arguments: %v", arguments)

	var config mcpConfigFile
	require.NoError(t, json.Unmarshal([]byte(readDumpFile(t, dumpDir, "mcp.json")), &config))
	server, ok := config.McpServers["cajex-orchestrator"]
	require.True(t, ok, "the bridge cajex-orchestrator is loaded")
	assert.Equal(t, realPath(t, BinaryPath), realPath(t, server.Command), "the bridge is run by this Cajex program")
	assert.Equal(t, []string{"mcp"}, server.Args)
	assert.Equal(t, token, server.Env["CAJEX_AGENT_TOKEN"])
	assert.Equal(t, realPath(t, rig.daemon.Home), realPath(t, server.Env["CAJEX_HOME"]))

	var settings settingsFile
	require.NoError(t, json.Unmarshal([]byte(readDumpFile(t, dumpDir, "settings.json")), &settings))
	for _, event := range []string{"UserPromptSubmit", "Stop"} {
		groups := settings.Hooks[event]
		require.NotEmpty(t, groups, "a %s hook is set", event)
		require.NotEmpty(t, groups[0].Hooks)
		assert.Equal(t, "command", groups[0].Hooks[0].Type)
		assert.Contains(t, groups[0].Hooks[0].Command, "inbox --hook")
		assert.Contains(t, groups[0].Hooks[0].Command, BinaryPath)
	}
}

func TestOrchestrator_US07_ClaudeCodeWiring(t *testing.T) {
	t.Run("A Claude Code agent is started with the bridge and the turn reminders", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")

		r1 := rig.startRoot(t, "shop", "R1")

		requireWiredForClaude(t, rig, rig.dumpDirOf(r1.Directory), r1.Token)
	})

	t.Run("A spawned Claude Code agent is wired the same way", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")

		worker, _ := rig.spawn(t, r1, "Worker", "coder", "work", "")

		requireWiredForClaude(t, rig, rig.dumpDirOf(worker.Directory), worker.Token)
	})

	t.Run("A program that is not Claude Code only gets its Agent Token", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		out := NewTempHome(t)
		script := `printf '%s\n' "$@" > ` + out + `/args; printf '%s' "$CAJEX_AGENT_TOKEN" > ` + out + `/token; sleep 300`
		_, err := rig.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: "shop", WorkingDirectory: rig.repos["shop"], Command: "claude", Args: []string{"sh", scriptFile(script)},
		}))
		require.NoError(t, err)

		pollUntil(t, agentWait, "the program to record its settings", func() bool {
			token, readErr := os.ReadFile(filepath.Join(out, "token"))
			return readErr == nil && len(token) > 0
		})
		arguments := strings.TrimSpace(readDumpFile(t, out, "args"))
		assert.NotContains(t, arguments, "--mcp-config")
		assert.NotContains(t, arguments, "--settings")
		assert.Empty(t, arguments, "the program is given no extra arguments")
	})

	t.Run("Unread messages are shown when a turn begins", func(t *testing.T) {
		tm := newTeam(t)
		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "use JWT"))

		res := runCLIStdin(t, agentEnv(tm.rig.daemon, tm.h1.Token), `{"hook_event_name":"UserPromptSubmit"}`, "inbox", "--hook")

		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Contains(t, res.Stdout, "use JWT")
		assert.Contains(t, res.Stdout, "[cajex] 1 unread message")
		assert.Empty(t, tm.rig.read(t, tm.h1.Token), "the message is marked read")
	})

	t.Run("Unread messages hold back an agent that is about to stop", func(t *testing.T) {
		tm := newTeam(t)
		require.NoError(t, tm.rig.send(tm.r1.Token, tm.h1.ID, "use JWT"))

		res := runCLIStdin(t, agentEnv(tm.rig.daemon, tm.h1.Token), `{"hook_event_name":"Stop"}`, "inbox", "--hook")

		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		var verdict struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		require.NoError(t, json.Unmarshal([]byte(res.Stdout), &verdict), "stdout: %s", res.Stdout)
		assert.Equal(t, "block", verdict.Decision)
		assert.Contains(t, verdict.Reason, "use JWT")
	})

	t.Run("Nothing is shown when there is no unread message", func(t *testing.T) {
		tm := newTeam(t)

		for _, event := range []string{"UserPromptSubmit", "Stop"} {
			res := runCLIStdin(t, agentEnv(tm.rig.daemon, tm.h1.Token), `{"hook_event_name":"`+event+`"}`, "inbox", "--hook")

			assert.Equal(t, 0, res.ExitCode, "%s stderr: %s", event, res.Stderr)
			assert.Empty(t, strings.TrimSpace(res.Stdout), "%s should show nothing and not hold the agent back", event)
		}
	})
}

// ---- US-08 -----------------------------------------------------------------------------------

func connectToBridge(t *testing.T, d *Daemon, token string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.Command(BinaryPath, "mcp")
	cmd.Env = cleanEnv(isolateClaudeConfig(t, agentEnv(d, token)))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	client := mcp.NewClient(&mcp.Implementation{Name: "acceptance", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool[T any](t *testing.T, session *mcp.ClientSession, name string, arguments map[string]string) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	require.NoError(t, err)
	require.False(t, res.IsError, "tool %s failed: %v", name, res.Content)
	encoded, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var decoded T
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	return decoded
}

func TestOrchestrator_US08_ByHand(t *testing.T) {
	t.Run("The bridge answers tool calls for the agent holding the Agent Token", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		rig.project(t, "blog")
		r1 := rig.startRoot(t, "shop", "R1")
		rig.startRoot(t, "blog", "B1")
		session := connectToBridge(t, rig.daemon, r1.Token)

		tools, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
		require.NoError(t, err)
		offered := make([]string, 0, len(tools.Tools))
		for _, tool := range tools.Tools {
			offered = append(offered, tool.Name)
		}
		// Later features add tools; the full list is checked by TestAgentTeam_US10_DeveloperActionsStayWithTheDeveloper.
		assert.Subset(t, offered, []string{
			"cajex_spawn_agent", "cajex_list_agents", "cajex_send_message", "cajex_read_inbox", "cajex_report_result",
		})

		type spawnedAgent struct {
			AgentID string `json:"agent_id"`
			Branch  string `json:"branch"`
		}
		spawned := callTool[spawnedAgent](t, session, "cajex_spawn_agent",
			map[string]string{"name": "Worker", "role": "coder", "task_prompt": "work"})
		assert.NotEmpty(t, spawned.AgentID)
		assert.Equal(t, "cajex/worker", spawned.Branch)

		type agentList struct {
			Agents []struct {
				AgentID string `json:"agent_id"`
			} `json:"agents"`
		}
		listed := callTool[agentList](t, session, "cajex_list_agents", map[string]string{})
		ids := make([]string, 0, len(listed.Agents))
		for _, a := range listed.Agents {
			ids = append(ids, a.AgentID)
		}
		assert.ElementsMatch(t, []string{r1.ID, spawned.AgentID}, ids, "the answer is for project shop only")
		assert.ElementsMatch(t, ids, teamIDs(rig.list(t, r1.Token)))

		type inboxContent struct {
			Messages []struct {
				Body string `json:"body"`
			} `json:"messages"`
		}
		inbox := callTool[inboxContent](t, session, "cajex_read_inbox", map[string]string{})
		assert.Empty(t, inbox.Messages)
	})

	t.Run("The bridge command without an Agent Token serves no tool", func(t *testing.T) {
		rig := newOrchRig(t)

		session := connectToBridge(t, rig.daemon, "")
		listed, err := session.ListTools(context.Background(), nil)

		require.NoError(t, err)
		assert.Empty(t, listed.Tools, "a program the Developer runs on their own that found the bridge gets no agent tool")
	})

	t.Run("Commands spawn, list, send and report by hand", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		env := agentEnv(rig.daemon, r1.Token)

		spawned := RunCLI(t, env, "orchestrator", "spawn", "--name", "Worker", "--role", "coder", "--task", "do it")
		require.Equal(t, 0, spawned.ExitCode, "stderr: %s", spawned.Stderr)
		fields := strings.Split(strings.TrimSpace(spawned.Stdout), "\t")
		require.Len(t, fields, 4, "stdout: %q", spawned.Stdout)
		workerID, branch, worktree := fields[0], fields[1], fields[2]
		assert.NotEqual(t, "-", fields[3], "the new worktree's identifier")
		assert.NotEmpty(t, workerID)
		assert.Equal(t, "cajex/worker", branch)
		worker := agentHandle{ID: workerID, Directory: worktree, Token: readDumpFile(t, rig.waitDump(t, worktree), "token")}

		listed := RunCLI(t, env, "orchestrator", "list")
		require.Equal(t, 0, listed.ExitCode, "stderr: %s", listed.Stderr)
		assert.Contains(t, listed.Stdout, r1.ID)
		assert.Contains(t, listed.Stdout, workerID)
		assert.Contains(t, listed.Stdout, "Worker")

		sent := RunCLI(t, env, "orchestrator", "send", workerID, "hi")
		require.Equal(t, 0, sent.ExitCode, "stderr: %s", sent.Stderr)
		assert.Contains(t, sent.Stdout, "sent ")

		inbox := RunCLI(t, agentEnv(rig.daemon, worker.Token), "inbox")
		require.Equal(t, 0, inbox.ExitCode, "stderr: %s", inbox.Stderr)
		assert.Contains(t, inbox.Stdout, "hi")

		require.NoError(t, os.WriteFile(filepath.Join(worktree, "note.txt"), []byte("a\nb\nc\n"), 0o644))
		reported := RunCLI(t, agentEnv(rig.daemon, worker.Token), "orchestrator", "report", "all done")
		require.Equal(t, 0, reported.ExitCode, "stderr: %s", reported.Stderr)
		assert.Contains(t, reported.Stdout, "reported to "+r1.ID)
		assert.Contains(t, reported.Stdout, "1 files changed, 3 insertions(+), 0 deletions(-)")
	})

	t.Run("A command-line refusal ends unsuccessfully", func(t *testing.T) {
		rig := newOrchRig(t)
		rig.project(t, "shop")
		r1 := rig.startRoot(t, "shop", "R1")
		h1, _ := rig.spawn(t, r1, "H1", "coder", "build", "")

		res := RunCLI(t, agentEnv(rig.daemon, r1.Token), "orchestrator", "send", h1.ID, "")

		assert.Equal(t, 1, res.ExitCode)
		assert.Contains(t, res.Stderr, "message body is required")
	})
}
