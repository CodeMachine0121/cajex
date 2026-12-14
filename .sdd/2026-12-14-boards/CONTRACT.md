# Contract Traceability Matrix — Boards

Contract: PRD.md (v1.0)
Design map: ARCH.md (§7 Traceability)
Implementation: `internal/agent` (Board entity / domain / use case / delivery), `internal/infrastructure/sqlite/board_repository.go`,
`internal/orchestrator` (spawn `board`, list `board`), `cmd/cajex` (`board.go`, `--board`, `subtreeProcedures`), `tui/` (tab row, palette, confirm)
Reviewed HEAD: `c3f7098`
Evidence: `AC-REPORT.md` (50/50 Boards scenarios pass at `6ed64c1`; tests then committed at `c3f7098`)
Oracle: Acceptance Criteria — 49 Gherkin scenarios (outlines counted once) + 9 business rules + 3 NFRs = **61 clauses**

> **Ceiling.** Static conformance audit: each clause's oracle was derived from the PRD text before any code was read,
> then the acceptance test and the production code path were judged against it independently. No new probes were
> written and no invented scenario was executed; AC-REPORT.md is corroborating evidence only.

`Test audit` / `Code audit` are the reviewer's (Claude Opus) shadow verdict, recorded before Jev ran. `Jev test` /
`Jev code` are Jev's picks with confidence. `Status` and `Route` are copied from `jev_audit.py` **as returned**;
re-check findings are in the Notes below the table.

T = `test/acceptance/boards_test.go`, U = `internal/agent/board_usecase.go`.

