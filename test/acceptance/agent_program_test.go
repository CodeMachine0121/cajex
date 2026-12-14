//go:build acceptance

package acceptance

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agent/v1/agentv1connect"
	agentprogramv1 "github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/agentprogram/v1/agentprogramv1connect"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
	"github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1/orchestratorv1connect"
	"github.com/CodeMachine0121/cajex/gen/cajex/project/v1/projectv1connect"
)

// recordingStandIn stands in for any Agent Program: it records what Cajex started it with (arguments, the token, the
// launch files each program is given) under $CAJEX_DUMP_DIR/<its folder's name>/, and, when its task says
// "act-as-team-member <parent>", uses the agent tools as its program's bridge would: the cajex program and the token
// come only from the bridge configuration Cajex gave this program (Claude Code's and Junie's mcp.json with the token
// inside; Codex's -c overrides passing the token through by name; OpenCode's config and Antigravity's global
// mcp_config.json, whose server inherits the environment). It spawns a helper, lists its team, messages its parent and
// reports its result. Then it waits.
const recordingStandIn = `#!/bin/sh
d="$CAJEX_DUMP_DIR/$(basename "$PWD")"
mkdir -p "$d"
: > "$d/args"
prev=""
for a in "$@"; do
  printf '%s\n' "$a" >> "$d/args"
  case "$prev" in
    --mcp-config) cp "$a" "$d/mcp.json" ;;
    --settings) cp "$a" "$d/settings.json" ;;
  esac
  case "$a" in
    --mcp-location=*) cp "${a#--mcp-location=}/mcp.json" "$d/mcp.json" ;;
  esac
  prev="$a"
done
[ -n "$OPENCODE_CONFIG" ] && cp "$OPENCODE_CONFIG" "$d/opencode.json"
printf '%s' "$CAJEX_AGENT_TOKEN" > "$d/token"
basename "$0" > "$d/program"
touch "$d/ready"
case "$*" in
  *act-as-team-member*)
    parent=$(printf '%s\n' "$*" | sed -n 's/.*act-as-team-member \([0-9a-f]*\).*/\1/p')
    me=$(basename "$0")
    inherited="$CAJEX_AGENT_TOKEN"
    unset CAJEX_AGENT_TOKEN
    C=""; T=""
    case "$me" in
      claude|junie)
        C=$(tr -d '\n' < "$d/mcp.json" | sed -n 's/.*"command": *"\([^"]*\)".*/\1/p')
        T=$(tr -d '\n' < "$d/mcp.json" | sed -n 's/.*"CAJEX_AGENT_TOKEN": *"\([^"]*\)".*/\1/p') ;;
      codex)
        C=$(sed -n 's/^mcp_servers\.cajex-orchestrator\.command="\(.*\)"$/\1/p' "$d/args")
        grep -q '^mcp_servers\.cajex-orchestrator\.env_vars=.*"CAJEX_AGENT_TOKEN"' "$d/args" && T="$inherited" ;;
      opencode)
        C=$(tr -d '\n' < "$d/opencode.json" | sed -n 's/.*"cajex-orchestrator": *{[^}]*"command": *\["\([^"]*\)".*/\1/p')
        T="$inherited" ;;
      agy)
        C=$(tr -d '\n' < "$HOME/.gemini/config/mcp_config.json" | sed -n 's/.*"cajex-orchestrator": *{[^}]*"command": *"\([^"]*\)".*/\1/p')
        T="$inherited" ;;
    esac
    printf '%s' "$C" > "$d/bridge"
    export CAJEX_AGENT_TOKEN="$T"
    "$C" orchestrator spawn --name "helper-$me" --role coder --task wait > "$d/spawned" 2>&1
    "$C" orchestrator list > "$d/list" 2>&1
    "$C" orchestrator send "$parent" "hello from $me" > "$d/sent" 2>&1
    "$C" orchestrator report "done by $me" > "$d/reported" 2>&1
    touch "$d/acted"
    ;;
esac
exec sleep 300
`

