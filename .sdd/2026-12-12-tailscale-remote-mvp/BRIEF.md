# Feature Brief — Tailscale Remote Connection MVP

**Date:** 2026-12-12
**Process Tier:** Tier 2 (new proto `cajex.remote.v1`, security/isolation boundary, Sensitive paths `cmd/cajex/daemon.go`, `internal/authorization/**`, `internal/remote/**`, `internal/infrastructure/tailscale/**`)
**Source Specification:** `Cajex 遠端連線 MVP 規格書.pdf`

## Problem & Goal

Enable a developer away from their workstation to securely monitor Projects and Agents, view live output, send text input or confirmations, start/stop Agents, and inspect compact change summaries from an iPhone client over a private Tailscale tailnet — without exposing any public TCP port or weakening existing local UDS isolation.

## Non-Negotiable Requirements

1. **Preserve local UDS path:** Local CLI, TUI, and `cajex mcp` continue using the owner-only Unix Domain Socket and peer process-tree `CallerGuard` unchanged.
2. **Opt-in private tailnet listener:** The embedded Tailscale receiver (`tsnet`) is **disabled by default** (`--tailscale off`) and only starts when explicitly enabled (`--tailscale on` / `CAJEX_TAILSCALE=on`), persisting node state in an owner-only directory so restarts reuse the same node identity.
3. **Dual trust boundary:** Beyond Tailscale encryption, remote calls never trust OS peer PIDs. Every protected business RPC on the remote listener requires a valid, non-revoked Device Token (`Authorization: Bearer <token>`).
4. **Device pairing & credential lifecycle:**
   - Local Developer generates short-lived, single-use pairing codes (and QR pairing URIs) over UDS (`cajex remote pair`).
   - Redeeming a code issues a Device Access Token and Refresh Token; only SHA-256 hashes are persisted in SQLite via GORM `AutoMigrate`.
   - Local Developer can list and immediately revoke a single device or all devices (`cajex remote devices`, `cajex remote revoke`), invalidating active access and refresh tokens on the spot.
5. **Graceful shutdown:** On `SIGINT`/`SIGTERM` or `StopDaemon`, stop background jobs first, stop features (agents, shells, snapshots), drain both local UDS and remote Tailscale HTTP servers, close the embedded `tsnet` node, and close the SQLite store last.

## Assumptions

- Default remote listen port on the private tailnet is `:41643` over Tailscale WireGuard encryption (with opt-in `--tailscale-tls on` defaulting to `:443` via `tsnet.ListenTLS`).
- `HealthService.Check`, `RemoteService.PairDevice`, and `RemoteService.RefreshDeviceToken` are the only unauthenticated procedures on the remote listener so the iPhone app can distinguish Tailscale reachability from unpaired state and perform pairing/refresh.
- `RemoteService.CreatePairingCode` and `OrchestratorService.*` are always refused on the remote listener (`PermissionDenied`).
- Default pairing code lifetime is 300 seconds (clamped to 30–900 seconds) with a 5-attempt lockout against brute-force guessing; access token TTL is 1 hour and refresh token TTL is 30 days with full rotation on refresh.
