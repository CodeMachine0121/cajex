// Package junie is Junie's Agent Program proxy. It is the only code that knows Junie's flags, its MCP file and its
// configuration file.
package junie

import (
	"context"
	"encoding/json"
	"path/filepath"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	mcpFolderName   = "mcp"
	mcpFileName     = "mcp.json"
	configFileName  = "junie-config.json"
	modelOption     = "--model"
	braveModeOption = "--brave"
	sessionIDOption = "--session-id"
	resumeOption    = "--resume"
	// hookProtocol names Junie's hook protocol to "cajex agent report-session --hook".
	hookProtocol       = "junie"
	hookTimeoutSeconds = 30
	// topLevelScope is Junie's hook condition for the session the agent runs, not a sub-agent Junie starts inside it.
	topLevelScope = "top_level"
)

type server struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type mcpConfig struct {
	McpServers map[string]server `json:"mcpServers"`
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type hookCondition struct {
	Scope string `json:"scope"`
}

type hookGroup struct {
	When  hookCondition `json:"when"`
	Hooks []hookCommand `json:"hooks"`
}

type configFile struct {
	Hooks map[string][]hookGroup `json:"hooks"`
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Junie. Its agents report their Program Session
// through a SessionStart hook; they get no Turn Reminders (Degraded Agents) and read their Inbox themselves.
type AgentProgramProxy struct {
	files orchestrator.IPrivateFileProxy
}

// NewAgentProgramProxy creates the proxy.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy) *AgentProgramProxy {
	return &AgentProgramProxy{files: files}
}

// Prepare writes the agent's two owner-only launch files — the MCP file (the bridge with the agent's token) in a folder
// of its own, and a configuration file whose SessionStart hook, for the top-level session only, reports the agent's
// Program Session — and frames the options: "--mcp-location=<folder> --config-location=<file> [--trust-project]
// <options> [--brave] [--model=<model>] [--prompt=<task> | --session-id=<id> --resume]". Junie's default edits inside
// the project without asking (approve edits); Brave Mode approves everything. With folder trust on, --trust-project
// trusts the project for this run only. Junie names its session itself; a resume continues the reported one.
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	// A struct of strings always encodes, so there is no failure to report.
	content, _ := json.Marshal(mcpConfig{McpServers: map[string]server{orchestrator.BridgeName: {
		Command: dto.CajexProgram, Args: []string{"mcp"},
		Env: map[string]string{agent.EnvironmentToken: dto.Token, orchestrator.EnvironmentHome: dto.CajexHome},
	}}})
	mcpFolder := filepath.Join(dto.AgentFilesFolder, mcpFolderName)
	if err := p.files.WriteFile(filepath.Join(mcpFolder, mcpFileName), content); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	// Junie runs the hook with "/bin/sh -c" under its own launcher, a bash process: the command must stay one simple
	// command, which sh replaces itself with, or a shell running as bash would stand nearer than the launcher and the
	// Daemon would refuse the report as not coming from the agent's program.
	config, _ := json.Marshal(configFile{Hooks: map[string][]hookGroup{"SessionStart": {{
		When: hookCondition{Scope: topLevelScope},
		Hooks: []hookCommand{{
			Type: "command", Command: launch.CajexProgram(dto.CajexProgram).SessionHookCommand(hookProtocol),
			Timeout: hookTimeoutSeconds,
		}},
	}}}})
	configPath := filepath.Join(dto.AgentFilesFolder, configFileName)
	if err := p.files.WriteFile(configPath, config); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	arguments := []string{"--mcp-location=" + mcpFolder, "--config-location=" + configPath}
	if dto.TrustFolders {
		arguments = append(arguments, "--trust-project")
	}
	// The level and the session are Cajex's to set: Brave Mode and session choices in the options give way to them.
	// Junie reads long options with two dashes only ("-brave" is refused), and a bare "--" would make everything after
	// it the task.
	options := launch.Options(dto.Options).BeforeEndOfOptions().Without(sessionIDOption).
		WithoutSwitches(braveModeOption, resumeOption, "--fork-session")
	if dto.Model != "" {
		options = options.Without(modelOption)
	}
	arguments = append(arguments, options...)
	if dto.PermissionLevel == agentprogram.PermissionLevelApproveEverything {
		arguments = append(arguments, braveModeOption)
	}
	if dto.Model != "" {
		arguments = append(arguments, modelOption+"="+dto.Model)
	}
	if dto.Resume {
		arguments = append(arguments, sessionIDOption+"="+dto.ProgramSessionID, resumeOption)
		return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments, ProgramSessionID: dto.ProgramSessionID}, nil
	}
	if dto.Task != "" {
		arguments = append(arguments, "--prompt="+dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments}, nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}
