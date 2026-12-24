//go:build acceptance

package acceptance

// Acceptance tests of Hook-reported Program Sessions (.sdd/2026-12-13-hook-reported-sessions/PRD.md, US-01 .. US-05),
// one subtest per Gherkin scenario.
//
// Black-box: the rig of session_resume_test.go (a Daemon on a file record store, stopped / killed and started again on
// the same home; every Agent Program is the session stand-in on the Daemon's PATH, which records the arguments and the
// Agent Token of every launch). "<agent> reports session X" is the agent's hook, run beneath the agent's program as the
// program runs it: the stand-in runs "cajex agent report-session --hook <protocol>" with the program's hook input on
// stdin in its own environment (its Agent Token and Cajex Home) — for Claude Code the very command Cajex wrote into the
// agent's launch settings. Reports with a chosen sequence go to OrchestratorService.ReportProgramSession from beneath the
// program too (curl on the Daemon's socket, Connect protocol JSON); reports without a token, for an agent that has ended
// or against a Daemon that is not there are made from the test itself. What a resume continues is read from the resumed
// launch's arguments.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	conversationN  = "5162738a-95a6-4b7c-8d8e-9fa0b1c2d3e4"

	codexSessionX = "3f405162-7384-495a-bb6c-7d8e9fa0b1c2"
	codexThreadT  = "40516273-8495-4a6b-8c7d-8e9fa0b1c2d3"

	openCodeSessionB = "ses_01JABCDEFGHJKMNPQRSTVWXYZ0"

	sessionIDNotValid = "program session id is not valid"

	// sessionHookLimit is how long a session hook may take when the Daemon is not there (PRD: 2 s) plus a margin for
	// starting the binary.
	sessionHookLimit = 4 * time.Second

	// hookRunWait is how long a hook run beneath the program may take: a report the Daemon is not ready for is retried
	// for up to 5 s (PRD §4).
	hookRunWait = 12 * time.Second

	// conversationListWait gives a Daemon that wrongly still reads Antigravity's conversation list the time it used to
	// take to find a conversation there.
	conversationListWait = 5 * time.Second
)

// ---- hooks run beneath the program -------------------------------------------------------------------

// reportSessionCommand is the command line of the session hook for the protocol, with extra environment first.
func reportSessionCommand(protocol string, extraEnv ...string) string {
	command := shellQuote(BinaryPath) + " agent report-session --hook " + shellQuote(protocol)
	if len(extraEnv) == 0 {
		return command
	}
	quoted := make([]string, 0, len(extraEnv))
	for _, kv := range extraEnv {
		quoted = append(quoted, shellQuote(kv))
	}
	return "env " + strings.Join(quoted, " ") + " " + command
}

// beneathAnotherCopy runs the command line under a second copy of the agent's program — the same stand-in program,
// found on the program's PATH — started beneath the program.
func beneathAnotherCopy(program, command string) string {
	return shellQuote(program) + " " + standInHookCopy + " " + shellQuote(command)
}

// latestRun is the number of the program's newest launch in dir.
func (r *resumeRig) latestRun(t *testing.T, dir string) int {
	t.Helper()
	runs, err := filepath.Glob(filepath.Join(r.dump, filepath.Base(dir), "run-*"))
	require.NoError(t, err)
	latest := 0
	for _, run := range runs {
		if n, convErr := strconv.Atoi(strings.TrimPrefix(filepath.Base(run), "run-")); convErr == nil && n > latest {
			latest = n
		}
	}
	require.Positive(t, latest, "the program in %s has been launched", dir)
	return latest
}

