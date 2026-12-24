//go:build acceptance

package acceptance

// What the acceptance tests of Agent Team Tools (.sdd/2026-12-23-agent-team-tools/PRD.md) share: a Daemon whose Agent
// Programs are scripted stand-ins, the team "lead" → "coder" → "tester" with "other" beside it, and the Agent Tools
// called over stdio as an agent's program calls them. Answers are read as JSON by the names of ARCH.md section 7.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

const (
	teamOutside      = "this action is for the Developer only, or for an agent on itself and the agents it started"
	teamQuietNotice  = "quiet_notice"
	teamQuietTime    = 4 * time.Second
	teamNoticeWithin = 25 * time.Second

	// teamInboxPause is how long a test waits between two looks into an Inbox.
	teamInboxPause = 500 * time.Millisecond

	// teamToolWait bounds one Agent Tool call: a look at the programs may wait 10 s for one that does not answer.
	teamToolWait = 40 * time.Second
)

// teamStandIn stands in for every Agent Program. %s is the folder it shares with the test.
//
// Asked for a report ("agy models", "agy usage", "junie list-models", "opencode models"), it notes the question in
// "calls" and runs the answer the test put in "answers". Started as an agent, it keeps a folder of its own
// ("run-<pid>": arguments, token, launch settings, everything typed to it) and shows a running counter until it is
// settled; then its screen stands still. A test has it draw ("show"), run a command beneath itself ("run") or end
// ("exit") by putting a file there.
const teamStandIn = `#!/bin/sh
` + standInVersion + `shared=%s
me=$(basename "$0")
case "$me $1" in
  "agy models"|"agy usage"|"junie list-models"|"opencode models")
    printf '%%s %%s\n' "$me" "$*" >> "$shared/calls"
    exec sh "$shared/answers/$me-$1" "$@" ;;
esac
d="$shared/run-$$"
mkdir -p "$d"
: > "$d/args"
prev=""
for a in "$@"; do
  printf '%%s\n' "$a" >> "$d/args"
  [ "$prev" = "--settings" ] && cp "$a" "$d/settings.json"
  if [ "$prev" = "--model" ] && [ "$a" = "sonet" ]; then
    echo "There is no model called sonet"
    exit 1
  fi
  [ "$a" = "leave-at-once" ] && exit 0
  prev="$a"
done
printf '%%s' "$CAJEX_AGENT_TOKEN" > "$d/token"
stty -icanon -echo -icrnl min 1 time 0
exec 3<&0
cat <&3 > "$d/input" &
typed=$!
touch "$d/ready"
i=0
while :; do
  if [ -f "$d/show" ]; then
    mv "$d/show" "$d/showing"
    sh "$d/showing"
    touch "$d/shown"
  fi
  if [ -f "$d/run" ]; then
    mv "$d/run" "$d/running"
    sh "$d/running" > "$d/stdout" 2> "$d/stderr" < /dev/null
    echo $? > "$d/code.tmp"
    mv "$d/code.tmp" "$d/code"
  fi
  if [ -f "$d/exit" ]; then
    kill "$typed"
    exit 0
  fi
  if [ ! -f "$d/settled" ]; then
    i=$((i+1))
    printf '\rworking %%s' "$i"
  fi
  sleep 0.05
done
`

// ---- the Daemon and its programs -------------------------------------------------------------------

// teamOptions chooses how the Daemon of a teamRig is started.
type teamOptions struct {
	flags []string
	env   []string
}

type teamRig struct {
	*guardRig
	shared       string
	claudeConfig string
}

