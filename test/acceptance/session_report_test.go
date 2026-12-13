//go:build acceptance

package acceptance

// Acceptance tests of Hook-reported Program Sessions (.sdd/2026-12-13-hook-reported-sessions/PRD.md, US-01 .. US-05),
// one subtest per Gherkin scenario.
//
// Black-box: the rig of session_resume_test.go (a Daemon on a file record store, stopped / killed and started again on
// the same home; every Agent Program is the session stand-in on the Daemon's PATH, which records the arguments and the
// Agent Token of every launch). "<agent> reports session X" is the agent's hook: "cajex agent report-session --hook
// <protocol>" run with the agent's own Agent Token and the program's hook input on stdin — for Claude Code the very
// command Cajex wrote into the agent's launch settings. Reports with a chosen sequence, without a token or with a bad
// id go to OrchestratorService.ReportProgramSession directly, in the Connect protocol's JSON form (so the suite builds
// before the generated client exists). What a resume continues is read from the resumed launch's arguments.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

const (
	sessionB = "6f1d2c3b-4a5e-4f60-8a71-92b3c4d5e6f7"
	sessionC = "7a2e3d4c-5b6f-4071-9b82-a3c4d5e6f708"
	sessionS = "8b3f4e5d-6c70-4182-ac93-b4d5e6f70819"

	conversationC  = "0c1d2e3f-4051-4627-8839-4a5b6c7d8e9f"
	conversationC1 = "1d2e3f40-5162-4738-994a-5b6c7d8e9fa0"
	conversationC2 = "2e3f4051-6273-4849-aa5b-6c7d8e9fa0b1"

	codexSessionX = "3f405162-7384-495a-bb6c-7d8e9fa0b1c2"
	codexThreadT  = "40516273-8495-4a6b-8c7d-8e9fa0b1c2d3"

	openCodeSessionB = "ses_01JABCDEFGHJKMNPQRSTVWXYZ0"

	sessionIDNotValid = "program session id is not valid"

	// sessionHookLimit is how long a session hook may take (PRD: 2 s) plus a margin for starting the binary.
	sessionHookLimit = 4 * time.Second

	// conversationListWait gives a Daemon that wrongly still reads Antigravity's conversation list the time it used to
	// take to find a conversation there.
	conversationListWait = 5 * time.Second
)

// ---- reporting -----------------------------------------------------------------------------------

// reportViaHook runs "cajex agent report-session --hook <protocol>" with the hook input on stdin, as the program's
// hook does inside the agent: with the agent's Agent Token and the Cajex Home in its environment.
func (r *resumeRig) reportViaHook(t *testing.T, token, protocol, input string, extraEnv ...string) CLIResult {
	t.Helper()
	env := append([]string{"CAJEX_HOME=" + r.home, "CAJEX_AGENT_TOKEN=" + token}, extraEnv...)
	return runHook(t, env, input, "agent", "report-session", "--hook", protocol)
}

// runHook runs the cajex binary with stdin and checks it ends within the hook limit.
func runHook(t *testing.T, env []string, stdin string, args ...string) CLIResult {
	t.Helper()
	started := time.Now()
	result := runCLIStdin(t, env, stdin, args...)
	assert.Less(t, time.Since(started), sessionHookLimit, "a session hook ends within 2 seconds: %v", args)
	return result
}

// requireHookQuiet checks the hook ended successfully, printing nothing on stdout.
func requireHookQuiet(t *testing.T, result CLIResult) {
	t.Helper()
	assert.Equal(t, 0, result.ExitCode, "the hook exits successfully; stderr: %s", result.Stderr)
	assert.Empty(t, result.Stdout, "the hook prints nothing on stdout")
}

// requireHookAnswersEmptyObject checks the hook ended successfully, printing "{}" (Antigravity's protocol).
func requireHookAnswersEmptyObject(t *testing.T, result CLIResult) {
	t.Helper()
	assert.Equal(t, 0, result.ExitCode, "the hook exits successfully; stderr: %s", result.Stderr)
	assert.Equal(t, "{}", strings.TrimSpace(result.Stdout), "the Antigravity hook prints {}")
}