// runBeneath has launch n of the program in dir run the command line with stdin, beneath itself, and returns how it
// ended.
func (r *resumeRig) runBeneath(t *testing.T, dir string, n int, command, stdin string) CLIResult {
	t.Helper()
	run := r.runDir(dir, n)
	hook := filepath.Join(run, "hook-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	require.NoError(t, os.WriteFile(hook+".cmd", []byte(command), 0o600))
	require.NoError(t, os.WriteFile(hook+".in", []byte(stdin), 0o600))
	require.NoError(t, os.WriteFile(hook+".go", nil, 0o600))
	pollUntil(t, hookRunWait, "the program in "+dir+" to run "+command, func() bool {
		_, err := os.Stat(hook + ".done")
		return err == nil
	})
	code, err := strconv.Atoi(readDumpFile(t, run, filepath.Base(hook)+".code"))
	require.NoError(t, err)
	return CLIResult{
		ExitCode: code,
		Stdout:   readDumpFile(t, run, filepath.Base(hook)+".out"),
		Stderr:   readDumpFile(t, run, filepath.Base(hook)+".err"),
	}
}

// reportInAgent has the agent's program (its newest launch) run its session hook for the protocol.
func (r *resumeRig) reportInAgent(t *testing.T, agent agentHandle, protocol, input string, extraEnv ...string) CLIResult {
	t.Helper()
	return r.runBeneath(t, agent.Directory, r.latestRun(t, agent.Directory), reportSessionCommand(protocol, extraEnv...), input)
}

// reportAtStart makes the next program started in dir run its session hook for the protocol first thing, before it
// does anything else.
func (r *resumeRig) reportAtStart(t *testing.T, dir, protocol, input string) {
	t.Helper()
	atStart := filepath.Join(r.dump, "at-start")
	require.NoError(t, os.MkdirAll(atStart, 0o700))
	base := filepath.Join(atStart, filepath.Base(dir))
	require.NoError(t, os.WriteFile(base+".in", []byte(input), 0o600))
	require.NoError(t, os.WriteFile(base+".cmd", []byte(reportSessionCommand(protocol)), 0o600))
}

// atStartReport is how the hook the program ran first thing in dir ended.
func (r *resumeRig) atStartReport(t *testing.T, dir string) CLIResult {
	t.Helper()
	atStart := filepath.Join(r.dump, "at-start")
	base := filepath.Base(dir)
	code, err := strconv.Atoi(readDumpFile(t, atStart, base+".code"))
	require.NoError(t, err)
	return CLIResult{ExitCode: code, Stdout: readDumpFile(t, atStart, base+".out"), Stderr: readDumpFile(t, atStart, base+".err")}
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

// junieSessionX is a session id in the form Junie names its sessions.
const junieSessionX = "session-261213-203444-nthi"

func junieHookInput(session string) string {
	return `{"hook_event_name":"SessionStart","source":"startup","session_id":"` + session + `","project_path":"/work/shop"}`
}

func openCodeHookInput(session string) string {
	return `{"sessionID":"` + session + `"}`
}

// reportClaudeCode has a Claude Code agent report the session through its hook.
func (r *resumeRig) reportClaudeCode(t *testing.T, agent agentHandle, session string) {
	t.Helper()
	requireHookQuiet(t, r.reportInAgent(t, agent, "claude-code", claudeCodeHookInput(session)))
}

// ---- OrchestratorService.ReportProgramSession --------------------------------------------------------

const reportProgramSessionPath = "/cajex.orchestrator.v1.OrchestratorService/ReportProgramSession"

// sessionReport is what OrchestratorService.ReportProgramSession answered.
type sessionReport struct {
	Recorded bool
	Code     connect.Code // 0 when the call succeeded
	Message  string
}

func (s sessionReport) failed() bool { return s.Code != 0 }

func reportBody(t *testing.T, protocol, session string, seq int64) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]string{
		"programSessionId": session, "seq": strconv.FormatInt(seq, 10), "hookProtocol": protocol,
	})
	require.NoError(t, err)
	return body
}

