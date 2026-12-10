# Review Report — Follow-up core

## Round 1

**Reviewed head:** `e47f1468c186b6b95e0884bcb5a74692af523ad1` (working tree clean)
**Range:** `git diff origin/main...HEAD`, 60 files, +3431/-153; reviewable after Ignore paths (`gen/**`, `.sdd/**`):
about 47 files
**Reviewer:** Sonnet 5.5 (fresh session; did not write the code). Note: the same session also ran `/contract` first,
so it had read `PRD.md`; the diff review itself used the code, `ARCH.md` and `REVIEW.md`.
**Verdict: PASS** (0 Important, 9 Nit, 1 Pre-existing)
**Risk hint for pr-prep:** touches Sensitive paths (`internal/orchestrator/**`, `internal/agent/**`,
`cmd/cajex/daemon.go`) so High.

## Ceiling

- `go build ./... && go vet ./...`: clean. `golangci-lint run`: 0 issues. `go test ./...`: all packages ok.
  `go test -tags acceptance -count=1 ./test/acceptance/...`: ok (243s).
- `gosec ./...`: 28 findings, all G103 (unsafe use) in generated `gen/**` (an Ignore path). None in reviewed code.
- `sec_scan.py` ran with no configured scanners: 0 candidates (KEV data fresh 2026-12-10). No `go.mod` change in the
  diff, so no new dependency to check. `govulncheck` is a CI gate and was not run here.
- No outside-diff candidates were reviewed.

## REVIEW.md Fail conditions, checked one by one

| Fail condition | Result |
|---|---|
| Listener other than owner-only UDS | Not touched |
| Home / socket permissions | Not touched. Backup file is created 0600; replaced config keeps its mode |
| Agent request takes project from caller | Not touched. `model` is the only new caller input |
| Agent Call reach / Caller decision | Not touched (`model` rides the existing `SpawnAgent` procedure) |
| Subtree Action reach | Not touched |
| Agent Token lifetime | Not touched |
| Agent file operation escapes worktree | Not touched. Trust is written by the Daemon to the Developer's own config, not by the agent |
| Shell / git / SQL built by concatenation | None. GORM `Where("id = ?")` is parameterized; no `exec` added |
| Dependency direction | `claudecode` (infrastructure) imports `orchestrator` for the sentinel error: allowed direction. `internal/shell`, `project`, `orchestrator` import no infrastructure |
| Logic in entity / static factory / hand-written fake | `Shell.ToDomain` is a shape conversion. New mocks embed `mock.Mock` and only call `Called` |
| Hand-written SQL / DDL | None; `AutoMigrate(&shell.Shell{})` |
| Secrets in logs | `slog.Warn` in `launch.go:61` logs agent id, folder, error; no token. Config content is never logged |
| Terminal sequences to the Developer | Improved: `cmd/cajex/orchestrator.go:74-81` now sanitizes every cell. Model printed there comes only from the allow-list |
| Spawn arguments readable as options | Model: see "Model injection" below. Task still after `--` |
| Process / worktree / socket left behind | Restored shells are in `u.shells` and ended by `StopAll`; `start` tail closes a shell when its project closed meanwhile |

## Focus areas

### Model injection (spawn arguments)
Verified safe. `NewSpawnSettingsDomain` (`spawn_domain.go:84-95`) refuses an Allowed Model that starts with `-`,
contains `=` or any Unicode space. `NewSpawnPlanDomain` trims the caller's model and `ArgumentsFor`
(`:113-135`) requires an exact `slices.Contains` match, so a value that can be read as an option, carries whitespace or
`=`, or differs in case or by a suffix can never reach the program. The model is appended as its own argv element after
`--model`, the task is appended after `--`. An empty list refuses every non-empty model. The check runs in
`NewSpawnPlanDomain`, before any worktree is cut. No path takes a model from anywhere else (`agent start` untouched).