func claudeCodeHookInput(session string) string {
	return `{"hook_event_name":"SessionStart","source":"clear","session_id":"` + session + `"}`
}

func codexHookInput(session string) string {
	return `{"hook_event_name":"SessionStart","source":"startup","session_id":"` + session + `"}`
}

func antigravityHookInput(conversation string) string {
	return `{"hookEventName":"SessionStart","conversationId":"` + conversation + `"}`
}

func openCodeHookInput(session string) string {
	return `{"sessionID":"` + session + `"}`
}

// reportClaudeCode has a Claude Code agent report the session through its hook.
func (r *resumeRig) reportClaudeCode(t *testing.T, token, session string) {
	t.Helper()
	requireHookQuiet(t, r.reportViaHook(t, token, "claude-code", claudeCodeHookInput(session)))
}

// sessionReport is what OrchestratorService.ReportProgramSession answered.
type sessionReport struct {
	Recorded bool
	Code     connect.Code // 0 when the call succeeded
	Message  string
}

func (s sessionReport) failed() bool { return s.Code != 0 }

// reportDirect calls OrchestratorService.ReportProgramSession (Connect protocol, JSON) with the token ("" sends none).
func (r *resumeRig) reportDirect(t *testing.T, token, session string, seq int64) sessionReport {
	t.Helper()
	body, err := json.Marshal(map[string]string{"programSessionId": session, "seq": strconv.FormatInt(seq, 10)})
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		r.daemon.BaseURL+"/cajex.orchestrator.v1.OrchestratorService/ReportProgramSession", bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := r.daemon.HTTPClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	payload, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	if response.StatusCode == http.StatusOK {
		var ok struct {
			Recorded bool `json:"recorded"`
		}
		require.NoError(t, json.Unmarshal(payload, &ok), "answer: %s", payload)
		return sessionReport{Recorded: ok.Recorded}
	}
	var failure struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal(payload, &failure), "HTTP %d: %s", response.StatusCode, payload)
	var code connect.Code
	require.NoError(t, code.UnmarshalText([]byte(failure.Code)), "HTTP %d: %s", response.StatusCode, payload)
	return sessionReport{Code: code, Message: failure.Message}
}

// ---- resuming --------------------------------------------------------------------------------------

// restartAndResume is "the Daemon is stopped and started again, and the Developer resumes Project <project>"; it
// returns the agent's launch that the resume started (launch n of the program in the agent's folder).
func (r *resumeRig) restartAndResume(t *testing.T, project string, agent agentHandle, n int) launchRecord {
	t.Helper()
	r.stopAndStart(t)
	return r.resumeInto(t, project, agent, n)
}

// resumeInto opens and resumes the Project and returns the agent's n-th launch.
func (r *resumeRig) resumeInto(t *testing.T, project string, agent agentHandle, n int) launchRecord {
	t.Helper()
	r.open(t, project)
	entry := outcomeOf(t, r.resumeProject(t, project), agent.ID)
	require.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, entry.GetOutcome(), "%s is resumed: %s", agent.Name, entry.GetReason())
	r.waitStatus(t, agent.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
	return r.waitLaunch(t, agent.Directory, n)
}

// requireNotResumable checks the agent is listed as exited and not resumable.
func requireNotResumable(t *testing.T, a *agentv1.Agent) {
	t.Helper()
	assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, a.GetStatus())
	assert.False(t, a.GetResumable(), "agent %s is not resumable", a.GetName())
}

// requireCodexResumes checks the launch is "codex resume … <session>" without a task.
func requireCodexResumes(t *testing.T, launch launchRecord, session, task string) {
	t.Helper()
	require.NotEmpty(t, launch.Arguments)
	assert.Equal(t, "resume", launch.Arguments[0], "Codex is told to resume; arguments: %v", launch.Arguments)
	assert.Equal(t, session, launch.Arguments[len(launch.Arguments)-1], "the session comes last; arguments: %v", launch.Arguments)
	assert.NotContains(t, launch.Arguments, "--", "a resume is given no task")
	if task != "" {
		assert.NotContains(t, strings.Join(launch.Arguments, "\n"), task, "the first task is not given again")
	}
}

