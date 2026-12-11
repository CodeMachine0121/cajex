# Feature Brief — Tailscale Remote Connection MVP

**Date:** 2026-12-12
**Process Tier:** Tier 2 (new proto `cajex.remote.v1`, security/isolation boundary, Sensitive paths `cmd/cajex/daemon.go`, `internal/authorization/**`, `internal/remote/**`, `internal/infrastructure/tailscale/**`)
**Source Specification:** `Cajex 遠端連線 MVP 規格書.pdf`

## Problem & Goal

Enable a developer away from their workstation to securely monitor Projects and Agents, view live output, send text input or confirmations, start/stop Agents, and inspect compact change summaries from an iPhone client over a private Tailscale tailnet — without exposing any public TCP port or weakening existing local UDS isolation.

## Non-Negotiable Requirements

1. **Preserve local workstation workflow:** Local command-line usage, Terminal UI, and local agent orchestration continue working with the existing owner-only local access controls unchanged.
2. **Opt-in private remote receiver with runtime toggle:** Remote access over the private Tailscale network is **off by default** and can be turned on either at startup or at any time while the Daemon is running (and turned back off without interrupting local work or running Agents and Terminals), preserving the machine's node identity across restarts and toggles.
3. **Dual trust boundary:** Even inside the private Tailscale network, remote callers are never trusted by local process identity. Every protected remote action requires a valid, non-revoked paired device credential.
4. **Device pairing, Remote Settings pop-up & credential lifecycle:**
   - Only the local Developer can turn remote access on or off, or mint short-lived, single-use **6-digit numeric pairing codes** (`NNN-NNN`) and scannable pairing links.
   - Redeeming a pairing code registers the device and issues revocable access and refresh credentials; raw credentials are never stored in plaintext.
   - From either the command line or the dedicated Remote Settings pop-up in the Terminal UI, the local Developer can toggle remote access on or off, view the live endpoint or first-time Tailscale login link, see a live pairing-code countdown that refreshes automatically on expiry or on demand, and list or immediately revoke individual paired devices or all paired devices.
5. **Graceful shutdown:** Stopping the Daemon shuts down background work and active Agents and Terminals, drains local and active remote connections cleanly, closes the Tailscale node, and closes local storage last.

## Assumptions

- Remote access listens only on the private Tailscale network (with optional automatic HTTPS certificates) and never opens a public internet port.
- Only health reachability checks, one-time pairing code redemption, and credential refresh are accessible without an active paired device credential so the mobile app can verify connectivity, pair a new device, and renew credentials.
- Minting pairing codes, toggling remote access on or off, and local agent-to-agent coordination actions are always refused over the remote connection.
- Default pairing code lifetime is 5 minutes (configurable between 30 seconds and 15 minutes), formatted as 6 numeric digits (`NNN-NNN`), with a 5-attempt lockout against guessing; access credentials expire after 1 hour and refresh credentials expire after 30 days with full rotation on refresh.
