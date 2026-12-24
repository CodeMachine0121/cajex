// Package codex wakes Codex agents through the server each of them has of its own.
package codex

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// CodexWakeProxy implements orchestrator.IAgentWakeProxy for Codex.
type CodexWakeProxy struct {
	command             reportcommand.ReportCommand
	agentFilesDirectory string
}

// NewCodexWakeProxy creates the proxy; command runs Codex's own command, and agentFilesDirectory holds every agent's
// files folder.
func NewCodexWakeProxy(command reportcommand.ReportCommand, agentFilesDirectory string) *CodexWakeProxy {
	return &CodexWakeProxy{command: command, agentFilesDirectory: agentFilesDirectory}
}

// Wake queues the text in the agent's conversation, at the agent's own server and no other. A failure names the log that
// tells what became of the server.
func (p *CodexWakeProxy) Wake(ctx context.Context, dto orchestrator.WakeAgentDto) error {
	conversation, err := dto.Conversation()
	if err != nil {
		return err
	}
	folder := filepath.Join(p.agentFilesDirectory, dto.AgentID)
	_, err = p.command.WithEnvironment(dto.Program.Environment).Output(ctx, dto.Program.Executable, "queue",
		"--thread", conversation, "--message", dto.Text,
		"--remote", codex.ServerAddress(folder))
	if err != nil {
		return fmt.Errorf("%w (see %s)", err, filepath.Join(folder, codex.ServerLogFileName))
	}
	return nil
}
