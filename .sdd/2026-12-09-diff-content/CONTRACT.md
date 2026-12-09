# Contract Traceability Matrix — diff-content (Worktree Changes and Viewed Marks)

Contract: `.sdd/2026-12-09-diff-content/PRD.md` (v1.0)
Design map: `.sdd/2026-12-09-diff-content/ARCH.md`
Implementation: `internal/change/`, `internal/infrastructure/git/worktree_change_proxy.go`, `internal/infrastructure/git/worktree_proxy.go`, `internal/infrastructure/sqlite/viewed_mark_repository.go`, `cmd/cajex/changes.go`
Evidence: `.sdd/2026-12-09-diff-content/AC-REPORT.md` (used as a signal only; every Then was re-judged from the PRD)
Oracle: Acceptance Criteria — 72 clauses (54 AC · 15 BR incl. edge cases and §5 command line · 3 NFR)
HEAD audited: `ce04d10` (round 4; round 3 audited `a659469`, round 2 `dadeb82`, round 1 `2a3a3a2`)

> **Ceiling.** Static conformance audit. Oracles were written from the PRD before any code was opened; test and code
> were then judged against the oracle independently. Corroboration only: round 1 ran
> `go test -tags acceptance ./test/acceptance/... -run TestChanges` (all green on `2a3a3a2`); round 2 ran `go test ./...`
> and the full acceptance suite on `dadeb82` (all green), plus throw-away probes run **outside the repo** (scratch copy
> of the package at `dadeb82` / scratch git repo) to confirm or clear the suspected violations below. No project file
> was changed.
>
> **Round 4 scope** (authorised by the orchestrator beyond the 3-round limit, for R3-1…R3-4 only). The round-4 diff
> `d5374d3..ce04d10` touches only fingerprints; AC-43, AC-44, BR-09 and NFR-02 were re-audited and re-sent to Jev.
> `go vet ./...`, `go test ./...` and the full acceptance suite are green on `ce04d10`. Ruling applied: ARCH §3.3
> total-fingerprint table (main-agent, `5c60874`).
>
> **Round 3 scope.** Same 13 clauses re-audited and re-sent to Jev against `a659469` (the round-3 diff `8b10c9b..a659469`
> touches only line pairing, Changed Words and fingerprints). `go vet ./...`, `go test ./...` and the full acceptance
> suite are green on `a659469`. Rulings applied: ARCH §3.2 (one 20 M comparison budget per file) and §3.3
> (fingerprints through `os.Root`), main-agent `5b3cd75`.
>
> **Round 2 scope.** Only clauses whose code path changed between `fc38886` and `dadeb82` were re-audited and re-sent
> to Jev: AC-10…13, AC-37, AC-43, AC-44, BR-03, BR-04, BR-06, BR-09, NFR-01, NFR-02. Every other row is carried over
> from round 1 unchanged (its code path and test are untouched by the round-2 diff; acceptance tests unchanged, 448/448
> green per AC-REPORT at `1419f1a` and re-run here on `dadeb82`). Ruling applied: ARCH §3.2 (main-agent, `777ef6e`) —
> BR-04 follows the PRD in both whitespace settings.
>
> Phase-1 clause confirmation was not interactive (autonomous review-agent run); clauses are the PRD's own scenarios and rules verbatim.

## Clauses

`Test audit` / `Code audit` are the reviewer's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code` and
`Status` / `Route` are copied as returned by `jev_audit.py`. Concrete form for every clause: the `ChangeService`
response fields of ARCH §3.1 and the CLI output of ARCH §3.4. `T` = `test/acceptance/changes_test.go`,
`D` = `internal/change/domain.go`, `U` = `internal/change/usecase.go`, `P` = `internal/infrastructure/git/worktree_change_proxy.go`.

