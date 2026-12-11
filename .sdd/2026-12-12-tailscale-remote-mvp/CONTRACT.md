# Contract Verification — Tailscale Remote Connection MVP

**Feature Folder:** `.sdd/2026-12-12-tailscale-remote-mvp/`
**Reviewed commit:** `4555493` (`cajex/tailscale-remote-mvp`, `git diff main...HEAD`)
**Oracle:** `PRD.md` Gherkin Scenarios 1–8 (+ `ARCH.md` §2 entry points, `BRIEF.md` non-negotiables)
**Reviewer:** review-agent (read-only on code)

> Reviewed against the committed HEAD only (clean `git archive HEAD` copy). The shared worktree also contains
> **uncommitted, concurrent edits** (`EnableRemote` / `DisableRemote`, `cmd/cajex/remote_runtime.go`, proto changes)
> that are not part of this contract and were not reviewed.

## Evidence run (clean HEAD export)

| Command | Result |
| :--- | :--- |
| `go build ./... && go vet ./...` | pass |
| `go test ./internal/remote/... ./internal/infrastructure/sqlite/... ./cmd/cajex/...` | pass |
| `go test -tags acceptance ./test/acceptance/...` (run on the shared worktree, ~411 s) | pass |
| `golangci-lint run` (changed packages) / `gosec` | 0 issues |
| `govulncheck ./...` | **1 reachable vulnerability** (GO-2026-7051, `golang.org/x/net@v0.63.0`; `main` is clean) |

## Traceability Matrix

Legend: **PASS** clause implemented and verified · **GAP** clause not (fully) implemented or unverified ·
**VIOLATION** implementation contradicts the clause or a Non-Negotiable · **SHALLOW** test exists but does not assert the clause.

### Scenario 1 — Remote listener off by default, UDS untouched

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| Default settings → remote disabled | `internal/remote/domain.go:68` (`"off"` default), `cmd/cajex/daemon.go:527` (listener only if `Enabled()`) | `domain_test.go` "defaults to disabled…" | PASS |
| `cajex remote status` over UDS reports disabled | `cmd/cajex/remote.go:114-116` | `test/acceptance/remote_test.go:25-27` | PASS |
| Local Health / Project / Agent RPCs keep peer-process-tree authorization | `daemon.go:292-294,302` (`guard.Wrap(mux)` unchanged; remote uses a separate `RemoteHandler`) | pre-existing authorization + acceptance suites (green) | PASS |

### Scenario 2 — Unpaired remote caller cannot reach protected business RPCs

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| `HealthService.Check` public → SERVING | `daemon.go:143-147`, `delivery.go:199-201` | `cmd/cajex/remote_test.go:65-66` (200) | PASS |
| `ListProjects` / `ListAgents` without token → `unauthenticated` | `delivery.go:202-217` | `remote_test.go:69-71` (ListProjects only), `delivery_test.go` "protected RPC without token…" | PASS (ListAgents not asserted unauthenticated, same code path) |
| "Remote listener behind RemoteCallerGuard" is the **only** thing protecting business RPCs | `domain.go:414-428` — everything not public/forbidden falls to "require device token" | `domain_test.go` `Decide` table | **VIOLATION** of BRIEF Non-Negotiable 3 / REVIEW.md fail condition "protected business RPC" scope — see REVIEW-REPORT I-1: *any* valid device token reaches `StopDaemon`, `RevokeAllPairedDevices`, `ListPairedDevices`, shell RPCs, etc. |

### Scenario 3 — Only local Developer can mint a pairing code

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| Remote (unauth or paired) `CreatePairingCode` → `permission_denied` | `daemon.go:150-152`, `delivery.go:196-198` (guard) and `delivery.go:60-62` (handler) | `remote_test.go:74-75` (unauth, 403), `delivery_test.go` forbidden + handler defense-in-depth | PASS |
| Local Developer over UDS (or `cajex remote pair`) → code, expiry, `cajex://pair?…` | `usecase.go:49-76`, `domain.go:225-238` | `test/acceptance/remote_test.go:30-40,75` | PASS |
| Agent calling `CreatePairingCode` over UDS refused as Developer-only | relies on unchanged default-deny in `internal/authorization/domain.go:67-71` (RemoteService is neither `agentServices` nor a subtree procedure) | **none** | **GAP** (behaviour holds by construction; no test pins it) |

### Scenario 4 — One-time code redeems once and grants protected RPC access

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| `PairDevice` returns device, access token, refresh token | `usecase.go:79-116`, `delivery.go:76-92` | `acceptance/remote_test.go:42-49`, `cmd remote_test.go:82-99` | PASS |
| Second redemption of same code → `unauthenticated` | `domain.go:204`, `usecase.go:90-105` | `acceptance/remote_test.go:52-58` | PASS |
| `ListProjects` / `ListAgents` with `Bearer` succeed | `delivery.go:202-221` | `cmd remote_test.go:102-106` (handler-level, not through a real tsnet listener) | PASS |