// parseSessionReport reads a Connect unary JSON answer.
func parseSessionReport(t *testing.T, status int, payload []byte) sessionReport {
	t.Helper()
	if status == http.StatusOK {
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
	require.NoError(t, json.Unmarshal(payload, &failure), "HTTP %d: %s", status, payload)
	var code connect.Code
	require.NoError(t, code.UnmarshalText([]byte(failure.Code)), "HTTP %d: %s", status, payload)
	return sessionReport{Code: code, Message: failure.Message}
}

// reportRPCInAgent has the agent's program (its newest launch) call ReportProgramSession itself, with its own Agent
// Token, as the session hook of the protocol does but with a chosen sequence.
func (r *resumeRig) reportRPCInAgent(t *testing.T, agent agentHandle, protocol, session string, seq int64) sessionReport {
	t.Helper()
	return r.reportRPCBeneath(t, agent.Directory, r.latestRun(t, agent.Directory), protocol, session, seq, "")
}

// reportRPCBeneath calls ReportProgramSession with curl run beneath launch n of the program in dir, with the program's
// Agent Token; with nestedUnder set, curl runs under a second copy of that program instead.
func (r *resumeRig) reportRPCBeneath(t *testing.T, dir string, n int, protocol, session string, seq int64, nestedUnder string) sessionReport {
	t.Helper()
	run := r.runDir(dir, n)
	answer := filepath.Join(run, "answer-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	command := "curl -sS --max-time 10 --unix-socket " + shellQuote(r.daemon.SocketPath) +
		` -H 'Content-Type: application/json' -H 'Connect-Protocol-Version: 1'` +
		` -H "Authorization: Bearer $CAJEX_AGENT_TOKEN"` +
		" --data-binary @- -o " + shellQuote(answer) + " -w '%{http_code}' " +
		shellQuote("http://cajex"+reportProgramSessionPath)
	if nestedUnder != "" {
		command = beneathAnotherCopy(nestedUnder, command)
	}
	result := r.runBeneath(t, dir, n, command, string(reportBody(t, protocol, session, seq)))
	require.Equal(t, 0, result.ExitCode, "curl: %s", result.Stderr)
	status, err := strconv.Atoi(strings.TrimSpace(result.Stdout))
	require.NoError(t, err, "curl printed %q", result.Stdout)
	payload, err := os.ReadFile(answer) // #nosec G304 -- the answer file this test named
	require.NoError(t, err)
	return parseSessionReport(t, status, payload)
}

// reportFromOutside calls ReportProgramSession from the test itself (no program beneath it) with the token ("" sends
// none).
func (r *resumeRig) reportFromOutside(t *testing.T, token, protocol, session string, seq int64) sessionReport {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, r.daemon.BaseURL+reportProgramSessionPath,
		bytes.NewReader(reportBody(t, protocol, session, seq)))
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
	return parseSessionReport(t, response.StatusCode, payload)
}

// runHookOutside runs the cajex binary from the test itself with stdin and checks it ends within the hook limit.
func runHookOutside(t *testing.T, env []string, stdin string, args ...string) CLIResult {
	t.Helper()
	started := time.Now()
	result := runCLIStdin(t, env, stdin, args...)
	assert.Less(t, time.Since(started), sessionHookLimit, "a session hook ends within 2 seconds: %v", args)
	return result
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

// requireJunieResumes checks the launch is "--session-id=<session> --resume" without a task.
func requireJunieResumes(t *testing.T, launch launchRecord, session, task string) {
	t.Helper()
	assert.Contains(t, launch.Arguments, "--session-id="+session, "Junie is told the session; arguments: %v", launch.Arguments)
	assert.Contains(t, launch.Arguments, "--resume", "Junie is told to resume; arguments: %v", launch.Arguments)
	for _, argument := range launch.Arguments {
		assert.False(t, strings.HasPrefix(argument, "--prompt"), "a resume is given no task; arguments: %v", launch.Arguments)
	}
	assert.NotContains(t, strings.Join(launch.Arguments, "\n"), task, "the first task is not given again")
}

// junieConfig is the configuration file Cajex gave a Junie agent (its --config-location).
func junieConfig(t *testing.T, launch launchRecord) string {
	t.Helper()
	for _, argument := range launch.Arguments {
		if path, found := strings.CutPrefix(argument, "--config-location="); found {
			content, err := os.ReadFile(path) // #nosec G304 -- the configuration file the Daemon wrote for the agent
			require.NoError(t, err, "the agent's configuration file is readable while it runs")
			return string(content)
		}
	}
	require.Fail(t, "Junie is given no configuration file", "arguments: %v", launch.Arguments)
	return ""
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
		requireHookQuiet(t, r.runBeneath(t, coder.Directory, 1, hooks[0], claudeCodeHookInput(sessionB)))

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
		requireHookQuiet(t, r.reportInAgent(t, oc, "opencode", openCodeHookInput(openCodeSessionB)))

		again := r.restartAndResume(t, "shop", oc, 2)

		assert.Equal(t, openCodeSessionB, optionValue(t, again, "--session"), "OpenCode continues the reported session")
	})

	t.Run("A reported session survives a Daemon that went away without stopping", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.reportClaudeCode(t, lead, sessionB)

		r.killAndStart(t)
		again := r.resumeInto(t, "shop", lead, 2)

		requireContinues(t, again, sessionB, "")
	})

	t.Run("A resumed agent keeps reporting", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.reportClaudeCode(t, lead, sessionB)
		resumed := r.restartAndResume(t, "shop", lead, 2)
		requireContinues(t, resumed, sessionB, "")
		require.NotEmpty(t, resumed.Token, "the resumed agent has an Agent Token")
		r.reportClaudeCode(t, lead, sessionC)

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
		requireHookAnswersEmptyObject(t, r.reportInAgent(t, ag, "antigravity", antigravityHookInput(conversationC)))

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
			Board:     "work",
			ProjectId: r.ids["shop"], Name: "ag2", WorkingDirectory: folder, Command: "antigravity", Args: []string{"marker-ag2"},
		}))
		require.NoError(t, err)
		second := r.waitLaunch(t, folder, 2)
		ag2 := agentHandle{ID: res.Msg.GetAgent().GetAgentId(), Name: "ag2", Directory: folder, Token: second.Token}
		require.NotEqual(t, ag1.Token, ag2.Token)
		requireHookAnswersEmptyObject(t, r.runBeneath(t, folder, 1, reportSessionCommand("antigravity"), antigravityHookInput(conversationC1)))
		requireHookAnswersEmptyObject(t, r.runBeneath(t, folder, 2, reportSessionCommand("antigravity"), antigravityHookInput(conversationC2)))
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
			"taken":      r.reportInAgent(t, ag, "antigravity", antigravityHookInput(conversationC)),
			"later turn": r.reportInAgent(t, ag, "antigravity", `{"hookEventName":"PreInvocation","invocationNum":3,"conversationId":"`+conversationC+`"}`),
			"refused id": r.reportInAgent(t, ag, "antigravity", antigravityHookInput("--dangerously-skip-permissions")),
			"no input":   r.reportInAgent(t, ag, "antigravity", ""),
			"no Agent Token": runHookOutside(t, []string{"CAJEX_HOME=" + r.home}, antigravityHookInput(conversationC),
				"agent", "report-session", "--hook", "antigravity"),
			"Daemon not reachable": runHookOutside(t, unreachable, antigravityHookInput(conversationC),
				"agent", "report-session", "--hook", "antigravity"),
		}

		names := make([]string, 0, len(cases))
		for name := range cases {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			t.Run(name, func(t *testing.T) { requireHookAnswersEmptyObject(t, cases[name]) })
		}
	})
}

