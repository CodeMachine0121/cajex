package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// teamRig is a daemon whose spawned agents run a harmless long sleep, with one open project and its root agent.
type teamRig struct {
	home        string
	projectID   string
	rootAgentID string
	key         orchestrator.AgentTokenKeyDomain
}

func newTeamRig(t *testing.T, extraDaemonArgs ...string) *teamRig {
	t.Helper()
	home := startTestDaemon(t, append([]string{"--program-models", "claude-code=opus"}, extraDaemonArgs...)...)
	projectID := openProject(t, home, "shop")
	// The root agent works in the Project Folder, where its Sub-agents' worktrees are cut from.
	code, stdout, stderr := runAgentCommand("start", "--home", home, "--project", "shop", "--name", "R1", "--dir", projectFolderOf(t, home, "shop"), "--board", "work", "--", "claude", "sleep", "300")
	require.Equal(t, 0, code, stderr)
	secret, err := os.ReadFile(filepath.Join(home, "agent-token.key"))
	require.NoError(t, err)
	key, err := orchestrator.NewAgentTokenKeyDomain(secret)
	require.NoError(t, err)
	return &teamRig{home: home, projectID: projectID, rootAgentID: strings.TrimSpace(stdout), key: key}
}

// mustResolve is the folder with links resolved.
func mustResolve(t *testing.T, folder string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(folder)
	require.NoError(t, err)
	return resolved
}

// projectFolderOf is the Project Folder of the named Project, as the Daemon lists it.
func projectFolderOf(t *testing.T, home, name string) string {
	t.Helper()
	var listed, stderr lockedBuffer
	require.Equal(t, 0, runProject([]string{"list", "--home", home}, &listed, &stderr), stderr.String())
	for _, line := range strings.Split(listed.String(), "\n") {
		if fields := strings.Split(line, "\t"); len(fields) > 3 && fields[1] == name {
			return fields[3]
		}
	}
	t.Fatalf("project %s is not listed", name)
	return ""
}

// tokenOf is the Agent Token of an agent of the rig's project.
func (r *teamRig) tokenOf(agentID string, depth int) string {
	return r.key.Issue(orchestrator.AgentTokenClaimsVo{ProjectID: r.projectID, AgentID: agentID, SpawnDepth: depth, ExpiresAt: time.Now().Add(time.Hour)})
}

type commandResult struct {
	code           int
	stdout, stderr string
}

func (r *teamRig) orchestrate(t *testing.T, token string, args ...string) commandResult {
	t.Helper()
	t.Setenv("CAJEX_AGENT_TOKEN", token)
	var stdout, stderr bytes.Buffer
	code := runOrchestrator(append(args, "--home", r.home), &stdout, &stderr)
	return commandResult{code, stdout.String(), stderr.String()}
}

func (r *teamRig) inbox(t *testing.T, token, stdin string, args ...string) commandResult {
	t.Helper()
	t.Setenv("CAJEX_AGENT_TOKEN", token)
	var stdout, stderr bytes.Buffer
	code := runInbox(append(args, "--home", r.home), strings.NewReader(stdin), &stdout, &stderr)
	return commandResult{code, stdout.String(), stderr.String()}
}

// hookingAgent is an agent program that runs "cajex inbox" when the test asks for it, as the program's hooks do: a call
// about a turn counts only when it comes from the agent's own work.
type hookingAgent struct {
	folder string
}

func newHookingAgent(t *testing.T) hookingAgent {
	t.Helper()
	return hookingAgent{folder: t.TempDir()}
}

// program writes the agent program and returns its path. Started with "sleep 300" it only sleeps.
func (a hookingAgent) program(t *testing.T) string {
	t.Helper()
	path := filepath.Join(a.folder, "program")
	script := "#!/bin/sh\ncase \"$*\" in *'sleep 300'*) exec sleep 300 ;; esac\ncd '" + a.folder + "' || exit 1\n" +
		"while :; do\nif [ -f go ]; then\nrm go\n" + runCajexEnvironment + "=1 '" + os.Args[0] + "' inbox $(cat args) <in >out 2>err\necho $? >ended\nmv ended code\nfi\nsleep 0.02\ndone\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700)) // #nosec G306 -- test executable
	return path
}

