# PR — Tailscale Remote Connection MVP & TUI Remote Settings

## Summary

Implements the **Cajex Remote Connection MVP** enabling secure remote monitoring and control from the Swift iPhone App over a private Tailscale (`tsnet`) network without exposing any public TCP port or weakening local UDS isolation:

- **Opt-in Embedded Tailscale Receiver (`internal/infrastructure/tailscale`, `cmd/cajex/remote_runtime.go`, `cmd/cajex/daemon.go`)**:
  - Disabled by default (`--tailscale off`); supports startup flags (`--tailscale*` / `CAJEX_TAILSCALE*`) and **dynamic runtime toggle** (`EnableRemote` / `DisableRemote`, local Developer-only).
  - Persists Tailscale node identity in an owner-only (`0700`) state directory (`<home>/tailscale`) so restarts reuse the same node identity.
  - Ordered graceful shutdown: background jobs → agents/shells/snapshots → drain UDS & remote HTTP servers → close embedded `tsnet` node → close SQLite.
- **One-Time 6-Digit Pairing & Race-Free Device Token Lifecycle (`proto/cajex/remote/v1/remote.proto`, `internal/remote/`, `internal/infrastructure/sqlite/paired_device_repository.go`)**:
  - Short-lived single-use 6-digit numeric pairing codes (`NNN-NNN`, `crypto/rand.Int`, 5-attempt lockout, QR URI `cajex://pair?endpoint=...&code=...`) minted only by the local Developer over UDS.
  - Device Access Token (1h) + Refresh Token (30d) persisted via GORM `AutoMigrate` as SHA-256 digests only, with column-scoped `TouchLastSeen`, atomic compare-and-swap `RotateTokens` (`WHERE revoked = false AND refresh_token_hash = ?`), and atomic `Revoke` / `RevokeAll`.
- **Strict Allow-List Remote Guard (`RemoteCallerGuard` + `RemoteAccessPolicyDomain`)**:
  - Completely decoupled from UDS Peer PIDs (`CallerGuard` on UDS is untouched).
  - Default-deny allow-list: only `HealthService.Check`, `PairDevice`, and `RefreshDeviceToken` are public remotely; only the explicit mobile MVP RPC set is reachable with a valid Device Token (`RevokePairedDevice` further restricted to self-revocation remotely; `GetRemoteStatus` omits host `StateDirectory`).
  - `ShellService`, `AgentProgramService`, `OrchestratorService`, `MessageService`, `CreatePairingCode`, `EnableRemote`, `DisableRemote`, `ListPairedDevices`, `RevokeAllPairedDevices`, `RegisterProject`, `UnregisterProject`, and `CreateWorktree` fail closed as `PermissionDenied` remotely.
- **TUI Remote Settings Pop-up & CLI (`tui/remote_settings.go`, `tui/frame_remote.go`, `cmd/cajex/remote.go`)**:
  - Dedicated TUI overlay opened via `R` or Command Palette (`ctrl+k` → "Remote access settings") with live ON/OFF Toggle, Tailscale endpoint / sanitized login URL, auto-minted 6-digit countdown pairing code (`g`/`r` refresh), and paired device revocation (`d`/`x`/`D`).
  - CLI sub-commands: `cajex remote status|enable|disable|pair|devices|revoke`.

## Review Findings Addressed (from `REVIEW-REPORT.md` & `CONTRACT.md`)

- **I-1 (Privilege escalation):** Replaced deny-list with strict default-deny allow-list (`remoteAllowedProcedures`), added handler defense-in-depth (self-only `RevokePairedDevice`, local-only `ListPairedDevices`/`RevokeAllPairedDevices`), and added exhaustive procedure-enumeration tests across all services.
- **I-2 (Revocation / refresh race):** Replaced full-row GORM `Save` with column-scoped `TouchLastSeen`, atomic CAS `RotateTokens`, and atomic `Revoke`, backed by interleaving tests in SQLite and use-case suites.
- **I-3 (`govulncheck` GO-2026-7051):** Upgraded `golang.org/x/net` to `v0.64.0`; `govulncheck ./...` now reports `No vulnerabilities found.`
- **Contract gaps & Nits:** Added UDS agent refusal tests (`Scenario 3`), 2-device revoke-all test (`Scenario 7`), exit code `2` assertions for all 4 invalid Tailscale flags (`Scenario 8`), omitted host `StateDirectory` from remote `GetRemoteStatus` (`N-3`), added `ReadHeaderTimeout: 10s` in `uds.Serve` (`N-4`), and debug-logged `TouchLastSeen` errors (`N-6`).

## Risk Classification

**High Risk** (per `.sdd/REVIEW.md`: touches Sensitive paths `cmd/cajex/daemon.go`, `internal/authorization/**`, `internal/remote/**`, `internal/infrastructure/tailscale/**`, `internal/infrastructure/uds/**`, and adds `proto/cajex/remote/v1/remote.proto`).

## Verification

- `go build ./... && go vet ./...` — passed
- `golangci-lint run` — `0 issues.`
- `govulncheck ./...` — `No vulnerabilities found.`
- `go test -race ./internal/remote/... ./internal/infrastructure/sqlite/... ./internal/infrastructure/uds/... ./cmd/cajex/... ./tui/...` — passed
- `go test -v -tags acceptance ./test/acceptance/... -run TestRemote` — all scenarios passed

## Where a Human Reviewer Should Look First

1. `cmd/cajex/daemon.go` (`remotePublicProcedures`, `remoteAllowedProcedures`, graceful shutdown order)
2. `internal/remote/domain.go`, `internal/remote/usecase.go`, `internal/remote/delivery.go` (allow-list policy, CAS token rotation, self-only remote revocation)
3. `internal/infrastructure/sqlite/paired_device_repository.go` (atomic column-scoped updates)
4. `cmd/cajex/remote_runtime.go` & `internal/infrastructure/tailscale/listener_proxy.go` (dynamic `tsnet` lifecycle & `0700` state directory)
5. `tui/remote_settings.go` & `tui/frame_remote.go` (Remote Settings pop-up)

## How to Revert

Revert the PR branch commits cleanly; `PairedDevice` is an additive SQLite table migrated via GORM `AutoMigrate` and the Tailscale listener defaults to `off`.
