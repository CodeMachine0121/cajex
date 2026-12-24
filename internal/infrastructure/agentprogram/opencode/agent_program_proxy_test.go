package opencode

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/CodeMachine0121/cajex/internal/agentprogram"
	"github.com/CodeMachine0121/cajex/internal/infrastructure/filesystem"
	"github.com/CodeMachine0121/cajex/internal/orchestrator"
)

var openCodeSessionPattern = regexp.MustCompile(`^ses_[0-9A-Za-z]{26}$`)

func TestAgentProgramProxy_Prepare(t *testing.T) {
	bridge := `"$schema":"https://opencode.ai/config.json","mcp":{"cajex-orchestrator":{"type":"local","command":["/opt/cajex","mcp"]}},"plugins":[{"package":"<folder>/opencode-plugin","options":{"cajex":"/opt/cajex","session":"<session>","wake":true}}]`
	tests := []struct {
		name           string
		level          agentprogram.PermissionLevel
		options        []string
		model          string
		task           string
		expectedConfig string
		expectedBefore []string
		expectedAfter  []string
	}{
		{name: "Success: ask every time asks for everything", level: agentprogram.PermissionLevelAskEveryTime,
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask"}}`, expectedBefore: []string{"--keep", "--standalone"}},
		{name: "Success: approve edits allows edits and asks for the rest", level: agentprogram.PermissionLevelApproveEdits, model: "opencode/big", task: "review",
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask","edit":"allow"},"model":"opencode/big"}`,
			expectedBefore: []string{"--keep", "--standalone"}, expectedAfter: []string{"--prompt=review"}},
		{name: "Success: --auto, model and session flags in the options never override Cajex's values", level: agentprogram.PermissionLevelAskEveryTime,
			options: []string{"--auto", "-auto", "--keep", "-m", "other/model", "--model=x", "-model", "y",
				"--session", "old-1", "-session=old-2", "-s", "old-3", "-sattached", "--continue", "-continue", "-c", "--fork", "-fork", "--", "--auto"},
			model:          "opencode/big",
			expectedConfig: `{` + bridge + `,"permission":{"*":"ask"},"model":"opencode/big"}`, expectedBefore: []string{"--keep", "--standalone"}},
		{name: "Success: approve everything is --auto; a task that looks like an option stays the prompt", level: agentprogram.PermissionLevelApproveEverything, task: "--auto",
			expectedConfig: `{` + bridge + `}`, expectedBefore: []string{"--keep", "--auto", "--standalone"}, expectedAfter: []string{"--prompt=--auto"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			folder := filepath.Join(t.TempDir(), "a1")
			options := tt.options
			if options == nil {
				options = []string{"--keep"}
			}

			additions, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
				AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, Options: options,
				Model: tt.model, PermissionLevel: tt.level, Task: tt.task, TrustFolders: true, Wake: true,
			})

			require.NoError(t, err)
			assert.Regexp(t, openCodeSessionPattern, additions.ProgramSessionID)
			expected := append(append([]string{}, tt.expectedBefore...), "--session", additions.ProgramSessionID)
			expected = append(expected, tt.expectedAfter...)
			assert.Equal(t, expected, additions.Arguments)
			configPath := filepath.Join(folder, "opencode.json")
			assert.Equal(t, map[string]string{"OPENCODE_CONFIG": configPath}, additions.Environment)
			content, err := os.ReadFile(configPath) // #nosec G304 -- the test's own file
			require.NoError(t, err)
			expectedConfig := strings.NewReplacer("<folder>", folder, "<session>", additions.ProgramSessionID).Replace(tt.expectedConfig)
			assert.JSONEq(t, expectedConfig, string(content))
			assert.NotContains(t, string(content), "token-1", "the token reaches the bridge from the environment")
			pluginInfo, err := os.Stat(filepath.Join(folder, "opencode-plugin", "index.js"))
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), pluginInfo.Mode().Perm())
		})
	}
	t.Run("Success: resume continues the remembered session without repeating the first task", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		proxy := NewAgentProgramProxy(filesystem.NewPrivateFileProxy())

		additions, err := proxy.Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", Token: "token-1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder,
			Options: []string{"--keep", "--session", "other", "-c", "--fork"}, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
			Task: "initial task", ProgramSessionID: "ses_AbCdEf0123456789GhIjKlMnOp", Resume: true,
		})

		require.NoError(t, err)
		assert.Equal(t, "ses_AbCdEf0123456789GhIjKlMnOp", additions.ProgramSessionID)
		assert.Equal(t, []string{"--keep", "--standalone", "--session", "ses_AbCdEf0123456789GhIjKlMnOp"}, additions.Arguments)
	})
	t.Run("Fail: a launch file that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.WriteFile(folder, []byte("a file, not a folder"), 0o600))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
	t.Run("Fail: an opencode config that cannot be written fails the launch", func(t *testing.T) {
		folder := filepath.Join(t.TempDir(), "a1")
		require.NoError(t, os.MkdirAll(filepath.Join(folder, "opencode.json", "inside"), 0o700))

		_, err := NewAgentProgramProxy(filesystem.NewPrivateFileProxy()).Prepare(context.Background(), orchestrator.ProgramLaunchDto{
			AgentID: "a1", CajexProgram: "/opt/cajex", AgentFilesFolder: folder, PermissionLevel: agentprogram.PermissionLevelApproveEdits,
		})

		assert.Error(t, err)
	})
}

