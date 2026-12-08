# Contract Traceability Matrix — project-context

Contract: PRD.md (v1.0)
Design map: ARCH.md
Implementation: `internal/project/`, `internal/infrastructure/{git,sqlite,uds}/`, `cmd/cajex/project.go`
Evidence: AC-REPORT.md (37/37 pass at 07eabd7); mapped subtests re-run at HEAD `29ac532` for every Jev `violation` (all PASS)
Oracle: Acceptance Criteria (37 scenarios) + Core Business Rules / Edge Cases (9) + NFR (3) = 49 clauses

> **Ceiling:** static conformance audit. Each oracle was derived from PRD text before reading code; the test and the
> code path were each judged against it. Only the single acceptance subtests mapped to disputed clauses were run, as
> corroboration. No invented scenarios were executed.

`Test audit` / `Code audit` are Claude's shadow verdict, recorded before Jev ran. `Jev test` / `Jev code`, `Status`
and `Route` are copied from `jev_audit.py` as returned. Test refs are in `test/acceptance/project_test.go` (`AT:`)
unless stated; `UC` = `internal/project/usecase.go`, `GP` = `internal/infrastructure/git/repository_proxy.go`,
`CLI` = `cmd/cajex/project.go`.

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | Registering a repository's top folder creates a closed Project named after it | Project "shop" at /w/shop exists, has an identifier, is closed | UC:28-60, domain.go:32-41 | AT:151-162 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | unclear 0.32 | ❔ unclear | escalate (disagree) |
| AC-2 | Registering a folder inside a repository registers the repository's top folder | registering /w/shop/src/api yields "shop" at /w/shop | GP:23-37 | AT:164-174 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.92 | ✅ conforms | accept |
| AC-3 | A plain folder cannot be registered | refused "is not a repository"; no Project exists | GP:23-37, UC:38-41 | AT:176-184 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| AC-4 | A folder that does not exist cannot be registered | refused "is not a repository" | GP:23-37 | AT:186-193 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.71 | ✅ conforms | recheck |
| AC-5 | A folder is required to register | refused "folder is required" | UC:28-31 | AT:195-201 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-6 | A repository already registered is refused from a folder inside it | refused "already registered"; exactly one Project | UC:38-46 | AT:207-218 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.69 | ✅ conforms | recheck |
| AC-7 | A repository reached through a link is still the same repository | link to registered repo refused "already registered" | GP:32-36, UC:42-46 | AT:220-230 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.25 | ✅ conforms | escalate (low confidence) |
| AC-8 | The Developer can choose the display name | Project "storefront" at /w/shop exists | domain.go:32-41 | AT:232-240 | asserts-oracle | produces-oracle | shallow 0.16 | produces-oracle 0.13 | 🟠 mis-asserted | escalate (disagree) |
| AC-9 | A default name that is already taken is refused | refused "name already taken" | UC:51-55 | AT:242-250 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.64 | ✅ conforms | recheck |
| AC-10 | A different name resolves a name clash | Project "shop-x" at /x/shop exists | UC:28-60 | AT:252-261 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-11 | A blank name is refused | refused "name must not be blank" | domain.go:36-39 | AT:263-270 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-12 | Listing shows every Project with its open state, ordered by name | list = blog, shop; each with name, top folder, open state; shop open, blog closed | UC:63-73, sqlite/project_repository.go:47-53 | AT:276-294 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | unclear 0.23 | ❔ unclear | escalate (disagree) |
| AC-13 | Listing with no Projects is empty | empty list | UC:63-73 | AT:296-300 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-14 | A Project can be looked up by its identifier | lookup by id shows "shop" at /w/shop | UC:76-82,137-149 | AT:302-311 | asserts-oracle | produces-oracle | asserts-oracle 0.51 | unclear 0.55 | ❔ unclear | escalate (disagree) |
| AC-15 | Looking up an unknown identifier is refused | refused "project not found" | UC:137-149 | AT:313-319 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-16 | A Project can be referred to by its name | opening "shop" by name → open | UC:85-101,137-149 | AT:321-330 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.45 | ✅ conforms | escalate (low confidence) |
| AC-17 | Opening a closed Project gives it a Project Context | "shop" open and shows the moment it was opened | UC:85-101, registry.go:20-29 | AT:336-349 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-18 | Opening an open Project again changes nothing | succeeds; still open with same opened moment | UC:92-94, registry.go:20-29 | AT:351-362 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-19 | Closing an open Project drops its Project Context | "shop" closed | UC:104-113 | AT:364-375 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.39 | ❔ unclear | escalate (disagree) |
| AC-20 | Closing a closed Project changes nothing | succeeds; still closed | UC:104-113 | AT:377-386 | asserts-oracle | produces-oracle | asserts-oracle 0.68 | unclear 0.45 | ❔ unclear | escalate (disagree) |
| AC-21 | Opening an unknown Project is refused | refused "project not found" | UC:137-149 | AT:388-394 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-22 | A Project whose repository is gone cannot be opened | refused "repository is missing"; still closed | UC:95-98 | AT:396-406 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.76 | ✅ conforms | recheck |
| AC-23 | Closing one Project leaves other Projects open | after closing "shop", "blog" still open | registry.go:20-36, UC:104-113 | AT:408-423 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | diverges 0.75 | 🔴 violation | escalate (violation) |
| AC-24 | Removing a closed Project forgets it and leaves the repository alone | not listed; folder and history unchanged | UC:116-127 | AT:429-445 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-25 | An open Project cannot be removed | refused "close the project first"; still listed and open | UC:123-125 | AT:447-459 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-26 | Removing an unknown Project is refused | refused "project not found" | UC:137-149 | AT:461-467 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-27 | A removed repository can be registered again | "shop" exists with a different identifier | UC:47, sqlite:56-58 | AT:469-479 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.71 | ✅ conforms | recheck |
| AC-28 | After a restart every Project is still registered and closed | same id and top folder listed; closed | delivery.go:98-103, registry.go:14-17 | AT:484-505 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.05 | ✅ conforms | escalate (low confidence) |
| AC-29 | The command line adds a Project | output shows "shop", identifier and top folder; success | CLI:94-108 | AT:517-529 | asserts-oracle | produces-oracle | asserts-oracle 0.48 | diverges 0.23 | 🔴 violation | escalate (violation) |
| AC-30 | The command line adds a Project with a chosen name | output shows "storefront" | CLI:46-68,99-102 | AT:531-539 | asserts-oracle | produces-oracle | asserts-oracle 0.44 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| AC-31 | The command line takes a relative folder from where the Developer stands | "shop" at /w/shop exists | CLI:95 | AT:541-553 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-32 | The command line lists Projects with their open state | a line with "shop", top folder and "open"; success | CLI:109-122 | AT:555-572 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | diverges 0.64 | 🔴 violation | escalate (violation) |
| AC-33 | The command line opens, closes and removes a Project by name or identifier | open by name → open; close by id → closed; remove by name → gone; all succeed | CLI:123-140, UC:137-149 | AT:574-590 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | diverges 0.21 | 🔴 violation | escalate (violation) |
| AC-34 | The command line reports a refusal and ends unsuccessfully | told "close the project first"; unsuccessful end | CLI:75-87 | AT:592-602 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-35 | The command line says when the Daemon cannot be reached | told "cannot reach the cajex daemon"; unsuccessful end | CLI:77-80 | AT:604-611 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-36 | An unknown project action shows the project command list | command list naming add/list/open/close/remove; unsuccessful end | CLI:20-44 | AT:613-618 | asserts-oracle | produces-oracle | asserts-oracle 0.55 | produces-oracle 0.75 | ✅ conforms | escalate (low confidence) |
| AC-37 | No project action shows the project command list | command list; unsuccessful end | CLI:20-38 | AT:620-625 | asserts-oracle | produces-oracle | asserts-oracle 0.53 | produces-oracle 0.92 | ✅ conforms | escalate (low confidence) |
| BR-1 | The top folder is the repository's top folder of the folder given, after following links | link / inner folder resolve to the real top folder | GP:23-37 | git/repository_proxy_test.go:16-51 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.92 | ✅ conforms | accept |
| BR-2 | Top folders are unique; display names are unique (exact match) | second registration of same top folder or same name is refused | UC:42-55, entity.go:7-12 | usecase_test.go:36-100; AT:207-250 | asserts-oracle | produces-oracle | asserts-oracle 0.64 | produces-oracle 0.65 | ✅ conforms | recheck |
| BR-3 | Default display name = last part of the top folder | /w/shop → "shop" | domain.go:32-35 | domain_test.go:10-38 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 1.00 | ✅ conforms | accept |
| BR-4 | Referring to a Project: identifier first, then display name | a reference equal to one Project's id and another's name picks the id's Project | UC:137-149 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.73 | 🟡 partial | recheck |
| BR-5 | Open state is not remembered across restarts: every Project starts closed | after restart all closed | delivery.go:98-103 | AT:484-505 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.67 | ✅ conforms | recheck |
| BR-6 | The list is ordered by display name | ascending by name | sqlite/project_repository.go:47-53 | AT:276-294 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.75 | ✅ conforms | recheck |
| BR-7 | Edge: repository deleted after registration — listing and lookup still work; opening is refused; removing works | list/lookup/remove succeed, open refused | UC:63-127 | AT:396-406 (open + lookup only) | shallow | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.63 | ✅ conforms | escalate (disagree) |
| BR-8 | Edge: two clients register the same repository at the same moment — exactly one succeeds, the other gets "already registered" | one success, one "already registered" | UC:35-36 (mutex), entity.go:10 | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.69 | 🟡 partial | recheck |
| BR-9 | Edge: the record store fails — the request fails without leaking internal details; nothing half-registered remains | request fails with a generic message; no partial Project | UC:38-58, rpcerror interceptor | usecase_test.go:52-90; sqlite/project_repository_test.go:59-74 | asserts-oracle | produces-oracle | asserts-oracle 0.23 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| NFR-1 | Each request answers in well under a second for tens of Projects | sub-second answers | UC:28-127 | — | no-test | unclear | no-test 1.00 | unclear 0.31 | ❔ unclear | escalate (low confidence) |
| NFR-2 | Only reachable through the Daemon's owner-only private address; Cajex never writes to a registered repository | service only on the F0 UDS mux; only read-only `git rev-parse` | daemon.go:25-37, GP:24 | AT:429-445 | asserts-oracle | produces-oracle | asserts-oracle 0.32 | unclear 0.39 | ❔ unclear | escalate (disagree) |
| NFR-3 | macOS first; Linux best-effort | runs on macOS | GP, uds/client.go | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.61 | 🟡 partial | recheck |

