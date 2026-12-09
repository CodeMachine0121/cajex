package orchestrator

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/worktree"
)

var tokenSecret = []byte("0123456789abcdef0123456789abcdef")

func newTestKey(t *testing.T) AgentTokenKeyDomain {
	t.Helper()
	key, err := NewAgentTokenKeyDomain(tokenSecret)
	require.NoError(t, err)
	return key
}

func TestNewAgentTokenKeyDomain(t *testing.T) {
	tests := []struct {
		name          string
		secret        []byte
		expectedError error
	}{
		{name: "Success: 32 bytes", secret: tokenSecret},
		{name: "Fail: 31 bytes", secret: tokenSecret[:31], expectedError: ErrSecretTooShort},
		{name: "Fail: no secret", expectedError: ErrSecretTooShort},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAgentTokenKeyDomain(tt.secret)

			assert.ErrorIs(t, err, tt.expectedError)
		})
	}
}

func TestAgentTokenKeyDomain_IssueAndVerify(t *testing.T) {
	key := newTestKey(t)
	issuedAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	claims := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 1, ExpiresAt: issuedAt.Add(TokenLifetime)}
	token := key.Issue(claims)

	tests := []struct {
		name          string
		token         string
		now           time.Time
		expected      AgentTokenClaimsVo
		expectedError error
	}{
		{name: "Success: a fresh token carries project, agent and depth", token: token, now: issuedAt, expected: claims},
		{name: "Success: a token six days old is still accepted", token: token, now: issuedAt.Add(6 * 24 * time.Hour), expected: claims},
		{name: "Fail: a token eight days old is expired", token: token, now: issuedAt.Add(8 * 24 * time.Hour), expectedError: ErrAgentTokenInvalid},
		{name: "Fail: a token is expired at the very second it runs out", token: token, now: claims.ExpiresAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: no token", token: "", now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: wrong shape", token: "v1.only-two", now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: other version", token: "v2." + strings.TrimPrefix(token, "v1."), now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: payload is not base64", token: "v1.!!!." + strings.Split(token, ".")[2], now: issuedAt, expectedError: ErrAgentTokenInvalid},
		{name: "Fail: signature is not base64", token: "v1." + strings.Split(token, ".")[1] + ".!!!", now: issuedAt, expectedError: ErrAgentTokenInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			verified, err := key.Verify(tt.token, tt.now)

			assert.ErrorIs(t, err, tt.expectedError)
			assert.Equal(t, tt.expected.ProjectID, verified.ProjectID)
			assert.Equal(t, tt.expected.AgentID, verified.AgentID)
			assert.Equal(t, tt.expected.SpawnDepth, verified.SpawnDepth)
			if tt.expectedError == nil {
				assert.True(t, tt.expected.ExpiresAt.Equal(verified.ExpiresAt))
			}
		})
	}

	t.Run("Fail: a token with any one character changed is refused", func(t *testing.T) {
		for position := range token {
			replacement := "A"
			if token[position] == 'A' {
				replacement = "B"
			}
			altered := token[:position] + replacement + token[position+1:]

			_, err := key.Verify(altered, issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid, "position %d", position)
		}
	})
	t.Run("Fail: no other final character is accepted, even one that adds only unused bits", func(t *testing.T) {
		alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
		for _, replacement := range alphabet {
			if byte(replacement) == token[len(token)-1] {
				continue
			}
			_, err := key.Verify(token[:len(token)-1]+string(replacement), issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid, "final character %q", replacement)
		}
	})
	t.Run("Fail: a token signed with another secret is refused", func(t *testing.T) {
		other, err := NewAgentTokenKeyDomain([]byte("ffffffffffffffffffffffffffffffff"))
		require.NoError(t, err)

		_, verifyErr := key.Verify(other.Issue(claims), issuedAt)

		assert.ErrorIs(t, verifyErr, ErrAgentTokenInvalid)
	})
	t.Run("Fail: a signed token naming no project or no agent is refused", func(t *testing.T) {
		for _, empty := range []AgentTokenClaimsVo{
			{AgentID: "r1", ExpiresAt: claims.ExpiresAt},
			{ProjectID: "p1", ExpiresAt: claims.ExpiresAt},
		} {
			_, err := key.Verify(key.Issue(empty), issuedAt)

			assert.ErrorIs(t, err, ErrAgentTokenInvalid)
		}
	})
	t.Run("Fail: a signed payload that is not a token is refused", func(t *testing.T) {
		signedPart := "v1." + base64.RawURLEncoding.EncodeToString([]byte("not json"))
		mac := hmac.New(sha256.New, tokenSecret)
		mac.Write([]byte(signedPart))
		forged := signedPart + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

		_, err := key.Verify(forged, issuedAt)

		assert.ErrorIs(t, err, ErrAgentTokenInvalid)
	})
	t.Run("Each agent receives its own token", func(t *testing.T) {
		first := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "a1", ExpiresAt: claims.ExpiresAt})
		second := key.Issue(AgentTokenClaimsVo{ProjectID: "p1", AgentID: "a2", ExpiresAt: claims.ExpiresAt})

		assert.NotEqual(t, first, second)
	})
}