// newTeamRig starts a Daemon with Claude Code, Antigravity, Junie and OpenCode installed (stand-ins; Codex is not) and
// the open Project "shop".
func newTeamRig(t *testing.T, options teamOptions) *teamRig {
	t.Helper()
	shared, bin, home, claudeConfig := NewTempHome(t), NewTempHome(t), NewTempHome(t), NewTempHome(t)
	for _, name := range []string{"claude", "agy", "junie", "opencode"} {
		script := fmt.Sprintf(teamStandIn, shellQuote(shared))
		// Linux refuses to start a file that is still open for writing, also in a program another test starts meanwhile.
		syscall.ForkLock.RLock()
		err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700) // #nosec G306 -- a program the test runs
		syscall.ForkLock.RUnlock()
		require.NoError(t, err)
		// macOS checks a new program at its first start, one at a time: not while the Daemon waits for an answer.
		require.NoError(t, exec.Command(filepath.Join(bin, name), "--version").Run()) // #nosec G204 -- the stand-in just written
	}
	config := newGuardConfig(options.flags...)
	config.binDir, config.dump, config.home = bin, shared, NewTempHome(t)
	// Only the stand-ins can be found: the Developer's own programs are not on this PATH.
	config.env = append([]string{
		"PATH=" + bin + string(os.PathListSeparator) + systemPath, "HOME=" + home, "CLAUDE_CONFIG_DIR=" + claudeConfig, "SHELL=/bin/sh",
	}, options.env...)

	r := &teamRig{shared: shared, claudeConfig: claudeConfig}
	r.answerModels(t)
	r.answerUsage(t, 22, 36, teamReset)
	r.guardRig = config.start(t)
	r.project(t, "shop")
	return r
}

// quietly is a Daemon whose Quiet Time is teamQuietTime. The setting is given in the environment, which a Daemon that
// does not know it ignores.
func quietly(flags ...string) teamOptions {
	return teamOptions{flags: flags, env: []string{"CAJEX_QUIET_TIME=" + teamQuietTime.String()}}
}

// teamReset is when Antigravity's used limits reset, unless a test says otherwise.
var teamReset = time.Date(2027, time.January, 2, 3, 4, 5, 0, time.UTC)

// answer sets the shell script run when a program is asked, for example, "agy usage".
func (r *teamRig) answer(t *testing.T, program, question, script string) {
	t.Helper()
	folder := filepath.Join(r.shared, "answers")
	require.NoError(t, os.MkdirAll(folder, 0o700))
	next := filepath.Join(folder, ".next")
	require.NoError(t, os.WriteFile(next, []byte(script), 0o600))
	require.NoError(t, os.Rename(next, filepath.Join(folder, program+"-"+question)))
}

func (r *teamRig) answerModels(t *testing.T) {
	t.Helper()
	r.answer(t, "agy", "models", `echo "Fetching available models..." >&2
printf 'gemini-4-neon-high\tGemini Neon (High)\nclaude-opus-5-5-high\tClaude Opus 5.5 (High)\n'
`)
	r.answer(t, "junie", "list-models", `echo "Junie 26.12.2 (4327.11) (pid=1): log file: /dev/null" >&2
echo '{"models":[{"id":"gemini-3-flash-preview","displayName":"Gemini 3 Flash Preview","efforts":["low","high"],"defaultEffort":"high","default":false}]}'
`)
	r.answer(t, "opencode", "models", "printf 'opencode/big-pickle\\nlmstudio/google/gemma-3-4b\\n'\n")
}

