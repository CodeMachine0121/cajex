// Package antigravity wakes Antigravity agents through the address every Antigravity session listens on.
package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/reportcommand"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	homeVariable = "HOME"
	// connectionFolder is where, in the user's home, every running session writes how to reach it, in one of the
	// connectionFiles.
	connectionFolder = ".gemini/antigravity-cli/daemon"
	connectionFiles  = "cli_*.json"
	addressVariable  = "ANTIGRAVITY_LS_ADDRESS"
	tokenVariable    = "ANTIGRAVITY_CSRF_TOKEN" // #nosec G101 -- the name of a variable, not a token
)

// ErrNoConnection means there is no file that tells where the agent's session listens.
var ErrNoConnection = errors.New("antigravity's session has not told where it listens")

// connectionFile is what a session writes about itself.
type connectionFile struct {
	ProcessID int    `json:"pid"`
	HTTPPort  int    `json:"httpPort"`
	Token     string `json:"csrfToken"`
}

// AntigravityWakeProxy implements orchestrator.IAgentWakeProxy for Antigravity.
type AntigravityWakeProxy struct {
	command  reportcommand.ReportCommand
	userHome string
}

// NewAntigravityWakeProxy creates the proxy; command runs Antigravity's own command, and userHome is where its files are
// unless the agent's environment moves HOME.
func NewAntigravityWakeProxy(command reportcommand.ReportCommand, userHome string) *AntigravityWakeProxy {
	return &AntigravityWakeProxy{command: command, userHome: userHome}
}

// Wake sends the text to the agent's conversation in the session that runs as the agent's process. The session's token
// is read when needed, given to the command in its environment only, and never part of an error.
func (p *AntigravityWakeProxy) Wake(ctx context.Context, dto orchestrator.WakeAgentDto) error {
	conversation, err := dto.Conversation()
	if err != nil {
		return err
	}
	home, chosen := dto.Program.Environment[homeVariable]
	if !chosen {
		home = p.userHome
	}
	sessions := os.DirFS(filepath.Join(home, connectionFolder))
	// The pattern is a valid one, so there is no failure to report.
	names, _ := fs.Glob(sessions, connectionFiles)
	connection := connectionFile{}
	for _, name := range names {
		found := connectionFile{}
		content, err := fs.ReadFile(sessions, name)
		if err == nil && json.Unmarshal(content, &found) == nil && found.ProcessID == dto.Program.ProcessID && found.HTTPPort > 0 && found.Token != "" {
			connection = found
			break
		}
	}
	if connection.HTTPPort == 0 {
		return ErrNoConnection
	}
	environment := maps.Clone(dto.Program.Environment)
	if environment == nil {
		environment = map[string]string{}
	}
	environment[addressVariable] = fmt.Sprintf("http://127.0.0.1:%d", connection.HTTPPort)
	environment[tokenVariable] = connection.Token
	if _, err := p.command.WithEnvironment(environment).Output(ctx, dto.Program.Executable, "agentapi", "send-message", conversation, dto.Text); err != nil {
		return errors.New(strings.ReplaceAll(err.Error(), connection.Token, "<token>"))
	}
	return nil
}