### US-01 — Range

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-01 | All changes hold committed and uncommitted work | list without Range = exactly a.txt (modified), b.txt (added) | P:66-89, P:172-214 | T:347 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | unclear 0.17 | ❔ unclear | escalate (disagree) |
| AC-02 | Committed only | exactly a.txt | P:76-77 | T:357 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | unclear 0.57 | ❔ unclear | escalate (disagree) |
| AC-03 | Uncommitted only | exactly b.txt (added) | P:69-70 | T:365 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| AC-04 | An edit to a committed file that is not yet committed counts as uncommitted | exactly c.txt modified, +1 −1 | P:69-70, P:197-208 | T:374 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-05 | A staged but uncommitted file counts as uncommitted | Uncommitted and All = exactly d.txt (added); Committed empty | P:68-89 | T:387 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-06 | Work added to the Base Branch after the split-off is never shown | c.txt in none of the 3 lists | P:92-104 | T:403 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.20 | ✅ conforms | escalate (low confidence) |
| AC-07 | A file changed in both a commit and the folder shows once with its final content | a.txt once; only section removes "one", adds "three" | P:79, P:130-169 | T:413 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.23 | ❔ unclear | escalate (disagree) |
| AC-08 | A Worktree without changes answers an empty list | empty list, all totals 0, CLI "no changes" | D:212-225, cmd/cajex/changes.go:76-80 | T:430 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-09 | Files git is told to ignore are not shown | debug.log not listed | P:84 (`add -A` honours ignore rules) | T:446 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | unclear 0.15 | ❔ unclear | escalate (disagree) |

### US-02 — Line by line

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-10 | One changed line with its changed word marked | 1 section: unchanged 12-14 (old=new), −15 "timeout = 30", +15 "timeout = 60", unchanged 16-18; only "30" / "60" marked | D:244-290, D:553-693 | T:468 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | not-implemented 0.45 | ❌ gap | escalate (disagree) |
| AC-11 | Changed words are found anywhere in the line, not only at its ends | removed marks exactly "a","y"; added exactly "b","z" | D:580-693 | T:481 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.15 | ✅ conforms | escalate (low confidence) |
| AC-12 | Words inserted into a line are marked only on the added side | added: exactly ", sessions.All"; removed: none | D:580-693 | T:493 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | not-implemented 0.32 | ❌ gap | escalate (disagree) |
| AC-13 | Lines that share nothing are banded without Changed Words | −/+ shown, no Changed Words either side | D:333-406, D:560-578 | T:505 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-14 | Two changes far apart make two sections with their own line numbers | sections 12-18 and 57-63, both sides | P:42, D:240-283 | T:520 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-15 | Line numbers follow inserted lines | §1 old 3-8 / new 3-10, inserted 6,7; §2 −old 60, +new 62, old 57-59 = new 59-61 | D:243-256 | T:536 | asserts-oracle | produces-oracle | asserts-oracle 0.65 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-16 | Changes close together share one section | 1 section 12-25 | P:42 (`-U3 --inter-hunk-context=0`) | T:555 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | diverges 0.12 | 🔴 violation | escalate (violation) |
| AC-17 | Changes 7 unchanged lines apart make two sections | sections 12-18 and 20-26 | P:42 | T:568 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| AC-18 | A change near the top has fewer lines before it | section starts at 1, 1 unchanged line before | P:42, P:361 | T:581 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | unclear 0.08 | ❔ unclear | escalate (disagree) |
| AC-19 | The last line lost its final line break | −"end" and +"end"; only + carries the note | P:368-369, P:393-397 | T:594 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-20 | The last line gained a final line break | − "end" carries the note, + does not | P:368-369 | T:609 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| AC-21 | Opening a file the Range did not change is refused | refused "file not changed" | P:137-140 | T:624 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |

### US-03 — Unchanged lines on demand

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-22 | The unchanged lines between two sections | lines 19-56 in order, text, old = new | D:376-431 | T:637 | asserts-oracle | produces-oracle | asserts-oracle 0.43 | produces-oracle 0.69 | ✅ conforms | escalate (low confidence) |
| AC-23 | Unchanged lines below an insertion carry both numbers | new 20,21,22 ↔ old 18,19,20 with their text | D:407-419 | T:646 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.36 | ✅ conforms | escalate (low confidence) |
| AC-24 | A range beyond the end of the file stops at the last line | 95-120 → 95-100 | D:405 | T:655 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | unclear 0.44 | ❔ unclear | escalate (disagree) |
| AC-25 | An unusable range is refused | 10-5 and start < 1 refused "line range is not valid" | D:377-379 | T:664 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |

