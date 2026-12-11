# Test Plan — Multi Agent Program

**Mode:** code-first

The expected outcomes are the PRD's own `Then` clauses (exact refusal texts quoted from PRD §3). Every scenario has one
acceptance subtest of the same name in `test/acceptance/agent_program_test.go`; the unit level that owns the rule is
named in the last column.

| ID | Story | Case | Expected outcome | Unit owner | Status |
|----|-------|------|------------------|------------|--------|
| C1 | US-01 | A program found under its usual name is installed | ListAgentPrograms: codex installed | `TestAgentProgramUseCase_List` | done |
| C2 | US-01 | A program the Developer pointed to is installed | opencode at `--program-path` installed | `TestAgentProgramUseCase_Choose` | done |
| C3 | US-01 | Only a personal shell shortcut | opencode not installed | `TestAgentProgramUseCase_Choose`, `TestExecutableLocatorProxy` | done |
| C4 | US-01 | A place that does not exist | Daemon starts; junie not installed; log "junie: no program at the place given" | `TestAgentProgramUseCase_List` | done |
| C5 | US-01 | The Developer chooses the Default Agent Program | Sub-agent naming none runs Codex | `TestAgentProgramUseCase_Choose` | done |
| C6 | US-01 | Each program its own extra options | only the Codex agent starts with "--search on" | `TestAgentProgramUseCase_Choose`, proxy tables | done |
| C7 | US-02 | The named Agent Program runs | runs Codex; team list program `codex` | Choose + `TestOrchestratorUseCase_SpawnAgent_ProgramChoice` | done |
| C8 | US-02 | No program named runs the default | runs Claude Code | Choose | done |
| C9 | US-02 | Not installed | "OpenCode is not installed"; nothing created | Choose + ProgramChoice "creates nothing" | done |
| C10 | US-02 | Not supported | "Aider is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity"; nothing created | Choose | done |
| C11 | US-02 | Default not installed | "the default agent program Claude Code is not installed"; nothing created | Choose | done |
| C12 | US-03 | Allowed Model accepted | runs Codex on gpt-5.5; list model gpt-5.5 | Choose, codex proxy | done |
| C13 | US-03 | Model allowed only for another program | "model opus is not allowed for Codex; allowed: gpt-5.5"; nothing created | Choose | done |
| C14 | US-03 | No model keeps the Developer's options | runs on gpt-5.5-mini from the options | codex proxy | done |
| C15 | US-03 | No Allowed Models refuses every model | "no model may be chosen for OpenCode"; nothing created | Choose | done |
| C16 | US-04 | Level in the program's own terms | Codex approve edits = `-s workspace-write -a on-request`; list level approve_edits | codex proxy | done |
| C17 | US-04 | Same level whichever program | Claude `acceptEdits`, Antigravity `--mode accept-edits` | claude/agy proxies | done |
| C18 | US-04 | No level runs at auto | auto | Choose | done |
| C19 | US-04 | Exactly the highest allowed | auto accepted | Choose | done |
| C20 | US-04 | Above the highest | "permission level approve everything is above the highest allowed: auto"; nothing created | Choose | done |
| C21 | US-04 | Not more than own level | "permission level approve edits is above your own: ask every time"; nothing created | Choose + ProgramChoice | done |
| C22 | US-04 | Below auto passes on own level | approve edits | Choose | done |
| C23 | US-04 | Level not offered | "Junie does not offer ask every time; it offers: approve edits, approve everything"; nothing created | Choose | done |
| C24 | US-04 | Program without auto, no level | OpenCode at approve edits; list shows it | Choose | done |
| C25 | US-05 | Any program uses the Agent Tools (×5) | helper listed with this parent; team list names everyone; parent Inbox holds message and Result Report | proxy tables (bridge wiring), `TestRunMcp` | done |
| C26 | US-05 | Degraded and marked | team list `turn_reminder=false`, "no turn reminder" (CLI, tile) | agent domain, TUI tile test | done |
| C27 | US-05 | Degraded sees messages only via Inbox | no hook wired; message unread until `cajex inbox` | opencode/junie proxies | done |
| C28 | US-05 | Claude Code not degraded | `turn_reminder=true` | capability table | done |
| C29 | US-06 | Plain shell refused | "not a supported agent program; open a Terminal for that"; no agent | Choose, `TestAgentUseCase_Start` | done |
| C30 | US-06 | Exact place accepted | runs OpenCode; list program opencode | Choose | done |
| C31 | US-06 | Developer chooses Root level | approve everything (uncapped) | Choose, `TestAgentUseCase_Start_AppliesLaunchAdditionsWithoutStoringThem` | done |
| C32 | US-06 | Root no level | auto | Choose | done |
| C33 | US-06 | Earlier unsupported agent is history | listed with program "bash", marked "unsupported program" | `TestAgent_ToDomain_AgentProgram` | done |
| C34 | US-07 | Picker shows installed apart | five listed; three dimmed "not installed"; Claude Code and auto preselected | `TestAgentsPage_StartAndReview` | done |
| C35 | US-07 | Not-installed cannot be confirmed | nothing starts; "Junie is not installed" | `TestAgentsPage_StartAndReview`, `TestProgramPickerDomain` | done |
| C36 | US-07 | First installed when default missing | Codex preselected | `TestAgentsPage_StartAndReview` | done |
| C37 | US-07 | Nothing installed | "no agent program is installed"; nothing confirmable | `TestAgentsPage_StartAndReview`, `TestProgramPickerDomain` | done |
| C38 | US-08 | Asking program trusted first | Codex worktree trusted for that run | codex/claude/junie/agy proxies | done |
| C39 | US-08 | Never-asking program left alone | nothing marked | opencode proxy | done |
| C40 | US-08 | Folder Trust off | nothing marked | proxy tables (trust off rows) | done |

Derived cases (PRD §4, §6, ARCH): the depth check before the choice; a Highest Permission Level below auto caps the
default; the level wins over the Developer's options; launch files are owner-only; Antigravity edits are idempotent
with a backup; `cajex mcp` without a token serves no tool; `cajex inbox --hook` per protocol — all in the unit tables.

Falsification: each rule above was broken by hand (catalog caps, offered levels, allowed models, default not
installed, root uncapped, proxy trust switch, model replacement, standalone, Junie trust, Antigravity idempotency,
preparer token precedence, spawner level, Antigravity continuation guard, root choice, history mark, picker
confirmation); every mutation turned at least one test red and was restored.
