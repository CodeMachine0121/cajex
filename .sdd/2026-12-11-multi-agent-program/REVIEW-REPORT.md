# Review Report — Multi Agent Program (round 4)

Reviewed sha: `d3d2111b079324264e28d83bb4f3f90e375bea0f` (branch `cajex/multi-agent-program`)
Previous reviewed shas: round 3 `284ed1830e53039535ed214d92251058d7efb093`, round 2 `8986c44fadb00b7c3143b311dfe881673dd43c3e`, round 1 `480bb576596ffffc2e92ba711b86273e8b44f1a6`
Scope: `git diff origin/main...HEAD` against `ARCH.md` and `.sdd/REVIEW.md`; round 4 focus is `git diff 284ed18..d3d2111`
(`antigravity/agent_program_proxy.go`, `launch/options.go` and their tests). No acceptance test, PRD or ARCH change in this range.
Reviewer: review-agent, a fresh context that did not write the code. The implementer also wrote the acceptance tests, so the
tests were judged against the PRD, not against the code (see `CONTRACT.md`).
Companion: `CONTRACT.md`.

Method: integration/bug pass, then security pass. Sensitive paths are touched, so the pull request stays High risk under
`.sdd/REVIEW.md`. No source code left this machine (Jev not used). In round 4 I only ran `go build ./...`, `go vet` and
`go test -race -count=1` of the agentprogram and orchestrator packages (all pass); the acceptance suite is run by the lead.

## History (rounds 1 to 3)

Round 1 findings: I1 (spawner could name an executable place) resolved in round 2; I2 (Developer options loosen the level)
partly resolved in round 2, resolved in round 3 (see I4); I3 (Antigravity backup lost) resolved in round 2; N1 to N10 resolved
or addressed in round 2 (N7 test at `internal/agentprogram/usecase_test.go:303`; N8 documented in `docs/progress.md:143`, PR.md
must repeat it).

Round 2 findings, as judged in round 3:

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


Round 3 findings, as judged in round 4:

| Round-3 finding | Round 4 |
|---|---|
| **I6** two agents ending together in one folder leave it trusted for good | **Resolved.** `Release` (`antigravity/agent_program_proxy.go:198-235`) holds the mutex for the whole call and removes its own `antigravity-trusted.json` (`:224`, `os.Remove`) before the deferred unlock, so the next waiter's scan no longer sees it, whatever the order of the launch-folder removals. New test "agents in one folder ending together take its trust back" (six agents, `sync.WaitGroup`, `-race` clean) and the `os.RemoveAll` that hid the flaw is gone from the sequential test. |
| **N16** a failed Release leaves a stale mark that holds the folder forever | **Resolved for the reported case.** A failed Release renames the mark to `antigravity-trusted.not-released.json` (`:219-220`). `Release` ignores that name (`addedForAnotherAgent(..., false)`), so later agents still take the entry back; `Prepare` honours it (`true`), so a later agent in the folder is `Added` and takes the entry back at its end (test "the mark of an agent whose trust could not be taken back no longer holds a folder"). Two leftovers, N19. |
| **N17** `Release` followed the settings path named inside the mark | **Resolved.** The path is `filepath.Join(homeOf(dto.Environment), cliSettingsFile)` (`:210-211`); a mark naming anything else is an error and is not followed (test "a mark naming another settings file is never followed" asserts the other file is byte-identical). `dto.Environment` is the agent's stored environment, which only the Developer sets (`agent/delivery.go:103` `message.GetEnv()`; the spawn tool of orchestrator has no environment field), and Release gets the same map as Prepare (`agent/domain.go:162`), so an agent cannot redirect it. |
| **N18** Claude `--allowedTools` with a `-` value; Codex quoted keys | **Quoted keys resolved** (`launch/options.go:124`, quotes removed before the compare, unit rows for `"approval_policy"=never` and `'sandbox_workspace_write'.network_access`); the `-x` list case is a decision, see "imple's reasoning" below. A related gap is N21. |

## Findings

### Important

None. Round 3's I6 is resolved (see history).

### Nit

