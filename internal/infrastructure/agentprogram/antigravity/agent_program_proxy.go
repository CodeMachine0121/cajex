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

type pendingDiscovery struct {
	home      string
	folder    string
	snapshot  map[string]struct{}
	ambiguous bool
	loggedErr bool
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Antigravity, which reads its MCP servers and hooks
// only from global files: an entry named for Cajex is kept there, once, idempotently. In a session the Developer
// starts on their own, the entries do nothing: without an Agent Token "cajex mcp" serves no tools and "cajex inbox
// --hook" prints nothing.
type AgentProgramProxy struct {
	files    orchestrator.IPrivateFileProxy
	userHome string
	// mutex serialises the edits of the global files and guards pending and claimed.
	mutex sync.Mutex
	// pending tracks each live agent waiting to discover its conversation id, with its pre-start snapshot.
	pending map[string]*pendingDiscovery
	// claimed holds conversation ids already handed to an agent or marked contested during this Daemon run.
	claimed map[string]struct{}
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
	return &AgentProgramProxy{
		files:    files,
		userHome: userHome,
		pending:  map[string]*pendingDiscovery{},
		claimed:  map[string]struct{}{},
	}
}

// Prepare makes sure the global MCP file runs the bridge ("<cajex> mcp", the agent's token reaching it from the
// environment) — a bridge that cannot be written fails the launch, since the agent could not join its team — and that
// the global hooks file shows unread messages before a turn's first model call and when the agent is about to stop;
// with folder trust on, it lists the starting folder in trustedWorkspaces. Hooks and trust that cannot be written are
// only logged. The options are framed: "<options> <level> [--model <model>] [-i=<task>]".
func (p *AgentProgramProxy) Prepare(ctx context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	home, err := p.homeOf(dto.Environment)
	if err != nil {
		return orchestrator.ProgramLaunchAdditionsDto{}, err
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
			// Cajex owns the entry when it adds it now, or when another agent's mark (also one whose trust could not be
			// taken back) says Cajex added it. The mark is written before the entry, so whatever Cajex trusts can
			// always be taken back.
			running, notReleased := p.marksAddedFor(dto.AgentFilesFolder, trustMarkVo{Settings: settingsPath, Folder: folder})
			added := !listed || len(running)+len(notReleased) > 0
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

	if !dto.Resume {
		if p.pending == nil {
			p.pending = map[string]*pendingDiscovery{}
		}
		rows, readErr := readConversationSummaries(ctx, filepath.Join(home, conversationSummariesFile))
		if readErr != nil {
			// A failed snapshot cannot tell pre-existing conversations from new ones: store no snapshot so FindSession
			// answers ambiguous immediately instead of claiming an older conversation.
			delete(p.pending, dto.AgentID)
			slog.Warn("snapshot Antigravity conversations", "agent", dto.AgentID, "error", readErr)
		} else {
			snapshot := map[string]struct{}{}
			for _, row := range rows {
				if row.ConversationID != "" {
					snapshot[row.ConversationID] = struct{}{}
				}
			}
			p.pending[dto.AgentID] = &pendingDiscovery{
				home:     home,
				folder:   canonicalFolder(dto.WorkingDirectory),
				snapshot: snapshot,
			}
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

// FindSession reads Antigravity's conversation store read-only and looks for a single new unclaimed conversation whose
// workspace_uris match dto.WorkingDirectory and that no other agent waiting in the same folder could own.
// An agent without a Prepare snapshot (e.g. store unreadable at start) or already marked contested immediately receives
// ambiguous. Zero candidates → not_yet; one uncontested candidate → claimed and found; multiple candidates or any
// other waiting agent in the same folder that could own a candidate → mark all candidates contested and every such
// waiting agent ambiguous. Read errors are logged once per agent and answered not_yet.
func (p *AgentProgramProxy) FindSession(ctx context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramSessionFindingVo, error) {
	p.mutex.Lock()
	entry, exists := p.pending[dto.AgentID]
	if !exists {
		p.mutex.Unlock()
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionAmbiguous}, nil
	}
	if entry.ambiguous {
		delete(p.pending, dto.AgentID)
		p.mutex.Unlock()
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionAmbiguous}, nil
	}
	p.mutex.Unlock()

	home, err := p.homeOf(dto.Environment)
	var rows []conversationSummary
	if err == nil {
		rows, err = readConversationSummaries(ctx, filepath.Join(home, conversationSummariesFile))
	}
	if err != nil {
		p.mutex.Lock()
		if current, ok := p.pending[dto.AgentID]; ok && !current.loggedErr {
			current.loggedErr = true
			slog.Warn("read Antigravity conversations", "agent", dto.AgentID, "error", err)
		}
		p.mutex.Unlock()
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionNotYet}, nil
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.claimed == nil {
		p.claimed = map[string]struct{}{}
	}
	entry, exists = p.pending[dto.AgentID]
	if !exists {
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionAmbiguous}, nil
	}
	if entry.ambiguous {
		delete(p.pending, dto.AgentID)
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionAmbiguous}, nil
	}
	seen := map[string]struct{}{}
	var candidates []string
	for _, row := range rows {
		id := row.ConversationID
		if id == "" || !matchesWorkspace(row.WorkspaceURIs, dto.WorkingDirectory) {
			continue
		}
		if _, preExisting := entry.snapshot[id]; preExisting {
			continue
		}
		if _, alreadyClaimed := p.claimed[id]; alreadyClaimed {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		candidates = append(candidates, id)
	}
	if len(candidates) == 0 {
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionNotYet}, nil
	}

	var contenders []*pendingDiscovery
	for otherID, other := range p.pending {
		if otherID == dto.AgentID || other.ambiguous || other.home != entry.home || other.folder != entry.folder {
			continue
		}
		for _, candidate := range candidates {
			if _, preExisting := other.snapshot[candidate]; !preExisting {
				contenders = append(contenders, other)
				break
			}
		}
	}
	if len(candidates) == 1 && len(contenders) == 0 {
		p.claimed[candidates[0]] = struct{}{}
		delete(p.pending, dto.AgentID)
		return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionFound, SessionID: candidates[0]}, nil
	}
	for _, id := range candidates {
		p.claimed[id] = struct{}{}
	}
	for _, contender := range contenders {
		contender.ambiguous = true
	}
	delete(p.pending, dto.AgentID)
	return orchestrator.ProgramSessionFindingVo{Status: orchestrator.ProgramSessionAmbiguous}, nil
}

