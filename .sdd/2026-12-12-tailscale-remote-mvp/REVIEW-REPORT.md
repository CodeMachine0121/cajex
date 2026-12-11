# Review Report — Tailscale Remote Connection MVP

**Feature Folder:** `.sdd/2026-12-12-tailscale-remote-mvp/`
**Branch / reviewed HEAD:** `cajex/tailscale-remote-mvp` @ `4555493` (`git diff main...HEAD`, ignoring `gen/**`, `go.sum`, `.sdd/**`)
**Reviewer:** review-agent (read-only on code; different model from the author)
**Companion:** `CONTRACT.md`

## Verdict: **FAIL**

Three `Important` findings (one privilege-escalation, one revocation-integrity race, one reachable vulnerable dependency), all
of which are `.sdd/REVIEW.md` fail conditions or contract violations. The rest of the design (opt-in listener, hashed
tokens, one-time pairing, owner-only state dir, shutdown order, dependency direction) is sound.

> **Scope note.** The shared worktree contains **uncommitted concurrent edits** by another agent
> (`EnableRemote`/`DisableRemote`, new `cmd/cajex/remote_runtime.go`, proto and `internal/remote/*` changes). They are not
> part of `4555493` and were **not reviewed**. All findings were reproduced on a clean `git archive HEAD` export.
> The fixes must land as commits on top of HEAD and be re-reviewed (`/review` only on what changed).

## Evidence & scanners (clean HEAD export)

| Check | Result |
| :--- | :--- |
| `go build ./... && go vet ./...` | pass |
| `go test ./internal/remote/... ./internal/infrastructure/sqlite/... ./cmd/cajex/...` | pass |
| `go test -tags acceptance ./test/acceptance/...` | pass (run on the shared worktree) |
| `golangci-lint run` (changed packages) | 0 issues |
| `gosec` (changed packages) | 0 issues |
| `govulncheck ./...` | **GO-2026-7051 reachable** (`golang.org/x/net@v0.63.0`, fixed in `v0.64.0`; `main` reports none) → I-3 |
| Probe test (throw-away, in the temp export only, not committed) | confirms I-1 (see below) |

---

## Pass 1 — Integration & Bug review

### Important

#### I-1. A paired phone is a full "Developer": any device token reaches `StopDaemon`, device administration and every other non-denied RPC
- **Where:** `cmd/cajex/daemon.go:150-157` (deny-list holds only `CreatePairingCode` + `OrchestratorService`),
  `internal/remote/domain.go:427` (default verdict = "token is enough"), `internal/remote/delivery.go:191-194`
  (remote caller is built as `CallerKindDeveloper`), `internal/daemon/delivery.go:32` (`StopDaemon` has no handler-side
  Developer check — it relied on the UDS `CallerGuard` default-deny, which the remote path bypasses).
