//go:build acceptance

package acceptance

// Acceptance tests of Agent Wake (.sdd/2026-12-24-agent-wake/PRD.md, US-01 .. US-08), one subtest per scenario.
//
// A test that somebody is NOT woken also has somebody woken after the same moment: the Daemon wakes at once, so by then
// a wrong wake would have come too.

import (
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

// wakeTeam is an idle "lead" on Claude Code with its Sub-agents "coder", still working, and "tester", idle.
func wakeTeam(t *testing.T, testerProgram string, settings ...string) (r *wakeRig, lead, coder, tester *wakeAgent) {
	t.Helper()
	if len(settings) == 0 {
		settings = []string{"CAJEX_WAKE_WAIT=" + usualWakeWait}
	}
	r = newWakeRig(t, settings...)
	lead = r.lead(t, claudeCode)
	return r, lead, r.sub(t, lead, "coder", claudeCode), r.idleSub(t, lead, "tester", testerProgram)
}

func TestAgentWake_US01_GoOnWhenSomethingArrives(t *testing.T) {
	t.Parallel()

	t.Run("A Request wakes an idle agent", func(t *testing.T) {
		t.Parallel()
		_, _, coder, tester := wakeTeam(t, claudeCode)

		sent := coder.request(tester, "please test the login")

		turn := tester.woken(2)
		assert.Contains(t, turn.sees(), "please test the login")
		assert.Contains(t, turn.sees(), "coder")
		assert.Contains(t, strings.ToLower(turn.sees()), "request")
		assert.Contains(t, turn.sees(), sent.MessageID, "tester can name the Request it replies to")
		assert.Empty(t, tester.state().Typed, "nobody typed to tester")
	})

	t.Run("A Result Report wakes the Parent Agent", func(t *testing.T) {
		t.Parallel()
		_, lead, coder, _ := wakeTeam(t, claudeCode)

		coder.reportResult("the login page is done")

		turn := lead.woken(1)
		assert.Contains(t, turn.sees(), "the login page is done")
		assert.Contains(t, turn.sees(), "coder")
	})

	t.Run("A Quiet Notice wakes the Parent Agent", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait, "CAJEX_QUIET_TIME="+teamQuietTime.String())
		lead := r.lead(t, claudeCode)
		coder := r.sub(t, lead, "coder", claudeCode)

		notice := lead.awaitNoticeAbout(coder, teamNoticeWithin)

		require.Contains(t, notice, "has been quiet for")
		assert.Contains(t, lead.woken(1).sees(), "coder ("+coder.ID+") has been quiet for")
	})

	t.Run("A Request arrives at the moment an agent finishes", func(t *testing.T) {
		t.Parallel()
		_, _, coder, tester := wakeTeam(t, claudeCode)
		coder.request(tester, "get going")
		tester.woken(2)

		bodies := []string{}
		for round := range 8 {
			body := "at that moment " + strconv.Itoa(round)
			bodies = append(bodies, body)
			var both sync.WaitGroup
			both.Add(1)
			go func() {
				defer both.Done()
				tester.finish()
			}()
			coder.request(tester, body)
			both.Wait()

			tester.await(wakeWithin, "tester to see "+body, func(s programState) bool {
				return strings.Contains(everythingSeen(s), body) && s.Working
			})
		}

		tester.untilIdle()
		requireInOrder(t, everythingSeen(tester.state()), bodies...)
		assert.Empty(t, tester.state().Typed)
	})

	t.Run("The Developer has half typed a text", func(t *testing.T) {
		t.Parallel()
		for _, program := range []string{claudeCode, antigravity, codex, openCode} {
			t.Run(program, func(t *testing.T) {
				t.Parallel()
				r, _, coder, tester := wakeTeam(t, program)
				require.NoError(t, r.rig.sendInput(tester.ID, "check the"))
				tester.await(agentWait, "the half-typed text", func(s programState) bool { return s.Typed == "check the" })

				coder.request(tester, "please test the login")

				turn := tester.woken(2)
				assert.Contains(t, turn.sees(), "please test the login")
				assert.NotContains(t, turn.sees(), "check the")
				assert.Equal(t, "check the", tester.state().Typed, "nothing was typed, sent or deleted beside the Developer's text")
			})
		}
	})
}