- **N8 (PR text only).** `--dangerously-bypass-hook-trust` trade-off for Codex: lead carries it into PR.md.
- **N19. Release's two failure branches can still leave a stale mark.** `antigravity/agent_program_proxy.go:219-224`.
  (a) The entry is taken back, then `os.Remove(markPath)` fails (or the `os.Rename` to the not-released name fails): the mark
  keeps its running-agent name, `launch.go:72-76` keeps the folder, and every later agent in that folder sees it in
  `addedForAnotherAgent(..., false)` at its own Release and keeps the entry: the N16 situation again, from a failure of a
  file operation on a file the same call just read, so very unlikely. (b) Not-released marks are never cleared: after agent
  B took the entry back (or the Developer removed it), a later agent C in the same folder is still made `Added` by the old
  mark (`Prepare` counts it), so if the Developer has trusted that folder by hand in the meantime, C's Release removes the
  Developer's entry (the Developer sees Antigravity's trust question again; nothing is exposed). Each failure also leaves one
  kept launch folder forever (intended, "for the Developer"). Direction: when a Release takes an entry back, also delete
  not-released marks naming that folder; or retry kept folders at Daemon start.
- **N20. `os.Remove` after a successful edit is the last step but its error is returned as a failed Release.** Same code as
  N19(a): the entry is already back, yet the caller reports "its files are kept". Harmless, noisy. Could log and return nil.
- **N21. Codex `-c` keys with spaces around a dot are not matched.** `launch/options.go:124-131`: TOML allows
  `sandbox_workspace_write . network_access=true` (and `"\u0061pproval_policy"` escapes); only the ends of the key are trimmed
  and quotes removed, so these stay. Codex is unverified at runtime and the Developer wrote the option, so this is a
  completeness gap in the denylist, not a regression. Removing all whitespace from the key before comparing would close the
  spacing form.

### Pre-existing

- **P1.** `claudecode.FolderTrustProxy` on `origin/main` replaced its backup on each change (the I3 behaviour); the shared
  `settingsfile.Edit` now keeps the first backup for Claude's file too, which is the better behaviour.
- **P2.** The Agent Token reaches each agent through its environment, readable by processes of the same user. Unchanged by
  this branch, as the PRD states.

## The round-4 Antigravity changes, point by point

- **Mark removal vs the settings edit.** Order is: scan marks, edit settings, remove the mark, all under the mutex. Edit fails:
  the mark is renamed (not removed), the entry stays, the folder is kept, the error is returned; a later agent in the folder
  adopts the entry (`Added` through the not-released mark) and takes it back. Edit succeeds and the remove fails: N19(a)/N20.
  The brief's "mark removal before unlock" holds (the unlock is the deferred one).