// answerUsage has "agy usage" report the percentages left of its two limit groups' weekly and five hour limits, in
// the text form and the JSON form.
func (r *teamRig) answerUsage(t *testing.T, weekly, fiveHour int, reset time.Time) {
	t.Helper()
	type limit struct {
		group, id, name, window string
		left                    int
	}
	limits := []limit{
		{"Gemini Models", "gemini-weekly", "Weekly Limit Remaining", "weekly", weekly},
		{"Gemini Models", "gemini-5h", "Five Hour Limit Remaining", "5h", fiveHour},
		{"Claude and GPT models", "3p-weekly", "Weekly Limit Remaining", "weekly", weekly},
		{"Claude and GPT models", "3p-5h", "Five Hour Limit Remaining", "5h", fiveHour},
	}
	at := reset.UTC().Format(time.RFC3339)
	text := ""
	groups := []map[string]any{}
	for i, l := range limits {
		text += fmt.Sprintf("%s\t%s\t%d%%\t%s\n", l.group, l.name, l.left, at)
		if i%2 == 0 {
			groups = append(groups, map[string]any{"name": l.group, "description": "", "buckets": []map[string]any{}})
		}
		group := groups[len(groups)-1]
		group["buckets"] = append(group["buckets"].([]map[string]any), map[string]any{
			"id": l.id, "name": l.name, "description": "", "window": l.window, "remaining_fraction": float64(l.left) / 100, "reset_time": at,
		})
	}
	encoded, err := json.Marshal(map[string]any{
		"conversation_id": "", "status": "SUCCESS", "response": text, "duration_seconds": 0, "num_turns": 0,
		"command": map[string]any{"name": "usage", "data": map[string]any{"description": "", "groups": groups}},
	})
	require.NoError(t, err)
	r.answer(t, "agy", "usage", "case \"$*\" in\n  *json*) printf '%s\\n' "+shellQuote(string(encoded))+" ;;\n  *) printf '%s' "+shellQuote(text)+" ;;\nesac\n")
}

// timesAsked is how often a program was asked, for example, "agy usage".
func (r *teamRig) timesAsked(t *testing.T, question string) int {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(r.shared, "calls"))
	if os.IsNotExist(err) {
		return 0
	}
	require.NoError(t, err)
	return strings.Count(string(content), question)
}

// ---- the team ----------------------------------------------------------------------------------------

// teamMember is a running agent with the folder its stand-in shares with the test.
type teamMember struct {
	agentHandle
	WorktreeID string
	Branch     string
	run        string
}

// standInOf waits until the agent's program has started and returns the folder it keeps.
func (r *teamRig) standInOf(t *testing.T, agentID string) (run, token string) {
	t.Helper()
	pollUntil(t, agentWait, "the program of agent "+agentID+" to start", func() bool {
		started, err := filepath.Glob(filepath.Join(r.shared, "run-*", "ready"))
		require.NoError(t, err)
		for _, ready := range started {
			folder := filepath.Dir(ready)
			candidate := readDumpFile(t, folder, "token")
			if agentOfToken(t, candidate) == agentID {
				run, token = folder, candidate
				return true
			}
		}
		return false
	})
	return run, token
}

// agentOfToken is the agent an Agent Token was issued to.
func agentOfToken(t *testing.T, token string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3)
	content, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Agent string `json:"a"`
	}
	require.NoError(t, json.Unmarshal(content, &claims))
	return claims.Agent
}

// root starts a Root Agent of the project on the Board as the Developer.
func (r *teamRig) root(t *testing.T, project, name, board string) teamMember {
	t.Helper()
	res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: project, Name: name, WorkingDirectory: r.repos[project], Board: board,
	}))
	require.NoError(t, err)
	id := res.Msg.GetAgent().GetAgentId()
	run, token := r.standInOf(t, id)
	return teamMember{agentHandle: agentHandle{ID: id, Name: name, Token: token, Directory: r.repos[project]}, run: run}
}

// mate has caller start a Sub-agent in a worktree of its own, on the Board ("": the caller's).
func (r *teamRig) mate(t *testing.T, caller teamMember, name, task, board string) teamMember {
	t.Helper()
	team, err := r.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{Name: name, Role: "coder", TaskPrompt: task, Board: board})
	require.NoError(t, err)
	return r.memberOf(t, team.GetAgentId(), name, team.GetWorkingDirectory(), team.GetWorktreeId(), team.GetBranch())
}

func (r *teamRig) memberOf(t *testing.T, id, name, directory, worktreeID, branch string) teamMember {
	t.Helper()
	run, token := r.standInOf(t, id)
	return teamMember{agentHandle: agentHandle{ID: id, Name: name, Token: token, Directory: directory}, WorktreeID: worktreeID, Branch: branch, run: run}
}