func TestAgentRole_IsKnown(t *testing.T) {
	tests := []struct {
		role     AgentRole
		expected bool
	}{
		{AgentRoleArchitect, true}, {AgentRoleCoder, true}, {AgentRoleReviewer, true}, {AgentRoleTester, true}, {AgentRoleResearcher, true},
		{"manager", false}, {"", false}, {"Coder", false},
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.role.IsKnown())
		})
	}
}

func TestNewSpawnSettingsDomain(t *testing.T) {
	tests := []struct {
		name                                  string
		chosenProgram, environmentProgram     string
		chosenArguments, environmentArguments string
		expectedProgram                       string
		expectedArguments                     []string
	}{
		{name: "defaults are Claude Code with no options", expectedProgram: "claude"},
		{name: "environment is used when nothing is chosen", environmentProgram: "/env/agent", environmentArguments: "--a  --b", expectedProgram: "/env/agent", expectedArguments: []string{"--a", "--b"}},
		{name: "chosen wins over the environment", chosenProgram: "/tmp/fake-agent", environmentProgram: "/env/agent", chosenArguments: "--permission-mode acceptEdits", environmentArguments: "--x", expectedProgram: "/tmp/fake-agent", expectedArguments: []string{"--permission-mode", "acceptEdits"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := NewSpawnSettingsDomain(tt.chosenProgram, tt.environmentProgram, tt.chosenArguments, tt.environmentArguments)

			assert.Equal(t, tt.expectedProgram, settings.Program())
			assert.Equal(t, tt.expectedArguments, settings.Arguments())
		})
	}

	t.Run("a caller cannot change the settings through the options it was given", func(t *testing.T) {
		settings := NewSpawnSettingsDomain("", "", "--a", "")
		settings.Arguments()[0] = "--changed"

		assert.Equal(t, []string{"--a"}, settings.Arguments())
	})
}

func TestNewSpawnPlanDomain(t *testing.T) {
	root := AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}
	tests := []struct {
		name              string
		dto               SpawnAgentDto
		expectedWorkspace AgentWorkspace
		expectedShareWith string
		expectedError     error
	}{
		{name: "Success", dto: SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}},
		{name: "Success: surrounding spaces are trimmed", dto: SpawnAgentDto{Name: " Worker ", Role: " coder ", TaskPrompt: " add login "}},
		{name: "Fail: empty name", dto: SpawnAgentDto{Role: "coder", TaskPrompt: "add login"}, expectedError: ErrNameRequired},
		{name: "Fail: blank name", dto: SpawnAgentDto{Name: "  ", Role: "coder", TaskPrompt: "add login"}, expectedError: ErrNameRequired},
		{name: "Fail: unknown role", dto: SpawnAgentDto{Name: "Boss", Role: "manager", TaskPrompt: "add login"}, expectedError: ErrRoleUnknown},
		{name: "Fail: empty task", dto: SpawnAgentDto{Name: "Worker", Role: "coder"}, expectedError: ErrTaskRequired},
		{name: "Fail: name is checked before role and task", dto: SpawnAgentDto{Role: "manager"}, expectedError: ErrNameRequired},
		{name: "Fail: role is checked before task", dto: SpawnAgentDto{Name: "Worker", Role: "manager"}, expectedError: ErrRoleUnknown},
		{name: "Success: no workspace means a new worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t"}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a new worktree from a named base branch", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "new_worktree", BaseBranch: "develop"}, expectedWorkspace: AgentWorkspaceNewWorktree},
		{name: "Success: a shared worktree names the agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: " shared_worktree ", ShareWithAgentID: " h1 "}, expectedWorkspace: AgentWorkspaceSharedWorktree, expectedShareWith: "h1"},
		{name: "Success: the project folder", dto: SpawnAgentDto{Name: "W", Role: "researcher", TaskPrompt: "t", Workspace: "project_folder"}, expectedWorkspace: AgentWorkspaceProjectFolder},
		{name: "Fail: unknown workspace", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "sandbox"}, expectedError: ErrWorkspaceUnknown},
		{name: "Fail: a shared worktree without an agent to share with", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: " "}, expectedError: ErrShareTargetRequired},
		{name: "Fail: an agent to share with outside a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", ShareWithAgentID: "h1"}, expectedError: ErrShareTargetUnexpected},
		{name: "Fail: an agent to share with and no workspace", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", ShareWithAgentID: "h1"}, expectedError: ErrShareTargetUnexpected},
		{name: "Fail: a base branch for the project folder", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "project_folder", BaseBranch: "develop"}, expectedError: ErrBaseBranchUnexpected},
		{name: "Fail: a base branch for a shared worktree", dto: SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", Workspace: "shared_worktree", ShareWithAgentID: "h1", BaseBranch: "develop"}, expectedError: ErrBaseBranchUnexpected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(tt.dto, root)

			assert.ErrorIs(t, err, tt.expectedError)
			if tt.expectedWorkspace != "" {
				assert.Equal(t, tt.expectedWorkspace, plan.Workspace())
				assert.Equal(t, tt.expectedShareWith, plan.ShareWithAgentID())
			}
		})
	}
}

