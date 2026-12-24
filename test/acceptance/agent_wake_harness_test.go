//go:build acceptance

package acceptance

// What the acceptance tests of Agent Wake (.sdd/2026-12-24-agent-wake/PRD.md) share: a Daemon whose Agent Programs are
// the stand-ins of ./standin, agents on a chosen program, and the Agent Tools called as an agent's program calls them.
// "Starts working" is a turn the stand-in began by itself after being woken its own program's way; "sees" is what
// Cajex's hooks printed in that turn; "working" and "idle" are inside and outside a turn, which the test ends.

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

const (
	claudeCode  = "claude-code"
	antigravity = "antigravity"
	codex       = "codex"
	openCode    = "opencode"
	junie       = "junie"

	cannotBeWoken = "cannot be woken"

	// wakeWithin is how long a test waits for a wake: a try that found the agent not yet reachable is repeated.
	wakeWithin = 20 * time.Second
	// failuresWithin is how long a test waits for three failed tries of shortWakeWait each.
	failuresWithin = 40 * time.Second

	usualWakeWait = "5s"
	shortWakeWait = "2s"
)

// ---- the Daemon ----------------------------------------------------------------------------------------

// wakeRig is a Daemon with all five Agent Programs installed (stand-ins) and the open Project "shop".
type wakeRig struct {
	*teamRig
	config *guardConfig
}

// newWakeRig starts the Daemon with the settings, given in the environment ("CAJEX_WAKE_WAIT=2s"): a Daemon that does
// not know one ignores it.
func newWakeRig(t *testing.T, settings ...string) *wakeRig {
	t.Helper()
	return newWakeRigWith(t, wakeOptions{settings: settings})
}

// wakeOptions chooses how the Daemon of a wakeRig is started.
type wakeOptions struct {
	settings []string
	flags    []string
	// concurrency is how many agents of a Project may be alive; "" for no limit.
	concurrency string
	// kept has the records outlive the Daemon.
	kept bool
}

func newWakeRigWith(t *testing.T, options wakeOptions) *wakeRig {
	t.Helper()
	shared, home, claudeConfig := NewTempHome(t), NewTempHome(t), NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(shared, "cajex"), []byte(BinaryPath), 0o600))
	concurrency := "0"
	if options.concurrency != "" {
		concurrency = options.concurrency
	}
	config := newGuardConfig(append([]string{"--message-rate", "0", "--project-concurrency", concurrency}, options.flags...)...)
	config.binDir, config.dump, config.home, config.fileDB = WakeProgramsDir, shared, NewTempHome(t), options.kept
	config.env = append([]string{
		"PATH=" + WakeProgramsDir + string(os.PathListSeparator) + systemPath, "HOME=" + home,
		"CLAUDE_CONFIG_DIR=" + claudeConfig, "SHELL=/bin/sh", "WAKE_SHARED=" + shared,
		"CODEX_HOME=" + filepath.Join(home, ".codex"), "JUNIE_HOME=" + filepath.Join(home, ".junie"),
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
	}, options.settings...)
	r := &wakeRig{teamRig: &teamRig{shared: shared, claudeConfig: claudeConfig}, config: config}
	r.guardRig = config.start(t)
	r.project(t, "shop")
	return r
}

// restartAndResume stops the Daemon, starts it again on the same records and has the Developer resume "shop".
func (r *wakeRig) restartAndResume(t *testing.T) {
	t.Helper()
	r.restart(t)
	r.resume(t)
}

func (r *wakeRig) restart(t *testing.T) {
	t.Helper()
	r.daemon.Stop(t)
	// The programs' folders are forgotten, so that their next start is told apart from this one.
	runs, err := filepath.Glob(filepath.Join(r.shared, "run-*"))
	require.NoError(t, err)
	for _, run := range runs {
		require.NoError(t, os.RemoveAll(run))
	}
	ids, repos := r.ids, r.repos
	r.guardRig = r.config.start(t)
	r.ids, r.repos = ids, repos
	t.Cleanup(func() { r.stopAll(ids["shop"]) })
}