// everythingSeen is what the hooks showed the agent in all its turns.
func everythingSeen(s programState) string {
	seen := []string{}
	for _, turn := range s.Turns {
		seen = append(seen, turn.sees())
	}
	return strings.Join(seen, "\n")
}

func TestAgentWake_US02_NotDisturbedWhileWorking(t *testing.T) {
	t.Parallel()

	// working is the team with tester woken for a first Request, so that waking is known to work.
	working := func(t *testing.T, program string) (r *wakeRig, lead, coder, tester *wakeAgent) {
		t.Helper()
		r, lead, coder, tester = wakeTeam(t, program)
		coder.request(tester, "the first task")
		require.Contains(t, tester.woken(2).sees(), "the first task")
		return r, lead, coder, tester
	}
	requireUndisturbed := func(t *testing.T, tester *wakeAgent, unseen string) {
		t.Helper()
		state := tester.state()
		require.Empty(t, state.Disturbed, "the work of tester is not interrupted")
		require.True(t, state.Working)
		require.Len(t, state.Turns, 2)
		require.NotContains(t, everythingSeen(state), unseen)
	}

	t.Run("A Request arrives while the agent works", func(t *testing.T) {
		t.Parallel()
		for _, program := range []string{claudeCode, antigravity, codex, openCode} {
			t.Run(program, func(t *testing.T) {
				t.Parallel()
				_, lead, coder, tester := working(t, program)

				coder.request(tester, "the second task")

				coder.request(lead, "somebody else is woken")
				lead.woken(1)
				requireUndisturbed(t, tester, "the second task")
				tester.requireUnread("the second task")
				tester.finish()
				tester.await(wakeWithin, "tester to see the second task", func(s programState) bool {
					return strings.Contains(everythingSeen(s), "the second task")
				})
			})
		}
	})

	t.Run("Several Requests arrive while the agent works", func(t *testing.T) {
		t.Parallel()
		_, _, coder, tester := working(t, claudeCode)
		for _, body := range []string{"task A", "task B", "task C"} {
			coder.request(tester, body)
		}
		requireUndisturbed(t, tester, "task A")

		goesOn := tester.finish()

		tester.await(wakeWithin, "tester to see the tasks", func(s programState) bool { return strings.Contains(everythingSeen(s), "task C") })
		state := tester.state()
		shownAt := []string{}
		for _, turn := range state.Turns {
			for _, shown := range turn.Seen {
				if strings.Contains(shown, "task ") {
					shownAt = append(shownAt, shown)
				}
			}
		}
		require.Len(t, shownAt, 1, "the three are shown together")
		requireInOrder(t, shownAt[0], "task A", "task B", "task C")
		if goesOn {
			assert.Len(t, state.Wakes, 1, "tester went on by itself, so it is not woken as well")
		} else {
			assert.Len(t, state.Wakes, 2, "tester is woken once")
		}
		tester.untilIdle()
		turns := len(tester.state().Turns)
		coder.request(tester, "one more")
		assert.Equal(t, 1, strings.Count(everythingSeen(programState{Turns: []programTurn{tester.woken(turns + 1)}}), "one more"))
		requireInOrder(t, everythingSeen(tester.state()), "task A", "task B", "task C", "one more")
	})

	t.Run("The agent waits for the Developer's permission", func(t *testing.T) {
		t.Parallel()
		for _, program := range []string{claudeCode, antigravity, codex, openCode} {
			t.Run(program, func(t *testing.T) {
				t.Parallel()
				r, lead, coder, tester := working(t, program)
				tester.tell(map[string]any{"do": "show", "text": "Do you want to run this command?\n 1. Yes\n 2. No"})

				coder.request(tester, "the second task")

				coder.request(lead, "somebody else is woken")
				lead.woken(1)
				requireUndisturbed(t, tester, "the second task")
				assert.Empty(t, tester.state().Typed, "the question is still unanswered")
				require.NoError(t, r.rig.sendInput(tester.ID, "1"))
				tester.await(agentWait, "the Developer's answer", func(s programState) bool { return s.Typed == "1" })
				requireUndisturbed(t, tester, "the second task")
				tester.finish()
				tester.await(wakeWithin, "tester to see the second task", func(s programState) bool {
					return strings.Contains(everythingSeen(s), "the second task")
				})
				assert.Equal(t, "1", tester.state().Typed, "only the Developer answered")
			})
		}
	})
}

