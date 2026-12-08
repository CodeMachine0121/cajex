//go:build acceptance

package acceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

// Scenarios the architecture marks as unit-only and therefore skipped here:
//   - US-03 "Messages older than one minute no longer count" (no clock control from outside).

const (
	spawnDepthMessage = "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent"
	rateLimitMessage  = "message rate limit reached: 3 per minute in this project, stop sending messages and wait for the developer"
)

// guardClaudeScript is the fake Claude Code of orchestrator_test.go that also records its process id.
var guardClaudeScript = strings.Replace(fakeClaudeScript, `touch "$d/ready"`, `printf '%s' "$$" > "$d/pid"`+"\n"+`touch "$d/ready"`, 1)

// ---- helpers ---------------------------------------------------------------------------------

type guardConfig struct {
	home    string
	fileDB  bool
	binDir  string
	dump    string
	flags   []string
	env     []string
	started bool
}

type guardRig struct {
	*orchRig
	messages orchestratorv1connect.MessageServiceClient
	rig      *agentRig
}

func newGuardConfig(flags ...string) *guardConfig {
	return &guardConfig{flags: flags}
}

func (c *guardConfig) start(t *testing.T) *guardRig {
	t.Helper()
	if c.binDir == "" {
		c.binDir = NewTempHome(t)
		require.NoError(t, os.WriteFile(filepath.Join(c.binDir, "claude"), []byte(guardClaudeScript), 0o755))
		c.dump = NewTempHome(t)
		c.home = NewTempHome(t)
	}
	env := append([]string{
		"PATH=" + c.binDir + string(os.PathListSeparator) + os.Getenv("PATH"),
		"CAJEX_DUMP_DIR=" + c.dump,
	}, c.env...)
	args := []string{"daemon", "--home", c.home}
	if !c.fileDB {
		args = append(args, "--database", "file::memory:")
	}
	args = append(args, c.flags...)
	d := StartDaemon(t, WithHome(c.home), WithArgs(args...), WithEnv(env...))
	return &guardRig{
		orchRig: &orchRig{
			daemon:   d,
			orch:     NewClient(d, orchestratorv1connect.NewOrchestratorServiceClient),
			agents:   NewClient(d, agentv1connect.NewAgentServiceClient),
			projects: NewClient(d, projectv1connect.NewProjectServiceClient),
			dump:     c.dump,
			binDir:   c.binDir,
			repos:    map[string]string{},
			ids:      map[string]string{},
		},
		messages: NewClient(d, orchestratorv1connect.NewMessageServiceClient),
		rig:      rigOn(t, d, ""),
	}
}

func newGuardRig(t *testing.T, flags ...string) *guardRig {
	t.Helper()
	return newGuardConfig(flags...).start(t)
}

func (g *guardRig) get(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	return g.rig.get(t, id)
}

func (g *guardRig) waitStatus(t *testing.T, id string, status agentv1.AgentStatus) *agentv1.Agent {
	t.Helper()
	var last *agentv1.Agent
	pollUntil(t, agentWait, fmt.Sprintf("agent %s to be %s", id, status), func() bool {
		res, err := g.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
		if err != nil {
			return false
		}
		last = res.Msg.Agent
		return last.Status == status
	})
	return last
}

func (g *guardRig) stayStatus(t *testing.T, id string, status agentv1.AgentStatus, duration time.Duration) {
	t.Helper()
	deadline := time.Now().Add(duration)
	for time.Now().Before(deadline) {
		assert.Equal(t, status, g.get(t, id).Status)
		time.Sleep(50 * time.Millisecond)
	}
}