func (r *wakeRig) resume(t *testing.T) {
	t.Helper()
	_, err := openProject(r.projects, "shop")
	require.NoError(t, err)
	resumed := RunCLI(t, developerEnv(r.daemon), "project", "resume", "shop")
	require.Equal(t, 0, resumed.ExitCode, resumed.Stderr)
}

// ---- agents --------------------------------------------------------------------------------------------

// wakeAgent is a running agent whose program is a stand-in of ./standin.
type wakeAgent struct {
	teamMember
	t     *testing.T
	rig   *wakeRig
	tools *teamTools
}

// programTurn and programState are what the stand-in tells of itself (standin.Turn, standin.State).
type programTurn struct {
	Cause string   `json:"cause"`
	Seen  []string `json:"seen"`
	Ended bool     `json:"ended"`
}

// sees is everything the hooks showed in the turn.
func (p programTurn) sees() string { return strings.Join(p.Seen, "\n") }

type programState struct {
	Working   bool          `json:"working"`
	Turns     []programTurn `json:"turns"`
	Wakes     []string      `json:"wakes"`
	Disturbed []string      `json:"disturbed"`
	Typed     string        `json:"typed"`
	Problems  []string      `json:"problems"`
	Refused   []string      `json:"refused"`
}

// lead starts Root Agent "lead", which is idle: the Developer gave it nothing yet.
func (r *wakeRig) lead(t *testing.T, program string) *wakeAgent {
	t.Helper()
	return r.rootAgent(t, "shop", "lead", program)
}

func (r *wakeRig) rootAgent(t *testing.T, project, name, program string) *wakeAgent {
	t.Helper()
	res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: project, Name: name, WorkingDirectory: r.repos[project], Board: "work", Command: program,
	}))
	require.NoError(t, err)
	return r.running(t, res.Msg.GetAgent().GetAgentId(), name, r.repos[project])
}

// sub has the parent start a Sub-agent, which begins to work on its Task.
func (r *wakeRig) sub(t *testing.T, parent *wakeAgent, name, program string) *wakeAgent {
	t.Helper()
	team := r.spawnSub(t, parent, name, program)
	return r.running(t, team.GetAgentId(), name, team.GetWorkingDirectory())
}

func (r *wakeRig) spawnSub(t *testing.T, parent *wakeAgent, name, program string) *orchestratorv1.TeamAgent {
	t.Helper()
	team, err := r.trySpawn(parent.Token, &orchestratorv1.SpawnAgentRequest{
		Name: name, Role: "coder", TaskPrompt: "TASK of " + name, Program: program,
	})
	require.NoError(t, err)
	return team
}

// idleSub is a Sub-agent that has finished what it was started for.
func (r *wakeRig) idleSub(t *testing.T, parent *wakeAgent, name, program string) *wakeAgent {
	t.Helper()
	agent := r.sub(t, parent, name, program)
	agent.untilIdle()
	return agent
}

// running waits until the agent's program is there and gives the test its hands on it.
func (r *wakeRig) running(t *testing.T, id, name, directory string) *wakeAgent {
	t.Helper()
	return &wakeAgent{teamMember: r.memberOf(t, id, name, directory, "", ""), t: t, rig: r}
}

func (a *wakeAgent) state() programState {
	a.t.Helper()
	var state programState
	require.NoError(a.t, json.Unmarshal([]byte(readDumpFile(a.t, a.run, "state.json")), &state))
	return state
}

// tell gives the program an order and waits until it has followed it.
func (a *wakeAgent) tell(order map[string]any) (continued bool) {
	a.t.Helper()
	c, err := net.DialTimeout("unix", filepath.Join(a.run, "ctl"), 5*time.Second)
	require.NoError(a.t, err)
	defer func() { _ = c.Close() }()
	require.NoError(a.t, c.SetDeadline(time.Now().Add(30*time.Second)))
	require.NoError(a.t, json.NewEncoder(c).Encode(order))
	var answer struct {
		Continued bool   `json:"continued"`
		Problem   string `json:"problem"`
	}
	require.NoError(a.t, json.NewDecoder(c).Decode(&answer), "%s follows %v", a.Name, order)
	require.Empty(a.t, answer.Problem, "%s follows %v", a.Name, order)
	return answer.Continued
}

