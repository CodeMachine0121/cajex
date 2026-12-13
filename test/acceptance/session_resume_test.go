//go:build acceptance

package acceptance

// Acceptance tests of Agent Session Resume and Delete Project (.sdd/2026-12-13-agent-session-resume/PRD.md,
// US-01 .. US-04), one subtest per Gherkin scenario.
//
// Black-box: the Daemon is the built binary on a file record store in a home kept across restarts
// ("cajex daemon stop" / a SIGKILL, then "cajex daemon start" on the same home). It is driven only through its public
// entry points: Connect-RPC (AgentService.ResumeAgent, ListAgents, ProjectService.UnregisterProject, …), the command
// line ("cajex agent resume", "cajex project remove") and the Terminal UI (tui.New, as workspace_test.go drives it).
// Claude Code and Junie are stand-in programs on the Daemon's PATH that record, for every launch, the arguments, the
// Agent Token and the process id they were started with, so "--session-id <id>" on the first launch and
// "--resume <same id>" without the task on a resume are observable from outside.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
	shellv1 "github.com/CodeMachine0121/cajex/gen/cajex/shell/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/shell/v1/shellv1connect"
)

const (
	// endByItself, given as an extra option of an agent, makes the stand-in program end on its own (exit 0).
	endByItself = "end-by-itself"

	notResumable     = "cannot be resumed"
	projectNotOpen   = "the project is not open"
	folderGone       = "folder is gone"
	activeAgentsLeft = "project shop still has active agents; stop them first"

	keyCtrlD = "\x04"
	keyCtrlR = "\x12"
)

// sessionStandIn stands in for every Agent Program (claude, junie, opencode, agy, codex on the Daemon's PATH). Every launch is recorded in a new folder
// $CAJEX_DUMP_DIR/<its folder's name>/run-<n>/ (n counts from 1): its arguments (one per line), its Agent Token, its
// process id and, last, a "ready" marker; the launch is also appended to $CAJEX_DUMP_DIR/launches (one
// "<folder name> run-<n>" line per launch, in launch order). Then it waits, or ends at once when told to end by itself.
const sessionStandIn = `#!/bin/sh
d="$CAJEX_DUMP_DIR/$(basename "$PWD")"
mkdir -p "$d"
n=1
while ! mkdir "$d/run-$n" 2>/dev/null; do n=$((n+1)); done
r="$d/run-$n"
: > "$r/args"
for a in "$@"; do printf '%s\n' "$a" >> "$r/args"; done
printf '%s' "$CAJEX_AGENT_TOKEN" > "$r/token"
printf '%s' "$$" > "$r/pid"
touch "$r/ready"
printf '%s run-%s\n' "$(basename "$PWD")" "$n" >> "$CAJEX_DUMP_DIR/launches"
case "$*" in
  *` + endByItself + `*) exit 0 ;;
esac
exec sleep 300
`

// ---- rig ---------------------------------------------------------------------------------------

// resumeRig is a Daemon on a file record store whose home, environment and flags are kept, so it can be stopped,
// killed and started again on the same records. Claude Code and Junie are the session stand-in.
type resumeRig struct {
	home     string
	userHome string
	dump     string
	env      []string
	flags    []string

	daemon   *Daemon
	agents   agentv1connect.AgentServiceClient
	projects projectv1connect.ProjectServiceClient
	orch     orchestratorv1connect.OrchestratorServiceClient
	messages orchestratorv1connect.MessageServiceClient
	shells   shellv1connect.ShellServiceClient

	repos map[string]string
	ids   map[string]string
}

// launchRecord is one launch of an agent's program, as the stand-in recorded it.
type launchRecord struct {
	Arguments []string
	Token     string
}

func newResumeRig(t *testing.T, flags ...string) *resumeRig {
	t.Helper()
	bin, dump := NewTempHome(t), NewTempHome(t)
	for _, name := range []string{"claude", "junie", "opencode", "agy", "codex"} {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte(sessionStandIn), 0o700)) // #nosec G306 -- a program the test runs
	}
	userHome := NewTempHome(t)
	r := &resumeRig{
		home:     NewTempHome(t),
		userHome: userHome,
		dump:     dump,
		env: []string{
			"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
			"CAJEX_DUMP_DIR=" + dump,
			"CLAUDE_CONFIG_DIR=" + NewTempHome(t),
			"SHELL=/bin/sh",
			"HOME=" + userHome,
		},
		flags: flags,
		repos: map[string]string{},
		ids:   map[string]string{},
	}
	// Registered first, so it runs last: whatever a killed Daemon left running is gone after the test.
	t.Cleanup(func() { r.killRecordedPrograms() })
	r.start(t)
	return r
}

// start starts the Daemon on the rig's home, record store and flags, and connects the clients to it.
func (r *resumeRig) start(t *testing.T) {
	t.Helper()
	args := append([]string{"--home", r.home}, r.flags...)
	r.daemon = StartDaemon(t, WithHome(r.home), WithEnv(r.env...), WithArgs(args...))
	r.agents = NewClient(r.daemon, agentv1connect.NewAgentServiceClient)
	r.projects = NewClient(r.daemon, projectv1connect.NewProjectServiceClient)
	r.orch = NewClient(r.daemon, orchestratorv1connect.NewOrchestratorServiceClient)
	r.messages = NewClient(r.daemon, orchestratorv1connect.NewMessageServiceClient)
	r.shells = NewClient(r.daemon, shellv1connect.NewShellServiceClient)
}

// stopAndStart is "the Daemon is stopped and started again".
func (r *resumeRig) stopAndStart(t *testing.T) {
	t.Helper()
	require.Equal(t, 0, r.daemon.Stop(t), "cajex daemon stop")
	r.start(t)
}

