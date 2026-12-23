//go:build acceptance

package acceptance

// Agent Team Tools, US-01 (see programs, models and Allowance) and US-02 (choose any model within the Developer's
// limit), one subtest per scenario.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type programLimit struct {
	Name        string  `json:"name"`
	PercentLeft float64 `json:"percent_left"`
	ResetsAt    string  `json:"resets_at"`
}

type seenProgram struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Installed        bool     `json:"installed"`
	Default          bool     `json:"default"`
	PermissionLevels []string `json:"permission_levels"`
	Models           struct {
		State  string   `json:"state"`
		Reason string   `json:"reason"`
		Names  []string `json:"names"`
	} `json:"models"`
	Allowance struct {
		State             string         `json:"state"`
		Reason            string         `json:"reason"`
		Limits            []programLimit `json:"limits"`
		LearnedSecondsAgo float64        `json:"learned_seconds_ago"`
	} `json:"allowance"`
}

// hasLimit reports whether the Allowance shows a limit of that name (any letter case) and percentage.
func (p seenProgram) hasLimit(name string, percentLeft float64) bool {
	for _, limit := range p.Allowance.Limits {
		if strings.Contains(strings.ToLower(limit.Name), name) && limit.PercentLeft == percentLeft {
			return true
		}
	}
	return false
}

// limitLeft is the limit with that percentage left.
func (p seenProgram) limitLeft(t *testing.T, percentLeft float64) programLimit {
	t.Helper()
	for _, limit := range p.Allowance.Limits {
		if limit.PercentLeft == percentLeft {
			return limit
		}
	}
	require.FailNow(t, "no such limit", "%s shows no limit with %v%% left: %+v", p.ID, percentLeft, p.Allowance)
	return programLimit{}
}

func requireSameTime(t *testing.T, want time.Time, shown string) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, shown)
	require.NoError(t, err)
	assert.True(t, want.Equal(at), "want %s, shown %s", want, shown)
}

func lookAtPrograms(t *testing.T, tools teamTools, input map[string]any) map[string]seenProgram {
	t.Helper()
	answer := ask[struct {
		Programs []seenProgram `json:"programs"`
	}](t, tools, "cajex_list_programs", input)
	byID := map[string]seenProgram{}
	for _, program := range answer.Programs {
		byID[program.ID] = program
	}
	return byID
}

// updateStatusLine has the agent's Claude Code refresh its status line, as it does after an answer: it runs the
// command of its launch settings beneath itself with the session's figures on standard input.
func updateStatusLine(t *testing.T, agent teamMember, fiveHourUsed, sevenDayUsed int, reset time.Time) commandResult {
	t.Helper()
	var settings struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	require.NoError(t, json.Unmarshal([]byte(readDumpFile(t, agent.run, "settings.json")), &settings))
	require.NotEmpty(t, settings.StatusLine.Command, "Claude Code is started with a status line that can learn its Allowance")
	input, err := json.Marshal(map[string]any{
		"hook_event_name": "Status", "cwd": agent.Directory, "model": map[string]any{"id": "opus", "display_name": "Opus"},
		"rate_limits": map[string]any{
			"five_hour": map[string]any{"used_percentage": fiveHourUsed, "resets_at": reset.Unix()},
			"seven_day": map[string]any{"used_percentage": sevenDayUsed, "resets_at": reset.Unix()},
		},
	})
	require.NoError(t, err)
	// The stand-in for Claude Code is itself a shell script, and Cajex takes no figures from a copy of the agent's
	// program that runs beneath it. A second shell in between would look like such a copy, which it does not for the
	// real Claude Code. So the command replaces that shell and the stand-in is its parent.
	figures := filepath.Join(agent.run, "status-line-input")
	require.NoError(t, os.WriteFile(figures, input, 0o600))
	return agent.beneath(t, "exec "+settings.StatusLine.Command+" < "+shellQuote(figures))
}