// claudeSessionHooks is the SessionStart hook commands in the launch settings Cajex gave a Claude Code agent.
func claudeSessionHooks(t *testing.T, launch launchRecord) []string {
	t.Helper()
	path := optionValue(t, launch, "--settings")
	content, err := os.ReadFile(path) // #nosec G304 -- the settings file the Daemon wrote for the agent
	require.NoError(t, err, "the agent's launch settings are readable while it runs")
	var settings settingsFile
	require.NoError(t, json.Unmarshal(content, &settings), "settings: %s", content)
	var commands []string
	for _, group := range settings.Hooks["SessionStart"] {
		for _, hook := range group.Hooks {
			if hook.Type == "command" {
				commands = append(commands, hook.Command)
			}
		}
	}
	return commands
}

// runInstalledHook runs a hook command the way the program runs it: through the shell, in the agent's environment.
func (r *resumeRig) runInstalledHook(t *testing.T, command, token, input string) CLIResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Env = cleanEnv([]string{"CAJEX_HOME=" + r.home, "CAJEX_AGENT_TOKEN=" + token})
	cmd.Stdin = strings.NewReader(input)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoError(t, ctx.Err(), "hook %q timed out", command)
	return CLIResult{ExitCode: exitCodeOf(err), Stdout: stdout.String(), Stderr: stderr.String()}
}

// envValue is the value of name in the rig's environment.
func (r *resumeRig) envValue(name string) string {
	for _, kv := range r.env {
		if value, ok := strings.CutPrefix(kv, name+"="); ok {
			return value
		}
	}
	return ""
}

// filesMentioning lists the files under dir whose content contains text.
func filesMentioning(t *testing.T, dir, text string) []string {
	t.Helper()
	var found []string
	_ = filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		content, readErr := os.ReadFile(path) // #nosec G304 -- files of the test's own temp folders
		if readErr == nil && strings.Contains(string(content), text) {
			found = append(found, path)
		}
		return nil
	})
	return found
}

// ---- US-01 -----------------------------------------------------------------------------------------

func TestSessionReport_US01_TheLastReportedSessionIsResumed(t *testing.T) {
	t.Run("A Claude Code agent that cleared its conversation is resumed into the new one", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		coder := r.spawnRunning(t, lead, "coder", "build-the-cart")
		first := r.waitLaunch(t, coder.Directory, 1)
		sessionA := sessionOf(t, first)
		hooks := claudeSessionHooks(t, first)
		require.NotEmpty(t, hooks, "Claude Code is given a SessionStart hook")
		requireHookQuiet(t, r.runInstalledHook(t, hooks[0], coder.Token, claudeCodeHookInput(sessionB)))

		again := r.restartAndResume(t, "shop", coder, 2)

		requireContinues(t, again, sessionB, "build-the-cart")
		assert.NotContains(t, again.Arguments, sessionA, "the launch session is not continued")
	})

	t.Run("A Claude Code agent that never reported is resumed into its launch session", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		again := r.restartAndResume(t, "shop", lead, 2)

		requireContinues(t, again, sessionA, "")
	})

	t.Run("An OpenCode agent is resumed into the session it reported", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		oc := r.root(t, "shop", "oc", NewTempHome(t), "opencode")
		first := r.waitLaunch(t, oc.Directory, 1)
		sessionA := optionValue(t, first, "--session")
		require.NotEqual(t, openCodeSessionB, sessionA)
		requireHookQuiet(t, r.reportViaHook(t, oc.Token, "opencode", openCodeHookInput(openCodeSessionB)))

		again := r.restartAndResume(t, "shop", oc, 2)

		assert.Equal(t, openCodeSessionB, optionValue(t, again, "--session"), "OpenCode continues the reported session")
	})

	t.Run("A reported session survives a Daemon that went away without stopping", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.reportClaudeCode(t, lead.Token, sessionB)

		r.killAndStart(t)
		again := r.resumeInto(t, "shop", lead, 2)

		requireContinues(t, again, sessionB, "")
	})

	t.Run("A resumed agent keeps reporting", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.reportClaudeCode(t, lead.Token, sessionB)
		resumed := r.restartAndResume(t, "shop", lead, 2)
		requireContinues(t, resumed, sessionB, "")
		require.NotEmpty(t, resumed.Token, "the resumed agent has an Agent Token")
		r.reportClaudeCode(t, resumed.Token, sessionC)

		again := r.restartAndResume(t, "shop", lead, 3)

		requireContinues(t, again, sessionC, "")
	})
}

