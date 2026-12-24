package agent

import (
	"path/filepath"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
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
	// QueuedAt is when the agent entered its project's Spawn Queue, used to preserve queue order across a restart;
	// nil unless the agent is queued.
	QueuedAt      *time.Time
	ExitedAt      *time.Time
	ParentAgentID string
	SpawnDepth    int
	Role          string
	// Model is the model the spawning agent chose for this Sub-agent; empty when it chose none.
	Model string
	// Program is the Agent Program's id; empty for an agent recorded before Agent Programs were known.
	Program string
	// PermissionLevel is the level the agent runs at; empty for an agent recorded before Permission Levels.
	PermissionLevel string
	// Task is the first message a Sub-agent was given; empty for a Root Agent.
	Task string
	// ProgramSessionID is the Agent Program's conversation identifier fixed at the first launch; empty for programs
	// that are not Resumable or for records created before session resume.
	ProgramSessionID string
	// BoardID is the Board the agent is on; empty for an agent started before Boards became flat (shown on no Board).
	BoardID string `gorm:"index"`
}

// ToDomain turns the record into the agent's business model. An agent recorded before Agent Programs were known is
// recognised by its command; one whose command is no supported Agent Program keeps that command's name as its program
// and is marked as running an unsupported program.
func (a *Agent) ToDomain() *AgentDomain {
	program, unsupported := agentprogram.AgentProgramKind(a.Program), false
	if program == "" {
		recognised, found := agentprogram.NewAgentProgramKind(a.Command)
		program, unsupported = recognised, !found
		if !found {
			program = agentprogram.AgentProgramKind(filepath.Base(a.Command))
		}
	}
	return &AgentDomain{
		recorded:           true,
		program:            program,
		unsupportedProgram: unsupported,
		permissionLevel:    agentprogram.PermissionLevel(a.PermissionLevel),
		task:               a.Task,
		programSessionID:   a.ProgramSessionID,
		size:               DefaultTerminalSize,
		id:                 a.ID,
		projectID:          a.ProjectID,
		name:               a.Name,
		workingDirectory:   a.WorkingDirectory,
		command:            a.Command,
		arguments:          a.Arguments,
		status:             AgentStatus(a.Status),
		exitCode:           a.ExitCode,
		exitReason:         ExitReason(a.ExitReason),
		createdAt:          a.CreatedAt,
		queuedAt:           a.QueuedAt,
		exitedAt:           a.ExitedAt,
		parentAgentID:      a.ParentAgentID,
		spawnDepth:         a.SpawnDepth,
		role:               a.Role,
		model:              a.Model,
		boardID:            a.BoardID,
	}
}

// ToAgentNode is the agent as the agent tree of the authorization guard knows it.
func (a *Agent) ToAgentNode() authorization.AgentNodeVo {
	return authorization.AgentNodeVo{AgentID: a.ID, ParentAgentID: a.ParentAgentID, ProjectID: a.ProjectID}
}