func TestSpawnPlanDomain_BaseBranch(t *testing.T) {
	tests := []struct {
		name         string
		requested    string
		callerBranch string
		expected     string
	}{
		{name: "the requested branch wins", requested: "develop", callerBranch: "cajex/worker-auth", expected: "develop"},
		{name: "else the caller's own branch", callerBranch: "cajex/worker-auth", expected: "cajex/worker-auth"},
		{name: "else none, so the repository's current branch is used", expected: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "W", Role: "coder", TaskPrompt: "t", BaseBranch: tt.requested}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"})
			require.NoError(t, err)

			assert.Equal(t, tt.expected, plan.BaseBranch(tt.callerBranch))
			assert.Equal(t, worktree.CreateWorktreeDto{RepositoryPath: "/repo", OwnerName: "W", BaseBranch: tt.expected}, plan.WorktreeRequest("/repo", tt.callerBranch))
		})
	}
}

func TestSpawnPlanDomain_AgentRequest(t *testing.T) {
	settings := NewSpawnSettingsDomain("/tmp/fake-agent", "", "--permission-mode acceptEdits", "")
	tests := []struct {
		name          string
		caller        AgentTokenClaimsVo
		expectedDepth int
	}{
		{name: "a root agent's Sub-agent is at depth 1", caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1", SpawnDepth: 0}, expectedDepth: 1},
		{name: "a Sub-agent's Sub-agent is at depth 2", caller: AgentTokenClaimsVo{ProjectID: "p1", AgentID: "h1", SpawnDepth: 1}, expectedDepth: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker Auth", Role: "coder", TaskPrompt: "add login"}, tt.caller)
			require.NoError(t, err)

			request := plan.AgentRequest(settings, "/repo/.worktrees/wt-1")

			assert.Equal(t, agent.StartAgentDto{
				ProjectID: "p1", Name: "Worker Auth", Role: "coder", WorkingDirectory: "/repo/.worktrees/wt-1",
				Command: "/tmp/fake-agent", Arguments: []string{"--permission-mode", "acceptEdits", "--", "add login"},
				ParentAgentID: tt.caller.AgentID, SpawnDepth: tt.expectedDepth, QueueWhenFull: true,
			}, request)
		})
	}
}

