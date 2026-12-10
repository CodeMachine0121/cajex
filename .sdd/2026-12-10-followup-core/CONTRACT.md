# Contract Verification — Follow-up core

**Contract:** `PRD.md` v1.0 (Gherkin AC, business rules, NFR), design map `ARCH.md`, evidence `AC-REPORT.md`
**Reviewed sha:** `e47f1468c186b6b95e0884bcb5a74692af523ad1` (branch `cajex/followup-core`, working tree clean)
**Reviewer:** Sonnet 5.5 session, fresh context (not the author); Jev audit ran on 4 clauses (see below)
**Ceiling:** static conformance audit. Verdicts come from oracle vs test assertions and oracle vs production code read
by hand. Corroboration: whole unit suite (`go test ./...`, 0 FAIL), whole acceptance suite
(`go test -tags acceptance -count=1 ./test/acceptance/...`, `ok` in 243s), `go build`, `go vet`, `golangci-lint`
(0 issues). No new scenario was invented or executed. Pass/fail never decided a verdict.

## Result

27 AC + 4 BR + 2 NFR + 3 edge cases = 36 clauses: **36 conform, 0 violations, 0 mis-asserted, 0 gaps, 0 partial,
0 unclear.** Orphans: 3 benign (listed below), 0 out-of-scope violations. Conformance 100%.

Out of Scope checked against the code (negative checklist): no Terminal program/screen kept across restart; Projects
still open only on request (restore only in `ProjectOpened`); Root Agent start untouched for model (`agent start` not in
diff); program stays one per Daemon (`SpawnSettingsDomain.program`); no code removes a trust mark. None violated.

## Clauses

Test column names the acceptance test (`test/acceptance/followup_core_test.go`, scenario sub-test) plus the unit test
where it adds a deeper assertion. All tests `asserts-oracle`; all code paths `produces-oracle` unless stated.

### US-01 Terminals come back

| ID | Oracle (business outcome) | Code site | Test | Status |
|---|---|---|---|---|
| AC-01-1 Terminals left open come back | "shop" lists main, auth-worker in order, running, in their places, no old output | `internal/shell/usecase.go:112-154` (restore), `:169-238` (start/remember), `entity.go ToDomain`, `sqlite/shell_repository.go:35` order | acc `:217-246`; unit `usecase_test.go:693,794` | conforms |
| AC-01-2 Numbered keep names | "main", "main (2)" listed | `domain.go ShellNamingDomain.Keep`, `usecase.go:180-183` | acc `:248`; unit `:705,717,824` | conforms |
| AC-01-3 Nothing before open | after start Project closed, no Terminals, open refused | restore only via `ProjectOpened` (`usecase.go:112`); `Open` refuses closed (`:87`) | acc `:261` | conforms |
| AC-01-4 After unexpected end | main listed, running | records deleted only at forget points; never on crash | acc `:277` (kill) | conforms |
| AC-01-5 Restored comes back again | main listed after second restart | restore keeps record (`:218`, no Create unless renumbered) | acc `:289` | conforms |
| AC-01-6 Closed tab does not come back | only main | `Close` -> `forget` (`:328`) | acc `:305`; unit `:598` | conforms |
| AC-01-7 Shell ended by itself | no Terminals | `run` -> `forget` when held (`:284-291`) | acc `:319`; unit `:607` | conforms |
| AC-01-8 Closed Project | no Terminals | `ProjectClosed` -> `forgetProject` (`:407-412`) | acc `:332`; unit `:639` | conforms |
| AC-01-9 Worktree gone is forgotten | only main; stays forgotten after another restart | `usecase.go:141-145` Delete | acc `:345-366`; unit `:725` | conforms (Jev: conforms, accept) |
| AC-01-10 Forgetting a Project | new registration has no Terminals | `ProjectUnregistered` (`:416`); `project/usecase.go` Unregister notifies | acc `:368`; unit `:649` | conforms |

### US-02 Sub-agent model

