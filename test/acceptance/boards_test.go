//go:build acceptance

package acceptance

// Acceptance tests of Boards (.sdd/2026-12-14-boards/PRD.md, US-01 .. US-09), one subtest per Gherkin scenario.
//
// Driven only through the public entry points named in ARCH.md: AgentService (ListBoards, OpenBoard, CloseBoard,
// StartAgent.board, Agent.board_name), OrchestratorService (SpawnAgent.board, TeamAgent.board) with an Agent Token,
// the MCP bridge, the CLI (run by the Developer, or by an agent's own program), and the window (tui.New run by a
// tea.Program, as workspace_test.go does). The Daemon is real; agents are fake programs.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/glebarez/sqlite"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	agentv1 "github.com/CodeMachine0121/cajex/gen/cajex/agent/v1"
	orchestratorv1 "github.com/CodeMachine0121/cajex/gen/cajex/orchestrator/v1"
)

const (
	bdOutsideReach   = "this action is for the Developer only, or for an agent on itself and the agents it started"
	bdDeveloperOnly  = "this action is for the Developer only"
	bdNotAFolderName = `board name must be usable as a folder name (no /, \, . or ..)`
	bdNameBlank      = "board name must not be blank"
	bdNameTaken      = "board name already taken"
	bdBoardRequired  = "name a board for the agent (open one first)"
	bdNotFound       = "board not found"
	bdClosed         = "board is closed"

	// bdLobby is the Board a Root Agent goes on when a scenario names none (PRD §3 preamble).
	bdLobby = "lobby"
)

// ---- rigs ---------------------------------------------------------------------------------------

// bdRunnerConfig is a Daemon whose agents are command runners (authzRunnerScript): a test can make an agent's own
// program run a cajex command, so the Daemon sees that agent as the caller.
func bdRunnerConfig(t *testing.T, flags ...string) *guardConfig {
	t.Helper()
	config := newGuardConfig(flags...)
	config.binDir = NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(config.binDir, "claude"), []byte(authzRunnerScript), 0o755))
	config.dump = NewTempHome(t)
	config.home = NewTempHome(t)
	config.env = []string{"SHELL=/bin/sh"}
	return config
}

func bdRunnerRig(t *testing.T, flags ...string) *guardRig {
	t.Helper()
	return bdRunnerConfig(t, flags...).start(t)
}

// bdWsConfig is the Daemon of newWsRig, configurable (file database, restarts).
func bdWsConfig(t *testing.T, flags ...string) *guardConfig {
	t.Helper()
	config := newGuardConfig(flags...)
	config.binDir = NewTempHome(t)
	require.NoError(t, os.WriteFile(filepath.Join(config.binDir, "claude"), []byte(wsClaudeScript), 0o755))
	config.dump = NewTempHome(t)
	config.home = NewTempHome(t)
	return config
}

// ---- helpers: Boards and agents -------------------------------------------------------------------

func (g *guardRig) bdListBoards(t *testing.T, project string) []*agentv1.Board {
	t.Helper()
	res, err := g.agents.ListBoards(agentCtx(), connect.NewRequest(&agentv1.ListBoardsRequest{ProjectId: project}))
	require.NoError(t, err)
	return res.Msg.GetBoards()
}

// bdBoards is the names of the open Boards of the project (id or name), in order.
func (g *guardRig) bdBoards(t *testing.T, project string) []string {
	t.Helper()
	names := []string{}
	for _, board := range g.bdListBoards(t, project) {
		names = append(names, board.GetName())
	}
	return names
}

func (g *guardRig) bdTryOpen(project, name string) error {
	_, err := g.agents.OpenBoard(agentCtx(), connect.NewRequest(&agentv1.OpenBoardRequest{ProjectId: project, Name: name}))
	return err
}

func (g *guardRig) bdOpen(t *testing.T, project, name string) {
	t.Helper()
	require.NoError(t, g.bdTryOpen(project, name))
}

func (g *guardRig) bdTryClose(project, name string) (*agentv1.CloseBoardResponse, error) {
	res, err := g.agents.CloseBoard(agentCtx(), connect.NewRequest(&agentv1.CloseBoardRequest{ProjectId: project, Name: name}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// bdBoardOf is the name of the Board the agent is on.
func (g *guardRig) bdBoardOf(t *testing.T, agentID string) string {
	t.Helper()
	return g.get(t, agentID).GetBoardName()
}

// bdRoot starts a Root Agent of the project as the Developer, naming the Board (empty: "lobby"), and reads its Agent
// Token. The first one runs in the project's folder (its Sub-agents' worktrees mirror that place); later ones run in a
// folder of their own inside it, so that every fake program keeps a record of its own.
func (g *guardRig) bdRoot(t *testing.T, project, name, board string) agentHandle {
	t.Helper()
	dir := g.repos[project]
	if _, err := os.Stat(filepath.Join(g.dumpDirOf(dir), "ready")); err == nil {
		dir = filepath.Join(dir, strings.ToLower(name)+"-desk")
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}
	if board == "" {
		board = bdLobby
	}
	res, err := g.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
		ProjectId: g.ids[project], Name: name, WorkingDirectory: dir, Board: board,
	}))
	require.NoError(t, err)
	dumpDir := g.waitDump(t, dir)
	return agentHandle{ID: res.Msg.GetAgent().GetAgentId(), Name: name, Directory: dir, Token: readDumpFile(t, dumpDir, "token")}
}

// bdShAgent starts, as the Developer, a Root Agent on the Board running a shell script.
func (g *guardRig) bdShAgent(t *testing.T, project, name, board, script string) *agentv1.Agent {
	t.Helper()
	dir := filepath.Join(g.repos[project], strings.ToLower(name)+"-desk")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	req := shRequest(dir, g.ids[project], script)
	req.Name = name
	req.Board = board
	return g.rig.start(t, req)
}

func (g *guardRig) bdTrySpawn(caller agentHandle, name, board string) (*orchestratorv1.TeamAgent, error) {
	return g.trySpawn(caller.Token, &orchestratorv1.SpawnAgentRequest{Name: name, Role: "coder", TaskPrompt: "work", Board: board})
}