func TestSpawnPlanDomain_AgentRequest_TaskIsNeverAnOption(t *testing.T) {
	tests := []struct {
		name              string
		spawnArguments    string
		task              string
		expectedArguments []string
	}{
		{name: "a task that looks like a long option stays the message", task: "--dangerously-skip-permissions", expectedArguments: []string{"--", "--dangerously-skip-permissions"}},
		{name: "a task that looks like an option with a value stays the message", task: "--settings=/tmp/x.json", expectedArguments: []string{"--", "--settings=/tmp/x.json"}},
		{name: "a task that looks like a short option stays the message", task: "-p", expectedArguments: []string{"--", "-p"}},
		{name: "the Developer's options stay before the marker", spawnArguments: "--permission-mode acceptEdits", task: "--model opus", expectedArguments: []string{"--permission-mode", "acceptEdits", "--", "--model opus"}},
		{name: "a plain task follows the marker too", task: "add login", expectedArguments: []string{"--", "add login"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings := NewSpawnSettingsDomain("", "", tt.spawnArguments, "")
			plan, err := NewSpawnPlanDomain(SpawnAgentDto{Name: "Worker", Role: "coder", TaskPrompt: tt.task}, AgentTokenClaimsVo{ProjectID: "p1", AgentID: "r1"})
			require.NoError(t, err)

			request := plan.AgentRequest(settings, "/w")

			assert.Equal(t, tt.expectedArguments, request.Arguments)
		})
	}
}

func TestNewTeamMemberDomain(t *testing.T) {
	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	member := agent.AgentDto{ID: "h1", Name: "Worker", Role: "coder", Status: agent.AgentStatusRunning, ParentAgentID: "r1", SpawnDepth: 1, WorkingDirectory: "/w", CreatedAt: created}

	t.Run("a spawned agent shows its branches", func(t *testing.T) {
		dto := NewTeamMemberDomain(member, &AgentWorktree{Branch: "cajex/worker", BaseBranch: "main"}).ToDto()

		assert.Equal(t, TeamAgentDto{
			AgentID: "h1", Name: "Worker", Role: "coder", Status: "running", ParentAgentID: "r1", SpawnDepth: 1,
			Branch: "cajex/worker", BaseBranch: "main", WorkingDirectory: "/w", CreatedAt: created,
		}, dto)
	})
	t.Run("a root agent shows no branches", func(t *testing.T) {
		dto := NewTeamMemberDomain(agent.AgentDto{ID: "r1", Name: "R1"}, nil).ToDto()

		assert.Empty(t, dto.Branch)
		assert.Empty(t, dto.BaseBranch)
		assert.Empty(t, dto.ParentAgentID)
	})
}

func TestNewMessageDomain(t *testing.T) {
	sender := agent.AgentDto{ID: "r1", Name: "R1"}
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name          string
		body          string
		expectedError error
	}{
		{name: "Success", body: "use JWT"},
		{name: "Success: exactly 64 KiB", body: strings.Repeat("x", 64<<10)},
		{name: "Fail: empty body", body: "", expectedError: ErrMessageBodyRequired},
		{name: "Fail: blank body", body: " \n\t", expectedError: ErrMessageBodyRequired},
		{name: "Fail: one byte over 64 KiB", body: strings.Repeat("x", 64<<10+1), expectedError: ErrMessageBodyTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message, err := NewMessageDomain("p1", sender, "h1", MessageKindMessage, tt.body, now)

			if tt.expectedError != nil {
				assert.ErrorIs(t, err, tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Regexp(t, `^msg-[0-9a-f]{12}$`, message.ID())
			record := message.ToEntity()
			assert.Equal(t, Message{
				ID: message.ID(), ProjectID: "p1", SenderAgentID: "r1", SenderName: "R1", RecipientAgentID: "h1",
				Kind: "message", Body: tt.body, CreatedAt: now,
			}, *record)
			assert.Nil(t, record.ReadAt)
		})
	}

	t.Run("every message has its own identity", func(t *testing.T) {
		first, err := NewMessageDomain("p1", sender, "h1", MessageKindMessage, "a", now)
		require.NoError(t, err)
		second, err := NewMessageDomain("p1", sender, "h1", MessageKindMessage, "a", now)
		require.NoError(t, err)

		assert.NotEqual(t, first.ID(), second.ID())
	})
}

func TestMessage_ToDto(t *testing.T) {
	sentAt := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

	dto := Message{ID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: "result_report", Body: "done", CreatedAt: sentAt}.ToDto()

	assert.Equal(t, InboxMessageDto{MessageID: "m1", SenderAgentID: "r1", SenderName: "R1", Kind: MessageKindResultReport, Body: "done", SentAt: sentAt}, dto)
}