### Claude Code config edit (`folder_trust_proxy.go`)
Held up well: single mutex in process; folder resolved with `EvalSymlinks`; config resolved through a symlink and
written where it lives (link survives); parse as `map[string]json.RawMessage` so numbers and unknown values survive
byte-for-byte per value; only `projects[resolved].hasTrustDialogAccepted` is set; ancestors honoured; missing, not
object, `null`, wrong `projects` type, unreadable file, non-absolute or missing folder: untouched, no backup; backup
(0600) written before the replace, temp file in the same directory with the original mode, renamed, removed on failure.
Concurrency with Claude Code itself is not lockable (PRD section 7 accepts it). Residual points are Nits N1 to N4.

### Terminal restore and forget (`internal/shell`)
Remember before `go u.run`, so a shell that ends at once is still forgotten; forget points are tab close, self-exit,
Project close, Project unregister, missing worktree, failed start; none delete while `stopping`. Lock use is correct
(reservation under the lock, process started outside it). Residual races are Nits N5 to N8.

## Findings

### Important
None.

### Nit

**N1. Whole config file is re-serialized, not patched.**
`internal/infrastructure/claudecode/folder_trust_proxy.go:97-98`.
Given a `.claude.json` with `"note": "a<b&c"`, keys in Claude Code's own order, or a repeated key, then after one
trust: keys are sorted alphabetically at every level touched, `<` `>` `&` inside any string become `<` etc.
(RawMessage values are re-compacted with HTML escaping), a duplicate key collapses to its last value. The parsed
content is equal, so Claude Code reads the same settings and the PRD "unchanged" holds semantically, but the file
diff is large and a human or a dotfile manager sees noise. Cheaper: use an encoder with `SetEscapeHTML(false)`;
a true patch would need a token-level edit. Not blocking.

**N2. No fsync before the rename.** `folder_trust_proxy.go:114-118`.
Given a power loss right after the rename on a filesystem that reorders data and metadata, `.claude.json` can come
back empty, which Claude Code treats as a fresh install. The `.cajex-backup` copy exists, so it is recoverable.
Add `temporary.Sync()` before `Close`.

**N3. Each change replaces the previous backup.** `folder_trust_proxy.go:101-107`.
Given three folders trusted in a row, the backup holds the state before the third change only; the state before Cajex
ever touched the file is gone. PRD wording ("a copy as they were before") is met; if "original" recovery matters,
keep the first copy once.

**N4. Daemon's `CLAUDE_CONFIG_DIR` may differ from the agent's.** `cmd/cajex/daemon.go:364`.
Given a Daemon started from launchd or a shell without `CLAUDE_CONFIG_DIR`, and the Developer's own session setting
it for `claude`: the Daemon trusts the folder in `~/.claude.json`, Claude Code reads `$CLAUDE_CONFIG_DIR/.claude.json`,
the question still appears. Fails safe (nothing wrong is written), only the benefit is lost. Worth a line in the
docs; or use the agent's own environment when it is known.

**N5. Worktrees are listed on every Project open, even with no Terminal remembered.**
`internal/shell/usecase.go:124-127`.
Given a Project with zero remembered Terminals in a repository where `git worktree list` fails, every `Open` runs git
and writes an `slog.Error`. Move the listing behind "some record has a `WorktreeID`".

**N6. Open, Close, Open overlap can leave a restored Terminal without its record.** `usecase.go:112-154,169-238`.
Given restore A has read the records, the Developer closes the Project (records deleted, `closeAll`) and opens it
again before A finishes, A still starts its listed shells; the re-opened project is open so `start`'s tail keeps them,
and `Create` is skipped for an unrenumbered record. Those Terminals run but are not remembered, so they vanish on the
next restart. Needs three overlapping RPCs within the restore window. Re-`Create` (idempotent) or serialize
`ProjectOpened` per project.

