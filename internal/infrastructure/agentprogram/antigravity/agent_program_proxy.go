// Package antigravity is Antigravity's Agent Program proxy. It is the only code that knows Antigravity's flags and its
// global configuration files.
package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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
	trustMarkFileName  = "antigravity-trusted.json"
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
	files    orchestrator.IPrivateFileProxy
	userHome string
	// mutex serialises the edits of the global files.
	mutex sync.Mutex
}

// trustMarkVo records, in the agent's own files folder, the folder the agent's start relied on being trusted and
// whether Cajex put it in the trusted folder list (Added), so Release takes back only what Cajex added and nothing the
// Developer trusted.
type trustMarkVo struct {
	Settings string `json:"settings"`
	Folder   string `json:"folder"`
	Added    bool   `json:"added"`
}

// NewAgentProgramProxy keeps the user's home folder, where Antigravity keeps its files unless the agent's own
// environment moves HOME.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy, userHome string) *AgentProgramProxy {
	return &AgentProgramProxy{files: files, userHome: userHome}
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
		settingsPath, listed := filepath.Join(home, cliSettingsFile), false
		err := p.editTrusted(settingsPath, func(trusted []string) []string {
			listed = slices.Contains(trusted, folder)
			return trusted
		})
		if err == nil {
			// Cajex owns the entry when it adds it now, or when another running agent's mark says Cajex added it. The
			// mark is written before the entry, so whatever Cajex trusts can always be taken back.
			added := !listed || p.addedForAnotherAgent(dto.AgentFilesFolder, folder)
			// A struct of strings always encodes.
			mark, _ := json.Marshal(trustMarkVo{Settings: settingsPath, Folder: folder, Added: added})
			err = p.files.WriteFile(filepath.Join(dto.AgentFilesFolder, trustMarkFileName), mark)
		}
		if err == nil && !listed {
			err = p.editTrusted(settingsPath, func(trusted []string) []string { return append(trusted, folder) })
		}
		if err != nil {
			slog.Warn("trust the agent's folder in Antigravity", "agent", dto.AgentID, "folder", folder, "error", err)
		}
	}

	// The level is Cajex's to set: a mode, a permission bypass or session settings (which may set the agent mode) in the
	// options give way to it. Antigravity parses with Go's flag package, so one dash or two, and "=value", all count;
	// a bare "--" would make everything after it the task.
	options := launch.Options(dto.Options).BeforeEndOfOptions().
		WithoutGoFlags([]string{"mode", "settings"}, []string{"dangerously-skip-permissions", "approve-for-me"})
	if dto.Model != "" {
		options = options.WithoutGoFlags([]string{strings.TrimPrefix(modelOption, "--")}, nil)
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

// Release takes the agent's folder back out of Antigravity's trusted folder list when Cajex put it there and no other
// running agent's start relied on Cajex's entry; a folder the Developer trusted is left alone.
func (p *AgentProgramProxy) Release(_ context.Context, dto orchestrator.ProgramLaunchDto) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	content, err := os.ReadFile(filepath.Join(dto.AgentFilesFolder, trustMarkFileName)) // #nosec G304 -- the agent's own files folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	mark := trustMarkVo{}
	if err == nil {
		err = json.Unmarshal(content, &mark)
	}
	if err != nil {
		return fmt.Errorf("read what was trusted for agent %s in Antigravity: %w", dto.AgentID, err)
	}
	if !mark.Added || p.addedForAnotherAgent(dto.AgentFilesFolder, mark.Folder) {
		return nil
	}
	return p.editTrusted(mark.Settings, func(trusted []string) []string {
		return slices.DeleteFunc(trusted, func(folder string) bool { return folder == mark.Folder })
	})
}

// addedForAnotherAgent reports whether another agent's mark, in a files folder next to own, says Cajex added folder
// for it. Every agent's files folder lives in the same agent files folder, and a mark goes with its agent's folder. It
// is shared by Prepare and Release, which both hold the mutex.
func (p *AgentProgramProxy) addedForAnotherAgent(own, folder string) bool {
	agents, err := os.ReadDir(filepath.Dir(own))
	if err != nil {
		return false
	}
	for _, other := range agents {
		if other.Name() == filepath.Base(own) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(filepath.Dir(own), other.Name(), trustMarkFileName)) // #nosec G304 -- an agent files folder
		mark := trustMarkVo{}
		if err == nil && json.Unmarshal(content, &mark) == nil && mark.Added && mark.Folder == folder {
			return true
		}
	}
	return false
}

// editTrusted changes the trusted folder list of Antigravity's settings file at path; nothing is written when the
// list stays the same. It is shared by Prepare and Release.
func (p *AgentProgramProxy) editTrusted(path string, change func(trusted []string) []string) error {
	return settingsfile.NewJSONFile(path, true).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
		trusted := []string{}
		if raw, found := config.Get(trustedFoldersKey); found {
			if err := json.Unmarshal(raw, &trusted); err != nil {
				return config, false, fmt.Errorf("%w: %s holds a trusted folder list it does not understand", settingsfile.ErrUnavailable, path)
			}
		}
		changed := change(slices.Clone(trusted))
		if slices.Equal(changed, trusted) {
			return config, false, nil
		}
		// A list of strings always encodes.
		listed, _ := json.Marshal(changed)
		return config.With(trustedFoldersKey, listed), true, nil
	})
}