// ---- US-03 -----------------------------------------------------------------------------------------

func TestSessionReport_US03_CodexAndJunieAgentsAreResumable(t *testing.T) {
	t.Run("A Codex agent that reported its session is resumed into it", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "cx", "build-the-cart", "codex")
		first := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		cx := agentHandle{ID: team.GetAgentId(), Name: "cx", Directory: team.GetWorkingDirectory(), Token: first.Token}
		assert.Contains(t, strings.Join(first.Arguments, "\n"), "report-session --hook codex", "Codex is given the session hook")
		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(codexSessionX), "CODEX_THREAD_ID="+codexSessionX))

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

	t.Run("A Junie agent that reported its session is resumed into it", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		team := r.spawnOnProgram(t, lead, "jn", "build-the-cart", "junie")
		first := r.waitLaunch(t, team.GetWorkingDirectory(), 1)
		jn := agentHandle{ID: team.GetAgentId(), Name: "jn", Directory: team.GetWorkingDirectory(), Token: first.Token}
		assert.Contains(t, junieConfig(t, first), "report-session --hook junie", "Junie is given the session hook")
		requireHookQuiet(t, r.reportInAgent(t, jn, "junie", junieHookInput(junieSessionX)))

		again := r.restartAndResume(t, "shop", jn, 2)

		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, jn.ID).GetStatus(), "jn is running")
		requireJunieResumes(t, again, junieSessionX, "build-the-cart")
	})

	t.Run("A Junie agent that never reported cannot be resumed", func(t *testing.T) {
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
		newer := r.reportRPCInAgent(t, lead, "claude-code", sessionB, 7)
		require.False(t, newer.failed(), "the report of B is taken: %v %s", newer.Code, newer.Message)
		require.True(t, newer.Recorded)

		older := r.reportRPCInAgent(t, lead, "claude-code", sessionA, 5)

		assert.False(t, older.failed(), "an older report is not an error: %v %s", older.Code, older.Message)
		assert.False(t, older.Recorded, "the report is not recorded")
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionB, "")
	})

	t.Run("Repeating the same session changes nothing", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		first := r.reportRPCInAgent(t, lead, "claude-code", sessionB, 7)
		require.False(t, first.failed(), "%v %s", first.Code, first.Message)

		repeated := r.reportRPCInAgent(t, lead, "claude-code", sessionB, 9)

		assert.False(t, repeated.failed(), "%v %s", repeated.Code, repeated.Message)
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionB, "")
	})

	t.Run("A report without an Agent Token is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		report := r.reportFromOutside(t, "", "claude-code", sessionB, time.Now().UnixNano())
		cli := runHookOutside(t, []string{"CAJEX_HOME=" + r.home}, claudeCodeHookInput(sessionB), "agent", "report-session", "--hook", "claude-code")

		assert.Equal(t, connect.CodeUnauthenticated, report.Code, "refused as unauthenticated: %s", report.Message)
		requireHookQuiet(t, cli)
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A session that does not look like a conversation id is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		report := r.reportRPCInAgent(t, lead, "claude-code", "--dangerously-skip-permissions", time.Now().UnixNano())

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

				report := r.reportRPCInAgent(t, lead, "claude-code", id, time.Now().UnixNano())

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

		report := r.reportFromOutside(t, lead.Token, "claude-code", sessionB, time.Now().UnixNano())

		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
		requireContinues(t, r.resumeInto(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A report for an agent the Developer stopped is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		r.stopAgent(t, lead.ID)

		report := r.reportFromOutside(t, lead.Token, "claude-code", sessionB, time.Now().UnixNano())

		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
	})
}