// leadAndCoder is the smallest team: "lead", started by the Developer, and "coder", started by lead.
func (r *teamRig) leadAndCoder(t *testing.T) (lead, coder teamMember) {
	t.Helper()
	lead = r.root(t, "shop", "lead", "work")
	return lead, r.mate(t, lead, "coder", "add the login page", "")
}

// outsider is "other": an agent of the same Project started by another Root Agent, so outside lead's Agent Subtree.
func (r *teamRig) outsider(t *testing.T, board string) teamMember {
	t.Helper()
	captain := r.root(t, "shop", "captain", "elsewhere")
	return r.mate(t, captain, "other", "write the handbook", board)
}

func (r *teamRig) report(t *testing.T, agent teamMember, summary string) {
	t.Helper()
	_, err := r.orch.ReportResult(agentCtx(), bearer(agent.Token, &orchestratorv1.ReportResultRequest{Summary: summary}))
	require.NoError(t, err)
}

// endByItself makes the agent's program end on its own.
func (r *teamRig) endByItself(t *testing.T, agent teamMember) {
	t.Helper()
	require.NoError(t, os.WriteFile(filepath.Join(agent.run, "exit"), nil, 0o600))
	r.waitStatus(t, agent.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
}

// drop puts a file into the program's folder in one step, so the program never reads half of it.
func (m teamMember) drop(t *testing.T, name, content string) {
	t.Helper()
	next := filepath.Join(m.run, "."+name)
	require.NoError(t, os.WriteFile(next, []byte(content), 0o600))
	require.NoError(t, os.Rename(next, filepath.Join(m.run, name)))
}

// show has the program draw with a shell script on its screen.
func (m teamMember) show(t *testing.T, script string) {
	t.Helper()
	_ = os.Remove(filepath.Join(m.run, "shown"))
	m.drop(t, "show", script)
	pollUntil(t, agentWait, m.Name+" to draw", func() bool {
		_, err := os.Stat(filepath.Join(m.run, "shown"))
		return err == nil
	})
}

// settle has the program show the text and then stand still.
func (m teamMember) settle(t *testing.T, text string) {
	t.Helper()
	m.show(t, "printf '\\r\\033[K%s\\n' "+shellQuote(text)+"\ntouch "+shellQuote(filepath.Join(m.run, "settled"))+"\n")
}

// resume has the program show its running counter again.
func (m teamMember) resume(t *testing.T) {
	t.Helper()
	require.NoError(t, os.Remove(filepath.Join(m.run, "settled")))
}

// beneath has the program run a command and returns how it ended.
func (m teamMember) beneath(t *testing.T, script string) commandResult {
	t.Helper()
	_ = os.Remove(filepath.Join(m.run, "code"))
	m.drop(t, "run", script+"\n")
	return waitCommandResult(t, m.run)
}

// typed is everything typed to the program so far.
func (m teamMember) typed(t *testing.T) string {
	t.Helper()
	return readDumpFile(t, m.run, "input")
}

func (r *teamRig) requireEnded(t *testing.T, members ...teamMember) {
	t.Helper()
	for _, member := range members {
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, r.get(t, member.ID).GetStatus(), "%s has ended", member.Name)
	}
}

func (r *teamRig) requireStillRunning(t *testing.T, members ...teamMember) {
	t.Helper()
	for _, member := range members {
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, r.get(t, member.ID).GetStatus(), "%s is still running", member.Name)
	}
}

// ---- the Agent Tools ---------------------------------------------------------------------------------

// teamTools are the Agent Tools as one agent's program is offered them.
type teamTools struct {
	session *mcp.ClientSession
	offered []string
}

