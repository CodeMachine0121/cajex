# Contract Traceability Matrix — skeleton

Contract: PRD.md (v1.0 + scenario added in `e37bf63`)
Design map: ARCH.md
Implementation: `cmd/cajex/`, `internal/`, `test/acceptance/` at HEAD `409d9a2` (first audited at `ba70ce4`; AC-23 and the shutdown path re-audited at `409d9a2`)
Oracle: Acceptance Criteria + Core Business Rules + Non-Functional Requirements (33 clauses: 23 AC, 7 BR, 3 NFR)
Evidence: AC-REPORT.md (23/23 PASS at `939d1e3`, three `-race` runs); acceptance and unit suites re-run green at `409d9a2` as corroboration only.

> **Ceiling.** Static conformance audit. Each oracle was derived from PRD text before any code was read; test
> assertions and code paths were then judged against that oracle independently. No new probes were written and no
> invented scenarios were executed. Timing NFRs cannot be judged by reading.

## Clauses

The `Spec-expected` column holds the business-observable oracle. The concrete artifact it bridges to (via UL-MAP
and ARCH §6–§7) is what the audit columns check. `Test audit` / `Code audit` are the reviewer's shadow verdict,
recorded before Jev ran. `Jev test` / `Jev code`, `Status` and `Route` are copied from `jev_audit.py` as returned.

`S` = `test/acceptance/skeleton_test.go`.