// bdSpawn spawns a Sub-agent of caller in a worktree of its own, naming the Board (empty: none), and waits until it
// has started.
func (g *guardRig) bdSpawn(t *testing.T, caller agentHandle, name, board string) (agentHandle, *orchestratorv1.TeamAgent) {
	t.Helper()
	team, err := g.bdTrySpawn(caller, name, board)
	require.NoError(t, err)
	dumpDir := g.waitDump(t, team.GetWorkingDirectory())
	return agentHandle{ID: team.GetAgentId(), Name: name, Directory: team.GetWorkingDirectory(), Token: readDumpFile(t, dumpDir, "token")}, team
}

func (g *guardRig) bdCount(t *testing.T, project string) int {
	t.Helper()
	return len(g.agentsOf(t, project))
}

// bdLegacyAgent names the agent table for the record-store migrator (it needs a model, not a bare table name).
type bdLegacyAgent struct{ ID string }

func (bdLegacyAgent) TableName() string { return "agents" }

// bdLegacy makes the record store look as it did before Boards existed: no Board table, no Board on any agent — the
// same as an agent started on the former Main Board.
func bdLegacy(t *testing.T, database string) {
	t.Helper()
	store, err := gorm.Open(sqlite.Open(database), &gorm.Config{})
	require.NoError(t, err)
	migrator := store.Migrator()
	if migrator.HasTable("boards") {
		require.NoError(t, migrator.DropTable("boards"))
	}
	for _, index := range []string{"idx_agents_board_id"} {
		if migrator.HasIndex("agents", index) {
			require.NoError(t, migrator.DropIndex("agents", index))
		}
	}
	if migrator.HasColumn("agents", "board_id") {
		require.NoError(t, migrator.DropColumn(&bdLegacyAgent{}, "board_id"))
	}
	sqlDB, err := store.DB()
	require.NoError(t, err)
	require.NoError(t, sqlDB.Close())
}

// bdToolText is the text a tool answered with.
func bdToolText(res *mcp.CallToolResult) string {
	parts := []string{}
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func bdCLI(t *testing.T, g *guardRig, args ...string) CLIResult {
	t.Helper()
	return RunCLI(t, developerEnv(g.daemon), args...)
}

// bdLineWith is the first line of output holding every part, or "".
func bdLineWith(output string, parts ...string) string {
	for _, line := range strings.Split(output, "\n") {
		if hasAll(line, parts...) {
			return line
		}
	}
	return ""
}

func bdLineIndex(output, part string) int {
	for i, line := range strings.Split(output, "\n") {
		if strings.Contains(line, part) {
			return i
		}
	}
	return -1
}

// ---- helpers: the window -------------------------------------------------------------------------

// boardTabs is the row of Board tabs (line 1, right under the top bar), whitespace collapsed.
func (w *window) boardTabs() string { return normalise(w.lines()[1]) }

func (w *window) waitBoardTabs(pattern string) {
	w.t.Helper()
	re := regexp.MustCompile(pattern)
	w.waitFor(fmt.Sprintf("the board tabs to match /%s/", pattern), func() bool { return re.MatchString(w.boardTabs()) })
}

func (w *window) waitBoardTabsWithout(name string) {
	w.t.Helper()
	re := regexp.MustCompile(`(^|\s)` + regexp.QuoteMeta(name) + `(\s|$)`)
	w.waitFor(fmt.Sprintf("the board tabs to lose %q", name), func() bool { return !re.MatchString(w.boardTabs()) })
}

// tabForeground is the foreground colour of the tab called name.
func (w *window) tabForeground(name string) string {
	foreground, _, _ := w.colourOf(1, name)
	return foreground
}

// clickTab clicks (SGR mouse, left button) the tab called name.
func (w *window) clickTab(name string) {
	w.t.Helper()
	line := w.lines()[1]
	index := strings.Index(line, name)
	if index < 0 {
		w.t.Fatalf("no tab %q in %q", name, line)
	}
	x := utf8.RuneCountInString(line[:index]) + 1
	w.raw(fmt.Sprintf("\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, 2, x, 2))
}

// palette opens the Command Palette, types query and chooses the entry called entry.
func (w *window) palette(query, entry string) {
	w.t.Helper()
	w.ctrlK()
	w.typeText(query)
	w.waitShows(entry)
	w.enter()
}

func (w *window) goToBoard(name string) {
	w.t.Helper()
	w.palette(name, "Go to board: "+name)
}

func (w *window) quitAndWait() {
	w.t.Helper()
	w.prog.Quit()
	select {
	case <-w.done:
	case <-time.After(10 * time.Second):
		w.t.Fatalf("the window did not end")
	}
}

// ---- US-01 Every agent is on exactly one Board ------------------------------------------------------

func TestBoards_US01_EveryAgentIsOnOneBoard(t *testing.T) {
	t.Run("A Project starts with no Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")

		assert.Empty(t, g.bdBoards(t, "shop"))
		listed := bdCLI(t, g, "board", "list", "--project", "shop")
		require.Equal(t, 0, listed.ExitCode, listed.Stderr)
		assert.Empty(t, strings.TrimSpace(listed.Stdout))
	})

	t.Run("Agents started on the former Main Board are on no Board", func(t *testing.T) {
		config := bdRunnerConfig(t)
		config.fileDB = true
		first := config.start(t)
		first.project(t, "shop")
		lead := first.bdRoot(t, "shop", "api-lead", "")
		require.Equal(t, 0, first.daemon.Stop(t))
		bdLegacy(t, filepath.Join(config.home, "cajex.db"))

		g := config.start(t)
		_, _ = openProject(g.projects, "shop")

		listed, err := g.agents.ListAgents(agentCtx(), connect.NewRequest(&agentv1.ListAgentsRequest{ProjectId: "shop"}))
		require.NoError(t, err)
		require.Len(t, listed.Msg.GetAgents(), 1)
		assert.Equal(t, lead.ID, listed.Msg.GetAgents()[0].GetAgentId())
		assert.Empty(t, listed.Msg.GetAgents()[0].GetBoardName(), "api-lead is on no Board")
		assert.False(t, listed.Msg.GetAgents()[0].GetResumable(), "api-lead is not offered for resuming")
		assert.Empty(t, g.bdBoards(t, "shop"))
		resumed, err := g.agents.ResumeProject(agentCtx(), connect.NewRequest(&agentv1.ResumeProjectRequest{Project: "shop"}))
		require.NoError(t, err)
		assert.Empty(t, resumed.Msg.GetAgents(), "api-lead is neither resumed nor reported")
	})

	t.Run("A Root Agent must name a Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")

		for _, board := range []string{"", "   "} {
			_, err := g.agents.StartAgent(agentCtx(), connect.NewRequest(&agentv1.StartAgentRequest{
				ProjectId: g.ids["shop"], Name: "solo", WorkingDirectory: g.repos["shop"], Board: board,
			}))

			requireRefused(t, err, connect.CodeInvalidArgument, bdBoardRequired)
		}
		assert.Zero(t, g.bdCount(t, "shop"), "no agent is created")
		assert.Empty(t, g.bdBoards(t, "shop"), "no Board is created")
	})

	t.Run("The command line asks for the Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")

		result := bdCLI(t, g, "agent", "start", "--project", g.ids["shop"], "--dir", g.repos["shop"], "--name", "solo", "--", "claude", "sleep", "300")

		assert.Equal(t, 2, result.ExitCode)
		assert.Contains(t, result.Stderr, "--project, --directory and --board are required")
		assert.Zero(t, g.bdCount(t, "shop"))
	})

	t.Run("Boards belong to one Project", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.project(t, "blog")
		g.bdOpen(t, "blog", "search")

		boards := g.bdBoards(t, "shop")

		assert.NotContains(t, boards, "search")
		assert.Empty(t, boards)
	})
}

