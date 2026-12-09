# Review Report — diff-content (Worktree Changes and Viewed Marks)

Rules: .sdd/REVIEW.md (last updated 2026-12-09)
Design: .sdd/2026-12-09-diff-content/ARCH.md
Base branch: main (`origin/main`)

Rounds are appended in order. Never edit a past round; record fixes and dismissals in
later rounds and in the Dismissals table.

---

## Round 1 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (`claude-opus-5-5`, Anthropic) as review-agent; the code was written by imple-agent
  (sonnet) — fresh context: **partial**. This session wrote no code, but it ran `/contract` (and so read PRD.md and
  CONTRACT.md) immediately before this pass, as the SDD flow asked. Findings below are grounded in the diff, ARCH.md and
  the code only.
- Reviewed: `018d048..2a3a3a2` · working tree clean (only the new, untracked CONTRACT.md)
- Files reviewed: 23 (ignored: 8 — `gen/**`, `.sdd/**`)
- Scanners: none installed (`sec_scan.py` ran built-in secret checks on added lines: 0 candidates) · KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner installed (no `govulncheck`, `gosec`); 0 outside-diff candidates. Probes that
  back R1-1…R1-3 were run in a scratch git repo / scratch copy of the package outside the worktree (git 2.50.1).
- Actively exploited (KEV), anywhere in the repo: none reported

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-1 | Important | | `internal/infrastructure/git/worktree_change_proxy.go:354-357` (parseHunks), reached from `:154-160` (ReadFileDiff) | A committed symlink `l` is replaced in the Worktree by a regular file. `ListChanges` lists `l` as `modified` (raw status `T`). `GetFileChange` / `GetUnchangedLines` for `l` then fail with an internal error "git diff: hunk longer than its header says", because git prints a type change as **two** diff blocks (`deleted file mode 120000` … `@@ -1 +0,0 @@` …, then `new file mode 100644` … `@@ -0,0 +1 @@`) and the parser rejects the second `diff --git` header after the first hunk is complete. Same for file → symlink. A file the list offers cannot be opened. | open |
| R1-2 | Important | | `internal/change/domain.go:318-338` (Pairs builds an m×n similarity matrix), `:452-483` (each cell runs a full `NewChangedWordsDomain`: token LCS on visible tokens **and** on all tokens), `:577` (fallback only above 1000 tokens/line) | One change run of 100 removed + 100 added lines with ~300 tokens each (e.g. a re-generated JSON/CSV block, 200 changed lines, far below the 5000-line "large" bar): opening the file spends 3.8 s in `MarkChangedWords`; with ~900 tokens/line 32.8 s (measured). The work is CPU-bound in the daemon, never checks `ctx`, so a client that gives up does not stop it; a few such requests pin cores. Cheap fixes: compute only the similarity (visible-token LCS) for the matrix and the full ranges only for chosen pairs; lower the per-line token cap for the matrix; check `ctx` between rows. | open |
| R1-3 | Important | | `internal/infrastructure/git/worktree_change_proxy.go:32-39` (fixed options / env), `:370-381` (parseHunks) | With `git config --global diff.suppressBlankEmpty true` (a stock git option), git prints an empty context line as an empty line instead of `" "`. `parseHunks` hits `default: unexpected patch line ""` and `GetFileChange` fails for **every** file whose section contains a blank unchanged line (verified on git 2.50.1). ARCH §3.3 promises "every diff uses the same fixed options so user config never changes the answer". Fix: add `diff.suppressBlankEmpty=false` to `readOnlyEnvironment` (GIT_CONFIG_COUNT), or parse an empty line inside a hunk as an empty unchanged line. | open |
| R1-4 | Important | security | `internal/infrastructure/git/worktree_change_proxy.go:430-471` (fingerprintOf / hashFile) | The last path component is checked with `os.Lstat` and then opened with `os.Open`, which follows links and blocks on FIFOs. The agent controls the Worktree folder: a loop that swaps `login.go` (marked viewed) between a regular file and a FIFO makes the Developer's `ListChanges` / `MarkViewed` hang forever inside `open(2)` (no timeout, no `ctx`), leaking a goroutine per request; swapping in a symlink makes the daemon read and hash a file outside the Worktree (only the hash is kept, but the "links are never followed" guarantee of ARCH §3.3 is broken). Fix: open with `O_RDONLY\|O_NOFOLLOW\|O_NONBLOCK`, `Fstat` the opened descriptor and require a regular file. | open |
| R1-5 | Nit | | `internal/change/domain.go:474-478`, `:613-620`; unit test `domain_test.go:233-236` | With whitespace ignored, "result = foo bar + compute(value)" → "result = baz qux + compute(value)" yields two ranges per side (`[9,12) [13,16)`) instead of one joined stretch; with whitespace shown it is `[9,16)`. ARCH says whitespace is "never marked" in that mode; whether the PRD's joining rule still applies is a spec question — see CONTRACT.md BR-04, needs main-agent's ruling. | open |
| R1-6 | Nit | | `internal/change/domain.go:456-472` | Similarity counts the characters of a *token-count* LCS, not the most shared characters: "longidentifier x y z" → "x y z longidentifier" scores 0.18 (LCS picks x,y,z) although 14 of 17 visible characters could be shared, so the lines are banded without Changed Words. Heuristic edge; document or weight the LCS by rune length. | open |
| R1-7 | Nit | | `internal/infrastructure/git/worktree_proxy.go:295-327` (withThrowawayIndex), `worktree_change_proxy.go:84` | Every Changes request now runs `git add -A` under `exec.CommandContext`; when the client cancels, git is SIGKILLed and its lock file `$TMPDIR/cajex-index-*.lock` is left behind (the deferred `os.Remove` only removes the index copy). Harmless but accumulates in the temp folder; remove `name + ".lock"` in the same defer. | open |

