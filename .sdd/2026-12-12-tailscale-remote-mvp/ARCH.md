# Architecture — Tailscale Remote Connection MVP

**Feature Folder:** `.sdd/2026-12-12-tailscale-remote-mvp/`
**Companion PRD:** `PRD.md`

## 1. Change Scope

| Path | Responsibility |
| :--- | :--- |
| `proto/cajex/remote/v1/remote.proto` + `gen/cajex/remote/v1/` | Connect-RPC contract for runtime remote toggle (`EnableRemote`, `DisableRemote`), 6-digit pairing, token refresh, remote status, and device revocation |
| `internal/remote/` | Feature package (Go Package-by-Feature): `PairedDevice` entity, `RemoteSettingsDomain`, `PairingCodeDomain` (6-digit `NNN-NNN`), `PairedDeviceDomain`, `RemoteAccessPolicyDomain`, consumer interface `IRemoteRuntimeController`, `RemoteUseCase`, Connect `Handler`, and `RemoteCallerGuard` |
| `internal/infrastructure/sqlite/paired_device_repository.go` | GORM `AutoMigrate` persistence for `remote.PairedDevice` (Code First, hashed tokens only) |
| `internal/infrastructure/tailscale/listener_proxy.go` | Embedded `tailscale.com/tsnet` node implementing `remote.IRemoteListenerProxy` and `remote.IRemoteListener` with owner-only `0700` state directory |
| `internal/authorization/dto.go` | Adds `CallerSourceRemoteDevice` for distinguishing remote paired devices from local UDS Developer calls |
| `internal/daemon/domain.go` | Adds `HomeDomain.TailscaleStateDirectory` (default `<home>/tailscale`) |
| `cmd/cajex/remote_runtime.go` + `cmd/cajex/daemon.go` | Implements `remoteRuntimeController` (`remote.IRemoteRuntimeController`) for dynamic start/stop of embedded `tsnet` + `uds.Serve(..., RemoteHandler, nil)`, wires `remote.Register`, `RemoteCallerGuard`, `--tailscale*` / `CAJEX_TAILSCALE*` flags, and ordered graceful shutdown |
| `cmd/cajex/remote.go` + `cmd/cajex/main.go` | Local Developer CLI: `cajex remote status|enable|disable|pair|devices|revoke` |
| `tui/window/remote_dto.go`, `tui/client/daemon_proxy_remote.go`, `tui/remote_settings.go`, `tui/frame_remote.go`, `tui/frame*.go`, `tui/palette.go`, `tui/key_scope.go` | Consumer interface `IRemoteProxy`, `DaemonProxy` remote methods, and dedicated Remote Settings pop-up overlay (`R` / Command Palette `ctrl+k`) with runtime toggle, sanitized endpoint/login URL, auto-minted 6-digit pairing code with live countdown, and paired device navigation/revocation |
| `.sdd/PROJECT.md`, `.sdd/REVIEW.md`, `.sdd/UL-MAP.md` | Keep project architecture, security review policy, and ubiquitous language in sync |

## 2. Public Entry Points (for Acceptance Testing)

1. **Connect-RPC `cajex.remote.v1.RemoteService`** (mounted on both UDS and the remote listener):
   - `EnableRemote`, `DisableRemote`, `CreatePairingCode` (UDS local Developer only; refused over remote via `remoteForbiddenProcedures` and handler check, and refused for UDS agents via `CallerGuard`)
   - `PairDevice` (public on remote listener; single-use 6-digit `NNN-NNN` code redemption)
   - `RefreshDeviceToken` (public on remote listener; full token rotation)
   - `GetRemoteStatus`, `ListPairedDevices`, `RevokePairedDevice`, `RevokeAllPairedDevices`
2. **CLI sub-commands:** `cajex remote status`, `cajex remote enable`, `cajex remote disable`, `cajex remote pair [--ttl <sec>]`, `cajex remote devices [--all]`, `cajex remote revoke <id>|--all`
3. **TUI entry points:** Global shortcut `R` (outside Typing mode) and Command Palette (`ctrl+k` -> "Remote access settings") opening the dedicated Remote Settings pop-up overlay.
4. **Daemon flags:** `--tailscale on|off`, `--tailscale-hostname`, `--tailscale-state-dir`, `--tailscale-auth-key`, `--tailscale-addr`, `--tailscale-tls on|off`
5. **Remote HTTP Handler (`servedFeatures.RemoteHandler`)**: Wraps the shared Connect-RPC `mux` with `RemoteCallerGuard` without using UDS Peer PIDs.

## 3. Dependency Direction & Security Boundaries

- `internal/remote` never imports `tailscale.com/tsnet`, GORM, or `internal/infrastructure/...`; it defines consumer interfaces `IPairedDeviceRepository`, `IRemoteEndpointReader`, `IRemoteListener`, `IRemoteListenerProxy`, `IRemoteRuntimeController`, and `IDeviceTokenAuthenticator`.
- **Strict remote allow-list (`RemoteAccessPolicyDomain`)**: Unlisted procedures always fail closed (`PermissionDenied`). Only `HealthService.Check`, `PairDevice`, and `RefreshDeviceToken` are public remotely; only the explicit mobile MVP RPC set (`GetRemoteStatus`, self-only `RevokePairedDevice`, `ProjectService` list/get/open/close/repos, `AgentService`, `WorktreeService` list/diff/merge/remove, `ChangeService`, and `DaemonService.StopDaemon` per MVP spec §5) is reachable with a valid Device Token. `ShellService`, `AgentProgramService`, `OrchestratorService`, `MessageService`, `CreatePairingCode`, `EnableRemote`, `DisableRemote`, `ListPairedDevices`, `RevokeAllPairedDevices`, `RegisterProject`, `UnregisterProject`, and `CreateWorktree` are strictly refused over the remote channel.
- **Race-free credential persistence**: `TouchLastSeen`, `RotateTokens` (compare-and-swap on `revoked = false AND refresh_token_hash = ?`), and `Revoke` are column-scoped atomic updates so concurrent requests can never resurrect a revoked device or double-spend a refresh token.
- Raw access/refresh tokens and pairing codes are never written to SQLite or logs; only SHA-256 hex digests are stored and compared in constant time (`crypto/subtle`). Remote `GetRemoteStatus` omits host filesystem `StateDirectory`.
- Local UDS listener keeps `authorization.CallerGuard` completely unchanged; agents on UDS are refused `RemoteService` as Developer-only.
- TUI sanitizes all remote endpoint strings, Tailscale login URLs, and paired device metadata via `internal/utilities/terminaltext` before rendering.
- Graceful shutdown order: `stopBackgroundJobs()` -> `StopBegins` / `StopStages` -> `cancelServe()` (draining local UDS HTTP server) -> `remoteRuntime.Disable()` (draining remote HTTP server and releasing `tsnet.Server` if enabled) -> `sqlDB.Close()`.
