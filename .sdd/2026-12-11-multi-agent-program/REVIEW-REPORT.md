# Review Report — Multi Agent Program

Reviewed sha: `480bb576596ffffc2e92ba711b86273e8b44f1a6` (branch `cajex/multi-agent-program`, 15 commits over `origin/main`)
Scope: `git diff origin/main...HEAD` (121 files, about +6,980 / -1,940) read against `ARCH.md` and `.sdd/REVIEW.md`.
Reviewer: review-agent, a fresh context that did not write the code. The implementer also wrote the acceptance tests, so
the tests were judged against the PRD, not against the code (see `CONTRACT.md`).
Companion: `CONTRACT.md` (clause matrix, orphans, test-consolidation check).

Method: integration/bug pass, then security pass. Sensitive paths are touched (`internal/orchestrator/**`,
`internal/agent/**`, `cmd/cajex/daemon.go`, `internal/infrastructure/process/**`), so the pull request is High risk
under `.sdd/REVIEW.md`. Not executed by me: the unit and acceptance suites (the lead runs them, see the placeholder
below). `gosec` is installed but cannot analyse this tree here (its Go export-data version is older than the build
toolchain: "export data version 5 is greater than maximum supported version 4"); its one finding
(`internal/infrastructure/process/detached_process_proxy.go:16`, G101 on the name `CAJEX_AGENT_TOKEN`) is in a file
this branch does not touch, and is a false positive (an environment variable's name). `govulncheck` runs in CI.

## Findings

### Important

**I1. A spawning agent can run any executable it can write, outside its Permission Level.** (fail condition: spawned
program built from caller input; ceiling bypass)
- `internal/agentprogram/catalog_domain.go:42-44`, `internal/agentprogram/usecase.go:45-52`,
  `internal/orchestrator/mcp_delivery.go:29,174`, `internal/orchestrator/spawn_domain.go:121`.
- `Choose` treats any `Program` text that contains a `/` and whose base name is a program's usual name as "an exact
  place": it checks only that the file is executable (`ExecutableLocatorProxy.Check`) and then starts it
  (`executable = filepath.Clean(named)`), for a Sub-agent as well as for a Root Agent. `cajex_spawn_agent` passes the
  spawner's `program` text straight in. PRD US-06 grants the exact place to the Developer starting an agent, not to a
  spawner; before this branch a spawner could not choose a program at all.
- Failing scenario: an agent running at approve edits (it may write files, must ask before running commands) writes
  an executable script `<its worktree>/claude` and calls `cajex_spawn_agent` with `program: "<worktree>/claude"`.
  `Choose` returns it as installed Claude Code; the Daemon runs the script as the Developer's user with no sandbox and no
  question. The Permission Level ceiling, which the PRD calls a security guarantee (NFR "a spawner can never raise a
  Sub-agent above its own Permission Level"), is bypassed, and the model allow-list is bypassed with it (the script is
  never subject to a program's own permission mode). Any agent that can write a file and name a path gets code
  execution.
- Fix direction: only `dto.Root` may name a place; a Sub-agent's `Program` must be an id, display name or usual name
  (no `/`), resolved from the install state. Add a row to the `Choose` table and an AC row for a spawner naming a place.
- Contract effect: BR-2 and NFR-2 are violated (CONTRACT.md V1); orphan O1.

**I2. Developer options can loosen the Permission Level on every program; the "level wins" rule is a partial denylist.**
(security check: "Developer options cannot loosen the ceiling")
- `internal/infrastructure/agentprogram/junie/agent_program_proxy.go:61-63` (nothing stripped, `--brave` in options stays),
  `.../opencode/agent_program_proxy.go:66` (options copied as they are, `--auto` stays),
  `.../codex/agent_program_proxy.go:76` (strips `-s`/`-a` only; `--approve-for-me`,
  `--dangerously-bypass-approvals-and-sandbox`, `--full-auto` stay),
  `.../claudecode/agent_program_proxy.go:113` (strips `--permission-mode` only; `--dangerously-skip-permissions`,
  `--allow-dangerously-skip-permissions` stay),
  `.../antigravity/agent_program_proxy.go:161` (strips `--mode` only; `--dangerously-skip-permissions` stays).
- The code comments and the commit "let the permission level win over the Developer's options" promise that "the
  level is Cajex's to set", and the proxy tables test it for one flag per program. The Developer's options are put
  before the level, so a Sub-agent spawned at ask every time or approve edits still runs unrestricted when the program
  has an "approve everything" flag among the options.
- Failing scenario: `--program-args opencode=--auto` (or `junie=--brave`), then a lead spawns that program at approve
  edits. The agent starts with the level's rules plus `--auto`/`--brave` and acts at approve everything while the team
  list says approve edits. The recorded level and the real behaviour differ, and the ceiling no longer means anything
  for that program.
- Fix direction: either strip every flag that sets a permission mode per program (and test one row each), or refuse
  such options when the settings are read (`NewAgentProgramSettingsDomain`), so the Developer is told once at start.
  The Developer is trusted, so this is graded on the promise the code makes, not on an attacker.

**I3. Antigravity's global files lose their original backup after the second change.** (security check: "backed up before
the first change")
- `internal/infrastructure/agentprogram/settingsfile/json_file.go:86-92` (the backup is removed and rewritten on every
  change), caller `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:128-157`.
- ARCH §3.2 says the proxy "keeps `<file>.cajex-backup` before the first change". The code keeps the file as it was
  before the last change. `trustedWorkspaces` changes for every new worktree, so it changes on every spawn.
- Failing scenario: the Developer's `~/.gemini/antigravity-cli/settings.json` holds `{"theme":"dark","trustedWorkspaces":["/x"]}`.
  Spawn 1 backs up that content and adds worktree A. Spawn 2 replaces the backup with the file as spawn 1 left it
  (including A). The Developer's own original content exists nowhere; restoring the backup restores Cajex's edit.
  The same happens to `mcp_config.json` when the Cajex program path changes later.
- Fix direction: write the backup only when none exists yet (or keep one backup per original, e.g. timestamped once),
  and add a test that two changes in a row keep the first backup.
- Same behaviour exists for Claude's `.claude.json` on `main` (Pre-existing P1); this branch extends it to three new
  global files and a once-per-spawn edit.

### Nit

- **N1.** Worktree paths are added to Antigravity's `trustedWorkspaces` and never removed
  (`antigravity/agent_program_proxy.go:140-155`). The list grows with every spawn and keeps trusting paths that are later
  reused. Nothing the PRD says forbids it, but it is a persistent trust in a global user file.
- **N2.** `cajex inbox --hook antigravity` run in a Developer's own Antigravity session (no token) writes only a line to
  stderr and nothing to stdout (`cmd/cajex/inbox.go:114-117`). The same file reads Antigravity's hook output strictly and
  answers `{}` elsewhere (lines 123-136). ARCH §3.2 promises the entries are harmless without a token; whether an empty
  stdout is accepted is unobserved (SPIKES §1). Answer `{}` for the Antigravity protocol when there is no token.
- **N3.** `launch.Options.Without` (`internal/infrastructure/agentprogram/launch/options.go`) drops the token after a
  matched flag even when the flag was meant as a boolean, and does not match the attached short form (`-sread-only`,
  `-mgpt`). Rows in the proxy tables cover only the spaced and `=` forms.
- **N4.** AC-4.5 and AC-4.8 check "nothing is created" by comparing the agent list length
  (`test/acceptance/agent_program_test.go:426-433,444-451`), not worktrees or queue places as `requireNothingCreated`
  does for the other refusals. The unit row `orchestrator/usecase_test.go:1478-1500` covers it, so no scenario is
  uncovered.
- **N5.** AC-5.1 (all five rows) passes even if a proxy writes an empty or wrong bridge config: the stand-in uses the
  token from its environment, which `AgentLaunchPreparer.Prepare` always sets (`orchestrator/launch.go:55-60`). The bridge
  content is pinned only by the proxy unit tables and SPIKES. The stand-ins already copy `mcp.json`/`opencode.json`; one
  assertion on those copies would pin it at the acceptance level.
- **N6.** The Daemon-log requirement (NFR "log names each agent's program and level at start, and every not-installed
  program at start") is implemented (`agent/usecase.go` "agent started"; `agentprogram/usecase.go:36`) but no test asserts
  the "agent started" line or the not-installed line.
- **N7.** Dropped by the consolidation without a replacement: "a caller cannot change the settings through the options
  it was given" (defensive copy). `AgentProgramSettingsDomain.Options` and `AllowedModels` do clone; nothing tests it.
- **N8.** Codex is started with `--dangerously-bypass-hook-trust` (`codex/agent_program_proxy.go:66`), which also lets
  hooks from the Developer's own Codex configuration run without review in an agent's session. It is what makes the
  `-c hooks.*` Turn Reminders work (SPIKES §2) and is a source-only mapping, but it is a security trade-off the PR text
  should name.
- **N9.** A spawner whose recorded level is empty is treated as `auto` (`agentprogram/catalog_domain.go:65-68`). That
  fails open for an agent row without a level. It is unreachable today (agents end when the Daemon stops and every new
  agent records its level), but failing closed (the lowest level) costs nothing.
- **N10.** OpenCode: a model in the Developer's options (`-m`/`--model`) is not removed when a model is chosen
  (`opencode/agent_program_proxy.go:66` copies the options as they are while the chosen model goes in the config
  file). On the command line the option wins, so the Allowed Model the spawner picked and the team list shows is
  not the one OpenCode runs. Junie, Claude Code, Codex and Antigravity all strip it.

### Pre-existing

- **P1.** `settingsfile.Edit`'s "replace the older backup" behaviour was already `claudecode.FolderTrustProxy`'s
  (`origin/main:internal/infrastructure/claudecode/folder_trust_proxy.go:115-120`). I3 is graded on the new
  Antigravity files; Claude's file keeps its old behaviour.
- **P2.** The Agent Token reaches each agent through its environment, readable by processes of the same user
  (`ps eww`, `/proc/<pid>/environ`). Unchanged by this branch and the stated design (PRD: "as today").

## Security pass, item by item

| Check | Result |
|---|---|
| Agent Token never on argv | **Pass.** Claude: token only inside `<files>/mcp.json` (0600, folder 0700, `filesystem.PrivateFileProxy.WriteFile`). Codex: `env_vars=["CAJEX_AGENT_TOKEN","CAJEX_HOME"]` names only; `codex/agent_program_proxy_test.go` asserts `NotContains(args, "token-1")` and an empty environment overlay. Junie: token in `<files>/mcp/mcp.json` (owner-only). OpenCode: not in the config at all, inherited from the environment. Antigravity: not in any global file (`antigravity/..._test.go` asserts `NotContains "token-1"` in all three), inherited from the environment. Hook commands carry only the Cajex program path and a protocol word. |
| Token only in owner-only files | **Pass.** Every launch file goes through `IPrivateFileProxy` (0600 file, 0700 folders, replaced when looser); removed by `Release` (path-traversal rows kept). The `.cajex-backup` copies are 0600. |
| Global edits backed up before the first change | **Fail (I3)** for Antigravity (each change replaces the backup). Edits touch only the named entry (`orderedjson`), keep the mode, write atomically, and leave a missing, unreadable or non-object file alone. |
| Global edits idempotent | **Pass.** `putEntry` compares decoded JSON values before writing, so a second start, or Antigravity's own key sorting, causes no rewrite and no backup (`antigravity/..._test.go` "a second start changes nothing"); the trusted folder is listed once. A bridge entry that cannot be written fails the launch; hooks and trust failures are only logged, as ARCH says. |
| No test writes to the owner's real config | **Pass.** Unit tests use `t.TempDir()` homes (`antigravity` `newHome`, `claudecode` rig, `settingsfile`); `cmd/cajex` tests start the Daemon with `--folder-trust off` and a stand-in; the acceptance harness sets `HOME`, `CODEX_HOME`, `JUNIE_HOME`, `XDG_CONFIG_HOME` for the whole package (`test/acceptance/main_test.go`), gives every program-rig Daemon its own `HOME`, and `isolateClaudeConfig` covers `CLAUDE_CONFIG_DIR`. `os.UserHomeDir` is read in tests only for `TestUserHomeFolder` under `t.Setenv`. |
| Permission Level ceiling cannot be bypassed | **Fail.** By level arguments it holds: the spawner's own level comes from the caller's recorded agent (`orchestrator/usecase.go:99-102`), a Sub-agent is checked against both the Highest level and its spawner (`catalog_domain.go:91-96`), and the default is capped (`:72-82`). Bypasses: **I1** (spawner names a place) and **I2** (Developer options). |
| Task can never be read as an option | **Pass.** Claude and Codex: `-- <task>`; OpenCode and Junie: `--prompt=<task>` as one word; Antigravity: `-i=<task>` as one word (Go `flag` keeps `-i=-x` one value, SPIKES §1). Rows with tasks `--dangerously-skip-permissions`, `-c x=y`, `--auto`, `--brave`, `-x review` exist in every proxy table. The allowed-model grammar still refuses a leading `-`, a blank or an `=`, so a model cannot be read as an option either. |
| No agent-facing procedure was added | **Pass.** `agentprogram.v1.AgentProgramService` is not in `agentServices` or `subtreeProcedures` (`cmd/cajex/daemon.go:132-143`), so it stays Developer-only; `StartAgent` (which accepts an exact place and a Root level) stays Developer-only too. |

## Integration / bug pass

- Spawn order matches ARCH §4.3 and the guardrails scenario: depth, plan, caller lookup, choice, then project, worktree,
  queue (`orchestrator/usecase.go:90-107`); refusals create nothing and the unit row asserts the project, worktree
  and start mocks are untouched.
- `agent.Start` runs `Choose` once per spawn (`Launch` handed through) and once per Root start; a Root `Command` that is
  a plain shell is refused with the exact Developer text. `StartAgentDto.Launch` is not reachable from the proto.
- History rows: an empty `Program` is recognised from `Command` (`entity.go:44`), an unrecognised one is marked
  "unsupported program" and is never written back as a program (`recordedProgram`). Good.
- Dependency direction holds (`internal/agentprogram` imports only `domainerror` and `utilities`; proxies import
  `orchestrator`/`agent` interfaces, not the reverse). No static factories or Fakes found; mocks embed `mock.Mock`.
- Rules in `.claude/rules` checked on the new code: no `Helper`/`Manager` types; `settingsfile.JSONFile` is a feature-less
  infrastructure type with instance methods; `launch.Options` / `launch.CajexProgram` are value types with methods.
- Breaking change (four removed daemon flags) is stated in ARCH and updated in `CLAUDE.md`, `PLAYBOOK.md`, `README.md`,
  `docs/progress.md`, `docs/tech-stack.md`; the PR text must say it.
- Codex is not verified at runtime; `SPIKES.md` §2 and its closing note state it plainly. Accepted by the owner, not
  held against the verdict. Likewise the real-program checks of Antigravity, OpenCode and Junie are the owner's later
  smoke test.

## Local verification (run by review-agent)

Run by review-agent on 480bb576596ffffc2e92ba711b86273e8b44f1a6 (macOS):

| Command | Result |
|---|---|
| `go build ./... && go vet ./...` | pass |
| `go test ./...` | pass (every package ok) |
| `go test -tags acceptance ./test/acceptance/...` | pass (`ok test/acceptance 369.5s`) |

`golangci-lint run` and `go test -race ./...` were reported green by imple-agent on the same sha and were not re-run here.
The suite being green does not change the verdict: I1–I3 are not covered by any acceptance row (see CONTRACT.md).

## Verdict

Three Important findings (I1 a spawner can execute an arbitrary program outside its level, I2 the Permission Level can
be loosened by Developer options, I3 Antigravity's original config backup is lost after the second edit) and
CONTRACT.md violations of BR-2 and NFR-2 (both from I1), plus AC-5.1 and NFR-4 with tests that do not pin the oracle.
All other PRD scenarios conform; no security-boundary test was dropped by the consolidation.

Verdict: FAIL