// killAndStart is "the Daemon ends without stopping its agents and is started again".
func (r *resumeRig) killAndStart(t *testing.T) {
	t.Helper()
	r.daemon.Kill(t)
	r.start(t)
}

// killRecordedPrograms kills every program (and its group) a stand-in recorded.
func (r *resumeRig) killRecordedPrograms() {
	files, _ := filepath.Glob(filepath.Join(r.dump, "*", "run-*", "pid"))
	for _, file := range files {
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if pid, err := strconv.Atoi(strings.TrimSpace(string(content))); err == nil && pid > 0 {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

// project registers a repository called name and opens it.
func (r *resumeRig) project(t *testing.T, name string) {
	t.Helper()
	repo := newNamedRepo(t, name)
	registered := mustRegister(t, r.projects, repo, nil)
	_, err := openProject(r.projects, name)
	require.NoError(t, err)
	r.repos[name] = repo
	r.ids[name] = registered.GetProjectId()
}

// open opens the project unless it already is.
func (r *resumeRig) open(t *testing.T, name string) {
	t.Helper()
	if getProject(t, r.projects, name).GetOpen() {
		return
	}
	_, err := openProject(r.projects, name)
	require.NoError(t, err)
}

// close closes the project unless it already is.
func (r *resumeRig) close(t *testing.T, name string) {
	t.Helper()
	if !getProject(t, r.projects, name).GetOpen() {
		return
	}
	_, err := closeProject(r.projects, name)
	require.NoError(t, err)
}

// root starts a Root Agent of the project in dir on the program ("" is the Default Agent Program, Claude Code) and
// waits for its first launch.
func (r *resumeRig) root(t *testing.T, project, name, dir, program string, options ...string) agentHandle {
	t.Helper()
	res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: r.ids[project], Name: name, WorkingDirectory: dir, Command: program, Args: options,
	}))
	require.NoError(t, err)
	launch := r.waitLaunch(t, dir, 1)
	return agentHandle{ID: res.Msg.GetAgent().GetAgentId(), Name: name, Directory: dir, Token: launch.Token}
}

// lead starts Root Agent "lead" on Claude Code in the project's folder.
func (r *resumeRig) lead(t *testing.T, project string) agentHandle {
	t.Helper()
	return r.root(t, project, "lead", r.repos[project], "")
}

// spawn has the caller spawn a Sub-agent (its own worktree) with the task; it does not wait for it to start.
func (r *resumeRig) spawn(t *testing.T, caller agentHandle, name, task string) *orchestratorv1.TeamAgent {
	t.Helper()
	return r.spawnOnProgram(t, caller, name, task, "")
}

// spawnOnProgram spawns a Sub-agent on the Agent Program ("" is the default); it does not wait for it to start.
func (r *resumeRig) spawnOnProgram(t *testing.T, caller agentHandle, name, task, program string) *orchestratorv1.TeamAgent {
	t.Helper()
	res, err := r.orch.SpawnAgent(agentCtx(), bearer(caller.Token, &orchestratorv1.SpawnAgentRequest{
		Name: name, Role: "coder", TaskPrompt: task, Program: program,
	}))
	require.NoError(t, err)
	return res.Msg.GetAgent()
}

// spawnRunning spawns a Sub-agent and waits for its first launch.
func (r *resumeRig) spawnRunning(t *testing.T, caller agentHandle, name, task string) agentHandle {
	t.Helper()
	team := r.spawn(t, caller, name, task)
	launch := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
	return agentHandle{ID: team.GetAgentId(), Name: name, Directory: team.GetWorkingDirectory(), Token: launch.Token}
}

func (r *resumeRig) runDir(dir string, n int) string {
	return filepath.Join(r.dump, filepath.Base(dir), "run-"+strconv.Itoa(n))
}

// launched reports whether the program in dir has been launched n times.
func (r *resumeRig) launched(dir string, n int) bool {
	_, err := os.Stat(filepath.Join(r.runDir(dir, n), "ready"))
	return err == nil
}

// waitLaunch waits for the n-th launch of the program in dir and returns what it was started with.
func (r *resumeRig) waitLaunch(t *testing.T, dir string, n int) launchRecord {
	t.Helper()
	pollUntil(t, agentWait, "launch "+strconv.Itoa(n)+" of the program in "+dir, func() bool { return r.launched(dir, n) })
	run := r.runDir(dir, n)
	return launchRecord{Arguments: dumpedArguments(t, run), Token: readDumpFile(t, run, "token")}
}

func (r *resumeRig) get(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	res, err := r.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
	require.NoError(t, err)
	return res.Msg.GetAgent()
}

// listed is the agent as ListAgents (every project) lists it; nil when it is not listed.
func (r *resumeRig) listed(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	for _, a := range r.listAll(t) {
		if a.GetAgentId() == id {
			return a
		}
	}
	return nil
}

func (r *resumeRig) listAll(t *testing.T) []*agentv1.Agent {
	t.Helper()
	res, err := r.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{}))
	require.NoError(t, err)
	return res.Msg.GetAgents()
}

// mustListed is the agent as ListAgents lists it.
func (r *resumeRig) mustListed(t *testing.T, id string) *agentv1.Agent {
	t.Helper()
	a := r.listed(t, id)
	require.NotNil(t, a, "agent %s is not listed", id)
	return a
}

