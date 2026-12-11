# Review Report — Multi Agent Program (round 3)

Reviewed sha: `284ed1830e53039535ed214d92251058d7efb093` (branch `cajex/multi-agent-program`)
Previous reviewed shas: round 2 `8986c44fadb00b7c3143b311dfe881673dd43c3e`, round 1 `480bb576596ffffc2e92ba711b86273e8b44f1a6`
Scope: `git diff origin/main...HEAD` against `ARCH.md` and `.sdd/REVIEW.md`; round 3 focus is `git diff 8986c44..284ed18`
(code in `launch/options.go`, the five proxies, `antigravity/agent_program_proxy.go`, `orchestrator/launch.go` and their tests;
`ARCH.md` and `docs/progress.md` updated). No acceptance test and no PRD change in this range.
Reviewer: review-agent, a fresh context that did not write the code. The implementer also wrote the acceptance tests, so the
tests were judged against the PRD, not against the code (see `CONTRACT.md`).
Companion: `CONTRACT.md`.

Method: integration/bug pass, then security pass. Sensitive paths are touched, so the pull request stays High risk under
`.sdd/REVIEW.md`. No source code left this machine (Jev not used). I ran the unit tests of the changed packages with `-race`
(pass) and the gates listed under "Local verification".

## History (rounds 1 and 2)

Round 1 findings: I1 (spawner could name an executable place) resolved in round 2; I2 (Developer options loosen the level)
partly resolved in round 2, resolved in round 3 (see I4); I3 (Antigravity backup lost) resolved in round 2; N1 to N10 resolved
or addressed in round 2 (N7 test at `internal/agentprogram/usecase_test.go:303`; N8 documented in `docs/progress.md:143`, PR.md
must repeat it).