func (g *guardRig) freeze(project string) (*agentv1.FreezeProjectsResponse, error) {
	res, err := g.agents.FreezeProjects(agentCtx(), connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: project, All: project == ""}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (g *guardRig) thaw(project string) (*agentv1.ThawProjectsResponse, error) {
	res, err := g.agents.ThawProjects(agentCtx(), connect.NewRequest(&agentv1.ThawProjectsRequest{Project: project, All: project == ""}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (g *guardRig) mustFreeze(t *testing.T, project string) {
	t.Helper()
	_, err := g.freeze(project)
	require.NoError(t, err)
}

func (g *guardRig) mustThaw(t *testing.T, project string) {
	t.Helper()
	_, err := g.thaw(project)
	require.NoError(t, err)
}

func (g *guardRig) frozenIDs(t *testing.T) []string {
	t.Helper()
	res, err := g.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{}))
	require.NoError(t, err)
	return res.Msg.FrozenProjectIds
}

func (g *guardRig) stop(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	res, err := g.agents.StopAgent(agentCtx(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id}))
	require.NoError(t, err)
	return res.Msg.Agent
}

// spawnQueued spawns a Sub-agent expected to be accepted without starting.
func (g *guardRig) spawnQueued(t *testing.T, caller agentHandle, name string) *orchestratorv1.TeamAgent {
	t.Helper()
	team, err := g.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{Name: name, Role: "coder", TaskPrompt: "work"})
	require.NoError(t, err)
	return team
}

// spawnTry spawns a Sub-agent with default details and returns the outcome.
func (g *guardRig) spawnTry(caller agentHandle, name string) (*orchestratorv1.TeamAgent, error) {
	return g.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{Name: name, Role: "coder", TaskPrompt: "work"})
}

func (g *guardRig) hasRun(team *orchestratorv1.TeamAgent) bool {
	_, err := os.Stat(filepath.Join(g.dumpDirOf(team.WorkingDirectory), "ready"))
	return err == nil
}

// roots starts count root agents R1..Rcount (the first one is the caller) in the project.
func (g *guardRig) roots(t *testing.T, project string, count int) []agentHandle {
	t.Helper()
	handles := make([]agentHandle, 0, count)
	for i := 1; i <= count; i++ {
		dir := g.repos[project]
		if i > 1 {
			dir = NewTempHome(t)
		}
		handles = append(handles, g.startRootIn(t, project, fmt.Sprintf("R%d", i), dir))
	}
	return handles
}

// chain returns R1 and its Sub-agents down to the given depth (index = Spawn Depth).
func (g *guardRig) chain(t *testing.T, project string, depth int) []agentHandle {
	t.Helper()
	chain := []agentHandle{g.startRoot(t, project, "R1")}
	for i := 1; i <= depth; i++ {
		sub, team := g.spawn(t, chain[i-1], fmt.Sprintf("h%d", i), "coder", "work", "")
		require.Equal(t, uint32(i), team.SpawnDepth)
		chain = append(chain, sub)
	}
	return chain
}

func (g *guardRig) branchExists(t *testing.T, project, branch string) bool {
	t.Helper()
	return strings.TrimSpace(gitOutput(t, g.repos[project], "branch", "--list", branch)) != ""
}

func (g *guardRig) listMessages(t *testing.T, project string) *orchestratorv1.ListMessagesResponse {
	t.Helper()
	res, err := g.messages.ListMessages(agentCtx(), connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: project}))
	require.NoError(t, err)
	return res.Msg
}

func (g *guardRig) sendMany(t *testing.T, token, target string, count int) {
	t.Helper()
	for i := 1; i <= count; i++ {
		require.NoError(t, g.send(token, target, fmt.Sprintf("message %d", i)))
	}
}

// counterAgent starts a program that appends a line to a file every 100 ms.
func (g *guardRig) counterAgent(t *testing.T, project, name string) (*agentv1.Agent, string) {
	t.Helper()
	file := filepath.Join(NewTempHome(t), "counter")
	req := shRequest(g.repos[project], g.ids[project], "while true; do echo tick >> "+file+"; echo tick; sleep 0.1; done")
	req.Name = name
	return g.rig.start(t, req), file
}

func lineCount(file string) int {
	content, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	return strings.Count(string(content), "\n")
}