**N7. A shell that exits on its own just before `stopping` is set is forgotten.** `usecase.go:242-249,284-291`.
Given a system shutdown or logout that signals every process including the shells (own sessions) while the Daemon
still shuts its listener and jobs, a shell can exit and pass `held` before `StopAll` sets `stopping`; its record is
deleted and it does not come back. A Daemon signal handled by the Daemon alone is fine (acceptance tests pass). Set
`stopping` at the first moment the Daemon begins to stop, or delay self-exit forgetting by the drain window.

**N8. A failed forget is only logged, so the Terminal comes back though the tab or Project was closed.**
`usecase.go:407-432`, `:242-249`.
Given a record store error on `DeleteByProject` during `ProjectClosed`, the Developer sees the Project close, and the
next restart plus open brings the Terminals back. Matches the PRD "forget" intent poorly but fails in the safe
direction (extra Terminals, no loss). Accepted in `ARCH`; log is the only trace.

**N9. Private method used by one public method.** `internal/project/usecase.go` `openContext` and `unregisterRecord`.
`.claude/rules/architecture.md` says inline when used by one public method. They exist to scope a `defer Unlock`
around the listener calls and mirror the existing `closeContext`; consistent with the file, so only a rule-wording
note (the rule could name this exception).

### Pre-existing

**P1. A trust mark is permanent and its folder runs project-defined hooks and MCP servers without a prompt.**
Not introduced as a bug: PRD out of scope ("removing trust marks Cajex added") and `docs/tech-stack.md` decision 8
accept it, `--claude-folder-trust off` turns it off, and the folder is one the Daemon is about to run an agent in
(a Developer-registered Project folder or a worktree the Daemon cut), never caller-supplied. Recorded so a later
reviewer sees the trade-off: after Cajex trusts a worktree path, a later plain `claude` run by the Developer in that
same path (for example a recreated worktree on a different branch) also skips the question.

## Dismissals

None.

## Spec gaps for PRD

- The `dash()` sanitization and `-` for an empty working directory in `cajex orchestrator` output is behavior without
  an AC scenario (ARCH section 10 notes it).
- No clause says what happens to a Terminal restore when Open/Close overlap (N6) or on system shutdown (N7).

Verdict: PASS for sha e47f1468c186b6b95e0884bcb5a74692af523ad1

## Round 2 — 570181d8536ecdfb98aec4ad31dda62f67c2d599

**Reviewed range:** `git diff f4a4305..HEAD` (25 files, code in `internal/shell`, `internal/infrastructure/claudecode`,
`internal/utilities/orderedjson`, `internal/orchestrator/launch.go`, `cmd/cajex/daemon.go`, sqlite shell repository).
**Reviewer:** Sonnet 5.5 (same session that wrote round 1; did not write the code).

### Ceiling
`go build ./... && go vet ./...` clean. `golangci-lint run` 0 issues. `go test ./...` all ok; `-race` on shell,
claudecode, utilities ok. `gosec ./...` 28 findings, all `gen/**` (Ignore path); 0 in reviewed code. The acceptance suite
was not re-run by me (AC-REPORT is the evidence). `orderedjson` was probed by copying it to a scratch module (no repo
file touched).

### Round 1 findings
| # | Status |
|---|---|
| N1 re-serialized file | Mostly fixed: member order, repeated keys, each value's text and HTML characters are kept. Whole file still re-indented, keys re-encoded: see R2-N1, R2-N2 |
| N2 no fsync | Fixed (`Sync` before `Close`, `folder_trust_proxy.go` temp file) |
| N3 backup replaced | Accepted per ARCH section 10 |
| N4 config dir differs | Fixed (`Trust(folder, environment)`; agent env, then Daemon, then home; `LaunchDto.Environment` carries it, set-but-empty means home) |
| N5 worktree list on every open | Fixed (listed only when a record has a `WorktreeID`) |
| N6 Open/Close/Open overlap | Fixed (per-Project restore lock plus upsert `Save`). Residual: R2-N4 |
| N7 exit just before `stopping` | Narrowed (`BeginStop` right after the signal, before the stages). Residual: R2-N3 |
| N8 failed forget only logged | Accepted per ARCH section 10 |
| N9 one-user private methods | Fixed by rule: `architecture.md` now names the lock-scoping exception |
| P1 permanent trust | Accepted per ARCH section 10 (pre-existing, unchanged) |