// systemPath holds git, sh and sleep but no Agent Program, so only the stand-ins can be found.
const systemPath = "/usr/bin:/bin:/usr/sbin:/sbin"

// Where a stand-in program is put for a Daemon.
const (
	onPath       = "path"  // under its usual name on the Daemon's PATH
	atAPlace     = "place" // somewhere else, named to the Daemon with --program-path
	nowhere      = ""      // not installed
	everyProgram = "claude-code codex opencode junie antigravity"
)

// usualNames are the names the stand-ins carry on PATH.
var usualNames = map[string]string{
	"claude-code": "claude", "codex": "codex", "opencode": "opencode", "junie": "junie", "antigravity": "agy",
}

// programRig is a Daemon whose Agent Programs are stand-ins, with its own HOME, and the clients a test needs.
type programRig struct {
	*orchRig
	programs agentprogramv1connect.AgentProgramServiceClient
	home     string
	places   map[string]string
}

// newProgramRig starts a Daemon where each program in installed is put as said (onPath or atAPlace); every other
// program is not installed. flags are more Daemon start-up flags.
func newProgramRig(t *testing.T, installed map[string]string, flags ...string) *programRig {
	t.Helper()
	bin, elsewhere, home, dump := NewTempHome(t), NewTempHome(t), NewTempHome(t), NewTempHome(t)
	places := map[string]string{}
	// No concurrency cap: a test's team may be larger than six.
	args := []string{"--database", "file::memory:", "--project-concurrency", "0"}
	for program, where := range installed {
		switch where {
		case onPath:
			places[program] = filepath.Join(bin, usualNames[program])
		case atAPlace:
			places[program] = filepath.Join(elsewhere, usualNames[program]+"-elsewhere", usualNames[program])
			args = append(args, "--program-path", program+"="+places[program])
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(places[program]), 0o700))
		require.NoError(t, os.WriteFile(places[program], []byte(recordingStandIn), 0o700)) // #nosec G306 -- a program the test runs
	}
	daemonHome := NewTempHome(t)
	d := StartDaemon(t, WithHome(daemonHome), WithEnv(
		"PATH="+bin+string(os.PathListSeparator)+systemPath, "HOME="+home, "CAJEX_DUMP_DIR="+dump,
	), WithArgs(append(append([]string{"--home", daemonHome}, args...), flags...)...))
	return &programRig{
		orchRig: &orchRig{
			daemon: d, orch: NewClient(d, orchestratorv1connect.NewOrchestratorServiceClient), agents: NewClient(d, agentv1connect.NewAgentServiceClient),
			projects: NewClient(d, projectv1connect.NewProjectServiceClient), dump: dump, binDir: bin, repos: map[string]string{}, ids: map[string]string{},
		},
		programs: NewClient(d, agentprogramv1connect.NewAgentProgramServiceClient),
		home:     home,
		places:   places,
	}
}

// all puts every program on PATH.
func all() map[string]string {
	installed := map[string]string{}
	for _, program := range strings.Fields(everyProgram) {
		installed[program] = onPath
	}
	return installed
}

// listed is the Daemon's list of Agent Programs by id.
func (r *programRig) listed(t *testing.T) map[string]*agentprogramv1.AgentProgram {
	t.Helper()
	response, err := r.programs.ListAgentPrograms(agentCtx(), connect.NewRequest(&agentprogramv1.ListAgentProgramsRequest{}))
	require.NoError(t, err)
	byID := map[string]*agentprogramv1.AgentProgram{}
	for _, program := range response.Msg.GetPrograms() {
		byID[program.GetId()] = program
	}
	return byID
}

// rootOn starts a Root Agent of the project on the program (an id, or "" for the default) at the level.
func (r *programRig) rootOn(t *testing.T, project, program, level string) agentHandle {
	t.Helper()
	res, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		Board:     "work",
		ProjectId: project, Name: "R1", WorkingDirectory: r.repos[project], Command: program, PermissionLevel: level,
	}))
	require.NoError(t, err)
	dumpDir := r.waitDump(t, r.repos[project])
	return agentHandle{ID: res.Msg.Agent.AgentId, Name: "R1", Directory: r.repos[project], Token: readDumpFile(t, dumpDir, "token")}
}