- **Failing scenario (reproduced):** pair device A and B; call with A's access token over `RemoteHandler`:
  `ListPairedDevices` → 200 (lists B); `DaemonService/StopDaemon` → 200 `{"processId":…}` and the stop request fires;
  `RemoteService/RevokeAllPairedDevices` → 200 `{"revokedCount":2}`. Likewise `ShellService/*` (spawns `/bin/sh` in the
  Developer's Project folders), `ProjectService` register/unregister, `AgentProgramService`, `WorktreeService` merge/remove
  are reachable. One stolen/compromised phone token = remote shell + daemon stop + lockout of the real Developer's other devices.
- **Why it matters:** `.sdd/REVIEW.md` fail condition on the remote listener ("lets … any protected business RPC" with
  only token proof), BRIEF Non-Negotiable 3, and the ARCH statement that the remote caller is *not* a UDS Developer.
  PRD/BRIEF scope the mobile client to *monitor, view output, send input/confirmations, start/stop agents, view change
  summaries* — nothing grants shell, daemon control or device administration.
- **Fix:** invert to an **allow-list** on the remote listener. `Decide` must return `Forbidden` for anything that is not
  explicitly in a `remoteAllowedProcedures` set (Health.Check, Pair/Refresh public; token-gated: Project list/get,
  Agent list/get/spawn/stop/send-input/stream, Change/Worktree read/diff…). Explicitly forbid `DaemonService/*`,
  `ShellService/*`, `AgentProgramService/*` mutations, and `RemoteService.{ListPairedDevices,RevokePairedDevice,RevokeAllPairedDevices}`
  (device admin is local-Developer-only; at most allow `GetRemoteStatus`). Add `delivery`-level handler checks as defence in
  depth (as already done for `CreatePairingCode`) and a policy test that enumerates *every* generated procedure and asserts
  its verdict so new RPCs fail closed.

#### I-2. Revocation (and refresh) can be undone by a concurrent full-row `Save` — lost-update race
- **Where:** `internal/remote/usecase.go:133-141` (access-token path: read → verify → `Update(ctx, deviceDomain.ToEntity())`
  once `lastSeen` is ≥ 1 min old), `usecase.go:152-170` (refresh: read → rotate → `Update`), `usecase.go:211-217`
  (revoke: read → revoke → `Update`), all through `internal/infrastructure/sqlite/paired_device_repository.go:66-68`
  (`Save(&record)` writes **every column**).
- **Failing scenario:** (a) Request R1 authenticates with device D's access token and reads the row (revoked=false,
  hashes set). `cajex remote revoke D` commits (revoked=true, hashes ""). R1 then runs its lastSeen `Update` with the
  stale entity → row is rewritten with `revoked=false` and the old token hashes: **the revoked device is live again**,
  tokens valid until expiry (access 1 h, refresh 30 d). (b) The same with `RefreshDeviceToken` in flight during revoke →
  revoked device gets freshly minted tokens. (c) Two concurrent refreshes with the same refresh token both pass
  `VerifyRefreshToken` and both succeed (two valid token pairs; no single-use rotation), so a stolen refresh token can be
  replayed in the race window.
- **Why it matters:** PRD Scenario 6 "immediately blocks"; BRIEF "invalidating active access and refresh tokens on the spot".
- **Fix:** make writes column-scoped and conditional: lastSeen as `UPDATE … SET last_seen_at_unix_milli = ? WHERE device_id = ? AND revoked = false`;
  rotation as compare-and-swap `UPDATE … SET <new hashes> WHERE device_id = ? AND refresh_token_hash = <old hash> AND revoked = false`
  (0 rows → `ErrDeviceTokenInvalid`); revoke as an explicit `UPDATE … SET revoked=true,…`. Keep the logic in the Domain Model;
  the repository interface may gain `UpdateLastSeen` / `RotateTokens` / `Revoke` methods. Add a repository test with
  interleaved calls (revoke between read and write).

#### I-3. `govulncheck` fails on the branch: reachable GO-2026-7051 in `golang.org/x/net@v0.63.0`
- **Where:** `go.mod` (`golang.org/x/net v0.63.0`, bumped by the `tailscale.com` dependency set); trace:
  `internal/orchestrator/mcp_delivery.go:9` → `mcp.init` → `idna.Profile.ToASCII` (excessive CPU in IDNA processing).
  `main` reports "No vulnerabilities found".
- **Failing scenario:** CI (`govulncheck`, `.sdd/REVIEW.md` "Security scanners") fails the pull request; a CI failure is
  never waved through as pre-existing.
- **Fix:** `go get golang.org/x/net@v0.64.0 && go mod tidy` (verify `tailscale.com` still builds), re-run `govulncheck ./...`.

### Nit

- **N-1. A failed pairing attempt burns every pending code** — `usecase.go:89-100` calls `Redeem` on each pending code, and
  `domain.go:203-218` increments `failedAttempts` on each; 5 bad `PairDevice` calls from any tailnet peer consume all
  (≤ 5) pending codes (availability only; 32^8 code space makes guessing infeasible). Consider a per-source/global limiter
  or counting a failed guess once.
- **N-2. Code consumed before the device is stored** — `usecase.go:93-112`: if `devices.Create` fails (disk full) the one-time
  code is already gone and the phone gets an internal error; the Developer must mint a new code. Acceptable, but worth a comment.
- **N-3. Remote `GetRemoteStatus` discloses local paths** — `delivery.go:119` returns `StateDirectory` (a home-folder path)
  to any paired device; omit it from responses to `CallerSourceRemoteDevice`.
