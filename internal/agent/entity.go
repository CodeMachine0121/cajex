package agent

import (
	"time"

	"github.com/CodeMachine0121/cajex/internal/authorization"
)

// Agent is the persisted record of one agent. Extra environment and terminal size are deliberately not stored:
// the environment may hold secrets and the size is live state.
type Agent struct {
	ID               string `gorm:"primaryKey"`
	ProjectID        string `gorm:"index"`
	Name             string
	WorkingDirectory string
	Command          string
	Arguments        []string `gorm:"serializer:json"`
	Status           string
	ExitCode         *int
	ExitReason       string
	CreatedAt        time.Time
	ExitedAt         *time.Time
	ParentAgentID    string
	SpawnDepth       int
	Role             string
	// Model is the model the spawning agent chose for this Sub-agent; empty when it chose none.
	Model string
}

// ToDomain turns the record into the agent's business model.
func (a *Agent) ToDomain() *AgentDomain {
	return &AgentDomain{
		id:               a.ID,
		projectID:        a.ProjectID,
		name:             a.Name,
		workingDirectory: a.WorkingDirectory,
		command:          a.Command,
		arguments:        a.Arguments,
		status:           AgentStatus(a.Status),
		exitCode:         a.ExitCode,
		exitReason:       ExitReason(a.ExitReason),
		createdAt:        a.CreatedAt,
		exitedAt:         a.ExitedAt,
		parentAgentID:    a.ParentAgentID,
		spawnDepth:       a.SpawnDepth,
		role:             a.Role,
		model:            a.Model,
	}
}

// ToAgentNode is the agent as the agent tree of the authorization guard knows it.
func (a *Agent) ToAgentNode() authorization.AgentNodeVo {
	return authorization.AgentNodeVo{AgentID: a.ID, ParentAgentID: a.ParentAgentID, ProjectID: a.ProjectID}
}