func TestAgentWake_US03_ConversationsEndByThemselves(t *testing.T) {
	t.Parallel()

	// asked is the team after "tester" sent "coder" a Request; both are idle, and coder has seen it.
	asked := func(t *testing.T) (lead, coder, tester *wakeAgent, request sendAnswer) {
		t.Helper()
		_, lead, coder, tester = wakeTeam(t, claudeCode)
		coder.untilIdle()
		request = tester.request(coder, "which port do we use?")
		require.Contains(t, coder.woken(2).sees(), "which port do we use?")
		coder.untilIdle()
		return lead, coder, tester, request
	}

	t.Run("A Reply wakes the one who asked", func(t *testing.T) {
		t.Parallel()
		_, coder, tester, request := asked(t)

		coder.reply(tester, request.MessageID, "it is 8080")

		sees := tester.woken(2).sees()
		assert.Contains(t, sees, "it is 8080")
		assert.Contains(t, strings.ToLower(sees), "reply")
		assert.Contains(t, sees, "which port do we use?", "tester sees which Request it answers")
	})

	t.Run("A second Reply to the same Request wakes again", func(t *testing.T) {
		t.Parallel()
		_, coder, tester, request := asked(t)
		coder.reply(tester, request.MessageID, "started")
		require.Contains(t, tester.woken(2).sees(), "started")
		tester.untilIdle()

		coder.reply(tester, request.MessageID, "all done")

		assert.Contains(t, tester.woken(3).sees(), "all done")
	})

	t.Run("A Reply to a Reply wakes nobody", func(t *testing.T) {
		t.Parallel()
		lead, coder, tester, request := asked(t)
		reply := coder.reply(tester, request.MessageID, "it is 8080")
		tester.woken(2)

		tester.reply(coder, reply.MessageID, "thank you")

		tester.request(lead, "somebody else is woken")
		lead.woken(1)
		coder.requireTurns(2, "coder stays idle")
		assert.Len(t, coder.state().Wakes, 1)
		coder.requireUnread("thank you")
	})

	t.Run("A Note wakes nobody", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, _ := wakeTeam(t, claudeCode)
		reviewer := r.idleSub(t, lead, "reviewer", claudeCode)

		coder.send(reviewer, "the names have changed", map[string]any{"kind": "note"})

		coder.request(lead, "somebody else is woken")
		lead.woken(1)
		reviewer.requireTurns(1, "reviewer stays idle")
		assert.Empty(t, reviewer.state().Wakes)
		reviewer.requireUnread("the names have changed")
		coder.request(reviewer, "please look at the login")
		sees := reviewer.woken(2).sees()
		requireInOrder(t, sees, "the names have changed", "please look at the login")
		assert.Contains(t, strings.ToLower(sees), "note")
	})

	t.Run("A Reply to a Result Report wakes nobody and asks for nothing", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait, "CAJEX_QUIET_TIME="+teamQuietTime.String())
		lead := r.lead(t, claudeCode)
		coder := r.sub(t, lead, "coder", claudeCode)
		coder.reportResult("the login page is done")
		coder.untilIdle()
		require.Contains(t, lead.woken(1).sees(), "the login page is done")

		lead.reply(coder, lead.message("the login page is done").GetMessageId(), "thank you")

		// buddy, Quiet no longer than coder, shows that notices do come.
		buddy := r.sub(t, lead, "buddy", claudeCode)
		lead.awaitNoticeAbout(buddy, teamNoticeWithin)
		assert.Empty(t, lead.noticesAbout(coder), "coder owes no new Result Report")
		coder.requireTurns(1, "coder stays idle")
		assert.Empty(t, coder.state().Wakes)
		coder.requireUnread("thank you")
	})

	t.Run("A new Request makes a Sub-agent owe a Result Report again", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait, "CAJEX_QUIET_TIME="+teamQuietTime.String())
		lead := r.lead(t, claudeCode)
		coder := r.sub(t, lead, "coder", claudeCode)
		coder.reportResult("the login page is done")
		coder.untilIdle()
		require.Empty(t, lead.noticesAbout(coder))

		lead.request(coder, "now the logout page")

		assert.Contains(t, coder.woken(2).sees(), "now the logout page")
		coder.untilIdle()
		assert.Contains(t, lead.awaitNoticeAbout(coder, teamNoticeWithin), "has been quiet for")
	})

	t.Run("A Reply must answer something the sender received", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, tester := wakeTeam(t, claudeCode)
		reviewer := r.sub(t, lead, "reviewer", claudeCode)
		coder.untilIdle()
		request := coder.request(tester, "please test the login")
		tester.woken(2)

		requireToolRefused(t, reviewer.agentTools(), "cajex_send_message", map[string]any{
			"target_agent_id": coder.ID, "body": "I can do that", "reply_to": request.MessageID,
		}, "reviewer did not receive that message")

		coder.requireTurns(1, "coder stays as it was")
		assert.Empty(t, coder.arrived())
		tester.reply(coder, request.MessageID, "it works")
		sees := coder.woken(2).sees()
		assert.Contains(t, sees, "it works")
		assert.NotContains(t, sees, "I can do that")
	})
}

