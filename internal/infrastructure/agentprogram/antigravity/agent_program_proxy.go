// Package antigravity is Antigravity's Agent Program proxy. It is the only code that knows Antigravity's flags and its
// global configuration files.
package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"reflect"
	"slices"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	homeVariable       = "HOME"
	mcpServersKey      = "mcpServers"
	hookName           = "cajex"
	trustedFoldersKey  = "trustedWorkspaces"
	modelOption        = "--model"
	hookProtocol       = "antigravity"
	configFolder       = ".gemini/config"
	cliSettingsFile    = ".gemini/antigravity-cli/settings.json"
	mcpConfigFileName  = "mcp_config.json"
	hooksFileName      = "hooks.json"
	promptOption       = "-i="
	hookTimeoutSeconds = 30
)

// permissionOptions maps each Permission Level to Antigravity's own options.
var permissionOptions = map[agentprogram.PermissionLevel][]string{
	agentprogram.PermissionLevelAskEveryTime:      {"--settings", `{"agentMode":"default"}`},
	agentprogram.PermissionLevelApproveEdits:      {"--mode", "accept-edits"},
	agentprogram.PermissionLevelAuto:              {"--mode", "auto"},
	agentprogram.PermissionLevelApproveEverything: {"--dangerously-skip-permissions"},
}

type server struct {
	Command  string   `json:"command"`
	Args     []string `json:"args"`
	Disabled bool     `json:"disabled"`
}

type hookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type hookEntry struct {
	PreInvocation []hookHandler `json:"PreInvocation"`
	Stop          []hookHandler `json:"Stop"`
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Antigravity, which reads its MCP servers and hooks
// only from global files: an entry named for Cajex is kept there, once, idempotently. In a session the Developer
// starts on their own, the entries do nothing: without an Agent Token "cajex mcp" serves no tools and "cajex inbox
// --hook" prints nothing.
type AgentProgramProxy struct {
	userHome string
	// mutex serialises the edits of the global files.
	mutex sync.Mutex
}

// NewAgentProgramProxy keeps the user's home folder, where Antigravity keeps its files unless the agent's own
// environment moves HOME.
func NewAgentProgramProxy(userHome string) *AgentProgramProxy {
	return &AgentProgramProxy{userHome: userHome}
}

// Prepare makes sure the global MCP file runs the bridge ("<cajex> mcp", the agent's token reaching it from the
// environment) — a bridge that cannot be written fails the launch, since the agent could not join its team — and that
// the global hooks file shows unread messages before a turn's first model call and when the agent is about to stop;
// with folder trust on, it lists the starting folder in trustedWorkspaces. Hooks and trust that cannot be written are
// only logged. The options are framed: "<options> <level> [--model <model>] [-i=<task>]".
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	home, chosen := dto.Environment[homeVariable]
	if !chosen {
		home = p.userHome
	}
	if home == "" {
		return orchestrator.ProgramLaunchAdditionsDto{}, fmt.Errorf("no home folder to find Antigravity's settings in")
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// putEntry sets the entry key — inside the object under parent when parent is not empty — of a global file to value,
	// unless it already holds the same JSON value (whatever its layout: Antigravity rewrites its files with sorted keys).
	putEntry := func(path, parent, key string, value []byte) error {
		return settingsfile.NewJSONFile(path, true).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
			holder := config
			if parent != "" {
				holder = orderedjson.Object{}
				if raw, found := config.Get(parent); found {
					var err error
					if holder, err = orderedjson.NewObject(raw); err != nil {
						return config, false, fmt.Errorf("%w: %s holds a %s it does not understand", settingsfile.ErrUnavailable, path, parent)
					}
				}
			}
			if raw, found := holder.Get(key); found {
				// Antigravity's own loose JSON, compared as decoded values; it never leaves this proxy.
				var existing, wanted any
				if json.Unmarshal(raw, &existing) == nil && json.Unmarshal(value, &wanted) == nil && reflect.DeepEqual(existing, wanted) {
					return config, false, nil
				}
			}
			holder = holder.With(key, value)
			if parent == "" {
				return holder, true, nil
			}
			return config.With(parent, holder.Encode()), true, nil
		})
	}
	// Structs of strings always encode, so there is no failure to report.
	bridge, _ := json.Marshal(server{Command: dto.CajexProgram, Args: []string{"mcp"}})
	if err := putEntry(filepath.Join(home, configFolder, mcpConfigFileName), mcpServersKey, orchestrator.BridgeName, bridge); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, fmt.Errorf("give Antigravity the agent tools: %w", err)
	}
	handler := []hookHandler{{
		Type: "command", Command: launch.CajexProgram(dto.CajexProgram).HookCommand(hookProtocol),
		Timeout: hookTimeoutSeconds,
	}}
	hooks, _ := json.Marshal(hookEntry{PreInvocation: handler, Stop: handler})
	if err := putEntry(filepath.Join(home, configFolder, hooksFileName), "", hookName, hooks); err != nil {
		slog.Warn("give Antigravity the turn reminders", "agent", dto.AgentID, "error", err)
	}
	if dto.TrustFolders {
		folder := dto.WorkingDirectory
		if resolved, err := filepath.EvalSymlinks(folder); err == nil {
			folder = resolved
		}
		settingsPath := filepath.Join(home, cliSettingsFile)
		err := settingsfile.NewJSONFile(settingsPath, true).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
			trusted := []string{}
			if raw, found := config.Get(trustedFoldersKey); found {
				if err := json.Unmarshal(raw, &trusted); err != nil {
					return config, false, fmt.Errorf("%w: %s holds a trusted folder list it does not understand", settingsfile.ErrUnavailable, settingsPath)
				}
			}
			if slices.Contains(trusted, folder) {
				return config, false, nil
			}
			// A list of strings always encodes.
			listed, _ := json.Marshal(append(trusted, folder))
			return config.With(trustedFoldersKey, listed), true, nil
		})
		if err != nil {
			slog.Warn("trust the agent's folder in Antigravity", "agent", dto.AgentID, "folder", folder, "error", err)
		}
	}

	// The level is Cajex's to set: a mode the options name gives way to it.
	options := launch.Options(dto.Options).Without("--mode")
	if dto.Model != "" {
		options = options.Without(modelOption)
	}
	arguments := append(append([]string{}, options...), permissionOptions[dto.PermissionLevel]...)
	if dto.Model != "" {
		arguments = append(arguments, modelOption, dto.Model)
	}
	if dto.Task != "" {
		arguments = append(arguments, promptOption+dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments}, nil
}