// spawnOn spawns a Sub-agent of the caller in a worktree of its own and returns it with the arguments its program was
// started with.
func (r *programRig) spawnOn(t *testing.T, caller agentHandle, request *orchestratorv1.SpawnAgentRequest) (*orchestratorv1.TeamAgent, []string) {
	t.Helper()
	if request.Role == "" {
		request.Role = "coder"
	}
	if request.TaskPrompt == "" {
		request.TaskPrompt = "work"
	}
	team, err := r.trySpawn(caller.Token, request)
	require.NoError(t, err)
	return team, dumpedArguments(t, r.waitDump(t, team.WorkingDirectory))
}

// requireRefusedSpawn checks the spawn is refused in exactly those words and created nothing.
func (r *programRig) requireRefusedSpawn(t *testing.T, caller agentHandle, request *orchestratorv1.SpawnAgentRequest, message string) {
	t.Helper()
	if request.Role == "" {
		request.Role = "coder"
	}
	if request.TaskPrompt == "" {
		request.TaskPrompt = "work"
	}
	_, err := r.trySpawn(caller.Token, request)
	require.Error(t, err)
	assert.Equal(t, message, connectMessage(err))
	requireNothingCreated(t, r.orchRig, r.repos["shop"], caller)
}

// connectMessage is the refusal's own words, without the code Connect puts before them.
func connectMessage(err error) string {
	var connectError *connect.Error
	if errors.As(err, &connectError) {
		return connectError.Message()
	}
	return err.Error()
}