func (g *guardRig) developerAgent(project, name string) (*agentv1.Agent, error) {
	req := shRequest(g.repos[project], g.ids[project], "sleep 300")
	req.Name = name
	return g.rig.tryStart(req)
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestGuardrails_US01_MaxSpawnDepth(t *testing.T) {
	t.Run("A root agent spawns a Sub-agent at depth 1", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		_, team := g.spawn(t, r1, "h1", "coder", "work", "")

		assert.Equal(t, uint32(1), team.SpawnDepth)
		assert.Contains(t, []string{"starting", "running"}, team.Status)
	})

	t.Run("A depth-1 agent spawns a Sub-agent at depth 2", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")

		chain := g.chain(t, "shop", 2)

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, chain[2].ID).Status)
		assert.Equal(t, uint32(2), g.get(t, chain[2].ID).SpawnDepth)
	})

	t.Run("A depth-2 agent is told to finish the task itself", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		chain := g.chain(t, "shop", 2)
		before := worktreeFolders(t, g.repos["shop"])

		_, err := g.spawnTry(chain[2], "h3")

		requireRefused(t, err, connect.CodeResourceExhausted, spawnDepthMessage)
		assert.Equal(t, before, worktreeFolders(t, g.repos["shop"]))
		assert.False(t, g.branchExists(t, "shop", "cajex/h3"))
		for _, a := range g.list(t, chain[2].Token) {
			assert.NotEqual(t, "h3", a.Name)
		}
	})

	t.Run("The depth check comes before the spawn details are checked", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		chain := g.chain(t, "shop", 2)

		_, err := g.trySpawn(chain[2].Token, &orchestratorv1.SpawnAgentRequest{Name: "h3", Role: "manager", TaskPrompt: "work"})

		requireRefused(t, err, connect.CodeResourceExhausted, spawnDepthMessage)
	})

	t.Run("A max spawn depth of 1 stops depth-1 agents", func(t *testing.T) {
		g := newGuardRig(t, "--max-spawn-depth", "1")
		g.project(t, "shop")
		chain := g.chain(t, "shop", 1)

		_, err := g.spawnTry(chain[1], "h2")

		requireRefused(t, err, connect.CodeResourceExhausted, "spawn depth limit reached: max 1")
	})

	t.Run("A max spawn depth of 0 means no limit", func(t *testing.T) {
		g := newGuardRig(t, "--max-spawn-depth", "0")
		g.project(t, "shop")
		chain := g.chain(t, "shop", 2)

		_, team := g.spawn(t, chain[2], "h3", "coder", "work", "")

		assert.Equal(t, uint32(3), team.SpawnDepth)
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestGuardrails_US02_ConcurrencyAndSpawnQueue(t *testing.T) {
	t.Run("A spawn below the concurrency cap starts at once", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		h1, _ := g.spawn(t, r1, "h1", "coder", "work", "")

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, h1.ID).Status)
	})

	t.Run("A spawn at the concurrency cap waits in the Spawn Queue", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)

		team := g.spawnQueued(t, roots[0], "h2")

		assert.Equal(t, "queued", team.Status)
		assert.Equal(t, uint32(1), team.QueuePosition)
		recorded := g.get(t, team.AgentId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, recorded.Status)
		assert.Equal(t, uint32(1), recorded.QueuePosition)
		assert.Contains(t, worktreeFolders(t, g.repos["shop"]), realPath(t, team.WorkingDirectory))
		assert.True(t, g.branchExists(t, "shop", "cajex/h2"))
		time.Sleep(500 * time.Millisecond)
		assert.False(t, g.hasRun(team), "the program of a queued agent has not started")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, g.get(t, team.AgentId).Status)
	})

	t.Run("Queued Sub-agents start in spawn order when places free up", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)
		h2 := g.spawnQueued(t, roots[0], "h2")
		h3 := g.spawnQueued(t, roots[0], "h3")
		require.Equal(t, uint32(1), h2.QueuePosition)
		require.Equal(t, uint32(2), h3.QueuePosition)

		g.stop(t, roots[1].ID)

		pollUntil(t, agentWait, "h2 to start", func() bool { return g.hasRun(h2) })
		g.waitStatus(t, h2.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		queued := g.waitStatus(t, h3.AgentId, agentv1.AgentStatus_AGENT_STATUS_QUEUED)
		assert.Equal(t, uint32(1), queued.QueuePosition)
		assert.False(t, g.hasRun(h3))
	})

	t.Run("One project's full Spawn Queue does not delay another project", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		g.project(t, "blog")
		shop := g.roots(t, "shop", 2)
		queued := g.spawnQueued(t, shop[0], "h2")
		require.Equal(t, "queued", queued.Status)
		b1 := g.startRoot(t, "blog", "B1")

		b2, _ := g.spawn(t, b1, "b2", "coder", "work", "")

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, b2.ID).Status)
	})

	t.Run("Stopping a queued Sub-agent removes it from the Spawn Queue", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)
		h2 := g.spawnQueued(t, roots[0], "h2")
		h3 := g.spawnQueued(t, roots[0], "h3")

		g.stop(t, h2.AgentId)

		stopped := g.waitStatus(t, h2.AgentId, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_STOPPED, stopped.ExitReason)
		assert.Nil(t, stopped.ExitCode)
		assert.False(t, g.hasRun(h2), "it never ran")
		next := g.get(t, h3.AgentId)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, next.Status)
		assert.Equal(t, uint32(1), next.QueuePosition)
	})

	t.Run("The Developer's own agent is never queued", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		g.roots(t, "shop", 2)

		own, err := g.developerAgent("shop", "mine")

		require.NoError(t, err)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.waitStatus(t, own.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING).Status)
		live := 0
		for _, a := range g.rig.list(t, g.ids["shop"]) {
			if a.Status == agentv1.AgentStatus_AGENT_STATUS_RUNNING || a.Status == agentv1.AgentStatus_AGENT_STATUS_STARTING {
				live++
			}
		}
		assert.Equal(t, 3, live)
	})

	t.Run("Frozen agents count as live", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)
		g.mustFreeze(t, "shop")
		g.waitStatus(t, roots[0].ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, roots[1].ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.mustThaw(t, "shop")

		team := g.spawnQueued(t, roots[0], "h3")

		assert.Equal(t, "queued", team.Status)
	})

	t.Run("A concurrency cap of 0 means no limit", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "0")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 3)

		h4, team := g.spawn(t, roots[0], "h4", "coder", "work", "")

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, h4.ID).Status)
		assert.Equal(t, uint32(0), team.QueuePosition)
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