// toolsFor starts the Bridge with the Agent Token ("" for none).
func (r *teamRig) toolsFor(t *testing.T, token string) teamTools {
	t.Helper()
	cmd := exec.Command(BinaryPath, "mcp")
	env := developerEnv(r.daemon)
	if token != "" {
		env = agentEnv(r.daemon, token)
	}
	cmd.Env = cleanEnv(isolateClaudeConfig(t, env))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "acceptance", Version: "1"}, nil).Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	listing, stop := context.WithTimeout(ctx, teamToolWait)
	defer stop()
	listed, err := session.ListTools(listing, nil)
	require.NoError(t, err)
	tools := teamTools{session: session}
	for _, tool := range listed.Tools {
		tools.offered = append(tools.offered, tool.Name)
	}
	return tools
}

func (a teamTools) call(t *testing.T, tool string, input map[string]any) *mcp.CallToolResult {
	t.Helper()
	require.Contains(t, a.offered, tool, "the agent is offered the tool")
	ctx, cancel := context.WithTimeout(context.Background(), teamToolWait)
	defer cancel()
	result, err := a.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: input})
	require.NoError(t, err, "the tool %s answers", tool)
	return result
}

// ask calls a tool that is expected to succeed and reads its answer.
func ask[T any](t *testing.T, tools teamTools, tool string, input map[string]any) T {
	t.Helper()
	result := tools.call(t, tool, input)
	require.False(t, result.IsError, "%s was refused: %s", tool, bdToolText(result))
	encoded, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)
	var answer T
	require.NoError(t, json.Unmarshal(encoded, &answer), "the answer of %s: %s", tool, encoded)
	return answer
}

// requireToolRefused calls a tool and checks it is refused in exactly those words.
func requireToolRefused(t *testing.T, tools teamTools, tool string, input map[string]any, message string) {
	t.Helper()
	result := tools.call(t, tool, input)
	require.True(t, result.IsError, "%s should be refused", tool)
	assert.Equal(t, message, strings.TrimSpace(bdToolText(result)))
}

// ---- Quiet Notices --------------------------------------------------------------------------------------

type inboxEntry struct {
	FromAgentID string `json:"from_agent_id"`
	Kind        string `json:"kind"`
	Body        string `json:"body"`
}

// teamInbox is an agent's Inbox: reading marks Messages read, so it keeps those it has seen.
type teamInbox struct {
	tools teamTools
	seen  []inboxEntry
}

func (r *teamRig) inboxOf(t *testing.T, agent teamMember) *teamInbox {
	t.Helper()
	return &teamInbox{tools: r.toolsFor(t, agent.Token)}
}

// noticesAbout are the Quiet Notices about the agent received so far, oldest first.
func (i *teamInbox) noticesAbout(t *testing.T, agentID string) []string {
	t.Helper()
	read := ask[struct {
		Messages []inboxEntry `json:"messages"`
	}](t, i.tools, "cajex_read_inbox", map[string]any{})
	i.seen = append(i.seen, read.Messages...)
	bodies := []string{}
	for _, entry := range i.seen {
		if entry.Kind == teamQuietNotice && entry.FromAgentID == agentID {
			bodies = append(bodies, entry.Body)
		}
	}
	return bodies
}

// waitNotices waits until count Quiet Notices about the agent have arrived and returns them.
func (i *teamInbox) waitNotices(t *testing.T, agent teamMember, count int) []string {
	t.Helper()
	notices := []string{}
	pollUntil(t, teamNoticeWithin, "Quiet Notice "+strconv.Itoa(count)+" about "+agent.Name, func() bool {
		if notices = i.noticesAbout(t, agent.ID); len(notices) >= count {
			return true
		}
		time.Sleep(teamInboxPause)
		return false
	})
	require.Len(t, notices, count, "Quiet Notices about %s", agent.Name)
	return notices
}

// requireStays checks that, for the whole duration, no more than count Quiet Notices about the agent arrive.
func (i *teamInbox) requireStays(t *testing.T, agentID string, count int, duration time.Duration) {
	t.Helper()
	for deadline := time.Now().Add(duration); time.Now().Before(deadline); time.Sleep(teamInboxPause) {
		require.Len(t, i.noticesAbout(t, agentID), count, "Quiet Notices about agent %s", agentID)
	}
}