| ID | Clause | Spec-expected (oracle) | Impl | Test | Test audit | Code audit | Jev test | Jev code | Status | Route |
|----|--------|------------------------|------|------|------------|------------|----------|----------|--------|-------|
| AC-1 | The terminal UI command is not available yet | Told "tui: not implemented yet"; program ends unsuccessfully | cmd/cajex/main.go:39 | S:44-55 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-2 | The attach command is not available yet | Told "attach: not implemented yet"; ends unsuccessfully | cmd/cajex/main.go:39 | S:44-55 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.44 | ✅ conforms | escalate (low confidence) |
| AC-3 | The agent bridge command is not available yet | Told "mcp: not implemented yet"; ends unsuccessfully | cmd/cajex/main.go:39 | S:44-55 | asserts-oracle | produces-oracle | asserts-oracle 0.99 | produces-oracle 0.79 | ✅ conforms | recheck |
| AC-4 | An unknown command shows the command list | Command list naming daemon, tui, attach, mcp is shown; ends unsuccessfully | cmd/cajex/main.go:42 | S:57-72 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.51 | ✅ conforms | escalate (low confidence) |
| AC-5 | No command shows the command list | Command list naming daemon, tui, attach, mcp is shown; ends unsuccessfully | cmd/cajex/main.go:29 | S:57-72 | asserts-oracle | produces-oracle | asserts-oracle 0.96 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-6 | The default home folder is the hidden Cajex folder in the user's home | Private address lies inside `<user home>/.cajex` | internal/daemon/domain.go:26; cmd/cajex/daemon.go:40-45 | S:76-85 | asserts-oracle | produces-oracle | asserts-oracle 0.57 | produces-oracle 0.85 | ✅ conforms | escalate (low confidence) |
| AC-7 | The environment chooses the home folder | Private address lies inside folder A | internal/daemon/domain.go:23 | S:87-96 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.97 | ✅ conforms | accept |
| AC-8 | A start-up choice wins over the environment | Private address inside B; nothing created in A | internal/daemon/domain.go:20 | S:98-110 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.37 | ✅ conforms | escalate (low confidence) |
| AC-9 | A missing home folder is created for the owner only | Folder A exists; only its owner may read/write/enter it | cmd/cajex/daemon.go:46-53 | S:112-119 | asserts-oracle | produces-oracle | asserts-oracle 0.57 | produces-oracle 0.76 | ✅ conforms | escalate (low confidence) |
| AC-10 | A running Daemon answers that it is serving | Answer is "serving" and carries the program's own version | internal/health/usecase.go:16; internal/health/delivery.go:35; cmd/cajex/daemon.go:25 | S:123-132 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.84 | ✅ conforms | recheck |
| AC-11 | No Daemon, no answer | Client is told it cannot reach the Daemon | (no listener) internal/infrastructure/uds/listener.go:58-68 | S:134-139 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | unclear 0.23 | ❔ unclear | escalate (disagree) |
| AC-12 | The private address is owner-only | Only the owner may use the private address | internal/infrastructure/uds/listener.go:50 | S:143-147 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.91 | ✅ conforms | accept |
| AC-13 | The Daemon opens no network address | The only listening address is the private address in the home folder | cmd/cajex/daemon.go:58,87; internal/infrastructure/uds/server.go:21 | S:149-157 | asserts-oracle | produces-oracle | asserts-oracle 0.92 | produces-oracle 0.96 | ✅ conforms | accept |
| AC-14 | A second Daemon on the same home folder is refused | Second says "a cajex daemon is already running", ends unsuccessfully; first still serving | internal/infrastructure/uds/listener.go:34-38; cmd/cajex/daemon.go:59-61 | S:161-168 | asserts-oracle | produces-oracle | asserts-oracle 1.00 | produces-oracle 0.67 | ✅ conforms | recheck |
| AC-15 | A leftover address from a crashed Daemon does not block a start | New Daemon answers serving | internal/infrastructure/uds/listener.go:41 | S:170-179 | asserts-oracle | produces-oracle | asserts-oracle 0.88 | produces-oracle 0.23 | ✅ conforms | escalate (low confidence) |
| AC-16 | Daemons on different home folders run side by side | Both answer serving | internal/infrastructure/uds/listener.go:26-56; internal/daemon/domain.go:35-42 | S:181-186 | asserts-oracle | produces-oracle | asserts-oracle 0.52 | produces-oracle 0.59 | ✅ conforms | escalate (low confidence) |
| AC-23 | A Daemon that is still stopping keeps its home folder | While the first Daemon on A is stopping with a question unfinished, a second Daemon on A says "a cajex daemon is already running" and ends unsuccessfully; once the first has ended, a new Daemon on A answers serving | internal/infrastructure/uds/listener.go:18-31,59-60,76-88; cmd/cajex/daemon.go:67,87 | S:173-218 | asserts-oracle | produces-oracle | asserts-oracle 0.97 | produces-oracle 0.80 | ✅ conforms | recheck |
| AC-17 | Asked to stop, the Daemon exits successfully and removes its address | Ends successfully; private address gone from A | cmd/cajex/daemon.go:55,67,87-91; internal/infrastructure/uds/listener.go:64 | S:190-195 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.85 | ✅ conforms | accept |
| AC-18 | Records survive a clean restart | New Daemon serving; record store in A is the same one as before | internal/infrastructure/sqlite/store.go:13-27; internal/daemon/domain.go:52 | S:197-210 | asserts-oracle | produces-oracle | asserts-oracle 0.37 | produces-oracle 0.67 | ✅ conforms | escalate (low confidence) |
| AC-19 | A fresh home folder gets a record store | A record store exists inside A | internal/infrastructure/sqlite/store.go:23; cmd/cajex/daemon.go:69 | S:214-220 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.73 | ✅ conforms | recheck |
| AC-20 | A throwaway Daemon keeps records only in memory | Serving; no record store created inside its home | internal/daemon/domain.go:46; internal/infrastructure/sqlite/store.go:22 | S:222-227 | asserts-oracle | produces-oracle | asserts-oracle 0.65 | produces-oracle 0.68 | ✅ conforms | recheck |
| AC-21 | Two throwaway Daemons in parallel tests reach only themselves | Each test gets "serving" from its own Daemon; homes differ | test/acceptance/harness.go:137-205 | S:230-247 | asserts-oracle | produces-oracle | asserts-oracle 0.36 | produces-oracle 0.91 | ✅ conforms | escalate (low confidence) |
| AC-22 | A throwaway repository is ready to use | A repository with one commit on its main line | test/acceptance/harness.go:286-303 | S:249-257 | asserts-oracle | produces-oracle | asserts-oracle 0.87 | produces-oracle 0.89 | ✅ conforms | accept |
| BR-1 | Home folder choice: start-up choice > environment > hidden Cajex folder in the user's home | That precedence holds | internal/daemon/domain.go:19-27 | internal/daemon/domain_test.go; S:76-110 | asserts-oracle | produces-oracle | asserts-oracle 0.80 | produces-oracle 0.96 | ✅ conforms | recheck |
| BR-2 | The home folder is owner-only; the private address is owner-only; there is no network address | Owner-only folder and address; no network address | cmd/cajex/daemon.go:46-53; internal/infrastructure/uds/listener.go:45-55 | S:112-119, S:142-157 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.81 | ✅ conforms | recheck |
| BR-3 | One Daemon per home folder. A running Daemon blocks a second; a leftover address with nobody behind it does not | Second blocked while first runs; leftover address reclaimed | internal/infrastructure/uds/listener.go:38-53 | S:160-232 | asserts-oracle | produces-oracle | asserts-oracle 0.91 | produces-oracle 0.64 | ✅ conforms | recheck |
| BR-4 | Stop request → finish in-flight questions, close the record store, remove the private address, end successfully | In-flight questions answered, store closed, address removed, ends successfully | internal/infrastructure/uds/server.go:26-33; cmd/cajex/daemon.go:67,74-78 | cmd/cajex/daemon_test.go:48-80; S:190-195 | shallow | produces-oracle | asserts-oracle 0.35 | produces-oracle 0.57 | ✅ conforms | escalate (disagree) |
| BR-5 | Unavailable commands and unknown commands always end unsuccessfully | Non-success exit for tui/attach/mcp/unknown/none | cmd/cajex/main.go:28-46 | cmd/cajex/main_test.go:10-39 | asserts-oracle | produces-oracle | asserts-oracle 0.93 | produces-oracle 0.97 | ✅ conforms | accept |
| BR-6 | Home folder cannot be created → the Daemon says why and ends unsuccessfully | A reason is shown; ends unsuccessfully | cmd/cajex/daemon.go:46-49 | cmd/cajex/daemon_test.go:83-92 | asserts-oracle | produces-oracle | asserts-oracle 0.35 | produces-oracle 0.89 | ✅ conforms | escalate (low confidence) |
| BR-7 | Record store cannot be opened → the Daemon says why and ends unsuccessfully, leaving no address behind | A reason is shown; ends unsuccessfully; no address left | cmd/cajex/daemon.go:67-73; internal/infrastructure/uds/listener.go:64 | cmd/cajex/daemon_test.go:94-104 | asserts-oracle | produces-oracle | asserts-oracle 0.76 | produces-oracle 0.77 | ✅ conforms | recheck |
| NFR-1 | The Daemon is ready to answer within 2 seconds of start | First health answer within 2 s of start | cmd/cajex/daemon.go:30-91 | test/acceptance/harness.go:186-204 (5 s budget) | shallow | unclear | mis-asserted 0.68 | unclear 0.31 | ❔ unclear | escalate (disagree) |
| NFR-2 | A health answer comes back in under 50 ms | Health round trip < 50 ms | internal/health/delivery.go:35-38 | — | no-test | unclear | no-test 1.00 | unclear 0.55 | ❔ unclear | escalate (low confidence) |
| NFR-3 | Security: owner-only home folder and private address; no network listener | Same as BR-2 | cmd/cajex/daemon.go:46-58; internal/infrastructure/uds/listener.go:45-55 | S:112-119, S:142-157 | asserts-oracle | produces-oracle | asserts-oracle 0.95 | produces-oracle 0.84 | ✅ conforms | recheck |

