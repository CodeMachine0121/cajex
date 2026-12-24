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
	"strings"
	"sync"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/settingsfile"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	homeVariable       = "HOME"
	mcpServersKey      = "mcpServers"
	hookName           = "cajex"
	trustedFoldersKey  = "trustedWorkspaces"
	modelOption        = "--model"
	conversationOption = "--conversation"
	hookProtocol       = "antigravity"
	configFolder       = ".gemini/config"
	cliSettingsFile    = ".gemini/antigravity-cli/settings.json"
	mcpConfigFileName  = "mcp_config.json"
	hooksFileName      = "hooks.json"
	promptOption       = "-i="
	trustMarkFileName  = "antigravity-trusted.json"
	// failedTrustMarkFileName keeps the mark of an agent whose trust could not be taken back, for the Developer.
	failedTrustMarkFileName = "antigravity-trusted.not-released.json"
	hookTimeoutSeconds      = 30
)

// permissionOptions maps each Permission Level to Antigravity's own options.
var permissionOptions = map[agentprogram.PermissionLevel][]string{
	agentprogram.PermissionLevelAskEveryTime:      {"--settings", `{"agentMode":""}`},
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
	SessionStart  []hookHandler `json:"SessionStart"`
	PreInvocation []hookHandler `json:"PreInvocation"`
	Stop          []hookHandler `json:"Stop"`
}

// newHookEntry has the hooks of an agent: they report its Program Session, tell when it waits and show unread messages.
func newHookEntry(cajex launch.CajexProgram) hookEntry {
	inbox := hookHandler{Type: "command", Command: cajex.InboxHookCommand(hookProtocol), Timeout: hookTimeoutSeconds}
	session := hookHandler{Type: "command", Command: cajex.SessionHookCommand(hookProtocol), Timeout: hookTimeoutSeconds}
	return hookEntry{
		SessionStart:  []hookHandler{session, inbox},
		PreInvocation: []hookHandler{inbox, session},
		Stop:          []hookHandler{inbox},
	}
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

// NewAgentProgramProxy keeps the user's home folder, where Antigravity keeps its files unless the agent's own
// environment moves HOME.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy, userHome string) *AgentProgramProxy {
	return &AgentProgramProxy{
		files:    files,
		userHome: userHome,
	}
}

// Prepare makes sure the global MCP file runs the bridge ("<cajex> mcp", the agent's token reaching it from the
// environment) — a bridge that cannot be written fails the launch, since the agent could not join its team — and that
// the global hooks file reports the agent's Program Session (SessionStart and PreInvocation), tells when it waits, and shows unread messages
// before a turn's first model call and when the agent is about to stop; with folder trust on, it lists the starting
// folder in trustedWorkspaces. Hooks and trust that cannot be written are only logged. The options are framed:
// "<options> <level> [--model <model>] [-i=<task>]" (or "--conversation <id>" on resume).
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	home, err := p.homeOf(dto.Environment)
	if err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Structs of strings always encode, so there is no failure to report.
	bridge, _ := json.Marshal(server{Command: dto.CajexProgram, Args: []string{"mcp"}})
	if err := settingsfile.NewJSONFile(filepath.Join(home, configFolder, mcpConfigFileName)).CreatedWhenMissing().PutEntry(mcpServersKey, orchestrator.BridgeName, bridge); err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, fmt.Errorf("give Antigravity the agent tools: %w", err)
	}
	hooks, _ := json.Marshal(newHookEntry(launch.CajexProgram(dto.CajexProgram)))
	if err := settingsfile.NewJSONFile(filepath.Join(home, configFolder, hooksFileName)).CreatedWhenMissing().PutEntry("", hookName, hooks); err != nil {
		slog.Warn("give Antigravity the turn reminders", "agent", dto.AgentID, "error", err)
	}
	if dto.TrustFolders {
		folder := launch.Folder(dto.WorkingDirectory).Resolved()
		if err := newFolderTrust(home, dto.AgentFilesFolder, p.files).Trust(folder); err != nil {
			slog.Warn("trust the agent's folder in Antigravity", "agent", dto.AgentID, "folder", folder, "error", err)
		}
	}

	// The level and session are Cajex's to set: a mode, a permission bypass, session settings (which may set the agent
	// mode) or conversation resume flags in the options give way to them. Antigravity parses with Go's flag package, so
	// one dash or two, and "=value", all count; a bare "--" would make everything after it the task.
	options := launch.Options(dto.Options).BeforeEndOfOptions().
		WithoutGoFlags([]string{"mode", "settings", "conversation", "resume", "r"}, []string{"dangerously-skip-permissions", "approve-for-me", "continue", "c"}).
		Without("-r")
	if dto.Model != "" {
		options = options.WithoutGoFlags([]string{strings.TrimPrefix(modelOption, "--")}, nil)
	}
	arguments := append(append([]string{}, options...), permissionOptions[dto.PermissionLevel]...)
	if dto.Model != "" {
		arguments = append(arguments, modelOption, dto.Model)
	}
	if dto.Resume {
		arguments = append(arguments, conversationOption, dto.ProgramSessionID)
		return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments, ProgramSessionID: dto.ProgramSessionID}, nil
	}
	if dto.Task != "" {
		arguments = append(arguments, promptOption+dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments}, nil
}

// Release takes the agent's folder back out of Antigravity's trusted folder list when Cajex put it there and no other
// running agent's start relied on Cajex's entry; a folder the Developer trusted is left alone. Its own mark goes
// before the lock is let go, so agents ending together see each other gone; taking the entry back also clears the
// marks kept for agents that could not. When the entry cannot be taken back, the mark is kept under another name (no
// longer counted as a running agent's) and the error returned.
func (p *AgentProgramProxy) Release(_ context.Context, dto orchestrator.ProgramLaunchDto) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	markPath := filepath.Join(dto.AgentFilesFolder, trustMarkFileName)
	content, err := os.ReadFile(markPath) // #nosec G304 -- the agent's own files folder
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	mark := trustMarkVo{}
	if err == nil {
		err = json.Unmarshal(content, &mark)
	}
	home, homeErr := p.homeOf(dto.Environment)
	if err == nil {
		err = homeErr
	}
	if err == nil {
		err = newFolderTrust(home, dto.AgentFilesFolder, p.files).TakeBack(mark)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("take back what was trusted for agent %s in Antigravity: %w", dto.AgentID, err),
			os.Rename(markPath, filepath.Join(dto.AgentFilesFolder, failedTrustMarkFileName)))
	}
	// What the mark recorded is settled; one that cannot be removed goes with the agent's files folder.
	if err := os.Remove(markPath); err != nil {
		slog.Warn("forget the agent's trust mark", "agent", dto.AgentID, "error", err)
	}
	return nil
}

// homeOf is the home folder Antigravity uses for an agent: the agent's own HOME, else the user's. It is shared by
// Prepare and Release.
func (p *AgentProgramProxy) homeOf(environment map[string]string) (string, error) {
	home, chosen := environment[homeVariable]
	if !chosen {
		home = p.userHome
	}
	if home == "" {
		return "", fmt.Errorf("no home folder to find Antigravity's settings in")
	}
	return home, nil
}
