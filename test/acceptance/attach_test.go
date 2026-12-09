//go:build acceptance

package acceptance

import (
	"fmt"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
)

const (
	atWait         = 10 * time.Second
	atDetach       = "\x1d" // ctrl+]
	atInterrupt    = "\x03" // ctrl+c
	atEchoScript   = "echo ready; exec cat"
	atSizeScript   = "echo ready; while read l; do stty size; done"
	atSleepScript  = "echo ready; sleep 300"
	atExitThreeCmd = "echo ready; read l; exit 3"
)

// ---- helpers (prefixed at) ----

func atAgent(t *testing.T, rig *agentRig, script string) *agentv1.Agent {
	t.Helper()
	return rig.start(t, shRequest(NewTempHome(t), rig.pid(t, "p1"), script))
}

func atAttach(t *testing.T, rig *agentRig, agentID string, columns, rows uint16) *PTYSession {
	t.Helper()
	return StartCLIInPTY(t, wtCLIEnv(rig.daemon), columns, rows, "attach", agentID)
}

// atAttached attaches and waits until the agent's first output ("ready") shows, which proves attach is live.
func atAttached(t *testing.T, rig *agentRig, agentID string, columns, rows uint16) *PTYSession {
	t.Helper()
	session := atAttach(t, rig, agentID, columns, rows)
	session.WaitFor(t, "ready", atWait)
	return session
}

// atAskSize types a line to the size-reporting agent until it answers with the wanted "<rows> <columns>".
func atAskSize(t *testing.T, session *PTYSession, want string) {
	t.Helper()
	deadline := time.Now().Add(atWait)
	for time.Now().Before(deadline) {
		session.Write("size\r")
		time.Sleep(200 * time.Millisecond)
		if strings.Contains(session.Output(), want) {
			return
		}
	}
	t.Fatalf("agent never reported size %q; output:\n%q", want, session.Output())
}

func atRequireRunning(t *testing.T, rig *agentRig, id string) {
	t.Helper()
	assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_RUNNING, rig.get(t, id).Status)
}

func atRequireTerminalRestored(t *testing.T, session *PTYSession) {
	t.Helper()
	assert.Equal(t, session.InitialState, session.TerminalState(t), "terminal settings should be what they were before attaching")
}

// ---- US-07 ----

func TestAttach_US07_AttachToAgent(t *testing.T) {
	t.Run("Attach shows the agent's recent output", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		pollUntil(t, atWait, "agent output", func() bool { return rig.get(t, a.AgentId).Status == agentv1.AgentStatus_AGENT_STATUS_RUNNING })
		time.Sleep(300 * time.Millisecond)

		session := atAttach(t, rig, a.AgentId, 100, 30)

		session.WaitFor(t, "ready", atWait)
	})

	t.Run("Keystrokes reach the agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		session.Write("hello\r")

		session.WaitFor(t, "hello", atWait)
		pollUntil(t, atWait, "echo from the agent", func() bool {
			return strings.Count(session.Output(), "hello") >= 2
		})
	})

	t.Run("The agent takes the size of the attaching window", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atSizeScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		atAskSize(t, session, "30 100")
	})

	t.Run("A resized window resizes the agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atSizeScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)
		atAskSize(t, session, "30 100")

		session.Resize(t, 120, 40)

		atAskSize(t, session, "40 120")
	})

	t.Run("ctrl+c goes to the agent, not to attach", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atSleepScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		session.Write(atInterrupt)

		exit := session.Wait(t)
		assert.Equal(t, 0, exit, session.Output())
		assert.Contains(t, session.Output(), fmt.Sprintf("agent %s exited", a.AgentId))
		rig.waitExited(t, a.AgentId)
	})
}

// ---- US-08 ----