### US-04 — Kind of change

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-26 | A renamed file with unchanged content | 1 entry renamed old.css → card.css, 0/0 | P:285-298 | T:678 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-27 | A renamed file whose content also changed is one entry | 1 entry renamed util.go → helpers.go +1 −1; section −old 3 +new 3 | P:147-150, P:321-328 | T:693 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | not-implemented 0.35 | ❌ gap | escalate (disagree) |
| AC-28 | A renamed file still in the folder only | Uncommitted: 1 entry renamed old.css → card.css | P:82-89 | T:713 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-29 | A deleted file | legacy.go deleted 0/88; 1 section removing old 1-88 | P:283, D:240-283 | T:725 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.08 | ✅ conforms | escalate (low confidence) |
| AC-30 | An added file | attempts.go added 31/0; 1 section adding new 1-31 | P:281, D:240-283 | T:747 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-31 | A changed binary file shows its sizes and no lines | binary, old 12,400 B, new 13,100 B, 0/0; no sections | P:217-260, U:122 | T:769 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.84 | ✅ conforms | recheck (mid confidence) |
| AC-32 | An added binary file has only a new size | binary added, new 512 B, no old size | P:228-235 | T:789 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.92 | ✅ conforms | accept |

### US-05 — Whitespace

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-33 | A re-indented file is flagged whitespace only | modified +4 −4, whitespace only | D:165-169, P:185-206 | T:814 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.60 | ✅ conforms | recheck (mid confidence) |
| AC-34 | With whitespace ignored a re-indented file shows no line changes | still listed, whitespace only, 0/0, no sections | D:137-157, P:151-153 | T:828 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-35 | Ignoring whitespace keeps the real changes of a mixed file | only line 10 −/+; not whitespace only | P:151-154 | T:843 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| AC-36 | A file that only lost its final line break is whitespace only | shown +1 −1 ws-only; ignored 0/0 ws-only | P:199-204, D:165-169 | T:858 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.65 | ✅ conforms | recheck (mid confidence) |
| AC-37 | With whitespace shown a changed indentation is marked | removed tab and added two tabs are the only Changed Words | D:580-590, D:666-678 | T:873 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | unclear 0.17 | ❔ unclear | escalate (disagree) |

### US-06 — Large

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-38 | Exactly 5000 changed lines is not large | lines returned, not large | D:172-174 | T:921 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | unclear 0.52 | ❔ unclear | escalate (disagree) |
| AC-39 | 5001 changed lines is large and held back | large in list; open returns counts, large, no lines | D:172-174, U:123-124 | T:937 | asserts-oracle | produces-oracle | asserts-oracle 0.59 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-40 | Asking explicitly returns a large file's lines | full sections | U:125-126 | T:953 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |

### US-07 — Viewed Marks

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-41 | Marking a file viewed updates the counts | login.go viewed; 1 of 4 viewed; 16 lines left | U:153-168, D:212-225 | T:986 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | unclear 0.55 | ❔ unclear | escalate (disagree) |
| AC-42 | A Viewed Mark survives a Daemon restart | still viewed after restart on same store | sqlite/viewed_mark_repository.go:19-29 | T:1006 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-43 | An edit by the agent withdraws the mark | not viewed, "changed since viewed" | D:112-115, P:428-500 | T:1024 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-44 | Deleting a viewed file withdraws the mark | listed deleted, not viewed, flagged | P:449-457, P:459-464 | T:1037 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.37 | ✅ conforms | escalate (low confidence) |
| AC-45 | Marking again clears the flag | viewed, flag gone | sqlite/viewed_mark_repository.go:27-29 | T:1052 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.28 | ✅ conforms | escalate (low confidence) |
| AC-46 | Unmarking | not viewed, not flagged | U:171-181 | T:1065 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.89 | ✅ conforms | accept |
| AC-47 | The mark belongs to the file, not to the Range | viewed in Committed and in Uncommitted | U:45-64 (folder fingerprint) | T:1076 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.37 | ✅ conforms | escalate (low confidence) |
| AC-48 | Marks are kept per Worktree | second Worktree's login.go not viewed | entity.go:8-13 (composite key) | T:1090 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| AC-49 | A path outside the Worktree cannot be marked | "../secret.txt", "/etc/hosts" refused "path is not inside the worktree" | D:82-88 | T:1104 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.83 | ✅ conforms | recheck (mid confidence) |

