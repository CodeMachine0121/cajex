package orchestrator

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

const (
	claudeProgramName = "claude"
	mcpConfigFileName = "mcp.json"
	settingsFileName  = "settings.json"
)

// AgentLaunchPreparer gives every started agent its Agent Token and, for Claude Code, the bridge, the turn reminders
// and a trusted starting folder. It never changes after creation, so it is safe to share.
type AgentLaunchPreparer struct {
	key         AgentTokenKeyDomain
	files       IPrivateFileProxy
	folderTrust IFolderTrustProxy
	settings    LaunchSettingsVo
	clock       func() time.Time
}

// NewAgentLaunchPreparer creates the preparer; folderTrust is Claude Code's, clock tells the current time.
func NewAgentLaunchPreparer(key AgentTokenKeyDomain, files IPrivateFileProxy, folderTrust IFolderTrustProxy, settings LaunchSettingsVo,
	clock func() time.Time) *AgentLaunchPreparer {
	return &AgentLaunchPreparer{key: key, files: files, folderTrust: folderTrust, settings: settings, clock: clock}
}

// Prepare issues the agent's token and, when the program is Claude Code, writes its two set-up files, names them in the
// options it is started with and, when folder trust is on, marks its starting folder trusted so Claude Code does not
// stop at its trust question. A folder that cannot be trusted is only logged: the agent still starts, and the
// Developer answers the question as before.
func (p *AgentLaunchPreparer) Prepare(_ context.Context, dto agent.LaunchDto) (agent.LaunchAdditionsDto, error) {
	token := p.key.Issue(AgentTokenClaimsVo{
		ProjectID: dto.ProjectID, AgentID: dto.AgentID, SpawnDepth: dto.SpawnDepth, ExpiresAt: p.clock().Add(TokenLifetime),
	})
	additions := agent.LaunchAdditionsDto{Environment: map[string]string{
		agent.EnvironmentToken: token,
		EnvironmentHome:        p.settings.HomeDirectory,
	}}
	if filepath.Base(dto.Command) != claudeProgramName {
		return additions, nil
	}
	launchFiles := NewClaudeLaunchFilesDomain(p.settings.ProgramPath, token, p.settings.HomeDirectory)
	mcpConfigPath := filepath.Join(p.settings.AgentFilesDirectory, dto.AgentID, mcpConfigFileName)
	settingsPath := filepath.Join(p.settings.AgentFilesDirectory, dto.AgentID, settingsFileName)
	if err := p.files.WriteFile(mcpConfigPath, launchFiles.McpConfig()); err != nil {
		return agent.LaunchAdditionsDto{}, err
	}
	if err := p.files.WriteFile(settingsPath, launchFiles.Settings()); err != nil {
		return agent.LaunchAdditionsDto{}, err
	}
	additions.Arguments = []string{"--mcp-config", mcpConfigPath, "--settings", settingsPath}
	if p.settings.TrustFolders {
		if err := p.folderTrust.Trust(dto.WorkingDirectory, dto.Environment); err != nil {
			slog.Warn("trust the agent's folder in Claude Code", "agent", dto.AgentID, "folder", dto.WorkingDirectory, "error", err)
		}
	}
	return additions, nil
}

// Release removes the folder holding the agent's launch files. An identifier that is not a single folder name is
// refused so a bad id can never reach outside the agent files folder.
func (p *AgentLaunchPreparer) Release(_ context.Context, agentID string) error {
	if agentID == "" || agentID == "." || agentID == ".." || filepath.Base(agentID) != agentID {
		return fmt.Errorf("refuse to remove launch files of agent %q", agentID)
	}
	return p.files.RemoveDirectory(filepath.Join(p.settings.AgentFilesDirectory, agentID))
}