func TestAttach_US08_LeaveSafely(t *testing.T) {
	t.Run("ctrl+] detaches and the agent keeps running", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		session.Write(atDetach)

		exit := session.Wait(t)
		assert.Equal(t, 0, exit, session.Output())
		assert.Contains(t, session.Output(), fmt.Sprintf("detached from agent %s; it keeps running", a.AgentId))
		atRequireRunning(t, rig, a.AgentId)
		atRequireTerminalRestored(t, session)
	})

	t.Run("Attach ends when the agent exits", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atExitThreeCmd)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		require.NoError(t, rig.sendInput(a.AgentId, "go\n"))

		exit := session.Wait(t)
		assert.Equal(t, 0, exit, session.Output())
		assert.Contains(t, session.Output(), fmt.Sprintf("agent %s exited with code 3", a.AgentId))
		atRequireTerminalRestored(t, session)
	})

	t.Run("Attaching to an exited agent shows its output and the exit note", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, "echo bye; exit 0")
		rig.waitExited(t, a.AgentId)

		session := atAttach(t, rig, a.AgentId, 100, 30)

		exit := session.Wait(t)
		assert.Equal(t, 0, exit, session.Output())
		assert.Contains(t, session.Output(), "bye")
		assert.Contains(t, session.Output(), fmt.Sprintf("agent %s exited with code 0", a.AgentId))
	})

	t.Run("A lost Daemon ends attach", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		rig.daemon.Kill(t)

		exit := session.Wait(t)
		assert.Equal(t, 1, exit, session.Output())
		assert.Contains(t, session.Output(), "connection to the cajex daemon was lost")
		atRequireTerminalRestored(t, session)
	})

	t.Run("Attach told to quit restores the terminal and leaves the agent running", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		session := atAttached(t, rig, a.AgentId, 100, 30)

		session.Signal(syscall.SIGTERM)

		session.Wait(t)
		atRequireRunning(t, rig, a.AgentId)
		atRequireTerminalRestored(t, session)
	})

	t.Run("Attaching to an unknown agent is refused", func(t *testing.T) {
		rig := newAgentRig(t)

		session := atAttach(t, rig, "000000000000", 100, 30)

		exit := session.Wait(t)
		assert.Equal(t, 1, exit, session.Output())
		assert.Contains(t, session.Output(), "cajex attach: agent not found")
	})

	t.Run("Attach without a Daemon is refused", func(t *testing.T) {
		home := NewTempHome(t)

		session := StartCLIInPTY(t, []string{"CAJEX_HOME=" + home}, 100, 30, "attach", "000000000000")

		exit := session.Wait(t)
		assert.Equal(t, 1, exit, session.Output())
		assert.Contains(t, session.Output(), "cajex attach: cannot reach the cajex daemon at "+NewDaemonHandle(home).SocketPath)
	})

	t.Run("Attach needs a terminal", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)

		res := RunCLI(t, wtCLIEnv(rig.daemon), "attach", a.AgentId)

		assert.Equal(t, 1, res.ExitCode)
		assert.Contains(t, res.Stderr, "cajex attach: standard input is not a terminal")
		atRequireRunning(t, rig, a.AgentId)
	})

	t.Run("Attach without an agent shows the usage", func(t *testing.T) {
		rig := newAgentRig(t)

		res := RunCLI(t, wtCLIEnv(rig.daemon), "attach")

		assert.Equal(t, 2, res.ExitCode)
		assert.Contains(t, res.Stderr, "usage: cajex attach")
	})
}

// ---- US-09 ----

func TestAttach_US09_SeveralAttached(t *testing.T) {
	t.Run("Two attached terminals see the same output", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		first := atAttached(t, rig, a.AgentId, 100, 30)
		second := atAttached(t, rig, a.AgentId, 100, 30)

		first.Write("ping\r")

		first.WaitFor(t, "ping", atWait)
		second.WaitFor(t, "ping", atWait)
	})

	t.Run("One terminal detaching leaves the other attached", func(t *testing.T) {
		rig := newAgentRig(t)
		a := atAgent(t, rig, atEchoScript)
		first := atAttached(t, rig, a.AgentId, 100, 30)
		second := atAttached(t, rig, a.AgentId, 100, 30)

		first.Write(atDetach)
		assert.Equal(t, 0, first.Wait(t), first.Output())
		second.Write("still here\r")

		second.WaitFor(t, "still here", atWait)
		assert.False(t, second.Ended(), "second terminal should still be attached")
		atRequireRunning(t, rig, a.AgentId)
	})
}