Not extracted as clauses: §6 Compatibility ("macOS first; Linux best-effort") — not checkable statically; §5 UI
messages (one stderr line prefixed by the command name; ready line naming the address) — observed true at
`cmd/cajex/main.go:40,43`, `cmd/cajex/daemon.go:42-88`, ready line asserted in `cmd/cajex/daemon_test.go:69`.

### Recheck notes

- **AC-2 / AC-3 / AC-1** share one code path (`main.go:39-41`) and one table-driven test; Jev's lower code
  confidence on AC-2 is not supported by the code, which prints `cajex <command>: not implemented yet` and returns 1
  for all three.
- **AC-4** — usage text at `main.go:13-21` names all four commands; unknown command returns 2.
- **AC-6** — `WithArgs` drops `--home`, `cleanEnv` strips every `CAJEX_*` variable (`harness.go:126-135`) and
  `HOME` is set to a temp dir, so the default branch of `NewHomeDomain` is really exercised.
- **AC-8** — folder A is a never-created child of a temp dir; the test asserts it still does not exist.
- **AC-11** — the outcome is produced by the absence of a listener (OS returns connection refused / no such file,
  which Connect reports as `unavailable`). No Cajex code runs on this path, which is why a code-reading audit is
  "unclear". The mapped acceptance test asserts `unavailable` and passes at `ba70ce4`. Reviewer's view: conforms.