### US-08 — Scope and safety

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-50 | A Worktree of another Project is refused as unknown | list / open / mark each refused "worktree not found" | U:25-38 | T:1117 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.63 | ✅ conforms | recheck (mid confidence) |
| AC-51 | A removed Worktree is refused | "worktree not found" | U:30-33 | T:1139 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.71 | ✅ conforms | recheck (mid confidence) |
| AC-52 | A Worktree whose folder was deleted by hand is refused | "worktree not found" | U:34 | T:1148 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.95 | ✅ conforms | accept |
| AC-53 | An unknown Project is refused | "project not found" | U:26-29 | T:1157 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.17 | ❔ unclear | escalate (disagree) |
| AC-54 | Reading changes leaves the Worktree untouched | files, staging, branch, commits identical after reading every Range | P:30-35, P:82-89, worktree_proxy.go:293-327 | T:1166 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | unclear 0.35 | ❔ unclear | escalate (disagree) |

### Business rules, edge cases, command line

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| BR-01 | Ranges (All / Committed / Uncommitted, split-off recomputed per request) | as PRD §4 Ranges | P:66-104 | T:347-428 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| BR-02 | Kinds of change, binary sizes, identity by path, git-default renames | as PRD §4 Kinds | P:172-302 | T:678-801 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.67 | ✅ conforms | recheck (mid confidence) |
| BR-03 | Changed Sections: 3 lines context, ≤ 6 apart share one; numbering per side | every changed text file listed opens into its sections — including a symlink ↔ file type change (listed as modified) | P:346-401 (two diff blocks → consecutive hunks), D:244-290 | T:520-592, git proxy test:929-1029 | asserts-oracle | produces-oracle | asserts-oracle 0.81 | diverges 0.32 | 🔴 violation | escalate (violation) |
| BR-04 | Changed Words: pairing ≥ 50 %, in order; word = run of letters/digits/_ or 1 other char; **spaces between two marked words on the same side are marked with them** | in both whitespace settings, "result = foo bar + compute(value)" → "result = baz qux + compute(value)" marks one stretch "foo bar" / "baz qux" per side | D:580-590, D:666-678 | domain_test.go:196-311 | asserts-oracle | produces-oracle | asserts-oracle 0.77 | produces-oracle 0.49 | ✅ conforms | escalate (low confidence) |
| BR-05 | Final line break note; adding/removing it alone is a change | as PRD | P:368-369 | T:594-622 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.69 | ✅ conforms | recheck (mid confidence) |
| BR-06 | Whitespace ignored (spaces, tabs, CR, final break); whitespace-only flag in both settings; empty lines are real | as PRD | P:175-217, D:168-172, D:580-590 | T:814-886, git proxy test:488-497 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.41 | ✅ conforms | escalate (low confidence) |
| BR-07 | Large > 5000 in chosen Range + whitespace setting | as PRD | D:172-174 | T:921-964, domain_test.go:105 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.68 | ✅ conforms | recheck (mid confidence) |
| BR-08 | Unchanged lines on demand: clipped, both numbers, added line no old number | as PRD | D:376-431 | T:637-674 | asserts-oracle | produces-oracle | asserts-oracle 0.69 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| BR-09 | Viewed Marks: per worktree+path, fingerprint/absent, replace, delete, Range/whitespace independent | as PRD; a viewed file whose folder was removed or replaced (e.g. by a link) is listed deleted, not viewed, changed since viewed — the list still answers | U:45-74, U:153-181, P:428-500 (total fingerprints) | T:986-1113, usecase_test.go:177-192, git proxy test:1174-1191 | asserts-oracle | produces-oracle | mis-asserted 0.47 | produces-oracle 0.64 | 🟠 mis-asserted | escalate (disagree) |
| BR-10 | Totals: files, added, removed, viewed, lines left | as PRD | D:212-225 | T:986-1004 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.73 | ✅ conforms | recheck (mid confidence) |
| BR-11 | Scope: project by id or Display Name; worktree must belong to it | as PRD | U:25-38 | T:1117-1164 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.88 | ✅ conforms | accept |
| BR-12 | Base Branch no longer exists → "base branch not found" | refusal | P:92-104 | git proxy test:200-226 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.75 | ✅ conforms | recheck (mid confidence) |
| BR-13 | Invalid UTF-8 replaced by U+FFFD, still shown | replacement char | P:399-401, D:425 | git proxy test:624-633 | asserts-oracle | produces-oracle | asserts-oracle 0.48 | produces-oracle 0.87 | ✅ conforms | escalate (low confidence) |
| BR-14 | Worktree changing during a read: some moment, no locking | no lock taken | P:66-89 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.65 | 🟡 partial | recheck (mid confidence) |
| BR-15 | §5 Command line: list (Range, ignore whitespace, "no changes"), open (large), unchanged lines, mark/unmark | as PRD §5 | cmd/cajex/changes.go | T:1195-1290 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.79 | ✅ conforms | recheck (mid confidence) |
| NFR-01 | Performance: list ≤ 200 files < 1 s; open file ≤ 5000 changed lines < 1 s | open < 1 s for any file ≤ 5000 changed lines | D:244-290 (one budget per file), D:333-406, D:553-665 | domain_test.go:720-849 (100 + 100 × 900 tok; 2500 + 2500 rows at the large bar; whole-file budget) | asserts-oracle | produces-oracle | asserts-oracle 0.19 | unclear 0.52 | ❔ unclear | escalate (disagree) |
| NFR-02 | Security: named project only, no path escape, reading never writes | as PRD | U:25-38, D:82-91, P:428-500 (`os.Root`) | T:1104-1191, git proxy test:1079-1191 | asserts-oracle | produces-oracle | asserts-oracle 0.60 | produces-oracle 0.77 | ✅ conforms | recheck (mid confidence) |
| NFR-03 | Compatibility: git ≥ 2.38 | works on git ≥ 2.38 | P:30-44 | — | no-test | produces-oracle | no-test 1.00 | unclear 0.33 | ❔ unclear | escalate (disagree) |

