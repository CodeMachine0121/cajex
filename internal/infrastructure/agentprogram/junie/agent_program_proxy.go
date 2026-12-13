// Package junie is Junie's Agent Program proxy. It is the only code that knows Junie's flags and its MCP file.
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
	modelOption     = "--model"
	braveModeOption = "--brave"
)

type server struct {
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type mcpConfig struct {
	McpServers map[string]server `json:"mcpServers"`
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Junie, whose hooks are not generally available:
// its agents are Degraded Agents and get no hook.
type AgentProgramProxy struct {
	files orchestrator.IPrivateFileProxy
}

// NewAgentProgramProxy creates the proxy.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy) *AgentProgramProxy {
	return &AgentProgramProxy{files: files}
}

// Prepare writes the agent's owner-only MCP file (the bridge with the agent's token) into a folder of its own and
// frames the options: "--mcp-location=<folder> [--trust-project] <options> [--brave] [--model=<model>]
// [--prompt=<task>]". Junie's default edits inside the project without asking (approve edits); Brave Mode approves
// everything. With folder trust on, --trust-project trusts the project for this run only.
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
	arguments := []string{"--mcp-location=" + mcpFolder}
	if dto.TrustFolders {
		arguments = append(arguments, "--trust-project")
	}
	// The level is Cajex's to set: Brave Mode in the options gives way to it. Junie reads long options with two dashes
	// only ("-brave" is refused), and a bare "--" would make everything after it the task.
	options := launch.Options(dto.Options).BeforeEndOfOptions().WithoutSwitches(braveModeOption)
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
	if dto.Task != "" {
		arguments = append(arguments, "--prompt="+dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments}, nil
}

// FindSession returns not_yet: Junie does not discover its conversation after launch.
func (p *AgentProgramProxy) FindSession(context.Context, orchestrator.ProgramLaunchDto) (orchestrator.ProgramSessionFindingVo, error) {
	return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionNotYet}, nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}
