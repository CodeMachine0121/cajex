// Package claudecode is Claude Code's Agent Program proxy. It is the only code that knows Claude Code's flags, its
// launch files and its user config file.
package claudecode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"

	"github.com/google/uuid"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
	"github.com/CodeMachine0121/cajex/internal/utilities/orderedjson"
)

const (
	// configDirectoryVariable is the setting that moves Claude Code's config folder away from the user's home.
	configDirectoryVariable = "CLAUDE_CONFIG_DIR"
	configFileName          = ".claude.json"
	projectsKey             = "projects"
	trustAcceptedKey        = "hasTrustDialogAccepted"
	mcpConfigFileName       = "mcp.json"
	settingsFileName        = "settings.json"
	modelOption             = "--model"
	permissionModeOption    = "--permission-mode"
	sessionIDOption         = "--session-id"
	resumeOption            = "--resume"
	// hookProtocol names Claude Code's hook protocol to "cajex inbox --hook".
	hookProtocol = "claude-code"
	// newConversation are the sources of a SessionStart that leaves the agent waiting; a compaction happens during work.
	newConversation = "startup|resume|clear"
	// waitTimeoutSeconds is how long a waiting command may wait: about 23 days. Claude Code ends it silently after that.
	waitTimeoutSeconds = 2_000_000
)

// permissionModes maps each Permission Level to Claude Code's own mode.
var permissionModes = map[agentprogram.PermissionLevel]string{
	agentprogram.PermissionLevelAskEveryTime:      "default",
	agentprogram.PermissionLevelApproveEdits:      "acceptEdits",
	agentprogram.PermissionLevelAuto:              "auto",
	agentprogram.PermissionLevelApproveEverything: "bypassPermissions",
}