Fail conditions in `.sdd/REVIEW.md` checked explicitly: no network listener added; no home/socket permission change;
no agent-facing entry point (the change service is Developer-facing; project comes from the request and is enforced in
`ChangeUseCase.resolve`, `internal/change/usecase.go:25-38`); git commands are `exec` argument lists with paths after
`--`, `GIT_LITERAL_PATHSPECS=1`, base branch starting with `-` refused (`worktree_change_proxy.go:93-95`); dependency
direction respected (`internal/change` imports no infrastructure, proto types stay in `delivery.go`); entity has only
`ToDomain()`; mocks embed `mock.Mock` and only call `m.Called`; persistence through GORM `AutoMigrate` and parameterised
`Where` (same pattern as the existing repositories); no secrets or tokens in errors; no subprocess left running.
Path escape for client-supplied paths is closed by `NewFilePathVo` (`domain.go:82-88`); R1-4 is the remaining
link-following gap.

### Spec gaps

- A file whose type changed (symlink ↔ regular file) — listed as modified, and opening it must show its sections
  (or a defined answer). Add a US-04 scenario.
- The answers must not depend on the Developer's git configuration (e.g. `diff.suppressBlankEmpty`,
  `diff.indentHeuristic`, `diff.renameLimit`). Add as a non-functional requirement if intended.
- A performance scenario for long changed lines (e.g. 100 + 100 lines of 300+ tokens) so NFR "< 1 s" is testable.

---

## Round 2 — BLOCKED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (`claude-opus-5-5`, Anthropic) as review-agent; fixes written by imple-agent (sonnet) —
  fresh context: **partial** (same review-agent session as round 1, continued after a context summary; it wrote no
  code; it re-ran `/contract` first, as the SDD flow asks).
- Reviewed: `fc38886..dadeb82` · working tree clean
- Files reviewed: 7 (ignored: 3 — `.sdd/**`: ARCH.md rulings, AC-REPORT.md, SECURITY-SCAN.json; ARCH.md read as design)
- Scanners: none installed (`sec_scan.py --base fc38886`: built-in secret checks on added lines, 0 candidates) ·
  KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner (`govulncheck`, `gosec` absent); 0 outside-diff candidates. `go vet ./...`,
  `go test ./...` and `go test -tags acceptance ./test/acceptance/...` all green on `dadeb82`. Probes backing the
  verdicts below ran on a scratch copy of the tree at `dadeb82` and a scratch git repo, outside the worktree
  (git 2.50.1, go 1.27.4, Apple silicon).