func newRateTeam(t *testing.T, flags ...string) (*guardRig, agentHandle, agentHandle) {
	t.Helper()
	g := newGuardRig(t, append([]string{"--message-rate", "3"}, flags...)...)
	g.project(t, "shop")
	r1 := g.startRoot(t, "shop", "R1")
	h1, _ := g.spawn(t, r1, "H1", "coder", "build", "")
	return g, r1, h1
}

func TestGuardrails_US03_MessageRateLimit(t *testing.T) {
	t.Run("A message under the rate limit is delivered", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 2)

		require.NoError(t, g.send(r1.Token, h1.ID, "third"))

		assert.Equal(t, []string{"message 1", "message 2", "third"}, inboxBodies(g.read(t, h1.Token)))
	})

	t.Run("A message over the rate limit is refused and the project is flagged", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 3)

		err := g.send(r1.Token, h1.ID, "fourth")

		requireRefused(t, err, connect.CodeResourceExhausted, rateLimitMessage)
		assert.NotContains(t, inboxBodies(g.read(t, h1.Token)), "fourth")
		warning := g.listMessages(t, "shop").Warning
		require.NotNil(t, warning)
		assert.Equal(t, g.ids["shop"], warning.ProjectId)
		assert.Equal(t, uint32(1), warning.RefusedCount)
	})

	t.Run("The message rate limit is per project", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.project(t, "blog")
		blog := g.roots(t, "blog", 2)
		g.sendMany(t, r1.Token, h1.ID, 3)

		require.NoError(t, g.send(blog[0].Token, blog[1].ID, "hello"))

		assert.Equal(t, []string{"hello"}, inboxBodies(g.read(t, blog[1].Token)))
		assert.Nil(t, g.listMessages(t, "blog").Warning)
	})

	t.Run("Result reports are never refused or counted", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 3)

		_, err := g.orch.ReportResult(agentCtx(), bearer(h1.Token, &orchestratorv1.ReportResultRequest{Summary: "all done"}))

		require.NoError(t, err)
		inbox := g.read(t, r1.Token)
		require.Len(t, inbox, 1)
		assert.Equal(t, orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT, inbox[0].Kind)
		assert.Contains(t, inbox[0].Body, "all done")
	})

	t.Run("The Developer clears the rate-limit warning", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 3)
		require.Error(t, g.send(r1.Token, h1.ID, "fourth"))
		require.NotNil(t, g.listMessages(t, "shop").Warning)
		before := g.listMessages(t, "shop").Messages

		_, err := g.messages.ClearRateLimitWarning(agentCtx(), connect.NewRequest(&orchestratorv1.ClearRateLimitWarningRequest{Project: "shop"}))

		require.NoError(t, err)
		after := g.listMessages(t, "shop")
		assert.Nil(t, after.Warning)
		assert.Len(t, after.Messages, len(before))
		warnings, err := g.messages.ListRateLimitWarnings(agentCtx(), connect.NewRequest(&orchestratorv1.ListRateLimitWarningsRequest{}))
		require.NoError(t, err)
		assert.Empty(t, warnings.Msg.Warnings)
	})

	t.Run("A message rate limit of 0 means no limit", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t, "--message-rate", "0")

		g.sendMany(t, r1.Token, h1.ID, 30)

		assert.Len(t, g.read(t, h1.Token), 30)
		assert.Nil(t, g.listMessages(t, "shop").Warning)
	})
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestGuardrails_US04_FreezeAndThaw(t *testing.T) {
	t.Run("Freezing a project pauses all its agents", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1, file := g.counterAgent(t, "shop", "R1")
		h1, _ := g.counterAgent(t, "shop", "H1")
		pollUntil(t, agentWait, "the program to count", func() bool { return lineCount(file) >= 2 })

		res, err := g.freeze("shop")

		require.NoError(t, err)
		assert.Equal(t, uint32(2), res.AgentCount)
		g.waitStatus(t, r1.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, h1.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		time.Sleep(300 * time.Millisecond)
		baseline := lineCount(file)
		time.Sleep(700 * time.Millisecond)
		assert.Equal(t, baseline, lineCount(file), "a frozen program makes no progress")
		watcher := g.rig.watch(t, r1.AgentId)
		watcher.waitFor(t, "tick")
	})

	t.Run("Freezing all projects pauses every project with agents", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.project(t, "blog")
		a, _ := g.counterAgent(t, "shop", "S1")
		b, _ := g.counterAgent(t, "blog", "B1")

		_, err := g.freeze("")

		require.NoError(t, err)
		g.waitStatus(t, a.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, b.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
	})

	t.Run("Thawing a project resumes its agents", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1, file := g.counterAgent(t, "shop", "R1")
		h1, _ := g.counterAgent(t, "shop", "H1")
		g.mustFreeze(t, "shop")
		g.waitStatus(t, r1.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, h1.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		time.Sleep(300 * time.Millisecond)
		baseline := lineCount(file)

		res, err := g.thaw("shop")

		require.NoError(t, err)
		assert.Equal(t, uint32(2), res.AgentCount)
		g.waitStatus(t, r1.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		g.waitStatus(t, h1.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		pollUntil(t, agentWait, "the program to make progress again", func() bool { return lineCount(file) > baseline+2 })
	})

	t.Run("A frozen project accepts no new agent", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.mustFreeze(t, "shop")

		_, err := g.developerAgent("shop", "late")

		requireRefused(t, err, connect.CodeFailedPrecondition, "project is frozen")
	})

	t.Run("A frozen project accepts no spawn", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		g.mustFreeze(t, "shop")

		_, err := g.spawnTry(r1, "h1")

		requireRefused(t, err, connect.CodeFailedPrecondition, "project is frozen")
		assert.Equal(t, []string{realPath(t, g.repos["shop"])}, worktreeFolders(t, g.repos["shop"]))
		assert.False(t, g.branchExists(t, "shop", "cajex/h1"))
	})

	t.Run("A frozen project holds its Spawn Queue", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "1")
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		h2 := g.spawnQueued(t, r1, "h2")
		require.Equal(t, "queued", h2.Status)
		g.mustFreeze(t, "shop")

		g.stop(t, r1.ID)

		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		g.stayStatus(t, h2.AgentId, agentv1.AgentStatus_AGENT_STATUS_QUEUED, time.Second)
		assert.False(t, g.hasRun(h2))
		g.mustThaw(t, "shop")
		pollUntil(t, agentWait, "h2 to start", func() bool { return g.hasRun(h2) })
		g.waitStatus(t, h2.AgentId, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})

	t.Run("A frozen agent can be stopped", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		h1, _ := g.counterAgent(t, "shop", "H1")
		g.mustFreeze(t, "shop")
		g.waitStatus(t, h1.AgentId, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		g.stop(t, h1.AgentId)

		exited := g.waitStatus(t, h1.AgentId, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_STOPPED, exited.ExitReason)
	})

	t.Run("Freezing a project without agents marks it frozen", func(t *testing.T) {
		g := newGuardRig(t)
		projectID := g.project(t, "shop")

		g.mustFreeze(t, "shop")
		assert.Equal(t, []string{projectID}, g.frozenIDs(t))

		g.mustThaw(t, "shop")
		assert.Empty(t, g.frozenIDs(t))
	})

	t.Run("Freezing an unknown project is refused", func(t *testing.T) {
		g := newGuardRig(t)

		_, err := g.freeze("ghost")

		requireRefused(t, err, connect.CodeNotFound, "project not found")
	})

	t.Run("Thawing all when nothing is frozen changes nothing", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.startRoot(t, "shop", "R1")

		res, err := g.thaw("")

		require.NoError(t, err)
		assert.Equal(t, uint32(0), res.AgentCount)
		assert.Empty(t, g.frozenIDs(t))
	})
}

