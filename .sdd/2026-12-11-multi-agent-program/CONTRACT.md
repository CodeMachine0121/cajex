# Contract Traceability Matrix — Multi Agent Program

Reviewed sha: `bc60a650d23eb2361a1a9eb4fefc5d1d4a8a41ee` (branch `cajex/multi-agent-program`) — review ROUND 6
Round 6 (`4d0633e..bc60a65`): Antigravity trust-mark matching and Codex option tests only; no PRD clause changed, no verdict in the matrix changes.
Round 5 (`4828a82..c2d4263`): Antigravity Release cleanup and Codex `-c` key parsing only; no PRD clause changed, no verdict in the matrix changes.
Previous reviewed shas: round 5 `c2d4263e86ee3dba95b87c7103f6d4c8838477f3`, round 4 `d3d2111b079324264e28d83bb4f3f90e375bea0f`, round 3 `284ed1830e53039535ed214d92251058d7efb093`, round 2 `8986c44fadb00b7c3143b311dfe881673dd43c3e`,
round 1 `480bb576596ffffc2e92ba711b86273e8b44f1a6`.
Code changed since round 3 (`284ed18..d3d2111`): `antigravity/agent_program_proxy.go` (`Release` removes its own mark, derives
the settings path from the agent's home, keeps a failed mark as `antigravity-trusted.not-released.json`), `launch/options.go`
(`WithoutConfigOverrides` ignores quotes in the key) and their tests. No PRD, test/acceptance or AC-REPORT change since
round 2; rounds 3 and 4 re-read the clause rows below against the new code and found no clause affected.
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
opened the tests and the production code. I wrote no probe; the only thing I ran is the installed `agy`'s argument parsing under a throwaway HOME (see REVIEW-REPORT I4). I did not re-run the acceptance
suite; `AC-REPORT.md` (whole suite PASS after fix round 1, code of `beb9f33`) is used only as evidence that the tests run,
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
| AC-4.5 | A level above the Highest Permission Level is refused | Refused "permission level approve everything is above the highest allowed: auto"; nothing created | `catalog_domain.go:91-93` | :426 | asserts-oracle (round 2: now `requireRefusedSpawn` → `requireNothingCreated`, fresh rig per row; N4 resolved) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.6 | A spawner cannot give more than its own level | Refused "…approve edits is above your own: ask every time"; nothing created | `orchestrator/usecase.go:99-107` (caller level from `IAgentRunner.Get`), `catalog_domain.go:94-96` | :453 (`requireNothingCreated`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.7 | With no level named, a spawner below auto passes on its own level | Sub-agent runs at approve edits | `catalog_domain.go:77-80` | :462 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.8 | A level the program does not offer is refused | Refused with Junie's offered list; nothing created | `catalog_domain.go:97-99`, `domain.go:84` | :444 | asserts-oracle (round 2: same fix as AC-4.5) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-4.9 | With no level named, a program without auto runs at its highest level below auto | OpenCode runs at approve edits; list shows it | `domain.go:111` `HighestOfferedUpTo` | :435 (also checks the OpenCode rules and no `--auto`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.1 | An agent on any supported program uses the Agent Tools (outline ×5) | Helper listed under this agent; team list names every agent; Parent's Inbox holds message and Result Report | proxies' bridge wiring + `launch.go:55-60` | :485 (×5) | asserts-oracle (round 2): the stand-in takes the cajex program and the token only from the bridge configuration Cajex gave that program (`mcp.json` for Claude Code and Junie, the `env_vars` of Codex's `-c` overrides, `opencode.json`, the global `mcp_config.json` for Antigravity) and the row asserts the bridge command is this cajex. A missing or wrong bridge now fails the row. For OpenCode and Antigravity the token is inherited by design (SPIKES), so only the command is pinned | produces-oracle | not run | not run | ✅ conforms | round-1 mis-assertion resolved |
| AC-5.2 | A program without Turn Reminders is degraded and marked | Team list marks the agent "no turn reminder"; tile title shows it | `agent/domain.go:308` (`TurnReminder` from capability), `agentLine` in `cmd/cajex/agent.go` | :513 (team list + CLI list); tile in `tui/agents_page_test.go:48` | asserts-oracle (split across the two tests) | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.3 | A degraded agent sees a message only when it reads its Inbox | Message stays unread until the Inbox is read, then shown | OpenCode and Junie proxies write no hook | :522 (no `inbox --hook` anywhere; message read once, then empty) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-5.4 | A Claude Code agent is not marked degraded | No "no turn reminder" mark | `domain.go:57` capability row | :534 | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.1 | A plain command shell is refused as an agent | Refused "not a supported agent program; open a Terminal for that"; no agent created | `catalog_domain.go:34-35`, `agent/usecase.go:106-` | :544 (`/bin/sh`) | asserts-oracle | produces-oracle | not run | not run | ✅ conforms | — |
| AC-6.2 | A supported program started by its exact place is accepted | Agent runs OpenCode; team list shows OpenCode | `usecase.go:45-52`, `catalog_domain.go:42-44` | :557 (Developer start) | asserts-oracle | produces-oracle for the Developer (`usecase.go:48` requires `dto.Root`); a spawner naming a place is refused at `catalog_domain.go:37` (V1 resolved; AC row `A spawner naming a program's place is refused` plus a `Choose` unit row) | not run | not run | ✅ conforms | — |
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
| BR-2 | A Sub-agent's level ≤ Highest and ≤ spawner's; a Root's level is the Developer's choice | No Sub-agent above either; Root uncapped | `catalog_domain.go:96-103` guarded by `!dto.Root`; an unknown spawner level is now held to the lowest (`:72`) | usecase_test.go ceiling rows, AC-4.4 to 4.7, spawner-place row | asserts-oracle | produces-oracle (V1 closed: no spawner path reaches a launch without the level check) | ✅ conforms |
| BR-3 | Program, model and level are recorded for the agent's whole life and shown in the list | Recorded and listed | `agent/domain.go:140-148,279-283` | AC-1.5, 3.1, 4.1, 4.9 | asserts-oracle | produces-oracle | ✅ conforms |
| BR-4 | Installed-ness is decided at Daemon start | Resolved once | `usecase.go:19-40` | `usecase_test.go:193` | asserts-oracle | produces-oracle | ✅ conforms |
| BR-5 | Spawn flow order: program → model → level → existing checks; all choice checks before anything is created | Refusals create nothing; Spawn Depth first (guardrails) | `orchestrator/usecase.go:90-107` | `usecase_test.go:1478-1500` | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-1 | Spawn not slower; install state not re-checked per spawn | No per-spawn PATH lookup | `usecase.go:19` once; `Choose` calls `Check` only for an exact place | none (not testable cheaply) | no-test | produces-oracle | 🟡 partial (accepted, structural) |
| NFR-2 | A spawner can never raise a Sub-agent above its own or the Highest level; everything holding the Agent Token is owner-only and removed when the agent ends | Ceiling holds; token files 0600/0700, removed on Release | `catalog_domain.go`, `filesystem` proxy, `launch.go` Release | AC-4.x, spawner-place row, `filesystem` tests, `launch_test.go` Release rows | asserts-oracle | produces-oracle for the spawner half (V1 closed) and the token half. Round 2's I4 (Antigravity single-dash flags in the Developer's options) is resolved in round 3 (`launch/options.go` `WithoutGoFlags`, Antigravity table row for every spelling); the level is Cajex's to set for the Developer's options of all five programs for the flags SPIKES names. Not a PRD violation either way | ✅ conforms |
| NFR-3 | macOS first, Linux best-effort; existing Claude Code set-up keeps working with no new settings | Defaults reach Claude Code | `settings_domain.go:36`, `claudecode` proxy moved unchanged | AC-2.2, `claudecode/…_test.go` | asserts-oracle | produces-oracle | ✅ conforms |
| NFR-4 | Daemon log names each agent's program and level at start, and every not-installed program at start | Log lines present | `agent/usecase.go` "agent started"; `agentprogram/usecase.go:36` "agent program not installed" | `agent/usecase_test.go` `TestAgentUseCase_Start_LogsTheAgentProgramAndLevel` (asserts `program=junie permission_level=approve_edits`); `agentprogram/usecase_test.go:233-234` | asserts-oracle (unit level; N6 resolved) | produces-oracle | ✅ conforms |