func TestAgentWake_US04_DifferentAgentPrograms(t *testing.T) {
	t.Parallel()

	t.Run("Antigravity reports to Claude Code", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait)
		lead := r.lead(t, claudeCode)
		coder := r.sub(t, lead, "coder", antigravity)

		coder.reportResult("the login page is done")

		sees := lead.woken(1).sees()
		assert.Contains(t, sees, "the login page is done")
		assert.Contains(t, sees, "coder")
	})

	t.Run("Sub-agents on different programs work together directly", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait)
		lead := r.lead(t, claudeCode)
		coder, tester := r.sub(t, lead, "coder", antigravity), r.idleSub(t, lead, "tester", codex)

		coder.request(tester, "please test the login")

		assert.Contains(t, tester.woken(2).sees(), "please test the login")
		lead.requireTurns(0, "lead stays idle")
		coder.reportResult("the login page is done")
		sees := lead.woken(1).sees()
		assert.Contains(t, sees, "the login page is done")
		assert.NotContains(t, sees, "please test the login", "lead has no part in it")
	})

	t.Run("Every program wakes every program", func(t *testing.T) {
		t.Parallel()
		programs := []struct{ id, name string }{
			{claudeCode, "Claude Code"}, {antigravity, "Antigravity"}, {codex, "Codex"}, {openCode, "OpenCode"},
		}
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait)
		lead := r.lead(t, claudeCode)
		for _, receiving := range programs {
			t.Run("receiver "+receiving.name, func(t *testing.T) {
				t.Parallel()
				for _, sending := range programs {
					t.Run("sender "+sending.name, func(t *testing.T) {
						t.Parallel()
						names := sending.id + "-to-" + receiving.id
						sender := r.sub(t, lead, "from-"+names, sending.id)
						receiver := r.idleSub(t, lead, "by-"+names, receiving.id)

						sender.request(receiver, "please test the login")

						sees := receiver.woken(2).sees()
						assert.Contains(t, sees, "please test the login")
						assert.Contains(t, sees, sender.Name)
					})
				}
			})
		}
	})

	t.Run("The receiver runs a program that cannot be woken", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait)
		lead := r.lead(t, claudeCode)
		coder, helper := r.sub(t, lead, "coder", claudeCode), r.sub(t, lead, "helper", junie)

		sent := coder.request(helper, "please test the login")

		assert.Equal(t, "helper is not woken by itself; it sees the message when it reads its inbox", sent.Notice)
		helper.requireUnread("please test the login")
	})

	t.Run("The team list says who can be woken", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+usualWakeWait)
		lead := r.lead(t, claudeCode)
		coder, tester, helper := r.sub(t, lead, "coder", claudeCode), r.sub(t, lead, "tester", openCode), r.sub(t, lead, "helper", junie)

		assert.Equal(t, "woken", coder.outlook(tester))
		assert.Equal(t, "not_woken", coder.outlook(helper))
	})
}

