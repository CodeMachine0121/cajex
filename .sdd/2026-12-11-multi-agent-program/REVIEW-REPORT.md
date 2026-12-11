# Review Report — Multi Agent Program (round 2)

Reviewed sha: `8986c44fadb00b7c3143b311dfe881673dd43c3e` (branch `cajex/multi-agent-program`)
Previous reviewed sha (round 1): `480bb576596ffffc2e92ba711b86273e8b44f1a6`
Scope: `git diff origin/main...HEAD` read against `ARCH.md` and `.sdd/REVIEW.md`; round 2 focus is
`git diff 480bb57..8986c44` (code commits `9669686`, `b17a5c0`, `122383e`, `beb8fea`, `0e6d878`, `beb9f33`; `fc24d7d` and
`8986c44` are docs only).
Reviewer: review-agent, a fresh context that did not write the code. The implementer also wrote the acceptance tests, so the
tests were judged against the PRD, not against the code (see `CONTRACT.md`).
Companion: `CONTRACT.md` (clause matrix, orphans, test-consolidation check).

Method: integration/bug pass, then security pass. Sensitive paths are touched (`internal/orchestrator/**`,
`internal/agent/**`, `cmd/cajex/daemon.go`), so the pull request stays High risk under `.sdd/REVIEW.md`. I did not run the
unit or acceptance suites (placeholder below). One probe of my own: the installed `agy` was started with a throwaway `HOME`
and three bad flags to see how it parses its arguments (no sign-in, no network, no file of the owner touched); the result is
the evidence for I4. No source code left this machine (Jev not used).

## Round 1 history