| ID | Oracle | Code site | Test | Status |
|---|---|---|---|---|
| AC-02-1 Allowed model used | reviewer starts on sonnet; team list shows sonnet | `spawn_domain.go:113-135`, `:180-184`, `AgentRequest :216`; `agent` Model column; `delivery.go` TeamAgent model | acc `:457-477` (args, list RPC, CLI list) | conforms |
| AC-02-2 Not on list refused | refused naming opus, sonnet; no agent; nothing cut | `spawn_domain.go:121-123` before any worktree (`NewSpawnPlanDomain`) | acc `:479-493` (`requireNothingCreated`) | conforms |
| AC-02-3 None allowed | refused "no model may be chosen" | `spawn_domain.go:117-119` | acc `:495` | conforms |
| AC-02-4 No model, none allowed | exactly the Developer's options; no model in list | `ArgumentsFor("")` `:113-115` | acc `:515-531` | conforms |
| AC-02-5 No model, some allowed | same | same | acc `:515-531` | conforms |
| AC-02-6 Blanks ignored | starts on opus | `strings.TrimSpace` `:180` | acc `:534`; unit `:290` | conforms |
| AC-02-7 Replaces model only | opus named once, acceptEdits kept, task last after `--` | `:124-135` (`--model X` and `--model=X`), `AgentRequest` appends `--`+task | acc `:545-562` both forms; unit `:228-232,290` | conforms (Jev: conforms, recheck mid confidence; an earlier Jev run that was not shown `AgentRequest` returned `diverges 0.17`, which disappeared once the task-last code was included) |
| AC-02-8 Next spawn uses options | coder on sonnet | settings immutable, `Arguments()` copy `:100-103`, `slices.Clone` in `AgentRequest` | acc `:564` | conforms |
| AC-02-9 Unusable allow-list | Daemon does not start, says not a model name | `spawn_domain.go:74-100`, `cmd/cajex/daemon.go:265-273` exit 2 | acc `:578-598` (flag and env); unit `:197-199` | conforms |

### US-03 Folder trust

| ID | Oracle | Code site | Test | Status |
|---|---|---|---|---|
| AC-03-1 New folder trusted | trusted before start; copy kept; others unchanged; agent starts | `launch.go:60-64`, `folder_trust_proxy.go:49-123` | acc `:687-715` (semantic compare of all other keys, backup bytes, 0600); unit proxy `:52` | conforms (Jev: conforms, recheck mid confidence) |
| AC-03-2 Inside trusted folder | settings unchanged, no copy | ancestor walk `:80-88` | acc `:717`; unit `:152` | conforms |
| AC-03-3 Already trusted | unchanged | `:82-84` | acc `:730`; unit `:155` | conforms |
| AC-03-4 Missing settings | still missing; agent starts | `:64-69` returns unavailable; `launch.go` logs only | acc `:741`; unit `:158` | conforms |
| AC-03-5 Unreadable settings | file unchanged; agent starts | `:70-72` | acc `:752`; unit `:160-166` | conforms |
| AC-03-6 Turned off | unchanged | `daemon/domain.go NewFolderTrustSettingsDomain`, `launch.go:60` | acc `:763` (flag and env); unit `daemon/domain_test.go`, `launch_test.go:126` | conforms |
| AC-03-7 Other programs | unchanged | `launch.go` `claudeProgramName` early return | acc `:784`; unit `launch_test.go:127` | conforms |
| AC-03-8 Sub-agents covered | project folder trusted before sub-agent starts | `Prepare` runs for every start; `LaunchRequest` carries `WorkingDirectory` (`agent/domain.go:153-157`) | acc `:797-815` | conforms |

### Business rules, NFR, edge cases

