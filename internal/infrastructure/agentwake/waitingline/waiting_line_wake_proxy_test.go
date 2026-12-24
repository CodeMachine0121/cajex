package waitingline

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

type answer struct {
	call orchestrator.WakeCallVo
	err  error
}

// waits lets a command of the agent wait in the line and returns where its answer arrives.
func waits(ctx context.Context, proxy *WaitingLineWakeProxy, agentID string) <-chan answer {
	answers := make(chan answer, 1)
	go func() {
		call, err := proxy.Await(ctx, agentID)
		answers <- answer{call: call, err: err}
	}()
	synctest.Wait()
	return answers
}

func TestWaitingLineWakeProxy(t *testing.T) {
	ctx := context.Background()
	replaced := answer{call: orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallReplaced}}
	woken := answer{call: orchestrator.WakeCallVo{Outcome: orchestrator.WakeCallWake, Text: "nudge"}}
	wake := func(proxy *WaitingLineWakeProxy, agentID string) error {
		return proxy.Wake(ctx, orchestrator.WakeAgentDto{AgentID: agentID, Text: "nudge"})
	}
	for name, act := range map[string]func(t *testing.T, proxy *WaitingLineWakeProxy){
		"only the agent's own command ends, with the text, and only once": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			coder, tester := waits(ctx, proxy, "coder"), waits(ctx, proxy, "tester")

			assert.NoError(t, wake(proxy, "coder"))

			assert.Equal(t, woken, <-coder)
			assert.Empty(t, tester)
			assert.ErrorIs(t, wake(proxy, "coder"), ErrNobodyWaits)
			assert.NoError(t, wake(proxy, "tester"))
			assert.Equal(t, woken, <-tester)
		},
		"a newer command takes the place of the older one": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			older, newer := waits(ctx, proxy, "coder"), waits(ctx, proxy, "coder")

			assert.Equal(t, replaced, <-older)
			assert.NoError(t, wake(proxy, "coder"))
			assert.Equal(t, woken, <-newer)
		},
		"a command that goes away leaves the line": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			leaving, leave := context.WithCancel(ctx)
			gone := waits(leaving, proxy, "coder")
			leave()

			assert.Equal(t, answer{err: context.Canceled}, <-gone)
			assert.ErrorIs(t, wake(proxy, "coder"), ErrNobodyWaits)
		},
		"the command of an agent that has ended is let go": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			coder := waits(ctx, proxy, "coder")

			proxy.Dismiss("coder")
			proxy.Dismiss("nobody")

			assert.Equal(t, replaced, <-coder)
		},
		"a wake just before the command waits still reaches it": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			woke := make(chan error, 1)
			go func() { woke <- wake(proxy, "coder") }()
			synctest.Wait()
			tester := waits(ctx, proxy, "tester")

			assert.Equal(t, woken, <-waits(ctx, proxy, "coder"))
			assert.NoError(t, <-woke)
			assert.Empty(t, tester)
			proxy.Dismiss("tester")
		},
		"a command that went away before it was told counts as nobody waiting": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			for range 50 {
				leaving, leave := context.WithCancel(ctx)
				coder := waits(leaving, proxy, "coder")
				leave()

				err := wake(proxy, "coder")

				if told := <-coder; err == nil {
					assert.Equal(t, woken, told)
				} else {
					assert.Equal(t, answer{err: context.Canceled}, told)
				}
			}
		},
		"closing lets every command go, also later ones": func(t *testing.T, proxy *WaitingLineWakeProxy) {
			coder, tester := waits(ctx, proxy, "coder"), waits(ctx, proxy, "tester")

			proxy.Close()

			assert.Equal(t, replaced, <-coder)
			assert.Equal(t, replaced, <-tester)
			assert.Equal(t, replaced, <-waits(ctx, proxy, "coder"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) { act(t, NewWaitingLineWakeProxy()) })
		})
	}
}
