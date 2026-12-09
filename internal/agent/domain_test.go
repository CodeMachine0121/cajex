package agent

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewTerminalSizeVo(t *testing.T) {
	tests := []struct {
		name          string
		columns, rows uint32
		expectedError error
	}{
		{name: "Success: ordinary size", columns: 120, rows: 40},
		{name: "Success: smallest size", columns: 1, rows: 1},
		{name: "Success: largest size", columns: 1000, rows: 1000},
		{name: "Fail: zero columns", columns: 0, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: zero rows", columns: 100, rows: 0, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many columns", columns: 1001, rows: 24, expectedError: ErrInvalidTerminalSize},
		{name: "Fail: too many rows", columns: 80, rows: 1001, expectedError: ErrInvalidTerminalSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			size, err := NewTerminalSizeVo(tt.columns, tt.rows)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, TerminalSizeVo{Columns: tt.columns, Rows: tt.rows}, size)
		})
	}
}

func TestNewAgentDomain(t *testing.T) {
	chosenSize := TerminalSizeVo{Columns: 120, Rows: 40}
	tests := []struct {
		name             string
		dto              StartAgentDto
		expectedError    error
		expectedName     string
		expectedCommand  string
		expectedSize     TerminalSizeVo
		expectedArgument []string
	}{
		{
			name:            "Success: details are kept",
			dto:             StartAgentDto{ProjectID: "p1", Name: "greeter", WorkingDirectory: "/work", Command: "echo", Arguments: []string{"hello"}, Size: &chosenSize},
			expectedName:    "greeter",
			expectedCommand: "echo", expectedSize: chosenSize, expectedArgument: []string{"hello"},
		},
		{
			name:         "Success: name defaults to the program name",
			dto:          StartAgentDto{ProjectID: "p1", Command: "/usr/bin/sleep", Arguments: []string{"30"}},
			expectedName: "sleep", expectedCommand: "/usr/bin/sleep", expectedSize: DefaultTerminalSize, expectedArgument: []string{"30"},
		},
		{
			name:         "Success: program defaults to the Claude Code agent",
			dto:          StartAgentDto{ProjectID: "p1"},
			expectedName: "claude", expectedCommand: "claude", expectedSize: DefaultTerminalSize,
		},
		{name: "Fail: project is required", dto: StartAgentDto{Command: "echo"}, expectedError: ErrProjectRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Now()
			domain, err := NewAgentDomain(tt.dto, now)
			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			dto := domain.ToDto()
			assert.Len(t, dto.ID, 12)
			assert.Equal(t, strings.ToLower(dto.ID), dto.ID)
			assert.Equal(t, tt.expectedName, dto.Name)
			assert.Equal(t, AgentStatusStarting, dto.Status)
			assert.Equal(t, now, dto.CreatedAt)
			spec := domain.ProcessSpecWith(LaunchAdditionsDto{})
			assert.Equal(t, tt.expectedCommand, spec.Command)
			assert.Equal(t, tt.expectedSize, spec.Size)
			assert.Equal(t, tt.dto.WorkingDirectory, spec.WorkingDirectory)
			assert.Equal(t, tt.expectedArgument, spec.Arguments)
		})
	}
}

func TestNewAgentDomain_IdentitiesAreUnique(t *testing.T) {
	first, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, time.Now())
	require.NoError(t, err)
	second, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, time.Now())
	require.NoError(t, err)
	assert.NotEqual(t, first.ToDto().ID, second.ToDto().ID)
}