// inbox has the agent run "cajex inbox" with the arguments.
func (a hookingAgent) inbox(t *testing.T, stdin string, args ...string) commandResult {
	t.Helper()
	write := func(name, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(a.folder, name), []byte(content), 0o600))
	}
	read := func(name string) string {
		content, err := os.ReadFile(filepath.Join(a.folder, name)) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		return string(content)
	}
	write("args", strings.Join(args, " "))
	write("in", stdin)
	write("go", "")
	require.Eventually(t, func() bool { _, err := os.Stat(filepath.Join(a.folder, "code")); return err == nil }, 20*time.Second, 10*time.Millisecond)
	code, err := strconv.Atoi(strings.TrimSpace(read("code")))
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(a.folder, "code")))
	return commandResult{code, read("out"), read("err")}
}

func TestRunOrchestrator_UsageAndMissingToken(t *testing.T) {
	t.Setenv("CAJEX_AGENT_TOKEN", "")
	home := filepath.Join(shortHome(t), "nothing")
	tests := []struct {
		name         string
		args         []string
		expectedCode int
		expectedText string
	}{
		{name: "no sub-command", expectedCode: 2, expectedText: "usage: cajex orchestrator"},
		{name: "unknown sub-command", args: []string{"frobnicate"}, expectedCode: 2, expectedText: "usage: cajex orchestrator"},
		{name: "send needs two words", args: []string{"send", "a1"}, expectedCode: 2, expectedText: "usage: cajex orchestrator"},
		{name: "report needs one word", args: []string{"report"}, expectedCode: 2, expectedText: "usage: cajex orchestrator"},
		{name: "bad flag", args: []string{"list", "--nope"}, expectedCode: 2, expectedText: "usage: cajex orchestrator"},
		{name: "spawn without a token", args: []string{"spawn", "--name", "W", "--home", home}, expectedCode: 1, expectedText: "cajex orchestrator: CAJEX_AGENT_TOKEN is not set"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := runOrchestrator(tt.args, &stdout, &stderr)

			assert.Equal(t, tt.expectedCode, code)
			assert.Empty(t, stdout.String())
			assert.Contains(t, stderr.String(), tt.expectedText)
		})
	}
}

func TestRunOrchestrator_WithoutADaemon(t *testing.T) {
	t.Setenv("CAJEX_AGENT_TOKEN", "token")
	home := filepath.Join(shortHome(t), "nothing")
	var stdout, stderr bytes.Buffer

	code := runOrchestrator([]string{"list", "--home", home}, &stdout, &stderr)

	assert.Equal(t, 1, code)
	assert.Contains(t, stderr.String(), "cajex orchestrator: cannot reach the cajex daemon at "+filepath.Join(home, "cajex.sock"))
}