func TestAgentTeam_US01_SeeProgramsModelsAndAllowance(t *testing.T) {
	t.Parallel()

	// look starts a Daemon and returns lead's tools.
	look := func(t *testing.T, flags ...string) (*teamRig, teamMember, teamTools) {
		t.Helper()
		t.Parallel()
		r := newTeamRig(t, teamOptions{flags: flags})
		lead := r.root(t, "shop", "lead", "work")
		return r, lead, r.toolsFor(t, lead.Token)
	}

	t.Run("A program reports its models and Allowance", func(t *testing.T) {
		_, _, tools := look(t)

		programs := lookAtPrograms(t, tools, nil)

		antigravity := programs["antigravity"]
		assert.True(t, antigravity.Installed)
		assert.Equal(t, "listed", antigravity.Models.State)
		assert.Equal(t, []string{"gemini-4-neon-high", "claude-opus-5-5-high"}, antigravity.Models.Names)
		assert.Equal(t, "known", antigravity.Allowance.State)
		assert.True(t, antigravity.hasLimit("week", 22), "22%% of the weekly Allowance is left: %+v", antigravity.Allowance)
		requireSameTime(t, teamReset, antigravity.limitLeft(t, 22).ResetsAt)
		assert.NotEmpty(t, antigravity.PermissionLevels)
		defaults := []string{}
		for id, program := range programs {
			if program.Default {
				defaults = append(defaults, id)
			}
		}
		assert.Equal(t, []string{"claude-code"}, defaults)
	})

	t.Run("An older figure says how old it is", func(t *testing.T) {
		_, lead, tools := look(t)
		reset := time.Now().Add(3 * time.Hour).Truncate(time.Second)
		require.Equal(t, 0, updateStatusLine(t, lead, 12, 37, reset).Code)

		claude := seenProgram{}
		pollUntil(t, 20*time.Second, "Claude Code's Allowance to be 2 seconds old", func() bool {
			claude = lookAtPrograms(t, tools, nil)["claude-code"]
			return claude.Allowance.LearnedSecondsAgo >= 2
		})

		assert.Equal(t, "known", claude.Allowance.State)
		requireSameTime(t, reset, claude.limitLeft(t, 63).ResetsAt)
		requireSameTime(t, reset, claude.limitLeft(t, 88).ResetsAt)
	})

	t.Run("Learning Claude Code's Allowance leaves the Developer's status line as it was", func(t *testing.T) {
		t.Parallel()
		r := newTeamRig(t, teamOptions{})
		own := `{"statusLine":{"type":"command","command":"printf 'my own line'"}}`
		file := filepath.Join(r.claudeConfig, "settings.json")
		require.NoError(t, os.WriteFile(file, []byte(own), 0o600))
		lead := r.root(t, "shop", "lead", "work")

		shown := updateStatusLine(t, lead, 12, 37, time.Now().Add(time.Hour))

		assert.Equal(t, 0, shown.Code)
		assert.Equal(t, "my own line", shown.Stdout)
		assert.Equal(t, own, readDumpFile(t, r.claudeConfig, "settings.json"))
	})

	t.Run("An Allowance that was never learned is unknown", func(t *testing.T) {
		_, _, tools := look(t)

		claude := lookAtPrograms(t, tools, nil)["claude-code"]

		assert.True(t, claude.Installed)
		assert.Equal(t, "unknown", claude.Allowance.State)
		assert.ElementsMatch(t, []string{"ask_every_time", "approve_edits", "auto", "approve_everything"}, claude.PermissionLevels)
	})

	t.Run("A program that cannot list its models says so", func(t *testing.T) {
		_, _, tools := look(t)

		claude := lookAtPrograms(t, tools, nil)["claude-code"]

		assert.Equal(t, "not_listed", claude.Models.State)
		assert.Empty(t, claude.Models.Names)
	})

	t.Run("The Developer's limit is shown", func(t *testing.T) {
		_, _, tools := look(t, "--program-models", "claude-code=opus")

		claude := lookAtPrograms(t, tools, nil)["claude-code"]

		assert.Equal(t, "limited", claude.Models.State)
		assert.Equal(t, []string{"opus"}, claude.Models.Names)
	})

	t.Run("A program that is not installed", func(t *testing.T) {
		_, _, tools := look(t)

		codex, shown := lookAtPrograms(t, tools, nil)["codex"]

		assert.True(t, shown, "Codex is shown")
		assert.False(t, codex.Installed)
	})

	for name, answer := range map[string]string{
		"One program failing does not hide the others":       "echo 'you are not signed in' >&2\nexit 1\n",
		"One program not answering does not hide the others": "exec sleep 300\n",
	} {
		t.Run(name, func(t *testing.T) {
			r, _, tools := look(t)
			r.answer(t, "junie", "list-models", answer)

			programs := lookAtPrograms(t, tools, nil)

			assert.Equal(t, "failed", programs["junie"].Models.State)
			assert.NotEmpty(t, programs["junie"].Models.Reason)
			assert.Equal(t, "listed", programs["antigravity"].Models.State)
			assert.Contains(t, programs["antigravity"].Models.Names, "gemini-4-neon-high")
		})
	}

	t.Run("A recent Allowance is reused", func(t *testing.T) {
		r, _, tools := look(t)
		require.True(t, lookAtPrograms(t, tools, nil)["antigravity"].hasLimit("week", 22))
		asked := r.timesAsked(t, "agy usage")
		require.Positive(t, asked)
		r.answerUsage(t, 21, 35, teamReset)

		again := lookAtPrograms(t, tools, nil)["antigravity"]

		assert.True(t, again.hasLimit("week", 22), "the figure learned before is shown: %+v", again.Allowance)
		assert.Equal(t, asked, r.timesAsked(t, "agy usage"), "Antigravity is not asked again")
	})

	t.Run("An old Allowance is learned again", func(t *testing.T) {
		r, _, tools := look(t)
		before := time.Now()
		require.True(t, lookAtPrograms(t, tools, nil)["antigravity"].hasLimit("week", 22))
		r.answerUsage(t, 21, 35, teamReset)

		pollUntil(t, 100*time.Second, "the new figure", func() bool {
			time.Sleep(500 * time.Millisecond)
			return lookAtPrograms(t, tools, nil)["antigravity"].hasLimit("week", 21)
		})

		assert.GreaterOrEqual(t, time.Since(before), time.Minute, "the figure is kept for a minute")
	})

	t.Run("A fresh look can be asked for", func(t *testing.T) {
		r, _, tools := look(t)
		require.True(t, lookAtPrograms(t, tools, nil)["antigravity"].hasLimit("week", 22))
		asked := r.timesAsked(t, "agy usage")
		r.answerUsage(t, 21, 35, teamReset)

		fresh := lookAtPrograms(t, tools, map[string]any{"fresh": true})["antigravity"]

		assert.True(t, fresh.hasLimit("week", 21), "the new figure is shown: %+v", fresh.Allowance)
		assert.Greater(t, r.timesAsked(t, "agy usage"), asked)
	})
}

