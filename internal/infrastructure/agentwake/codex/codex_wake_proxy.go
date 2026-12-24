// Package codex wakes Codex agents through the server each of them has of its own.
package codex

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/codex"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

// ErrNoConversation means Codex has not told its conversation yet, so there is nothing to send the text to.
var ErrNoConversation = errors.New("codex has not told its conversation yet")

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

// Wake queues the text in the agent's conversation, at the agent's own server and no other.
func (p *CodexWakeProxy) Wake(ctx context.Context, dto orchestrator.WakeAgentDto) error {
	// An identifier that starts with a dash would be read as an option.
	if dto.Program.ProgramSessionID == "" || strings.HasPrefix(dto.Program.ProgramSessionID, "-") {
		return ErrNoConversation
	}
	_, err := p.command.WithEnvironment(dto.Program.Environment).Output(ctx, dto.Program.Executable, "queue",
		"--thread", dto.Program.ProgramSessionID, "--message", dto.Text,
		"--remote", codex.ServerAddress(filepath.Join(p.agentFilesDirectory, dto.AgentID)))
	return err
}