### Scenario 5 — Refresh rotates credentials

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| New access + refresh token issued | `usecase.go:146-173`, `domain.go:287-308` | `acceptance/remote_test.go:61-66` | PASS |
| Previous refresh token fails `unauthenticated` | hash overwritten (`domain.go:304`) | `acceptance/remote_test.go:68-72` | PASS |
| Previous access token fails | hash overwritten (`domain.go:302`) | `cmd remote_test.go:121-122` | PASS |
| New access token succeeds | — | `cmd remote_test.go:124-125` | PASS |
| Rotation is atomic (single winner) | `usecase.go:152-170` read-then-`Save` with no compare-and-swap | none | **GAP** (see REVIEW-REPORT I-2) |

### Scenario 6 — Revocation is immediate

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| Protected RPC with revoked access token → `unauthenticated` | `domain.go:336-344` wipes hashes; `repository.go:41` lookup by hash | `cmd remote_test.go:128-132` (via use case, not RPC/CLI) | PASS |
| `RefreshDeviceToken` with revoked refresh token → `unauthenticated` | same | `acceptance/remote_test.go:90-98` (CLI) | PASS |
| "Immediately" holds under concurrent in-flight token writes | `usecase.go:139-141,165-170,211-217` + `paired_device_repository.go:66-68` (`Save` writes the whole row) | none | **VIOLATION** (revocation can be overwritten and resurrected; REVIEW-REPORT I-2) |

### Scenario 7 — Revoke all

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| Reports **2** revoked devices when two are active | `paired_device_repository.go:71-82`, `usecase.go:224-233` | repo test asserts 2 (`paired_device_repository_test.go:61-63`); acceptance asserts `revoked 1 device(s)` (`remote_test.go:103`) because device 1 was already revoked | **SHALLOW** (end-to-end 2-device case never asserted) |
| `ListPairedDevices(include_revoked=false)` empty | `paired_device_repository.go:53-63` | `acceptance/remote_test.go:111-113` | PASS |
| Neither device can call protected RPCs / refresh | hashes cleared | acceptance asserts refresh for one device only (`:105-109`); no protected-RPC assertion after revoke-all | **SHALLOW** |

### Scenario 8 — Invalid startup flags rejected

| Clause | Code | Test | Verdict |
| :--- | :--- | :--- | :--- |
| Invalid `--tailscale`, `--tailscale-tls`, `--tailscale-hostname`, `--tailscale-addr` rejected with a message naming the setting | `domain.go:67-102` | `domain_test.go` table (all four) | PASS |
| Exit code **2** | `daemon.go:431-433` | `acceptance/remote_test.go:116-122` asserts a non-zero exit and the message for `--tailscale` only; **not** the exit code 2, not tls/hostname/addr end-to-end | **SHALLOW** |

### Non-Negotiables from BRIEF / ARCH

| Clause | Verdict | Note |
| :--- | :--- | :--- |
| 1. Local UDS path unchanged | PASS | `authorization.CallerGuard` untouched; only `CallerSourceRemoteDevice` constant added. |
| 2. Opt-in, off by default, owner-only state dir (0700) | PASS | `daemon.go:527-534,646-662`, `listener_proxy.go:39-44`. |
| 3. Remote never trusts peer PIDs; every protected business RPC needs a device token | PASS for authentication, **VIOLATION** for scope | Token required, but scope is not limited (I-1). |
| 4. Only SHA-256 hashes persisted; constant-time compare | PASS | `entity.go`, `domain.go:213,316,329`. |
| 5. Graceful shutdown order jobs → features → drain UDS+remote → close tsnet → close store | PASS | `daemon.go:560-591`; listener/node closed on every return path; store closed by defer. |
| ARCH: `CreatePairingCode` / `OrchestratorService.*` always refused remotely | PASS | `daemon.go:150-157`. |
| ARCH §3: `internal/remote` does not import `internal/infrastructure/...` / tsnet / GORM | PASS | imports verified. |

## Orphans / extras

- `CallerSourceRemoteDevice` ↔ `CallerKindDeveloper`: the remote caller is typed as a *Developer* (`delivery.go:191-194`). Every handler that gates on "Developer" (e.g. Daemon stop, merges, terminals) therefore treats a phone as the full local Developer. This is the root cause of I-1; no clause in the PRD authorises it.
- The `Deps`/`SetEndpointReader` live-reader indirection is not described in ARCH but is harmless.

## Summary

| Verdict | Count |
| :--- | :--- |
| PASS | 24 |
| SHALLOW | 3 (Scenario 7 ×2, Scenario 8) |
| GAP | 2 (Scenario 3 agent-refused test, Scenario 5 atomic rotation) |
| VIOLATION | 2 (Scenario 2 / Non-Negotiable 3 scope; Scenario 6 immediacy under concurrency) |

**Contract result: NOT CONFORMANT** — two violations, two gaps. Details and fixes in `REVIEW-REPORT.md`.