// ---- US-02 An agent starts its teammates on a Board -------------------------------------------------

func TestBoards_US02_AgentStartsTeammatesOnABoard(t *testing.T) {
	t.Run("Naming a Board that does not exist opens it", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		session := connectToBridge(t, g.daemon, concierge.Token)

		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "cajex_spawn_agent",
			Arguments: map[string]string{"name": "boards-lead", "role": "architect", "task_prompt": "lead", "board": "boards"}})
		require.NoError(t, err)
		require.False(t, res.IsError, "cajex_spawn_agent failed: %s", bdToolText(res))
		var spawned struct {
			AgentID string `json:"agent_id"`
		}
		encoded, err := json.Marshal(res.StructuredContent)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(encoded, &spawned))

		require.NotEmpty(t, spawned.AgentID)
		assert.Equal(t, []string{bdLobby, "boards"}, g.bdBoards(t, "shop"), "boards is opened after lobby")
		assert.Equal(t, "boards", g.bdBoardOf(t, spawned.AgentID))
	})

	t.Run("A teammate started without a Board joins the starter's Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")

		imple, team := g.bdSpawn(t, lead, "boards-imple", "")

		assert.Equal(t, "boards", g.bdBoardOf(t, imple.ID))
		assert.Equal(t, "boards", team.GetBoard())
	})

	t.Run("Naming an existing Board joins it, whatever the letter case", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "boards")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		mate, _ := g.bdSpawn(t, concierge, "mate", "  BOARDS ")

		assert.Equal(t, "boards", g.bdBoardOf(t, mate.ID))
		assert.Equal(t, []string{"boards", bdLobby}, g.bdBoards(t, "shop"), "still exactly one Board called boards")
	})

	t.Run(`"main" is an ordinary Board name`, func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")

		mate, _ := g.bdSpawn(t, lead, "mate", "main")

		assert.Equal(t, "main", g.bdBoardOf(t, mate.ID))
		assert.Equal(t, []string{bdLobby, "boards", "main"}, g.bdBoards(t, "shop"))
	})

	t.Run("A queued teammate is already on its Board", func(t *testing.T) {
		g := bdRunnerRig(t, "--project-concurrency", "1")
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		team, err := g.bdTrySpawn(concierge, "searcher", "search")

		require.NoError(t, err)
		assert.Equal(t, "queued", team.GetStatus(), "the teammate waits in the Spawn Queue")
		assert.Equal(t, "search", team.GetBoard())
		queued := g.get(t, team.GetAgentId())
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_QUEUED, queued.GetStatus())
		assert.Equal(t, "search", queued.GetBoardName())
	})

	t.Run("A Board name that cannot be used is refused", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		for _, name := range []string{"a/b", `a\b`, ".", ".."} {
			t.Run(name, func(t *testing.T) {
				_, err := g.bdTrySpawn(concierge, "mate", name)

				refusedWith(t, err, bdNotAFolderName)
				assert.Equal(t, 1, g.bdCount(t, "shop"), "no agent is created")
				assert.Equal(t, []string{bdLobby}, g.bdBoards(t, "shop"), "no Board is created")
			})
		}
	})

	t.Run("A blank Board name means the starter's Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")

		mate, _ := g.bdSpawn(t, lead, "mate", "   ")

		assert.Equal(t, "boards", g.bdBoardOf(t, mate.ID))
	})

	t.Run("Every agent can see each agent's Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")
		other, _ := g.bdSpawn(t, concierge, "other", "")

		var shown *orchestratorv1.TeamAgent
		for _, a := range g.list(t, other.Token) {
			if a.GetAgentId() == lead.ID {
				shown = a
			}
		}
		require.NotNil(t, shown, "boards-lead is listed")
		assert.Equal(t, "boards", shown.GetBoard())

		type agentList struct {
			Agents []struct {
				AgentID string `json:"agent_id"`
				Board   string `json:"board"`
			} `json:"agents"`
		}
		listed := callTool[agentList](t, connectToBridge(t, g.daemon, other.Token), "cajex_list_agents", map[string]string{})
		boards := map[string]string{}
		for _, a := range listed.Agents {
			boards[a.AgentID] = a.Board
		}
		assert.Equal(t, "boards", boards[lead.ID], "cajex_list_agents shows boards-lead on boards")
	})
}

// ---- US-03 The Developer opens Boards and starts agents on them ---------------------------------------