## Clauses

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | US-01 A Project always has a Main Board | Listing the Boards of a pre-Boards Project gives exactly one Board, "Main" | U:15 `ListBoards`, `board_domain.go:74` virtual Main | T:292 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.47 | ✅ conforms | escalate (low confidence) |
| AC-2 | US-01 Agents that existed before Boards are on Main | "api-lead" is shown on "Main" | `domain.go` ToDto (`boardID ""` → Main), U:196 | T:306 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-3 | US-01 A Root Agent started from the command line without a Board is on Main | new agent on "Main" | U:140 `resolveBoard` (blank, no parent) | T:325 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-4 | US-01 Boards belong to one Project | "shop"'s list lacks "search" of "blog" | `board_repository.go:52` `ListByProject` | T:336 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.60 | ✅ conforms | recheck |
| AC-5 | US-02 Naming a Board that does not exist opens it | "boards" exists after Main; "boards-lead" on it | U:140 (create), `spawn_domain.go:113` | T:352 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.48 | ✅ conforms | escalate (low confidence) |
| AC-6 | US-02 A teammate started without a Board joins the starter's Board | "boards-imple" on "boards" | U:142 (parent's BoardID) | T:376 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.53 | ✅ conforms | escalate (low confidence) |
| AC-7 | US-02 Naming an existing Board joins it, whatever the letter case | teammate on "boards"; still exactly one "boards" | `board_domain.go:38` key, U:167 `FindOpenByKey` | T:388 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-8 | US-02 Naming Main puts the teammate on Main | teammate on "Main" | U:162 `IsMain` | T:400 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-9 | US-02 A queued teammate is already on its Board | teammate queued and on "search" | `usecase.go:150` resolve before `Admit` | T:411 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.80 | ✅ conforms | recheck |
| AC-10 | US-02 A Board name that cannot be used is refused (a/b, a\b, ., ..) | refused with the folder-name message; no agent, no Board created | `board_domain.go:44`, `spawn_domain.go:113`, `usecase.go:113` | T:426 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-11 | US-02 A blank Board name means the starter's Board | teammate on "boards" | U:141 | T:442 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.64 | ✅ conforms | recheck |
| AC-12 | US-02 Every agent can see each agent's Board | any agent sees "boards-lead" on "boards" | orchestrator `TeamAgentDto.Board`, MCP `board` | T:453 | asserts-oracle | produces-oracle | asserts-oracle 0.71 | unclear 0.39 | ❔ unclear | escalate (disagree) |
| AC-13 | US-03 The Developer opens a Board from the command line | "Main", "release" in that order | U:33 `OpenBoard`, `cmd/cajex/board.go` | T:487 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-14 | US-03 Opening a Board whose name is taken is refused | refused "board name already taken" | U:48 | T:502 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.99 | ✅ conforms | accept |
| AC-15 | US-03 Opening a Board with a blank name is refused | refused "board name must not be blank" | `board_domain.go:41` | T:516 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.69 | ✅ conforms | recheck |
| AC-16 | US-03 The Developer starts an agent on a Board from the command line | new agent on "release" | `cmd/cajex/agent.go --board`, U:140 | T:526 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.83 | ✅ conforms | recheck |
| AC-17 | US-03 Starting an agent on a Board that does not exist opens it | "hotfix" exists; agent on it | U:174 `createBoardLocked` | T:537 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.65 | ✅ conforms | recheck |
| AC-18 | US-03 The Developer opens a Board from the window | tab "release" after "Main"; page shows "release" empty | `tui/frame_actions.go:94,194`, `agents_page.go:134` | T:548 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.11 | ✅ conforms | escalate (low confidence) |
| AC-19 | US-03 An agent started from the Agents Page goes on the Board shown | new agent on "release" | `tui/frame_actions.go:216` | T:566 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-20 | US-03 An agent may not open a Board on its own | refused "this action is for the Developer only" | `cmd/cajex/daemon.go:189` (OpenBoard not listed) | T:588 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-21 | US-04 Tabs follow the order the Boards were opened, Main first | tabs "Main", "search", "billing" | `board_repository.go:52`, `board_tabs_domain.go:158` | T:617 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| AC-22 | US-04 A tab shows only its Board's agents, arranged as today | search's two agents by the Tile Layout; "billing-lead" nowhere | `agents_page.go:217` filter before `Arrange` | T:628 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.56 | ✅ conforms | escalate (low confidence) |
| AC-23 | US-04 A tab counts its Live Agents | tab reads "search 2" | `board_tabs_domain.go:158`, `window/dto.go:84` | T:647 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-24 | US-04 A tab warns when one of its agents is frozen or failed (4 rows) | tab "search" in warning colour | `window/dto.go:90` `HasBoardWarning` | T:664 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-25 | US-04 A stopped agent is not a failure | tab "search" not in warning colour | `window/dto.go:96` | T:735 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.99 | ✅ conforms | recheck |
| AC-26 | US-04 A Board whose agents have all ended is marked done and stays | tab "search ✓", still there | `board_tabs_domain.go:33,184` | T:749 | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-27 | US-04 A Board with no agents is not marked done | tab "release 0", no "✓" | `board_tabs_domain.go:184` (`total > 0`) | T:764 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | diverges 0.20 | 🔴 violation | escalate (violation) |
| AC-28 | US-04 The window remembers nothing it would lose | tabs "Main" and "search" after reopen | `tui/client/daemon_proxy.go:131` | T:775 | asserts-oracle | produces-oracle | asserts-oracle 0.75 | produces-oracle 0.32 | ✅ conforms | escalate (low confidence) |
| AC-29 | US-04 Boards survive a Daemon restart | "search" still exists; "search-lead" on it | `sqlite/board_repository.go`, `entity.go` `BoardID` | T:788 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | unclear 0.48 | ❔ unclear | escalate (disagree) |
| AC-30 | US-05 ] and [ go to the next and previous Board | "]" from search → billing; "[" twice → Main | `board_tabs_domain.go:97,110`, `agents_page_keys.go:58` | T:823 | asserts-oracle | produces-oracle | mis-asserted 0.55 | produces-oracle 0.37 | 🟠 mis-asserted | escalate (disagree) |
| AC-31 | US-05 [ and ] stop at the ends | Main still shown | `board_tabs_domain.go:110` | T:838 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.71 | ✅ conforms | recheck |
| AC-32 | US-05 Clicking a tab chooses it | "billing" shown | `board_tabs_domain.go:265`, `agents_page_mouse.go:63` | T:852 | asserts-oracle | produces-oracle | asserts-oracle 0.84 | produces-oracle 0.65 | ✅ conforms | recheck |
| AC-33 | US-05 The Command Palette goes to a Board by name | "billing" shown | `tui/palette.go:58`, `frame_actions.go` GoToBoard prefix | T:861 | asserts-oracle | produces-oracle | asserts-oracle 0.89 | unclear 0.20 | ❔ unclear | escalate (disagree) |
| AC-34 | US-05 Going to an agent switches to its Board | "billing" shown, "billing-lead" focused | `agents_page.go:86-104` | T:870 | asserts-oracle | produces-oracle | asserts-oracle 0.73 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-35 | US-06 The Developer closes a Board from the window after confirming | confirm names 1 live agent; on yes lead stopped, tab gone | `frame_actions.go:103`, `confirm.go`, U:61 | T:901 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.31 | ✅ conforms | escalate (low confidence) |
| AC-36 | US-06 Declining the confirmation changes nothing | Board and agents unchanged | `confirm.go` (`n`/`esc`) | T:913 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.40 | ✅ conforms | escalate (low confidence) |
| AC-37 | US-06 Closing a Board whose agents have all ended stops nothing | no agent stopped; tab gone | U:92 (skip exited) | T:927 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-38 | US-06 Closing a Board also cancels its queued agents | queued agent never starts, leaves the Spawn Queue | U:114 → `stop_usecase.go` queued branch | T:946 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-39 | US-06 Main cannot be closed | refused "the Main board cannot be closed" | U:73 | T:965 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-40 | US-06 The agents of a closed Board stay in the record | page hides "search-lead"; CLI list shows it on "search" | closed row kept; U:196 names via `FindByIDs` | T:978 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.39 | ✅ conforms | escalate (low confidence) |
| AC-41 | US-06 When the Board shown is closed elsewhere, the page moves right, else left | billing shown; then Main shown | `board_tabs_domain.go:67` `Apply` | T:999 | asserts-oracle | produces-oracle | mis-asserted 0.51 | diverges 0.44 | 🔴 violation | escalate (violation) |
| AC-42 | US-07 An agent closes a Board holding only agents it started | teammates stopped; lead answered, then stopped; Board gone | U:61-136, `board_delivery.go:95`, `daemon.go:193` | T:1034 | asserts-oracle | produces-oracle | asserts-oracle 0.69 | produces-oracle 0.81 | ✅ conforms | recheck |
| AC-43 | US-07 The agent that started the lead may close the lead's Board | all live agents of "boards" stopped; concierge keeps running | U:86 reach, `authorization/domain.go:86` | T:1047 | asserts-oracle | produces-oracle | asserts-oracle 0.85 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| AC-44 | US-07 An agent may not close a Board holding an agent it did not start | refused with the subtree message; nothing stopped | U:89 | T:1060 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.87 | ✅ conforms | accept |
| AC-45 | US-07 An agent may not close Main | refused "the Main board cannot be closed" | U:73 | T:1076 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 1.00 | ✅ conforms | accept |
| AC-46 | US-07 Closing a Board that does not exist | refused "board not found" | U:78, `board_repository.go:37` | T:1087 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.93 | ✅ conforms | accept |
| AC-47 | US-08 Sharing a Board gives no power over another agent | refused with the subtree message | authorization unchanged | T:1101 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.27 | ✅ conforms | escalate (low confidence) |
| AC-48 | US-08 One Board holds agents working in different places | all three shown | `agents_page.go:217` (Board id only) | T:1115 | asserts-oracle | produces-oracle | asserts-oracle 0.61 | produces-oracle 0.33 | ✅ conforms | escalate (low confidence) |
| AC-49 | US-09 The run book names the Board at team start and closes it at wind-down | step 2 and step 8 say so, close last | `.sdd/PLAYBOOK.md` steps 2, 8 | T:1160 | asserts-oracle | produces-oracle | asserts-oracle 0.56 | produces-oracle 0.52 | ✅ conforms | escalate (low confidence) |
| BR-1 | Board in one Project; name unique trimmed + case-insensitive; Project Display Name rules | duplicates by key refused / joined; invalid names refused | `board_domain.go:38`, U:33,140 under `boardMutex` | `board_usecase_test.go:66`, T:388,502 | asserts-oracle | produces-oracle | asserts-oracle 0.79 | produces-oracle 0.72 | ✅ conforms | recheck |
| BR-2 | Every Project has Main; first; never closable | Main first, close refused | `board_domain.go:74,117`, U:15,73 | `board_usecase_test.go:15`, T:965 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | produces-oracle 0.99 | ✅ conforms | recheck |
| BR-3 | Boards ordered by when opened | list in opening order | `board_repository.go:52` | `board_usecase_test.go:15`, T:617 | asserts-oracle | produces-oracle | asserts-oracle 0.65 | produces-oracle 0.97 | ✅ conforms | recheck |
| BR-4 | Board of a new agent: named (opened if missing) / starter's / Main; Agents Page names the shown Board | as stated | U:140, `frame_actions.go:216` | `board_usecase_test.go:130` | asserts-oracle | produces-oracle | asserts-oracle 0.71 | produces-oracle 0.57 | ✅ conforms | escalate (low confidence) |
| BR-5 | An agent's Board never changes | Board unchanged over the agent's life | `entity.go:72` (`ToDomain` keeps `BoardID`), no update API | — | no-test | produces-oracle | no-test 1.00 | diverges 0.36 | 🔴 violation | escalate (violation) |
| BR-6 | Tab summary: count / warning / done | as stated | `board_tabs_domain.go:158`, `window/dto.go:84-110` | `board_tabs_domain_test.go:60` | asserts-oracle | produces-oracle | asserts-oracle 0.67 | produces-oracle 0.79 | ✅ conforms | recheck |
| BR-7 | Closing: Main refused; agent needs every agent ever on Board in its subtree; stop not-ended (queued incl.); remove Board; closer stopped last after answer | as stated | U:61-136 | `board_usecase_test.go:241`, T:1034-1097 | asserts-oracle | produces-oracle | asserts-oracle 0.72 | diverges 0.28 | 🔴 violation | escalate (violation) |
| BR-8 | Only the Developer opens a Board directly | agent OpenBoard refused | `daemon.go:189` | T:588 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.84 | ✅ conforms | recheck |
| BR-9 | Boards grant nothing | stop / message / watch reach unchanged | `authorization/domain.go:86` (untouched) | T:1101 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.88 | ✅ conforms | accept |
| NFR-1 | Switching tabs is immediate; tab row redraws with each snapshot | no Daemon call on switch | `board_tabs_domain.go:97-130` (local) | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.41 | 🟡 partial | escalate (low confidence) |
| NFR-2 | No new power for agents; agent close uses the Agent Subtree reach rule | as stated | U:86, `daemon.go:193` | T:1060 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.96 | ✅ conforms | accept |
| NFR-3 | Boards available to every client incl. remote | Board RPCs served remotely | `daemon.go:172-174` `remoteAllowedProcedures` | — | no-test | produces-oracle | no-test 1.00 | produces-oracle 0.79 | 🟡 partial | recheck |

### Notes on re-checked and escalated clauses

- **AC-27 (Jev: diverges 0.20).** Re-read `board_tabs_domain.go:184`: `Done: total > 0 && exited == total`; with no
  agents `Done` is false and `Label()` renders `" release 0 "`. The test asserts `release 0` and no `release ✓`, and is
  green in AC-REPORT. Reviewer finds no divergence; Jev's pick is low-confidence.
- **AC-41 (Jev: mis-asserted 0.51 / diverges 0.44).** Traced `Apply`: shown `search` at index 1 of
  `[Main, search, billing]`; after close the list is `[Main, billing]`, `min(1, 1)` → `billing` (right). Then
  `billing` at 1, list `[Main]`, `min(1, 0)` → `Main` (left). The test drives exactly that sequence from the CLI.
  Reviewer finds no divergence.
- **AC-30 (Jev: mis-asserted 0.55).** The test starts on Main and presses `]` once to reach the PRD's "search is
  shown" precondition before the scenario's `]` → billing and `[ [` → Main. The asserted outcomes are the oracle.
- **BR-5 (Jev: diverges 0.36).** Verified `Agent.ToDomain()` copies `BoardID` (`entity.go:72`) and `ToEntity()` writes
  it back, so status updates keep the Board; no RPC or use-case method changes `BoardID`. No direct test (AC-29 and
  AC-40 cover it indirectly across restart and close) → reviewer's shadow is 🟡 partial.
- **BR-7 (Jev: diverges 0.28).** The sequential path produces the oracle. Under concurrency it does not hold: an agent
  whose `Start` resolved the Board before `CloseBoard` read the agent list is written after it, so it ends up live on a
  closed (hidden) Board and is neither stopped nor reach-checked. Reported as **Important** in `REVIEW-REPORT.md`.
  Jev's verdict is consistent with that finding.
- **AC-12, AC-29, AC-33 (Jev: unclear).** Jev's code refs for these were coarse (the orchestrator list mapping, the
  repository file, the palette's prefix dispatch). Re-read: `TeamAgentDto.Board` = `AgentDto.BoardName`; `Board` rows
  and `Agent.BoardID` are persisted by GORM and read back; `ActionGoToBoardPrefix + id` dispatches to
  `switchPage(0, TargetVo{BoardID, SelectBoard})`. All three green in AC-REPORT. Reviewer: produces-oracle.
- **Low-confidence `escalate` rows with agreement** (AC-1, 5, 6, 18, 21, 22, 26, 28, 35, 36, 40, 43, 47, 48, 49,
  BR-4, NFR-1): Jev agreed with the shadow verdict at low code confidence, mostly because TUI and cross-feature paths
  span more files than the refs passed. Each is green in AC-REPORT and was traced by the reviewer.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| `usecase.go:147` | `Start` now refuses with "project is frozen" **before** resolving the Board (so a frozen Project does not get a new Board) | undocumented (harmless guard) |
| `agent.proto` `ListBoardsRequest.include_closed`, `Board.closed_at_unix_milli` | lists closed Boards on request | undocumented (supports AC-40 naming; no clause asks for it) |
| `daemon.go:172-174` | `OpenBoard` / `CloseBoard` added to `remoteAllowedProcedures` | backs NFR-3 for listing; open/close for remote is beyond "available to every client" but not an Out-of-Scope violation (the phone shows nothing new) |
| `U:140-181` | A Board named at start is opened **before** admission; if the start then fails (cap full without queueing, launch error) the Board stays open with no agent | undocumented side effect — see REVIEW-REPORT Nit |

No orphan implements an Out-of-Scope item (no move / rename, no per-Board cap or queue, no awaiting-answer signal).

## Summary

- Conforms: 51/61 clauses ✅ (84 %) — as returned by Jev
- Violations (Jev): AC-27, AC-41, BR-5, BR-7 — reviewer re-check: AC-27, AC-41, BR-5 are not reproduced by reading;
  BR-7 holds only sequentially (concurrency gap filed as Important in REVIEW-REPORT)
- Mis-asserted (Jev): AC-30 — reviewer re-check: test asserts the oracle
- Partial: NFR-1, NFR-3 (no test asserts them)
- Gaps: none
- Unclear (Jev): AC-12, AC-29, AC-33 — reviewer: produces-oracle
- Orphans: 4 (none out of scope)
- Jev: ran on 61 clauses
- Needs James: AC-27, AC-41, BR-5, BR-7 (violation), AC-12, AC-29, AC-30, AC-33 (disagree), plus the low-confidence
  rows listed above

**Reviewer's contract verdict:** every PRD scenario is implemented and asserted (shadow: 58 conforms, 3 partial:
BR-5, NFR-1, NFR-3). The only real contract risk is BR-7 under concurrent starts, which blocks via REVIEW-REPORT.