// Release takes the agent's folder back out of Antigravity's trusted folder list when Cajex put it there and no other
// running agent's start relied on Cajex's entry; a folder the Developer trusted is left alone. Its own mark goes
// before the lock is let go, so agents ending together see each other gone; taking the entry back also clears the
// marks kept for agents that could not. When the entry cannot be taken back, the mark is kept under another name (no
// longer counted as a running agent's) and the error returned. The agent's conversation snapshot is always forgotten;
// claimed conversation ids stay claimed for the Daemon run.
func (p *AgentProgramProxy) Release(_ context.Context, dto orchestrator.ProgramLaunchDto) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	delete(p.pending, dto.AgentID)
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
	settingsPath := filepath.Join(home, cliSettingsFile)
	switch {
	case err != nil:
	case homeErr != nil:
		err = homeErr
	case mark.Settings != settingsPath:
		// The settings file is only ever found from the agent's home, never from what a file in its folder says.
		err = fmt.Errorf("the agent's Antigravity settings %s are not %s", mark.Settings, settingsPath)
	case mark.Added:
		running, notReleased := p.marksAddedFor(dto.AgentFilesFolder, mark)
		if len(running) > 0 {
			break
		}
		err = p.editTrusted(settingsPath, func(trusted []string) []string {
			return slices.DeleteFunc(trusted, func(folder string) bool { return folder == mark.Folder })
		})
		if err != nil {
			break
		}
		// The entry is gone: the marks of agents that could not take it back have nothing left to record.
		for _, kept := range notReleased {
			if removeErr := os.Remove(kept); removeErr != nil {
				slog.Warn("forget a trust mark that is taken back", "mark", kept, "error", removeErr)
			}
		}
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

// marksAddedFor lists the marks of other agents, in files folders next to own, that say Cajex added the same folder to
// the same settings file as wanted: those of running agents, and those kept for agents whose trust could not be taken
// back. Every agent's files folder lives in the same agent files folder. It is shared by Prepare and Release, which
// both hold the mutex.
func (p *AgentProgramProxy) marksAddedFor(own string, wanted trustMarkVo) (running, notReleased []string) {
	agents, err := os.ReadDir(filepath.Dir(own))
	if err != nil {
		return nil, nil
	}
	for _, other := range agents {
		if other.Name() == filepath.Base(own) {
			continue
		}
		for _, name := range []string{trustMarkFileName, failedTrustMarkFileName} {
			path := filepath.Join(filepath.Dir(own), other.Name(), name)
			content, err := os.ReadFile(path) // #nosec G304 -- an agent files folder
			mark := trustMarkVo{}
			if err != nil || json.Unmarshal(content, &mark) != nil || !mark.Added || mark.Folder != wanted.Folder || mark.Settings != wanted.Settings {
				continue
			}
			if name == trustMarkFileName {
				running = append(running, path)
			} else {
				notReleased = append(notReleased, path)
			}
		}
	}
	return running, notReleased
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