- Actively exploited (KEV), anywhere in the repo: none reported

### Round 1 findings re-checked

| ID | Round 2 verdict | Evidence |
|----|-----------------|----------|
| R1-1 | **fixed** | `parseHunks` (`worktree_change_proxy.go:351-401`) resets to file-header mode on `diff --git ` and reads a type change as two consecutive hunks. Scratch repo: symlink → file and file → symlink both open; numstat (2/1) matches the hunks; `FileDiffDomain.Sections` / `UnchangedLines` number them old 1 / new 1-2 with no gap; symlink → binary is listed binary and never parsed. Tests `worktree_change_proxy_test.go:929-975`, `:999-1029`. |
| R1-2 | **open (narrowed)** | The m × n matrix now computes only the visible-token similarity and is guarded by a 20 M comparison budget: 100 + 100 lines × 600 visible tokens now 0.09-0.22 s (was 3.8 s / 32.8 s). The **in-order fallback** is still unbounded — see the round-2 row below. |
| R1-3 | **fixed** | `diff.suppressBlankEmpty=false` forced in `readOnlyEnvironment` (`worktree_change_proxy.go:33-38`), and an empty line inside a hunk is read as an empty unchanged line only while both sides still expect lines (`:380-383`). Test `:977-997` sets the option globally and per repo. |
| R1-4 | **open (narrowed)** [security] | Last component fixed: `fingerprintFile` opens with `O_RDONLY\|O_NOFOLLOW\|O_NONBLOCK` and decides by `Fstat` (`:457-487`) — no hang on a FIFO, no following a final symlink (test `:1031-1084`). The intermediate components are still checked with `Lstat` and then traversed by the kernel during `open` — see the round-2 row below. |
| R1-5 | **fixed** | Ruling ARCH §3.2 (`777ef6e`). `markChanged` (`domain.go:630-644`) now joins a whitespace token between two marked tokens in both settings: "result = foo bar + compute(value)" → "result = baz qux + compute(value)" gives `[9,16)` / `[9,16)` shown and ignored. Whitespace-only differences stay unmarked when ignored ("a b c" → "a  b  c": none). |
| R1-6 | **fixed** | Ruling ARCH §3.2. `matchTokens` (`domain.go:580-628`) is weighted by the rune length of each matched token; "longidentifier x y z" → "x y z longidentifier" now 0.82, paired, ranges old `[14,20)` new `[0,6)`. The greedy match on equal tokens stays optimal because both sides of a match carry the same weight. |
| R1-7 | **fixed** | `withThrowawayIndex` removes `<copy>.lock` too (`worktree_proxy.go:304-305`); test `worktree_change_proxy_error_test.go:170-183`. |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R1-2 | Important | | `internal/change/domain.go:335-343` (in-order fallback), `:527-542` (`Similarity` per i-th pair: full visible-token LCS up to 1000 × 1000), `:307-313` + `:547-557` (`Ranges` per chosen pair: a second full LCS on all tokens) | The fallback is taken exactly for the big runs (m × n > 10 000 or > 20 M comparisons) and does `min(m, n)` × two LCS runs with no total budget and no `ctx` check. One run of removed + added rows of ~300 comma-separated fields with 80 % of each row unchanged (a regenerated CSV / fixture), measured in `MarkChangedWords` alone: 500 + 500 rows → 1.11 s; 1000 + 1000 → 2.24 s; 2500 + 2500 (exactly 5000 changed lines, not large) → 5.55 s. ARCH §3.2 states the target "opening any file with ≤ 5000 changed lines answers in under 1 s". Fix idea: count the fallback's per-pair comparisons against the same budget (or a per-run budget) and switch to prefix/suffix trimming for the rest; check `ctx` between pairs. | open (narrowed, round 2) |
| R1-4 | Important | security | `internal/infrastructure/git/worktree_change_proxy.go:436-452` (`fingerprintOf`: `Lstat` on each folder, then `fingerprintFile(filepath.Join(...))`), `:457-461` (`O_NOFOLLOW` covers only the last component) | The agent owns the Worktree folder. It atomically swaps folder `src` with a symlink `lnk → /some/outside/dir` in a loop (`renamex_np(RENAME_SWAP)` on macOS, `renameat2(RENAME_EXCHANGE)` on Linux) while the Developer lists changes with a Viewed Mark on `src/login.go`. `Lstat("src")` sees a folder, then `open("…/src/login.go", O_NOFOLLOW)` follows the swapped-in `src` link: the daemon hashes `/some/outside/dir/login.go`. Probe at `dadeb82`: 653 of 999 287 `fingerprintOf` calls returned the hash of the outside file. ARCH §3.3 promises "never follows links … never leaves the folder". Impact is low (only a sha256 is computed and only a viewed/changed-since-viewed boolean leaves the daemon; no hang thanks to `O_NONBLOCK`), but it is the same link-following class R1-4 named and the guarantee does not hold. Fix: resolve the path inside an `os.Root` opened on the checkout (Go ≥ 1.24 refuses escapes through any component), or walk each component with `openat(…, O_NOFOLLOW\|O_DIRECTORY)` and open the last with `O_NOFOLLOW\|O_NONBLOCK` relative to that descriptor. A human may dismiss this if the residual risk is accepted. | open (narrowed, round 2) |