func TestAgentDomain_Life(t *testing.T) {
	now := time.Now()
	tests := []struct {
		name           string
		act            func(domain *AgentDomain)
		expectedStatus AgentStatus
		expectedCode   *int
		expectedReason ExitReason
		expectedExited bool
	}{
		{name: "Running after the program starts", act: func(domain *AgentDomain) { domain.MarkRunning() }, expectedStatus: AgentStatusRunning},
		{
			name:           "Exited with the program's own code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkExited(3, ExitReasonProcessExited, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(3), expectedReason: ExitReasonProcessExited, expectedExited: true,
		},
		{
			name:           "Exited after a stop",
			act:            func(domain *AgentDomain) { domain.MarkExited(143, ExitReasonStopped, now) },
			expectedStatus: AgentStatusExited, expectedCode: new(143), expectedReason: ExitReasonStopped, expectedExited: true,
		},
		{
			name:           "Interrupted by a restart has no exit code",
			act:            func(domain *AgentDomain) { domain.MarkRunning(); domain.MarkInterrupted(now) },
			expectedStatus: AgentStatusExited, expectedReason: ExitReasonInterruptedByRestart, expectedExited: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(StartAgentDto{ProjectID: "p1", Command: "echo", Arguments: []string{"hi"}}, now)
			require.NoError(t, err)
			tt.act(domain)

			assert.Equal(t, tt.expectedExited, domain.IsExited())
			dto := domain.ToDto()
			assert.Equal(t, tt.expectedStatus, dto.Status)
			assert.Equal(t, tt.expectedCode, dto.ExitCode)
			assert.Equal(t, tt.expectedReason, dto.ExitReason)
			if tt.expectedExited {
				require.NotNil(t, dto.ExitedAt)
				assert.Equal(t, now, *dto.ExitedAt)
			} else {
				assert.Nil(t, dto.ExitedAt)
			}

			// The record round-trips to the same agent.
			record := domain.ToEntity()
			assert.Equal(t, dto, record.ToDomain().ToDto())
		})
	}
}

func TestScrollbackDomain_KeepsTheNewestOutput(t *testing.T) {
	tests := []struct {
		name     string
		capacity int
		writes   []string
		expected string
	}{
		{name: "Success: everything fits", capacity: 10, writes: []string{"abc", "def"}, expected: "abcdef"},
		{name: "Success: exactly full", capacity: 6, writes: []string{"abc", "def"}, expected: "abcdef"},
		{name: "Success: oldest bytes dropped past capacity", capacity: 6, writes: []string{"abcd", "efgh"}, expected: "cdefgh"},
		{name: "Success: wraps repeatedly", capacity: 4, writes: []string{"ab", "cd", "ef", "g"}, expected: "defg"},
		{name: "Success: one write larger than capacity", capacity: 4, writes: []string{"ab", "cdefghij"}, expected: "ghij"},
		{name: "Success: empty", capacity: 4, writes: nil, expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scrollback := NewScrollbackDomain(tt.capacity)
			for _, chunk := range tt.writes {
				scrollback.Write([]byte(chunk))
			}
			replay, watcher := scrollback.Watch()
			defer watcher.Stop()
			assert.Equal(t, tt.expected, string(replay))
		})
	}
}

func TestScrollbackDomain_WatchersSeeReplayThenLiveOutput(t *testing.T) {
	scrollback := NewScrollbackDomain(100)
	scrollback.Write([]byte("ready"))

	replay, first := scrollback.Watch()
	_, second := scrollback.Watch()
	assert.Equal(t, "ready", string(replay))

	scrollback.Write([]byte("next"))
	assert.Equal(t, "next", string(<-first.Output()))
	assert.Equal(t, "next", string(<-second.Output()))

	second.Stop()
	_, open := <-second.Output()
	assert.False(t, open, "a stopped watcher's output ends")
	scrollback.Write([]byte("more"))
	assert.Equal(t, "more", string(<-first.Output()), "the other watcher is unaffected")

	scrollback.Close()
	_, open = <-first.Output()
	assert.False(t, open)
	assert.NoError(t, first.Err())
	first.Stop()
}

func TestScrollbackDomain_WatchAfterCloseReplaysAndEnds(t *testing.T) {
	scrollback := NewScrollbackDomain(100)
	scrollback.Write([]byte("bye"))
	scrollback.Close()
	scrollback.Close()
	scrollback.Write([]byte("ignored"))

	replay, watcher := scrollback.Watch()
	assert.Equal(t, "bye", string(replay))
	_, open := <-watcher.Output()
	assert.False(t, open)
	assert.NoError(t, watcher.Err())
}