// ---- US-05 -----------------------------------------------------------------------------------------

func TestSessionReport_US05_ReportingNeverDisturbsTheAgent(t *testing.T) {
	t.Run("The Daemon cannot be reached", func(t *testing.T) {
		env := []string{"CAJEX_HOME=" + NewTempHome(t), "CAJEX_AGENT_TOKEN=some-agent-token"}

		for _, protocol := range []string{"claude-code", "codex"} {
			input := claudeCodeHookInput(sessionB)
			if protocol == "codex" {
				input = codexHookInput(codexSessionX)
			}
			t.Run(protocol, func(t *testing.T) {
				requireHookQuiet(t, runHookOutside(t, env, input, "agent", "report-session", "--hook", protocol))
			})
		}
		t.Run("antigravity", func(t *testing.T) {
			requireHookAnswersEmptyObject(t, runHookOutside(t, env, antigravityHookInput(conversationC), "agent", "report-session", "--hook", "antigravity"))
		})
	})

	t.Run("A Claude Code sub-agent's session is ignored", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		requireHookQuiet(t, r.reportInAgent(t, lead, "claude-code",
			`{"hook_event_name":"SessionStart","source":"startup","session_id":"`+sessionS+`","agent_id":"a1b2c3","agent_type":"Explore"}`))

		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A nested Codex session is ignored", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")
		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(codexSessionX)))

		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(sessionS), "CODEX_THREAD_ID="+codexThreadT))

		requireCodexResumes(t, r.restartAndResume(t, "shop", cx, 2), codexSessionX, "")
	})

	t.Run("A nested Codex session is ignored when cx never reported its own", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")

		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(sessionS), "CODEX_THREAD_ID="+codexThreadT))

		r.stopAndStart(t)
		requireNotResumable(t, r.mustListed(t, cx.ID))
	})

	t.Run("A report from another program run beneath the agent is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		lead := r.lead(t, "shop")
		sessionA := sessionOf(t, r.waitLaunch(t, lead.Directory, 1))

		hook := r.reportInAgent(t, lead, "antigravity", antigravityHookInput(sessionS))
		report := r.reportRPCInAgent(t, lead, "antigravity", sessionS, time.Now().UnixNano())

		requireHookAnswersEmptyObject(t, hook)
		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
		requireContinues(t, r.restartAndResume(t, "shop", lead, 2), sessionA, "")
	})

	t.Run("A report from a second copy of the agent's own program run beneath it is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		ag := r.root(t, "shop", "ag", NewTempHome(t), "antigravity")
		requireHookAnswersEmptyObject(t, r.reportInAgent(t, ag, "antigravity", antigravityHookInput(conversationC)))

		hook := r.runBeneath(t, ag.Directory, 1, beneathAnotherCopy("agy", reportSessionCommand("antigravity")), antigravityHookInput(conversationN))
		report := r.reportRPCBeneath(t, ag.Directory, 1, "antigravity", conversationN, time.Now().UnixNano(), "agy")

		requireHookAnswersEmptyObject(t, hook)
		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
		again := r.restartAndResume(t, "shop", ag, 2)
		assert.Equal(t, conversationC, optionValue(t, again, "--conversation"), "ag keeps conversation C")
	})

	t.Run("A report from a second copy of Codex run beneath the agent is refused", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")
		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(codexSessionX)))

		hook := r.runBeneath(t, cx.Directory, 1, beneathAnotherCopy("codex", reportSessionCommand("codex")), codexHookInput(sessionS))
		report := r.reportRPCBeneath(t, cx.Directory, 1, "codex", sessionS, time.Now().UnixNano(), "codex")

		requireHookQuiet(t, hook)
		assert.True(t, report.failed(), "the report is refused")
		assert.False(t, report.Recorded)
		requireCodexResumes(t, r.restartAndResume(t, "shop", cx, 2), codexSessionX, "")
	})

	t.Run("The first report made as the program starts is not lost", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		folder := NewTempHome(t)
		r.reportAtStart(t, folder, "codex", codexHookInput(codexSessionX))
		cx := r.root(t, "shop", "cx", folder, "codex")
		requireHookQuiet(t, r.atStartReport(t, folder))

		again := r.restartAndResume(t, "shop", cx, 2)

		requireCodexResumes(t, again, codexSessionX, "")
	})

	t.Run("An outer Codex thread in the Daemon's environment does not hide a Codex agent's reports", func(t *testing.T) {
		r := newResumeRigWithEnv(t, []string{"CODEX_THREAD_ID=" + codexThreadT})
		r.project(t, "shop")
		cx := r.root(t, "shop", "cx", NewTempHome(t), "codex")

		requireHookQuiet(t, r.reportInAgent(t, cx, "codex", codexHookInput(codexSessionX)))

		r.stopAndStart(t)
		requireResumable(t, r.mustListed(t, cx.ID))
		requireCodexResumes(t, r.resumeInto(t, "shop", cx, 2), codexSessionX, "")
	})

	t.Run("Hooks are installed only where Cajex installs launch files today", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")

		lead := r.lead(t, "shop")

		hooks := claudeSessionHooks(t, r.waitLaunch(t, lead.Directory, 1))
		reports := 0
		for _, hook := range hooks {
			assert.Contains(t, hook, BinaryPath, "the hook is run by this Cajex program")
			if strings.Contains(hook, "agent report-session --hook claude-code") {
				reports++
			}
		}
		assert.Equal(t, 1, reports, "one session hook in the agent's own launch settings: %v", hooks)
		assert.Empty(t, filesMentioning(t, r.envValue("CLAUDE_CONFIG_DIR"), "report-session"),
			"the Developer's own Claude Code settings are not changed")
		assert.NoFileExists(t, filepath.Join(r.userHome, ".claude", "settings.json"), "no user-level Claude Code settings are written")
		assert.Empty(t, filesMentioning(t, filepath.Join(r.userHome, ".claude"), "report-session"))
		assert.Empty(t, filesMentioning(t, r.repos["shop"], "report-session"), "nothing is written into the Project's folder")
	})
}