- **A hand-trusted folder removed?** Not by the new name alone: `Added` is true only when Cajex added the entry or a mark of
  an agent that did says so. The exception is N19(b) (hand-trusted after Cajex's failed release), same class as the accepted
  "trusted by hand after Cajex added it".
- **Settings path from the agent's HOME.** The agent's environment is set by the Developer only (no spawn-tool field, no
  agent-writable store), identical at Prepare and Release (`agent/domain.go:162`; `LaunchRequest` clones the stored map), and a
  mark that names a different path is refused, so the agent-writable mark is no longer a pointer to anything. A Developer-set
  HOME that differs between Prepare and Release cannot happen (stored). Empty-but-present HOME gives an error in both.
- **Refusing a mark naming another path.** Covered by a unit test that asserts the other file is untouched and Release errors.
- **Quoted-key Codex `-c`.** `NewReplacer` removes every quote character, so `"a"."b"` and `'a'.b` match; a quoted key with a
  dot inside is compared dot-split, which is only tighter. Residual: N21.
- **imple's reasoning for leaving `--allowedTools -x` alone.** Agreed. `WithoutLists` ends a list at the next word beginning
  with `-` (`launch/options.go:75-77`), which is how a variadic option of Claude Code's argument parser (commander) reads it:
  such a word is the next option, not a list member, and a tool name never starts with `-`. Stripping it would also strip a
  genuine following option. The word left behind is an unknown option that Claude Code rejects, so it cannot loosen the level.

## Security pass, item by item

| Check | Result |
|---|---|
| Agent Token never on argv | **Pass.** Unchanged: Claude and Junie keep it in an owner-only `mcp.json`; Codex passes variable names; OpenCode and Antigravity inherit it. The trust mark holds a settings path, a folder and `Added`, no token, written through `IPrivateFileProxy` (0600). |
| Token only in owner-only files | **Pass.** Every launch file goes through `IPrivateFileProxy`. A folder is now kept (not removed) when a proxy's `Release` fails, so launch files with a token (Antigravity has none; its folder holds only the mark) may stay: only Antigravity's `Release` can fail, and its folder holds no token. The token is no longer accepted once the agent ends. |
| Global edits backed up before the first change, idempotent | **Pass.** Unchanged since round 2 (`O_EXCL` backup; `slices.Equal` / decoded comparison; second Prepare and an unmarked Release write nothing). |
| No test writes to the owner's real config | **Pass.** New tests use `newHome`/`t.TempDir()`; the concurrent test and the unwritable-mark test run in temp homes; acceptance harness keeps HOME and friends redirected. |
| Permission Level ceiling cannot be bypassed | **Pass for the flags SPIKES names** (I4 resolved). Checked `WithoutGoFlags`: one/two dashes, `=value`, `-mode` consuming the next word including `--x`-looking words, switches never consuming, `--modes` and `--braver`-style prefixes kept, `--` terminator cut before stripping, a value that starts with `-`, empty option (`""` kept, harmless), `-mode=` (stripped), `-` kept, `---mode` kept (program rejects it). `WithoutConfigOverrides`: `-c k=v`, `--config k=v`, `-c=k=v`, `--config=k=v`, `-ck=v`, spaces around the key, dotted keys under a wanted key; a `-c` whose value is another key stays together with its value. Claude `--settings` stripped (Developer's would replace Cajex's hooks). OpenCode strips `-auto`, `--auto`, `-model`, `--model`, `-m` (attached `-mgpt` too). Junie keeps double-dash only (SPIKES). Open items are N14's remainder, not new holes. |
| Task can never be read as an option | **Pass.** Task stays `-- <task>` (Claude Code, Codex), `--prompt=<task>`, `-i=<task>`; `BeforeEndOfOptions` stops a Developer `--` from turning Cajex's flags into the task. |
| Antigravity trust mark (round 3 text, updated below) | Ordering (mark before entry): **Pass**, a failed mark means no entry; `Added` is true only when Cajex adds it or another mark already owns it; Release under the mutex: **Pass** (I5); a hand-trusted folder that Cajex did not add is left alone: **Pass**; trusted by hand after Cajex added: removed (accepted). Cross-agent scan reads only `antigravity-trusted.json` in sibling folders (no other file, no token), errors count as "no other mark". Races: I6 resolved in round 4. Stale marks: N16 resolved in round 4, leftovers N19. Preparer keeps the folder when Release fails: **Pass** (unit row asserts `RemoveDirectory` not called). |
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

Run by review-agent on d3d2111b079324264e28d83bb4f3f90e375bea0f (macOS):

| Command | Result |
|---|---|
| `go build ./... && go vet ./...` | pass |
| `go test ./...` | pass (every package ok) |
| `go test -race -count=1 ./internal/infrastructure/agentprogram/... ./internal/orchestrator/...` | pass |
| `go test -count=1 -tags acceptance ./test/acceptance/...` | pass (`ok test/acceptance 386.7s`) |

`golangci-lint run` and full `go test -race ./...` were reported green by imple-agent on the same sha and not re-run here.

## Verdict

All 40 PRD scenarios and BR-1 to BR-5, NFR-2 to NFR-4 conform; no acceptance row fails. Round 3's Important finding (I6) and
Nits N16, N17 are resolved, N18's quoted-key half is resolved and its `-x` half is accepted. No Important or security finding
remains; four Nits (N8 for PR.md, N19, N20, N21) are left for the owner's judgement. The security checklist items hold on the
changed code: no token on argv or in a non-owner-only file, backups and idempotence unchanged, no test touches the real config,
the level ceiling and task-as-argument rules unchanged and now also covering quoted Codex keys, the Antigravity settings path
no longer comes from a file the agent can write.

Verdict: PASS
