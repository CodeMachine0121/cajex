# PRD — Tailscale Remote Connection MVP

**Feature Folder:** `.sdd/2026-12-12-tailscale-remote-mvp/`
**Source Brief:** `BRIEF.md`

## Acceptance Criteria (Gherkin)

### Scenario 1: Remote listener is off by default and local UDS stays untouched
```gherkin
Given the Daemon is started with default settings
When a local Developer runs `cajex remote status` over UDS
Then the status reports that the Tailscale remote receiver is disabled
And local UDS Health Check, Project, and Agent RPCs continue operating with peer process-tree authorization
```

### Scenario 2: Unpaired remote caller cannot access protected business RPCs
```gherkin
Given the Daemon is serving the remote listener behind RemoteCallerGuard
When an unauthenticated remote client calls `HealthService.Check`
Then the call succeeds with `SERVING_STATUS_SERVING`
When the same unauthenticated remote client calls `ProjectService.ListProjects` or `AgentService.ListAgents`
Then the Daemon refuses the request with Connect code `unauthenticated`
```

### Scenario 3: Local Developer mints a one-time pairing code, remote device cannot
```gherkin
Given a running Daemon
When an unauthenticated or paired remote client calls `RemoteService.CreatePairingCode` over the remote listener
Then the Daemon refuses the request with Connect code `permission_denied`
When a local Developer calls `RemoteService.CreatePairingCode` over UDS (or `cajex remote pair`)
Then the Daemon returns a 6-digit numeric pairing code formatted as `NNN-NNN`, expiration timestamp, and `cajex://pair?...` URI
And an Agent calling `RemoteService.CreatePairingCode` over UDS is refused as Developer-only
```

### Scenario 4: One-time pairing code redeems once and grants protected RPC access
```gherkin
Given the local Developer has minted a valid one-time pairing code
When an iPhone client calls `RemoteService.PairDevice` over the remote listener with that code and device name
Then the Daemon returns the PairedDevice record, an Access Token, and a Refresh Token
And calling `RemoteService.PairDevice` a second time with the same code fails with `unauthenticated`
And calling `ProjectService.ListProjects` and `AgentService.ListAgents` with `Authorization: Bearer <access_token>` succeeds
```

### Scenario 5: Refresh token rotates credentials and invalidates previous tokens
```gherkin
Given a paired device holding an active Access Token and Refresh Token
When the client calls `RemoteService.RefreshDeviceToken` with its Refresh Token
Then the Daemon returns a new Access Token and a new Refresh Token
And requests using the previous Access Token or previous Refresh Token fail with `unauthenticated`
And requests using the new Access Token succeed
```

### Scenario 6: Revoking a paired device immediately blocks access and refresh
```gherkin
Given a paired device actively accessing protected RPCs over the remote listener
When the local Developer revokes that device via `RemoteService.RevokePairedDevice` (or `cajex remote revoke <device-id>`)
Then subsequent protected RPC calls using that device's Access Token immediately fail with `unauthenticated`
And subsequent calls to `RemoteService.RefreshDeviceToken` using its Refresh Token immediately fail with `unauthenticated`
```

### Scenario 7: Revoking all paired devices invalidates every active device
```gherkin
Given two paired devices are active on the Daemon
When the local Developer calls `RemoteService.RevokeAllPairedDevices` (or `cajex remote revoke --all`)
Then the Daemon reports 2 revoked devices
And `ListPairedDevices` with `include_revoked=false` returns an empty list
And neither device can call protected RPCs or refresh tokens
```

### Scenario 8: Invalid Tailscale startup flags are rejected before starting
```gherkin
Given the Developer starts the Daemon with an invalid `--tailscale` switch, invalid `--tailscale-tls` switch, invalid `--tailscale-hostname`, or invalid `--tailscale-addr`
Then startup fails immediately with exit code 2 and a clear validation message naming the invalid setting
```

### Scenario 9: Local Developer toggles Tailscale remote access at runtime without affecting local UDS
```gherkin
Given a running Daemon started with default settings (remote disabled)
When a remote client or UDS Agent calls `RemoteService.EnableRemote` or `RemoteService.DisableRemote`
Then the Daemon refuses the request with Connect code `permission_denied`
When the local Developer calls `RemoteService.EnableRemote` over UDS
Then the Daemon starts the embedded `tsnet` node reusing `<home>/tailscale`, serves `RemoteHandler`, attaches the live endpoint reader, and returns `GetRemoteStatusResponse`
When the local Developer calls `RemoteService.DisableRemote` over UDS
Then the Daemon drains only the remote HTTP server and closes the `tsnet` listener without affecting local UDS or running Agents/Terminals
```

### Scenario 10: Dedicated TUI Remote Settings Pop-up controls remote access, pairing code, and devices
```gherkin
Given the local Developer is using `cajex tui` outside Typing mode
When the Developer presses `R` or picks "Remote access settings" from the Command Palette (`ctrl+k`)
Then the Remote Settings pop-up opens showing the Tailscale toggle switch and active paired devices
When the Developer presses `Space` or `Enter` on the toggle to turn remote access ON
Then the TUI calls `EnableRemote`, displays the sanitized Endpoint or Tailscale Login URL, and automatically generates a 6-digit `NNN-NNN` pairing code with a live countdown timer that regenerates on expiry or `g`/`r`
And the Developer can navigate paired devices with `j`/`k` or arrow keys, revoke the selected device with `d`/`x`, revoke all with `D`, and close with `Esc`
```
