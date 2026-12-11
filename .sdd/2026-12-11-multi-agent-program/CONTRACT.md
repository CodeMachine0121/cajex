# Contract Traceability Matrix — Multi Agent Program

Reviewed sha: `480bb576596ffffc2e92ba711b86273e8b44f1a6` (branch `cajex/multi-agent-program`)
Reviewer: review-agent (independent of the author; the implementer also wrote the acceptance tests, so the tests are
NOT treated as an independent oracle)
Contract: `PRD.md` (2026-12-11, v1.0)
Design map: `ARCH.md` (confirmed 2026-12-11)
Evidence read: `AC-REPORT.md`, `TEST-PLAN.md`, `SPIKES.md`
Implementation: `internal/agentprogram/`, `internal/infrastructure/agentprogram/`, `internal/orchestrator/`,
`internal/agent/`, `cmd/cajex/`, `tui/`
Oracle: Acceptance Criteria — 40 Gherkin scenarios (US-05's outline counted once, five rows) + 5 business rules +
4 non-functional requirements.

**Ceiling.** Static conformance audit. I read the PRD first, wrote each oracle from the spec text alone, and only then
opened the tests and the production code. I did not write or run any probe of my own. I did not re-run the acceptance
suite; `AC-REPORT.md` (whole suite PASS at `d928878` plus the test commit) is used only as evidence that the tests run,
never as the basis of a verdict.

**Jev.** Not run. The check reports Jev available, but it would send this private project's source to an outside
service and the review brief did not authorise that. Jev columns read `not run`; Status comes from my own verdict.

**Programs are stand-ins.** The acceptance tests start a stand-in script in place of every program (PRD §7 says so).
What a real program does with the flags is outside any AC test; `SPIKES.md` covers it (Codex: source only, not
verified at runtime — owner-accepted, `SPIKES.md` says so plainly).

## Clauses

`Test audit` and `Code audit` are my verdict. `Test` cites the acceptance subtest
(`test/acceptance/agent_program_test.go`, line of the `t.Run`) plus the unit owner where it closes a gap.

| ID | Clause (scenario) | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|-------------------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1.1 | A program found under its usual name is installed | Codex is listed as installed | `usecase.go:19` (Find over `UsualNames`) | agent_program_test.go:242 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-1.2 | A program the Developer pointed to is installed | OpenCode (only at a given place) is listed installed | `usecase.go:21-27` | :248 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-1.3 | A program that is only a personal shell shortcut is not installed | OpenCode listed not installed | `executable_locator_proxy.go:21` (PATH only) | :254 (a real `.zshrc` alias in the temp HOME) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-1.4 | A place that does not exist leaves the program not installed and is warned about | Daemon starts; Junie not installed; log says "junie: no program at the place given" | `usecase.go:22-25` | :262 (daemon stderr) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-1.5 | The Developer chooses the Default Agent Program | A spawn naming no program runs Codex | `catalog_domain.go:31`, `settings_domain.go:36` | :271 | asserts-oracle (team list and the program the stand-in saw) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-1.6 | Each Agent Program starts with its own extra options | Only the Codex agent starts with "search on" | `catalog_domain.go:88` Options, `codex/agent_program_proxy.go:73` | :282 | asserts-oracle (Codex has `--search on`, Claude Code has no `--search`) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2.1 | The named Agent Program runs | Sub-agent runs Codex; team list says Codex | `catalog_domain.go:31-40`, `orchestrator/usecase.go:100-107` | :298 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2.2 | No Agent Program named runs the default | Runs Claude Code | `catalog_domain.go:31` | :309 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2.3 | A program that is not installed is refused | Refused "OpenCode is not installed"; nothing created | `catalog_domain.go:50`; order in `usecase.go:90-107` | :320 (`requireNothingCreated`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2.4 | A program that is not supported is refused | Refused with the exact list text; nothing created | `catalog_domain.go:36-40` | :328 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-2.5 | A default that is not installed is refused | Refused "the default agent program Claude Code is not installed"; nothing created | `catalog_domain.go:47` | :337 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3.1 | An Allowed Model of the chosen program is accepted | Runs Codex on gpt-5.5; list shows gpt-5.5 | `catalog_domain.go:54-60`, `codex/...go:79` | :349 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3.2 | A model allowed only for another program is refused | Refused "model opus is not allowed for Codex; allowed: gpt-5.5"; nothing created | `catalog_domain.go:57` | :360 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3.3 | No model named keeps the Developer's options | Runs on gpt-5.5-mini, one model only | `codex/...go:78` (strips only when a model is chosen) | :369 (counts `-m` once) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-3.4 | A program without Allowed Models refuses every model | Refused "no model may be chosen for OpenCode"; nothing created | `catalog_domain.go:54` | :380 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.1 | The chosen level is applied in the program's own terms | Codex at approve edits changes files without asking and still asks before a command; list shows approve edits | `codex/...go:23-26` | :397 | shallow: asserts the flags `-s workspace-write -a on-request`, cannot observe "asks before a command" | unclear: Codex `workspace-write` + `on-request` runs sandboxed commands without asking (ARCH §9 names this "closest mapping"); not verifiable by reading or at runtime | not run | not run | ❔ unclear | Codex unverified, owner-accepted (SPIKES.md §2) |
| AC-4.2 | The same level applies whichever program runs | Claude Code and Antigravity at approve edits: both edit without asking, both ask before a command | `claudecode/...go:38` (`acceptEdits`), `antigravity/...go:42` (`--mode accept-edits`) | :405 | asserts-oracle at flag level (stand-in ceiling) | produces-oracle (flags; real behaviour in SPIKES §1, hooks and trust unobserved) | not run | not run | ✅ conforms | — |
| AC-4.3 | No level named runs at auto | Runs at auto | `catalog_domain.go:75-82` | :413 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.4 | Exactly the Highest Permission Level is allowed | Runs at auto | `catalog_domain.go:91` uses `Exceeds` (strict) | :420 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.5 | A level above the Highest Permission Level is refused | Refused "permission level approve everything is above the highest allowed: auto"; nothing created | `catalog_domain.go:91-93` | :426 | asserts-oracle for the text; "nothing created" only counts the agent list (no worktree or queue check); closed by `orchestrator/usecase_test.go:1478-1500` (`AssertNotCalled` worktree, project, start) | produces-oracle | not run | not run | ✅ conforms | Nit N4 |
| AC-4.6 | A spawner cannot give more than its own level | Refused "…approve edits is above your own: ask every time"; nothing created | `orchestrator/usecase.go:99-107` (caller level from `IAgentRunner.Get`), `catalog_domain.go:94-96` | :453 (`requireNothingCreated`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.7 | With no level named, a spawner below auto passes on its own level | Sub-agent runs at approve edits | `catalog_domain.go:77-80` | :462 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.8 | A level the program does not offer is refused | Refused with Junie's offered list; nothing created | `catalog_domain.go:97-99`, `domain.go:84` | :444 | asserts-oracle for the text; "nothing created" weak as in AC-4.5 | produces-oracle | not run | not run | ✅ conforms | Nit N4 |
| AC-4.9 | With no level named, a program without auto runs at its highest level below auto | OpenCode runs at approve edits; list shows it | `domain.go:111` `HighestOfferedUpTo` | :435 (also checks the OpenCode rules and no `--auto`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.1 | An agent on any supported program uses the Agent Tools (outline ×5) | Helper listed under this agent; team list names every agent; Parent's Inbox holds message and Result Report | proxies' bridge wiring + `launch.go:55-60` (token always in the environment) | :485 (×5) | **shallow**: the stand-in calls `cajex orchestrator …` with `$CAJEX_AGENT_TOKEN`, which the preparer always sets. The five rows still pass if a proxy wrote no bridge config at all. Real wiring is covered only by proxy unit tables (`…_proxy_test.go`) and SPIKES | produces-oracle (config content traced in each proxy; token reaches the bridge by environment or an owner-only file, never argv) | not run | not run | 🟠 mis-asserted | PRD §7 accepts stand-ins; unit tables close the gap; Nit N5 |
| AC-5.2 | A program without Turn Reminders is degraded and marked | Team list marks the agent "no turn reminder"; tile title shows it | `agent/domain.go:308` (`TurnReminder` from capability), `agentLine` in `cmd/cajex/agent.go` | :513 (team list + CLI list); tile in `tui/agents_page_test.go:48` | asserts-oracle (split across the two tests) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.3 | A degraded agent sees a message only when it reads its Inbox | Message stays unread until the Inbox is read, then shown | OpenCode and Junie proxies write no hook | :522 (no `inbox --hook` anywhere; message read once, then empty) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.4 | A Claude Code agent is not marked degraded | No "no turn reminder" mark | `domain.go:57` capability row | :534 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.1 | A plain command shell is refused as an agent | Refused "not a supported agent program; open a Terminal for that"; no agent created | `catalog_domain.go:34-35`, `agent/usecase.go:106-` | :544 (`/bin/sh`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.2 | A supported program started by its exact place is accepted | Agent runs OpenCode; team list shows OpenCode | `usecase.go:45-52`, `catalog_domain.go:42-44` | :557 (Developer start) | asserts-oracle | produces-oracle for the Developer; **also accepted from a spawner** (see V1, orphan O1) | not run | not run | ✅ conforms (scenario), see V1 | — |
| AC-6.3 | The Developer chooses the Permission Level of a Root Agent | Root runs at approve everything | `catalog_domain.go:72-81`, `claudecode/...go:38` | :574 (list + `bypassPermissions`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.4 | A Root Agent with no level named runs at auto | Runs at auto | `catalog_domain.go:75-82` | :584 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.5 | An earlier agent on an unsupported program stays as history | Listed with program "bash", marked "unsupported program" | `agent/entity.go:44-52` `ToDomain` derivation, `agent/domain.go:308-316` | :593 (record rewritten through GORM, then new daemon; CLI + RPC) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7.1 | The picker shows installed and not-installed programs apart | Five listed; installed normal, the other three dimmed "not installed"; Claude Code and auto preselected | `tui/program_picker.go:30-44`, `tui/frame_view.go:246` | :640 (names, count of "not installed", `▌Claude Code`, `‹ auto ›`); dimming in `tui/agents_page_test.go:890` | asserts-oracle (colour asserted only at unit level, escapes are stripped in AC) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7.2 | A not-installed program cannot be confirmed | Nothing starts; picker says "Junie is not installed" | `program_picker.go:82-91` | :654 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7.3 | The first installed program is chosen when the default is not installed | Codex chosen beforehand | `program_picker.go:36-38` | :666 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-7.4 | No installed program means nothing can be started | Says "no agent program is installed"; nothing confirmable | `program_picker.go:39-40,83` | :674 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-8.1 | A program that asks about folder trust has its folder trusted first | Codex worktree marked trusted before Codex starts; no question | `codex/...go:63-70` (`-c projects={…}`, this run only) | :689 | asserts-oracle at the argument level (resolved real path) | produces-oracle; runtime acceptance by Codex is source-only (SPIKES §2) | not run | not run | ✅ conforms | Codex unverified, owner-accepted |
| AC-8.2 | A program that never asks is left alone | Nothing marked trusted for OpenCode | `opencode/...go` (no trust step) | :701 (no "trust" in args or config; no Antigravity settings file) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-8.3 | Folder Trust off marks nothing | No trust marking | `launch.go:46` `TrustFolders`, `codex/...go:61` | :713 (Codex only); Claude/Junie/Antigravity off rows are proxy unit rows | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |

### Business rules and non-functional requirements

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Status |
|----|--------|------------------------|------|------|------------|------------|--------|
| BR-1 | Permission Levels are ordered ask < edits < auto < everything | Comparison follows that order | `domain.go:36-40,141` | `agentprogram/usecase_test.go` ceiling rows | asserts-oracle | produces-oracle | ✅ conforms |
| BR-2 | A Sub-agent's level ≤ Highest and ≤ spawner's; a Root's level is the Developer's choice | No Sub-agent above either; Root uncapped | `catalog_domain.go:91-96` guarded by `!dto.Root` | usecase_test.go:100-170 | asserts-oracle | produces-oracle **for named programs only**: a spawner can still reach a launch with no level check by naming a place whose program it wrote (V1) | 🔴 violation (V1) |
| BR-3 | Program, model and level are recorded for the agent's whole life and shown in the list | Recorded and listed | `agent/domain.go:140-148,279-283` | AC-1.5, 3.1, 4.1, 4.9 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-4 | Installed-ness is decided at Daemon start | Resolved once | `usecase.go:19-40` | `usecase_test.go:193` | asserts-oracle | produces-oracle | ✅ conforms |
| BR-5 | Spawn flow order: program → model → level → existing checks; all choice checks before anything is created | Refusals create nothing; Spawn Depth first (guardrails) | `orchestrator/usecase.go:90-107` | `usecase_test.go:1478-1500` | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-1 | Spawn not slower; install state not re-checked per spawn | No per-spawn PATH lookup | `usecase.go:19` once; `Choose` calls `Check` only for an exact place | none (not testable cheaply) | no-test | produces-oracle | 🟡 partial (accepted, structural) |
| NFR-2 | A spawner can never raise a Sub-agent above its own or the Highest level; everything holding the Agent Token is owner-only and removed when the agent ends | Ceiling holds; token files 0600/0700, removed on Release | `catalog_domain.go`, `filesystem` proxy, `launch.go:62-` Release | AC-4.x, `filesystem` tests, `launch_test.go:88-92` | asserts-oracle | **diverges on the first half** through V1 (a spawner-written program runs outside the ceiling) and I2 (Developer options can loosen it); token files conform | 🔴 violation (V1) |
| NFR-3 | macOS first, Linux best-effort; existing Claude Code set-up keeps working with no new settings | Defaults reach Claude Code | `settings_domain.go:36`, `claudecode` proxy moved unchanged | AC-2.2, `claudecode/…_test.go` | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-4 | Daemon log names each agent's program and level at start, and every not-installed program at start | Log lines present | `agent/usecase.go` `slog.Info("agent started", …)`, `usecase.go:30,36` | AC-1.4 (warning only) | shallow: the "agent started" line and the not-installed info line are not asserted anywhere | produces-oracle | 🟠 mis-asserted (minor, Nit N6) |

### Out of Scope check

None of the four out-of-scope items is implemented: no per-run permission relay to the Parent Agent, no read-only plan
level, no sixth program, no installing or signing in. (Codex `-s read-only` is the Codex mapping of "ask every time",
not a plan level.)

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| O1 `internal/agentprogram/usecase.go:45-52`, `catalog_domain.go:42-44` | A Sub-agent's spawner (`cajex_spawn_agent` `program`) may name "an exact place". PRD US-06 grants exact-place only to the Developer starting an agent. The place is any executable file whose base name matches a program (`/anything/claude`). | **violation** — see V1 |
| O2 `cmd/cajex/inbox.go` bare `--hook` stays Claude Code's | Compatibility for launch files written before the upgrade; ARCH §4 names it. | undocumented in PRD, documented in ARCH; benign |
| O3 `internal/agentprogram/domain.go:75-90` display name and usual names recognised everywhere (`agy`, `opencode-cli`, "Claude Code") | Wider than "an id"; consistent with US-06 and the Aider refusal text. | benign |

## Summary

- Conforms: 38 of 40 scenarios, plus BR-1, BR-3, BR-4, BR-5, NFR-3 (the scenario count counts AC-6.2 as conforming; its code path carries V1).
- Violations: BR-2, NFR-2 (both from V1: a spawner can run an executable it wrote outside the Permission Level ceiling)
- Mis-asserted: AC-5.1 (Bridge wiring not pinned by the AC test), NFR-4 (log lines not asserted)
- Partial: NFR-1
- Gaps: none
- Unclear: AC-4.1 (Codex "asks before a command" is not verifiable; owner-accepted)
- Orphans: 3 (O1 is a violation)
- Jev: not run (would send private source to an outside service; not authorised)
- Needs James: V1 (spawner can name an exact program place); AC-4.1 wording for Codex ("approve edits" does not ask before sandboxed commands), already named in ARCH §9 as the closest mapping.

### Test consolidation vs ARCH §7 ("Never dropped")

Checked each item against the removed and the new tests (`git diff origin/main...HEAD -- '*_test.go'`):

| Item | Verdict |
|---|---|
| token / authenticate tests, caller guard, `TestHandler_EveryCallNeedsAValidAgentToken` | not touched, still present |
| depth limit refusal | kept (`spawn_domain_test` depth rows and the guardrails scenario "The depth check comes before the spawn details are checked" in the use case table) |
| frozen and rate-limit tests | not touched |
| Release path-traversal rows `""`, `..`, `a/b` | kept (`launch_test.go:90-92`) |
| task-as-option rows | kept, moved into every proxy table (`--`, `--prompt=`, `-i=`) and cover `-x`, `--auto`, `--brave`, `-c x=y`, `--dangerously-skip-permissions` |
| folder-trust failure and "untouched" rows | kept: Claude's untouched table (`claudecode/..._test.go:257-272`, eleven rows) and Antigravity's "only logged" test |
| every Permission Level ceiling row | kept: above Highest, above own, equal to own, default below auto, Highest below auto, not offered, root uncapped, nothing created (`agentprogram/usecase_test.go`, `orchestrator/usecase_test.go:1478`) |

No security-boundary test was dropped or merged away. One small loss: "a caller cannot change the settings through the
options it was given" (defensive copy of settings) had no replacement; `AgentProgramSettingsDomain.Options` and
`AllowedModels` do clone, but nothing tests it (Nit N7).