- **AC-15** — the lock is taken before the stale socket is removed (`listener.go:34` then `:41`); a killed process
  loses its `flock`, so the restart succeeds. Mapped test passes.
- **AC-18** — `os.SameFile` on the `cajex.db` file info before and after a clean restart asserts identity of the
  record store; there are no records yet in F0 to compare by content.
- **AC-21** — two `t.Parallel()` subtests each start a daemon on its own temp home and assert serving; the outer
  test asserts two distinct homes. Passed under `-race`.
- **AC-23** (added in `e37bf63`, test in `409d9a2`) — the test holds a Connect request whose body never arrives,
  sends SIGTERM, confirms the first Daemon is alive but no longer accepting, then asserts the second start prints
  "a cajex daemon is already running" with a non-zero exit, and that a fresh Daemon serves once the first has ended.
  The assertion discriminates: against `c8e496b` (before the R2-1 fix) the second start would succeed. Code: the HTTP
  server gets only the inner listener (`daemon.go:87`); `SetUnlinkOnClose(false)` keeps the socket file when
  `net/http` closes it; the `flock` and the socket are released only by the deferred `listener.Close()` after the
  store closes, and only if the socket is still this listener's file (`listener.go:80-86`). Mapped test run alone:
  PASS under `-race`; reviewer also reproduced the scenario manually against a binary built from `939d1e3`.
- **BR-4** — code does finish in-flight requests (`http.Server.Shutdown`, 5 s), close the store and remove the
  socket, then exit 0. Tests assert exit 0 and socket removal but no test holds a request in flight across a stop
  or observes the store being closed, hence the shadow verdict `shallow`.
- **BR-6** — unit test asserts exit 1 and a "cannot create home" message that also carries the OS reason.
- **NFR-1** — the harness waits up to 5 s, which is weaker than the 2 s requirement. In the local run the whole
  22-scenario acceptance suite finished in ~2 s, so the target is met in practice, but nothing pins it.
- **NFR-2** — no latency assertion exists.

## Orphans (code with no clause)

| Code | Description | Verdict |
|------|-------------|---------|
| cmd/cajex/main.go:36-38 | `cajex version` sub-command | undocumented as its own clause; it is the "version the program reports for itself" referenced by AC-10 — benign |
| cmd/cajex/daemon.go:34, internal/daemon/domain.go:45-53 | `--database` flag / `CAJEX_DATABASE` env precedence | undocumented; it is the mechanism behind AC-20 "records kept in memory" — benign, ARCH §6.3 |
| internal/infrastructure/uds/listener.go:27-29 | Rejects socket paths longer than 103 bytes | undocumented; matches PRD §7 Known Risks — benign |
| internal/domainerror/, internal/utilities/rpcerror/ | Domain error kinds and Connect code mapping | undocumented in PRD; cross-feature convention from ARCH §6.4 — benign |

No orphan matches an Out-of-Scope item (no stop command, no auto-start, no network access, no project/agent/worktree
behavior).

## Summary

- Conforms: 30/33 clauses ✅ (91%)
- Violations: none
- Mis-asserted: none
- Partial: none
- Gaps: none
- Unclear: AC-11, NFR-1, NFR-2
- Orphans: 4 (all benign)
- Jev: ran on 33 clauses
- Needs owner review (routed `escalate`):
  - AC-11 — disagree (Jev: code unclear; no Cajex code on the path, acceptance test asserts the oracle and passes)
  - BR-4 — disagree (shadow: test shallow on in-flight / store-closed; Jev: asserts-oracle)
  - NFR-1 — disagree (harness readiness budget 5 s vs 2 s requirement; no test pins it)
  - NFR-2 — low confidence (no latency test)
  - AC-2, AC-4, AC-6, AC-8, AC-9, AC-15, AC-16, AC-18, AC-21, BR-6 — low Jev confidence; all re-checked above, no
    divergence found