func TestScrollbackDomain_SlowWatcherIsDroppedWithoutHurtingOthers(t *testing.T) {
	scrollback := NewScrollbackDomain(1 << 20)
	_, slow := scrollback.Watch()
	_, quick := scrollback.Watch()

	for range watcherBufferChunks + 1 {
		scrollback.Write([]byte("x"))
		<-quick.Output()
	}

	assert.ErrorIs(t, slow.Err(), ErrWatcherTooSlow)
	for range watcherBufferChunks {
		<-slow.Output()
	}
	_, open := <-slow.Output()
	assert.False(t, open)
	scrollback.Write([]byte("y"))
	assert.Equal(t, "y", string(<-quick.Output()))
}

func TestAgentDomain_ProcessSpecWith(t *testing.T) {
	tests := []struct {
		name                string
		additions           LaunchAdditionsDto
		expectedArguments   []string
		expectedEnvironment map[string]string
	}{
		{
			name:                "no additions leaves the request as asked",
			expectedArguments:   []string{"first message"},
			expectedEnvironment: map[string]string{"A": "own", "B": "own"},
		},
		{
			name: "addition arguments come first and addition settings win",
			additions: LaunchAdditionsDto{
				Arguments:   []string{"--flag", "value"},
				Environment: map[string]string{"A": "added", "C": "added"},
			},
			expectedArguments:   []string{"--flag", "value", "first message"},
			expectedEnvironment: map[string]string{"A": "added", "B": "own", "C": "added"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain, err := NewAgentDomain(StartAgentDto{
				ProjectID: "p1", Command: "claude", Arguments: []string{"first message"},
				Environment: map[string]string{"A": "own", "B": "own"},
			}, time.Now())
			require.NoError(t, err)

			spec := domain.ProcessSpecWith(tt.additions)

			assert.Equal(t, tt.expectedArguments, spec.Arguments)
			assert.Equal(t, tt.expectedEnvironment, spec.Environment)
			assert.Equal(t, []string{"first message"}, domain.ToDto().Arguments, "the agent's own arguments are not changed")
		})
	}
}

func TestAgentDomain_LineageAndProject(t *testing.T) {
	domain, err := NewAgentDomain(StartAgentDto{
		ProjectID: "shop", Command: "claude", ParentAgentID: "r1", SpawnDepth: 1, Role: "coder",
	}, time.Now())
	require.NoError(t, err)

	domain.AssignProject("p-shop")
	launch := domain.LaunchRequest()
	record := domain.ToEntity()
	restored := record.ToDomain().ToDto()

	assert.Equal(t, LaunchDto{AgentID: record.ID, ProjectID: "p-shop", SpawnDepth: 1, Command: "claude"}, launch)
	assert.Equal(t, "p-shop", record.ProjectID)
	assert.Equal(t, "r1", restored.ParentAgentID)
	assert.Equal(t, 1, restored.SpawnDepth)
	assert.Equal(t, "coder", restored.Role)
}