### Recheck / escalation notes (Status left as Jev returned it)

- **AC-23, AC-29, AC-32, AC-33 (Jev `diverges`, low–mid confidence).** Re-traced by hand: `ProjectContextRegistry`
  is keyed by project id and `Close` deletes only that key (registry.go:32-36); CLI `add` prints
  `registered <name> <id> <root>` (CLI:108); `list` prints `<id>\t<name>\t<open|closed>\t<root>` (CLI:120); open/close/
  remove resolve id-then-name in the use case (UC:137-149). The mapped acceptance subtests, which assert the oracle,
  were re-run at HEAD `29ac532`: all **PASS**. No divergence found; the Jev verdicts were given on narrow code ranges.
- **AC-1, AC-12, AC-14, AC-19, AC-20 (Jev `unclear`).** Same code paths as above; mapped subtests pass (AC-REPORT).
- **AC-8 (Jev `shallow` 0.16).** Test asserts name `storefront` and root = repo, which is the full oracle.
- **BR-7.** Shadow `shallow`: the acceptance test proves lookup still works and open is refused after deletion, but
  no test lists or removes a Project whose repository is gone. Code path for both never calls git (UC:63-73, 116-127).
- **BR-4 / BR-8.** Behaviour is correct by construction (id lookup precedes name lookup; one mutex around
  check-and-create plus `uniqueIndex`), but no test pins id-over-name precedence or concurrent registration.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| UC:32-34 `ErrFolderNotAbsolute` | RPC refuses a relative folder ("folder must be an absolute path") | undocumented in PRD (ARCH §8 records it as a deliberate design decision); not out-of-scope |