### Out of Scope check

None of the four out-of-scope items is implemented: no per-run permission relay to the Parent Agent, no read-only plan
level, no sixth program, no installing or signing in. (Codex `-s read-only` is the Codex mapping of "ask every time",
not a plan level.)

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| O1 `internal/agentprogram/usecase.go:48`, `catalog_domain.go:37` | Exact place for a spawner. | **resolved** (round 2): only a Root Agent may name a place; a spawner is refused with the supported-program list |
| O2 `cmd/cajex/inbox.go` bare `--hook` stays Claude Code's | Compatibility for launch files written before the upgrade; ARCH §4 names it. | undocumented in PRD, documented in ARCH; benign |
| O4 `antigravity/agent_program_proxy.go` `Release`, `orchestrator/launch.go` Release, `IAgentProgramProxy.Release` | On agent end the Antigravity folder Cajex added to `trustedWorkspaces` is taken out again. Not in the PRD; ARCH still says "`Release` unchanged" although the interface gained a method. Not out of scope; it answers round-1 N1. | benign for the contract. Round 3: ARCH.md updated (N11 resolved); the lock flaw (I5) is fixed, one new Important remained in the same code (I6: two agents ending at once in one folder can leave the entry behind); resolved in round 4 |
| O3 `internal/agentprogram/domain.go:75-90` display name and usual names recognised everywhere (`agy`, `opencode-cli`, "Claude Code") | Wider than "an id"; consistent with US-06 and the Aider refusal text. | benign |