func TestSpawnQueueDomain(t *testing.T) {
	waiting := func(id string) *AgentDomain { return &AgentDomain{id: id, projectID: "shop"} }
	t.Run("A project below its cap starts agents, a full one queues those that may wait", func(t *testing.T) {
		queue := NewSpawnQueueDomain(2)

		first, err := queue.Admit("shop", true)
		require.NoError(t, err)
		second, _ := queue.Admit("shop", true)
		third, _ := queue.Admit("shop", true)
		own, _ := queue.Admit("shop", false)

		assert.Equal(t, []Admission{AdmissionStart, AdmissionStart, AdmissionQueue, AdmissionStart}, []Admission{first, second, third, own})
	})
	t.Run("Another project is not held back by a full one", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)

		admission, err := queue.Admit("blog", true)

		require.NoError(t, err)
		assert.Equal(t, AdmissionStart, admission)
	})
	t.Run("A cap of 0 means no limit", func(t *testing.T) {
		queue := NewSpawnQueueDomain(0)
		for range 5 {
			admission, _ := queue.Admit("shop", true)
			assert.Equal(t, AdmissionStart, admission)
		}
	})
	t.Run("The line is first in first out and positions are 1-based", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)

		assert.Equal(t, 1, queue.Enqueue("shop", waiting("h2")))
		assert.Equal(t, 2, queue.Enqueue("shop", waiting("h3")))
		assert.Equal(t, 1, queue.Position("shop", "h2"))
		assert.Equal(t, 2, queue.Position("shop", "h3"))
		assert.Equal(t, 0, queue.Position("shop", "nobody"))
		_, started := queue.NextToStart("shop")
		assert.False(t, started, "no room while the live agent runs")

		queue.Release("shop")
		next, started := queue.NextToStart("shop")

		require.True(t, started)
		assert.Equal(t, "h2", next.ID())
		assert.Equal(t, 1, queue.Position("shop", "h3"))
		_, started = queue.NextToStart("shop")
		assert.False(t, started, "the freed place is taken again")
	})
	t.Run("Removing a waiting agent closes the gap", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("shop", waiting("h3"))

		assert.True(t, queue.Remove("shop", "h2"))
		assert.False(t, queue.Remove("shop", "h2"))
		assert.Equal(t, 1, queue.Position("shop", "h3"))
	})
	t.Run("Releasing never goes below zero", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Release("shop")

		admission, _ := queue.Admit("shop", true)

		assert.Equal(t, AdmissionStart, admission)
		again, _ := queue.Admit("shop", true)
		assert.Equal(t, AdmissionQueue, again)
	})
	t.Run("A frozen project admits nothing and starts nobody from its line; frozen agents still count as live", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)
		queue.Enqueue("shop", waiting("h2"))

		queue.Freeze("shop")
		_, err := queue.Admit("shop", false)
		queue.Release("shop")
		_, started := queue.NextToStart("shop")

		assert.ErrorIs(t, err, ErrProjectFrozen)
		assert.False(t, started)
		assert.True(t, queue.IsFrozen("shop"))
		assert.Equal(t, []string{"shop"}, queue.FrozenProjectIDs())

		queue.Thaw("shop")
		next, started := queue.NextToStart("shop")
		assert.True(t, started)
		assert.Equal(t, "h2", next.ID())
		assert.Empty(t, queue.FrozenProjectIDs())
	})
	t.Run("Projects with agents are the ones with live or waiting agents, sorted", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		_, _ = queue.Admit("shop", true)
		queue.Enqueue("blog", waiting("b"))
		queue.Freeze("empty")

		assert.Equal(t, []string{"blog", "shop"}, queue.ProjectIDsWithAgents())
	})
	t.Run("Draining empties every line and returns everyone waiting", func(t *testing.T) {
		queue := NewSpawnQueueDomain(1)
		queue.Enqueue("shop", waiting("h2"))
		queue.Enqueue("blog", waiting("b"))

		drained := queue.DrainAll()

		ids := []string{}
		for _, agent := range drained {
			ids = append(ids, agent.ID())
		}
		assert.ElementsMatch(t, []string{"h2", "b"}, ids)
		assert.Equal(t, 0, queue.Position("shop", "h2"))
		assert.Empty(t, queue.DrainAll())
	})
}