func TestBoards_US03_DeveloperOpensBoards(t *testing.T) {
	t.Run("The Developer opens a Board from the command line", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", bdLobby)

		result := bdCLI(t, g, "board", "open", "release", "--project", "shop")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.Equal(t, []string{bdLobby, "release"}, g.bdBoards(t, "shop"))
		listed := bdCLI(t, g, "board", "list", "--project", "shop")
		require.Equal(t, 0, listed.ExitCode, listed.Stderr)
		lobbyAt, releaseAt := bdLineIndex(listed.Stdout, bdLobby), bdLineIndex(listed.Stdout, "release")
		require.GreaterOrEqual(t, lobbyAt, 0, listed.Stdout)
		assert.Greater(t, releaseAt, lobbyAt, "lobby, then release:\n%s", listed.Stdout)
	})

	t.Run("Opening a Board whose name is taken is refused", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")

		err := g.bdTryOpen("shop", "Release")

		requireRefused(t, err, connect.CodeAlreadyExists, bdNameTaken)
		assert.Equal(t, []string{"release"}, g.bdBoards(t, "shop"))
		cli := bdCLI(t, g, "board", "open", "Release", "--project", "shop")
		assert.NotEqual(t, 0, cli.ExitCode)
		assert.Contains(t, cli.Stderr, bdNameTaken)
	})

	t.Run("Opening a Board with a blank name is refused", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")

		err := g.bdTryOpen("shop", "  ")

		requireRefused(t, err, connect.CodeInvalidArgument, bdNameBlank)
		assert.Empty(t, g.bdBoards(t, "shop"))
	})

	t.Run("The Developer starts an agent on a Board from the command line", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")

		result := bdCLI(t, g, "agent", "start", "--project", "shop", "--dir", g.repos["shop"], "--name", "rel", "--board", "release", "--", "claude", "sleep", "300")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.Equal(t, "release", g.bdBoardOf(t, strings.TrimSpace(result.Stdout)))
	})

	t.Run("Starting an agent on a Board that does not exist opens it", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")

		result := bdCLI(t, g, "agent", "start", "--project", "shop", "--dir", g.repos["shop"], "--name", "fix", "--board", "hotfix", "--", "claude", "sleep", "300")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		assert.Contains(t, g.bdBoards(t, "shop"), "hotfix")
		assert.Equal(t, "hotfix", g.bdBoardOf(t, strings.TrimSpace(result.Stdout)))
	})

	t.Run("The Developer opens a Board from the window", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdRoot(t, "shop", "concierge", "")
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`lobby`)
		w.waitTile("concierge")

		w.palette("Open board", "Open board")
		w.typeText("release")
		w.enter()

		w.waitBoardTabs(`lobby.*release`)
		w.waitNoTile("concierge")
		w.waitShows("No agents")
		assert.Equal(t, []string{bdLobby, "release"}, g.bdBoards(t, "shop"))
	})

	t.Run("A Project with no Board shows how to open one", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")

		w := openWindow(t, g.daemon)

		w.waitShows("No boards")
		w.waitShows("press ctrl+k and choose Open board")
	})

	t.Run("Starting an agent from the window needs a Board", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		w := openWindow(t, g.daemon)
		w.waitShows("No boards")

		w.typeText("s")

		w.waitShows("open a board first (ctrl+k, Open board)")
		assert.NotContains(t, w.pageText(), "Permission level", "nothing starts")
		assert.Zero(t, g.bdCount(t, "shop"))
	})

	t.Run("An agent started from the Agents Page goes on the Board shown", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`release`)
		w.goToBoard("release")
		w.waitShows("No agents")

		w.typeText("s")
		w.waitShows("Permission level")
		w.enter()
		w.waitShows("Start Claude Code · auto")
		w.enter()

		w.waitShows("ready")
		agents := g.agentsOf(t, "shop")
		require.Len(t, agents, 1)
		g.rig.stopOnCleanup(t, agents[0].GetAgentId())
		assert.Equal(t, "release", agents[0].GetBoardName())
	})

	t.Run("An agent may not open a Board on its own", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		result := g.runAs(t, concierge, cajexCommand("board", "open", "release", "--project", "shop"))

		requireRefusedCommand(t, result, bdDeveloperOnly)
		assert.Equal(t, []string{bdLobby}, g.bdBoards(t, "shop"))
	})
}

// ---- US-04 One tab per Board on the Agents Page --------------------------------------------------------

// bdRestartFake kills, on cleanup, the fake program of an agent a killed Daemon left behind.
func bdRestartFake(t *testing.T, g *guardRig, directory string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(g.dumpDirOf(directory), "pid"))
	if err != nil {
		return
	}
	var pid int
	if _, scanErr := fmt.Sscanf(string(content), "%d", &pid); scanErr == nil && pid > 0 {
		killGroupOnCleanup(t, pid)
		t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	}
}

