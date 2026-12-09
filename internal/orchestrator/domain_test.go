package orchestrator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

var tokenSecret = []byte("0123456789abcdef0123456789abcdef")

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