| ID | Oracle | Evidence | Status |
|---|---|---|---|
| BR-1 Remember / forget points | remembered while open; forgotten on tab close, self-exit, Project close, Project forgotten, place gone; not by stop or crash | AC-01-4..10 plus unit `usecase_test.go:658` (stop forgets nothing), `:862` | conforms |
| BR-2 Restore once per open, only not-held, original order/identity | `project/usecase.go` tells listeners only when it created the context; `usecase.go:129-134` skips held; order by `created_at,id` | conforms (see review Nit on open/close/open overlap; not a clause violation) |
| BR-3 Model valid only when trimmed exact Allowed Model; allowed entries are names (no blanks, no leading `-`) | `spawn_domain.go:74-100,113-123`; unit `:197-199,244-248`; also `=` refused (stricter than PRD, safe) | conforms |
| BR-4 Trust: Claude Code only, exact folder, not if ancestor trusted, only if settings exist and parse, only after a copy | `launch.go`, proxy `:49-123` (backup `:101-107` precedes write `:111-122`) | conforms |
| NFR-1 Security | only Allowed Models can reach the program; trust touches one key; copy and settings stay owner-only | model never starts with `-`, exact match, appended as its own argument, task after `--`; proxy keeps file mode (`:115`) and creates backup 0600; unit `:52-83` | conforms (see review for the file-reformat Nit) |
| NFR-2 Performance | open with remembered Terminals not noticeably slower than by hand | restore starts PTYs sequentially in `Open`, one git list; no timing test (PRD gives no number) | conforms (qualitative) |
| EDGE-1 Cannot start at restore: forgotten, others come back | `usecase.go:149-152`; unit `:734`; acc AC-01-9 | conforms |
| EDGE-2 Settings write fails, agent still starts | `launch.go:60-64` logs and continues; unit `launch_test.go:125`; proxy unit "cannot be written" `:226,245` | conforms |
| EDGE-3 Two agents at once keep both marks | `sync.Mutex` in proxy `:30,50`; unit `:130` (in-process only; a simultaneous Claude Code write is the PRD-accepted risk in section 7) | conforms |

## Orphans (behavior with no clause)

| Item | Site | Class |
|---|---|---|
| CLI `cajex orchestrator` prints every cell through `terminaltext`; empty working directory now prints `-` | `cmd/cajex/orchestrator.go:74-81,134` | Benign: recorded in ARCH section 10, matches a REVIEW.md fail condition; not in Out of Scope. Add a PRD line if it should be a contract |
| Start-up log line with the Allowed Models and the trust switch | `cmd/cajex/daemon.go:382` | Benign, informational |
| `cajex_spawn_agent` / `cajex_list_agents` MCP output carry `model` | `mcp_delivery.go` | Covered by PRD section 5 ("agent tools gain the model"), no AC scenario of its own; unit tests exist (`mcp_delivery_test.go`) |

## Needs James

Nothing escalated by Jev route rules (all `accept` or `recheck`, none `escalate` after the AC-02-7 re-run).

## Round 2 — 570181d8536ecdfb98aec4ad31dda62f67c2d599

Scope: clauses touched by `f4a4305..HEAD`. Static audit against the oracle; the verdict is not from pass/fail. Evidence:
AC-REPORT.md (27/27 on `0c82a2e`; `570181d` only re-ran the suite). Jev not run in this round (no new AC scenario; the
re-check is of two changed code paths and two new rule sentences).