func (r *resumeRig) waitStatus(t *testing.T, id string, status agentv1.AgentStatus) *agentv1.Agent {
	t.Helper()
	var last *agentv1.Agent
	pollUntil(t, agentWait, "agent "+id+" to be "+status.String(), func() bool {
		res, err := r.agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
		if err != nil {
			return false
		}
		last = res.Msg.GetAgent()
		return last.GetStatus() == status
	})
	return last
}

func (r *resumeRig) tryResumeProject(project string) ([]*agentv1.ResumedAgent, error) {
	res, err := r.agents.ResumeProject(agentCtx(), connect.NewRequest(&agentv1.ResumeProjectRequest{Project: project}))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetAgents(), nil
}

// resumeProject resumes the project as the Developer and returns what happened to each agent it considered.
func (r *resumeRig) resumeProject(t *testing.T, project string) []*agentv1.ResumedAgent {
	t.Helper()
	result, err := r.tryResumeProject(project)
	require.NoError(t, err)
	return result
}

// launchOrder is the folder names of the launches, in the order the programs started.
func (r *resumeRig) launchOrder(t *testing.T) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(r.dump, "launches"))
	require.NoError(t, err)
	return strings.Split(strings.TrimRight(string(content), "\n"), "\n")
}

// outcomeOf is what the resume did with the agent; it fails the test when the result does not list the agent.
func outcomeOf(t *testing.T, result []*agentv1.ResumedAgent, id string) *agentv1.ResumedAgent {
	t.Helper()
	for _, entry := range result {
		if entry.GetAgent().GetAgentId() == id {
			return entry
		}
	}
	t.Fatalf("the resume result does not list agent %s: %v", id, result)
	return nil
}

// indexInResult is the place of the agent in the resume result, or -1.
func indexInResult(result []*agentv1.ResumedAgent, id string) int {
	for i, entry := range result {
		if entry.GetAgent().GetAgentId() == id {
			return i
		}
	}
	return -1
}

func (r *resumeRig) stopAgent(t *testing.T, id string) {
	t.Helper()
	_, err := r.agents.StopAgent(agentCtx(), connect.NewRequest(&agentv1.StopAgentRequest{AgentId: id}))
	require.NoError(t, err)
	r.waitStatus(t, id, agentv1.AgentStatus_AGENT_STATUS_EXITED)
}

func (r *resumeRig) freeze(t *testing.T, project string) {
	t.Helper()
	_, err := r.agents.FreezeProjects(agentCtx(), connect.NewRequest(&agentv1.FreezeProjectsRequest{Project: project}))
	require.NoError(t, err)
}

// projectListed reports whether ListProjects still lists the project.
func (r *resumeRig) projectListed(t *testing.T, name string) bool {
	t.Helper()
	return findByName(listProjects(t, r.projects), name) != nil
}

// messagesOf lists the messages of a project (by id or name); a project that is not known lists none.
func (r *resumeRig) messagesOf(t *testing.T, project string) []*orchestratorv1.ProjectMessage {
	t.Helper()
	res, err := r.messages.ListMessages(agentCtx(), connect.NewRequest(&orchestratorv1.ListMessagesRequest{Project: project}))
	if err != nil {
		require.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "listing the messages: %v", err)
		return nil
	}
	return res.Msg.GetMessages()
}

func (r *resumeRig) cliEnv() []string { return []string{"CAJEX_HOME=" + r.home} }

// sessionOf is the conversation the program was started on: the value after "--session-id".
func sessionOf(t *testing.T, launch launchRecord) string {
	t.Helper()
	at := indexOf(launch.Arguments, "--session-id")
	require.GreaterOrEqual(t, at, 0, "a Claude Code agent is started on a conversation it is given; arguments: %v", launch.Arguments)
	require.Less(t, at+1, len(launch.Arguments), "arguments: %v", launch.Arguments)
	require.NotEmpty(t, launch.Arguments[at+1])
	return launch.Arguments[at+1]
}

// requireContinues checks the launch continues the conversation and is not given a task again.
func requireContinues(t *testing.T, launch launchRecord, session string, task string) {
	t.Helper()
	requireFollowedBy(t, launch.Arguments, "--resume", session)
	assert.NotContains(t, launch.Arguments, "--session-id", "a resume does not start another conversation")
	assert.NotContains(t, launch.Arguments, "--", "a resume is given no task")
	if task != "" {
		assert.NotContains(t, strings.Join(launch.Arguments, "\n"), task, "the first task is not given again")
	}
}

// requireResumable checks the agent is listed as exited and resumable.
func requireResumable(t *testing.T, a *agentv1.Agent) {
	t.Helper()
	assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, a.GetStatus())
	assert.True(t, a.GetResumable(), "agent %s should be resumable (exit reason %s)", a.GetName(), a.GetExitReason())
}

// forgetProgramSession makes an agent's record look like one written before conversations were remembered: a store
// from before this change gains the column empty.
func forgetProgramSession(t *testing.T, database, agentID string) {
	t.Helper()
	store, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	require.NoError(t, err)
	require.True(t, store.Migrator().HasColumn("agents", "program_session_id"), "the store remembers agents' conversations")
	updated := store.Table("agents").Where("id = ?", agentID).Update("program_session_id", "")
	require.NoError(t, updated.Error)
	require.Equal(t, int64(1), updated.RowsAffected)
	sqlDB, err := store.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
}

// beginDelete opens the Project Switcher in the window, highlights the project and asks to delete it.
func beginDelete(w *window, name string) {
	w.t.Helper()
	w.ctrlP()
	w.waitShows("Projects")
	w.typeText(name)
	w.raw(keyCtrlD)
	w.waitShows("Delete project " + name)
}

// ---- US-01 -------------------------------------------------------------------------------------