### utilities/ threshold (`code-style.md`)
`orderedjson` is stateless/immutable and touches no domain data, no existing object owns "edit a JSON object keeping
member order", and it is a pure format tool. It is a type with methods, not a static helper bag. It meets all three
conditions; the architecture tree now lists it. No objection.

### Findings

#### Important

**R2-I1. Text after the closing brace is accepted and silently dropped.** `internal/utilities/orderedjson/object.go:49-54`.
The check `if _, err := decoder.Token(); err == nil { reject }` only rejects when the trailing text is itself a valid
token. Given `.claude.json` = `{"projects":{}} xyz` or `{"a":1}}` (a corrupt or half-written file), `Token()` returns a
syntax error, so the file is accepted; `Trust` then rewrites it without the tail. Probed: `{"a":1} xyz` and `{"a":1}}`
both return no error. PRD section 4 / BR-4: Cajex trusts a folder only if the settings exist and parse, and AC-03-5 says
settings it cannot understand stay untouched; the previous `json.Unmarshal` rejected this. Impact is bounded (the
`.cajex-backup` holds the original) but it is a regression of a stated rule on a corrupt user config. Fix: accept only
`io.EOF` from the final `Token()` (and add a unit case with trailing text).

#### Nit

**R2-N1. Whole file is re-indented, so "exact text" is true per token, not per byte.** `folder_trust_proxy.go` `json.Indent`;
package doc says every value keeps its exact text. Given a compact `.claude.json` or one with a hand-formatted array
(`"y":[1, 2 ,  3]`), the saved file lays every value out with two-space indent. Semantics and number text are intact; ARCH
section 10 records the re-indent. Package doc should say "token text", not "exact text".

**R2-N2. Keys are re-encoded, not kept.** `object.go:89` (`encoder.Encode(each.key)`): a key written with escapes
(`"é"`) comes back as `é`; a key with a lone surrogate (`"k\ud800"`) comes back with U+FFFD, a different key;
U+2028/2029 are always escaped. Only reachable with unusual keys in `.claude.json` (project paths with such characters).
Keep the key's raw text if byte fidelity is the goal.

**R2-N3. A shell that ends before the Daemon notices its stop signal is still forgotten.** `cmd/cajex/daemon.go` loop
(`StopBegins` runs after `select` wakes). Given a system shutdown that signals the shell sessions first, a shell can exit
and pass `held` in `run` before `BeginStop`; its record is deleted. Window is now the signal-delivery latency, not the
stop stages. Fails safe (one Terminal not restored).

**R2-N4. Tab close can race the restore `Save`.** `internal/shell/usecase.go` around `start`: a restored shell is in
`u.shells` before `Save`; if the Developer closes that Terminal's tab in that window (the id is visible via List),
`Close` deletes the record and `Save` then writes it back, so the closed Terminal returns after the next restart. Needs a
close inside one DB write; fails safe.

#### Pre-existing
P1 unchanged (see round 1).

### Fail conditions
No fail condition in `.sdd/REVIEW.md` is touched differently from round 1: no listener, permission, caller or token
change; the config path comes from the agent's own environment (Developer or Daemon controlled, resolved with
`EvalSymlinks`, owner-only backup 0600, mode kept), not from an Agent caller outside the existing launch path.
Note: `Environment` for a Root Agent can come from a Developer client only; a sub-agent's environment is not
caller-settable beyond existing behavior. No hand-written SQL (GORM upsert). No new dependency.

Verdict: FAIL for sha 570181d8536ecdfb98aec4ad31dda62f67c2d599 (1 Important: R2-I1; fix is one line plus a test, then re-review only `orderedjson`).

## Round 3 — 2a387b86a9a77e3efa8c73d390ada977f5559e26