func TestBoards_US04_OneTabPerBoard(t *testing.T) {
	t.Run("Tabs follow the order the Boards were opened", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", bdLobby)
		g.bdOpen(t, "shop", "search")
		g.bdOpen(t, "shop", "billing")

		w := openWindow(t, g.daemon)

		w.waitBoardTabs(`^lobby\b.*\bsearch\b.*\bbilling\b`)
	})

	t.Run("A tab shows only its Board's agents, arranged as today", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "search-lead", "search")
		g.bdSpawn(t, lead, "search-imple", "")
		g.bdSpawn(t, concierge, "billing-lead", "billing")
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`lobby.*search.*billing`)

		w.goToBoard("search")

		leadTile := w.waitTile("search-lead")
		impleTile := w.waitTile("search-imple")
		assert.Less(t, leadTile.X, impleTile.X, "the lead heads its group, its teammate to the right (Tile Layout)")
		assert.NotContains(t, w.pageText(), "billing-lead")
		assert.NotContains(t, w.pageText(), "concierge")
	})

	t.Run("A tab counts its Live Agents", func(t *testing.T) {
		g := newWsRig(t, "--project-concurrency", "3")
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		ended, _ := g.bdSpawn(t, concierge, "search-x", "search")
		g.stop(t, ended.ID)
		g.bdSpawn(t, concierge, "search-a", "search")
		g.bdSpawn(t, concierge, "search-b", "search")
		queued, err := g.bdTrySpawn(concierge, "search-q", "search")
		require.NoError(t, err)
		require.Equal(t, "queued", queued.GetStatus())

		w := openWindow(t, g.daemon)

		w.waitBoardTabs(`\bsearch 2\b`)
	})

	t.Run("A tab warns when one of its agents is frozen or failed", func(t *testing.T) {
		// warningOf opens the window with a calm Board "calm" beside "search" and reports whether the tab
		// "search" is in a colour other than calm's, the warning colour.
		requireWarning := func(t *testing.T, g *guardRig, project string) {
			t.Helper()
			g.bdOpen(t, project, "calm")
			g.bdOpen(t, project, "elsewhere")
			w := openWindow(t, g.daemon)
			w.waitBoardTabs(`search.*calm`)
			w.goToBoard("elsewhere") // neither search nor calm is the shown tab, so their colours compare
			w.waitFor("the tab search to be in the warning colour", func() bool {
				search, calm := w.tabForeground("search"), w.tabForeground("calm")
				return search != calm && (search == wsRose || search == wsAmber)
			})
		}

		t.Run("is frozen", func(t *testing.T) {
			g := newWsRig(t)
			g.project(t, "shop")
			concierge := g.bdRoot(t, "shop", "concierge", "")
			mate, _ := g.bdSpawn(t, concierge, "search-lead", "search")
			g.mustFreeze(t, "shop")
			t.Cleanup(func() { _, _ = g.thaw("shop") })
			g.waitStatus(t, mate.ID, agentv1.AgentStatus_AGENT_STATUS_FROZEN)

			requireWarning(t, g, "shop")
		})

		t.Run("ended by itself with an Exit Code other than 0", func(t *testing.T) {
			g := newWsRig(t)
			g.project(t, "shop")
			failing := g.bdShAgent(t, "shop", "search-lead", "search", "exit 3")
			g.waitStatus(t, failing.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)

			requireWarning(t, g, "shop")
		})

		t.Run("could not be started", func(t *testing.T) {
			g := newWsRig(t, "--project-concurrency", "2")
			g.project(t, "shop")
			concierge := g.bdRoot(t, "shop", "concierge", "")
			blocker, _ := g.bdSpawn(t, concierge, "blocker", "")
			queued, err := g.bdTrySpawn(concierge, "search-lead", "search")
			require.NoError(t, err)
			require.Equal(t, "queued", queued.GetStatus())
			// the program can no longer be started: its interpreter is gone
			require.NoError(t, os.WriteFile(filepath.Join(g.binDir, "claude"), []byte("#!/nonexistent/interpreter\n"), 0o755))
			g.stop(t, blocker.ID)
			failed := g.waitStatus(t, queued.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)
			require.Equal(t, agentv1.ExitReason_EXIT_REASON_START_FAILED, failed.GetExitReason(), "setup: the queued agent could not be started")

			requireWarning(t, g, "shop")
		})

		t.Run("was cut off when the Daemon crashed", func(t *testing.T) {
			config := bdWsConfig(t)
			config.fileDB = true
			first := config.start(t)
			first.project(t, "shop")
			lead := first.bdRoot(t, "shop", "search-lead", "search")
			bdRestartFake(t, first, lead.Directory)
			first.daemon.Kill(t)

			g := config.start(t)
			_, _ = openProject(g.projects, "shop")
			g.ids["shop"], g.repos["shop"] = first.ids["shop"], first.repos["shop"]
			g.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
			require.Equal(t, agentv1.ExitReason_EXIT_REASON_INTERRUPTED_BY_RESTART, g.get(t, lead.ID).GetExitReason())

			requireWarning(t, g, "shop")
		})
	})

	t.Run("A stopped agent is not a failure", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		mate, _ := g.bdSpawn(t, concierge, "search-lead", "search")
		g.stop(t, mate.ID)
		g.bdOpen(t, "shop", "calm")

		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`search ✓.*calm`)

		assert.Equal(t, w.tabForeground("calm"), w.tabForeground("search"), "search is not in the warning colour")
	})

	t.Run("An agent ended by a clean Daemon stop is not a failure", func(t *testing.T) {
		config := bdWsConfig(t)
		config.fileDB = true
		first := config.start(t)
		first.project(t, "shop")
		lead := first.bdRoot(t, "shop", "search-lead", "search")
		require.Equal(t, 0, first.daemon.Stop(t), "the Developer stops the Daemon")

		g := config.start(t)
		_, _ = openProject(g.projects, "shop")
		g.ids["shop"], g.repos["shop"] = first.ids["shop"], first.repos["shop"]
		ended := g.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		require.Equal(t, agentv1.ExitReason_EXIT_REASON_DAEMON_STOPPED, ended.GetExitReason(), "setup: ended by the clean stop")
		g.bdOpen(t, "shop", "calm")
		g.bdOpen(t, "shop", "elsewhere")

		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`search.*calm`)
		w.goToBoard("elsewhere") // neither search nor calm is the shown tab, so their colours compare
		time.Sleep(500 * time.Millisecond)

		assert.Equal(t, w.tabForeground("calm"), w.tabForeground("search"), "search is not in the warning colour")
	})

	t.Run("A Board whose agents have all ended is marked done and stays", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		mate, _ := g.bdSpawn(t, concierge, "search-lead", "search")
		g.stop(t, mate.ID)

		w := openWindow(t, g.daemon)

		w.waitBoardTabs(`\bsearch ✓`)
		time.Sleep(time.Second)
		assert.Regexp(t, `\bsearch ✓`, w.boardTabs(), "the tab is still there")
		assert.Contains(t, g.bdBoards(t, "shop"), "search")
	})

	t.Run("A Board with no agents is not marked done", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")

		w := openWindow(t, g.daemon)

		w.waitBoardTabs(`\brelease 0\b`)
		assert.NotContains(t, w.boardTabs(), "release ✓")
	})

	t.Run("The window remembers nothing it would lose", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", bdLobby)
		g.bdOpen(t, "shop", "search")
		first := openWindow(t, g.daemon)
		first.waitBoardTabs(`lobby.*search`)
		first.quitAndWait()

		w := openWindow(t, g.daemon)

		w.waitBoardTabs(`^lobby\b.*\bsearch\b`)
	})

	t.Run("Boards survive a Daemon restart", func(t *testing.T) {
		config := bdRunnerConfig(t)
		config.fileDB = true
		first := config.start(t)
		first.project(t, "shop")
		concierge := first.bdRoot(t, "shop", "concierge", "")
		lead, _ := first.bdSpawn(t, concierge, "search-lead", "search")
		require.Equal(t, 0, first.daemon.Stop(t))

		g := config.start(t)
		_, _ = openProject(g.projects, "shop")

		assert.Contains(t, g.bdBoards(t, "shop"), "search")
		assert.Equal(t, "search", g.bdBoardOf(t, lead.ID))
	})
}

// ---- US-05 Getting around Boards -------------------------------------------------------------------

// bdThreeBoards is "shop" with the Boards lobby (concierge), search (search-lead) and billing (billing-lead), and the
// window showing lobby.
func bdThreeBoards(t *testing.T) (*guardRig, *window, agentHandle, agentHandle) {
	t.Helper()
	g := newWsRig(t)
	g.project(t, "shop")
	concierge := g.bdRoot(t, "shop", "concierge", "")
	g.bdSpawn(t, concierge, "search-lead", "search")
	billing, _ := g.bdSpawn(t, concierge, "billing-lead", "billing")
	w := openWindow(t, g.daemon)
	w.waitBoardTabs(`^lobby\b.*\bsearch\b.*\bbilling\b`)
	w.waitTile("concierge")
	return g, w, concierge, billing
}