// ---- US-12 (workspace pages PRD): leaving attach always works ----

// atBytesReceived is the bytes the raw-mode fake agent (wsRawScript) reported, as a hex string ("68691b5b...").
func atBytesReceived(output string) string {
	var hex strings.Builder
	for _, found := range regexp.MustCompile(`BYTE ([0-9a-f]{2})`).FindAllStringSubmatch(output, -1) {
		hex.WriteString(found[1])
	}
	return hex.String()
}

// atRawAttached attaches to a raw-mode agent that switched the terminal into its enhanced keyboard mode, and
// proves the keyboard path works by typing one key the agent reads.
func atRawAttached(t *testing.T, rig *agentRig) (*agentv1.Agent, *PTYSession, *agentWatcher) {
	t.Helper()
	a := atAgent(t, rig, wsRawScript)
	watcher := rig.watch(t, a.AgentId)
	watcher.waitFor(t, "rawready")
	session := atAttached(t, rig, a.AgentId, 100, 30)
	session.Write("k")
	watcher.waitFor(t, "BYTE 6b")
	return a, session, watcher
}

func TestAttach_US12_LeaveInEveryKeyboardEncoding(t *testing.T) {
	encodings := []struct{ name, bytes string }{
		{"the plain control character", "\x1d"},
		{"the kitty keyboard protocol form", "\x1b[93;5u"},
		{"the xterm modifyOtherKeys form", "\x1b[27;5;93~"},
	}
	for _, tc := range encodings {
		t.Run("ctrl+] leaves attach as "+tc.name, func(t *testing.T) {
			rig := newAgentRig(t)
			a, session, watcher := atRawAttached(t, rig)

			session.Write(tc.bytes)

			exit := session.Wait(t)
			assert.Equal(t, 0, exit, session.Output())
			assert.Contains(t, session.Output(), fmt.Sprintf("detached from agent %s; it keeps running", a.AgentId))
			atRequireRunning(t, rig, a.AgentId)
			received := atBytesReceived(watcher.output())
			assert.Equal(t, "6b", received, "the agent should have received only the key typed before, not the leave key")
		})
	}

	t.Run("The leave key arriving in two parts still leaves", func(t *testing.T) {
		rig := newAgentRig(t)
		a, session, watcher := atRawAttached(t, rig)

		session.Write("\x1b[93")
		time.Sleep(200 * time.Millisecond)
		session.Write(";5u")

		exit := session.Wait(t)
		assert.Equal(t, 0, exit, session.Output())
		assert.Contains(t, session.Output(), fmt.Sprintf("detached from agent %s; it keeps running", a.AgentId))
		atRequireRunning(t, rig, a.AgentId)
		assert.Equal(t, "6b", atBytesReceived(watcher.output()))
	})

	t.Run("The terminal's keyboard mode is reset on leaving", func(t *testing.T) {
		rig := newAgentRig(t)
		_, session, _ := atRawAttached(t, rig)
		assert.NotContains(t, session.Output(), "\x1b[<99u", "nothing resets the keyboard mode before leaving")

		session.Write(atDetach)

		session.Wait(t)
		assert.Contains(t, session.Output(), "\x1b[<99u", "the terminal is told to pop every kitty keyboard flag")
		assert.Contains(t, session.Output(), "\x1b[>4;0m", "the terminal is told to turn modifyOtherKeys off")
	})

	t.Run("Other keys still reach the agent", func(t *testing.T) {
		rig := newAgentRig(t)
		a, session, watcher := atRawAttached(t, rig)

		session.Write("hi\x1b[97;2u")

		pollUntil(t, atWait, "the agent to receive hi and the kitty form of shift+a", func() bool {
			return strings.Contains(atBytesReceived(watcher.output()), "6b68691b5b39373b3275")
		})
		assert.False(t, session.Ended(), "attach should still be running")
		atRequireRunning(t, rig, a.AgentId)
	})
}