func TestRunOrchestrator_SpawnListSendAndReportByHand(t *testing.T) {
	rig := newTeamRig(t)
	root := rig.tokenOf(rig.rootAgentID, 0)

	spawned := rig.orchestrate(t, root, "spawn", "--name", "Worker", "--role", "coder", "--task", "add login")
	require.Equal(t, 0, spawned.code, spawned.stderr)
	fields := strings.Split(strings.TrimSpace(spawned.stdout), "\t")
	require.Len(t, fields, 4)
	workerID, branch, folder, worktreeID := fields[0], fields[1], fields[2], fields[3]
	assert.Equal(t, "cajex/worker", branch)
	assert.DirExists(t, folder)
	assert.Equal(t, filepath.Join("worktrees", "shop", "cajex", "worker"), strings.TrimPrefix(folder, mustResolve(t, rig.home)+string(filepath.Separator)))
	assert.NotEmpty(t, worktreeID)
	worker := rig.tokenOf(workerID, 1)

	t.Run("the list shows the whole team with a dash for what is empty", func(t *testing.T) {
		listed := rig.orchestrate(t, root, "list")

		require.Equal(t, 0, listed.code, listed.stderr)
		lines := strings.Split(strings.TrimSpace(listed.stdout), "\n")
		require.Len(t, lines, 3)
		assert.Equal(t, []string{"ID", "NAME", "BOARD", "ROLE", "STATUS", "PARENT", "DEPTH", "BRANCH", "WORKTREE", "MODEL", "PROGRAM", "LEVEL", "NOTE"}, strings.Fields(lines[0]))
		assert.Equal(t, []string{rig.rootAgentID, "R1", "work", "-", "running", "-", "0", "-", "-", "-", "claude-code", "auto", "-"}, strings.Fields(lines[1]))
		assert.Equal(t, []string{workerID, "Worker", "work", "coder", "running", rig.rootAgentID, "1", "cajex/worker", worktreeID, "-", "claude-code", "auto", "-"}, strings.Fields(lines[2]))
	})
	t.Run("a Sub-agent spawned on an allowed model shows it in the list", func(t *testing.T) {
		reviewer := rig.orchestrate(t, root, "spawn", "--name", "Reviewer", "--role", "reviewer", "--task", "review", "--workspace", "project_folder",
			"--program", "claude-code", "--model", "opus", "--permission-level", "approve_edits")
		require.Equal(t, 0, reviewer.code, reviewer.stderr)
		reviewerID := strings.Split(strings.TrimSpace(reviewer.stdout), "\t")[0]

		listed := rig.orchestrate(t, root, "list")

		require.Equal(t, 0, listed.code, listed.stderr)
		row := ""
		for _, line := range strings.Split(listed.stdout, "\n") {
			if strings.HasPrefix(line, reviewerID) {
				row = line
			}
		}
		fields := strings.Fields(row)
		require.NotEmpty(t, fields)
		assert.Equal(t, []string{"opus", "claude-code", "approve_edits", "-"}, fields[len(fields)-4:])
	})
	t.Run("a model the Developer does not allow is refused", func(t *testing.T) {
		refused := rig.orchestrate(t, root, "spawn", "--name", "Other", "--role", "reviewer", "--task", "review", "--model", "haiku")

		assert.Equal(t, 1, refused.code)
		assert.Equal(t, "cajex orchestrator: model haiku is not allowed for Claude Code; allowed: opus\n", refused.stderr)
	})
	t.Run("a message is read once, as text, and then there is none", func(t *testing.T) {
		sent := rig.orchestrate(t, root, "send", workerID, "use JWT")
		require.Equal(t, 0, sent.code, sent.stderr)
		assert.Regexp(t, `^sent msg-[0-9a-f]{12}\n$`, sent.stdout)

		first := rig.inbox(t, worker, "")
		again := rig.inbox(t, worker, "")

		assert.Equal(t, 0, first.code, first.stderr)
		assert.Contains(t, first.stdout, "[cajex] 1 unread message(s)")
		assert.Regexp(t, `--- request from R1 \(`+rig.rootAgentID+`\) at \d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ, message msg-[0-9a-f]{12} ---\n  use JWT`, first.stdout)
		assert.Equal(t, "no unread messages\n", again.stdout)
	})
	t.Run("an empty message is refused", func(t *testing.T) {
		refused := rig.orchestrate(t, root, "send", workerID, "")

		assert.Equal(t, 1, refused.code)
		assert.Empty(t, refused.stdout)
		assert.Equal(t, "cajex orchestrator: message body is required\n", refused.stderr)
	})
	t.Run("a Sub-agent reports and its parent reads a result report", func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(folder, "login.txt"), []byte("a\nb\nc\n"), 0o644))

		reported := rig.orchestrate(t, worker, "report", "login done")

		require.Equal(t, 0, reported.code, reported.stderr)
		assert.Equal(t, "reported to "+rig.rootAgentID+" (1 files changed, 3 insertions(+), 0 deletions(-))\n", reported.stdout)
		read := rig.inbox(t, root, "")
		assert.Contains(t, read.stdout, "--- result report from Worker ("+workerID+")")
		assert.Contains(t, read.stdout, "login done")
	})
	t.Run("a root agent cannot report", func(t *testing.T) {
		refused := rig.orchestrate(t, root, "report", "done")

		assert.Equal(t, 1, refused.code)
		assert.Equal(t, "cajex orchestrator: agent has no parent to report to\n", refused.stderr)
	})
}