---

## Round 2 — after `1e05923`, `a2be941` (fixes), `6c8186d` (PRD), `bb85ef3` (AC)

Contract: PRD.md at `6c8186d` — three new US-07 scenarios and two rule changes. Evidence: AC-REPORT.md Round 2
(53/53 Boards scenarios pass at `a2be941`; the race scenario 5/5). Oracles below were written from the PRD delta
before the new code was read. The table holds only new or changed clauses; every Round 1 clause is unchanged in
the spec, and its test passes again in AC-REPORT Round 2.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-50 | US-07 An agent may not close an empty Board | refused with the subtree message; "release" still exists | U:136-140 (`memberCount == 0` and the caller is not the Developer → `ErrOutsideReach`) | T:1099 | asserts-oracle | produces-oracle | asserts-oracle 0.83 | produces-oracle 0.75 | ✅ conforms | recheck |
| AC-51 | US-07 No agent joins a Board once it is closed | start refused "board is closed"; no agent created | U:192 `planBoard` (parent's Board closed → `ErrBoardClosed`), before any record | T:1112 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.43 | ✅ conforms | escalate (low confidence) |
| AC-52 | US-07 An agent being started while its Board closes does not survive the close | each racing start is refused "board is closed" or stopped by the close; nothing stays alive or queued on the closed Board | `usecase.go:176-200` (queued commit + record under `boardMutex`), `usecase.go:249-292` (launch commit + record under `boardMutex`, kill on `ErrBoardClosed`), `usecase.go:371-387` (dequeue drops agents of a closed Board) | T:1129 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.91 | ✅ conforms | accept |
| BR-7 (rev.) | Closing rule, now also: an agent may not close an empty Board; a closed Board accepts no agent; a racing start is stopped; every stop runs even if the caller stops waiting | as stated | U:72-190 (detached `context.WithoutCancel`, parallel stops), U:236-278 | `board_usecase_test.go:298-520`, T:1034-1185 | asserts-oracle | produces-oracle | asserts-oracle 0.36 | produces-oracle 0.55 | ✅ conforms | escalate (low confidence) |
| BR-10 (new) | A refused start opens no Board | naming a new Board in a refused start leaves the Boards unchanged | U:192 plans without creating; `createBoardLocked` only via `commitBoardLocked` after admission / process start | `board_usecase_test.go:242` | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.87 | ✅ conforms | accept |

### Notes

- **BR-7 (Round 1: Jev diverges 0.28, concurrency gap R1-1).** It is closed now: starting and closing a Board are
  serialised on `boardMutex` (`commitBoardLocked` inside the record write). A Board closed before the commit refuses
  the start and kills the started process. A commit that lands first is seen by `CloseBoard`'s `FindAll`. Jev's
  low test confidence (0.36) comes from the rule spanning seven unit cases and five AC scenarios. Each part has an
  asserting test, listed above.
- **Round 1 orphan "Board opened before admission"** is now in the contract as BR-10, and it conforms.
- **Round 1 orphan `remoteAllowedProcedures`:** unchanged. Still not an Out-of-Scope violation.
- **Shadow-only partials from Round 1** (BR-5, NFR-1, NFR-3): unchanged and non-blocking.

### Round 2 summary

- New / changed clauses: 5, all ✅ conforms (Jev agrees on all 5).
- Total: 65 clauses (61 + AC-50..52 + BR-10; BR-7 revised in place). Jev statuses: 56 conforms. Every Round 1 Jev
  violation, mis-assertion and unclear was rechecked and refuted, except BR-7, which now conforms. Shadow verdict: 62
  conforms, 3 partial (BR-5, NFR-1, NFR-3: no direct test, code conforms).
- Needs James: AC-51, BR-7 (low Jev confidence, agreeing), plus the Round 1 list.
- **Contract verdict Round 2: conforms** (no gap, no violation, no mis-asserted test by the reviewer's audit).

---

## Round 3 — after `9f7cd25` (fix), `6879a5e` (AC)

Contract: PRD.md unchanged since `6c8186d`, so there are no new or changed clauses. Evidence: AC-REPORT.md Round 3.
The full acceptance suite passes 922/922; the Boards suite passes 53/53 at `9f7cd25`, with no test changed.

The only code change is on the start path: a Board created by a refused start is rolled back, the queued path
re-checks Daemon stopping, and the starting pid is registered earlier. Re-traced against the oracles it touches:

| ID | Effect of the round 3 change | Status |
|----|------------------------------|--------|
| BR-10 | A refused start opens no Board. This now also holds when the record write fails or the Daemon is stopping (`rollbackBoardLocked`). It is tested by the new cases in `board_usecase_test.go`. | ✅ conforms |
| AC-50..52, BR-7 | The close and race paths are unchanged. The commit and rollback for a start both run under `boardMutex`. | ✅ conforms |
| every other clause | No code path changed. All tests are green again in AC Round 3. | unchanged (see Rounds 1–2) |

**Contract verdict Round 3: conforms.** Jev was not re-run because no clause or oracle changed.

---

## Rebase follow-up — after `43f2c57` (fix), `844c489` (PRD), `fb2d058` (AC Round 4)

Contract: PRD.md at `844c489`. The US-04 warning row "was interrupted by a Daemon restart" is renamed "was cut off
when the Daemon crashed". Two scenarios are new: "An agent ended by a clean Daemon stop is not a failure" (US-04) and
"An agent of a closed Board cannot be resumed" (US-07). BR-6 now says a clean Daemon stop is not a failure. Evidence:
AC-REPORT Round 4 (54 of 55 pass, 1 fails). Oracles were written from the PRD delta before the code was read.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-24 (rev.) | US-04 A tab warns … row "was cut off when the Daemon crashed" | Daemon killed: tab in warning colour | `tui/window/dto.go:124` (`interrupted_by_restart`) | T "was cut off when the Daemon crashed" | asserts-oracle | produces-oracle | not run | not run | ✅ conforms (shadow) | — |
| AC-53 | US-04 An agent ended by a clean Daemon stop is not a failure | after `daemon stop` and a restart, the tab "search" is **not** in the warning colour | `tui/window/dto.go:121-128` (`daemon_stopped` falls to `default`, non-zero exit code → warning) | T:751 | asserts-oracle | **diverges** | asserts-oracle 0.92 | produces-oracle 0.93 | ✅ conforms | escalate (disagree) |
| AC-54 | US-07 An agent of a closed Board cannot be resumed | not resumed, not offered for resuming | `resume_usecase.go:62-75,129-148,176-178`; `board_usecase.go:328-336` | T:1210 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.92 | ✅ conforms | accept |
| BR-6 (rev.) | Tab summary; a clean Daemon stop is not a failure | as stated | `tui/window/dto.go:114-128` | `board_tabs_domain_test.go:60`, T:664-770 | shallow (the unit table has no `daemon_stopped` row) | **diverges** | not run | not run | 🔴 violation (shadow) | — |

### Notes

- **AC-53, a disagreement settled by corroboration.** Jev scored the code `produces-oracle 0.93`. The test mapped to
  this clause is red in AC Round 4: `boards_test.go:770`, tab colour `#f43f5e` (rose) where `#94a3b8` was expected. The
  skill allows a red run of an `asserts-oracle` test to confirm `diverges`. Reading the code agrees:
  `HasBoardWarning` has no `ExitReasonDaemonStopped` case, so the `default` branch tests the exit code, and an agent
  ended by a signal has a non-zero one. The `Status` column keeps Jev's result as returned. **The reviewer's verdict
  is 🔴 violation.** It is filed as RF-1 (Important) in REVIEW-REPORT.md and listed under Needs James.
- BR-6 and AC-24 were not sent to Jev: BR-6 has the same root cause as AC-53, and AC-24 only renames a row whose code
  path is unchanged.

### Summary (rebase follow-up)

- Violations: AC-53 and BR-6 (one root cause: RF-1, `tui/window/dto.go:121-128`).
- Conforms: AC-24 (rev.), AC-54.
- Needs James: AC-53 (Jev disagrees; the red AC run confirms `diverges`).
- **Contract verdict: violation.** Once RF-1 is fixed, AC-53 and BR-6 must be re-checked, and the unit table should
  gain a `daemon_stopped` row so BR-6 is no longer `shallow`.

---

## RF-1 fix — after `9323730` (fix), `0fb3761` (AC re-run)

| ID | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Status |
|----|------------------------|------|------|------------|------------|--------|
| AC-53 | after a clean Daemon stop and a restart, the tab "search" is not in the warning colour | `tui/window/dto.go:122` (`daemon_stopped` → no warning) | T:751, green in the re-run | asserts-oracle | produces-oracle | ✅ conforms |
| BR-6 (rev.) | count / warning (a clean Daemon stop is not a failure, a crash is) / done | `tui/window/dto.go:114-130` | `dto_test.go` `TestAgentDto_HasBoardWarning`, `board_tabs_domain_test.go` `daemon_stopped` row, T:664-770 | asserts-oracle | produces-oracle | ✅ conforms |

The red re-run of the `asserts-oracle` test had confirmed the divergence, and its green re-run now corroborates the
fix. Jev was not re-run: no oracle changed, and the earlier disagreement is settled by these runs.

**Contract verdict: conforms.** Every clause of PRD `844c489` conforms; AC passes 55/55. BR-5, NFR-1 and NFR-3 stay
shadow partials: their code conforms but no test asserts them directly, and that does not block.