Scope: `git diff f2c3a6a..HEAD` (`55e7f06` orderedjson / folder trust, `b069da6` shell, `03ece2c` ARCH note; `2a387b8`
is acceptance test and report only). Gates run on this HEAD: `go build ./... && go vet ./...` clean; `golangci-lint
run` 0 issues; `go test ./...` all ok; `go test -race ./internal/shell/... ./internal/infrastructure/claudecode/...
./internal/utilities/...` ok; `gosec ./...` 28 issues, all G103 in generated `gen/*.pb.go` (none in hand-written code).

### Status of round 2 findings

| ID | Status | Evidence |
|---|---|---|
| R2-I1 trailing text accepted | Fixed | `object.go` final `Token()` must be `io.EOF`. Probed in the scratchpad (a throw-away test, removed; tree clean): `{"a":1} xyz`, `{"a":1}}`, `{"a":1}{}`, `{"a":1} 2`, `{"a":1}/**/` all give `not a JSON object`; `{"a":1}`, `{"a":1}\n`, `{"a":1} \r\n\t` are accepted. Unit tests cover word, second brace, `{} 1`, trailing white space; proxy tests cover word and second brace (file left alone) |
| R2-N1 re-indent vs "exact text" | Fixed (docs) | package, `Trust` and ARCH now say only white space between members is laid out again |
| R2-N2 keys re-encoded | Fixed | `rawKey` is sliced from the input (comma and white space trimmed), kept on `With`; test covers `é` and `<` escapes; other members' values and order preserved (existing "repeated key / number text / escapes" test still green) |
| R2-N3 shell ends before the stop signal is noticed | Open, accepted | unchanged; fails safe |
| R2-N4 tab close races the restore `Save` | Fixed | `start` saves before the shell is inserted in `u.shells`, so no id is visible before its record exists; a close while the end is uncertain deletes once (`held` re-checked under the mutex). Unit tests cover both |

### Findings

#### Important

