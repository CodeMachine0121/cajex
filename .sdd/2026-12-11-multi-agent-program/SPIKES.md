# Multi Agent Program — Spikes (ARCH §9)

Run on 2026-12-11 by imple-agent, macOS (arm64). Every runtime spike ran with a throwaway `HOME` (and `JUNIE_HOME`,
`XDG_*`) under the session scratchpad, a throwaway `git init` project, and a stand-in stdio MCP server that records its
argv and environment. Nothing was signed in to. The owner's real `~/.claude*`, `~/.codex`, `~/.gemini`,
`~/.config/opencode` were not touched; Junie's first two `--version`/`--help` calls wrote log files into the real
`~/.junie/logs` before `JUNIE_HOME` was found — those four files were deleted again.

Legend: **verified** = observed at runtime; **source** = read in the program's own source or bundled docs, not run;
**unobserved** = could not be observed without signing in.

## 1. Antigravity (`agy`, installed build)

| Claim (ARCH §3.2 / §9.1) | Result | Evidence |
|---|---|---|
| `agy` respects `HOME` for its config | **verified** | `agy mcp add` in a temp `HOME` wrote `<HOME>/.gemini/config/mcp_config.json`; all state stayed under the temp `HOME`. |
| A stdio MCP server from the global `~/.gemini/config/mcp_config.json` gets the agent's environment (`CAJEX_AGENT_TOKEN`, `CAJEX_HOME`) | **verified** | `CAJEX_AGENT_TOKEN=tok-agy agy -i 'say hello'`: the stand-in server started (before sign-in) with `CAJEX_AGENT_TOKEN=tok-agy`, `PWD=<project>`. |
| Entry shape `{"mcpServers":{"cajex-orchestrator":{"command","args","env","disabled"}}}` | **verified** | Written by `agy mcp add` itself. |
| `trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json` marks a folder trusted | **source** | The CLI settings struct in the binary carries `json:"trustedWorkspaces,omitempty"` next to `useTerminalCursor`/`seasonalThemesOff`; the binary's only CLI settings file is `/.gemini/antigravity-cli/settings.json`; prompt strings "Trust this folder?" / "Yes, I trust this folder". |
| The trust question is suppressed for a listed folder | **unobserved** | The CLI shows its sign-in screen first; signing in is out of bounds. Residual risk: if it still asks, the Developer answers it (the PRD's "trust cannot be written" edge). |
| Global hooks file `~/.gemini/config/hooks.json`, named entry → events | **source** | Bundled `agy-customizations/docs/hooks.md`: hooks live in `hooks.json` in a customization root; `~/.gemini/config/` is the global root. |
| `PreInvocation` (stdin `invocationNum`, stdout `{"injectSteps":[{"systemMessage":{"systemMessage":…}}]}`), `Stop` (stdin `continuationActive`, stdout `{"decision":"continue","reason":…}`), camelCase, unknown keys make the output invalid | **source** | Same doc, "PreInvocation Contract" and "Stop Contract". Gate on `invocationNum == 0`; never continue when `continuationActive` is true (decided: yes, guard it, like Claude's `stop_hook_active`). |
| Hooks fire in an interactive session | **unobserved** | Needs sign-in. |
| Flags `--mode accept-edits|auto`, `--dangerously-skip-permissions`, `--settings <json>`, `--model`, `-i <prompt>` | **verified** | `agy --help`. `agy` parses with Go's `flag` package, so `-i=<task>` keeps a task that starts with `-` one value (`-i=-x hello` accepted; an unknown flag is refused). |

Decision: Antigravity ships as **fully supported** (Turn Reminders on): the parts that matter for joining a team
(Agent Tools via the token in the environment) are verified; trust suppression and hook firing rest on the vendor's
bundled docs and are named in the PR as unobserved.

## 2. Codex (not installed — source only)

Read in `openai/codex` at tag `rust-v0.177.0` (latest release, 2026-12-11).

| Claim (ARCH §3.2 / §9.2) | Result | Evidence |
|---|---|---|
| `-c key=value` overrides; value parsed as TOML, else a raw string | **source** | `utils/cli/src/config_override.rs` `parse_overrides`. |
| Dotted keys with quoted segments (`projects."/a/.b".trust_level`) | **fails** | `config/src/overrides.rs` `apply_toml_override` splits the key with `path.split('.')` and ignores quotes; a worktree path under `~/.cajex/` contains dots. **Workaround (no spec change):** `-c projects={"<folder>"={trust_level="trusted"}}` — the key has no dot and the value is an inline TOML table; the projects maps of all layers are merged before lookup (`config/src/project_trust.rs`). |
| Trust lookup for a linked worktree | **source** | `git-utils/src/trust.rs` resolves "the main repository's trust root"; cwd keys win over repo-root keys, so Cajex trusts the agent's own working folder (`-c projects={"<folder>"={trust_level="trusted"}}`). |
| `mcp_servers.<name>.command/args/env_vars` | **source** | `config/src/mcp_types.rs` `RawMcpServerConfig`: `env_vars` is a list of names passed through from the parent environment (token never on argv). Name `cajex-orchestrator` has no dot, so the dotted form is safe. |
| `hooks.UserPromptSubmit` / `hooks.Stop` = `[{hooks=[{type="command",command=…}]}]` | **source** | `protocol/src/hooks.rs` `HookEventsToml` / `MatcherGroup` / `HookHandlerConfig` (same shape as Claude Code). Plain stdout on `UserPromptSubmit` becomes additional context (`hooks/src/events/user_prompt_submit.rs`); `Stop` honours `{"decision":"block","reason"}` and carries `stop_hook_active` (`hooks/src/events/stop.rs`). |
| `--dangerously-bypass-hook-trust` | **source** | `utils/cli/src/shared_options.rs`; hooks from `-c` would otherwise wait for review. |
| `--no-daemon` needed so overrides reach the server | **not needed** | `tui/src/daemon_startup.rs` `config_exclusion`: any `-c` other than `features.*`/`tui.fullscreen_transcript`, and `--dangerously-bypass-hook-trust`, already exclude the shared daemon and start a private embedded server. |
| Levels: `-s read-only -a on-request`, `-s workspace-write -a on-request`, `--approve-for-me`, `--dangerously-bypass-approvals-and-sandbox`; model `-m` | **source** | `shared_options.rs`, `approval_mode_cli_arg.rs` (`on-request`, `never`), `sandbox_mode_cli_arg.rs`. `--approve-for-me` conflicts with `-s`, so it is passed alone. |

Decision: Codex ships as supported with Turn Reminders, **unverified at runtime** (not installed); the PR says so.

## 3. Junie 26.11.4 (installed)

| Claim (ARCH §3.2 / §9.3) | Result | Evidence |
|---|---|---|
| `--mcp-location=<folder>` loads `<folder>/mcp.json` `{mcpServers:{…,env:{…}}}` | **verified** | Junie log: `reloadConfigs: configs=[McpServerConfigId(name=cajex-orchestrator, sourcePath=<folder>/mcp.json)]`; the stand-in server started with `CAJEX_AGENT_TOKEN=tok-junie`, `CAJEX_HOME=/x` from the file's `env`. Loaded without an approval question (explicit locations are trusted by design, bundled `junie-cli-docs.md` "Project trust"). |
| `--trust-project` trusts the project for this run | **verified** | Without it the MCP server ran in `$TMPDIR/junie-untrusted-…` (untrusted project isolation); with it, in the project folder, and no marker was written under `<JUNIE_HOME>/trust`. Class `ProjectTrustService.resolveSessionTrusted`. |
| The interactive trust question is not shown with `--trust-project` | **source + unobserved** | Bundled docs: "pass `--trust-project` or set `JUNIE_TRUST_PROJECT=true` to trust the project directory for the current process"; the question itself sits behind sign-in/onboarding. Also: a linked git worktree of a trusted repository is trusted ("verified linked Git worktree"). |
| `JUNIE_HOME` moves Junie's own home (logs, settings, trust) | **verified** | With `JUNIE_HOME=<tmp>` logs went to `<tmp>/logs`; Junie ignores `HOME` for this (it is a JVM app). The acceptance harness must set `JUNIE_HOME`. The `junie` shim needs `JUNIE_DATA` or the real `HOME` to find its versions — irrelevant for stand-ins. |
| Levels: default (in-project edits without asking, asks before commands) and `--brave` | **source** | `--help`: "Turns on Brave Mode (interactive only)". |
| `--model=`, `--prompt=<task>` (interactive, prompt submitted) | **verified** (flags) | `--help`. |

## 4. OpenCode 2.3.2 (installed as an app; only a shell alias on `PATH`)

| Claim (ARCH §3.2 / §9.4) | Result | Evidence |
|---|---|---|
| `--prompt <task>` submits the task in the TUI (Cajex sends `--prompt=<task>`) | **verified** | `opencode --standalone --prompt 'say hello'` started a session that answered "Hello! … ready to help" on the built-in free model (no account); `--prompt=-x reply with the word pong` shows the whole text as the prompt. |
| `--standalone` runs a private server, so env/config are per process | **verified** | `--help`: "Run with a private server instead of the background service"; the run read `OPENCODE_CONFIG` from its own environment. |
| `OPENCODE_CONFIG=<file>` with an MCP server, environment inherited | **verified** | Stand-in server started with `CAJEX_AGENT_TOKEN` from OpenCode's environment. **Shape correction (no spec change):** the key is `mcp.<name>` = `{"type":"local","command":[…],"environment":{…}}`, not `mcp.servers.<name>`. |
| `model` key in the same file | **verified** | `"model":"opencode/hy4-flash-free"` → footer "Hy4". |
| Permission rules `{"*":"ask","edit":"allow"}` | **verified** | The write tool created a file without asking; the bash tool stopped at "Permission required … Allow once / Reject". |
| `--auto` = approve everything | **source** | `--help`: "Auto-approve permissions that are not explicitly denied". |
| Never asks about folder trust | **verified** | No trust question in any run. |

## Outcome

No spike forces a PRD/ARCH change. Implementation details recorded above (Codex projects override form, OpenCode
`mcp` shape, Antigravity Stop guard, `JUNIE_HOME` in the harness) are applied in code. Unobserved items are listed in
the PR: Codex as a whole (not installed), Antigravity trust suppression and hook firing, Junie's trust question screen.

Owner decision (2026-12-11): the final check with the real programs covers Antigravity, OpenCode and Junie (a manual
smoke test by the lead before the pull request). Codex is not checked: it ships with its mapping marked **not verified
at runtime**, here and in the pull-request notes. The acceptance suite stays stand-in based (ARCH §7).
