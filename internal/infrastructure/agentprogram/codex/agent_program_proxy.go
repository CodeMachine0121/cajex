// Package codex is Codex's Agent Program proxy. It is the only code that knows Codex's flags and configuration keys.
package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/uds"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	configOption = "-c"
	// hookProtocol names Codex's hook protocol to "cajex inbox --hook".
	hookProtocol = "codex"
	// ThreadIDVariable names the thread of the Codex that started a program. It is cleared from every Codex agent's environment so an outer Codex thread inherited from the
	// Daemon never hides the agent's own session reports.
	ThreadIDVariable = "CODEX_THREAD_ID"
	// interruptHookSeconds is the longest Codex lets a hook on Interrupt run; it gives it one second unless told.
	interruptHookSeconds = "3"
	// newConversation are the sources of a SessionStart that leaves the agent waiting.
	newConversation = "startup|resume|clear"
	// HostCommand is the sub-command of cajex that runs a Codex agent with a server of its own.
	HostCommand = "codex-host"
	// ServerLogFileName is the file in the agent's files folder where its server's output goes, and why there is none.
	ServerLogFileName = "codex-server.log"
	// PrivateOption keeps Codex off the background server that all Codex sessions of the user share.
	PrivateOption = "--no-daemon"
	// HookTrustOption lets the hooks Cajex sets run without a review.
	HookTrustOption = "--dangerously-bypass-hook-trust"
	// SocketScheme goes before the path of a socket that Codex listens at or connects to.
	SocketScheme = "unix://"
)

// reviewedByDeveloper keeps the Developer's own configuration from letting Codex answer its questions itself.
const reviewedByDeveloper = `approvals_reviewer="user"`

// permissionOptions maps each Permission Level to Codex's sandbox and approval options. Ask every time reads freely
// and asks before anything else; approve edits writes inside the workspace freely and asks before leaving it.
var permissionOptions = map[agentprogram.PermissionLevel][]string{
	agentprogram.PermissionLevelAskEveryTime:      {"-s", "read-only", "-a", "on-request", configOption, reviewedByDeveloper},
	agentprogram.PermissionLevelApproveEdits:      {"-s", "workspace-write", "-a", "on-request", configOption, reviewedByDeveloper},
	agentprogram.PermissionLevelAuto:              {"--approve-for-me"},
	agentprogram.PermissionLevelApproveEverything: {"--dangerously-bypass-approvals-and-sandbox"},
}

