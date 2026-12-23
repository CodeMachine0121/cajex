// Package codex is Codex's Agent Program proxy. It is the only code that knows Codex's flags and configuration keys.
package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/agent"
	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/agentprogram/launch"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

const (
	configOption = "-c"
	// hookProtocol names Codex's hook protocol to "cajex inbox --hook".
	hookProtocol = "codex"
	// threadIDVariable is cleared from every Codex agent's environment so an outer Codex thread inherited from the
	// Daemon never hides the agent's own session reports.
	threadIDVariable = "CODEX_THREAD_ID"
)

// permissionOptions maps each Permission Level to Codex's sandbox and approval options. Ask every time reads freely
// and asks before anything else; approve edits writes inside the workspace freely and asks before leaving it.
var permissionOptions = map[agentprogram.PermissionLevel][]string{
	agentprogram.PermissionLevelAskEveryTime:      {"-s", "read-only", "-a", "on-request"},
	agentprogram.PermissionLevelApproveEdits:      {"-s", "workspace-write", "-a", "on-request"},
	agentprogram.PermissionLevelAuto:              {"--approve-for-me"},
	agentprogram.PermissionLevelApproveEverything: {"--dangerously-bypass-approvals-and-sandbox"},
}

// AgentProgramProxy implements orchestrator.IAgentProgramProxy for Codex. Everything reaches Codex as configuration
// overrides for this run only ("-c key=value", the value read as TOML), so no file of the Developer's is touched; any
// such override also makes Codex run a private server instead of a shared one, so the overrides always apply.
type AgentProgramProxy struct{}

// bridgeToolTimeoutSeconds is how long Codex waits for an agent tool (60 s unless told): longer than the 5 minutes a
// worktree removal waits for the Developer.
const bridgeToolTimeoutSeconds = "330"

// NewAgentProgramProxy creates the proxy.
func NewAgentProgramProxy() *AgentProgramProxy {
	return &AgentProgramProxy{}
}

// Prepare frames the agent's options: the bridge (run "<cajex> mcp", passing the agent's token and the Cajex Home
// through from the environment, never on the command line), the session-reporting hook on SessionStart and turn-reminder
// hooks on UserPromptSubmit and Stop (allowed to run without Codex's hook review), with folder trust on the starting
// folder trusted, then the options, the level, the model (replacing any the options name) and either "-- <task>" on a
// fresh launch or "resume <framed> <session id>" on resume. Codex's dotted keys cannot quote a folder name, so the
// trusted folder is given as a whole "projects" table.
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
	inboxHook := "[{hooks=[{type=\"command\",command=" +
		toml(cajex.HookCommand(hookProtocol)) + "}]}]"
	sessionHook := "[{hooks=[{type=\"command\",command=" +
		toml(cajex.SessionHookCommand(hookProtocol)) + "}]}]"
	arguments := []string{
		configOption, bridge + ".command=" + toml(dto.CajexProgram),
		configOption, bridge + ".args=" + "[" + toml("mcp") + "]",
		configOption, bridge + ".env_vars=" + "[" + toml(agent.EnvironmentToken) + "," + toml(orchestrator.EnvironmentHome) + "]",
		configOption, bridge + ".tool_timeout_sec=" + bridgeToolTimeoutSeconds,
		configOption, "hooks.SessionStart=" + sessionHook,
		configOption, "hooks.UserPromptSubmit=" + inboxHook,
		configOption, "hooks.Stop=" + inboxHook,
		"--dangerously-bypass-hook-trust",
	}
	if dto.TrustFolders {
		folder := dto.WorkingDirectory
		if resolved, err := filepath.EvalSymlinks(folder); err == nil {
			folder = resolved
		}
		arguments = append(arguments, configOption, "projects={"+toml(folder)+"={trust_level=\"trusted\"}}")
	}
	// The level and session are Cajex's to set: a sandbox, an approval policy, an approval bypass, a resume/fork choice
	// or a profile that sets them, and a bare "--" that would make Cajex's options the task, give way to them.
	options := launch.Options(dto.Options).BeforeEndOfOptions()
	for len(options) > 0 && (options[0] == "resume" || options[0] == "fork") {
		options = options[1:]
	}
	options = options.
		Without("-s", "--sandbox", "-a", "--ask-for-approval", "-p", "--profile").
		WithoutSwitches("--approve-for-me", "--not-so-yolo", "--dangerously-bypass-approvals-and-sandbox", "--yolo", "--full-auto", "--last").
		WithoutConfigOverrides("approval_policy", "sandbox_mode", "sandbox_workspace_write", "profile", "profiles")
	if dto.Model != "" {
		options = options.Without("-m", "--model")
	}
	arguments = append(append(arguments, options...), permissionOptions[dto.PermissionLevel]...)
	if dto.Model != "" {
		arguments = append(arguments, "-m", dto.Model)
	}
	environment := map[string]string{threadIDVariable: ""}
	if dto.Resume {
		arguments = append(append([]string{"resume"}, arguments...), dto.ProgramSessionID)
		return orchestrator.ProgramLaunchAdditionsDto{
			Arguments:        arguments,
			Environment:      environment,
			ProgramSessionID: dto.ProgramSessionID,
		}, nil
	}
	if dto.Task != "" {
		arguments = append(arguments, "--", dto.Task)
	}
	return orchestrator.ProgramLaunchAdditionsDto{Arguments: arguments, Environment: environment}, nil
}

// Release has nothing to undo: everything the program was given lives in the agent's own files folder or its
// arguments.
func (p *AgentProgramProxy) Release(context.Context, orchestrator.ProgramLaunchDto) error {
	return nil
}