### Notes on the reviewer's own verdicts (shadow)

**Round 4 (`ce04d10`).**

- **BR-09 — resolved (shadow).** Fingerprints are total (P:428-500): any error resolving or reading one path maps to
  `"absent"` / `"outside"` / `"unreadable"`, never to a failed request. Scratch probe at `ce04d10`: `pkg → pkg` loop
  under a marked `pkg/a.go` → `unreadable`, the call succeeds (round 3: `too many levels of symbolic links`, whole
  list failed). `usecase_test.go:177-192` asserts the oracle at the list level (deleted, not viewed, changed since
  viewed, lines left counted); `git proxy test:1174-1191` asserts git lists the file deleted and the fingerprint
  differs from the one taken before. Jev picked `mis-asserted 0.47` — it was shown only the proxy test, which asserts
  the fingerprint, not the list outcome; the use-case test does assert the list outcome. Status stays as the script set
  it (`🟠 mis-asserted / escalate (disagree)`).
- **NFR-02 — conforms.** Round-3 swap probes re-run at `ce04d10`: 0 outside hashes across ~200 000 calls, no hang,
  no request failure (race cases now `unreadable`).

**Round 3 (`a659469`).**

- **NFR-01 — resolved (shadow).** One `ComparisonBudgetDomain` of 20 M comparisons now covers the whole file (matrix,
  in-order similarities and ranges; D:244-406, D:553-665); once spent, pairs are judged by prefix/suffix trimming only.
  Scratch copy at `a659469`, `Sections()` end to end: 2500 + 2500 rows × 300 fields → 0.14-0.16 s (round 2: 5.55 s);
  1000 + 1000 → 0.08 s; 2500 + 2500 × 400 fields (1200 tokens/line) → 0.27 s; 500 hunks × (5 + 5) × 300 fields →
  0.11 s; every shape measured stays under 0.3 s in both whitespace settings. Trade-off (documented in ARCH, allowed by
  PRD §7 risks): after the budget is spent, rows whose first and last fields both changed lose their Changed Words.
  Pinned by `domain_test.go:756-849`. Jev: `unclear 0.52` → status stays `❔ unclear / escalate (disagree)`.
- **BR-09 — violation (shadow), new in round 3.** `os.Root` resolves links in intermediate folders and returns
  `ELOOP` for a link loop; `fingerprintIn` turns that into an error (P:448-457). Scratch repo: commit `pkg/a.go`, mark it
  viewed, then the agent runs `rm -rf pkg && ln -s pkg pkg`. git lists `pkg` added and `pkg/a.go` **deleted**; the
  oracle (AC-44 / BR-09) is "listed deleted, not viewed, changed since viewed", but `Fingerprints(["pkg/a.go"])` fails
  with `statat pkg/a.go: too many levels of symbolic links`, so `ListChanges` (U:89-92) and `MarkViewed` fail for the
  whole Worktree. Round 2 answered `absent` here. Same for a two-link loop `a → b → a`. No test covers a linked or
  looping folder under a marked path (`shallow`). Jev: `produces-oracle 0.51` → status `✅ conforms / escalate
  (disagree)`; recorded as review finding R3-1.