**R3-I1. A self-exited Terminal comes back when the Daemon is stopped within one second of the exit.**
`internal/shell/usecase.go:299-318` (`run`), `:57,80` (`exitForgetDelay = drainWindow = 1 s`). `b069da6` made the
forget of a self-exit wait 1 s and skip if `BeginStop` has been called. Failing scenario (PRD AC-01-7, "A Terminal whose
shell ended by itself does not come back"): Developer types `exit`, sees the Terminal as exited, stops the Daemon
within a second, starts it, opens the Project: the Terminal is listed running again. The acceptance test hits this
10 / 10 (AC-REPORT, `followup_core_test.go:329`); it passed on the two earlier HEADs, so it is a regression of a
PRD scenario, not a test fault. Also a contract violation (CONTRACT.md Round 3, AC-01-7). The unit test added in
`b069da6` pins the opposite behaviour ("ended just before the Daemon began to stop is not forgotten"), so it does not
catch it. Fix options: (a) forget a self-exit at once and keep only the "ended while stopping" rule (a shell that
exits after `BeginStop` is already kept), accepting R2-N3-style loss for shutdown ordering; or (b) keep the delay but
make `BeginStop` / `StopAll` forget the shells that were already exited before the stop began, and update PRD BR-1
if the shutdown trade-off is intended. Then re-run the acceptance suite.

#### Nit

**R3-N1. The wait is a bare `time.Sleep` in the run goroutine** (`usecase.go:310`). It is not cancelled by `StopAll`,
so up to 1 s of leaked goroutine per exited shell during stop; harmless but makes tests slower and sleeps are
timing-based (`time.Sleep(600ms)` assertions in the new unit tests). Optional.

#### Pre-existing
P1 unchanged (see round 1).

### Race / leak check of the shell changes
Remember-before-show: the record exists before the id is listed, so `Close` cannot be undone by a later save; on a
save error the shell is still registered and then closed (existing path), no leak seen. Late forget: `held` is
checked under `u.mutex` and `forget` is guarded by `BeginStop`; a concurrent `Close` plus the late forget deletes at
most once (unit-tested); `-race` clean. No new fail condition of `.sdd/REVIEW.md` is touched.

Verdict: FAIL for sha 2a387b86a9a77e3efa8c73d390ada977f5559e26 (1 Important: R3-I1, which is also the 1 contract violation; R2-I1 is fixed).

## Round 3 final — e16f917d1981f2b2a0811f7de64fd76eb447715c

Scope: `git diff a16cd3e..HEAD` (`c7654da`, `c4efa11`, ARCH note `6b4e1b6`; `e16f917` is the acceptance re-run). Gates
on this HEAD: `go build ./... && go vet ./...` clean; `golangci-lint run` 0 issues; `go test ./...` all ok;
`go test -race -count=5 ./internal/shell/...` ok; `gosec ./...` 28 issues, all in generated `gen/` (0 outside it).

### Status
| ID | Status | Evidence |
|---|---|---|
| R3-I1 self-exited Terminal comes back on a stop within 1 s | Fixed | `usecase.go` `run` now waits (delay / `dropped` / `stopBegun`), decides the record, and only then `MarkExited` + `close(done)`; "exited" is never listed while its record is held. Unit test asserts status is still running when `Delete` runs, then exited (PRD behaviour, not the inverse). AC-REPORT: AC-01-7 pass, 27 / 27 |
| R3-N1 bare `time.Sleep` / test sleeps | Fixed | select on three channels; the unit tests use a 1 h delay and `Eventually`, no sleeps |
| R2-N3 shell ends before the stop signal is noticed | Open, accepted | unchanged; fails safe |
| R2-N1, R2-N2, R2-I1, R2-N4 | Fixed earlier | unchanged |

### Ordering analysis
- Types `exit`, stops the Daemon inside the wait: the Terminal is still listed running, so it comes back; once listed
  exited its record is already gone. Consistent with AC-01-7 and BR-1 (stated in ARCH).
- Stop begins before the shell exits / during the wait: `stopBegun` closed (once, under the mutex, `BeginStop` is
  idempotent), `run` wakes, `forget` returns early, kept. Stop begins after `forget` ran: the Terminal was already
  decided as the shell's own end.
- Tab closed during the wait: `Close` removes the shell and closes `dropped` under the mutex (once, since a second
  `Close` finds nothing); `run` wakes, sees it is no longer held, does not forget again, marks exited, closes `done`;
  `Close` returns via `done` (the SIGHUP to an ended process is harmless). No leak, no double close.
- Stop signal and tab drop together: both channels ready, `select` takes either; both end in the same safe outcome (a
  dropped tab was deleted by `Close` unless stopping, in which case it was always kept). No lock is held across a
  channel wait, so no deadlock.
- Open/Close/Open and restore with a pending forget: restore skips records whose id is still held (`usecase.go:153`),
  so a pending forget cannot be duplicated by a restore; the per-Project lock is unchanged.

### Findings

#### Important
None.

#### Nit
**R3-N2. An ended shell stays "running" for the whole wait.** `usecase.go:301-318`. Normally about 1 s after the
program ends (up to ~3 s when the output drain and release also time out): `SendInput` then fails on a dead program,
and `HasLiveShellAmongProcessIDs` still counts it. Needed by design (decide before show); no PRD clause breaks. Optional.

**R3-N3. `held` check and `Delete` are not atomic.** `usecase.go:315-319` vs `Close`. A `Close` landing between the
check and `forget` makes two idempotent deletes of one record; harmless (unit test asserts once for the usual order).

#### Pre-existing
P1 unchanged. `forget` checks `isStopping` and then deletes without holding the mutex, so a `BeginStop` in between can
still delete one record (already in round 2, fails safe).

### Tests
New tests assert the PRD behaviour: status running when forgotten then exited; kept, without waiting the delay, when a
stop begins; closing during the wait forgets once and does not kill. They no longer sleep. `-race -count=5` clean.

Verdict: PASS for sha e16f917d1981f2b2a0811f7de64fd76eb447715c (0 Important, 0 contract violations).

## Closing check — 01490a0a684e03f0444f3e481fd584267a5be8ae

Scope: `git diff ff84d9d..HEAD` (`55d1ce7` shell fix, `c51b917` ARCH note; `01490a0` is the acceptance re-run, used as
evidence only: AC-REPORT 27 / 27 pass, 709 subtests). Gates on this HEAD: `go build ./... && go vet ./...` clean;
`golangci-lint run` 0 issues; `go test ./...` ok; `go test -race -count=5 ./internal/shell/...` ok; `gosec ./...` 28
issues, none outside generated `gen/`.

### Status
| ID | Status | Evidence |
|---|---|---|
| R3-N3 `held` check and `Delete` not atomic | Fixed | `usecase.go:319-326`: held check, `!u.stopping`, `Delete` and `MarkExited` are one critical section. `Close` (removes from the map under the same mutex) is either before it (run sees "not held", does not delete; `Close` deletes once) or after it (record already gone). The race window that gave two deletes is closed. A `Close` of an already-exited tab still calls `forget` once more after the run's delete; that is the ordinary close-an-exited-tab path (existed before), an idempotent `DELETE ... WHERE id`, harmless |
| Pre-existing: forget reads the stopping flag without the mutex | Fixed for the self-exit path; residual benign | `run` no longer calls `forget`; `stopping` is read under the lock together with the delete, so a stop either precedes (kept) or follows (already decided). `forget` (`usecase.go:265`) is still `isStopping()` then `Delete` for `Close`, project close and restore; a `BeginStop` in between can delete one record, but in those paths the Developer closed the tab / project or the worktree is gone, so deleting is the intended outcome |
| R3-N2 ended shell stays "running" for the wait | Accepted by design | ARCH now records it (`c51b917`); no PRD clause breaks (BR-1, AC-01-7 hold) |
| R2-N3 shell ends before the stop signal is noticed | Accepted by design | recorded in ARCH; fails safe (one Terminal not restored) |

### Lock and ordering analysis
- External calls under `u.mutex`: only `repository.Delete` (local SQLite via GORM, no callback into the use case, no
  listener, no channel send). It cannot deadlock: the repository never takes `u.mutex`, and no other lock is taken
  inside (`restoring` per-Project locks are acquired before `u.mutex`, never the reverse; `Close` releases `u.mutex`
  before `forget` / signals / waiting on `done`). Cost: `List`, `Close`, `SendInput` of every Terminal wait for one
  local write; short, see N1.
- Self-exit: the wait select ends by delay / `dropped` / `stopBegun`, then one decision. Stop before the decision: kept
  and exited. Stop after: record already deleted, shell shown exited; consistent with AC-01-7 and BR-1.
- Tab close: before the decision, `Close` removed and dropped it, `run` skips the delete, marks exited, closes `done`;
  after the decision the tab is closed as an exited shell. No double `close(dropped)` (a second `Close` finds nothing),
  no leak.
- `MarkExited` under the lock means "exited" is never listed while its record is still held, as in Round 3 final.
- Tests assert PRD behaviour: the shell is never seen exited before its record is gone (polled with `Eventually`, no
  sleeps), kept when a stop begins, forgotten once on tab close. `-race -count=5` clean.

### Findings

#### Important
None.

#### Nit
**N1. Record store write under the global shell mutex.** `usecase.go:319-326`. If SQLite is busy (another writer on
the same file), `List` / `Close` / `SendInput` for all Terminals wait until the write returns, because `Delete` uses
`context.Background()` with no timeout. Local single-owner store, so normally microseconds; the comment states the
assumption. Optional: none needed now.

#### Pre-existing
P1 unchanged (see round 1).

### Contract
Behaviour of the Terminal restore / forget clauses is unchanged by `55d1ce7` (same decision, now atomic); CONTRACT.md
left untouched, Round 3 final stands (0 violations).

Verdict: PASS for sha 01490a0a684e03f0444f3e481fd584267a5be8ae (0 Important, 0 contract violations).