type spawnAnswer struct {
	AgentID          string   `json:"agent_id"`
	Status           string   `json:"status"`
	Program          string   `json:"program"`
	Model            string   `json:"model"`
	WorkingDirectory string   `json:"working_directory"`
	Reminders        []string `json:"reminders"`
}

func TestAgentTeam_US02_ChooseAnyModelWithinTheDevelopersLimit(t *testing.T) {
	t.Parallel()

	start := func(program, model string) map[string]any {
		return map[string]any{"name": "coder", "role": "coder", "task_prompt": "work", "program": program, "model": model}
	}
	rig := func(t *testing.T, flags ...string) (*teamRig, teamMember, teamTools) {
		t.Helper()
		t.Parallel()
		r := newTeamRig(t, teamOptions{flags: flags})
		lead := r.root(t, "shop", "lead", "work")
		return r, lead, r.toolsFor(t, lead.Token)
	}

	t.Run("Any model may be named when the Developer set no limit", func(t *testing.T) {
		r, _, tools := rig(t)

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", start("claude-code", "sonnet"))

		assert.Equal(t, "sonnet", started.Model)
		run, _ := r.standInOf(t, started.AgentID)
		requireFollowedBy(t, dumpedArguments(t, run), "--model", "sonnet")
	})

	t.Run("The Developer's limit is kept", func(t *testing.T) {
		r, lead, tools := rig(t, "--program-models", "claude-code=opus")

		requireToolRefused(t, tools, "cajex_spawn_agent", start("claude-code", "sonnet"),
			"model sonnet is not allowed for Claude Code; allowed: opus")

		requireNothingCreated(t, r.orchRig, r.repos["shop"], lead.agentHandle)
	})

	t.Run("A model the program did not report", func(t *testing.T) {
		r, _, tools := rig(t)

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", start("junie", "nova-9"))

		assert.Equal(t, "nova-9", started.Model)
		assert.Contains(t, started.Reminders, "Junie did not report the model nova-9")
		run, _ := r.standInOf(t, started.AgentID)
		assert.Contains(t, strings.Join(dumpedArguments(t, run), " "), "nova-9")
	})

	t.Run("A model the program reports needs no reminder", func(t *testing.T) {
		_, _, tools := rig(t)

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", start("junie", "gemini-3-flash-preview"))

		assert.Equal(t, "gemini-3-flash-preview", started.Model)
		assert.Empty(t, started.Reminders)
	})

	t.Run("The program's models cannot be learned", func(t *testing.T) {
		r, _, tools := rig(t)
		r.answer(t, "junie", "list-models", "echo 'you are not signed in' >&2\nexit 1\n")

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", start("junie", "nova-9"))

		assert.Equal(t, "nova-9", started.Model)
		assert.Empty(t, started.Reminders)
		r.standInOf(t, started.AgentID)
	})

	t.Run("A name that cannot be a model name", func(t *testing.T) {
		r, lead, tools := rig(t)

		requireToolRefused(t, tools, "cajex_spawn_agent", start("claude-code", "--help"), "--help is not a model name")

		requireNothingCreated(t, r.orchRig, r.repos["shop"], lead.agentHandle)
	})

	t.Run("The program's Allowance is used up", func(t *testing.T) {
		r, _, tools := rig(t)
		tomorrow := time.Now().UTC().AddDate(0, 0, 1)
		reset := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 18, 0, 0, 0, time.UTC)
		r.answerUsage(t, 0, 0, reset)
		require.True(t, lookAtPrograms(t, tools, nil)["antigravity"].hasLimit("week", 0))

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", map[string]any{
			"name": "coder", "role": "coder", "task_prompt": "work", "program": "antigravity",
		})

		r.standInOf(t, started.AgentID)
		require.Len(t, started.Reminders, 1)
		at, named := strings.CutPrefix(started.Reminders[0], "Antigravity's allowance is used up until ")
		require.True(t, named, "reminder: %q", started.Reminders[0])
		requireSameTime(t, reset, at)
	})

	t.Run("A misspelled model name comes to light", func(t *testing.T) {
		r, lead, tools := rig(t)
		inbox := r.inboxOf(t, lead)

		started := ask[spawnAnswer](t, tools, "cajex_spawn_agent", start("claude-code", "sonet"))

		notice := inbox.waitNotices(t, teamMember{agentHandle: agentHandle{ID: started.AgentID, Name: "coder"}}, 1)[0]
		assert.True(t, strings.HasPrefix(notice, "coder ("+started.AgentID+") ended without a result report"), "notice: %q", notice)
		assert.Contains(t, notice, "There is no model called sonet")
	})
}