// ---- US-02 -----------------------------------------------------------------------------------------

func TestSessionReport_US02_AntigravityAgentsReportTheirConversation(t *testing.T) {
	t.Run("An Antigravity agent that reported its conversation is resumed into it", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "ag", "build-the-cart", "antigravity")
		first := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		ag := agentHandle{ID: team.GetAgentId(), Name: "ag", Directory: team.GetWorkingDirectory(), Token: first.Token}
		requireHookAnswersEmptyObject(t, r.reportViaHook(t, ag.Token, "antigravity", antigravityHookInput(conversationC)))

		again := r.restartAndResume(t, "shop", ag, 2)

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, ag.ID).GetStatus(), "ag is running")
		assert.Equal(t, conversationC, optionValue(t, again, "--conversation"), "Antigravity continues the reported conversation")
		requireNoTask(t, again, "-i=", "build-the-cart")
	})

	t.Run("Two Antigravity agents in one folder are each resumed into their own conversation", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		folder := NewTempHome(t)
		ag1 := r.root(t, "shop", "ag1", folder, "antigravity", "marker-ag1")
		res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			ProjectId: r.ids["shop"], Name: "ag2", WorkingDirectory: folder, Command: "antigravity", Args: []string{"marker-ag2"},
		}))
		require.NoError(t, err)
		second := r.waitLaunch(t, folder, 2)
		ag2 := agentHandle{ID: res.Msg.GetAgent().GetAgentId(), Name: "ag2", Directory: folder, Token: second.Token}
		require.NotEqual(t, ag1.Token, ag2.Token)
		requireHookAnswersEmptyObject(t, r.reportViaHook(t, ag1.Token, "antigravity", antigravityHookInput(conversationC1)))
		requireHookAnswersEmptyObject(t, r.reportViaHook(t, ag2.Token, "antigravity", antigravityHookInput(conversationC2)))
		r.stopAndStart(t)
		r.open(t, "shop")

		result := r.resumeProject(t, "shop")

		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, outcomeOf(t, result, ag1.ID).GetOutcome())
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_RESUMED, outcomeOf(t, result, ag2.ID).GetOutcome())
		conversations := map[string]string{} // marker → conversation continued
		for _, n := range []int{3, 4} {
			launch := r.waitLaunch(t, folder, n)
			for _, marker := range []string{"marker-ag1", "marker-ag2"} {
				if indexOf(launch.Arguments, marker) >= 0 {
					conversations[marker] = optionValue(t, launch, "--conversation")
				}
			}
		}
		assert.Equal(t, map[string]string{"marker-ag1": conversationC1, "marker-ag2": conversationC2}, conversations,
			"each agent continues its own conversation")
	})

	t.Run("An Antigravity agent that never reported cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		r.waitStatus(t, ag.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		requireNotResumable(t, r.mustListed(t, ag.ID))
		r.open(t, "shop")
		entry := outcomeOf(t, r.resumeProject(t, "shop"), ag.ID)
		assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, entry.GetOutcome())
		assert.False(t, r.launched(ag.Directory, 2), "ag's program is not started again")
	})

	t.Run("Antigravity's own conversation list is not used", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		r.waitStatus(t, ag.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		r.recordAntigravityConversation(t, conversationC, ag.Directory)
		time.Sleep(conversationListWait)

		r.stopAndStart(t)

		requireNotResumable(t, r.mustListed(t, ag.ID))
	})

	t.Run("The Antigravity hook always answers with an empty object", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		unreachable := []string{"CAJEX_HOME=" + NewTempHome(t), "CAJEX_AGENT_TOKEN=" + ag.Token}

		cases := map[string]CLIResult{
			"taken":                r.reportViaHook(t, ag.Token, "antigravity", antigravityHookInput(conversationC)),
			"later turn":           r.reportViaHook(t, ag.Token, "antigravity", `{"hookEventName":"PreInvocation","invocationNum":3,"conversationId":"`+conversationC+`"}`),
			"refused id":           r.reportViaHook(t, ag.Token, "antigravity", antigravityHookInput("--dangerously-skip-permissions")),
			"no input":             r.reportViaHook(t, ag.Token, "antigravity", ""),
			"no Agent Token":       runHook(t, []string{"CAJEX_HOME=" + r.home}, antigravityHookInput(conversationC), "agent", "report-session", "--hook", "antigravity"),
			"Daemon not reachable": runHook(t, unreachable, antigravityHookInput(conversationC), "agent", "report-session", "--hook", "antigravity"),
		}

		for name, result := range cases {
			t.Run(name, func(t *testing.T) { requireHookAnswersEmptyObject(t, result) })
		}
	})
}