func TestSessionResume_US01_FormerlyActiveAgentsAreResumable(t *testing.T) {
	t.Run("A running agent is resumable after the Daemon is stopped and started again", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		listed := r.mustListed(t, lead.ID)
		requireResumable(t, listed)
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED, listed.GetExitReason())
	})

	t.Run("A running agent is resumable after the Daemon went away without stopping", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.killAndStart(t)

		listed := r.mustListed(t, lead.ID)
		requireResumable(t, listed)
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, listed.GetExitReason())
	})

	t.Run("A frozen agent is resumable after a restart", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.freeze(t, "shop")
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

		r.stopAndStart(t)

		requireResumable(t, r.mustListed(t, lead.ID))
	})

	t.Run("An agent of a program that cannot resume stays interrupted", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		rev := r.root(t, "shop", "rev", r.repos["shop"], "junie")
		r.waitStatus(t, rev.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		listed := r.mustListed(t, rev.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.False(t, listed.GetResumable())
		r.open(t, "shop")
		w := openWindow(t, r.daemon)
		w.waitTile("rev")
		w.waitTitle("rev", notResumable)
	})

	t.Run("An agent the Developer stopped is not resumable", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAgent(t, lead.ID)

		r.stopAndStart(t)

		listed := r.mustListed(t, lead.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_STOPPED, listed.GetExitReason())
		assert.False(t, listed.GetResumable())
	})

	t.Run("An agent that ended on its own is not resumable", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.root(t, "shop", "lead", r.repos["shop"], "", endByItself)
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)

		r.stopAndStart(t)

		listed := r.mustListed(t, lead.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_PROCESS_EXITED, listed.GetExitReason())
		assert.False(t, listed.GetResumable())
	})

	t.Run("An agent recorded before this change is not resumable", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		old := r.root(t, "shop", "old", r.repos["shop"], "")
		r.waitStatus(t, old.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.daemon.Kill(t)
		forgetProgramSession(t, filepath.Join(r.home, "cajex.db"), old.ID)

		r.start(t)

		listed := r.mustListed(t, old.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, listed.GetExitReason())
		assert.False(t, listed.GetResumable())
	})
}

// ---- US-02 -------------------------------------------------------------------------------------