func TestResultReportDomain_Body(t *testing.T) {
	sender := agent.AgentDto{ID: "a-h1", Name: "H1"}
	tests := []struct {
		name         string
		link         *AgentWorktree
		stats        worktree.DiffStatsDto
		countFailure error
		summary      string
		expected     string
	}{
		{
			name:     "with its worktree and its changes",
			link:     &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "main"},
			stats:    worktree.DiffStatsDto{FilesChanged: 1, Insertions: 3},
			summary:  "login done",
			expected: "Result report from H1 (a-h1) on branch cajex/worker-auth (base main)\n1 files changed, 3 insertions(+), 0 deletions(-)\n\nlogin done",
		},
		{
			name:     "the base the changes were counted against replaces the one recorded at spawn",
			link:     &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "cajex/deleted"},
			stats:    worktree.DiffStatsDto{BaseBranch: "main", FilesChanged: 2, Deletions: 1},
			summary:  "login done",
			expected: "Result report from H1 (a-h1) on branch cajex/worker-auth (base main)\n2 files changed, 0 insertions(+), 1 deletions(-)\n\nlogin done",
		},
		{
			name:         "counts that could not be taken are reported as unavailable",
			link:         &AgentWorktree{Branch: "cajex/worker-auth", BaseBranch: "cajex/deleted"},
			countFailure: worktree.ErrBaseBranchNotFound,
			summary:      "login done",
			expected:     "Result report from H1 (a-h1) on branch cajex/worker-auth (base cajex/deleted)\nchange counts unavailable: base branch not found\n\nlogin done",
		},
		{
			name:     "without a worktree there is no branch and no change",
			summary:  "nothing to do",
			expected: "Result report from H1 (a-h1)\n0 files changed, 0 insertions(+), 0 deletions(-)\n\nnothing to do",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NewResultReportDomain(sender, tt.link, tt.stats, tt.countFailure, tt.summary).Body())
		})
	}
}

func TestClaudeLaunchFilesDomain(t *testing.T) {
	t.Run("the bridge runs this program with the agent's token and the home folder", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var config map[string]map[string]map[string]any
		require.NoError(t, json.Unmarshal(files.McpConfig(), &config))

		bridge := config["mcpServers"]["cajex-orchestrator"]
		assert.Equal(t, "stdio", bridge["type"])
		assert.Equal(t, "/opt/cajex", bridge["command"])
		assert.Equal(t, []any{"mcp"}, bridge["args"])
		assert.Equal(t, map[string]any{"CAJEX_AGENT_TOKEN": "token-1", "CAJEX_HOME": "/home/.cajex"}, bridge["env"])
	})
	t.Run("unread messages are shown when a turn begins and when the agent is about to stop", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var settings struct {
			Hooks map[string][]map[string][]map[string]string `json:"hooks"`
		}
		require.NoError(t, json.Unmarshal(files.Settings(), &settings))

		for _, event := range []string{"UserPromptSubmit", "Stop"} {
			require.Len(t, settings.Hooks[event], 1, event)
			hook := settings.Hooks[event][0]["hooks"][0]
			assert.Equal(t, "command", hook["type"])
			assert.Equal(t, "'/opt/cajex' inbox --hook", hook["command"])
		}
	})
	t.Run("the prompt suggests nothing, so the Developer types into an empty prompt", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/cajex", "token-1", "/home/.cajex")

		var settings map[string]any
		require.NoError(t, json.Unmarshal(files.Settings(), &settings))

		assert.Equal(t, false, settings["promptSuggestionEnabled"])
	})
	t.Run("a program path with a quote is still one shell word", func(t *testing.T) {
		files := NewClaudeLaunchFilesDomain("/opt/it's here/cajex", "token-1", "/h")

		assert.Contains(t, string(files.Settings()), `'/opt/it'\\''s here/cajex' inbox --hook`)
	})
}

func TestSpawnDepthLimitDomain_Check(t *testing.T) {
	tests := []struct {
		name          string
		maximum       int
		callerDepth   int
		expectedError string
	}{
		{name: "A root agent may spawn at max 2", maximum: 2, callerDepth: 0},
		{name: "A depth-1 agent may spawn at max 2", maximum: 2, callerDepth: 1},
		{name: "A depth-2 agent is told to finish the task itself", maximum: 2, callerDepth: 2,
			expectedError: "spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent"},
		{name: "Max 1 stops depth-1 agents", maximum: 1, callerDepth: 1,
			expectedError: "spawn depth limit reached: max 1, finish the task yourself instead of spawning another agent"},
		{name: "Max 0 means no limit", maximum: 0, callerDepth: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewSpawnDepthLimitDomain(tt.maximum).Check(tt.callerDepth)

			if tt.expectedError == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrSpawnDepthLimit)
			assert.EqualError(t, err, tt.expectedError)
		})
	}
}