// ---- US-03 -----------------------------------------------------------------------------------------

func TestSessionReport_US03_CodexAgentsAreResumable(t *testing.T) {
	t.Run("A Codex agent that reported its session is resumed into it", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "cx", "build-the-cart", "codex")
		first := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		cx := agentHandle{ID: team.GetAgentId(), Name: "cx", Directory: team.GetWorkingDirectory(), Token: first.Token}
		assert.Contains(t, strings.Join(first.Arguments, "\n"), "report-session --hook codex", "Codex is given the session hook")
		requireHookQuiet(t, r.reportViaHook(t, cx.Token, "codex", codexHookInput(codexSessionX), "CODEX_THREAD_ID="+codexSessionX))

		again := r.restartAndResume(t, "shop", cx, 2)

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, cx.ID).GetStatus(), "cx is running")
		requireCodexResumes(t, again, codexSessionX, "build-the-cart")
	})

	t.Run("A Codex agent that never reported cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")
		r.waitStatus(t, cx.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		requireNotResumable(t, r.mustListed(t, cx.ID))
	})

	t.Run("Junie stays not resumable", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		jn := r.root(t, "shop", "jn", NewTempHome(t), "junie")
		r.waitStatus(t, jn.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

		r.stopAndStart(t)

		requireNotResumable(t, r.mustListed(t, jn.ID))
	})
}

// ---- US-04 -----------------------------------------------------------------------------------------

func TestSessionReport_US04_ReportsAreTheAgentsOwnNewestWins(t *testing.T) {
	t.Run("An older report never replaces a newer one", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))
		newer := r.reportDirect(t, lead.Token, sessionB, 7)
		require.False(t, newer.failed(), "the report of B is taken: %v %s", newer.Code, newer.Message)
		require.True(t, newer.Recorded)

		older := r.reportDirect(t, lead.Token, sessionA, 5)

		assert.False(t, older.failed(), "an older report is not an error: %v %s", older.Code, older.Message)
		assert.False(t, older.Recorded, "the report is not recorded")
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionB, "")
	})

	t.Run("Repeating the same session changes nothing", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		first := r.reportDirect(t, lead.Token, sessionB, 7)
		require.False(t, first.failed(), "%v %s", first.Code, first.Message)

		repeated := r.reportDirect(t, lead.Token, sessionB, 9)

		assert.False(t, repeated.failed(), "%v %s", repeated.Code, repeated.Message)
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionB, "")
	})

	t.Run("A report without an Agent Token is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		report := r.reportDirect(t, "", sessionB, time.Now().UnixNano())
		cli := runHook(t, []string{"CAJEX_HOME=" + r.home}, claudeCodeHookInput(sessionB), "agent", "report-session", "--hook", "claude-code")

		assert.Equal(t, connect.CodeUnauthenticated, report.Code, "refused as unauthenticated: %s", report.Message)
		requireHookQuiet(t, cli)
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A session that does not look like a conversation id is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		report := r.reportDirect(t, lead.Token, "--dangerously-skip-permissions", time.Now().UnixNano())

		assert.Equal(t, connect.CodeInvalidArgument, report.Code, "refused as an invalid argument: %s", report.Message)
		assert.Contains(t, report.Message, sessionIDNotValid)
		again := r.restartAndResume(t, "shop", lead, 2)
		requireContinues(t, again, sessionA, "")
		assert.NotContains(t, again.Arguments, "--dangerously-skip-permissions")
	})

	t.Run("Session ids of every program are accepted", func(t *testing.T) {
		for _, id := range []string{"0f8fad5b-d9cb-469f-a165-70867728950e", "ses_01JABCDEFGHJKMNPQRSTVWXYZ0"} {
			t.Run(id, func(t *testing.T) {
				r := newResumeRig(t)
				r.project(t, "shop")
				lead := r.lead(t, "shop")
				r.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING)

				report := r.reportDirect(t, lead.Token, id, time.Now().UnixNano())

				assert.False(t, report.failed(), "the report is taken: %v %s", report.Code, report.Message)
				assert.True(t, report.Recorded, "the report is recorded")
			})
		}
	})

	t.Run("A report for an agent that has ended is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))
		r.stopAndStart(t)
		requireResumable(t, r.mustListed(t, lead.ID))

		report := r.reportDirect(t, lead.Token, sessionB, time.Now().UnixNano())

		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
		requireContinues(t, r.resumeInto(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A report for an agent the Developer stopped is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAgent(t, lead.ID)

		report := r.reportDirect(t, lead.Token, sessionB, time.Now().UnixNano())

		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
	})
}