// ---- US-05 -----------------------------------------------------------------------------------

func TestGuardrails_US05_Configurable(t *testing.T) {
	t.Run("Defaults apply when nothing is chosen", func(t *testing.T) {
		g := newGuardRig(t)

		pollUntil(t, 5*time.Second, "the guardrail log line", func() bool {
			return strings.Contains(g.daemon.Stderr(), "max_spawn_depth=2 project_concurrency=6 message_rate_per_minute=20")
		})
	})

	t.Run("A start option wins over the environment setting", func(t *testing.T) {
		cfg := newGuardConfig("--max-spawn-depth", "3")
		cfg.env = []string{"CAJEX_MAX_SPAWN_DEPTH=1"}
		g := cfg.start(t)

		pollUntil(t, 5*time.Second, "the guardrail log line", func() bool {
			return strings.Contains(g.daemon.Stderr(), "max_spawn_depth=3")
		})
		assert.NotContains(t, g.daemon.Stderr(), "max_spawn_depth=1")
	})

	t.Run("The environment setting applies without a start option", func(t *testing.T) {
		cfg := newGuardConfig()
		cfg.env = []string{"CAJEX_MAX_SPAWN_DEPTH=1"}
		g := cfg.start(t)

		pollUntil(t, 5*time.Second, "the guardrail log line", func() bool {
			return strings.Contains(g.daemon.Stderr(), "max_spawn_depth=1")
		})
	})

	t.Run("A setting of 0 removes that limit", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "0")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 7)

		h8, team := g.spawn(t, roots[0], "h8", "coder", "work", "")

		assert.Contains(t, g.daemon.Stderr(), "project_concurrency=0")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, g.get(t, h8.ID).Status)
		assert.Equal(t, uint32(0), team.QueuePosition)
	})

	for _, value := range []string{"-1", "many"} {
		t.Run(fmt.Sprintf("A setting that is not a whole number of zero or more (%q) stops the Daemon", value), func(t *testing.T) {
			home := NewTempHome(t)

			res := RunCLI(t, nil, "daemon", "--home", home, "--database", "file::memory:", "--project-concurrency="+value)

			assert.NotEqual(t, 0, res.ExitCode)
			assert.Contains(t, res.Stderr, "project concurrency")
		})
	}
}

