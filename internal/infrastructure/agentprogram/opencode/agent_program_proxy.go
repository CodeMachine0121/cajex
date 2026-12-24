// Package opencode is OpenCode's Agent Program proxy. It is the only code that knows OpenCode's flags and its
// configuration file.
package opencode

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"math/big"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	configFileName = "opencode.json"
	// pluginFolder is a plugin package of its own: OpenCode loads a folder, not a file.
	pluginFolder   = "opencode-plugin"
	pluginFileName = "index.js"
	// configVariable names the configuration file OpenCode loads for this run on top of the Developer's own.
	configVariable  = "OPENCODE_CONFIG"
	sessionOption   = "--session"
	sessionPrefix   = "ses_"
	sessionIDLength = 26
	sessionAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// permissionRules maps the levels OpenCode offers below approve everything to its permission rules; approve
// everything is its --auto option instead.
var permissionRules = map[agentprogram.PermissionLevel]map[string]string{
	agentprogram.PermissionLevelAskEveryTime: {"*": "ask"},
	agentprogram.PermissionLevelApproveEdits: {"*": "ask", "edit": "allow"},
}

type localServer struct {
	Type    string   `json:"type"`
	Command []string `json:"command"`
}

// pluginOptions is what the plugin is told: the cajex program, the agent's conversation and whether idle agents are
// woken.
type pluginOptions struct {
	Cajex   string `json:"cajex"`
	Session string `json:"session"`
	Wake    bool   `json:"wake"`
}

type pluginPackage struct {
	Package string        `json:"package"`
	Options pluginOptions `json:"options"`
}

type config struct {
	Schema     string                 `json:"$schema"`
	Mcp        map[string]localServer `json:"mcp"`
	Plugins    []pluginPackage        `json:"plugins"`
	Permission map[string]string      `json:"permission,omitempty"`
	Model      string                 `json:"model,omitempty"`
}

// plugin is what OpenCode has instead of hooks: it reports the conversation and the agent's turns, shows unread messages
// and holds the command that waits for the agent to be woken.
//
//go:embed plugin/index.js
var plugin []byte

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for OpenCode. OpenCode never asks about folder trust.
type AgentProgramProxy struct {
	files orchestrator.IPrivateFileProxy
}

// NewAgentProgramProxy creates the proxy.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy) *AgentProgramProxy {
	return &AgentProgramProxy{files: files}
}

// Prepare writes the agent's owner-only plugin and configuration (the bridge, which takes the agent's token from the
// environment it inherits; the plugin; the level's permission rules; the model) and names the
// configuration in OPENCODE_CONFIG; OpenCode then runs with a private server (--standalone) so that configuration and
// environment stay this agent's, approve everything as --auto, and the task submitted as --prompt=<task>.
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	sessionID := dto.ProgramSessionID
	if !dto.Resume && sessionID == "" {
		var err error
		sessionID, err = newSessionID()
		if err != nil {
			return orchestrator.ProgramLaunchAdditionsDto{}, err
		}
	}
	pluginPackagePath := filepath.Join(dto.AgentFilesFolder, pluginFolder)
	if err := p.files.WriteFile(filepath.Join(pluginPackagePath, pluginFileName), plugin); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	// A struct of strings always encodes, so there is no failure to report.
	content, _ := json.Marshal(config{
		Schema:     "https://opencode.ai/config.json",
		Mcp:        map[string]localServer{orchestrator.BridgeName: {Type: "local", Command: []string{dto.CajexProgram, "mcp"}}},
		Plugins:    []pluginPackage{{Package: pluginPackagePath, Options: pluginOptions{Cajex: dto.CajexProgram, Session: sessionID, Wake: dto.Wake}}},
		Permission: permissionRules[dto.PermissionLevel],
		Model:      dto.Model,
	})
	configPath := filepath.Join(dto.AgentFilesFolder, configFileName)
	if err := p.files.WriteFile(configPath, content); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	// The level and session are Cajex's to set: --auto and session flags in the options give way to them, and a chosen
	// model to any model they name. OpenCode's parser was not seen to refuse one-dash long options, so both spellings
	// go; a bare "--" would make Cajex's options text.
	options := launch.Options(dto.Options).BeforeEndOfOptions().
		WithoutGoFlags([]string{"session"}, []string{"auto", "continue", "c", "fork"}).
		Without("-s")
	if dto.Model != "" {
		options = options.WithoutGoFlags([]string{"model"}, nil).Without("-m")
	}
	arguments := append([]string{}, options...)
	if dto.PermissionLevel == agentprogram.PermissionLevelApproveEverything {
		arguments = append(arguments, "--auto")
	}
	arguments = append(arguments, "--standalone", sessionOption, sessionID)
	if !dto.Resume && dto.Task != "" {
		arguments = append(arguments, "--prompt="+dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{
		Arguments:        arguments,
		Environment:      map[string]string{configVariable: configPath},
		ProgramSessionID: sessionID,
	}, nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}

func newSessionID() (string, error) {
	limit := big.NewInt(int64(len(sessionAlphabet)))
	var out strings.Builder
	out.Grow(len(sessionPrefix) + sessionIDLength)
	out.WriteString(sessionPrefix)
	for range sessionIDLength {
		index, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("generate opencode session id: %w", err)
		}
		out.WriteByte(sessionAlphabet[index.Int64()])
	}
	return out.String(), nil
}