func TestBoards_US05_GettingAroundBoards(t *testing.T) {
	t.Run("] and [ go to the next and previous Board", func(t *testing.T) {
		_, w, _, _ := bdThreeBoards(t)
		w.typeText("]")
		w.waitTile("search-lead")

		w.typeText("]")
		w.waitTile("billing-lead")
		w.waitNoTile("search-lead")

		w.typeText("[")
		w.typeText("[")
		w.waitTile("concierge")
		w.waitNoTile("billing-lead")
	})

	t.Run("[ and ] stop at the ends", func(t *testing.T) {
		_, w, _, _ := bdThreeBoards(t)

		w.typeText("[")

		time.Sleep(500 * time.Millisecond)
		_, stillLobby := w.tile("concierge")
		assert.True(t, stillLobby, "the Board lobby is still shown")
		for _, name := range []string{"search-lead", "billing-lead"} {
			_, shown := w.tile(name)
			assert.False(t, shown, "%s is not shown", name)
		}
	})

	t.Run("Clicking a tab chooses it", func(t *testing.T) {
		_, w, _, _ := bdThreeBoards(t)

		w.clickTab("billing")

		w.waitTile("billing-lead")
		w.waitNoTile("concierge")
	})

	t.Run("The Command Palette goes to a Board by name", func(t *testing.T) {
		_, w, _, _ := bdThreeBoards(t)

		w.palette("bill", "Go to board: billing")

		w.waitTile("billing-lead")
		w.waitNoTile("concierge")
	})

	t.Run("Going to an agent switches to its Board", func(t *testing.T) {
		g, w, concierge, billing := bdThreeBoards(t)
		require.NoError(t, g.send(billing.Token, concierge.ID, "billing is ready"))

		w.typeText("v")
		w.waitShows("billing is ready")
		w.enter()

		w.waitTile("billing-lead")
		w.waitFocus("billing-lead")
		w.waitNoTile("concierge")
	})
}

// ---- US-06 Closing a Board ------------------------------------------------------------------------------

func TestBoards_US06_ClosingABoard(t *testing.T) {
	// searchShown is "shop" with concierge on lobby and search-lead running on search, the window showing search.
	searchShown := func(t *testing.T) (*guardRig, *window, agentHandle, agentHandle) {
		t.Helper()
		g := newWsRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "search-lead", "search")
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`lobby.*search`)
		w.goToBoard("search")
		w.waitTile("search-lead")
		return g, w, concierge, lead
	}

	t.Run("The Developer closes a Board from the window after confirming", func(t *testing.T) {
		g, w, concierge, lead := searchShown(t)

		w.palette("Close board", "Close board")
		w.waitShows("1 live agent")
		w.typeText("y")

		g.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		w.waitBoardTabsWithout("search")
		g.requireRunning(t, concierge.ID)
	})

	t.Run("Declining the confirmation changes nothing", func(t *testing.T) {
		g, w, _, lead := searchShown(t)

		w.palette("Close board", "Close board")
		w.waitShows("live agent")
		w.typeText("n")

		w.waitGone("live agent")
		time.Sleep(500 * time.Millisecond)
		assert.Contains(t, g.bdBoards(t, "shop"), "search")
		assert.Regexp(t, `\bsearch\b`, w.boardTabs())
		g.requireRunning(t, lead.ID)
	})

	t.Run("Closing a Board whose agents have all ended stops nothing", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdRoot(t, "shop", "concierge", "")
		done := g.bdShAgent(t, "shop", "search-lead", "search", "exit 0")
		g.waitStatus(t, done.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`search ✓`)
		w.goToBoard("search")

		w.palette("Close board", "Close board")
		w.waitShows("0 live agent")
		w.typeText("y")

		w.waitBoardTabsWithout("search")
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_PROCESS_EXITED, g.get(t, done.GetAgentId()).GetExitReason(), "no agent is stopped")
		assert.NotContains(t, g.bdBoards(t, "shop"), "search")
	})

	t.Run("Closing a Board also cancels its queued agents", func(t *testing.T) {
		g := bdRunnerRig(t, "--project-concurrency", "1")
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		queued, err := g.bdTrySpawn(concierge, "search-lead", "search")
		require.NoError(t, err)
		require.Equal(t, "queued", queued.GetStatus())

		result := bdCLI(t, g, "board", "close", "search", "--project", "shop")

		require.Equal(t, 0, result.ExitCode, result.Stderr)
		g.waitStatus(t, queued.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED)
		g.stop(t, concierge.ID) // a slot frees up: the cancelled agent must still never start
		g.stayStatus(t, queued.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_EXITED, time.Second)
		cancelled := g.get(t, queued.GetAgentId())
		assert.Equal(t, agentv1.ExitReason_EXIT_REASON_STOPPED, cancelled.GetExitReason())
		assert.Zero(t, cancelled.GetQueuePosition(), "the Spawn Queue no longer holds it")
	})

	t.Run("Any Board can be closed, even the last one", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", bdLobby)
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`lobby`)

		w.palette("Close board", "Close board")
		w.waitShows("Close board lobby? 0 live agents will be stopped.")
		w.typeText("y")

		w.waitShows("No boards")
		assert.Empty(t, g.bdBoards(t, "shop"))
	})

	t.Run("The agents of a closed Board stay in the record", func(t *testing.T) {
		g := newWsRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "search-lead", "search")

		_, err := g.bdTryClose("shop", "search")

		require.NoError(t, err)
		g.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		w := openWindow(t, g.daemon)
		w.waitTile("concierge")
		w.waitBoardTabsWithout("search")
		assert.NotContains(t, w.text(), "search-lead", "the Agents Page no longer shows search-lead")
		listed := bdCLI(t, g, "agent", "list", "--project", "shop")
		require.Equal(t, 0, listed.ExitCode, listed.Stderr)
		assert.Contains(t, listed.Stdout, "BOARD")
		assert.NotEmpty(t, bdLineWith(listed.Stdout, "search-lead", "search "), "search-lead is listed on the Board search:\n%s", listed.Stdout)
		assert.Equal(t, "search", g.bdBoardOf(t, lead.ID))
	})

	t.Run("When the Board shown is closed elsewhere, the page moves right, else left", func(t *testing.T) {
		g, w, _, _ := bdThreeBoards(t)
		w.goToBoard("search")
		w.waitTile("search-lead")

		closed := bdCLI(t, g, "board", "close", "search", "--project", "shop")
		require.Equal(t, 0, closed.ExitCode, closed.Stderr)

		w.waitTile("billing-lead")
		w.waitBoardTabsWithout("search")

		closed = bdCLI(t, g, "board", "close", "billing", "--project", "shop")
		require.Equal(t, 0, closed.ExitCode, closed.Stderr)

		w.waitTile("concierge")
		w.waitBoardTabsWithout("billing")
	})
}