// ---- US-06 -----------------------------------------------------------------------------------

func (g *guardRig) launch(t *testing.T) *screen {
	t.Helper()
	return launchTUI(t, &launchOptions{handle: g.daemon, width: 140, height: 40, executablePath: BinaryPath})
}

func lineHasAll(lines []string, parts ...string) bool {
	for _, line := range lines {
		all := true
		for _, part := range parts {
			if !strings.Contains(line, part) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

func (s *screen) waitLine(lines func() []string, parts ...string) {
	s.t.Helper()
	s.waitFor(tuiShowsWithin, fmt.Sprintf("a line with %q", parts), func() bool { return lineHasAll(lines(), parts...) })
}

func TestGuardrails_US06_TerminalUI(t *testing.T) {
	t.Run("A queued agent shows its queue position", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)
		g.spawnQueued(t, roots[0], "h2")

		s := g.launch(t)

		s.waitLine(s.middle, "QUEUE", "h2", "#1")
	})

	t.Run("A frozen agent and its project are marked", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.startRoot(t, "shop", "R1")
		g.mustFreeze(t, "shop")

		s := g.launch(t)

		s.waitMatch(s.middle, agentRowPattern("FROZEN", "R1"))
		s.waitLine(s.rail, "shop", "‖")
	})

	t.Run("The freeze key toggles the selected project", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		s := g.launch(t)
		s.waitMatch(s.middle, agentRowPattern("RUN", "R1"))

		s.typeText("f")
		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		s.waitStatus("froze shop")

		s.typeText("f")
		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})

	t.Run("The kill switch key freezes all projects", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.project(t, "blog")
		a := g.startRoot(t, "shop", "S1")
		b := g.startRoot(t, "blog", "B1")
		s := g.launch(t)
		s.waitMatch(s.rail, railRowPattern("●", "shop", 1))
		s.waitMatch(s.rail, railRowPattern("●", "blog", 1))

		s.typeText("F")

		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, b.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
	})

	t.Run("The messages view shows the project's messages and result reports", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		require.NoError(t, g.send(r1.Token, h1.ID, "use JWT"))
		_, err := g.orch.ReportResult(agentCtx(), bearer(h1.Token, &orchestratorv1.ReportResultRequest{Summary: "login done"}))
		require.NoError(t, err)
		s := g.launch(t)
		s.waitMatch(s.rail, railRowPattern("●", "shop", 2))

		s.typeText("v")

		s.waitShows("use JWT")
		s.waitShows("login done")
		pane := joined(s.preview())
		assert.Less(t, strings.Index(pane, "use JWT"), strings.Index(pane, "login done"), "oldest first")
		assert.Contains(t, pane, "R1")
		assert.Contains(t, pane, "H1")
		assert.Equal(t, []string{"use JWT"}, inboxBodies(g.read(t, h1.Token)), "reading the view does not mark messages read")
	})

	t.Run("The rate-limit warning stays visible until cleared", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 3)
		require.Error(t, g.send(r1.Token, h1.ID, "fourth"))

		s := g.launch(t)

		s.waitStatus("rate limit hit in shop")
		s.waitLine(s.rail, "shop", "!")

		s.typeText("c")

		s.waitFor(tuiShowsWithin, "the warning to be gone", func() bool {
			return !strings.Contains(s.statusBar(), "rate limit hit")
		})
		assert.Nil(t, g.listMessages(t, "shop").Warning)
	})
}