func TestSessionResume_US02_ResumeAProject(t *testing.T) {
	t.Run("Resuming a Project returns each agent to the same conversation in the same folder", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		session := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		entry := outcomeOf(t, result, lead.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, entry.GetOutcome(), "the result lists lead as resumed")
		running := r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		assert.Equal(t, "lead", running.GetName())
		assert.Equal(t, lead.Directory, running.GetWorkingDirectory())
		assert.False(t, running.GetResumable(), "a running agent is not resumable")
		requireContinues(t, r.waitLaunch(t, lead.Directory, 2), session, "")
	})

	t.Run("A resumed Sub-agent keeps its place in the team", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		session := sessionOf(t, r.waitLaunch(t, coder.Directory, 1))
		before := r.get(t, coder.ID)
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		leadNow, coderNow := r.waitLaunch(t, lead.Directory, 2), r.waitLaunch(t, coder.Directory, 2)
		assert.Less(t, indexInResult(result, lead.ID), indexInResult(result, coder.ID), "lead is handled before coder")
		order := r.launchOrder(t)
		assert.Less(t, indexOf(order, filepath.Base(lead.Directory)+" run-2"), indexOf(order, filepath.Base(coder.Directory)+" run-2"),
			"lead is started before coder; launches: %v", order)
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		running := r.waitStatus(t, coder.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		assert.Equal(t, lead.ID, running.GetParentAgentId())
		assert.Equal(t, before.GetRole(), running.GetRole())
		assert.Equal(t, before.GetSpawnDepth(), running.GetSpawnDepth())
		assert.Equal(t, coder.Directory, running.GetWorkingDirectory())
		requireContinues(t, coderNow, session, "build-the-cart")
		require.NotEmpty(t, coderNow.Token, "a resumed agent is given an Agent Token")

		_, err := r.orch.SendMessage(agentCtx(), bearer(coderNow.Token, &orchestratorv1.SendMessageRequest{TargetAgentId: lead.ID, Body: "hello lead"}))
		require.NoError(t, err, "coder can send a message to lead")
		reported, err := r.orch.ReportResult(agentCtx(), bearer(coderNow.Token, &orchestratorv1.ReportResultRequest{Summary: "cart built"}))
		require.NoError(t, err, "coder can report its result to lead")
		assert.Equal(t, lead.ID, reported.Msg.GetParentAgentId())
		inbox, err := r.orch.ReadInbox(agentCtx(), bearer(leadNow.Token, &orchestratorv1.ReadInboxRequest{}))
		require.NoError(t, err)
		assert.Contains(t, inboxBodies(inbox.Msg.GetMessages()), "hello lead")

		_, err = r.agents.StopAgent(agentCtx(), bearer(leadNow.Token, &agentv1.StopAgentRequest{AgentId: coder.ID}))
		require.NoError(t, err, "lead can stop coder")
		r.waitStatus(t, coder.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
	})

	t.Run("An agent that cannot be resumed is skipped and reported", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		rev := r.root(t, "shop", "rev", NewTempHome(t), "junie")
		r.waitStatus(t, rev.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.killAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		listed := r.mustListed(t, rev.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, listed.GetExitReason())
		assert.False(t, r.launched(rev.Directory, 2), "rev's program is not started again")
		entry := outcomeOf(t, result, rev.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, entry.GetOutcome())
		assert.Contains(t, entry.GetReason(), notResumable)
	})

	t.Run("An agent whose folder is gone is skipped and reported", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		r.stopAndStart(t)
		r.open(t, "shop")
		require.NoError(t, os.RemoveAll(coder.Directory))

		result := r.resumeProject(t, "shop")

		entry := outcomeOf(t, result, coder.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, entry.GetOutcome())
		assert.Contains(t, entry.GetReason(), folderGone)
		requireResumable(t, r.mustListed(t, coder.ID))
		assert.False(t, r.launched(coder.Directory, 2), "coder's program is not started again")
	})

	t.Run("Agents beyond the Concurrency Cap wait in the Spawn Queue", func(t *testing.T) {
		r := newResumeRig(t, "--project-concurrency", "0")
		r.project(t, "shop")
		handles := []agentHandle{
			r.root(t, "shop", "a", NewTempHome(t), ""),
			r.root(t, "shop", "b", NewTempHome(t), ""),
			r.root(t, "shop", "c", NewTempHome(t), ""),
		}
		sessions := map[string]string{}
		for _, h := range handles {
			sessions[h.ID] = sessionOf(t, r.waitLaunch(t, h.Directory, 1))
		}
		r.flags = []string{"--project-concurrency", "2"}
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		var running []agentHandle
		var queued *agentHandle
		for i, h := range handles {
			switch outcomeOf(t, result, h.ID).GetOutcome() {
			case agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED:
				running = append(running, h)
			case agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED:
				queued = &handles[i]
			}
		}
		require.Len(t, running, 2, "two of them are resumed: %v", result)
		require.NotNil(t, queued, "the third is queued: %v", result)
		for _, h := range running {
			r.waitStatus(t, h.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		}
		waiting := r.mustListed(t, queued.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, waiting.GetStatus())
		assert.Equal(t, uint32(1), waiting.GetQueuePosition())
		assert.False(t, r.launched(queued.Directory, 2), "the queued agent's program has not started yet")

		r.stopAgent(t, running[0].ID)

		r.waitStatus(t, queued.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		requireContinues(t, r.waitLaunch(t, queued.Directory, 2), sessions[queued.ID], "")
	})

	t.Run("A closed Project is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAndStart(t)
		r.close(t, "shop")

		_, err := r.tryResumeProject("shop")

		requireRefused(t, err, connect.CodeFailedPrecondition, projectNotOpen)
		requireResumable(t, r.mustListed(t, lead.ID))
		assert.False(t, r.launched(lead.Directory, 2), "the program is not started again")
	})

	t.Run("A Project with nothing to resume", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAgent(t, lead.ID)
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")
		cli := RunCLI(t, r.cliEnv(), "project", "resume", "shop")

		for _, entry := range result {
			assert.NotEqual(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, entry.GetOutcome(), "nothing is resumed: %v", result)
			assert.NotEqual(t, agentv1.ResumeOutcome_RESUME_OUTCOME_QUEUED, entry.GetOutcome(), "nothing is queued: %v", result)
		}
		require.Equal(t, 0, cli.ExitCode, "cajex project resume: stderr: %s", cli.Stderr)
		assert.Contains(t, cli.Stdout, "no agent to resume")
		time.Sleep(time.Second) // give a wrongly started program the time to start
		assert.False(t, r.launched(lead.Directory, 2), "nothing is started")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, r.get(t, lead.ID).GetStatus())
	})

	t.Run("Running agents are left alone", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		first := r.root(t, "shop", "first", r.repos["shop"], "")
		coder := r.spawnRunning(t, first, "coder", "build-the-cart")
		r.stopAndStart(t)
		r.open(t, "shop")
		lead := r.root(t, "shop", "lead", NewTempHome(t), "")
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		pidBefore := readDumpFile(t, r.runDir(lead.Directory, 1), "pid")

		result := r.resumeProject(t, "shop")

		r.waitStatus(t, coder.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		assert.Equal(t, -1, indexInResult(result, lead.ID), "a running agent is not considered: %v", result)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, lead.ID).GetStatus())
		assert.False(t, r.launched(lead.Directory, 2), "lead's program is not started again")
		pid, err := strconv.Atoi(pidBefore)
		require.NoError(t, err)
		assert.False(t, processGone(pid), "lead is the same running program as before")
	})

	t.Run("An agent may not resume a Project", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAndStart(t)
		r.open(t, "shop")
		helper := r.root(t, "shop", "helper", NewTempHome(t), "")

		_, err := r.agents.ResumeProject(agentCtx(), bearer(helper.Token, &agentv1.ResumeProjectRequest{Project: "shop"}))

		requireRefused(t, err, connect.CodePermissionDenied, "this action is for the Developer only")
		requireResumable(t, r.mustListed(t, lead.ID))
		assert.False(t, r.launched(lead.Directory, 2), "the program is not started again")
	})

	t.Run("The Terminal UI offers the resume when a Project with resumable agents is opened", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		r.stopAndStart(t)
		r.close(t, "shop")
		r.project(t, "other")
		w := openWindow(t, r.daemon)
		w.waitTop("other")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("shop")
		w.enter()

		w.waitShows("Resume 2 agents of shop")
		time.Sleep(time.Second) // give a wrongly started resume the time to start
		requireResumable(t, r.mustListed(t, lead.ID))
		requireResumable(t, r.mustListed(t, coder.ID))
		assert.False(t, r.launched(lead.Directory, 2), "nothing is resumed before the Developer confirms")
		assert.False(t, r.launched(coder.Directory, 2), "nothing is resumed before the Developer confirms")
	})

	t.Run("The Developer declines the offered resume", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		r.stopAndStart(t)
		r.close(t, "shop")
		r.project(t, "other")
		w := openWindow(t, r.daemon)
		w.waitTop("other")
		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("shop")
		w.enter()
		w.waitShows("Resume 2 agents of shop")

		w.escape()

		w.waitGone("Resume 2 agents of shop")
		time.Sleep(time.Second) // give a wrongly started resume the time to start
		requireResumable(t, r.mustListed(t, lead.ID))
		requireResumable(t, r.mustListed(t, coder.ID))
		assert.False(t, r.launched(lead.Directory, 2), "declining resumes nothing")

		w.ctrlP()
		w.waitShows("Projects")
		w.typeText("shop")
		w.raw(keyCtrlR)
		w.waitShows("Resume 2 agents of shop")
		w.enter()

		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.waitStatus(t, coder.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		w.waitShows("resumed 2")
	})

	t.Run("A resumed agent is resumable again after the next restart", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		session := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))
		r.stopAndStart(t)
		r.open(t, "shop")
		cli := RunCLI(t, r.cliEnv(), "project", "resume", "shop")
		require.Equal(t, 0, cli.ExitCode, "cajex project resume: stderr: %s", cli.Stderr)
		assert.Regexp(t, lead.ID+`\s.*resumed`, cli.Stdout, "cajex project resume prints one line per agent")
		r.waitLaunch(t, lead.Directory, 2)
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		requireResumable(t, r.mustListed(t, lead.ID))
		r.open(t, "shop")
		entry := outcomeOf(t, r.resumeProject(t, "shop"), lead.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, entry.GetOutcome())
		requireContinues(t, r.waitLaunch(t, lead.Directory, 3), session, "")
	})
}