| ID | Oracle (from PRD) | Code | Test | Status |
|---|---|---|---|---|
| BR-1 (new sentence) A shell that ends while the Daemon is stopping counts as a Daemon stop | its Terminal is still remembered after the stop | `shell/usecase.go` `BeginStop`, `forget` early return; `cmd/cajex/daemon.go` calls `StopBegins` right after the signal, before the stop stages | unit `usecase_test.go` (stop forgets nothing, ending during stop); no AC (race, AC-REPORT note) | conforms. Residual: a shell that dies before the Daemon notices the signal is still forgotten (not coverable; recorded as Nit R2-N3) |
| BR-1 / BR-2 (new sentence) Open, Close, Open during restore ends with every running Terminal remembered | every running Terminal has a record | `ProjectOpened` serialized per Project; `start` always `Save`s (upsert) | unit overlap tests in `usecase_test.go` | conforms |
| NFR-1 (new sentence) Names, branches, folders printed by `cajex orchestrator` have no terminal control sequences | printed without control sequences | `cmd/cajex/orchestrator.go:74-81` (unchanged since round 1; clause now written) | unit in `cmd/cajex` | conforms (round 1 orphan resolved) |
| AC-03-1 / BR-4 / NFR-1 Trust touches only the one folder's trust key; others unchanged | every other setting equal after the change; copy kept | `folder_trust_proxy.go`, `orderedjson` | acc `:687-715` semantic compare; unit proxy and `orderedjson` | conforms for well-formed files (members, order, duplicate keys, number text, escapes kept; whitespace re-indented, see R2-N1) |
| AC-03-5 / BR-4 "only if settings parse" Settings that cannot be read or understood stay untouched | file unchanged | `orderedjson.NewObject` final `decoder.Token()` check (`object.go:49-54`) | unit covers truncated and non-object text only; no trailing-text case | 🔴 violation for one input class: text after the closing brace that is not itself a JSON value (`{"a":1} xyz`, `{"a":1}}`) is accepted, the file is rewritten without it. Test is `shallow` for this clause. See REVIEW-REPORT R2-I1 |
| AC-03-1 (round 1 N4) Folder trusted in the config the agent reads | the file Claude Code reads for that agent | `Trust(folder, environment)`: agent's `CLAUDE_CONFIG_DIR` (set-but-empty = home), else Daemon's, else home | unit proxy tests | conforms |
| AC-01-4..10 Remember/forget points | unchanged | `Save` replaces `Create`; list of worktrees only when needed | acc AC-01-* (27/27) | conforms |

Round 2 summary: 1 violation (AC-03-5 / BR-4 trailing text), 0 mis-asserted otherwise, 0 gaps, 0 unclear. Needs James: none.

## Round 3 — 2a387b86a9a77e3efa8c73d390ada977f5559e26

Scope: clauses touched by `f2c3a6a..HEAD` (`55e7f06`, `b069da6`, `03ece2c`). Static audit against the oracle; the
verdict is not from pass/fail. Evidence: AC-REPORT.md (run on `03ece2c`: 26 / 27 feature scenarios pass, one FAIL,
reproduced 10 / 10 in isolation; `2a387b8` only adds that report and its test). Jev not run (no new AC scenario; two
changed code paths re-checked). Ceiling: static audit; I did not invent scenarios; I probed `NewObject` with
throw-away inputs only.

| ID | Oracle (from PRD) | Code | Test | Status |
|---|---|---|---|---|
| AC-03-5 / BR-4 "only if settings parse" (R2-I1) Settings that cannot be understood stay untouched, text after the object included | file unchanged for `{"a":1} xyz`, `{"a":1}}`, `{"a":1}{}`, `{"a":1} 2`; trailing white space is fine | `orderedjson/object.go` final `decoder.Token()` must return `io.EOF`; `Trust` leaves the file alone on `ErrNotAnObject` | unit `object_test.go` (word, second brace, `{} 1`, white space allowed), proxy `folder_trust_proxy_test.go:224-227` (word, second brace) | conforms. Probed: all four bad inputs give `not a JSON object`, `{"a":1}\n` and `{"a":1} \r\n\t` are accepted |
| AC-03-1 / BR-4 / NFR-1 Only the folder's trust key changes (R2-N1, R2-N2) | every other key and value equal after the change | keys now kept as raw text (`rawKey`), `With` adds a new key unescaped; `Encode` writes raw key, raw value | unit "keys keep their own text, escapes included" | conforms. Package and `Trust` docs now say white space between members is laid out again |
| AC-01-4..6, 8..10 Remember / forget points, Terminal restore | unchanged from round 2 | `shell/usecase.go` `start` saves before the Terminal is listed; late forget | AC-REPORT PASS on the nine scenarios; unit "remembered before anyone can see it" | conforms |
| AC-01-7 A Terminal whose shell ended by itself does not come back | after the Developer sees the shell as exited and the Daemon is stopped and started again, opening "shop" gives no Terminals | `shell/usecase.go:299-318` `run`: forget only after `exitForgetDelay` (1 s) and only if the Daemon has not begun to stop | acc `followup_core_test.go:329` (asserts the oracle; written from the spec) FAIL 10 / 10 | 🔴 violation. A shell shown as `EXITED` for less than 1 s when the Daemon is stopped is still remembered and comes back, which the scenario's Then forbids. It passed on `bb3d00d` and `0c82a2e`; the regression is `b069da6` |
| BR-1 "ends while the Daemon is stopping counts as a stop" | still remembered after stop | `BeginStop` early return in `forget`; delay survives stop | unit "ended just before the Daemon began to stop is not forgotten" | conforms for the stated rule, but the same delay is what breaks AC-01-7: the two sentences of BR-1 are not both satisfied for a shell that exited shortly before a stop |