func TestRunInbox(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	claude, codex, antigravity := newHookingAgent(t), newHookingAgent(t), newHookingAgent(t)
	rig := newTeamRig(t, "--agent-wake", "off", "--program-path", "claude-code="+claude.program(t), "--program-path", "codex="+codex.program(t),
		"--program-path", "antigravity="+antigravity.program(t))
	root := rig.tokenOf(rig.rootAgentID, 0)
	spawnWorker := func(name, program string) (string, string) {
		spawned := rig.orchestrate(t, root, "spawn", "--name", name, "--role", "coder", "--task", "add login", "--workspace", "project_folder", "--program", program)
		require.Equal(t, 0, spawned.code, spawned.stderr)
		id := strings.Split(strings.TrimSpace(spawned.stdout), "\t")[0]
		return id, rig.tokenOf(id, 1)
	}
	workerID, worker := spawnWorker("Worker", "claude-code")
	codexID, codexToken := spawnWorker("CodexWorker", "codex")
	antigravityID, antigravityToken := spawnWorker("AntigravityWorker", "antigravity")
	deliverTo := func(targetID, body string) {
		sent := rig.orchestrate(t, root, "send", targetID, body)
		require.Equal(t, 0, sent.code, sent.stderr)
	}
	deliver := func(body string) { deliverTo(workerID, body) }

	t.Run("hook: unread messages are shown when a turn begins and marked read", func(t *testing.T) {
		deliver("use JWT")

		shown := claude.inbox(t, `{"hook_event_name":"UserPromptSubmit"}`, "--hook")

		assert.Equal(t, 0, shown.code)
		assert.Contains(t, shown.stdout, "use JWT")
		assert.NotContains(t, shown.stdout, `"decision"`)
		assert.Empty(t, claude.inbox(t, `{"hook_event_name":"UserPromptSubmit"}`, "--hook").stdout)
	})
	t.Run("hook: an agent about to stop is told to continue with the message as the reason", func(t *testing.T) {
		deliver("use JWT")

		held := claude.inbox(t, `{"hook_event_name":"Stop"}`, "--hook")

		assert.Equal(t, 0, held.code)
		assert.JSONEq(t, `{"decision":"block","reason":"[cajex] 1 unread message(s)\n--- request from R1 (`+rig.rootAgentID+`) at `+
			strings.TrimSpace(strings.SplitN(strings.SplitN(held.stdout, " at ", 2)[1], " ---", 2)[0])+` ---\n  use JWT"}`, held.stdout)
	})
	t.Run("hook: nothing is shown and nobody is held back when there is nothing unread", func(t *testing.T) {
		for _, event := range []string{"UserPromptSubmit", "Stop"} {
			quiet := claude.inbox(t, `{"hook_event_name":"`+event+`"}`, "--hook")

			assert.Equal(t, 0, quiet.code)
			assert.Empty(t, quiet.stdout)
		}
	})
	t.Run("hook: input that cannot be read is treated like a turn that begins", func(t *testing.T) {
		deliver("hello")

		shown := claude.inbox(t, "not json", "--hook")

		assert.Equal(t, 0, shown.code)
		assert.Contains(t, shown.stdout, "hello")
		assert.NotContains(t, shown.stdout, `"decision"`)
	})
	t.Run("hook: every failure stays quiet on stdout and exits 0", func(t *testing.T) {
		missing := rig.inbox(t, "", "", "--hook")
		refused := rig.inbox(t, "not-a-token", `{"hook_event_name":"Stop"}`, "--hook")
		t.Setenv("CAJEX_AGENT_TOKEN", worker)
		var stdout, stderr bytes.Buffer
		unreachable := runInbox([]string{"--hook", "--home", filepath.Join(shortHome(t), "nothing")}, strings.NewReader(""), &stdout, &stderr)

		assert.Equal(t, 0, missing.code)
		assert.Contains(t, missing.stderr, "CAJEX_AGENT_TOKEN is not set")
		assert.Equal(t, 0, refused.code)
		assert.Contains(t, refused.stderr, "agent token is missing or invalid")
		assert.Equal(t, 0, unreachable)
		assert.Contains(t, stderr.String(), "cannot reach the cajex daemon")
		assert.Empty(t, missing.stdout+refused.stdout+stdout.String())
	})
	protocols := []struct {
		name           string
		agent          hookingAgent
		agentID        string
		token          string
		args           []string
		input          string
		unread         bool
		expectedShown  string
		expectedJSON   string
		expectedStdout string
		expectedUnread bool
	}{
		{name: "Claude Code named: a turn shows the message", agent: claude, agentID: workerID, token: worker, args: []string{"--hook", "claude-code"}, input: `{"hook_event_name":"UserPromptSubmit"}`, unread: true, expectedShown: "proto"},
		{name: "Codex: a turn shows the message", agent: codex, agentID: codexID, token: codexToken, args: []string{"--hook", "codex"}, input: `{"hook_event_name":"UserPromptSubmit"}`, unread: true, expectedShown: "proto"},
		{name: "Codex: a stop is blocked with the message", agent: codex, agentID: codexID, token: codexToken, args: []string{"--hook=codex"}, input: `{"hook_event_name":"Stop","stop_hook_active":false}`, unread: true, expectedJSON: `"decision":"block"`},
		{name: "Antigravity: the turn's first model call gets the message as a system message", agent: antigravity, agentID: antigravityID, token: antigravityToken, args: []string{"--hook", "antigravity"},
			input: `{"hookEventName":"PreInvocation","invocationNum":0}`, unread: true, expectedJSON: `{"injectSteps":[{"systemMessage":{"systemMessage":"[cajex] 1 unread message(s)`},
		{name: "Antigravity: a later model call reads nothing", agent: antigravity, agentID: antigravityID, token: antigravityToken, args: []string{"--hook", "antigravity"},
			input: `{"hookEventName":"PreInvocation","invocationNum":3}`, unread: true, expectedStdout: "{}\n", expectedUnread: true},
		{name: "Antigravity: a stop is continued with the message", agent: antigravity, agentID: antigravityID, token: antigravityToken, args: []string{"--hook", "antigravity"},
			input: `{"hookEventName":"Stop","continuationActive":false}`, unread: true, expectedJSON: `{"decision":"continue","reason":"[cajex] 1 unread message(s)`},
		{name: "Antigravity: a stop a Stop hook caused reads nothing", agent: antigravity, agentID: antigravityID, token: antigravityToken, args: []string{"--hook", "antigravity"},
			input: `{"hookEventName":"Stop","continuationActive":true}`, unread: true, expectedStdout: "{}\n", expectedUnread: true},
		{name: "Antigravity: nothing unread is an empty answer", agent: antigravity, agentID: antigravityID, token: antigravityToken, args: []string{"--hook", "antigravity"},
			input: `{"hookEventName":"Stop","continuationActive":false}`, expectedStdout: "{}\n"},
	}
	for _, tt := range protocols {
		t.Run("hook protocol: "+tt.name, func(t *testing.T) {
			if tt.unread {
				deliverTo(tt.agentID, "proto")
			}

			answered := tt.agent.inbox(t, tt.input, tt.args...)

			assert.Equal(t, 0, answered.code, answered.stderr)
			switch {
			case tt.expectedShown != "":
				assert.Contains(t, answered.stdout, tt.expectedShown)
				assert.NotContains(t, answered.stdout, "{")
			case tt.expectedJSON != "":
				assert.Contains(t, answered.stdout, tt.expectedJSON)
				assert.True(t, json.Valid([]byte(answered.stdout)), answered.stdout)
			default:
				assert.Equal(t, tt.expectedStdout, answered.stdout)
			}
			left := rig.inbox(t, tt.token, "")
			if tt.expectedUnread {
				assert.Contains(t, left.stdout, "proto", "the message stays unread for the next turn")
			} else {
				assert.Equal(t, "no unread messages\n", left.stdout)
			}
		})
	}
	t.Run("hook protocol: a mismatched program hook is refused and leaves messages unread", func(t *testing.T) {
		deliver("keep-me")

		refused := claude.inbox(t, `{"hookEventName":"PreInvocation","invocationNum":0}`, "--hook", "antigravity")

		assert.Equal(t, 0, refused.code)
		assert.Equal(t, "{}\n", refused.stdout)
		assert.Contains(t, refused.stderr, "the report does not come from the agent's own program")
		assert.Contains(t, rig.inbox(t, worker, "").stdout, "keep-me")
	})
	t.Run("hook protocol: Antigravity is told nothing to say when the hook fails, even without a token", func(t *testing.T) {
		missing := rig.inbox(t, "", `{"hookEventName":"Stop"}`, "--hook", "antigravity")
		refused := rig.inbox(t, "not-a-token", `{"hookEventName":"PreInvocation","invocationNum":0}`, "--hook", "antigravity")

		assert.Equal(t, 0, missing.code)
		assert.Equal(t, "{}\n", missing.stdout)
		assert.Contains(t, missing.stderr, "CAJEX_AGENT_TOKEN is not set")
		assert.Equal(t, 0, refused.code)
		assert.Equal(t, "{}\n", refused.stdout)
	})
	t.Run("hook: a call from outside the agent's work still shows the messages, but cannot wait in the agent's place", func(t *testing.T) {
		deliver("for the agent")

		waited := rig.inbox(t, worker, "", "--wait", "--hook", "claude-code")
		shown := rig.inbox(t, worker, `{"hook_event_name":"UserPromptSubmit"}`, "--hook")

		assert.Equal(t, commandResult{}, waited)
		assert.Contains(t, shown.stdout, "for the agent")
	})
	t.Run("hook: an unknown protocol is a usage error", func(t *testing.T) {
		assert.Equal(t, 2, rig.inbox(t, worker, "", "--hook", "aider").code)
		assert.Equal(t, 2, rig.inbox(t, worker, "", "--hook=aider").code)
	})
	t.Run("without --hook failures are unsuccessful and usage errors are refused", func(t *testing.T) {
		missing := rig.inbox(t, "", "")
		refused := rig.inbox(t, "not-a-token", "")
		var stdout, stderr bytes.Buffer
		usage := runInbox([]string{"unexpected"}, strings.NewReader(""), &stdout, &stderr)

		assert.Equal(t, 1, missing.code)
		assert.Equal(t, 1, refused.code)
		assert.Equal(t, 2, usage)
		assert.Contains(t, stderr.String(), "usage: cajex inbox")
	})
}