## Summary

- Scenarios: 40 of 40 conform (AC-4.1 stays `unclear` for Codex's wording, owner-accepted, counted at flag level as in round 1).
- Business rules BR-1 to BR-5: all conform (round-1 violation of BR-2 closed).
- NFRs: NFR-1 partial (structural, accepted); NFR-2, NFR-3, NFR-4 conform.
- Violations: none. Mis-asserted: none (AC-5.1 and NFR-4 of round 1 fixed).
- Unclear: AC-4.1 (Codex "asks before a command" cannot be verified by reading; owner-accepted, SPIKES §2).
- Orphans: 4 (O1 resolved; O4 new, benign for the contract).
- Jev: not run (would send private source to an outside service; not authorised).
- Needs James: AC-4.1 wording for Codex (unchanged, ARCH §9). Round 3's review finding I6 is resolved in round 4; review findings are not PRD clauses and decide the review verdict, not conformance.

### Round 4 (d3d2111)

- All 40 scenarios, BR-1 to BR-5 and NFR-2 to NFR-4 still conform; no violation, no mis-asserted test. The range touches
  only Antigravity's trust release and the Codex `-c` key matching. No acceptance scenario asserts either beyond AC-8.x
  (trust marked / not marked; Antigravity rows are unit rows), and AC-8.2 (nothing for OpenCode) is untouched.
- AC-1.6 / AC-3.3: the key matching now removes quote characters before comparing; `--search on` and `-m gpt-5.5-mini` are not
  `-c` overrides and stay. Unit row added for `"approval_policy"=never` and `'sandbox_workspace_write'.network_access`.
- O4 (Antigravity Release): round 3's I6 is resolved (own mark removed under the lock; six concurrent Releases in one folder
  end with the Developer's entries only, `-race` clean). Two small Nits remain in the same code (REVIEW-REPORT N19, N20-N21),
  none a PRD clause.
- Consolidation (ARCH §7): round 4 removed one line from a test on purpose (`os.RemoveAll(first.AgentFilesFolder)` between two
  Releases, which hid I6) and added three rows (concurrent shared-folder Release, a not-released mark no longer holds a
  folder, a mark naming another settings file is never followed). No security-boundary test dropped.

### Round 3 (284ed18)

- All 40 scenarios, BR-1 to BR-5 and NFR-2 to NFR-4 still conform; no violation, no mis-asserted test. The code changed
  only inside the proxies' option stripping and Antigravity's trust handling, which no acceptance scenario asserts
  beyond AC-8.x (trust marked / not marked) — those rows are unaffected (AC-8.2 still checks no Antigravity settings file
  for OpenCode; the Antigravity trust rows are unit rows).
- AC-1.6 / AC-3.3 (the Developer's options reach Codex, model counted once): re-read against the new Codex strip list
  (`-p/--profile`, `-c` of four keys added): `--search on` and `-m gpt-5.5-mini` are not touched.
- Consolidation (ARCH §7): round 3 only added rows (`WithoutGoFlags`, `WithoutConfigOverrides`, `BeforeEndOfOptions`,
  `WithoutLists`, shared-folder and concurrent Release, unwritable mark); the Release row that expected the folder to go
  when the proxy fails was changed on purpose to expect it kept (`launch_test.go`). No security-boundary test dropped.

## Round history

| Item | Round 2 | Round 3 | Round 4 |
|---|---|---|---|
| O4 / N11 ARCH said Release unchanged | open (Nit) | resolved (`ARCH.md` rows for `IAgentProgramProxy.Release` and the preparer) | - |
| NFR-2 note on I4 | open | resolved | - |
| O4 I6 (two agents ending at once in one folder leave the entry) | n/a | open (Important in REVIEW-REPORT) | resolved in round 4 |

### Round 1 items

| Round-1 item | Round 2 |
|---|---|
| V1 / O1 spawner can name a place (BR-2, NFR-2) | resolved: `catalog_domain.go:37`, `usecase.go:48`, AC row and unit row |
| AC-5.1 shallow (bridge not pinned) | resolved: the stand-in reads the bridge from each program's own configuration |
| NFR-4 log lines not asserted | resolved: two unit assertions |
| AC-4.5 / AC-4.8 "nothing created" weak (N4) | resolved: `requireNothingCreated` |
| AC-4.1 Codex wording (unclear) | unchanged, owner-accepted |
| NFR-1 no test | unchanged, accepted (structural) |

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

No security-boundary test was dropped or merged away in round 2 either. Round 2 only added rows (spawner place, bypass flags per
program, first backup kept, Release, Antigravity empty-object answer, attached short options) and replaced the "replace the
backup" failure row by "a backup that cannot be made". Still open: "a caller cannot change the settings through the options it
was given" (defensive copy) has no test (Nit N7).