| Round-1 finding | Round 2 |
|---|---|
| I1 spawner can run any executable it can write (named a place) | **Resolved.** `internal/agentprogram/catalog_domain.go:37` refuses any program text with a `/` unless `dto.Root`; `usecase.go:48` only calls the place check for `dto.Root`. `Root` is set in one production site, `internal/agent/usecase.go:109` (Developer `StartAgent`, not agent-reachable). Evidence: unit row "a spawner may not name a program's place, even an executable one", AC row `A spawner naming a program's place is refused` (asserts the exact refusal and that the written program never ran). |
| I2 Developer options can loosen the level | **Partly resolved, see I4 (still Important).** Per-program bypass switches are now stripped (`launch.Options.WithoutSwitches`); one program, Antigravity, can still be loosened through its single-dash forms. |
| I3 Antigravity backup lost after the second edit | **Resolved.** `settingsfile/json_file.go:86-98` creates the backup with `O_EXCL`; a backup already there is kept. Unit row "the first backup is kept through later changes" asserts the original content after two edits. |
| N1 trusted folders never removed | **Addressed** by the new Release path, which has its own findings (I5, N12, N13). |
| N2 Antigravity hook with no token printed nothing | Resolved (`cmd/cajex/inbox.go` `fail` answers `{}`; test asserts stdout `{}` and exit 0 for no token and bad token). |
| N3 `Without` boolean flags and attached short form | Resolved (`Without` handles `-nVALUE`; boolean flags moved to `WithoutSwitches`; rows exist). The Go single-dash long form is not covered, see I4. |
| N4 AC-4.5/4.8 weak "nothing created" | Resolved (`requireRefusedSpawn`). |
| N5 AC-5.1 shallow | Resolved (stand-in reads the bridge from each program's own configuration; asserts the bridge command is this cajex). |
| N6 log lines not asserted | Resolved (`TestAgentUseCase_Start_LogsTheAgentProgramAndLevel`; `agentprogram/usecase_test.go:233-234`). |
| N7 no test that a caller cannot change settings through returned options | **Resolved** — `internal/agentprogram/usecase_test.go:303` `TestAgentProgramSettingsDomain_CannotBeChangedThroughWhatItGives` (corrected by review-agent). |
| N8 Codex `--dangerously-bypass-hook-trust` trade-off | **Resolved in docs** — `docs/progress.md:143`; the lead carries it into PR.md (corrected by review-agent). |
| N9 empty spawner level treated as auto | Resolved (`catalog_domain.go:72` now lowest level). |
| N10 OpenCode model in options not stripped | Resolved (`opencode/agent_program_proxy.go` strips `-m`/`--model` when a model is chosen; table row exists). |

## Findings

### Important

**I4. Antigravity: the Developer's options can still loosen the level through Go's single-dash flag forms.**
(security check: "Developer options with bypass flags for each of the five programs")
- `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:172` strips `--mode`,
  `--dangerously-skip-permissions`, `--approve-for-me` (and, at ask every time, `--settings`) but only in the double-dash
  spelling. `SPIKES.md` §1 records that `agy` parses with Go's `flag` package, which accepts one or two dashes for every flag.
  I confirmed it on the installed build with a throwaway `HOME`: `agy -dangerously-skip-permissions=maybe` fails with
  `invalid boolean value "maybe" for -dangerously-skip-permissions` (the flag is known), `agy -mode=bogus` reaches
  `unrecognized --mode value "bogus"` (known), `agy -nosuchflag` fails with `flags provided but not defined`.
- Failing scenario: `cajex daemon start --program-args 'antigravity=-dangerously-skip-permissions'`, then a lead spawns an
  Antigravity Sub-agent at ask every time (or approve edits). `Without("--mode")` and
  `WithoutSwitches("--dangerously-skip-permissions", …)` do not match `-dangerously-skip-permissions`, so the argument list is
  `… -dangerously-skip-permissions --settings {"agentMode":"default"} -i=task`. A boolean flag has no later argument that
  overrides it, so the agent runs with every permission check off while the team list says ask every time. The same hole
  exists for `-mode=auto` at ask every time (the level is given as `--settings`, and no later `--mode` overrides the earlier
  one) and for `-settings=…`. The other four programs are not documented to accept single-dash long flags (SPIKES lists only double-dash
  spellings for them; Codex's are clap-style), so I did not grade them; the owner's smoke test should try one.
- Fix direction: for Antigravity, strip each name in both spellings (`-name`, `--name`, with `=value`), or normalise the
  option's leading dashes before comparing; add one table row per spelling (`-dangerously-skip-permissions`, `-mode`,
  `-mode=auto`, `-settings`).
- The Developer is trusted, so this is graded on the promise the code makes ("the level is Cajex's to set").

**I5. Antigravity `Release` edits the shared settings file without the mutex, so a concurrent Prepare or Release loses an
update.** (security check: "Release being called on every exit path", "concurrent agents")
- `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:191-205` (`Release`) and `:210` (`editTrusted`):
  `Prepare` holds `p.mutex` for the whole call (`:103-104`, "serialises the edits of the global files"); `Release` takes no
  lock. `settingsfile.JSONFile.Edit` reads, then writes a temporary file and renames it, with no file lock.
  `Release` runs from each agent's waiter goroutine (`internal/agent/usecase.go:289`), concurrently with new spawns and with
  other agents' ends.
- Failing scenario 1 (leak): `StopAll` with agents A and B, both on Antigravity, both marked. Both waiters call `Release`;
  both read `["/x","A","B"]`; one writes `["/x","B"]`, the other (last rename) writes `["/x","A"]`. B's folder stays trusted
  in the Developer's global file for good, which is what the Release path exists to prevent.
- Failing scenario 2 (live agent loses trust): agent A ends while agent C is being prepared; `Release` reads `["/x","A"]`,
  `Prepare` reads the same, adds C, renames `["/x","A","C"]`; `Release` then renames `["/x"]`. C is running in a folder that
  is no longer trusted (Antigravity may ask at its next start in that folder).
- Fix direction: take `p.mutex` in `Release` (and keep `editTrusted` the only writer), and add a test that runs Prepare and
  Release for many agents concurrently under `-race` and ends with only the Developer's entries.

### Nit

- **N8 (PR text only).** Already named in `docs/progress.md:143`; PR.md must repeat it (lead).
- **N11.** `ARCH.md` still says `Release` is unchanged (the preparer row of the component table, line 123) although
  `IAgentProgramProxy` gained `Release` and `IAgentLaunchPreparer.Release` now takes a `LaunchDto`. The rules say docs follow
  the code. ARCH is owned by main-agent.
- **N12.** Two agents on the same folder (two Root Agents started in one project folder): the first to add the folder holds
  the only mark (`antigravity/agent_program_proxy.go:149-163`); the second finds it already listed and writes none. When the
  first agent ends, `Release` removes the folder while the second still runs (trust checked again only at its next start).
  A count of marks per folder, or removing only when no live agent remains in the folder, would avoid it. A folder the
  Developer trusts by hand after Cajex added it is also removed (same string, cannot be told apart).
- **N13.** The mark is written only after the trust edit succeeded and only logged on failure (`:163`); if the mark cannot be
  written the trust is never taken back. If `Release` itself fails, `launch.go:72-74` still removes the folder, so the mark is
  gone and the entry stays for good (logged once). Both are error paths of a best-effort step; leaving the folder in place when
  the proxy's `Release` failed would let the next daemon start retry (`RecoverInterrupted` does not, since the record is
  already final). Low value, listed for completeness.