// ---- US-03 -------------------------------------------------------------------------------------

func TestSessionResume_US03_WaitingAgentsSurviveARestart(t *testing.T) {
	t.Run("A waiting agent starts once its Project is opened after a restart", func(t *testing.T) {
		r := newResumeRig(t, "--project-concurrency", "1")
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		tester := r.spawn(t, lead, "tester", "test-the-cart")
		require.Equal(t, uint32(1), tester.GetQueuePosition())
		r.stopAndStart(t)

		r.open(t, "shop")

		r.waitStatus(t, tester.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.waitLaunch(t, tester.GetWorkingDirectory(), 1)
	})

	t.Run("A waiting agent still waits while its Project is closed", func(t *testing.T) {
		r := newResumeRig(t, "--project-concurrency", "1")
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		tester := r.spawn(t, lead, "tester", "test-the-cart")
		require.Equal(t, uint32(1), tester.GetQueuePosition())

		r.stopAndStart(t)

		require.False(t, getProject(t, r.projects, "shop").GetOpen(), "a Project is closed after a restart")
		listed := r.mustListed(t, tester.GetAgentId())
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, listed.GetStatus())
		assert.Equal(t, uint32(1), listed.GetQueuePosition())
		time.Sleep(time.Second) // give a wrongly started agent the time to start
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, r.get(t, tester.GetAgentId()).GetStatus())
		assert.False(t, r.launched(tester.GetWorkingDirectory(), 1), "a waiting agent's program is not started")
	})

	t.Run("Waiting agents keep their order", func(t *testing.T) {
		r := newResumeRig(t, "--project-concurrency", "1")
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		a := r.spawn(t, lead, "a", "first")
		b := r.spawn(t, lead, "b", "second")
		require.Equal(t, uint32(1), a.GetQueuePosition())
		require.Equal(t, uint32(2), b.GetQueuePosition())

		r.stopAndStart(t)

		listedA, listedB := r.mustListed(t, a.GetAgentId()), r.mustListed(t, b.GetAgentId())
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, listedA.GetStatus())
		assert.Equal(t, uint32(1), listedA.GetQueuePosition())
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, listedB.GetStatus())
		assert.Equal(t, uint32(2), listedB.GetQueuePosition())
	})
}

// ---- US-05 -------------------------------------------------------------------------------------

// sessionDiscoveryWait is how long the tests give the Daemon to find a conversation Antigravity recorded: Cajex looks
// every 2 s (ARCH §3.8) and the outcome cannot be observed before a restart, so the test waits a few rounds.
const sessionDiscoveryWait = 5 * time.Second

// antigravityConversation is one row of Antigravity's own conversation store, as the test (acting as Antigravity)
// writes it: only the two columns Cajex reads.
type antigravityConversation struct {
	ConversationID string `gorm:"column:conversation_id"`
	WorkspaceURIs  string `gorm:"column:workspace_uris"`
}

func (antigravityConversation) TableName() string { return "conversation_summaries" }

// recordAntigravityConversation acts as Antigravity: it records a conversation for the folders in its store under the
// rig's home.
func (r *resumeRig) recordAntigravityConversation(t *testing.T, conversationID string, folders ...string) {
	t.Helper()
	database := filepath.Join(r.userHome, ".gemini", "antigravity-cli", "conversation_summaries.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(database), 0o700))
	store, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, store.AutoMigrate(&antigravityConversation{}))
	uris := make([]string, 0, len(folders))
	for _, folder := range folders {
		uris = append(uris, `"file://`+realPath(t, folder)+`"`)
	}
	require.NoError(t, store.Create(&antigravityConversation{ConversationID: conversationID, WorkspaceURIs: "[" + strings.Join(uris, ",") + "]"}).Error)
	sqlDB, err := store.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
}