func TestRunMcp(t *testing.T) {
	t.Run("without an Agent Token it serves no tool", func(t *testing.T) {
		t.Setenv("CAJEX_AGENT_TOKEN", "")
		var stdout, stderr lockedBuffer
		requests, input := io.Pipe()
		exit := make(chan int, 1)
		go func() { exit <- runMcp([]string{"--home", t.TempDir()}, requests, &stdout, &stderr) }()

		_, err := io.WriteString(input, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"agy","version":"1"}}}`+"\n"+
			`{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"+`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`+"\n")
		require.NoError(t, err)
		require.Eventually(t, func() bool { return strings.Contains(stdout.String(), `"id":2`) }, 5*time.Second, 10*time.Millisecond)
		require.NoError(t, input.Close())

		assert.Equal(t, 0, <-exit, stderr.String())
		assert.Contains(t, stdout.String(), `"name":"cajex-orchestrator"`)
		assert.Contains(t, stdout.String(), `"tools":[]`, "a session the Developer runs on their own gets no agent tool")
	})
	t.Run("a stray argument is a usage error", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := runMcp([]string{"extra"}, strings.NewReader(""), &stdout, &stderr)

		assert.Equal(t, 2, code)
		assert.Contains(t, stderr.String(), "usage: cajex mcp")
	})
	t.Run("it serves the tools for the token's agent until stdin closes", func(t *testing.T) {
		rig := newTeamRig(t)
		t.Setenv("CAJEX_AGENT_TOKEN", rig.tokenOf(rig.rootAgentID, 0))
		stdinReader, stdinWriter := io.Pipe()
		stdoutReader, stdoutWriter := io.Pipe()
		exit := make(chan int, 1)
		var stderr lockedBuffer
		go func() {
			exit <- runMcp([]string{"--home", rig.home}, stdinReader, stdoutWriter, &stderr)
			_ = stdoutWriter.Close()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, &mcp.IOTransport{Reader: stdoutReader, Writer: stdinWriter}, nil)
		require.NoError(t, err)

		listed, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_list_agents"})

		require.NoError(t, err)
		require.False(t, listed.IsError)
		agents := listed.StructuredContent.(map[string]any)["agents"].([]any)
		require.Len(t, agents, 1)
		assert.Equal(t, rig.rootAgentID, agents[0].(map[string]any)["agent_id"])

		require.NoError(t, stdinWriter.Close())
		select {
		case code := <-exit:
			assert.Equal(t, 0, code, stderr.String())
		case <-time.After(10 * time.Second):
			t.Fatal("the bridge did not stop when stdin closed")
		}
	})
}