func TestAgentDomain_GuardrailStates(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	newAgent := func(t *testing.T) *AgentDomain {
		agent, err := NewAgentDomain(StartAgentDto{ProjectID: "p1"}, now)
		require.NoError(t, err)
		return agent
	}
	t.Run("An agent waits, runs, freezes and thaws", func(t *testing.T) {
		agent := newAgent(t)
		assert.Equal(t, "p1", agent.ProjectID())

		agent.MarkQueued()
		assert.True(t, agent.IsQueued())
		agent.MarkRunning()
		assert.False(t, agent.IsQueued())
		agent.MarkFrozen()
		assert.True(t, agent.IsFrozen())
		agent.MarkThawed()
		assert.False(t, agent.IsFrozen())
		assert.Equal(t, AgentStatusRunning, agent.ToDto().Status)
	})
	t.Run("A waiting agent that is stopped ended without ever running", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued()

		agent.MarkStoppedWhileQueued(now)

		dto := agent.ToDto()
		assert.Equal(t, AgentStatusExited, dto.Status)
		assert.Equal(t, ExitReasonStopped, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
		assert.Equal(t, &now, dto.ExitedAt)
	})
	t.Run("A waiting agent whose program cannot start ended as start failed", func(t *testing.T) {
		agent := newAgent(t)
		agent.MarkQueued()

		agent.MarkStartFailed(now)

		dto := agent.ToDto()
		assert.Equal(t, ExitReasonStartFailed, dto.ExitReason)
		assert.Nil(t, dto.ExitCode)
	})
}

func TestEndedOutputsDomain(t *testing.T) {
	scrollbackWith := func(text string) *ScrollbackDomain {
		scrollback := NewScrollbackDomain(64)
		scrollback.Write([]byte(text))
		return scrollback
	}
	tests := []struct {
		name         string
		endedAfterA  int
		keptAgain    bool
		expectedKept bool
	}{
		{name: "Success: the only ended agent keeps its output", endedAfterA: 0, expectedKept: true},
		{name: "Success: the 20th most recently ended agent keeps its output", endedAfterA: 19, expectedKept: true},
		{name: "Success: the 21st most recently ended agent has lost its output", endedAfterA: 20, expectedKept: false},
		{name: "Success: keeping an agent again makes it the most recent", endedAfterA: 19, keptAgain: true, expectedKept: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputs := NewEndedOutputsDomain(KeptEndedOutputCount)
			outputs.Keep("A", scrollbackWith("hello"))
			for index := range tt.endedAfterA {
				outputs.Keep(fmt.Sprintf("other-%d", index), scrollbackWith("other"))
			}
			if tt.keptAgain {
				outputs.Keep("A", scrollbackWith("hello"))
				outputs.Keep("one-more", scrollbackWith("other"))
			}

			kept, found := outputs.Find("A")

			assert.Equal(t, tt.expectedKept, found)
			if tt.expectedKept {
				replay, _ := kept.Watch()
				assert.Equal(t, "hello", string(replay))
			}
		})
	}

	t.Run("Success: the bound is 20", func(t *testing.T) {
		assert.Equal(t, 20, KeptEndedOutputCount)
	})
}

func TestAgentDomain_WorksIn(t *testing.T) {
	tests := []struct {
		name             string
		workingDirectory string
		folder           string
		expected         bool
	}{
		{name: "Success: the folder itself", workingDirectory: "/repo/.worktrees/wt-1", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Success: the folder written with a trailing separator", workingDirectory: "/repo/.worktrees/wt-1/", folder: "/repo/.worktrees/wt-1/", expected: true},
		{name: "Success: a folder inside it", workingDirectory: "/repo/.worktrees/wt-1/src/deep", folder: "/repo/.worktrees/wt-1", expected: true},
		{name: "Fail: the parent folder is not inside", workingDirectory: "/repo", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Fail: a sibling sharing the name's start is not inside", workingDirectory: "/repo/.worktrees/wt-10", folder: "/repo/.worktrees/wt-1", expected: false},
		{name: "Success: everything is inside the root folder", workingDirectory: "/anywhere", folder: "/", expected: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			domain := (&Agent{WorkingDirectory: tt.workingDirectory}).ToDomain()

			assert.Equal(t, tt.expected, domain.WorksIn(tt.folder))
		})
	}
}