// optionValue is the value after option in the arguments; it fails the test when the option is missing.
func optionValue(t *testing.T, launch launchRecord, option string) string {
	t.Helper()
	at := indexOf(launch.Arguments, option)
	require.GreaterOrEqual(t, at, 0, "option %s is missing; arguments: %v", option, launch.Arguments)
	require.Less(t, at+1, len(launch.Arguments), "arguments: %v", launch.Arguments)
	return launch.Arguments[at+1]
}

// requireNoTask checks the launch carries neither the task nor the option that gives a program its task.
func requireNoTask(t *testing.T, launch launchRecord, taskOption, task string) {
	t.Helper()
	for _, argument := range launch.Arguments {
		assert.False(t, strings.HasPrefix(argument, taskOption), "a resume is given no task; arguments: %v", launch.Arguments)
	}
	assert.NotContains(t, strings.Join(launch.Arguments, "\n"), task, "the first task is not given again")
}

func TestSessionResume_US05_OpenCodeAndAntigravityAreResumable(t *testing.T) {
	t.Run("An OpenCode agent continues its conversation", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "oc", "build-the-cart", "opencode")
		first := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		session := optionValue(t, first, "--session")
		require.NotEmpty(t, session, "OpenCode is started on a conversation Cajex names")
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, outcomeOf(t, result, team.GetAgentId()).GetOutcome())
		r.waitStatus(t, team.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		again := r.waitLaunch(t, team.GetWorkingDirectory(), 2)
		assert.Equal(t, session, optionValue(t, again, "--session"), "OpenCode continues the same conversation")
		requireNoTask(t, again, "--prompt", "build-the-cart")
	})

	t.Run("An Antigravity agent whose conversation was found continues it", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		r.recordAntigravityConversation(t, "conversation-elsewhere", NewTempHome(t))
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "ag", "build-the-cart", "antigravity")
		r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		r.recordAntigravityConversation(t, "conversation-of-ag", team.GetWorkingDirectory())
		time.Sleep(sessionDiscoveryWait)
		r.stopAndStart(t)
		require.True(t, r.mustListed(t, team.GetAgentId()).GetResumable(), "ag is resumable once its conversation was found")
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, outcomeOf(t, result, team.GetAgentId()).GetOutcome())
		r.waitStatus(t, team.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		again := r.waitLaunch(t, team.GetWorkingDirectory(), 2)
		assert.Equal(t, "conversation-of-ag", optionValue(t, again, "--conversation"), "Antigravity continues that conversation")
		requireNoTask(t, again, "-i=", "build-the-cart")
	})

	t.Run("An Antigravity agent whose conversation was not found cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		r.recordAntigravityConversation(t, "conversation-elsewhere", NewTempHome(t))
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		time.Sleep(sessionDiscoveryWait)

		r.stopAndStart(t)

		listed := r.mustListed(t, ag.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.False(t, listed.GetResumable())
		r.open(t, "shop")
		entry := outcomeOf(t, r.resumeProject(t, "shop"), ag.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, entry.GetOutcome())
		assert.False(t, r.launched(ag.Directory, 2), "ag's program is not started again")
	})

	t.Run("Two Antigravity agents whose conversations cannot be told apart cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		folder := NewTempHome(t)
		ag1 := r.root(t, "shop", "ag1", folder, "antigravity")
		res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			ProjectId: r.ids["shop"], Name: "ag2", WorkingDirectory: folder, Command: "antigravity",
		}))
		require.NoError(t, err)
		ag2 := res.Msg.GetAgent().GetAgentId()
		r.waitLaunch(t, folder, 2)
		r.recordAntigravityConversation(t, "conversation-one", folder)
		r.recordAntigravityConversation(t, "conversation-two", folder)
		time.Sleep(sessionDiscoveryWait)

		r.stopAndStart(t)

		assert.False(t, r.mustListed(t, ag1.ID).GetResumable(), "ag1 is not resumable")
		assert.False(t, r.mustListed(t, ag2).GetResumable(), "ag2 is not resumable")
	})

	t.Run("Two Antigravity agents in one folder are never handed each other's conversation", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		folder := NewTempHome(t)
		tester := r.root(t, "shop", "tester", folder, "antigravity")
		res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			ProjectId: r.ids["shop"], Name: "coder", WorkingDirectory: folder, Command: "antigravity",
		}))
		require.NoError(t, err)
		coder := res.Msg.GetAgent().GetAgentId()
		r.waitLaunch(t, folder, 2)
		r.waitStatus(t, tester.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.waitStatus(t, coder, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.recordAntigravityConversation(t, "the-only-conversation", folder)
		time.Sleep(sessionDiscoveryWait)

		r.stopAndStart(t)

		assert.False(t, r.mustListed(t, tester.ID).GetResumable(), "tester is not resumable")
		assert.False(t, r.mustListed(t, coder).GetResumable(), "coder is not resumable")
	})

	t.Run("An Antigravity agent whose conversation list could not be read at the start cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		store := filepath.Join(r.userHome, ".gemini", "antigravity-cli", "conversation_summaries.db")
		require.NoError(t, os.MkdirAll(filepath.Dir(store), 0o700))
		require.NoError(t, os.WriteFile(store, []byte("this is not a database, just some text that SQLite cannot read\n"), 0o600))
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		r.waitStatus(t, ag.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		require.NoError(t, os.Remove(store))
		r.recordAntigravityConversation(t, "conversation-of-ag", ag.Directory)
		time.Sleep(sessionDiscoveryWait)

		r.stopAndStart(t)

		listed := r.mustListed(t, ag.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.False(t, listed.GetResumable())
	})

	t.Run("A Codex agent cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")
		r.waitStatus(t, cx.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		listed := r.mustListed(t, cx.ID)
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, listed.GetStatus())
		assert.False(t, listed.GetResumable())
	})
}