// finish has the agent finish its work; it reports whether Cajex kept it going with something that had arrived.
func (a *wakeAgent) finish() (goesOn bool) {
	a.t.Helper()
	return a.tell(map[string]any{"do": "finish"})
}

// untilIdle has the agent finish until nothing keeps it going.
func (a *wakeAgent) untilIdle() {
	a.t.Helper()
	for range 10 {
		if !a.finish() {
			return
		}
	}
	require.Fail(a.t, a.Name+" never becomes idle")
}

// ignoreWakes has the program begin no turn for its next wakes.
func (a *wakeAgent) ignoreWakes(count int) {
	a.t.Helper()
	a.tell(map[string]any{"do": "ignore", "count": count})
}

// refuseHandOuts has OpenCode not take the next hand-outs into the conversation.
func (a *wakeAgent) refuseHandOuts(count int) {
	a.t.Helper()
	a.tell(map[string]any{"do": "refuse", "count": count})
}

// anyNumber of wakes or hand-outs.
const anyNumber = 1000

// woken waits until the agent has begun its n-th turn (from 1), checks that being woken began it, and returns it.
func (a *wakeAgent) woken(n int) programTurn {
	a.t.Helper()
	turn := a.turn(n)
	require.Equal(a.t, "wake", turn.Cause, "%s started working because it was woken", a.Name)
	return turn
}

func (a *wakeAgent) turn(n int) programTurn {
	a.t.Helper()
	a.await(wakeWithin, fmt.Sprintf("%s to start working (turn %d)", a.Name, n), func(s programState) bool {
		return len(s.Turns) >= n
	})
	// the turn has begun once its hooks have shown what they had: an order is followed after that
	a.tell(map[string]any{"do": "begin"})
	return a.state().Turns[n-1]
}