// ---- US-07 Agents tidy up their own Board ----------------------------------------------------------------

func TestBoards_US07_AgentsTidyUpTheirBoard(t *testing.T) {
	// boardsTeam is concierge on lobby, boards-lead on "boards" started by concierge, and boards-imple and boards-ac
	// started by boards-lead.
	boardsTeam := func(t *testing.T) (*guardRig, agentHandle, agentHandle, agentHandle, agentHandle) {
		t.Helper()
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")
		imple, _ := g.bdSpawn(t, lead, "boards-imple", "")
		ac, _ := g.bdSpawn(t, lead, "boards-ac", "")
		return g, concierge, lead, imple, ac
	}

	t.Run("An agent closes a Board holding only agents it started", func(t *testing.T) {
		g, concierge, lead, imple, ac := boardsTeam(t)

		result := g.runAs(t, lead, cajexCommand("board", "close", "boards"))

		require.Equal(t, 0, result.Code, "boards-lead is told the Board is closed: %s", result.Stderr)
		g.waitStatus(t, imple.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		g.waitStatus(t, ac.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		g.waitStatus(t, lead.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		assert.NotContains(t, g.bdBoards(t, "shop"), "boards")
		g.requireRunning(t, concierge.ID)
	})

	t.Run("The agent that started the lead may close the lead's Board", func(t *testing.T) {
		g, concierge, lead, imple, ac := boardsTeam(t)

		result := g.runAs(t, concierge, cajexCommand("board", "close", "boards"))

		require.Equal(t, 0, result.Code, result.Stderr)
		for _, a := range []agentHandle{lead, imple, ac} {
			g.waitStatus(t, a.ID, agentv1.AgentStatus_AGENT_STATUS_EXITED)
		}
		g.stayStatus(t, concierge.ID, agentv1.AgentStatus_AGENT_STATUS_RUNNING, 2*time.Second)
		assert.NotContains(t, g.bdBoards(t, "shop"), "boards")
	})

	t.Run("An agent may not close a Board holding an agent it did not start", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")
		developers := g.bdRoot(t, "shop", "dev-agent", "boards")

		result := g.runAs(t, lead, cajexCommand("board", "close", "boards"))

		requireRefusedCommand(t, result, bdOutsideReach)
		time.Sleep(time.Second)
		g.requireRunning(t, lead.ID)
		g.requireRunning(t, developers.ID)
		assert.Contains(t, g.bdBoards(t, "shop"), "boards")
	})

	t.Run("Closing a Board that does not exist", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		result := g.runAs(t, concierge, cajexCommand("board", "close", "nowhere"))

		requireRefusedCommand(t, result, bdNotFound)
	})

	t.Run("An agent may not close an empty Board", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		g.bdOpen(t, "shop", "release")
		concierge := g.bdRoot(t, "shop", "concierge", "")

		result := g.runAs(t, concierge, cajexCommand("board", "close", "release"))

		requireRefusedCommand(t, result, bdOutsideReach)
		assert.Contains(t, g.bdBoards(t, "shop"), "release")
		g.requireRunning(t, concierge.ID)
	})

	t.Run("No agent joins a Board once it is closed", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")

		// one script: the lead closes its Board, then (before it is stopped) starts a teammate without naming a Board
		result := g.runAs(t, lead, cajexCommand("board", "close", "boards")+" && "+
			cajexCommand("orchestrator", "spawn", "--name", "late", "--role", "coder", "--task", "work"))

		requireRefusedCommand(t, result, bdClosed)
		for _, a := range g.agentsOf(t, "shop") {
			assert.NotEqual(t, "late", a.GetName(), "no agent is created")
		}
		assert.Len(t, g.agentsOf(t, "shop"), 2, "only concierge and boards-lead are recorded")
	})

	t.Run("An agent being started while its Board closes does not survive the close", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "boards-lead", "boards")
		closedID := ""
		for _, board := range g.bdListBoards(t, "shop") {
			if board.GetName() == "boards" {
				closedID = board.GetBoardId()
			}
		}
		require.NotEmpty(t, closedID)

		const starts = 4
		start := make(chan struct{})
		errs := make([]error, starts+1)
		var wg sync.WaitGroup
		for i := range starts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				if i%2 == 0 { // a teammate of the lead, joining the lead's Board
					_, errs[i] = g.bdTrySpawn(lead, fmt.Sprintf("racer-%d", i), "")
				} else { // a teammate of concierge, naming the Board
					_, errs[i] = g.bdTrySpawn(concierge, fmt.Sprintf("racer-%d", i), "boards")
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[starts] = g.bdTryClose("shop", "boards")
		}()
		close(start)
		wg.Wait()

		require.NoError(t, errs[starts], "the close succeeds")
		for i, err := range errs[:starts] {
			if err != nil && !strings.Contains(err.Error(), bdClosed) && !strings.Contains(err.Error(), tokenRefused) {
				t.Errorf("start %d is refused, but not because the Board is closed: %v", i, err)
			}
		}
		aliveOnClosed := func() []string {
			alive := []string{}
			for _, a := range g.agentsOf(t, "shop") {
				if a.GetBoardId() == closedID && a.GetStatus() != agentv1.AgentStatus_AGENT_STATUS_EXITED {
					alive = append(alive, a.GetName()+" "+a.GetStatus().String())
				}
			}
			return alive
		}
		pollUntil(t, agentWait, "no agent alive or queued on the closed Board", func() bool { return len(aliveOnClosed()) == 0 })
		time.Sleep(2 * time.Second)
		assert.Empty(t, aliveOnClosed(), "no agent stays alive or queued on the closed Board")
		g.requireRunning(t, concierge.ID)
	})

	t.Run("An agent of a closed Board cannot be resumed", func(t *testing.T) {
		r := newResumeRig(t)
		r.project(t, "shop")
		concierge := r.lead(t, "shop")
		res, err := r.orch.SpawnAgent(agentCtx(), bearer(concierge.Token, &orchestratorv1.SpawnAgentRequest{
			Name: "search-lead", Role: "coder", TaskPrompt: "search", Board: "search",
		}))
		require.NoError(t, err)
		lead := res.Msg.GetAgent()
		r.waitLaunch(t, lead.GetWorkingDirectory(), 1)
		r.stopAndStart(t)
		r.open(t, "shop")
		require.True(t, r.get(t, lead.GetAgentId()).GetResumable(), "setup: search-lead ended by the clean stop is resumable")
		_, err = r.agents.CloseBoard(agentCtx(), connect.NewRequest(&agentv1.CloseBoardRequest{ProjectId: "shop", Name: "search"}))
		require.NoError(t, err, "the Board search is closed afterwards")

		assert.False(t, r.get(t, lead.GetAgentId()).GetResumable(), "search-lead is not offered for resuming")
		result := r.resumeProject(t, "shop")

		if at := indexInResult(result, lead.GetAgentId()); at >= 0 {
			assert.Equal(t, agentv1.ResumeOutcome_RESUME_OUTCOME_NOT_RESUMABLE, result[at].GetOutcome(), "search-lead is not resumed")
		}
		time.Sleep(time.Second)
		assert.False(t, r.launched(lead.GetWorkingDirectory(), 2), "search-lead's program is not started again")
		assert.Equal(t, agentv1.AgentStatus_AGENT_STATUS_EXITED, r.get(t, lead.GetAgentId()).GetStatus())
	})
}