| CLI:65 | `--name` on any action other than `add` → command list, exit 2 | undocumented detail of PRD §5 "bad flag → command list" |
| CLI:48 `--home` | home folder override on every project action | covered by PRD §5 home-folder rule; not an orphan in substance |

No code implements an Out-of-Scope item (no rename, move, freeze, repository watching or auto-close).

## Summary

- Conforms: 34/49 clauses ✅ (69%)
- Violations: AC-23, AC-29, AC-32, AC-33 (Jev-only, contradicted by trace and by passing oracle-asserting tests)
- Mis-asserted: AC-8 (Jev-only, 0.16 confidence)
- Partial: BR-4, BR-8, NFR-3
- Gaps: none
- Unclear: AC-1, AC-12, AC-14, AC-19, AC-20, NFR-1, NFR-2
- Orphans: 3 (1 substantive: `ErrFolderNotAbsolute`)
- Jev: ran on 49 clauses
- Needs James: AC-23, AC-29, AC-32, AC-33 (violation, Jev vs shadow disagree); AC-1, AC-8, AC-12, AC-14, AC-19,
  AC-20, BR-7, NFR-2 (disagree); AC-3, AC-5, AC-7, AC-10, AC-15, AC-16, AC-17, AC-21, AC-24, AC-26, AC-28, AC-30,
  AC-34–AC-37, BR-9, NFR-1 (low confidence)

**Shadow verdict (Claude, independent of Jev):** 44 conforms · 3 partial (BR-4, BR-8, NFR-3) · 1 mis-asserted/shallow
(BR-7) · 1 unclear (NFR-1) · 0 violations · 0 gaps. Every PRD acceptance scenario conforms in the shadow audit.