// ---- US-07 -----------------------------------------------------------------------------------

func TestGuardrails_US07_CommandLine(t *testing.T) {
	t.Run("Freeze and thaw one project from the command line", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")

		frozen := RunCLI(t, cliEnv(g.daemon), "freeze", "--project", "shop")

		require.Equal(t, 0, frozen.ExitCode, "stderr: %s", frozen.Stderr)
		assert.Contains(t, frozen.Stdout, "frozen 1 agent(s) in 1 project(s)")
		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		thawed := RunCLI(t, cliEnv(g.daemon), "thaw", "--project", "shop")
		require.Equal(t, 0, thawed.ExitCode, "stderr: %s", thawed.Stderr)
		assert.Contains(t, thawed.Stdout, "thawed 1 agent(s) in 1 project(s)")
		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})

	t.Run("Freeze and thaw all projects from the command line", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		g.project(t, "blog")
		a := g.startRoot(t, "shop", "S1")
		b := g.startRoot(t, "blog", "B1")

		frozen := RunCLI(t, cliEnv(g.daemon), "freeze", "--all")

		require.Equal(t, 0, frozen.ExitCode, "stderr: %s", frozen.Stderr)
		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		g.waitStatus(t, b.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)
		thawed := RunCLI(t, cliEnv(g.daemon), "thaw", "--all")
		require.Equal(t, 0, thawed.ExitCode, "stderr: %s", thawed.Stderr)
		g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		g.waitStatus(t, b.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	})

	t.Run("The freeze command needs exactly one target", func(t *testing.T) {
		home := NewTempHome(t)

		for _, args := range [][]string{{"freeze"}, {"freeze", "--project", "shop", "--all"}} {
			res := RunCLI(t, []string{"CAJEX_HOME=" + home}, args...)

			assert.Equal(t, 2, res.ExitCode, "args %v", args)
			assert.NotEmpty(t, res.Stderr, "args %v", args)
		}
	})

	t.Run("Listing a project's messages shows the warning", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		require.NoError(t, g.send(r1.Token, h1.ID, "use JWT"))
		_, err := g.orch.ReportResult(agentCtx(), bearer(h1.Token, &orchestratorv1.ReportResultRequest{Summary: "login done"}))
		require.NoError(t, err)
		g.sendMany(t, r1.Token, h1.ID, 2)
		require.Error(t, g.send(r1.Token, h1.ID, "refused one"))

		res := RunCLI(t, cliEnv(g.daemon), "messages", "shop")

		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Contains(t, res.Stdout, "from R1")
		assert.Contains(t, res.Stdout, "to H1")
		assert.Contains(t, res.Stdout, "result report from H1")
		assert.Less(t, strings.Index(res.Stdout, "use JWT"), strings.Index(res.Stdout, "login done"), "oldest first")
		assert.Contains(t, res.Stdout, "1 message(s) refused")
		assert.NotContains(t, res.Stdout, "refused one\n", "the refused message is not listed")
	})

	t.Run("Clearing the warning from the command line", func(t *testing.T) {
		g, r1, h1 := newRateTeam(t)
		g.sendMany(t, r1.Token, h1.ID, 3)
		require.Error(t, g.send(r1.Token, h1.ID, "fourth"))

		res := RunCLI(t, cliEnv(g.daemon), "messages", "shop", "--clear-warning")

		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		assert.Contains(t, res.Stdout, "warning cleared")
		assert.Nil(t, g.listMessages(t, "shop").Warning)
	})

	t.Run("The agent list shows queued and frozen agents", func(t *testing.T) {
		g := newGuardRig(t, "--project-concurrency", "2")
		g.project(t, "shop")
		roots := g.roots(t, "shop", 2)
		h2 := g.spawnQueued(t, roots[0], "h2")
		g.mustFreeze(t, "shop")
		g.waitStatus(t, roots[0].ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		res := RunCLI(t, cliEnv(g.daemon), "agent", "list", "--project", g.ids["shop"])

		require.Equal(t, 0, res.ExitCode, "stderr: %s", res.Stderr)
		var queuedLine, frozenLine string
		for _, line := range strings.Split(res.Stdout, "\n") {
			switch {
			case strings.Contains(line, h2.AgentId):
				queuedLine = line
			case strings.Contains(line, roots[0].ID):
				frozenLine = line
			}
		}
		assert.Contains(t, queuedLine, "queued")
		assert.Regexp(t, regexp.MustCompile(`#1\b`), queuedLine)
		assert.Contains(t, frozenLine, "frozen")
	})
}

