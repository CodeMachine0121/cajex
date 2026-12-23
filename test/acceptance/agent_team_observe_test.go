//go:build acceptance

package acceptance

// Agent Team Tools, US-03 (see how another agent is doing) and US-04 (learn that a teammate went Quiet), one subtest
// per scenario. The Quiet Time is teamQuietTime instead of 2 minutes. A stand-in shows a running counter until a test
// settles it, so a quiet spell starts when the test says so.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

type seenAgent struct {
	AgentID      string  `json:"agent_id"`
	Name         string  `json:"name"`
	Status       string  `json:"status"`
	Task         string  `json:"task"`
	LastReport   string  `json:"last_report"`
	LastReportAt string  `json:"last_report_at"`
	QuietSeconds float64 `json:"quiet_seconds"`
	OutputState  string  `json:"output_state"`
	Output       string  `json:"output"`
}

func lookAt(t *testing.T, tools teamTools, agentID string) seenAgent {
	t.Helper()
	return ask[seenAgent](t, tools, "cajex_get_agent", map[string]any{"agent_id": agentID})
}

// waitQuietFor looks at the agent until it has been Quiet for the seconds.
func waitQuietFor(t *testing.T, tools teamTools, agentID string, seconds float64) seenAgent {
	t.Helper()
	seen := seenAgent{}
	pollUntil(t, teamNoticeWithin, fmt.Sprintf("the agent to be shown Quiet for %v seconds", seconds), func() bool {
		seen = lookAt(t, tools, agentID)
		return seen.QuietSeconds >= seconds
	})
	return seen
}

// requireResultReport checks the whole Result Report as the Parent Agent reads it: it names the agent, may give the
// Change Counts, and ends with the agent's own summary.
func requireResultReport(t *testing.T, agent, summary, report string) {
	t.Helper()
	before, ends := strings.CutSuffix(report, summary)
	require.True(t, ends, "the report ends with %q: %q", summary, report)
	require.Contains(t, before, agent, "the report names the agent")
}

func outputLines(output string) []string {
	return strings.Split(strings.TrimRight(output, "\n"), "\n")
}

func TestAgentTeam_US03_SeeHowAnotherAgentIsDoing(t *testing.T) {
	t.Parallel()

	t.Run("Looking at an agent of its own Agent Subtree", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		tools := r.toolsFor(t, lead.Token)
		r.report(t, coder, "the login page is half done")
		coder.show(t, `printf '\r\033[K'
n=1
while [ "$n" -le 250 ]; do printf '\033[31mline %s\033[0m\n' "$n"; n=$((n+1)); done
touch `+shellQuote(filepath.Join(coder.run, "settled"))+"\n")

		seen := waitQuietFor(t, tools, coder.ID, 2)

		assert.Equal(t, "coder", seen.Name)
		assert.Equal(t, "running", seen.Status)
		assert.Equal(t, "add the login page", seen.Task)
		requireResultReport(t, "coder", "the login page is half done", seen.LastReport)
		assert.NotEmpty(t, seen.LastReportAt)
		assert.Equal(t, "shown", seen.OutputState)
		want := []string{}
		for n := 151; n <= 250; n++ {
			want = append(want, fmt.Sprintf("line %d", n))
		}
		assert.Equal(t, want, outputLines(seen.Output))

		fewer := ask[seenAgent](t, tools, "cajex_get_agent", map[string]any{"agent_id": coder.ID, "lines": 2})
		assert.Equal(t, []string{"line 249", "line 250"}, outputLines(fewer.Output))
	})

	t.Run("Looking at an agent outside its Agent Subtree", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead := r.root(t, "shop", "lead", "work")
		other := r.outsider(t, "")
		r.report(t, other, "the handbook is written")
		other.settle(t, "a secret of other")

		seen := waitQuietFor(t, r.toolsFor(t, lead.Token), other.ID, 2)

		assert.Equal(t, "running", seen.Status)
		assert.Equal(t, "write the handbook", seen.Task)
		requireResultReport(t, "other", "the handbook is written", seen.LastReport)
		assert.Equal(t, "withheld", seen.OutputState)
		assert.Empty(t, seen.Output)
	})

	t.Run("The output is no longer kept", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		lead, coder := r.leadAndCoder(t)
		tools := r.toolsFor(t, lead.Token)
		r.report(t, coder, "the login page is done")
		coder.settle(t, "bye")
		r.endByItself(t, coder)
		require.Equal(t, "shown", lookAt(t, tools, coder.ID).OutputState, "the output is kept at first")
		// Only the 20 agents that ended last keep their output.
		for n := 1; n <= 21; n++ {
			res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
				ProjectId: "shop", Name: fmt.Sprintf("brief-%d", n), WorkingDirectory: r.repos["shop"], Board: "work",
				Command: "claude", Args: []string{"leave-at-once"},
			}))
			require.NoError(t, err)
			r.waitStatus(t, res.Msg.GetAgent().GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)
		}

		seen := lookAt(t, tools, coder.ID)

		assert.Equal(t, "exited", seen.Status)
		assert.Equal(t, "add the login page", seen.Task)
		requireResultReport(t, "coder", "the login page is done", seen.LastReport)
		assert.Equal(t, "not_kept", seen.OutputState)
		assert.Empty(t, seen.Output)
	})

	t.Run("An agent of another Project", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		r.project(t, "blog")
		lead := r.root(t, "shop", "lead", "work")
		stranger := r.root(t, "blog", "stranger", "work")

		requireToolRefused(t, r.toolsFor(t, lead.Token), "cajex_get_agent", map[string]any{"agent_id": stranger.ID}, "agent not found")
	})
}