- **N14.** Denylist coverage is limited to flags the specs document. Not stripped and able to loosen at lower levels:
  Codex `-c approval_policy=…` / `-c sandbox_mode=…` / `--profile`, Claude Code `--allowedTools` and a Developer `--settings`
  (the Developer's comes after Cajex's own `--settings`, so it can also replace the hooks and bridge settings), OpenCode and
  Junie flags that SPIKES does not cover. Owner's smoke test of the real programs should look at these.
- **N15.** A `--` in a program's Developer options makes everything after it positional: Cajex's level, model and task
  flags are then read as prompt text, so the agent runs at the program's default level (tighter, not looser, for the five
  programs here) while the list records the chosen level. Developer-only and not a loosening; refusing a bare `--` in
  `NewAgentProgramSettingsDomain` would make it a start-up error.

### Pre-existing

- **P1.** `claudecode.FolderTrustProxy` on `origin/main` replaced its backup on each change (the I3 behaviour); the shared
  `settingsfile.Edit` now keeps the first backup for Claude's file too, which is the better behaviour.
- **P2.** The Agent Token reaches each agent through its environment, readable by processes of the same user. Unchanged by
  this branch, as the PRD states.

## Security pass, item by item

| Check | Result |
|---|---|
| Agent Token never on argv | **Pass.** Unchanged since round 1: Claude and Junie keep it inside an owner-only `mcp.json`; Codex passes variable names (`env_vars`); OpenCode and Antigravity inherit it. The new trust mark (`antigravity-trusted.json`) holds a settings path and a folder, no token, and goes through `IPrivateFileProxy` (0600). |
| Token only in owner-only files | **Pass.** Every launch file goes through `IPrivateFileProxy`; the folder is removed after the proxy's `Release` (path-traversal rows kept). |
| Global edits backed up before the first change | **Pass** (I3 resolved). The backup is created with `O_EXCL` before the temporary file is written; the content kept is the one before Cajex's first change. Edge: a file Cajex had to create has no original, so the first backup of a later edit holds Cajex's own content (harmless). |
| Global edits idempotent | **Pass.** `putEntry` compares decoded values, `editTrusted` compares the lists with `slices.Equal`; a second Prepare writes nothing, and `Release` of an unmarked agent writes nothing. A missing settings file is not created by `Release` (nothing changed, nothing written). |
| No test writes to the owner's real config | **Pass.** New tests use `t.TempDir()` homes (`newHome`, `filesystem.NewPrivateFileProxy()` over temp folders); the acceptance harness keeps `HOME`, `CODEX_HOME`, `JUNIE_HOME`, `XDG_CONFIG_HOME` redirected; the Antigravity stand-in reads `$HOME/.gemini/...` of the throwaway home. My own `agy` probe used a throwaway `HOME`. |
| Permission Level ceiling cannot be bypassed | **Fail (I4).** By level arguments and by naming a place it now holds (I1 closed; unknown spawner level is the lowest, `catalog_domain.go:72`). Stripped lists against SPIKES: Claude Code `--permission-mode`, `--dangerously-skip-permissions`, `--allow-dangerously-skip-permissions`; Codex `-s/--sandbox`, `-a/--ask-for-approval`, `--approve-for-me`, `--dangerously-bypass-approvals-and-sandbox` (plus `--yolo`, `--full-auto`, `--not-so-yolo`); Junie `--brave`; OpenCode `--auto`; Antigravity `--mode`, `--dangerously-skip-permissions`, `--approve-for-me`, `--settings` (ask level only) — complete for the spellings SPIKES names, except Antigravity's single-dash spellings. `launch.Options.Without` / `WithoutSwitches`: no off-by-one (a value-taking option at the end is dropped alone; a switch never swallows the next word); `--name=value` and `-nVALUE` handled; `--models`/`--braver` stay; a name that is a prefix of a longer option is not matched. `--` terminator: see N15. |
| Task can never be read as an option | **Pass.** Unchanged: `-- <task>` (Claude Code, Codex), one-word `--prompt=<task>` (OpenCode, Junie), `-i=<task>` (Antigravity). The new stripping runs on the Developer's options only, never on the task. |
| Release path | **Called on every exit path:** failed `Start` and failed record write (`agent/usecase.go:191`, named `err` result so the shadowed `err` of the record write still reaches the defer), normal end and Stop (`:289`, before `done` closes), and interrupted agents at Daemon start (`query_usecase.go:149`). A failed `Prepare` has no Release, correct since Antigravity fails before it trusts anything. Concerns: I5 (no lock), N12, N13. An agent of an unsupported program only has its folder removed. |
| No agent-facing procedure was added | **Pass.** `AgentProgramService` is still Developer-only; `StartAgent` (exact place, Root level) still Developer-only; `Release` is internal. |