// ---- US-08 -----------------------------------------------------------------------------------

func TestGuardrails_US08_TidyEndings(t *testing.T) {
	t.Run("Launch files are removed when an agent ends", func(t *testing.T) {
		g := newGuardRig(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		files := filepath.Join(g.daemon.Home, "agents", r1.ID)
		require.DirExists(t, files)

		g.stop(t, r1.ID)

		g.waitStatus(t, r1.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		pollUntil(t, agentWait, "the launch files to be removed", func() bool {
			_, err := os.Stat(files)
			return os.IsNotExist(err)
		})
	})

	t.Run("Launch files of agents interrupted by a restart are removed", func(t *testing.T) {
		cfg := newGuardConfig()
		cfg.fileDB = true
		g := cfg.start(t)
		g.project(t, "shop")
		r1 := g.startRoot(t, "shop", "R1")
		if pid, err := os.ReadFile(filepath.Join(g.dumpDirOf(r1.Directory), "pid")); err == nil {
			var value int
			if _, scanErr := fmt.Sscanf(string(pid), "%d", &value); scanErr == nil && value > 0 {
				killGroupOnCleanup(t, value)
				t.Cleanup(func() { _ = syscall.Kill(value, syscall.SIGKILL) })
			}
		}
		files := filepath.Join(g.daemon.Home, "agents", r1.ID)
		require.DirExists(t, files)
		g.daemon.Kill(t)

		restarted := cfg.start(t)

		pollUntil(t, agentWait, "the launch files to be removed", func() bool {
			_, err := os.Stat(files)
			return os.IsNotExist(err)
		})
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, restarted.rig.get(t, r1.ID).ExitReason)
	})
}