// pluginDriver plays OpenCode: it loads the plugin, tells it the events at once, logs what the plugin asks of it, and
// unloads it when the log holds every expected text as often as expected.
const pluginDriver = `
import plugin from "file://%s";
import { appendFileSync, readFileSync } from "node:fs";
const calls = "%s";
const log = (line) => appendFileSync(calls, line + "\n");
const rest = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const holds = ([text, times]) => readFileSync(calls, "utf8").split(text).length > times;
log("begin");
let opened = false;
let aborted = false;
let refusals = 0;
const context = {
  options: { cajex: "%s", session: "ses_root", wake: %t },
  event: {
    async *subscribe({ signal }) {
      signal.addEventListener("abort", () => (aborted = true));
      for (const [type, data] of %s) {
        yield { type, data };
      }
      await new Promise(() => {});
    },
  },
  session: {
    synthetic: async ({ sessionID, text }) => {
      if (sessionID === "ses_busy" && ++refusals <= 2) throw new Error("busy");
      if (!opened) throw new Error("no such session");
      log("synthetic " + sessionID + " " + text);
    },
    create: async ({ id }) => {
      if (id === "ses_lost") throw new Error("cannot be opened");
      opened = true;
      log("create " + id);
    },
  },
};
const unload = plugin.setup(context);
if (plugin.setup(context) !== undefined) log("a second plugin spoke for the agent");
for (const end = Date.now() + 20000; Date.now() < end && !%s.every(holds); ) await rest(10);
unload();
if (!aborted) log("still listening");
process.exit(0);
`