// ---- US-04 -------------------------------------------------------------------------------------

func TestSessionResume_US04_DeleteAProject(t *testing.T) {
	t.Run("Deleting a Project forgets it and its agents", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		_, err := r.orch.SendMessage(agentCtx(), bearer(coder.Token, &orchestratorv1.SendMessageRequest{TargetAgentId: lead.ID, Body: "hello lead"}))
		require.NoError(t, err)
		require.NotEmpty(t, r.messagesOf(t, r.ids["shop"]), "shop has some messages")
		r.stopAgent(t, coder.ID)
		r.stopAgent(t, lead.ID)
		w := openWindow(t, r.daemon)
		w.waitTop("shop")

		beginDelete(w, "shop")
		w.typeText("shop")
		w.enter()

		pollUntil(t, agentWait, "shop to be no longer listed", func() bool { return !r.projectListed(t, "shop") })
		assert.Nil(t, r.listed(t, lead.ID), "lead is no longer listed")
		assert.Nil(t, r.listed(t, coder.ID), "coder is no longer listed")
		assert.Empty(t, r.messagesOf(t, r.ids["shop"]), "shop's messages are no longer listed")
		assert.DirExists(t, r.repos["shop"], "the Project's folder stays")
		assert.DirExists(t, coder.Directory, "the Project's worktrees stay")
		assert.Contains(t, worktreeFolders(t, r.repos["shop"]), realPath(t, coder.Directory), "git still knows the worktree")
	})

	t.Run("A wrong name cannot confirm", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		w := openWindow(t, r.daemon)
		w.waitTop("shop")
		beginDelete(w, "shop")

		w.typeText("sho")
		w.enter()

		time.Sleep(time.Second) // give a wrongly accepted confirmation the time to delete
		assert.Contains(t, w.text(), "Delete project shop", "the confirmation stays open")
		assert.True(t, r.projectListed(t, "shop"), "shop is still listed")
	})

	t.Run("A Project with a running agent is not deleted", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		w := openWindow(t, r.daemon)
		w.waitTop("shop")
		beginDelete(w, "shop")

		w.typeText("shop")
		w.enter()

		w.waitShows(activeAgentsLeft)
		assert.True(t, r.projectListed(t, "shop"), "shop is still listed")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, lead.ID).GetStatus())
		err := unregisterProject(r.projects, "shop")
		requireRefused(t, err, connect.CodeFailedPrecondition, activeAgentsLeft)
	})

	t.Run("A Project with a waiting agent is not deleted", func(t *testing.T) {
		r := newResumeRig(t, "--project-concurrency", "1")
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		tester := r.spawn(t, lead, "tester", "test-the-cart")
		r.stopAndStart(t) // lead has exited; tester still waits, and nothing else is active
		require.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, r.get(t, tester.GetAgentId()).GetStatus())

		cli := RunCLI(t, r.cliEnv(), "project", "remove", "shop")

		assert.NotEqual(t, 0, cli.ExitCode)
		assert.Contains(t, cli.Stderr, activeAgentsLeft)
		err := unregisterProject(r.projects, "shop")
		requireRefused(t, err, connect.CodeFailedPrecondition, activeAgentsLeft)
		assert.True(t, r.projectListed(t, "shop"), "shop is still listed")
	})

	t.Run("An open Project with no active agent is closed and deleted", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		require.True(t, getProject(t, r.projects, "shop").GetOpen())
		opened, err := r.shells.OpenShell(agentCtx(), connect.NewRequest(&shellv1.OpenShellRequest{ProjectId: r.ids["shop"]}))
		require.NoError(t, err)
		pidFile := filepath.Join(NewTempHome(t), "pid")
		_, err = r.shells.SendShellInput(agentCtx(), connect.NewRequest(&shellv1.SendShellInputRequest{
			ShellId: opened.Msg.GetShell().GetShellId(), Data: []byte("echo $$ > " + pidFile + "\n"),
		}))
		require.NoError(t, err)
		terminal := waitPidFile(t, pidFile)

		require.NoError(t, unregisterProject(r.projects, "shop"))

		assert.False(t, r.projectListed(t, "shop"), "shop is no longer listed")
		pollUntil(t, agentWait, "shop's Terminal to end", func() bool { return processGone(terminal) })
	})

	t.Run("Resumable agents are forgotten with their Project", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		r.stopAndStart(t)
		requireResumable(t, r.mustListed(t, lead.ID))
		requireResumable(t, r.mustListed(t, coder.ID))

		cli := RunCLI(t, r.cliEnv(), "project", "remove", "shop")

		require.Equal(t, 0, cli.ExitCode, "cajex project remove: stderr: %s", cli.Stderr)
		assert.False(t, r.projectListed(t, "shop"), "shop is no longer listed")
		assert.Nil(t, r.listed(t, lead.ID), "lead is no longer listed")
		assert.Nil(t, r.listed(t, coder.ID), "coder is no longer listed")
	})

	t.Run("Cancelling changes nothing", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		before := getProject(t, r.projects, "shop")
		w := openWindow(t, r.daemon)
		w.waitTop("shop")
		beginDelete(w, "shop")
		w.typeText("sh")

		w.escape()

		w.waitGone("Delete project shop")
		after := getProject(t, r.projects, "shop")
		assert.Equal(t, before.GetProjectId(), after.GetProjectId())
		assert.Equal(t, before.GetName(), after.GetName())
		assert.Equal(t, before.GetOpen(), after.GetOpen())
		assert.True(t, r.projectListed(t, "shop"), "shop is still listed")
	})
}