func TestMessageRateDomain(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	t.Run("Messages under the limit are allowed, the next one is refused and flags the project", func(t *testing.T) {
		rate := NewMessageRateDomain(3)

		for range 3 {
			assert.True(t, rate.Allow("shop", start))
		}
		refusedAt := start.Add(time.Second)
		assert.False(t, rate.Allow("shop", refusedAt))

		warning, flagged := rate.Warning("shop")
		require.True(t, flagged)
		assert.Equal(t, RateLimitWarningDto{ProjectID: "shop", RefusedCount: 1, LastRefusedAt: refusedAt, LimitPerMinute: 3}, warning)
		assert.False(t, rate.Allow("shop", refusedAt.Add(time.Second)))
		warning, _ = rate.Warning("shop")
		assert.Equal(t, 2, warning.RefusedCount)
	})
	t.Run("Messages older than a minute no longer count", func(t *testing.T) {
		rate := NewMessageRateDomain(3)
		rate.Allow("shop", start)
		rate.Allow("shop", start.Add(10*time.Second))
		rate.Allow("shop", start.Add(20*time.Second))

		assert.False(t, rate.Allow("shop", start.Add(59*time.Second)), "the oldest is still inside the window")
		assert.True(t, rate.Allow("shop", start.Add(60*time.Second)), "exactly a minute old no longer counts")
	})
	t.Run("The limit is per project", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)

		assert.False(t, rate.Allow("shop", start))
		assert.True(t, rate.Allow("blog", start))
		_, flagged := rate.Warning("blog")
		assert.False(t, flagged)
	})
	t.Run("A limit of 0 means no limit", func(t *testing.T) {
		rate := NewMessageRateDomain(0)
		for range 30 {
			assert.True(t, rate.Allow("shop", start))
		}
		assert.Empty(t, rate.Warnings())
		assert.Equal(t, 0, rate.Limit())
	})
	t.Run("Warnings are listed by project and clearing removes only that project's", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		for _, project := range []string{"shop", "blog"} {
			rate.Allow(project, start)
			rate.Allow(project, start)
		}

		warnings := rate.Warnings()
		require.Len(t, warnings, 2)
		assert.Equal(t, []string{"blog", "shop"}, []string{warnings[0].ProjectID, warnings[1].ProjectID})

		rate.Clear("shop")
		rate.Clear("ghost")
		_, flagged := rate.Warning("shop")
		assert.False(t, flagged)
		_, flagged = rate.Warning("ghost")
		assert.False(t, flagged)
		assert.Len(t, rate.Warnings(), 1)
		assert.Equal(t, 1, rate.Limit())
	})
	t.Run("A new warning starts again from one after it was cleared", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)
		rate.Allow("shop", start)
		rate.Clear("shop")

		rate.Allow("shop", start)

		warning, _ := rate.Warning("shop")
		assert.Equal(t, 1, warning.RefusedCount)
	})
}

func TestMessageRateDomain_Withdraw(t *testing.T) {
	start := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	t.Run("A withdrawn message gives its slot back", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		require.True(t, rate.Allow("shop", start))

		rate.Withdraw("shop", start)

		assert.True(t, rate.Allow("shop", start.Add(time.Second)))
	})
	t.Run("Only the named slot is given back", func(t *testing.T) {
		rate := NewMessageRateDomain(2)
		rate.Allow("shop", start)
		rate.Allow("shop", start.Add(time.Second))

		rate.Withdraw("shop", start.Add(time.Second))

		assert.True(t, rate.Allow("shop", start.Add(2*time.Second)))
		assert.False(t, rate.Allow("shop", start.Add(3*time.Second)))
	})
	t.Run("Withdrawing what was never counted changes nothing", func(t *testing.T) {
		rate := NewMessageRateDomain(1)
		rate.Allow("shop", start)

		rate.Withdraw("shop", start.Add(time.Hour))
		rate.Withdraw("ghost", start)

		assert.False(t, rate.Allow("shop", start.Add(time.Second)))
	})
}