// ---- US-08 A Board only groups ----------------------------------------------------------------------------

func TestBoards_US08_ABoardOnlyGroups(t *testing.T) {
	t.Run("Sharing a Board gives no power over another agent", func(t *testing.T) {
		g := bdRunnerRig(t)
		g.project(t, "shop")
		concierge := g.bdRoot(t, "shop", "concierge", "")
		lead, _ := g.bdSpawn(t, concierge, "search-lead", "search")
		imple, _ := g.bdSpawn(t, lead, "search-imple", "")
		ac, _ := g.bdSpawn(t, lead, "search-ac", "")

		result := g.runAs(t, ac, cajexCommand("agent", "stop", imple.ID))

		requireRefusedCommand(t, result, bdOutsideReach)
		g.requireRunning(t, imple.ID)
	})

	t.Run("One Board holds agents working in different places", func(t *testing.T) {
		g := newWsRig(t)
		workspace := newWorkspace(t)
		registered := mustRegister(t, g.projects, workspace, strPtr("shop"))
		_, err := openProject(g.projects, "shop")
		require.NoError(t, err)
		g.repos["shop"], g.ids["shop"] = workspace, registered.GetProjectId()
		t.Cleanup(func() { g.stopAll(registered.GetProjectId()) })
		lead := g.bdRoot(t, "shop", "lead", "")
		for _, request := range []*orchestratorv1.SpawnAgentRequest{
			{Name: "in-backend", Role: "coder", TaskPrompt: "work", Board: "search", Place: "backend"},
			{Name: "in-frontend", Role: "coder", TaskPrompt: "work", Board: "search", Place: "frontend"},
			{Name: "in-folder", Role: "coder", TaskPrompt: "work", Board: "search", Workspace: "project_folder"},
		} {
			team, err := g.trySpawn(lead.Token, request)
			require.NoError(t, err, request.GetName())
			g.waitStatus(t, team.GetAgentId(), agentv1.AgentStatus_AGENT_STATUS_RUNNING)
		}
		w := openWindow(t, g.daemon)
		w.waitBoardTabs(`lobby.*search`)

		w.goToBoard("search")

		w.waitTile("in-backend")
		w.openSwitcher() // it also lists those without room for a tile
		w.waitFor("the Board search to hold the 3 agents", func() bool {
			onSearch := []string{}
			for _, row := range w.agentRows() {
				if row.Board == "search" {
					onSearch = append(onSearch, row.Name)
				}
			}
			return slices.Equal(onSearch, []string{"in-backend", "in-frontend", "in-folder"})
		})
	})
}

// ---- US-09 The team run book uses Boards ---------------------------------------------------------------------

// bdRunBookStep is the text of numbered step n of the run book's "Steps (Tier 2)" section.
func bdRunBookStep(t *testing.T, book string, n int) string {
	t.Helper()
	heading := strings.Index(book, "## Steps (Tier 2)")
	require.GreaterOrEqual(t, heading, 0, "the run book has a \"Steps (Tier 2)\" section")
	section := book[heading:]
	start := regexp.MustCompile(fmt.Sprintf(`(?m)^%d\. `, n)).FindStringIndex(section)
	require.NotNil(t, start, "step %d of the run book", n)
	rest := section[start[1]:]
	if end := regexp.MustCompile(`(?m)^(\d+\. |## )`).FindStringIndex(rest); end != nil {
		rest = rest[:end[0]]
	}
	return strings.Join(strings.Fields(rest), " ")
}

func TestBoards_US09_RunBookUsesBoards(t *testing.T) {
	t.Run("The run book names the Board at team start and closes it at wind-down", func(t *testing.T) {
		content, err := os.ReadFile(filepath.Join("..", "..", ".sdd", "PLAYBOOK.md"))
		require.NoError(t, err)
		book := string(content)

		start := bdRunBookStep(t, book, 2)
		assert.Contains(t, start, "Board")
		assert.Contains(t, start, "named after the feature")
		assert.Contains(t, start, "board")
		assert.Contains(t, start, "by default", "teammates join the Board by default")

		windDown := bdRunBookStep(t, book, 8)
		closeAt := strings.Index(windDown, "cajex_close_board")
		require.GreaterOrEqual(t, closeAt, 0, "step 8 closes the Board: %s", windDown)
		assert.Contains(t, windDown, "very last action")
		for _, before := range []string{"cajex_report_result", "worktree"} {
			at := strings.Index(strings.ToLower(windDown), strings.ToLower(before))
			require.GreaterOrEqual(t, at, 0, "step 8 mentions %q", before)
			assert.Less(t, at, closeAt, "%q comes before closing the Board", before)
		}
		assert.Regexp(t, `(?i)stop`, windDown[:closeAt], "teammates are stopped before the Board is closed")
	})
}