func TestAgentWake_US05_LoseNothing(t *testing.T) {
	t.Parallel()

	t.Run("A Request counts as read once the agent works on it", func(t *testing.T) {
		t.Parallel()
		for _, program := range []string{claudeCode, antigravity, codex, openCode} {
			t.Run(program, func(t *testing.T) {
				t.Parallel()
				_, _, coder, tester := wakeTeam(t, program, "CAJEX_WAKE_WAIT=15s")
				tester.ignoreWakes(anyNumber)
				coder.request(tester, "please test the login")
				tester.await(failuresWithin, "tester to be woken", func(s programState) bool { return len(s.Wakes) > 0 })
				tester.requireUnread("please test the login")

				tester.tell(map[string]any{"do": "begin"})

				assert.Contains(t, tester.turn(2).sees(), "please test the login")
				assert.True(t, tester.message("please test the login").GetRead())
				tester.untilIdle()
				tester.tell(map[string]any{"do": "begin"})
				requireInOrder(t, everythingSeen(tester.state()), "please test the login")
			})
		}
	})

	t.Run("The third try works", func(t *testing.T) {
		t.Parallel()
		_, lead, coder, tester := wakeTeam(t, antigravity, "CAJEX_WAKE_WAIT="+shortWakeWait)
		tester.ignoreWakes(2)

		coder.request(tester, "please test the login")

		tester.await(failuresWithin, "tester to start working", func(s programState) bool { return len(s.Turns) == 2 })
		assert.Contains(t, tester.woken(2).sees(), "please test the login")
		assert.Len(t, tester.state().Wakes, 3)
		tester.requireNoMark()
		assert.Equal(t, "woken", coder.outlook(tester))
		assert.Empty(t, lead.arrived(), "lead is told nothing")
		lead.requireTurns(0, "lead is told nothing")
	})

	t.Run("Three tries in a row fail", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, tester := wakeTeam(t, antigravity, "CAJEX_WAKE_WAIT="+shortWakeWait)
		window := openWindow(t, r.daemon)
		window.waitTile("tester")
		tester.ignoreWakes(anyNumber)

		coder.request(tester, "please test the login")

		tester.awaitMark()
		assert.Len(t, tester.state().Wakes, 3)
		tester.requireUnread("please test the login")
		assert.Equal(t, "cannot_be_woken", coder.outlook(tester))
		window.waitShows(cannotBeWoken)
		assert.Contains(t, lead.woken(1).sees(), "tester cannot be woken: 3 tries failed.")
		assert.Equal(t, []string{
			"tester cannot be woken: 3 tries failed. Its messages are kept; look at it with cajex_get_agent.",
		}, lead.noticesAbout(tester))
	})

	t.Run("A Root Agent cannot be woken", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t, "CAJEX_WAKE_WAIT="+shortWakeWait)
		lead := r.lead(t, antigravity)
		coder := r.sub(t, lead, "coder", claudeCode)
		lead.ignoreWakes(anyNumber)

		coder.request(lead, "which port do we use?")

		lead.awaitMark()
		// a Sub-agent that cannot be woken shows that notices do come
		tester := r.idleSub(t, lead, "tester", antigravity)
		tester.ignoreWakes(anyNumber)
		coder.request(tester, "please test the login")
		lead.awaitNoticeAbout(tester, failuresWithin)
		for _, message := range r.listMessages(t, "shop").GetMessages() {
			assert.NotContains(t, message.GetBody(), "lead cannot be woken", "no agent receives a notice about lead")
		}
		coder.requireTurns(1, "coder is told nothing")
		assert.Empty(t, coder.arrived())
	})

	t.Run("The agent works again", func(t *testing.T) {
		t.Parallel()
		r, _, coder, tester := wakeTeam(t, antigravity, "CAJEX_WAKE_WAIT="+shortWakeWait)
		tester.ignoreWakes(anyNumber)
		coder.request(tester, "please test the login")
		tester.awaitMark()

		require.NoError(t, r.rig.sendInput(tester.ID, "go on\r"))

		turn := tester.turn(2)
		assert.Equal(t, "typed", turn.Cause)
		assert.Contains(t, turn.sees(), "please test the login")
		tester.requireNoMark()
		assert.Equal(t, "woken", coder.outlook(tester))
	})

	t.Run("The receiver has ended", func(t *testing.T) {
		t.Parallel()
		r, _, coder, tester := wakeTeam(t, claudeCode)
		tester.tell(map[string]any{"do": "exit"})
		r.waitStatus(t, tester.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)

		sent := coder.request(tester, "please test the login")

		assert.Equal(t, "tester has ended and will not answer", sent.Notice)
		tester.requireUnread("please test the login")
	})
}

