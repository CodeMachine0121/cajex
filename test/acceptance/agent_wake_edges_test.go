//go:build acceptance

package acceptance

// Agent Wake beyond its scenarios (.sdd/2026-12-24-agent-wake/PRD.md §4 "Edge Cases" and §5, ARCH.md §7.3).

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

// failToWake has a new Sub-agent of lead not be woken three times: lead's notice about it shows that by then every try
// and every notice that began before has had its time.
func failToWake(t *testing.T, r *wakeRig, lead, coder *wakeAgent) {
	t.Helper()
	helper := r.idleSub(t, lead, "helper", antigravity)
	helper.ignoreWakes(anyNumber)
	coder.request(helper, "please look at the login")
	lead.awaitNoticeAbout(helper, failuresWithin)
	require.Contains(t, lead.noticesAbout(helper)[0], cannotBeWoken)
}

func TestAgentWake_EdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("The Developer interrupts a working agent", func(t *testing.T) {
		t.Parallel()
		for _, program := range []string{claudeCode, antigravity, codex, openCode} {
			t.Run(program, func(t *testing.T) {
				t.Parallel()
				r, lead, coder, _ := wakeTeam(t, claudeCode)
				worker := r.sub(t, lead, "worker", program)
				coder.request(worker, "please test the login")
				worker.requireTurns(1, "worker is not disturbed")

				require.NoError(t, r.rig.sendInput(worker.ID, "\x1b"))

				assert.Contains(t, worker.woken(2).sees(), "please test the login")
				state := worker.state()
				assert.True(t, state.Turns[0].Ended)
				assert.NotContains(t, state.Turns[0].sees(), "please test the login")
				assert.Equal(t, "\x1b", state.Typed, "only the Developer typed")
			})
		}
	})

	t.Run("The agent reads its Inbox before it finishes", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, _ := wakeTeam(t, claudeCode)
		worker := r.sub(t, lead, "worker", claudeCode)
		coder.request(worker, "please test the login")
		read := worker.agentTools().call(t, "cajex_read_inbox", map[string]any{})
		require.Contains(t, bdToolText(read), "please test the login")

		assert.False(t, worker.finish(), "nothing is left to go on with")

		coder.request(worker, "one more")
		sees := worker.woken(2).sees()
		assert.Contains(t, sees, "one more")
		assert.NotContains(t, sees, "please test the login")
		assert.Len(t, worker.state().Wakes, 1, "worker is not woken for what it has read")
	})

	t.Run("The agent reads its Inbox while it is being woken", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, tester := wakeTeam(t, antigravity, "CAJEX_WAKE_WAIT="+shortWakeWait)
		tester.ignoreWakes(anyNumber)
		coder.request(tester, "please test the login")
		tester.await(wakeWithin, "tester to be woken", func(s programState) bool { return len(s.Wakes) == 1 })
		read := tester.agentTools().call(t, "cajex_read_inbox", map[string]any{})
		require.Contains(t, bdToolText(read), "please test the login")

		failToWake(t, r, lead, coder)

		assert.Len(t, tester.state().Wakes, 1, "tester is not woken again for what it has read")
		tester.requireNoMark()
		assert.Empty(t, lead.noticesAbout(tester))
	})

	t.Run("The agent ends while it is being woken", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, tester := wakeTeam(t, antigravity, "CAJEX_WAKE_WAIT="+shortWakeWait)
		tester.ignoreWakes(anyNumber)
		coder.request(tester, "please test the login")
		tester.await(wakeWithin, "tester to be woken", func(s programState) bool { return len(s.Wakes) == 1 })

		tester.tell(map[string]any{"do": "exit"})
		r.waitStatus(t, tester.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)

		failToWake(t, r, lead, coder)
		tester.requireUnread("please test the login")
		tester.requireNoMark()
		for _, notice := range lead.noticesAbout(tester) {
			assert.NotContains(t, notice, cannotBeWoken, "ending is no failed try")
		}
	})
}

func TestAgentWake_Settings(t *testing.T) {
	t.Parallel()

	start := func(t *testing.T, env []string, options ...string) CLIResult {
		t.Helper()
		home := NewTempHome(t)
		StopDaemonOnCleanup(t, home, env)
		return runCLIWithin(t, daemonStartLimit, env, append([]string{"daemon", "start", "--home", home, "--database", "file::memory:"}, options...)...)
	}

	t.Run("Right values are accepted", func(t *testing.T) {
		t.Parallel()
		for _, chosen := range []string{"on", "off"} {
			result := start(t, nil, "--agent-wake", chosen, "--wake-wait", "10s")

			assert.Equal(t, 0, result.ExitCode, "--agent-wake %s: %s", chosen, result.Stderr)
			assert.Regexp(t, startedLine, result.Stdout)
		}
	})

	for _, wrong := range []struct{ option, variable, value string }{
		{"--agent-wake", "CAJEX_AGENT_WAKE", "maybe"},
		{"--wake-wait", "CAJEX_WAKE_WAIT", "0"},
		{"--wake-wait", "CAJEX_WAKE_WAIT", "-1s"},
		{"--wake-wait", "CAJEX_WAKE_WAIT", "soon"},
	} {
		t.Run(wrong.option+" "+wrong.value+" is refused", func(t *testing.T) {
			t.Parallel()
			for way, result := range map[string]CLIResult{
				"option":      start(t, nil, wrong.option+"="+wrong.value),
				"environment": start(t, []string{wrong.variable + "=" + wrong.value}),
			} {
				assert.NotEqual(t, 0, result.ExitCode, "%s: %s", way, result.Stdout)
				assert.NotRegexp(t, startedLine, result.Stdout, way)
				assert.NotContains(t, result.Stderr, "not defined", "the %s is known", way)
			}
		})
	}
}

func TestAgentWake_TheDeveloperSeesTheKindOfAMessage(t *testing.T) {
	t.Parallel()
	r := newWakeRig(t)
	lead := r.lead(t, claudeCode)
	coder, tester := r.sub(t, lead, "coder", claudeCode), r.sub(t, lead, "tester", claudeCode)
	asked := coder.request(tester, "please test the login")
	coder.send(tester, "the names have changed", map[string]any{"kind": "note"})
	tester.reply(coder, asked.MessageID, "it works")

	listed := RunCLI(t, developerEnv(r.daemon), "messages", "shop")

	require.Equal(t, 0, listed.ExitCode, listed.Stderr)
	for body, kind := range map[string]string{
		"please test the login": "request", "the names have changed": "note", "it works": "reply",
	} {
		// the kind stands in the heading above the text
		heading, _, found := strings.Cut(listed.Stdout, "\n"+body)
		require.True(t, found, "%q is listed in:\n%s", body, listed.Stdout)
		heading = heading[strings.LastIndex(heading, "\n")+1:]
		assert.Contains(t, strings.ToLower(heading), kind, "the heading of %q", body)
	}
}