func (a *wakeAgent) await(within time.Duration, what string, reached func(programState) bool) {
	a.t.Helper()
	deadline := time.Now().Add(within)
	for !reached(a.state()) {
		if time.Now().After(deadline) {
			require.Fail(a.t, "timed out waiting for "+what, "%s: %+v", a.Name, a.state())
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// requireTurns checks how many turns the agent has begun so far.
func (a *wakeAgent) requireTurns(count int, why string) {
	a.t.Helper()
	state := a.state()
	require.Len(a.t, state.Turns, count, "%s: %s (wakes: %q)", a.Name, why, state.Wakes)
}

// ---- messages --------------------------------------------------------------------------------------------

type sendAnswer struct {
	MessageID string `json:"message_id"`
	Notice    string `json:"notice"`
}

func (a *wakeAgent) agentTools() teamTools {
	a.t.Helper()
	if a.tools == nil {
		tools := a.rig.toolsFor(a.t, a.Token)
		a.tools = &tools
	}
	return *a.tools
}

func (a *wakeAgent) send(to *wakeAgent, body string, more map[string]any) sendAnswer {
	a.t.Helper()
	input := map[string]any{"target_agent_id": to.ID, "body": body}
	for key, value := range more {
		input[key] = value
	}
	answer := ask[sendAnswer](a.t, a.agentTools(), "cajex_send_message", input)
	require.NotEmpty(a.t, answer.MessageID)
	return answer
}

// request sends a Message without saying what it is: a Request.
func (a *wakeAgent) request(to *wakeAgent, body string) sendAnswer {
	a.t.Helper()
	return a.send(to, body, nil)
}

func (a *wakeAgent) reply(to *wakeAgent, messageID, body string) sendAnswer {
	a.t.Helper()
	return a.send(to, body, map[string]any{"reply_to": messageID})
}

func (a *wakeAgent) reportResult(summary string) {
	a.t.Helper()
	ask[struct{}](a.t, a.agentTools(), "cajex_report_result", map[string]any{"summary": summary})
}

// arrived are the messages of the Project the agent was sent, oldest first, as the Developer's list shows them, which
// marks none read.
func (a *wakeAgent) arrived() []*orchestratorv1.ProjectMessage {
	a.t.Helper()
	messages := []*orchestratorv1.ProjectMessage{}
	for _, message := range a.rig.listMessages(a.t, "shop").GetMessages() {
		if message.GetRecipientAgentId() == a.ID {
			messages = append(messages, message)
		}
	}
	return messages
}

// message is the one message containing the text the agent was sent.
func (a *wakeAgent) message(text string) *orchestratorv1.ProjectMessage {
	a.t.Helper()
	found := []*orchestratorv1.ProjectMessage{}
	for _, message := range a.arrived() {
		if strings.Contains(message.GetBody(), text) {
			found = append(found, message)
		}
	}
	require.Len(a.t, found, 1, "messages to %s with %q", a.Name, text)
	return found[0]
}

func (a *wakeAgent) requireUnread(text string) {
	a.t.Helper()
	require.False(a.t, a.message(text).GetRead(), "%q waits unread in the Inbox of %s", text, a.Name)
}

// noticesAbout are the messages Cajex sent the agent in the name of the other one, except its Result Reports.
func (a *wakeAgent) noticesAbout(other *wakeAgent) []string {
	a.t.Helper()
	bodies := []string{}
	for _, message := range a.arrived() {
		kind := message.GetKind()
		if message.GetSenderAgentId() == other.ID && kind != orchestratorv1.MessageKind_MESSAGE_KIND_MESSAGE &&
			kind != orchestratorv1.MessageKind_MESSAGE_KIND_RESULT_REPORT {
			bodies = append(bodies, message.GetBody())
		}
	}
	return bodies
}

func (a *wakeAgent) awaitNoticeAbout(other *wakeAgent, within time.Duration) string {
	a.t.Helper()
	pollUntil(a.t, within, a.Name+" to receive a notice about "+other.Name, func() bool { return len(a.noticesAbout(other)) > 0 })
	return a.noticesAbout(other)[0]
}

// ---- what is shown about an agent ------------------------------------------------------------------------

// outlook is how the team list, as the agent sees it, says the other can be woken.
func (a *wakeAgent) outlook(other *wakeAgent) string {
	a.t.Helper()
	listed := ask[struct {
		Agents []struct {
			AgentID string `json:"agent_id"`
			Wake    string `json:"wake"`
		} `json:"agents"`
	}](a.t, a.agentTools(), "cajex_list_agents", map[string]any{})
	for _, agent := range listed.Agents {
		if agent.AgentID == other.ID {
			return agent.Wake
		}
	}
	require.Fail(a.t, other.Name+" is not in the team list")
	return ""
}

// developerSees is the agent's line of "cajex agent list".
func (a *wakeAgent) developerSees() string {
	a.t.Helper()
	listed := RunCLI(a.t, developerEnv(a.rig.daemon), "agent", "list", "--project", "shop")
	require.Equal(a.t, 0, listed.ExitCode, listed.Stderr)
	lines := strings.Split(listed.Stdout, "\n")
	at := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, a.ID) })
	require.GreaterOrEqual(a.t, at, 0, "%s is listed: %s", a.Name, listed.Stdout)
	return lines[at]
}

func (a *wakeAgent) awaitMark() {
	a.t.Helper()
	deadline := time.Now().Add(failuresWithin)
	for !strings.Contains(a.developerSees(), cannotBeWoken) {
		if time.Now().After(deadline) {
			require.Fail(a.t, a.Name+" is not shown as "+cannotBeWoken, "%+v", a.state())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (a *wakeAgent) requireNoMark() {
	a.t.Helper()
	assert.NotContains(a.t, a.developerSees(), cannotBeWoken)
}

// requireInOrder checks the texts all stand in the shown text, one after the other, each once.
func requireInOrder(t *testing.T, shown string, texts ...string) {
	t.Helper()
	last := -1
	for _, text := range texts {
		require.Equal(t, 1, strings.Count(shown, text), "%q is seen once in: %s", text, shown)
		at := strings.Index(shown, text)
		require.Greater(t, at, last, "%q comes in its turn in: %s", text, shown)
		last = at
	}
}