func TestAgentWake_US06_GetItOnceItCanWork(t *testing.T) {
	t.Parallel()

	t.Run("A frozen Project", func(t *testing.T) {
		t.Parallel()
		r, _, coder, tester := wakeTeam(t, claudeCode)
		r.project(t, "blog")
		writer, editor := r.rootAgent(t, "blog", "writer", claudeCode), r.rootAgent(t, "blog", "editor", claudeCode)
		r.mustFreeze(t, "shop")
		coder.request(tester, "please test the login")

		writer.request(editor, "an agent of a Project that is not frozen is woken")
		editor.woken(1)
		tester.requireTurns(1, "tester is not woken")
		tester.requireUnread("please test the login")

		r.mustThaw(t, "shop")

		assert.Contains(t, tester.woken(2).sees(), "please test the login")
	})

	t.Run("The receiver waits in the Spawn Queue", func(t *testing.T) {
		t.Parallel()
		r := newWakeRigWith(t, wakeOptions{settings: []string{"CAJEX_WAKE_WAIT=" + usualWakeWait}, concurrency: "3"})
		lead := r.lead(t, claudeCode)
		coder, buddy := r.sub(t, lead, "coder", claudeCode), r.sub(t, lead, "buddy", claudeCode)
		queued := r.spawnSub(t, lead, "tester", claudeCode)
		require.Equal(t, "queued", queued.GetStatus())
		coder.request(&wakeAgent{teamMember: teamMember{agentHandle: agentHandle{ID: queued.GetAgentId()}}}, "please test the login")

		buddy.tell(map[string]any{"do": "exit"})

		tester := r.running(t, queued.GetAgentId(), "tester", queued.GetWorkingDirectory())
		assert.Contains(t, readDumpFile(t, tester.run, "args"), "TASK of tester", "tester sees its Task")
		turn := tester.turn(1)
		assert.Equal(t, "task", turn.Cause)
		assert.Contains(t, turn.sees(), "please test the login")
	})

	t.Run("A resumed Project", func(t *testing.T) {
		t.Parallel()
		r := newWakeRigWith(t, wakeOptions{settings: []string{"CAJEX_WAKE_WAIT=" + usualWakeWait}, kept: true})
		lead := r.lead(t, claudeCode)
		coder, tester := r.sub(t, lead, "coder", claudeCode), r.sub(t, lead, "tester", claudeCode)
		coder.request(tester, "please test the login")
		coder.untilIdle()

		r.restartAndResume(t)

		coder, tester = r.running(t, coder.ID, "coder", coder.Directory), r.running(t, tester.ID, "tester", tester.Directory)

		assert.Contains(t, tester.woken(1).sees(), "please test the login")
		coder.requireTurns(0, "coder stays idle")
		tester.request(coder, "please have a look")
		assert.Contains(t, coder.woken(1).sees(), "please have a look")
		assert.Len(t, coder.state().Wakes, 1)
	})
}