// serverPermissions are the same levels as configuration, for an agent's own server: it is the server that runs the
// commands, and it takes no such options. Who reviews is always named, since the Developer's own configuration may.
var serverPermissions = map[agentprogram.PermissionLevel][]string{
	agentprogram.PermissionLevelAskEveryTime:      {`sandbox_mode="read-only"`, `approval_policy="on-request"`, reviewedByDeveloper},
	agentprogram.PermissionLevelApproveEdits:      {`sandbox_mode="workspace-write"`, `approval_policy="on-request"`, reviewedByDeveloper},
	agentprogram.PermissionLevelAuto:              {`sandbox_mode="workspace-write"`, `approval_policy="on-request"`, `approvals_reviewer="auto_review"`},
	agentprogram.PermissionLevelApproveEverything: {`sandbox_mode="danger-full-access"`, `approval_policy="never"`},
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Codex. Everything reaches Codex as configuration
// overrides for this run only ("-c key=value", the value read as TOML), so no file of the Developer's is touched; any
// such override also makes Codex run a private server instead of a shared one, so the overrides always apply.
type AgentProgramProxy struct {
	files orchestrator.IPrivateFileProxy
}

// bridgeToolTimeoutSeconds is how long Codex waits for an agent tool (60 s unless told): longer than the 5 minutes a
// worktree removal waits for the Developer.
const bridgeToolTimeoutSeconds = "330"

// SocketPath is where the private server of the Codex agent with the files folder listens.
func SocketPath(agentFilesFolder string) string {
	return filepath.Join(agentFilesFolder, "codex.sock")
}

// ServerAddress is how Codex is told to use the private server of the agent with the files folder.
func ServerAddress(agentFilesFolder string) string {
	return SocketScheme + SocketPath(agentFilesFolder)
}

// NewAgentProgramProxy creates the proxy; files writes the owner-only files of an agent.
func NewAgentProgramProxy(files orchestrator.IPrivateFileProxy) *AgentProgramProxy {
	return &AgentProgramProxy{files: files}
}

// Prepare frames the agent's options: the bridge (run "<cajex> mcp", passing the agent's token and the Cajex Home
// through from the environment, never on the command line), the session-reporting hook on SessionStart and turn-reminder
// hooks on UserPromptSubmit, Stop and Interrupt (allowed to run without Codex's hook review), with folder trust on the
// starting folder trusted, then the options, the level, the model (replacing any the options name) and either "-- <task>" on a
// fresh launch or "resume <framed> <session id>" on resume. Codex's dotted keys cannot quote a folder name, so the
// trusted folder is given as a whole "projects" table. An agent that can be woken runs below "<cajex> codex-host", which
// gives it a server of its own at the same level: through that one, and no other, it is reached from outside. Any other
// agent runs without a server.
func (p *AgentProgramProxy) Prepare(_ context.Context, dto orchestrator.ProgramLaunchDto) (orchestrator.ProgramLaunchAdditionsDto, error) {
	// toml writes a string as a TOML basic string: JSON's escapes (\" \\ \uXXXX) are TOML's too.
	toml := func(text string) string {
		var encoded bytes.Buffer
		encoder := json.NewEncoder(&encoded)
		encoder.SetEscapeHTML(false)
		// A string always encodes.
		_ = encoder.Encode(text)
		return strings.TrimSpace(encoded.String())
	}
	cajex := launch.CajexProgram(dto.CajexProgram)
	bridge := "mcp_servers." + orchestrator.BridgeName
	inboxCommand := "type=\"command\",command=" + toml(cajex.HookCommand(hookProtocol))
	inboxHook := "[{hooks=[{" + inboxCommand + "}]}]"
	sessionHook := "[{hooks=[{type=\"command\",command=" + toml(cajex.SessionHookCommand(hookProtocol)) + "}]}," +
		"{matcher=" + toml(newConversation) + ",hooks=[{" + inboxCommand + "}]}]"
	arguments := []string{
		configOption, bridge + ".command=" + toml(dto.CajexProgram),
		configOption, bridge + ".args=" + "[" + toml("mcp") + "]",
		configOption, bridge + ".env_vars=" + "[" + toml(agent.EnvironmentToken) + "," + toml(orchestrator.EnvironmentHome) + "]",
		configOption, bridge + ".tool_timeout_sec=" + bridgeToolTimeoutSeconds,
		configOption, "hooks.SessionStart=" + sessionHook,
		configOption, "hooks.UserPromptSubmit=" + inboxHook,
		configOption, "hooks.Stop=" + inboxHook,
		configOption, "hooks.Interrupt=[{hooks=[{" + inboxCommand + ",timeout=" + interruptHookSeconds + "}]}]",
		HookTrustOption,
	}
	if dto.TrustFolders {
		folder := dto.WorkingDirectory
		if resolved, err := filepath.EvalSymlinks(folder); err == nil {
			folder = resolved
		}
		arguments = append(arguments, configOption, "projects={"+toml(folder)+"={trust_level=\"trusted\"}}")
	}
	// The level, session and server are Cajex's to set: a server elsewhere would run commands outside the agent; a sandbox, an approval policy, an approval bypass, a resume/fork choice
	// or a profile that sets them, and a bare "--" that would make Cajex's options the task, give way to them.
	options := launch.Options(dto.Options).BeforeEndOfOptions()
	for len(options) > 0 && (options[0] == "resume" || options[0] == "fork") {
		options = options[1:]
	}
	options = options.
		Without("-s", "--sandbox", "-a", "--ask-for-approval", "-p", "--profile", "--remote", "--remote-auth-token-env").
		WithoutSwitches("--approve-for-me", "--not-so-yolo", "--dangerously-bypass-approvals-and-sandbox", "--yolo", "--full-auto", "--last", "--no-daemon").
		WithoutConfigOverrides("approval_policy", "approvals_reviewer", "default_permissions", "sandbox_mode", "sandbox_workspace_write", "profile", "profiles")
	if !dto.Wake {
		// On the server all Codex sessions of the user share, commands would run outside the agent. With a host it is the
		// host that says which server the agent uses.
		arguments = append([]string{PrivateOption}, arguments...)
	}
	if dto.Model != "" {
		options = options.Without("-m", "--model")
	}
	arguments = append(append(arguments, options...), permissionOptions[dto.PermissionLevel]...)
	if dto.Model != "" {
		arguments = append(arguments, "-m", dto.Model)
	}
	environment := map[string]string{ThreadIDVariable: ""}
	var host []string
	if dto.Wake {
		if socketPath := SocketPath(dto.AgentFilesFolder); len(socketPath) > uds.MaxSocketPathLength {
			return orchestrator.ProgramLaunchAdditionsDto{}, fmt.Errorf("the place of Codex's socket is too long for this system (at most %d characters): %s", uds.MaxSocketPathLength, socketPath)
		}
		// The host needs the agent's files folder for the socket and the log, and nothing else of Codex's makes it.
		if err := p.files.WriteFile(filepath.Join(dto.AgentFilesFolder, ServerLogFileName), nil); err != nil {
			return orchestrator.ProgramLaunchAdditionsDto{}, err
		}
		host = []string{dto.CajexProgram, HostCommand, "--socket", SocketPath(dto.AgentFilesFolder)}
		for _, setting := range serverPermissions[dto.PermissionLevel] {
			host = append(host, configOption, setting)
		}
	}
	if dto.Resume {
		arguments = append(append([]string{"resume"}, arguments...), dto.ProgramSessionID)
		return orchestrator.ProgramLaunchAdditionsDto{
			Arguments:        arguments,
			Environment:      environment,
			ProgramSessionID: dto.ProgramSessionID,
			Host:             host,
		}, nil
	}
	if dto.Task != "" {
		arguments = append(arguments, "--", dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments, Environment: environment, Host: host}, nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}