func TestRunOrchestrator_SpawnChoosesTheWorkspace(t *testing.T) {
	rig := newTeamRig(t)
	root := rig.tokenOf(rig.rootAgentID, 0)
	spawned := rig.orchestrate(t, root, "spawn", "--name", "Worker", "--role", "coder", "--task", "add login")
	require.Equal(t, 0, spawned.code, spawned.stderr)
	workerFields := strings.Split(strings.TrimSpace(spawned.stdout), "\t")
	require.Len(t, workerFields, 4)

	tests := []struct {
		name             string
		args             []string
		expectedBranch   string
		expectedFolder   string
		expectedWorktree string
		expectedCode     int
		expectedText     string
	}{
		{
			name:           "a shared worktree joins the other agent's folder and branch",
			args:           []string{"--name", "Pair", "--role", "tester", "--task", "test it", "--workspace", "shared_worktree", "--share-with", workerFields[0]},
			expectedBranch: "cajex/worker", expectedFolder: workerFields[2], expectedWorktree: workerFields[3],
		},
		{
			name:           "the project folder has no branch of its own",
			args:           []string{"--name", "Reader", "--role", "researcher", "--task", "read", "--workspace", "project_folder"},
			expectedBranch: "-", expectedWorktree: "-",
		},
		{
			name:         "an unknown workspace is refused",
			args:         []string{"--name", "W", "--role", "coder", "--task", "t", "--workspace", "sandbox"},
			expectedCode: 1, expectedText: "workspace must be one of new_worktree, shared_worktree, project_folder",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := rig.orchestrate(t, root, append([]string{"spawn"}, tt.args...)...)

			require.Equal(t, tt.expectedCode, result.code, result.stderr)
			if tt.expectedCode != 0 {
				assert.Contains(t, result.stderr, tt.expectedText)
				return
			}
			fields := strings.Split(strings.TrimSpace(result.stdout), "\t")
			require.Len(t, fields, 4)
			assert.Equal(t, tt.expectedBranch, fields[1])
			assert.DirExists(t, fields[2])
			assert.Equal(t, tt.expectedWorktree, fields[3])
			if tt.expectedFolder != "" {
				assert.Equal(t, tt.expectedFolder, fields[2])
			}
		})
	}
}

func TestDash(t *testing.T) {
	tests := []struct {
		name, value, expected string
	}{
		{name: "an empty value is a dash", value: "", expected: "-"},
		{name: "a plain value is kept", value: "cajex/worker", expected: "cajex/worker"},
		{name: "terminal sequences and line breaks never reach the terminal", value: "evil\x1b]0;title\x07\nname", expected: "evil name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, dash(tt.value))
		})
	}
}