- **BR-03, BR-04, AC rows** — shadow unchanged (conform); acceptance tests green. Jev moved AC-37 to `unclear 0.17`
  (route `escalate (disagree)`); its test is green and the code path (`Ranges` with whitespace shown) only gained the
  budget argument, which is `nil`-free here because the file is tiny.

**Round 2 (`dadeb82`).**

- **BR-03 — resolved (shadow).** `parseHunks` now restarts its file header on a second `diff --git` block and reads the
  two blocks of a type change as consecutive hunks (P:351-401). Probe (git 2.50.1): symlink → file gives
  `{1,1,0,0}` removing the link target and `{0,0,1,2}` adding the file; numstat 2/1 agrees with the hunks; the domain
  numbers them old 1 / new 1-2 with no gap (scratch probe on `Sections` and `UnchangedLines`). symlink → binary file is
  listed binary and never parsed. Pinned by `git proxy test:929-975` (both directions + committed range). Jev still
  picks `diverges 0.29` (route `escalate (violation)`); the status stays as the script set it, but the reviewer's shadow
  is `asserts-oracle / produces-oracle` and the mapped tests are green.
- **BR-04 — resolved.** Ruling ARCH §3.2: joined in both settings. Probe: "result = foo bar + compute(value)" →
  "result = baz qux + compute(value)" → old `[9,16)`, new `[9,16)` with whitespace shown **and** ignored; "foo bar" →
  "baz qux" → `[0,7)` both settings; whitespace-only differences still unmarked when ignored ("a b c" → "a  b  c": no
  ranges; "\tx = 1" → "\t\tx = 1": no ranges). `domain_test.go:233-252` now asserts the PRD outcome.
- **NFR-01 — still a violation (shadow), narrowed.** The 100 + 100 run is fixed: 100 × 100 lines of 600 visible tokens
  now take 0.09-0.22 s (was 3.8 s / 32.8 s). But the in-order fallback (taken when m × n > 10 000 **or** the 20 M
  comparison budget is exceeded, D:333-343) still runs a full visible-token LCS for every i-th pair and a full
  all-token LCS for every chosen pair, with no total budget. Measured on a scratch copy of the package at `dadeb82`
  (`MarkChangedWords` only, Apple silicon, go 1.27.4), lines of `k12, k40, …` with 80 % of fields shared per row:
  500 + 500 lines × 300 fields (600 visible tokens) → **1.11 s**; 1000 + 1000 → **2.24 s**; 2500 + 2500 (exactly the
  5000-line bar) → **5.55 s**; 2500 + 2500 × 150 fields → 1.42 s; × 100 fields → 0.65 s. A regenerated CSV/fixture of
  ~1000 rows × 300 columns is well under the "large" bar and must open in < 1 s. The only performance test
  (`domain_test.go:712-733`) covers the 100 + 100 shape, so it is `shallow` against "any file ≤ 5000 changed lines".
  Jev: `unclear 0.63` → status `❔ unclear / escalate (disagree)`.
- **NFR-02 — conforms (shadow), with a review note.** Client paths still cannot escape (`NewFilePathVo`). Review
  finding R1-4 (residual) records that a race on an *intermediate* folder lets fingerprinting hash a file outside the
  Worktree; nothing outside is ever returned to any client, so the PRD-level outcome holds.

**Round 1 (`2a3a3a2`), kept for history.**

- **BR-03 — type change cannot be opened.** Probe (git 2.50.1, scratch repo): commit a symlink `l`, replace it with a
  regular file. `git diff --raw` lists `T` (→ `modified`, correct), but the one-file patch is **two** diff blocks
  (`deleted file mode 120000` … then `new file mode 100644` …). `parseHunks` (P:354-357) treated the second
  `diff --git` line as "hunk longer than its header says" and errored. Jev independently picked `diverges`.
- **BR-04 — spaces between marked words in the ignore-whitespace setting.** Ranges `[9,12) [13,16)` vs `[9,16)`;
  PRD vs ARCH ambiguity, escalated to main-agent (ruled in `777ef6e`).
- **NFR-01 — opening a file with long changed lines.** 100 + 100 lines of ~300 tokens → 3.8 s; ~900 tokens → 32.8 s.

### Notes on recheck / escalate routes