## Integration / bug pass

- `IAgentLaunchPreparer.Release` now takes the whole `LaunchDto`; every caller and the mock were updated, and
  `AgentLaunchPreparer.Release` still validates the id before touching the file system and runs the proxy's `Release`
  before removing the folder (unit row asserts the order). The proxy error and the removal error are joined, the folder
  goes either way.
- `launch.Options.Without` rewrite: `attached` only applies to a two-character `-x` name, so `-s`/`-a`/`-m` strip `-sread-only`,
  `-mgpt`; no double-dash name can match as a prefix of another (`--model` vs `--models`, tested).
- Dependency direction and rules (`.claude/rules`) hold for the new code: `trustMarkVo` is a data struct, `editTrusted` is
  shared by two public methods (`Prepare`, `Release`), proxies import `orchestrator` interfaces and not the reverse, the
  mock embeds `mock.Mock`. No `Helper`/`Manager` names, no static factories.
- Docs of the round-2 change are updated (`README.md`, `docs/progress.md`, `docs/tech-stack.md`, `AC-REPORT.md`), except
  `ARCH.md` (N11).
- Codex is not verified at runtime; `SPIKES.md` §2 and its closing note say so plainly. Accepted by the owner and not held
  against the verdict, as are the owner's later checks of Antigravity, OpenCode and Junie.

## Local verification (run by review-agent)

Run by review-agent on 8986c44fadb00b7c3143b311dfe881673dd43c3e (macOS):

| Command | Result |
|---|---|
| `go build ./... && go vet ./...` | pass |
| `go test ./...` | pass (every package ok) |
| `go test -tags acceptance ./test/acceptance/...` | pass (`ok test/acceptance 367.3s`) |

`golangci-lint run` and `go test -race ./...` were reported green by imple-agent on the same sha and not re-run here.
Once I5 is fixed, `go test -race` should cover a concurrent Prepare/Release case.

## Verdict

All 40 PRD scenarios and BR-1 to BR-5, NFR-2 to NFR-4 conform; no acceptance row fails according to `AC-REPORT.md`; of the three round-1 Important findings, I1 and I3 are resolved and I2 only in part. Two Important findings remain: I4 (Antigravity's
single-dash flags in the Developer's options bypass the level) and I5 (Antigravity `Release` edits the shared settings file
without the lock, so concurrent ends leak or drop trusted folders). A second round of fixes should also pick up N11.

Verdict: FAIL