func TestAgentWake_US07_StayInCharge(t *testing.T) {
	t.Parallel()

	t.Run("Agent Wake is on by default", func(t *testing.T) {
		t.Parallel()
		// nothing about Agent Wake is said here
		_, _, coder, tester := wakeTeam(t, claudeCode, "CAJEX_QUIET_TIME=0")

		coder.request(tester, "please test the login")

		tester.await(2*wakeWithin, "tester to start working", func(s programState) bool { return len(s.Turns) == 2 })
		assert.Contains(t, tester.woken(2).sees(), "please test the login")
	})

	t.Run("The Developer turned Agent Wake off", func(t *testing.T) {
		t.Parallel()
		for way, options := range map[string]wakeOptions{
			"in the environment": {settings: []string{"CAJEX_AGENT_WAKE=off"}},
			"with the option":    {flags: []string{"--agent-wake", "off"}},
		} {
			t.Run(way, func(t *testing.T) {
				t.Parallel()
				_, _, otherCoder, otherTester := wakeTeam(t, claudeCode)
				r := newWakeRigWith(t, options)
				lead := r.lead(t, claudeCode)
				coder, tester := r.sub(t, lead, "coder", claudeCode), r.idleSub(t, lead, "tester", claudeCode)

				sent := coder.request(tester, "please test the login")

				// where Agent Wake is on, the same Request sent later has woken its receiver
				otherCoder.request(otherTester, "please test the login")
				otherTester.woken(2)
				tester.requireTurns(1, "tester stays idle")
				assert.Empty(t, tester.state().Wakes)
				tester.requireUnread("please test the login")
				assert.Equal(t, "tester is not woken by itself; it sees the message when it reads its inbox", sent.Notice)
			})
		}
	})

	t.Run("Agents of different Projects", func(t *testing.T) {
		t.Parallel()
		r, _, coder, _ := wakeTeam(t, claudeCode)
		r.project(t, "blog")
		writer, editor := r.rootAgent(t, "blog", "writer", claudeCode), r.rootAgent(t, "blog", "editor", claudeCode)

		refused := coder.agentTools().call(t, "cajex_send_message", map[string]any{"target_agent_id": writer.ID, "body": "please test the login"})

		require.True(t, refused.IsError)
		assert.Contains(t, bdToolText(refused), "agent not found")
		writer.requireTurns(0, "writer stays idle")
		editor.request(writer, "a teammate may")
		sees := writer.woken(1).sees()
		assert.Contains(t, sees, "a teammate may")
		assert.NotContains(t, sees, "please test the login")
	})
}

func TestAgentWake_US08_KnowWhatHasNotBeenTried(t *testing.T) {
	t.Parallel()

	t.Run("Waking Codex is marked", func(t *testing.T) {
		t.Parallel()
		r := newWakeRig(t)
		lead := r.lead(t, claudeCode)

		listed := ask[struct {
			Programs []struct {
				ID        string `json:"id"`
				Wake      string `json:"wake"`
				WakeTried *bool  `json:"wake_tried"`
			} `json:"programs"`
		}](t, lead.agentTools(), "cajex_list_programs", map[string]any{})

		require.Len(t, listed.Programs, 5)
		for _, program := range listed.Programs {
			if program.ID == junie {
				assert.Equal(t, "not_woken", program.Wake)
				continue
			}
			assert.Equal(t, "woken", program.Wake, program.ID)
			require.NotNil(t, program.WakeTried, program.ID)
			assert.Equal(t, program.ID != codex, *program.WakeTried, program.ID)
		}

		// the Developer looks at the Agent Programs where they pick one
		session := StartCLIInPTY(t, developerEnv(r.daemon), 160, 45, "tui", "--home", r.daemon.Home)
		session.WaitFor(t, "work 1", daemonStartLimit)
		session.Write("s")
		session.WaitFor(t, "Permission level", agentWait)
		session.WaitFor(t, "not yet tried", agentWait)
	})

	t.Run("Waking Codex does not work", func(t *testing.T) {
		t.Parallel()
		r, lead, coder, tester := wakeTeam(t, codex, "CAJEX_WAKE_WAIT="+shortWakeWait)
		reviewer := r.idleSub(t, lead, "reviewer", claudeCode)
		tester.ignoreWakes(anyNumber)

		coder.request(tester, "please test the login")

		tester.awaitMark()
		assert.Len(t, tester.state().Wakes, 3)
		assert.Equal(t, []string{
			"tester cannot be woken: 3 tries failed. Its messages are kept; look at it with cajex_get_agent.",
		}, lead.noticesAbout(tester))
		coder.request(reviewer, "please look at the login")
		assert.Contains(t, reviewer.woken(2).sees(), "please look at the login")
	})
}