// TestPlugin runs the plugin in Node against a stand-in cajex that prints one nudge, and a text when a turn begins.
func TestPlugin(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	run := func(t *testing.T, wake bool, events, until string) []string {
		t.Helper()
		root := t.TempDir()
		calls, cajex := filepath.Join(root, "calls.log"), filepath.Join(root, "cajex.sh")
		wakeAfter := ""
		if strings.Contains(events, "ses_busy") {
			// The wake comes once the turn has begun.
			wakeAfter = "until grep -q execution.started '" + calls + "'; do sleep 0.02; done; "
		}
		script := "#!/bin/sh\ninput=$(cat)\necho \"$*|$input\" >> '" + calls + "'\n" +
			"case \"$*|$input\" in\n*--wait*) " + wakeAfter + "mkdir '" + root + "/woken' 2>/dev/null && echo nudge && exit; exec sleep 20 ;;\n*execution.started*) echo hello ;;\n*succeeded*ses_busy*) echo bye ;;\nesac\n"
		require.NoError(t, os.WriteFile(cajex, []byte(script), 0o700)) // #nosec G306 -- test executable
		require.NoError(t, os.WriteFile(filepath.Join(root, "index.js"), plugin, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"type":"module"}`), 0o600))
		driver := fmt.Sprintf(pluginDriver, filepath.Join(root, "index.js"), calls, cajex, wake, events, until)
		output, err := exec.Command(nodePath, "--input-type=module", "-e", driver).CombinedOutput() // #nosec G204 -- the test's own script
		require.NoError(t, err, string(output))
		recorded, err := os.ReadFile(calls) // #nosec G304 -- the test's own file
		require.NoError(t, err)
		return strings.Split(strings.TrimSpace(string(recorded)), "\n")[1:]
	}

	t.Run("the conversation and the agent's own turns are told in order, and what arrived goes into the turn", func(t *testing.T) {
		recorded := run(t, false, `[
			["session.created", { sessionID: "ses_child", parentID: "ses_root" }], ["session.execution.started", { sessionID: "ses_child" }],
			["session.renamed", { sessionID: "ses_root" }], ["server.connected", undefined], ["session.execution.started", { sessionID: "ses_root" }],
			["session.execution.succeeded", { sessionID: "ses_root" }], ["session.created", { sessionID: "ses_new" }], ["session.execution.interrupted", { sessionID: "ses_new" }]]`,
			`[["interrupted", 1]]`)

		assert.Equal(t, []string{
			`agent report-session --hook opencode|{"sessionID":"ses_root"}`,
			`inbox --hook opencode|{"type":"session.created","sessionID":"ses_root"}`,
			`inbox --hook opencode|{"type":"session.execution.started","sessionID":"ses_root"}`,
			`create ses_root`, `synthetic ses_root hello`,
			`inbox --hook opencode|{"type":"session.execution.succeeded","sessionID":"ses_root"}`,
			`agent report-session --hook opencode|{"sessionID":"ses_new"}`,
			`inbox --hook opencode|{"type":"session.execution.interrupted","sessionID":"ses_new"}`,
		}, recorded)
	})
	t.Run("a waiting command that ends with a text begins a turn with it, also before the first message, and another one waits", func(t *testing.T) {
		recorded := run(t, true, `[]`, `[["synthetic ses_root nudge", 1], ["--wait", 2]]`)

		assert.Contains(t, recorded, "create ses_root")
		assert.Contains(t, recorded, "synthetic ses_root nudge")
		waiting := slices.DeleteFunc(recorded, func(line string) bool { return line != `inbox --wait --hook opencode|{}` })
		assert.Len(t, waiting, 2)
	})
	given := func(recorded []string) []string {
		return slices.DeleteFunc(recorded, func(line string) bool { return !strings.HasPrefix(line, "synthetic") })
	}
	t.Run("a text the conversation refused is given at the next moment, before what is newer, and once", func(t *testing.T) {
		recorded := run(t, false, `[["session.execution.started", { sessionID: "ses_busy" }], ["session.execution.succeeded", { sessionID: "ses_busy" }]]`, `[["synthetic ses_busy bye", 1]]`)

		assert.Equal(t, []string{"synthetic ses_busy hello", "synthetic ses_busy bye"}, given(recorded))
	})
	t.Run("without a next moment it is given by itself", func(t *testing.T) {
		recorded := run(t, false, `[["session.execution.started", { sessionID: "ses_busy" }]]`, `[["synthetic ses_busy hello", 1]]`)

		assert.Equal(t, []string{"synthetic ses_busy hello"}, given(recorded))
	})
	t.Run("a wake gives it before the nudge", func(t *testing.T) {
		recorded := run(t, true, `[["session.execution.started", { sessionID: "ses_busy" }]]`, `[["synthetic ses_busy hello", 1], ["--wait", 2]]`)

		assert.Equal(t, "synthetic ses_busy hello", given(recorded)[0])
	})
	t.Run("a text that cannot be given to the conversation keeps nothing later from being told", func(t *testing.T) {
		recorded := run(t, false, `[["session.execution.started", { sessionID: "ses_lost" }], ["session.execution.succeeded", { sessionID: "ses_lost" }]]`, `[["succeeded", 1]]`)

		assert.Contains(t, recorded, `inbox --hook opencode|{"type":"session.execution.succeeded","sessionID":"ses_lost"}`)
	})
}