Round 3 summary: 1 contract violation (AC-01-7 / BR-1 self-exit forgotten too late), 0 mis-asserted, 0 gaps. R2-I1
closed. Needs James: none, but if the delay is a deliberate trade for system-shutdown ordering, the PRD sentence
under AC-01-7 / BR-1 must say that a shell that exited moments before a stop may come back; otherwise the code must
forget a self-exit that was already visible when the stop began.

## Round 3 final — e16f917d1981f2b2a0811f7de64fd76eb447715c

Scope: clauses touched by `a16cd3e..HEAD` (`c7654da`, `c4efa11`, ARCH note `6b4e1b6`; `e16f917` is the acceptance re-run,
used as evidence only). Static audit against the oracle; the verdict is not from pass/fail. Evidence: AC-REPORT.md
(whole suite on `6b4e1b6`: 709 subtests, 27 / 27 feature scenarios pass; AC-01-7 also 3 / 3 with `-count=3`). Jev not run
(no new scenario; one changed code path re-checked). Ceiling: static audit, no invented scenarios executed.

| ID | Oracle (from PRD) | Code | Test | Status |
|---|---|---|---|---|
| AC-01-7 A Terminal whose shell ended by itself does not come back | a Terminal the Developer has seen as exited is gone after stop and start; opening "shop" lists none | `shell/usecase.go` `run`: the wait (delay / tab dropped / stop begun) and the record decision (`forget`) come before `MarkExited` and `close(done)`, so "exited" is never visible while its record is still held | acc `followup_core_test.go:329` waits for `EXITED` then restarts (asserts the oracle) PASS; unit "shows as running until it is forgotten, then as exited" asserts status is still running when `Delete` runs, then exited | conforms |
| BR-1 "a shell that ends while the Daemon is stopping counts as a Daemon stop" | still remembered after the stop | `BeginStop` closes `stopBegun`; `run` wakes at once and `forget` returns early when stopping | unit "ended just before the Daemon began to stop is kept, without waiting out the delay" (no `Delete`, no sleeps) | conforms. Residual unchanged: a shell dying before the Daemon notices the signal is forgotten (R2-N3, accepted, fails safe) |
| BR-1 / AC-01-6 A closed tab does not come back (closed during the wait) | forgotten once, tab gone | `Close` deletes from the map, closes `dropped`, `forget`; `run` wakes, finds the shell no longer held, does not forget again | unit "closing the tab during the wait is quick and forgets the shell once" (`Delete` called once, list empty, no kill) | conforms |
| BR-1 / BR-2 Open, Close, Open overlap; restore skips live shells | every running Terminal remembered | unchanged (`ProjectOpened` per-Project lock, `held` skip at `usecase.go:153`) | unchanged unit tests | conforms |
| AC-01-1..5, 8..10 Terminal restore / forget points | unchanged | unchanged | AC-REPORT PASS | conforms |

Round 3 final summary: 0 contract violations, 0 mis-asserted, 0 gaps, 0 unclear, 0 orphans. AC-01-7 regression
closed. Needs James: none. Note for the record: a Terminal still shown running when the Daemon stops always comes back,
including one whose program ended within the last wait (the delay is at most `exitForgetDelay`, 1 s, plus the
output-drain and release waits); ARCH states it and BR-1 allows it (the Developer had not seen it exit).
