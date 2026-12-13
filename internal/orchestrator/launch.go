package orchestrator

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
)

// AgentLaunchPreparer gives every started agent its Agent Token and hands the rest of its launch (the bridge, the turn
// reminders, a trusted starting folder, its model, level and task) to its Agent Program's proxy. It never changes
// after creation, so it is safe to share.
type AgentLaunchPreparer struct {
	key      AgentTokenKeyDomain
	files    IPrivateFileProxy
	proxies  map[agentprogram.AgentProgramKind]IAgentProgramProxy
	settings LaunchSettingsVo
	clock    func() time.Time
}

// NewAgentLaunchPreparer creates the preparer; proxies holds one proxy per Agent Program, clock tells the current time.
func NewAgentLaunchPreparer(key AgentTokenKeyDomain, files IPrivateFileProxy, proxies map[agentprogram.AgentProgramKind]IAgentProgramProxy,
	settings LaunchSettingsVo, clock func() time.Time) *AgentLaunchPreparer {
	return &AgentLaunchPreparer{key: key, files: files, proxies: maps.Clone(proxies), settings: settings, clock: clock}
}

// Prepare issues the agent's token, gives it with the Cajex Home to the agent's environment, and asks the agent's
// program's proxy for the rest. The token and the home win over anything the proxy sets.
func (p *AgentLaunchPreparer) Prepare(ctx context.Context, dto agent.LaunchDto) (agent.LaunchAdditionsDto, error) {
	proxy, found := p.proxies[dto.Program]
	if !found {
		return agent.LaunchAdditionsDto{}, agentprogram.ErrProgramUnsupported.Reworded(string(dto.Program) + " is not a supported agent program")
	}
	token := p.key.Issue(AgentTokenClaimsVo{
		ProjectID: dto.ProjectID, AgentID: dto.AgentID, SpawnDepth: dto.SpawnDepth, ExpiresAt: p.clock().Add(TokenLifetime),
	})
	programAdditions, err := proxy.Prepare(ctx, ProgramLaunchDto{
		AgentID: dto.AgentID, Token: token, CajexProgram: p.settings.ProgramPath, CajexHome: p.settings.HomeDirectory,
		AgentFilesFolder: filepath.Join(p.settings.AgentFilesDirectory, dto.AgentID), WorkingDirectory: dto.WorkingDirectory,
		Environment: dto.Environment, Options: dto.Arguments, Model: dto.Model, PermissionLevel: dto.PermissionLevel, Task: dto.Task,
		TrustFolders: p.settings.TrustFolders, ProgramSessionID: dto.ProgramSessionID, Resume: dto.Resume,
	})
	if err != nil {
		return agent.LaunchAdditionsDto{}, err
	}
	environment := maps.Clone(programAdditions.Environment)
	if environment == nil {
		environment = map[string]string{}
	}
	environment[agent.EnvironmentToken] = token
	environment[EnvironmentHome] = p.settings.HomeDirectory
	return agent.LaunchAdditionsDto{
		Environment:      environment,
		Arguments:        programAdditions.Arguments,
		ProgramSessionID: programAdditions.ProgramSessionID,
	}, nil
}

// FindSession asks the agent's program proxy whether a session-discovering program has recorded a conversation for this
// agent yet; programs that do not discover sessions return not_yet.
func (p *AgentLaunchPreparer) FindSession(ctx context.Context, dto agent.LaunchDto) (agent.SessionFindingVo, error) {
	proxy, found := p.proxies[dto.Program]
	if !found {
		return agent.SessionFindingVo{Status: agent.SessionDiscoveryNotYet}, nil
	}
	finding, err := proxy.FindSession(ctx, ProgramLaunchDto{
		AgentID:          dto.AgentID,
		WorkingDirectory: dto.WorkingDirectory,
		Environment:      dto.Environment,
	})
	if err != nil {
		return agent.SessionFindingVo{}, err
	}
	return agent.SessionFindingVo{
		Status:    agent.SessionDiscoveryStatus(finding.Status),
		SessionID: finding.SessionID,
	}, nil
}

// Release lets the agent's program's proxy undo what it left outside the agent's files, then removes the folder holding
// the agent's launch files; when the proxy cannot undo its part, the folder (which records it) is kept. An identifier that is not a single folder name is refused so a bad id can never reach
// outside the agent files folder. An agent of no supported program has nothing but its folder to remove.
func (p *AgentLaunchPreparer) Release(ctx context.Context, dto agent.LaunchDto) error {
	agentID := dto.AgentID
	if agentID == "" || agentID == "." || agentID == ".." || filepath.Base(agentID) != agentID {
		return fmt.Errorf("refuse to remove launch files of agent %q", agentID)
	}
	folder := filepath.Join(p.settings.AgentFilesDirectory, agentID)
	if proxy, found := p.proxies[dto.Program]; found {
		// What the proxy could not undo is kept with the folder that records it (its token is no longer accepted
		// once the agent has ended), instead of being forgotten.
		if err := proxy.Release(ctx, ProgramLaunchDto{
			AgentID: agentID, AgentFilesFolder: folder, WorkingDirectory: dto.WorkingDirectory, Environment: dto.Environment,
		}); err != nil {
			return fmt.Errorf("undo what agent %s's program was given: %w; its files are kept at %s", agentID, err, folder)
		}
	}
	return p.files.RemoveDirectory(folder)
}