type serverConfig struct {
	Type    string            `json:"type"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
}

type mcpConfig struct {
	McpServers map[string]serverConfig `json:"mcpServers"`
}

// newMcpConfig is the bridge to load, with the agent's token.
func newMcpConfig(dto orchestrator.ProgramLaunchDto) mcpConfig {
	return mcpConfig{McpServers: map[string]serverConfig{
		orchestrator.BridgeName: {Type: "stdio", Command: dto.CajexProgram, Args: []string{"mcp"}, Env: dto.BridgeEnvironment()},
	}}
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	// AsyncRewake runs the command beside the session; when it exits with code 2, what it wrote to its error output
	// begins a turn.
	AsyncRewake bool `json:"asyncRewake,omitempty"`
	// Timeout is in seconds; left out for Claude Code's own.
	Timeout int `json:"timeout,omitempty"`
}

type hookGroup struct {
	Matcher string        `json:"matcher,omitempty"`
	Hooks   []hookCommand `json:"hooks"`
}

type settings struct {
	Hooks                   map[string][]hookGroup `json:"hooks"`
	PromptSuggestionEnabled bool                   `json:"promptSuggestionEnabled"`
	StatusLine              json.RawMessage        `json:"statusLine"`
}

// newSettings has the hooks of an agent and its status line, drawn by cajex as the Developer set it.
func newSettings(dto orchestrator.ProgramLaunchDto, developerLine developerStatusLine) settings {
	cajex := launch.CajexProgram(dto.CajexProgram)
	inbox := hookCommand{Type: "command", Command: cajex.InboxHookCommand(hookProtocol)}
	newSession, turnBegins := []hookCommand{inbox}, []hookCommand{inbox}
	if dto.Wake {
		// The waiting command is put in place before the agent can be idle, and again by every turn: one put in place at
		// the end of a turn would be missing after a turn the Developer interrupts.
		waiter := hookCommand{Type: "command", Command: cajex.WaitCommand(hookProtocol), AsyncRewake: true, Timeout: waitTimeoutSeconds}
		newSession, turnBegins = append(newSession, waiter), append(turnBegins, waiter)
	}
	turnEnds := []hookGroup{{Hooks: []hookCommand{inbox}}}
	return settings{
		Hooks: map[string][]hookGroup{
			"SessionStart": {
				{Hooks: []hookCommand{{Type: "command", Command: cajex.SessionHookCommand(hookProtocol)}}},
				{Matcher: newConversation, Hooks: newSession},
			},
			"UserPromptSubmit": {{Hooks: turnBegins}},
			"Stop":             turnEnds,
			"Interrupt":        turnEnds,
		},
		PromptSuggestionEnabled: false,
		StatusLine:              developerLine.drawnBy(cajex.StatusLineCommand(hookProtocol, dto.AgentFilesFolder)),
	}
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Claude Code.
type AgentProgramProxy struct {
	files           orchestrator.IPrivateFileProxy
	configDirectory string
	userHome        string
	// mutex keeps two agents starting at once from losing each other's trust mark.
	mutex sync.Mutex
}

// NewAgentProgramProxy keeps where the Daemon itself finds Claude Code's config folder: its CLAUDE_CONFIG_DIR, else
// the user's home.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy, configDirectory, userHome string) *AgentProgramProxy {
	return &AgentProgramProxy{files: files, configDirectory: configDirectory, userHome: userHome}
}

// Prepare writes the agent's two owner-only launch files — the bridge to load with the agent's token, and the hooks
// that report the agent's Program Session on SessionStart, tell when the agent waits, show unread messages when a turn
// begins and when the agent is about to stop, and hold a command that ends to wake it, with the status line that also
// reports the Allowance — and frames the agent's options:
// "--mcp-config <file> --settings <file> <options> --permission-mode <mode> [--model <model>] [-- <task>]". The level
// replaces any mode the options name, and a chosen model any model they name. The end-of-options marker keeps a task
// that starts with "-" a message. With folder trust on, the starting folder is first marked trusted in Claude Code's
// user config; a folder that cannot be trusted is only logged and the Developer answers the question as before.
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	settingsPaths := []string{}
	// Cajex runs a command the folder asks for only when it may trust the folder.
	if dto.TrustFolders {
		folderSettings := filepath.Join(dto.WorkingDirectory, claudeFolderName)
		settingsPaths = append(settingsPaths, filepath.Join(folderSettings, localSettingsFileName), filepath.Join(folderSettings, settingsFileName))
	}
	if configDirectory := p.configDirectoryOf(dto.Environment, claudeFolderName); configDirectory != "" {
		settingsPaths = append(settingsPaths, filepath.Join(configDirectory, settingsFileName))
	}
	developerLine := newDeveloperStatusLine(settingsPaths...)
	if developerLine.command != "" {
		if err := p.files.WriteFile(filepath.Join(dto.AgentFilesFolder, statusLineFileName), []byte(developerLine.command)); err != nil {
			return orchestrator.ProgramLaunchAdditionsDto{}, err
		}
	}
	// Structs of strings always encode, so there is no failure to report.
	bridge, _ := json.Marshal(newMcpConfig(dto))
	reminders, _ := json.Marshal(newSettings(dto, developerLine))
	mcpConfigPath := filepath.Join(dto.AgentFilesFolder, mcpConfigFileName)
	settingsPath := filepath.Join(dto.AgentFilesFolder, settingsFileName)
	if err := p.files.WriteFile(mcpConfigPath, bridge); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	if err := p.files.WriteFile(settingsPath, reminders); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}

	arguments := []string{"--mcp-config", mcpConfigPath, "--settings", settingsPath}
	// The level and conversation session are Cajex's to set: modes, permission bypasses, settings files, session flags
	// and a bare "--" in the Developer's options give way to them.
	options := launch.Options(dto.Options).BeforeEndOfOptions().
		Without(permissionModeOption, "--settings", "--permission-prompt-tool", sessionIDOption, resumeOption, "-r").
		WithoutLists("--allowedTools", "--allowed-tools").
		WithoutSwitches("--dangerously-skip-permissions", "--allow-dangerously-skip-permissions", "--continue", "-c", "--fork-session")
	if dto.Model != "" {
		options = options.Without(modelOption)
	}
	arguments = append(append(arguments, options...), permissionModeOption, permissionModes[dto.PermissionLevel])
	if dto.Model != "" {
		arguments = append(arguments, modelOption, dto.Model)
	}
	sessionID := dto.ProgramSessionID
	if dto.Resume {
		arguments = append(arguments, resumeOption, sessionID)
	} else {
		if sessionID == "" {
			sessionID = uuid.NewString()
		}
		arguments = append(arguments, sessionIDOption, sessionID)
		if dto.Task != "" {
			arguments = append(arguments, "--", dto.Task)
		}
	}
	if dto.TrustFolders {
		if err := p.trust(dto.WorkingDirectory, dto.Environment); err != nil {
			slog.Warn("trust the agent's folder in Claude Code", "agent", dto.AgentID, "folder", dto.WorkingDirectory, "error", err)
		}
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments, ProgramSessionID: sessionID}, nil
}

// configDirectoryOf is Claude Code's config folder for an agent with the environment: its own CLAUDE_CONFIG_DIR when
// that sets one, else the Daemon's, else the place given in the user's home; empty when there is no home.
func (p *AgentProgramProxy) configDirectoryOf(environment map[string]string, placeInHome string) string {
	configDirectory, chosen := environment[configDirectoryVariable]
	if !chosen {
		configDirectory = p.configDirectory
	}
	if configDirectory == "" && p.userHome != "" {
		configDirectory = filepath.Join(p.userHome, placeInHome)
	}
	return configDirectory
}

// trust marks exactly the folder (its links resolved, as Claude Code sees it) trusted in the config file the agent will
// read: the agent's own CLAUDE_CONFIG_DIR when its environment sets one, else the Daemon's, else the user's home holds
// .claude.json. A folder already trusted (itself or a folder above it) is left alone, and so is a file that is
// missing, unreadable or not understood (a wrapped orchestrator.ErrFolderTrustUnavailable).
func (p *AgentProgramProxy) trust(folder string, environment map[string]string) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	configDirectory := p.configDirectoryOf(environment, "")
	if configDirectory == "" {
		return fmt.Errorf("%w: no home folder to find Claude Code's settings in", orchestrator.ErrFolderTrustUnavailable)
	}
	if !filepath.IsAbs(folder) {
		return fmt.Errorf("%w: folder %q is not absolute", orchestrator.ErrFolderTrustUnavailable, folder)
	}
	resolved, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return fmt.Errorf("%w: %w", orchestrator.ErrFolderTrustUnavailable, err)
	}
	configPath := filepath.Join(configDirectory, configFileName)
	err = settingsfile.NewJSONFile(configPath).Edit(func(config orderedjson.Object) (orderedjson.Object, bool, error) {
		projects := orderedjson.Object{}
		if raw, found := config.Get(projectsKey); found {
			if projects, err = orderedjson.NewObject(raw); err != nil {
				return config, false, fmt.Errorf("%w: %s holds no folder list it understands", orchestrator.ErrFolderTrustUnavailable, configPath)
			}
		}
		for candidate := resolved; ; candidate = filepath.Dir(candidate) {
			raw, _ := projects.Get(candidate)
			if entry, err := orderedjson.NewObject(raw); err == nil && entry.HasTrue(trustAcceptedKey) {
				return config, false, nil
			}
			if filepath.Dir(candidate) == candidate {
				break
			}
		}
		// The folder's own entry keeps everything it holds; an entry that is null starts empty, anything else that is
		// not an object is not understood and left alone.
		entry := orderedjson.Object{}
		if raw, found := projects.Get(resolved); found && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			if entry, err = orderedjson.NewObject(raw); err != nil {
				return config, false, fmt.Errorf("%w: %s holds a folder entry it does not understand", orchestrator.ErrFolderTrustUnavailable, configPath)
			}
		}
		projects = projects.With(resolved, entry.With(trustAcceptedKey, json.RawMessage("true")).Encode())
		return config.With(projectsKey, projects.Encode()), true, nil
	})
	if err != nil {
		return fmt.Errorf("%w: %w", orchestrator.ErrFolderTrustUnavailable, err)
	}
	return nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}