// ---- US-05 -----------------------------------------------------------------------------------------

func TestSessionReport_US05_ReportingNeverDisturbsTheAgent(t *testing.T) {
	t.Run("The Daemon cannot be reached", func(t *testing.T) {
		env := []string{"CAJEX_HOME=" + NewTempHome(t), "CAJEX_AGENT_TOKEN=some-agent-token"}

		for protocol, input := range map[string]string{"claude-code": claudeCodeHookInput(sessionB), "codex": codexHookInput(codexSessionX)} {
			t.Run(protocol, func(t *testing.T) {
				requireHookQuiet(t, runHook(t, env, input, "agent", "report-session", "--hook", protocol))
			})
		}
		t.Run("antigravity", func(t *testing.T) {
			requireHookAnswersEmptyObject(t, runHook(t, env, antigravityHookInput(conversationC), "agent", "report-session", "--hook", "antigravity"))
		})
	})

	t.Run("A Claude Code sub-agent's session is ignored", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		requireHookQuiet(t, r.reportViaHook(t, lead.Token, "claude-code",
			`{"hook_event_name":"SessionStart","source":"startup","session_id":"`+sessionS+`","agent_id":"a1b2c3","agent_type":"Explore"}`))

		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A nested Codex session is ignored", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")
		requireHookQuiet(t, r.reportViaHook(t, cx.Token, "codex", codexHookInput(codexSessionX)))

		requireHookQuiet(t, r.reportViaHook(t, cx.Token, "codex", codexHookInput(sessionS), "CODEX_THREAD_ID="+codexThreadT))

		requireCodexResumes(t, r.restartAndResume(t, "shop", cx, 2), codexSessionX, "")
	})

	t.Run("A nested Codex session is ignored when cx never reported its own", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")

		requireHookQuiet(t, r.reportViaHook(t, cx.Token, "codex", codexHookInput(sessionS), "CODEX_THREAD_ID="+codexThreadT))

		r.stopAndStart(t)
		requireNotResumable(t, r.mustListed(t, cx.ID))
	})

	t.Run("Hooks are installed only where Cajex installs launch files today", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")

		lead := r.lead(t, "shop")

		hooks := claudeSessionHooks(t, r.waitLaunch(t, lead.Directory, 1))
		require.Len(t, hooks, 1, "one SessionStart hook in the agent's own launch settings")
		assert.Contains(t, hooks[0], "agent report-session --hook claude-code")
		assert.Contains(t, hooks[0], BinaryPath, "the hook is run by this Cajex program")
		assert.Empty(t, filesMentioning(t, r.envValue("CLAUDE_CONFIG_DIR"), "report-session"),
			"the Developer's own Claude Code settings are not changed")
		assert.NoFileExists(t, filepath.Join(r.userHome, ".claude", "settings.json"), "no user-level Claude Code settings are written")
		assert.Empty(t, filesMentioning(t, filepath.Join(r.userHome, ".claude"), "report-session"))
		assert.Empty(t, filesMentioning(t, r.repos["shop"], "report-session"), "nothing is written into the Project's folder")
	})
}