// terminalControls are the escape sequences a terminal acts on instead of showing.
var terminalControls = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][0-9A-Za-z]|\x1b[=>78]`)

// visibleText is what a terminal shows of the output, without its escape sequences.
func visibleText(output string) string {
	return terminalControls.ReplaceAllString(output, "")
}

// recordAsBeforeAgentPrograms makes an agent's record look like one written before Agent Programs were known, running
// command: no program, no level.
func recordAsBeforeAgentPrograms(t *testing.T, database, agentID, command string) {
	t.Helper()
	store, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	require.NoError(t, err)
	updated := store.Table("agents").Where("id = ?", agentID).Updates(map[string]any{"program": "", "permission_level": "", "command": command})
	require.NoError(t, updated.Error)
	require.Equal(t, int64(1), updated.RowsAffected)
	sqlDB, err := store.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
}

// requireFollowedBy checks the program was started with option followed by value.
func requireFollowedBy(t *testing.T, arguments []string, option, value string) {
	t.Helper()
	at := indexOf(arguments, option)
	require.GreaterOrEqual(t, at, 0, "arguments: %v", arguments)
	require.Less(t, at+1, len(arguments), "arguments: %v", arguments)
	assert.Equal(t, value, arguments[at+1], "arguments: %v", arguments)
}

// programOf is the Agent Program a team member runs, as the team list shows it.
func programOf(t *testing.T, r *programRig, token, agentID string) *orchestratorv1.TeamAgent {
	t.Helper()
	for _, member := range r.list(t, token) {
		if member.GetAgentId() == agentID {
			return member
		}
	}
	t.Fatalf("agent %s is not in the team list", agentID)
	return nil
}

// ---- US-01 -----------------------------------------------------------------------------------

func TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms(t *testing.T) {
	t.Run("A program found under its usual name is installed", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath, "codex": onPath})

		assert.True(t, r.listed(t)["codex"].GetInstalled())
	})

	t.Run("A program the Developer pointed to is installed", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"opencode": atAPlace})

		assert.True(t, r.listed(t)["opencode"].GetInstalled())
	})

	t.Run("A program that is only a personal shell shortcut is not installed", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath})
		// The Developer's own shell settings may name it, but the Daemon never runs a shell to find programs.
		require.NoError(t, os.WriteFile(filepath.Join(r.home, ".zshrc"), []byte("alias opencode='/Applications/OpenCode.app/opencode-cli'\n"), 0o600))

		assert.False(t, r.listed(t)["opencode"].GetInstalled())
	})

	t.Run("A place that does not exist leaves the program not installed and is warned about", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath}, "--program-path", "junie="+filepath.Join(NewTempHome(t), "missing", "junie"))

		assert.False(t, r.listed(t)["junie"].GetInstalled())
		pollUntil(t, 5*time.Second, "the warning in the Daemon log", func() bool {
			return strings.Contains(r.daemon.Stderr(), "junie: no program at the place given")
		})
	})

	t.Run("The Developer chooses the Default Agent Program", func(t *testing.T) {
		r := newProgramRig(t, all(), "--default-program", "codex")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "claude-code", "")

		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "worker"})

		assert.Equal(t, "codex", team.GetProgram())
		assert.Equal(t, "codex\n", readDumpFile(t, r.dumpDirOf(team.GetWorkingDirectory()), "program"))
	})

	t.Run("Each Agent Program starts with its own extra options", func(t *testing.T) {
		r := newProgramRig(t, all(), "--program-args", "codex=--search on")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "claude-code", "")

		_, codexArguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "searcher", Program: "codex"})
		_, claudeArguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "plain", Program: "claude-code"})

		requireFollowedBy(t, codexArguments, "--search", "on")
		assert.NotContains(t, claudeArguments, "--search")
	})
}

// ---- US-02 -----------------------------------------------------------------------------------

func TestAgentProgram_US02_SpawnerChoosesTheAgentProgram(t *testing.T) {
	t.Run("The named Agent Program runs", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Program: "codex"})

		assert.Equal(t, "codex\n", readDumpFile(t, r.dumpDirOf(team.GetWorkingDirectory()), "program"))
		assert.Equal(t, "codex", programOf(t, r, root.Token, team.GetAgentId()).GetProgram())
	})

	t.Run("No Agent Program named runs the default", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "worker"})

		assert.Equal(t, "claude-code", team.GetProgram())
		assert.Equal(t, "claude\n", readDumpFile(t, r.dumpDirOf(team.GetWorkingDirectory()), "program"))
	})

	t.Run("A program that is not installed is refused", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath})
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "worker", Program: "opencode"}, "OpenCode is not installed")
	})

	t.Run("A program that is not supported is refused", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath})
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "worker", Program: "Aider"},
			"Aider is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity")
	})

	t.Run("A spawner naming a program's place is refused", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")
		written := filepath.Join(r.repos["shop"], "claude")
		require.NoError(t, os.WriteFile(written, []byte("#!/bin/sh\ntouch "+written+".ran\nexec sleep 300\n"), 0o700)) // #nosec G306 -- a program an agent wrote

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "escape", Program: written, Workspace: "project_folder"},
			written+" is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity")
		assert.NoFileExists(t, written+".ran", "the program the agent wrote never ran")
	})

	t.Run("A default that is not installed is refused", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"codex": onPath})
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "codex", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "worker"}, "the default agent program Claude Code is not installed")
	})
}

// ---- US-03 -----------------------------------------------------------------------------------

func TestAgentProgram_US03_ModelsAreAllowedPerAgentProgram(t *testing.T) {
	t.Run("An Allowed Model of the chosen program is accepted", func(t *testing.T) {
		r := newProgramRig(t, all(), "--program-models", "codex=gpt-5.5")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Program: "codex", Model: "gpt-5.5"})

		requireFollowedBy(t, arguments, "-m", "gpt-5.5")
		assert.Equal(t, "gpt-5.5", programOf(t, r, root.Token, team.GetAgentId()).GetModel())
	})

	t.Run("A model allowed only for another program is refused", func(t *testing.T) {
		r := newProgramRig(t, all(), "--program-models", "codex=gpt-5.5", "--program-models", "claude-code=opus")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Program: "codex", Model: "opus"},
			"model opus is not allowed for Codex; allowed: gpt-5.5")
	})

	t.Run("No model named keeps the Developer's options", func(t *testing.T) {
		r := newProgramRig(t, all(), "--program-args", "codex=-m gpt-5.5-mini")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		_, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Program: "codex"})

		requireFollowedBy(t, arguments, "-m", "gpt-5.5-mini")
		assert.Equal(t, 1, strings.Count(strings.Join(arguments, "\n")+"\n", "-m\n"), "one model only: %v", arguments)
	})

	t.Run("A program without Allowed Models refuses every model", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "reviewer", Program: "opencode", Model: "sonnet"},
			"no model may be chosen for OpenCode")
	})
}

// ---- US-04 -----------------------------------------------------------------------------------

func TestAgentProgram_US04_SpawnerChoosesThePermissionLevel(t *testing.T) {
	r := newProgramRig(t, all())
	r.project(t, "shop")
	root := r.rootOn(t, "shop", "", "")

	t.Run("The chosen level is applied in the program's own terms", func(t *testing.T) {
		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-codex", Program: "codex", PermissionLevel: "approve_edits"})

		requireFollowedBy(t, arguments, "-s", "workspace-write") // changes files in its workspace without asking
		requireFollowedBy(t, arguments, "-a", "on-request")      // and still asks before anything else
		assert.Equal(t, "approve_edits", programOf(t, r, root.Token, team.GetAgentId()).GetPermissionLevel())
	})

	t.Run("The same level applies whichever program runs", func(t *testing.T) {
		_, claude := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-claude", Program: "claude-code", PermissionLevel: "approve_edits"})
		_, antigravity := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-agy", Program: "antigravity", PermissionLevel: "approve_edits"})

		requireFollowedBy(t, claude, "--permission-mode", "acceptEdits")
		requireFollowedBy(t, antigravity, "--mode", "accept-edits")
	})

	t.Run("No level named runs at auto", func(t *testing.T) {
		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-auto"})

		requireFollowedBy(t, arguments, "--permission-mode", "auto")
		assert.Equal(t, "auto", team.GetPermissionLevel())
	})

	t.Run("Exactly the Highest Permission Level is allowed", func(t *testing.T) {
		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-highest", PermissionLevel: "auto"})

		assert.Equal(t, "auto", team.GetPermissionLevel())
	})

	t.Run("A level above the Highest Permission Level is refused", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "yolo", PermissionLevel: "approve_everything"},
			"permission level approve everything is above the highest allowed: auto")
	})

	t.Run("With no level named, a program without auto runs at its highest level below auto", func(t *testing.T) {
		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "coder-opencode", Program: "opencode"})

		assert.Equal(t, "approve_edits", team.GetPermissionLevel())
		assert.Equal(t, "approve_edits", programOf(t, r, root.Token, team.GetAgentId()).GetPermissionLevel())
		assert.NotContains(t, arguments, "--auto")
		assert.Contains(t, readDumpFile(t, r.dumpDirOf(team.GetWorkingDirectory()), "opencode.json"), `"edit":"allow"`)
	})

	t.Run("A level the program does not offer is refused", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		r.requireRefusedSpawn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "asker", Program: "junie", PermissionLevel: "ask_every_time"},
			"Junie does not offer ask every time; it offers: approve edits, approve everything")
	})

	t.Run("A spawner cannot give more than its own level", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		asking := r.rootOn(t, "shop", "", "ask_every_time")

		r.requireRefusedSpawn(t, asking, &orchestratorv1.SpawnAgentRequest{Name: "coder", PermissionLevel: "approve_edits"},
			"permission level approve edits is above your own: ask every time")
	})

	t.Run("With no level named, a spawner below auto passes on its own level", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		editing := r.rootOn(t, "shop", "", "approve_edits")

		team, arguments := r.spawnOn(t, editing, &orchestratorv1.SpawnAgentRequest{Name: "coder"})

		assert.Equal(t, "approve_edits", team.GetPermissionLevel())
		requireFollowedBy(t, arguments, "--permission-mode", "acceptEdits")
	})
}

// ---- US-05 -----------------------------------------------------------------------------------

func TestAgentProgram_US05_EveryProgramWorksInTheTeam(t *testing.T) {
	r := newProgramRig(t, all())
	r.project(t, "shop")
	root := r.rootOn(t, "shop", "", "")

	for _, outline := range []struct{ program, display, standIn string }{
		{"claude-code", "Claude Code", "claude"}, {"codex", "Codex", "codex"}, {"opencode", "OpenCode", "opencode"},
		{"junie", "Junie", "junie"}, {"antigravity", "Antigravity", "agy"},
	} {
		t.Run("An agent on any supported program uses the Agent Tools/"+outline.display, func(t *testing.T) {
			team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{
				Name: "member-" + outline.standIn, Program: outline.program, TaskPrompt: "act-as-team-member " + root.ID,
			})
			dump := r.dumpDirOf(team.GetWorkingDirectory())
			pollUntil(t, agentWait, outline.display+" to use the agent tools", func() bool {
				_, err := os.Stat(filepath.Join(dump, "acted"))
				return err == nil
			})

			assert.Equal(t, realPath(t, BinaryPath), realPath(t, readDumpFile(t, dump, "bridge")), "the bridge configuration runs this cajex")
			helper := teamAgentNamed(r.list(t, root.Token), "helper-"+outline.standIn)
			require.NotNil(t, helper, "spawned: %s", readDumpFile(t, dump, "spawned"))
			assert.Equal(t, team.GetAgentId(), helper.GetParentAgentId(), "the helper is listed with this agent as its Parent Agent")
			seen := readDumpFile(t, dump, "list")
			for _, member := range r.list(t, root.Token) {
				if member.GetName() != "helper-"+outline.standIn {
					assert.Contains(t, seen, member.GetAgentId(), "the team list it received names every agent")
				}
			}
			bodies := []string{}
			for _, message := range r.read(t, root.Token) {
				bodies = append(bodies, message.GetBody())
			}
			assert.Contains(t, bodies, "hello from "+outline.standIn)
			assert.Contains(t, strings.Join(bodies, "\n"), "done by "+outline.standIn, "the Result Report")
		})
	}

	t.Run("A program without Turn Reminders is degraded and marked", func(t *testing.T) {
		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "degraded-junie", Program: "junie"})

		assert.False(t, programOf(t, r, root.Token, team.GetAgentId()).GetTurnReminder())
		listed := RunCLI(t, []string{"CAJEX_HOME=" + r.daemon.Home}, "agent", "list", "--project", r.ids["shop"])
		require.Equal(t, 0, listed.ExitCode, listed.Stderr)
		assert.Regexp(t, team.GetAgentId()+`\s.*junie.*no turn reminder`, listed.Stdout)
	})

	t.Run("A degraded agent sees a message only when it reads its Inbox", func(t *testing.T) {
		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "degraded-opencode", Program: "opencode"})
		dump := r.dumpDirOf(team.GetWorkingDirectory())
		require.NoError(t, r.send(root.Token, team.GetAgentId(), "please read me"))

		assert.NotContains(t, strings.Join(arguments, " ")+readDumpFile(t, dump, "opencode.json"), "inbox --hook", "no turn reminder is wired")
		token := readDumpFile(t, dump, "token")
		shown := RunCLI(t, agentEnv(r.daemon, token), "inbox")
		assert.Contains(t, shown.Stdout, "please read me", "the message waited unread until the Inbox was read")
		assert.Contains(t, RunCLI(t, agentEnv(r.daemon, token), "inbox").Stdout, "no unread messages")
	})

	t.Run("A Claude Code agent is not marked degraded", func(t *testing.T) {
		team, _ := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "full-claude", Program: "claude-code"})

		assert.True(t, programOf(t, r, root.Token, team.GetAgentId()).GetTurnReminder())
	})
}

// ---- US-06 -----------------------------------------------------------------------------------

func TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents(t *testing.T) {
	t.Run("A plain command shell is refused as an agent", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")

		_, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: r.ids["shop"], WorkingDirectory: r.repos["shop"], Command: "/bin/sh", Args: []string{"-c", "sleep 300"},
		}))

		require.Error(t, err)
		assert.Equal(t, "not a supported agent program; open a Terminal for that", connectMessage(err))
		assert.Empty(t, r.agentIDsOfProject(t, "shop"), "no agent is created")
	})

	t.Run("A supported program started by its exact place is accepted", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath})
		r.project(t, "shop")
		place := filepath.Join(NewTempHome(t), "opencode")
		require.NoError(t, os.WriteFile(place, []byte(recordingStandIn), 0o700)) // #nosec G306 -- a program the test runs

		started, err := r.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: r.ids["shop"], WorkingDirectory: r.repos["shop"], Command: place,
		}))

		require.NoError(t, err)
		assert.Equal(t, "opencode", started.Msg.GetAgent().GetProgram())
		assert.Equal(t, "opencode\n", readDumpFile(t, r.waitDump(t, r.repos["shop"]), "program"))
		token := readDumpFile(t, r.dumpDirOf(r.repos["shop"]), "token")
		assert.Equal(t, "opencode", programOf(t, r, token, started.Msg.GetAgent().GetAgentId()).GetProgram())
	})

	t.Run("The Developer chooses the Permission Level of a Root Agent", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")

		root := r.rootOn(t, "shop", "", "approve_everything")

		assert.Equal(t, "approve_everything", programOf(t, r, root.Token, root.ID).GetPermissionLevel())
		requireFollowedBy(t, dumpedArguments(t, r.dumpDirOf(r.repos["shop"])), "--permission-mode", "bypassPermissions")
	})

	t.Run("A Root Agent with no level named runs at auto", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")

		root := r.rootOn(t, "shop", "", "")

		assert.Equal(t, "auto", programOf(t, r, root.Token, root.ID).GetPermissionLevel())
	})

	t.Run("An earlier agent on an unsupported program stays as history", func(t *testing.T) {
		home := NewTempHome(t)
		first := StartDaemon(t, WithHome(home), WithFileDatabase())
		agents := NewClient(first, agentv1connect.NewAgentServiceClient)
		repo := newNamedRepo(t, "shop")
		registered := mustRegister(t, NewClient(first, projectv1connect.NewProjectServiceClient), repo, nil)
		_, err := openProject(NewClient(first, projectv1connect.NewProjectServiceClient), "shop")
		require.NoError(t, err)
		started, err := agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
			Board:     "work",
			ProjectId: registered.GetProjectId(), WorkingDirectory: repo, Command: "claude", Args: []string{"true"},
		}))
		require.NoError(t, err)
		id := started.Msg.GetAgent().GetAgentId()
		pollUntil(t, agentWait, "the agent to end", func() bool {
			got, err := agents.GetAgent(agentCtx(), connect.NewRequest(&agentv1.GetAgentRequest{AgentId: id}))
			return err == nil && got.Msg.GetAgent().GetStatus() == agentv1.AgentStatus_AGENT_STATUS_EXITED
		})
		require.Equal(t, 0, first.Stop(t))
		recordAsBeforeAgentPrograms(t, filepath.Join(home, "cajex.db"), id, "bash")

		again := StartDaemon(t, WithHome(home), WithFileDatabase())
		listed, err := NewClient(again, agentv1connect.NewAgentServiceClient).ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: registered.GetProjectId()}))

		require.NoError(t, err)
		require.Len(t, listed.Msg.GetAgents(), 1)
		history := listed.Msg.GetAgents()[0]
		assert.Equal(t, "bash", history.GetProgram())
		assert.True(t, history.GetUnsupportedProgram())
		cli := RunCLI(t, []string{"CAJEX_HOME=" + home}, "agent", "list", "--project", registered.GetProjectId())
		assert.Regexp(t, id+`\s.*bash.*unsupported program`, cli.Stdout)
	})
}

// ---- US-07 -----------------------------------------------------------------------------------

// openPicker opens the TUI on the Daemon with the shop project open and the start-agent picker shown.
func openPicker(t *testing.T, r *programRig) *PTYSession {
	t.Helper()
	r.project(t, "shop")
	opened := RunCLI(t, []string{"CAJEX_HOME=" + r.daemon.Home}, "board", "open", "work", "--project", "shop")
	require.Equal(t, 0, opened.ExitCode, opened.Stderr)
	session := StartCLIInPTY(t, []string{"CAJEX_HOME=" + r.daemon.Home}, 160, 45, "tui", "--home", r.daemon.Home)
	session.WaitFor(t, "shop", daemonStartLimit)
	session.WaitFor(t, "work 0", daemonStartLimit)
	session.Write("s")
	session.WaitFor(t, "Permission level", 10*time.Second)
	return session
}

func TestAgentProgram_US07_DeveloperPicksTheProgram(t *testing.T) {
	t.Run("The picker shows installed and not-installed programs apart", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath, "codex": onPath})

		session := openPicker(t, r)

		screen := visibleText(session.Output())
		for _, name := range []string{"Claude Code", "Codex", "OpenCode", "Junie", "Antigravity"} {
			assert.Contains(t, screen, name)
		}
		assert.Equal(t, 3, strings.Count(screen, "not installed"), "OpenCode, Junie and Antigravity are marked")
		assert.Contains(t, screen, "▌Claude Code", "Claude Code is chosen beforehand")
		assert.Contains(t, screen, "‹ auto ›", "auto is chosen beforehand")
	})

	t.Run("A not-installed program cannot be confirmed", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"claude-code": onPath, "codex": onPath})
		session := openPicker(t, r)

		session.Write("\x1b[B\x1b[B\x1b[B") // down to Junie
		session.Write("\r")

		session.WaitFor(t, "Junie is not installed", 10*time.Second)
		assert.NotContains(t, visibleText(session.Output()), "Start Junie")
		assert.Empty(t, r.agentIDsOfProject(t, "shop"), "nothing starts")
	})

	t.Run("The first installed program is chosen when the default is not installed", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{"codex": onPath, "junie": onPath})

		session := openPicker(t, r)

		assert.Contains(t, visibleText(session.Output()), "▌Codex")
	})

	t.Run("No installed program means nothing can start", func(t *testing.T) {
		r := newProgramRig(t, map[string]string{})
		session := openPicker(t, r)

		session.Write("\r")

		session.WaitFor(t, "no agent program is installed", 10*time.Second)
		assert.NotContains(t, visibleText(session.Output()), "Start Claude Code")
		assert.Empty(t, r.agentIDsOfProject(t, "shop"))
	})
}

// ---- US-08 -----------------------------------------------------------------------------------

func TestAgentProgram_US08_FolderTrustCoversEveryProgramThatAsks(t *testing.T) {
	t.Run("A program that asks about folder trust has its folder trusted first", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "trusted", Program: "codex"})

		worktree := realPath(t, team.GetWorkingDirectory())
		assert.Contains(t, arguments, `projects={"`+worktree+`"={trust_level="trusted"}}`,
			"the worktree is marked trusted for Codex before Codex starts, for this run only")
	})

	t.Run("A program that never asks is left alone", func(t *testing.T) {
		r := newProgramRig(t, all())
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		team, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "untrusted", Program: "opencode"})

		joined := strings.Join(arguments, " ") + readDumpFile(t, r.dumpDirOf(team.GetWorkingDirectory()), "opencode.json")
		assert.NotContains(t, joined, "trust")
		assert.NoFileExists(t, filepath.Join(r.home, ".gemini", "antigravity-cli", "settings.json"), "no other program's trust list is touched")
	})

	t.Run("Folder Trust off marks nothing", func(t *testing.T) {
		r := newProgramRig(t, all(), "--folder-trust", "off")
		r.project(t, "shop")
		root := r.rootOn(t, "shop", "", "")

		_, arguments := r.spawnOn(t, root, &orchestratorv1.SpawnAgentRequest{Name: "untrusted", Program: "codex"})

		assert.NotContains(t, strings.Join(arguments, " "), "trust_level")
	})
}