| Round-2 finding | Round 3 |
|---|---|
| **I4** Antigravity single-dash / `=value` flags in Developer options loosen the level | **Resolved.** `antigravity/agent_program_proxy.go:~190` now uses `BeforeEndOfOptions().WithoutGoFlags(values{mode,settings}, switches{dangerously-skip-permissions, approve-for-me})`, and model too when chosen. `launch/options.go:97-118` `WithoutGoFlags` strips one or two dashes, `name=value`, value options consume the next word (even one starting with `-`, as Go's `flag` does), switches do not; exact-name match so `--modes` stays; a lone `-` and `--` pass through; `---x` is kept (the program rejects it). Unit rows cover `-mode auto`, `--mode=plan`, `-yolo`, `--yolo=true`, `--modes`, `-`; the Antigravity table row covers every spelling. |
| **I5** `Release` edits the shared settings file without the lock | **Resolved.** `Release` takes `p.mutex` (`:196-198`); `addedForAnotherAgent` and `editTrusted` take no lock themselves, so there is no re-entry or deadlock. Test "agents starting and ending at once lose no entry" passes under `-race`. A related race remains, see I6. |
| N8 Codex `--dangerously-bypass-hook-trust` | PR text only (lead); documented in `docs/progress.md:143`. |
| N11 ARCH says `Release` unchanged | **Resolved** (`ARCH.md` rows for the interface method and the preparer). |
| N12 two agents on one folder / folder trusted by hand | **Mostly resolved**: `Added` flag + cross-agent mark scan keeps the entry for the other live agent, and a folder already listed that no mark owns is left alone. A hand-trusted folder after Cajex added it is still removed (indistinguishable), accepted. New race: I6. |
| N13 mark/Release failure paths | **Partly resolved.** Mark is written before the entry, and only a folder whose mark was written is trusted (test "a folder whose mark cannot be written is not trusted"). `launch.go:72-76` now keeps the folder when the proxy's `Release` fails. But nothing ever retries, see N16. |
| N14 denylist coverage | **Mostly resolved.** Added: Claude Code `--allowedTools`/`--allowed-tools` (list), `--settings`, `--permission-prompt-tool`; Codex `-p/--profile` and `-c`/`--config` overrides of `approval_policy`, `sandbox_mode`, `sandbox_workspace_write.*`, `profile`, `profiles.*` in all four spellings. Still open, owner's smoke test: other programs' own config-file permission settings (`docs/progress.md` says so), Claude `--add-dir`, quoted TOML keys in Codex `-c`. |
| N15 bare `--` in Developer options | **Resolved.** `BeforeEndOfOptions` in all five proxies drops `--` and everything after it (tighter, never looser). |

## Findings

### Important

**I6. Two agents ending at the same time in one folder leave the folder trusted for good.**
(security check: "stale marks", "Release under mutex", "concurrent agents")
- `internal/infrastructure/agentprogram/antigravity/agent_program_proxy.go:210` (`Release` keeps the entry while
  `addedForAnotherAgent` finds another agent's mark) with `internal/orchestrator/launch.go:77` (the folder, and so the
  mark, is removed only after the proxy's `Release` has returned and the mutex is free).
- Failing scenario: two Root Agents on Antigravity in one project folder `F` (agent A added the entry, B was marked by A's
  mark). `StopAll` (or both programs exiting together): waiter A takes the mutex, sees B's mark, keeps the entry, unlocks;
  waiter B, already blocked on the mutex, takes it before A's `RemoveDirectory` has run, still sees A's mark on disk, keeps
  the entry too. Both folders are then removed. `F` stays in the Developer's `trustedWorkspaces` with no mark naming it, so
  no later `Release` ever takes it back. The unit test only passes because it calls `os.RemoveAll(first.AgentFilesFolder)`
  between the two `Release` calls (`agent_program_proxy_test.go`, "two agents in one folder keep it trusted until the last
  one ends"), which is not what the production code does; the concurrent test uses a different folder per agent.
- Fix direction: have `Release` remove its own `antigravity-trusted.json` before unlocking (the mark is then gone when the next
  `Release` scans, whatever the order of the folder removals), and add a test with two agents in one folder released
  concurrently (or without the explicit `RemoveAll`) ending with only the Developer's entries.

### Nit

- **N8 (PR text only).** `--dangerously-bypass-hook-trust` trade-off for Codex: lead carries it into PR.md.
- **N16 (was part of N13).** Nothing retries a failed Release. `launch.go` now keeps the folder, but `RecoverInterrupted`
  (`agent/query_usecase.go:149`) only releases agents still active, so a finished agent's kept folder, with its `Added`
  mark, stays. Every later agent in the same folder then finds that stale mark in `addedForAnotherAgent`, is marked `Added`
  itself, and its own `Release` always sees the stale mark and keeps the entry: the folder is trusted permanently. Needs a
  failed Release (malformed settings file, permissions) to start; error path only. Either retry kept folders at Daemon
  start or let the mark carry the agent id and ignore marks of agents that have ended.
- **N17.** `Release` edits the file named inside the mark (`mark.Settings`), read from the agent's files folder. Anything that
  can write that folder (same user, e.g. a prompt-injected agent) can make the Daemon edit another JSON file's
  `trustedWorkspaces` key at its next Release. Same-user, so no new capability (the agent could edit the file itself);
  deriving the path from `dto.Environment` / home instead of the mark would remove the indirection.
- **N18.** Claude Code `--allowedTools`/`--allowed-tools` is stripped with every word up to the next option; a Developer
  value that itself starts with `-` is not part of the list and stays as a stray option (harmless). Codex `-c` with quoted
  TOML keys (`-c '"sandbox_mode"=...'`) would not match; Codex is unverified at runtime anyway.

### Pre-existing

- **P1.** `claudecode.FolderTrustProxy` on `origin/main` replaced its backup on each change (the I3 behaviour); the shared
  `settingsfile.Edit` now keeps the first backup for Claude's file too, which is the better behaviour.
- **P2.** The Agent Token reaches each agent through its environment, readable by processes of the same user. Unchanged by
  this branch, as the PRD states.

## Security pass, item by item

| Check | Result |
|---|---|
| Agent Token never on argv | **Pass.** Unchanged: Claude and Junie keep it in an owner-only `mcp.json`; Codex passes variable names; OpenCode and Antigravity inherit it. The trust mark holds a settings path, a folder and `Added`, no token, written through `IPrivateFileProxy` (0600). |
| Token only in owner-only files | **Pass.** Every launch file goes through `IPrivateFileProxy`. A folder is now kept (not removed) when a proxy's `Release` fails, so launch files with a token (Antigravity has none; its folder holds only the mark) may stay: only Antigravity's `Release` can fail, and its folder holds no token. The token is no longer accepted once the agent ends. |
| Global edits backed up before the first change, idempotent | **Pass.** Unchanged since round 2 (`O_EXCL` backup; `slices.Equal` / decoded comparison; second Prepare and an unmarked Release write nothing). |
| No test writes to the owner's real config | **Pass.** New tests use `newHome`/`t.TempDir()`; the concurrent test and the unwritable-mark test run in temp homes; acceptance harness keeps HOME and friends redirected. |
| Permission Level ceiling cannot be bypassed | **Pass for the flags SPIKES names** (I4 resolved). Checked `WithoutGoFlags`: one/two dashes, `=value`, `-mode` consuming the next word including `--x`-looking words, switches never consuming, `--modes` and `--braver`-style prefixes kept, `--` terminator cut before stripping, a value that starts with `-`, empty option (`""` kept, harmless), `-mode=` (stripped), `-` kept, `---mode` kept (program rejects it). `WithoutConfigOverrides`: `-c k=v`, `--config k=v`, `-c=k=v`, `--config=k=v`, `-ck=v`, spaces around the key, dotted keys under a wanted key; a `-c` whose value is another key stays together with its value. Claude `--settings` stripped (Developer's would replace Cajex's hooks). OpenCode strips `-auto`, `--auto`, `-model`, `--model`, `-m` (attached `-mgpt` too). Junie keeps double-dash only (SPIKES). Open items are N14's remainder, not new holes. |
| Task can never be read as an option | **Pass.** Task stays `-- <task>` (Claude Code, Codex), `--prompt=<task>`, `-i=<task>`; `BeforeEndOfOptions` stops a Developer `--` from turning Cajex's flags into the task. |
| Antigravity trust mark | Ordering (mark before entry): **Pass**, a failed mark means no entry; `Added` is true only when Cajex adds it or another mark already owns it; Release under the mutex: **Pass** (I5); a hand-trusted folder that Cajex did not add is left alone: **Pass**; trusted by hand after Cajex added: removed (accepted). Cross-agent scan reads only `antigravity-trusted.json` in sibling folders (no other file, no token), errors count as "no other mark". Races: **I6**. Stale marks: **N16**. Preparer keeps the folder when Release fails: **Pass** (unit row asserts `RemoveDirectory` not called). |
| Release path | Called on every exit path as in round 2 (failed start, failed record write, normal end and Stop, interrupted agents at Daemon start). Unchanged. |
| No agent-facing procedure was added | **Pass.** |

## Integration / bug pass

- `IAgentLaunchPreparer.Release` and `IAgentProgramProxy.Release` signatures consistent across callers and mocks; the
  proxy's `Release` now runs before the folder removal and its failure keeps the folder (test updated deliberately).
- `launch.Options` helpers return fresh slices (`BeforeEndOfOptions` copies; `Without*` build `kept`), so the Developer's
  settings slice is not aliased into the proxy's arguments.
- Rules (`.claude/rules`): no static helper or factory added, `launch.Options` methods are behaviour on the data;
  `addedForAnotherAgent` and `editTrusted` are each shared by two public methods; mock embeds `mock.Mock`.
- Docs follow the code (`ARCH.md`, `docs/progress.md`). Codex is not verified at runtime (SPIKES §2); accepted by the owner.

## Local verification (run by review-agent)

Run by review-agent on 284ed1830e53039535ed214d92251058d7efb093 (macOS):

| Command | Result |
|---|---|
| `go build ./... && go vet ./...` | pass |
| `go test -race ./internal/infrastructure/agentprogram/... ./internal/orchestrator/...` | pass |
| `go test ./...` | pass (every package ok) |
| `go test -tags acceptance ./test/acceptance/...` | pass (ok test/acceptance 358.9s; re-run by review-agent with `-count=1`: ok 374.7s) |

`golangci-lint run` and full `go test -race ./...` were reported green by imple-agent on the same sha and not re-run here.
The green suite does not cover I6: no test ends two agents of one folder concurrently.

## Verdict

All 40 PRD scenarios and BR-1 to BR-5, NFR-2 to NFR-4 conform; no acceptance row fails. Round 2's two Important findings
(I4, I5) are resolved. One Important finding remains (I6: concurrent Release of two agents in one folder leaves the folder
trusted permanently; the shared-folder unit test hides it by removing the first folder between the calls). Fix is small: remove
the agent's own mark inside `Release`, and test the concurrent case.

Verdict: FAIL