- **N-4. No read/idle timeouts on the remote server** — `internal/infrastructure/uds/server.go:20` builds
  `http.Server` without `ReadHeaderTimeout`; harmless for a 0700 socket, but the same helper now serves a network
  listener (slow-header connections on the tailnet). Pre-existing helper, newly exposed; set `ReadHeaderTimeout`.
- **N-5. Test depth** (see `CONTRACT.md`): no test that an Agent over UDS is refused `RemoteService.CreatePairingCode`
  (Scenario 3); acceptance asserts `revoked 1 device(s)` instead of the PRD's two-device `2` and never asserts exit code 2
  or the tls/hostname/addr flags end-to-end (Scenarios 7–8). The acceptance suite never reaches a remote listener
  (tsnet cannot run in CI), so Scenarios 2/4/5 rest on the handler-level test in `cmd/cajex/remote_test.go`.
- **N-6. `lastSeen` update error silently dropped** — `usecase.go:140` (`_ = u.devices.Update`); log at debug.

### Pre-existing

- None attributable. (`daemon.go` shutdown choreography, `uds.Serve` shutdown timeout and `CallerGuard` default-deny are unchanged.)

---

## Pass 2 — Security review (against `.sdd/REVIEW.md` fail conditions)

| Fail condition | Result |
| :--- | :--- |
| Public TCP / non-Tailscale listener; remote on by default; unauthenticated request reaches a protected RPC | **No** public listener (`tsnet.Server.Listen` only); off by default (`domain.go:68`); unauthenticated calls refused (`delivery.go:202-217`). **But** any authenticated token reaches non-mobile RPCs → **I-1** |
| Home / socket / state dir readable by others | OK — `0700` + `Chmod` for `<home>/tailscale` (`daemon.go:646-662`, `listener_proxy.go:39-44`); Tailscale node key lives inside it. |
| Secrets in logs / errors / responses / files | Raw tokens and pairing codes are never logged or stored (SHA-256 only); `crypto/subtle` compare. Nits: Tailscale login URL and `Tailscale` UserLogf lines are logged (`listener_proxy.go:60`, short-lived login link, acceptable); `--tailscale-auth-key` is visible in the process list — prefer `CAJEX_TAILSCALE_AUTH_KEY` (document). |
| Token handling | 32-byte `crypto/rand` tokens, prefixed, expire (1 h / 30 d), refresh rotates both. Lookup is by hash (index) then constant-time compare — fine. Race in rotation/revocation → **I-2**. |
| Pairing brute-force | 8 chars from a 32-symbol alphabet (2^40), no modulo bias (256 % 32 = 0), 5-attempt cap per code, TTL clamped 30–900 s, max 5 pending codes. Adequate; availability nit **N-1**. |
| Privilege escalation UDS ↔ remote | UDS guard untouched; `RemoteService` is Developer-only for agents by default-deny (untested, N-5). Remote → UDS-only actions: **I-1**. |
| Shell/SQL built by string concatenation | None; GORM with bound `?` parameters. |
| Dependency direction / entity purity / mocks | `internal/remote` imports no `internal/infrastructure/*`, tsnet or GORM; entity has only `ToDomain`/`ToDto` conversions (source-owned, allowed); mocks embed `mock.Mock` and only `Called`. OK. |
| Resource cleanup on stop | Order matches ARCH: jobs → `StopBegins`/`StopStages` → `cancelServe` (both servers drain) → `remoteListener.Close()` (listener + tsnet node) → store closed by defer. On early `return 1` after `Listen`, the node is closed by the proxy on error paths; no leak found. |

## Required before re-review

1. **I-1** allow-list policy + procedure-enumeration test + remove device admin from the remote surface (probe: StopDaemon/RevokeAll/ListPairedDevices/Shell must return `permission_denied`).
2. **I-2** column-scoped / compare-and-swap persistence + interleaving test.
3. **I-3** bump `golang.org/x/net` ≥ `v0.64.0`, `govulncheck` clean.
4. Add the missing AC coverage (Scenario 3 agent refusal; Scenario 7 two-device count; Scenario 8 exit code 2) — ac-agent.

**Verdict: FAIL** (`REVIEW_FAIL`). Re-review required on the fix commit(s).