func TestAgentTeam_US04_LearnThatATeammateWentQuiet(t *testing.T) {
	t.Parallel()

	// watched is lead with its Inbox and its Sub-agent coder, which is still working.
	watched := func(t *testing.T, options teamOptions) (r *teamRig, lead, coder teamMember, inbox *teamInbox) {
		t.Helper()
		t.Parallel()
		r = newTeamRig(t, options)
		lead, coder = r.leadAndCoder(t)
		return r, lead, coder, r.inboxOf(t, lead)
	}

	t.Run("A Sub-agent stays Quiet for the Quiet Time", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())

		coder.settle(t, "shall I go on?")

		notice := inbox.waitNotices(t, coder, 1)[0]
		assert.True(t, strings.HasPrefix(notice, "coder ("+coder.ID+") has been quiet for "), "notice: %q", notice)
		assert.Contains(t, notice, "shall I go on?")
	})

	t.Run("Just under the Quiet Time", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())
		stillChanging := time.Now()
		coder.settle(t, "waiting")

		inbox.waitNotices(t, coder, 1)

		assert.GreaterOrEqual(t, time.Since(stillChanging), teamQuietTime, "no notice comes before the Quiet Time has passed")
	})

	t.Run("A moving timer is activity", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())

		inbox.requireStays(t, coder.ID, 0, 3*teamQuietTime)

		coder.settle(t, "the timer stopped")
		inbox.waitNotices(t, coder, 1)
	})

	t.Run("Drawing the same content again is not activity", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())
		coder.settle(t, "waiting")

		coder.show(t, `( while [ -d `+shellQuote(coder.run)+` ]; do printf '\033[?25l\033[Hthe same content\033[?25h'; sleep 0.2; done ) &
`)

		assert.Contains(t, inbox.waitNotices(t, coder, 1)[0], "the same content")
	})

	t.Run("One notice per quiet spell", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())
		coder.settle(t, "waiting")
		inbox.waitNotices(t, coder, 1)

		inbox.requireStays(t, coder.ID, 1, 3*teamQuietTime)
	})

	t.Run("A new quiet spell", func(t *testing.T) {
		_, _, coder, inbox := watched(t, quietly())
		coder.settle(t, "the first question")
		inbox.waitNotices(t, coder, 1)
		coder.resume(t)
		coder.show(t, ":\n")

		coder.settle(t, "the second question")

		assert.Contains(t, inbox.waitNotices(t, coder, 2)[1], "the second question")
	})

	t.Run("A Sub-agent ends without a Result Report", func(t *testing.T) {
		r, _, coder, inbox := watched(t, teamOptions{})
		coder.settle(t, "my last words")

		r.endByItself(t, coder)

		notice := inbox.waitNotices(t, coder, 1)[0]
		assert.True(t, strings.HasPrefix(notice, "coder ("+coder.ID+") ended without a result report"), "notice: %q", notice)
		assert.Contains(t, notice, "my last words")
	})

	// In these and the next one "buddy", Quiet no longer than coder, shows that notices do come.
	for _, situation := range []struct {
		name  string
		bring func(t *testing.T, r *teamRig, lead, coder teamMember)
	}{
		{"has sent its Result Report and was given nothing since", func(t *testing.T, r *teamRig, _, coder teamMember) {
			r.report(t, coder, "done")
			coder.settle(t, "done")
		}},
		{"was stopped by lead", func(t *testing.T, r *teamRig, lead, coder teamMember) {
			_, err := r.agents.StopAgent(agentCtx(), bearer(lead.Token, &agentv1.StopAgentRequest{AgentId: coder.ID}))
			require.NoError(t, err)
		}},
	} {
		t.Run("No Quiet Notice is due when coder "+situation.name, func(t *testing.T) {
			r, lead, coder, inbox := watched(t, quietly())
			buddy := r.mate(t, lead, "buddy", "work", "")
			situation.bring(t, r, lead, coder)
			buddy.settle(t, "waiting")

			inbox.waitNotices(t, buddy, 1)

			inbox.requireStays(t, coder.ID, 0, teamQuietTime)
		})
	}

	t.Run("No Quiet Notice is due when coder is waiting in the Spawn Queue", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, quietly("--project-concurrency", "2"))
		lead := r.root(t, "shop", "lead", "work")
		buddy := r.mate(t, lead, "buddy", "work", "")
		coder := r.spawnQueued(t, lead.agentHandle, "coder")
		require.Equal(t, "queued", coder.GetStatus())
		inbox := r.inboxOf(t, lead)
		buddy.settle(t, "waiting")

		inbox.waitNotices(t, buddy, 1)

		inbox.requireStays(t, coder.GetAgentId(), 0, teamQuietTime)
	})

	t.Run("No Quiet Notice is due when coder is frozen by the Developer", func(t *testing.T) {
		r, _, coder, inbox := watched(t, quietly())
		coder.settle(t, "waiting")
		r.mustFreeze(t, "shop")

		for deadline := time.Now().Add(2 * teamQuietTime); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			require.Empty(t, r.listMessages(t, "shop").GetMessages(), "nothing is sent about a frozen agent")
		}

		r.mustThaw(t, "shop")
		inbox.waitNotices(t, coder, 1)
	})

	t.Run("Work given after a Result Report is watched again", func(t *testing.T) {
		r, lead, coder, inbox := watched(t, quietly())
		r.report(t, coder, "done")
		coder.settle(t, "done")
		inbox.requireStays(t, coder.ID, 0, teamQuietTime+2*time.Second)
		given := time.Now()
		require.NoError(t, r.send(lead.Token, coder.ID, "one more thing"))

		inbox.waitNotices(t, coder, 1)

		assert.GreaterOrEqual(t, time.Since(given), teamQuietTime, "the Quiet Time counts from the Message")
	})

	t.Run("The Developer changes the Quiet Time", func(t *testing.T) {
		help := RunCLI(t, nil, "daemon", "start", "--help")
		require.Contains(t, help.Stdout+help.Stderr, "-quiet-time", "the Developer can choose the Quiet Time")
		const chosen = 2 * teamQuietTime
		_, _, coder, inbox := watched(t, teamOptions{flags: []string{"--quiet-time", chosen.String()}})
		stillChanging := time.Now()
		coder.settle(t, "waiting")

		inbox.waitNotices(t, coder, 1)

		assert.GreaterOrEqual(t, time.Since(stillChanging), chosen, "no notice comes before the chosen Quiet Time")
	})

	t.Run("A Quiet Time that is none is refused", func(t *testing.T) {
		t.Parallel()
		for _, value := range []string{"soon", "-5s"} {
			home := NewTempHome(t)
			StopDaemonOnCleanup(t, home, nil)

			refused := runCLIWithin(t, daemonStartLimit, []string{"CAJEX_QUIET_TIME=" + value}, "daemon", "start", "--home", home, "--database", "file::memory:")

			assert.NotEqual(t, 0, refused.ExitCode, "the Quiet Time %q is refused", value)
			assert.Contains(t, refused.Stderr+NewDaemonHandle(home).Stderr(), value)
		}
	})

	t.Run("The Developer turns Quiet Notices off", func(t *testing.T) {
		r, lead, coder, inbox := watched(t, teamOptions{env: []string{"CAJEX_QUIET_TIME=0"}})
		coder.settle(t, "waiting")

		seen := waitQuietFor(t, r.toolsFor(t, lead.Token), coder.ID, 6)

		assert.Equal(t, "running", seen.Status)
		assert.Empty(t, inbox.noticesAbout(t, coder.ID))
		r.endByItself(t, coder)
		inbox.requireStays(t, coder.ID, 0, teamQuietTime)
	})

	t.Run("A Root Agent goes Quiet", func(t *testing.T) {
		r, lead, coder, inbox := watched(t, quietly())
		lead.settle(t, "waiting")
		coder.settle(t, "waiting")

		inbox.waitNotices(t, coder, 1)
		inbox.requireStays(t, coder.ID, 1, teamQuietTime)

		for _, message := range r.listMessages(t, "shop").GetMessages() {
			assert.Equal(t, coder.ID, message.GetSenderAgentId(), "only coder is reported Quiet: %q", message.GetBody())
		}
	})

	t.Run("Handing the work over", func(t *testing.T) {
		r, lead, coder, _ := watched(t, teamOptions{})
		tools := r.toolsFor(t, lead.Token)
		chWriteFile(t, coder.Directory, "login.go", "package login\n")
		coder.settle(t, "out of allowance")

		ask[stopAnswer](t, tools, "cajex_stop_agent", map[string]any{"agent_id": coder.ID})
		next := ask[spawnAnswer](t, tools, "cajex_spawn_agent", map[string]any{
			"name": "coder-2", "role": "coder", "task_prompt": "go on", "workspace": "shared_worktree", "share_with_agent_id": coder.ID,
		})

		r.standInOf(t, next.AgentID)
		assert.Equal(t, realPath(t, coder.Directory), realPath(t, next.WorkingDirectory))
		assert.Equal(t, "package login\n", readDumpFile(t, coder.Directory, "login.go"))
	})
}