No new defect found in the rest of the round-2 diff. Checked explicitly: the weighted LCS backtrack (equal-token match,
tie-breaking towards keeping whitespace aligned) still yields a maximal alignment; `Similarity` no longer depends on
the whitespace setting, so pairing is identical in both settings; `int32` cell values cannot overflow (≤ runes of a
≤ 1000-token line); `removedVisible * addedVisible` is `int` (64-bit); `parseHunks` cannot index an empty `hunks` on a
`\` line (only reachable after a hunk); an empty line where only one side is still due is still refused; the forced
`GIT_CONFIG_COUNT=2` keeps `core.quotepath=off`. Fail conditions in `.sdd/REVIEW.md` re-checked against the round-2
diff: no listener, permission, scope, dependency-direction, entity, mock, SQL or subprocess change; git still invoked
with argument lists only.

### Spec gaps

- Still open from round 1: a performance scenario for long changed lines at the large-file bar (e.g. 2500 + 2500 rows
  of 300 fields) so NFR "< 1 s" is testable for the fallback path, not only for 100 + 100.
- Type change and "answers do not depend on git configuration" are now in ARCH §3.3; main-agent may still add them to
  the PRD as scenarios.

---

## Round 3 — ESCALATED

- Date: 2026-12-09
- Reviewer: Claude Opus 5.5 (`claude-opus-5-5`, Anthropic) as review-agent; fixes written by imple-agent (sonnet) —
  fresh context: **partial** (same review-agent session as rounds 1-2; it wrote no code; it re-ran `/contract` first).
- Reviewed: `8b10c9b..a659469` · working tree clean
- Files reviewed: 4 (ignored: 2 — `.sdd/**`: ARCH.md rulings, AC-REPORT.md; ARCH.md read as design)
- Scanners: none installed (`sec_scan.py --base 8b10c9b`: built-in secret checks on added lines, 0 candidates) ·
  KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner (`govulncheck`, `gosec` absent); 0 outside-diff candidates. `go vet ./...`,
  `go test ./...` and `go test -tags acceptance ./test/acceptance/...` all green on `a659469`. Probes ran on a scratch
  copy of the tree at `a659469` and scratch git repos, outside the worktree (git 2.50.1, go 1.27.4, Apple silicon);
  `os.Root` behaviour read from the go 1.27.4 sources (`os/root_unix.go`, `os/root_openat.go`).
- Actively exploited (KEV), anywhere in the repo: none reported

### Earlier findings re-checked

| ID | Round 3 verdict | Evidence |
|----|-----------------|----------|
| R1-2 | **fixed** | One `ComparisonBudgetDomain` (20 M comparisons) per file, created in `Sections` (`domain.go:244-247`) and charged by the matrix (`:349`), every in-order similarity and every range computation (`:553-556`, `:560-590`); past it, `matchTokens(…, exact=false)` only trims (`:658`). `bestPairs` runs unbudgeted only after the whole matrix was paid for up front. `Sections()` end to end on the scratch copy: 2500 + 2500 rows × 300 fields 0.14-0.16 s (round 2: 5.55 s); × 400 fields (1200 tokens/line) 0.27 s; 1000 + 1000 0.08 s; 500 hunks × (5 + 5) × 300 fields 0.11 s; all < 0.3 s in both whitespace settings. Total work is bounded, so the missing `ctx` check no longer matters. |
| R1-4 | **fixed** (escape) [security] | All access goes through `os.OpenRoot(checkoutPath)` (`worktree_change_proxy.go:426-441`). Same atomic-swap probe as round 2 (`renamex_np(RENAME_SWAP)` of `src` ↔ link to an outside folder), ~58 000 calls: **0** outside hashes (`outside` / `absent` / inside hash only); last-component swap with a link to an outside file: 0 outside hashes; FIFO swapped in (directly or via an inside link): never blocks (`special`). Tests `worktree_change_proxy_test.go:1031-1146`. The new code path introduces R3-1 below. |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R3-1 | Important | | `internal/infrastructure/git/worktree_change_proxy.go:449-456` (`root.Lstat` error other than not-exist / escape → returned as a failure), reached from `internal/change/usecase.go:63` and `:89-92` (`ListChanges`), `:162` (`MarkViewed`) | `os.Root` resolves links in **intermediate** folders (round 2 refused to enter them and answered `absent`) and gives up with `ELOOP` on a loop. Developer marks `pkg/a.go` viewed; the agent runs `rm -rf pkg && ln -s pkg pkg` (or `a → b → a`). git lists `pkg` added and `pkg/a.go` deleted (verified). `Fingerprints(["pkg/a.go"])` fails with `statat pkg/a.go: too many levels of symbolic links`, so **every** `ListChanges` of that Worktree, and `MarkViewed` on that file, fail with an internal error until the Developer happens to unmark the file. Expected (AC-44 / BR-09): the file is listed deleted, not viewed, changed since viewed. The agent controls the folder, so it can deny the Developer the change list at will. Fix: map `ELOOP` (and any other "cannot resolve" error from `os.Root`) to `"absent"`, or walk the parent folders with `root.Lstat` and answer `"absent"` on a link as round 2 did, keeping `os.Root` as the containment boundary; add the looping-folder case to the tests. | open |
| R3-2 | Nit | | `worktree_change_proxy.go:463-470` | `os.Root.OpenFile` always adds `O_NOFOLLOW` itself and, on `ELOOP`, reads the link and **follows** it inside the root (`os/root_unix.go:85-92` → `checkSymlink` → `errSymlink`), so the caller's `O_NOFOLLOW` has no effect and the `ELOOP` branch is reachable only for loops. Probe: `login.go` swapped with a link to `other.go` → 316 of ~74 000 calls hashed `other.go`'s content as `login.go`'s. It never leaves the folder and never blocks, but ARCH §3.3 ("a link swapped in after `Lstat` fails the open (`ELOOP`) and is fingerprinted as a link") does not describe the code. Fix the comment / ARCH, or compare `file.Stat()` with the earlier `Lstat` (`os.SameFile`) and fall back to the link fingerprint when they differ. | open |
| R3-3 | Nit | | `worktree_change_proxy.go:457-458`, `:491-495` | `Lstat` sees a link, the agent swaps the regular file back, `root.Readlink` fails with `EINVAL` and the whole `Fingerprints` call fails. Probe under continuous swapping: ~1 % of calls (598-769 of ~75 000) returned `readlinkat login.go: invalid argument`, so a racing agent makes some Developer `ListChanges` / `MarkViewed` requests fail transiently. Round 2 had the same race on its `ELOOP` path; round 3 widened it. Fix: on a `Readlink` failure retry the file once or answer a fingerprint that never equals a stored one (e.g. `"changing"`). | open |
| R3-4 | Nit | | `worktree_change_proxy.go:444-446` | `pathEscapesRoot` matches the text "path escapes from parent" because the error is unexported. If a future Go reword it, every escaping link turns from `"outside"` into a request failure (the R3-1 symptom). Pin it with a test that builds an escaping link and asserts `"outside"` (the tests at `:1079-1146` partly do), and note the dependency on the go version in a comment. | open |

Checked explicitly and found sound: the budget is created once per `Sections` call (no shared state between requests,
so no data race); an unaffordable `Spend` takes nothing, so later small comparisons can still be exact; `bestPairs`
receives no budget only after its full cost was charged; the whitespace setting can change which comparisons are
exact only after the budget is spent (documented trade-off); `os.Root` is closed by `defer`; `O_NONBLOCK` is honoured
by `os.Root.OpenFile` (`unix.HasNonblockFlag`). Fail conditions in `.sdd/REVIEW.md` re-checked against the round-3
diff: no listener, permission, scope, dependency-direction (`ComparisonBudgetDomain` lives in `internal/change`,
no infrastructure import), entity, mock, SQL or subprocess change; no agent file operation can escape the Worktree.

### Why this round escalates

Round 3 ends with one open `Important`, so per the 3-round limit there is no round 4. The recurring theme across all
three rounds is **fingerprinting a folder the agent controls**: R1-4 (follow / block), R1-4 narrowed (intermediate
swap), now R3-1 (loop → failure) and R3-2 / R3-3 (race edges). Each patch closed one case and opened a neighbour.
Recommendation for the human / main-agent: decide in ARCH §3.3, once, the fingerprint of every non-regular outcome
(missing, link anywhere on the path, loop, escape, special file, a race seen mid-read) and that **no** filesystem
outcome may fail the whole list — then fix R3-1 against that table and cover each row with one test. Line pairing
(R1-2) is resolved and needs no further design work.

### Spec gaps

- PRD: what a Viewed Mark shows when the file's folder is replaced by a link (or a looping link) — today undefined;
  the oracle used here is AC-44's "deleted → not viewed, changed since viewed".
- PRD §7 could state the pairing trade-off now in ARCH §3.2: past one file-wide comparison budget, rows are compared by
  their common start and end only, so some long rows lose their Changed Words.

---

## Round 4 — PASS

- Date: 2026-12-09
- **Authorisation:** round 3 ended `ESCALATED`. The orchestrator (human side of the SDD flow) authorised one final
  round, limited to R3-1…R3-4, after main-agent fixed the design in ARCH §3.3 (`5c60874`, total-fingerprint table).
  This round is that exception to the 3-round limit; no further round is available.
- Reviewer: Claude Opus 5.5 (`claude-opus-5-5`, Anthropic) as review-agent; fix written by imple-agent (sonnet) —
  fresh context: **partial** (same review-agent session as rounds 1-3; it wrote no code; it re-ran `/contract` first).
- Reviewed: `d5374d3..ce04d10` · working tree clean
- Files reviewed: 4 (ignored: 2 — `.sdd/**`: ARCH.md ruling, AC-REPORT.md; ARCH.md read as design)
- Scanners: none installed (`sec_scan.py --base d5374d3`: built-in secret checks on added lines, 0 candidates) ·
  KEV data: 2026-12-09
- Ceiling: no SAST / dependency scanner (`govulncheck`, `gosec` absent); 0 outside-diff candidates. `go vet ./...`,
  `go test ./...` and `go test -tags acceptance ./test/acceptance/...` all green on `ce04d10`. The round-3 probes
  (atomic swaps via `renamex_np(RENAME_SWAP)`, loops, FIFO) were re-run on a scratch copy of the tree at `ce04d10`,
  outside the worktree (git 2.50.1, go 1.27.4, Apple silicon), plus a Unix-socket and a permission probe.
- Actively exploited (KEV), anywhere in the repo: none reported

### Round 3 findings re-checked against the ARCH §3.3 table

| ID | Round 4 verdict | Evidence |
|----|-----------------|----------|
| R3-1 | **fixed** | `Fingerprints` no longer returns per-path errors (`worktree_change_proxy.go:428-441`); `fingerprintOfError` (`:449-457`) maps not-exist / `ENOTDIR` → `absent`, escape → `outside`, everything else → `unreadable`. Probe: `pkg → pkg` loop under a marked `pkg/a.go` → `unreadable`, call succeeds (round 3: `too many levels of symbolic links`). `a → b → a` likewise. Only a vanished Worktree folder (`os.OpenRoot` failing) still fails the call, as the table says. List-level outcome pinned by `usecase_test.go:177-192` (deleted, not viewed, changed since viewed, lines left 4) and `worktree_change_proxy_test.go:1174-1191`. |
| R3-2 | **fixed** (documented) | The useless caller `O_NOFOLLOW` was dropped (`:472`) and ARCH §3.3 now states that `os.Root.OpenFile` follows a link swapped in **inside** the folder, so its target's content may be hashed; the code comment says the same (`:469-471`). Probe: 286 of ~75 000 calls hashed the inside target; 0 outside, never blocks. Code and design now agree. |
| R3-3 | **fixed** | `linkFingerprint` (`:493-500`) maps a `Readlink` failure through `fingerprintOfError`: the swap-back race now gives `unreadable` (679-784 per ~75 000 calls in the probes) instead of failing the request. 0 request failures across ~200 000 raced calls. Test `:1163-1172`. |
| R3-4 | **fixed** | `TestFingerprintIn_AnEscapingLinkIsOutside` (`:1144-1160`) builds real escaping links (absolute folder link, `../` link) and asserts `outside`, so a reworded Go message fails the tests; and per the table a mismatch would only degrade `outside` to `unreadable`, never fail a request. |

### Findings

| ID | Grade | Tags | Location | Failing scenario | Status |
|----|-------|------|----------|------------------|--------|
| R4-1 | Nit | | `internal/infrastructure/git/worktree_change_proxy.go:459-491` vs ARCH §3.3 table row "FIFO / device / socket (by `Lstat` or by `Fstat` of the opened file) → `special`" | The code never looks at the `Lstat` mode for special files; it opens them and relies on `Fstat`. A Unix socket cannot be opened (`EOPNOTSUPP`), so a socket at a marked path fingerprints as `unreadable`, not `special` (probe). Harmless — both are stable non-content fingerprints, a mark taken on a regular file reads as changed since viewed either way, and nothing fails — but the table and the code disagree. Either return `special` when `Lstat` reports `ModeSocket\|ModeDevice\|ModeNamedPipe`, or change the table row. | open |

Checked explicitly and found sound: no path in `fingerprintIn` returns an error any more, and every former error site
maps to a table row; `file.Close` still deferred after a successful open; `O_NONBLOCK` still passed, so a FIFO or a
link to one never blocks (probe: `special`, no hang); permission-denied files and folders → `unreadable` (test
`worktree_change_proxy_error_test.go:149-169`, probe); a link to an unreadable file is still `link:…` (the link
itself is fingerprinted). Security re-check: still 0 outside reads under folder and file swaps; storing `unreadable` /
`outside` as a mark fingerprint discloses nothing. Fail conditions in `.sdd/REVIEW.md` re-checked against the round-4
diff: no listener, permission, scope, dependency-direction, entity, mock, SQL or subprocess change; no agent file
operation can escape the Worktree.

### Spec gaps

- PRD (optional): a scenario for a viewed file whose folder is replaced by a link or cannot be read — "listed, not
  viewed, changed since viewed" — now defined by ARCH §3.3 and pinned by a use-case test.

---

## Dismissals

Human-only. A dismissed `Important` finding no longer blocks.

| ID | Dismissed by | Date | Reason |
|----|--------------|------|--------|
| | | | |

---

## Summary

- Current verdict: **PASS** (round 4 — a final round authorised by the orchestrator after round 3 escalated)
- Open Important: none
- Fixed: R1-1, R1-3, R1-5, R1-6, R1-7 (round 2); R1-2, R1-4 (round 3); R3-1, R3-2, R3-3, R3-4 (round 4)
- Open Nit: R4-1 (socket fingerprints `unreadable` where the ARCH table says `special`)
- Security findings, all rounds: 1 found (R1-4) · 1 fixed · 0 dismissed
- Pre-existing recorded: 0
- Reviewed head: `ce04d10`. Next: main-agent `/pr-prep` on this HEAD, after James confirms the CONTRACT.md
  "Needs James" items (Jev-only statuses contradicted by green tests).