Jev's code confidence is low on most AC rows because the outcome is decided by git (hunk shape, rename detection,
ignore rules) rather than by the code shown. For every AC row the reviewer's shadow is `asserts-oracle /
produces-oracle`, and the mapped acceptance test was run and passed on `2a3a3a2`; in particular AC-16 (`violation`,
Jev 0.12) is contradicted by its green test, which asserts exactly one section 12-25. AC-10 / AC-12 / AC-27 (`gap`)
are implemented at the cited sites and pinned by green tests. Statuses are left as the script set them.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| P:459-491 | Fingerprint `"special"` for devices/pipes, `"directory"` for folders, `"unreadable"` for any path that cannot be resolved or read (round 4) | undocumented (harmless refinement of "fingerprint of content") |
| P:444-457 | A path leading outside the folder fingerprints as `"outside"` (round 3) | undocumented in the PRD (harmless; ARCH §3.3) |
| U:146-148 | `GetUnchangedLines` on a binary file returns an empty list instead of a refusal | undocumented |
| U:171-181 | Unmarking a path that has no mark succeeds silently | undocumented |
| U:153-168 | A file can be marked viewed even if it is not in the current list | undocumented |

No orphan implements an Out-of-Scope item (no staging/discarding/commenting/merging/colouring/folding).

## Summary

Round 4 — HEAD `ce04d10`

- Conforms: 51/72 clauses ✅ (70.8 %) — script statuses (BR-09 moved from conforms to mis-asserted by Jev; AC-43,
  AC-44, NFR-02 kept theirs). Reviewer shadow: **70/72** — every clause conforms except BR-14 (🟡 partial, no test for
  "no locking against the agent") and NFR-03 (❔ git ≥ 2.38 not testable by reading).
- Violations: AC-16 and BR-03 — Jev-only; both contradicted by green tests that assert the oracle and by the
  reviewer's probes. **No reviewer-shadow violation remains.**
- Mis-asserted: BR-09 (Jev-only; the use-case test asserts the oracle — see Notes)
- Partial: BR-14 — 🟡
- Gaps: AC-10, AC-12, AC-27 (Jev only; contradicted by green tests) — ❌
- Unclear: AC-01, AC-02, AC-07, AC-09, AC-18, AC-24, AC-37, AC-38, AC-41, AC-42, AC-53, AC-54, NFR-01, NFR-03 — ❔
- Orphans: 5 — as round 3; the fingerprint orphan now also covers `"unreadable"` (P:449-457), documented in ARCH §3.3.
- Jev: round 1 ran on 72 clauses; rounds 2-3 re-ran 13; round 4 re-ran 4 (AC-43, AC-44, BR-09, NFR-02).
- Needs James (route `escalate`) — the script's statuses that the reviewer believes are wrong, for a human to confirm:
  - **violation:** BR-03 (Jev `diverges 0.32`; fixed in round 2, pinned by green tests), AC-16 (Jev-only, test green)
  - **disagree:** BR-09 (Jev `mis-asserted 0.47`; `usecase_test.go:177-192` asserts the list outcome), NFR-01
    (reviewer: < 0.3 s on every measured shape; Jev unclear), AC-37, NFR-03, AC-01, AC-02, AC-07, AC-09, AC-10, AC-12,
    AC-18, AC-24, AC-27, AC-38, AC-41, AC-42, AC-53, AC-54
  - **low confidence:** AC-03…06, AC-11, AC-13…15, AC-17, AC-19, AC-20, AC-22, AC-23, AC-25, AC-26, AC-28…30, AC-35,
    AC-39, AC-40, AC-44, AC-45, AC-47, AC-48, BR-01, BR-04, BR-06, BR-13

**Contract verdict (round 4): PASS (reviewer)** — no behaviour violation remains by the reviewer's own audit, backed
by green unit and acceptance suites and probes. The script statuses listed under Needs James (Jev-only violations /
gaps / mis-asserted, each contradicted by a green test that asserts the oracle) are left for James to confirm before
`/pr-prep`; BR-14 stays 🟡 (a test for "no locking" is optional).

Round 3 — HEAD `a659469`: FAIL (BR-09 regressed: a looping linked folder failed the whole list). Script 52/72, shadow 69/72.

Round 2 — HEAD `dadeb82`: FAIL (NFR-01 violation on the in-order fallback). Script 53/72, shadow 69/72.

Round 1 — HEAD `2a3a3a2`: FAIL (BR-03 and NFR-01 violations; BR-04 needed a ruling). Script 53/72, shadow 67/72.
