package orchestrator

import (
	"encoding/json"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agent"
)

// claudeServerConfig is one MCP server entry of Claude Code's configuration.
type claudeServerConfig struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type claudeMcpConfig struct {
	McpServers map[string]claudeServerConfig `json:"mcpServers"`
}

type claudeHookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

type claudeHookGroup struct {
	Hooks []claudeHookCommand `json:"hooks"`
}

type claudeSettings struct {
	Hooks                   map[string][]claudeHookGroup `json:"hooks"`
	PromptSuggestionEnabled bool                         `json:"promptSuggestionEnabled"`
}

// ClaudeLaunchFilesDomain is the set-up Claude Code is given: the bridge to load and the turn reminders.
type ClaudeLaunchFilesDomain struct {
	programPath   string
	token         string
	homeDirectory string
}

// NewClaudeLaunchFilesDomain keeps what the files are built from.
func NewClaudeLaunchFilesDomain(programPath, token, homeDirectory string) ClaudeLaunchFilesDomain {
	return ClaudeLaunchFilesDomain{programPath: programPath, token: token, homeDirectory: homeDirectory}
}

// McpConfig is the content of the file named by --mcp-config: the bridge runs "<program> mcp" with the agent's token.
func (c ClaudeLaunchFilesDomain) McpConfig() []byte {
	// A struct of strings always encodes, so there is no failure to report.
	content, _ := json.Marshal(claudeMcpConfig{McpServers: map[string]claudeServerConfig{
		BridgeName: {
			Type: "stdio", Command: c.programPath, Args: []string{"mcp"},
			Env: map[string]string{agent.EnvironmentToken: c.token, EnvironmentHome: c.homeDirectory},
		},
	}})
	return content
}

// Settings is the content of the file named by --settings: unread messages are shown when a turn begins and when the
// agent is about to stop, and the prompt stays empty instead of suggesting what to type next.
func (c ClaudeLaunchFilesDomain) Settings() []byte {
	hook := []claudeHookGroup{{Hooks: []claudeHookCommand{{
		Type: "command", Command: "'" + strings.ReplaceAll(c.programPath, "'", `'\''`) + "' inbox --hook",
	}}}}
	// A struct of strings and booleans always encodes, so there is no failure to report.
	content, _ := json.Marshal(claudeSettings{Hooks: map[string][]claudeHookGroup{"UserPromptSubmit": hook, "Stop": hook}, PromptSuggestionEnabled: false})
	return content
}
