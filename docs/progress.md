# Progress

What has shipped, what was decided along the way, and what is scheduled next. Plan of record: [mvp-plan.md](mvp-plan.md);
technical decisions and spec amendments: [tech-stack.md](tech-stack.md).

**Status (2026-12-25):** MVP done; the agent-first workspace done; Cajex has been built with Cajex agents since PR #14.
**v1.7.0 released (2026-12-25).**
Every merged change below is on `main`; CI (`.github/workflows/ci.yml`) checks every pull request on Linux; macOS is checked locally before shipping.

## Releases

| Version | Date | Commit | Notes |
|---|---|---|---|
| [v1.7.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.7.0) | 2026-12-25 | after #52 | Minor release: the Agent Switcher (`alt+0`), tiles of stopped agents close by themselves, a worktree removal is asked at once, clearer names of flags and fields (the old ones keep working); renames stored columns, see [Going back](cli.md#going-back-to-v160-or-earlier) |
| [v1.6.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.6.0) | 2026-12-24 | after #48 | Minor release: Agent Wake (an idle agent starts working by itself when something arrives for it), requests, replies and notes between agents |
| [v1.5.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.5.0) | 2026-12-23 | after #47 | Minor release: agent team tools (fifteen MCP tools, reported models and allowance, quiet notices; any model may be named while no Allowed Models are set) and the Developer's approval of every worktree removal an agent asks for |
| [v1.4.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.4.0) | 2026-12-22 | `03d23d0` (after #45) | Minor release: the Terminals page splits, renames and is driven like the Agents page |
| [v1.3.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.3.0) | 2026-12-14 | `63ba67f` (after #44) | Minor release: flat Boards (no Main Board; a Project may have no Board; `cajex agent start` requires `--board`; agents left on Main are no longer shown or resumed), default Concurrency Cap 24 (was 6), and the Command Palette keeps its highlight across window refreshes |
| [v1.2.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.2.0) | 2026-12-14 | `825ea6d` (after #42) | Minor release: Boards (named groups of agents, one Agents Page tab per Board, `board` on `cajex_spawn_agent`, `cajex board list|open|close`), resuming a project's agents after a restart, hook-reported program sessions, Junie session resume, and deleting projects from the TUI. `go install github.com/CodeMachine0121/cajex/cmd/cajex@v1.2.0` checked from a clean GOPATH; `cajex version` prints `cajex v1.2.0` |
| [v1.1.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.1.0) | 2026-12-12 | `fcff833` (after #38) | Minor release: embedded Tailscale (`tsnet`) remote listener with strict default-deny allow-list, 6-digit one-time pairing codes, hashed rotating device tokens, dynamic TUI Remote Settings pop-up (`R` / Command Palette) with live toggle, paired-device revocation, mouse drag-selection (`c` to copy URL), and scannable pairing QR code |
| [v1.0.1](https://github.com/CodeMachine0121/cajex/releases/tag/v1.0.1) | 2026-12-11 | `f08ac6d` (after #36) | Patch release: IME cursor positioning for terminals that hide their hardware cursor (Junie) while keeping DECTCEM hidden, and preserving the Program Picker's preferred permission level (`auto`) when moving past OpenCode/Junie to Antigravity |
| [v1.0.0](https://github.com/CodeMachine0121/cajex/releases/tag/v1.0.0) | 2026-12-11 | `eca4c4b` (after #34) | First release: five Agent Programs, projects and worktrees, agent teams, TUI, guardrails and kill switch, background daemon. `go install github.com/CodeMachine0121/cajex/cmd/cajex@v1.0.0` checked from a clean GOPATH; `cajex version` prints `cajex v1.0.0`. Breaking for pre-release builds: the `--spawn-*` and `--claude-folder-trust` flags are replaced (see [agent-programs.md](agent-programs.md)) |

## Shipped

### MVP (2026-12-09, overnight autonomous run)

| Wave | Feature | PR |
|---|---|---|
| prep | UL-MAP, PROJECT.md, plans, playbook | (direct to main) |
| 0 | F0 skeleton: daemon, health, store, acceptance harness | [#1](https://github.com/CodeMachine0121/cajex/pull/1) |
| 1 | F1 project-context | [#2](https://github.com/CodeMachine0121/cajex/pull/2) |
| 1 | F2 worktree-lifecycle | [#3](https://github.com/CodeMachine0121/cajex/pull/3) |
| 1 | F3 agent-runtime | [#4](https://github.com/CodeMachine0121/cajex/pull/4) |
| 2 | F7 merge + F9 attach-cli | [#5](https://github.com/CodeMachine0121/cajex/pull/5) |
| 2 | F5 orchestrator-mcp (+ F4 agent-token) | [#6](https://github.com/CodeMachine0121/cajex/pull/6) |
| 2 | F8 tui (three-column window, replaced by #9) | [#7](https://github.com/CodeMachine0121/cajex/pull/7) |
| 3 | F6 guardrails (+ messages / freeze views, real Claude end-to-end check) | [#8](https://github.com/CodeMachine0121/cajex/pull/8) |

### Agent-first workspace (2026-12-09)

Briefs and mock-ups agreed with the owner first (`.sdd/2026-12-09-{workspace-pages,diff-content,terminals-page,review-page}/`).

| Round | Change | PR |
|---|---|---|
| R1 | Page frame (alt+1-3), Project Switcher (ctrl+p), Agents page of live tiles by hierarchy, zoom, type into a tile, ctrl+g / ctrl+] leave in every keyboard encoding | [#9](https://github.com/CodeMachine0121/cajex/pull/9) |
| R1 | Daemon line-level Changes: ranges, Changed Words, rename / binary / large files, whitespace, Viewed Marks with fingerprints | [#10](https://github.com/CodeMachine0121/cajex/pull/10) |
| R2 | Review page: split / unified, folds, syntax colours, search, viewed ticks, live refresh keeping the line | [#11](https://github.com/CodeMachine0121/cajex/pull/11) |
| R2 | Terminals page: the Developer's shells in tabs, never agents, ended with their tab, Project or Daemon | [#12](https://github.com/CodeMachine0121/cajex/pull/12) |

### Since then (built by Cajex agents)

| Change | PR |
|---|---|
| Typing feels like a real terminal: the text cursor is shown where the agent left it, Option+1-3 and page-tab clicks switch pages on macOS, Claude Code started without prompt suggestions | [#13](https://github.com/CodeMachine0121/cajex/pull/13) |
| Shift+Enter breaks the line in an agent's prompt; Enter works with Caps Lock on | [#14](https://github.com/CodeMachine0121/cajex/pull/14) |
| An agent's window title no longer lands on its screen | [#15](https://github.com/CodeMachine0121/cajex/pull/15) |
| Mouse wheel scrolls agent and shell screens through their scrollback, and the Review page | [#16](https://github.com/CodeMachine0121/cajex/pull/16) |
| The spawner chooses the Agent Workspace: `new_worktree` (default), `shared_worktree`, `project_folder`; "1 agent = 1 worktree" dropped | [#17](https://github.com/CodeMachine0121/cajex/pull/17) |
| A worktree stays usable after its Base Branch is deleted (fallback up the lineage to the Default Branch) | [#18](https://github.com/CodeMachine0121/cajex/pull/18) |
| Select text with the mouse in tiles, shells and the Review page; copied on release (OSC 52) | [#19](https://github.com/CodeMachine0121/cajex/pull/19) |
| Spawned agents get their task after `--`; terminal sequences stripped from TUI status lines and the CLI conflict list | [#20](https://github.com/CodeMachine0121/cajex/pull/20) |
| Agents are not the Developer: Caller decided per request, agents limited to the agent tools and the Health Check, an Agent Token dies with its agent | [#21](https://github.com/CodeMachine0121/cajex/pull/21) |
| Agents manage their own Agent Subtree: stop, watch and type into their Sub-agents, merge, remove and review the worktrees cut for them; a foreground Daemon stops on Ctrl-C again | [#25](https://github.com/CodeMachine0121/cajex/pull/25) |
| Technical-debt sweep: CI on macOS and Linux (build, vet, `golangci-lint` at zero, tests with and without `-race`, acceptance, govulncheck); flaky queue and race-prone tests fixed; a short program's last output no longer lost on macOS; a shell's background jobs end with it on Linux (dash); terminal emulator moved to `charm.land/cvt`; root README; empty scan files and merged branches removed | [#22](https://github.com/CodeMachine0121/cajex/pull/22) |
| A long-running Daemon stays bounded: ended-agent output capped at 20, no worktree removed under a working agent, clean-up keeps unmerged work and frees merged branches, cheap repeated change looks | [#23](https://github.com/CodeMachine0121/cajex/pull/23) |
| The window split into packages (`tui/agents`, `terminals`, `review`, `workspace`, `screen`, `canvas`, `page`, `client`); merging from the window goes over Connect; typed and pasted input is never dropped silently | [#24](https://github.com/CodeMachine0121/cajex/pull/24) |
| Docs match the code: progress, PROJECT, UL-MAP confirmed, REVIEW sensitive paths, rules without other domains' examples, playbook for Cajex agent teams with process tiers | [#26](https://github.com/CodeMachine0121/cajex/pull/26) |
| Backend debt sweep: worktree interfaces split, stale agent links and branches reclaimed, git revisions after `--end-of-options`, per-hook stop budgets | [#27](https://github.com/CodeMachine0121/cajex/pull/27) |
| TUI follow-ups: `tui/window` rename, "N live", tile counts from the worktree's Changes, search inside folds, Terminal tabs switch in every key encoding, gap between tiles | [#28](https://github.com/CodeMachine0121/cajex/pull/28) |
| Terminals come back when their Project is next opened after a Daemon restart; a Sub-agent may run on a model the Developer allows (`--spawn-models`), so reviews run on another model; Claude Code no longer stops at the folder trust question (`--claude-folder-trust`) | [#29](https://github.com/CodeMachine0121/cajex/pull/29) |
| Folder Projects: any folder is a Project and its repositories are found by themselves; agents of a back end and a front end in one folder work together; a worktree is cut at a place on a branch (started, taken over, or followed from the remote), kept under the Worktree Home outside the repositories; only branches Cajex started are deleted; the window names each agent's repository and groups worktrees and Terminal places by repository (`.sdd/2026-12-10-folder-project/`). Also: when a Terminal's shell ends, whatever its session still holds is hung up, and on macOS the hang-up reaches a session's jobs at all (its session lookup found nothing before) | [#30](https://github.com/CodeMachine0121/cajex/pull/30) |
| The Daemon runs in the background: `cajex daemon start` / `cajex daemon stop` (Developer only) replace the foreground `cajex daemon`; `cajex tui` starts it when none is running and leaves it running; output goes to the owner-only `<home>/daemon.log` (`.sdd/2026-12-11-daemon-background/`) | [#31](https://github.com/CodeMachine0121/cajex/pull/31) |
| Five Agent Programs — Claude Code, Codex, OpenCode, Junie, Antigravity — are full team members: each gets the agent tools, folder trust where it asks and, for Claude Code, Codex and Antigravity, Turn Reminders (OpenCode and Junie join degraded, marked `no turn reminder`). A spawner chooses its Sub-agent's program, model (per-program Allowed Models) and Permission Level (never above the Highest Permission Level nor its own); the Developer picks a Root Agent's program and level in a TUI picker of installed programs. Only supported programs run as agents; earlier agents on other programs stay as history (`.sdd/2026-12-11-multi-agent-program/`). **Breaking:** `--spawn-program`, `--spawn-args`, `--spawn-models`, `--claude-folder-trust` and their variables are replaced by `--default-program`, `--program-path`, `--program-args`, `--program-models`, `--highest-permission-level`, `--folder-trust` | [#32](https://github.com/CodeMachine0121/cajex/pull/32) |
| `cajex agent list` takes a project id or name and refuses an unknown project as "project not found"; the README rewritten for users, details moved into `docs/` | [#33](https://github.com/CodeMachine0121/cajex/pull/33) |
| `cajex version` reports the module version of a `go install …@<version>` binary (v1.0.0), a pseudo-version for a build from a clone, `dev` without build information; a version stamped with `-ldflags "-X main.version=…"` still wins. Proto comments brought in line with #31–#33 | [#34](https://github.com/CodeMachine0121/cajex/pull/34) |
| TUI fixes: IME cursor positioning for hidden-cursor terminals (Junie) without double cursor; Program Picker keeps preferred permission level (`auto`) across programs without `auto` | [#36](https://github.com/CodeMachine0121/cajex/pull/36) |
| Tailscale remote access MVP: embedded `tsnet` remote listener with owner-only state directory and strict default-deny RPC allow-list, one-time 6-digit pairing codes (`NNN-NNN`), SHA-256 hashed rotating device tokens, `cajex remote` CLI sub-commands, and dynamic TUI Remote Settings pop-up (`R` / Command Palette) for live toggle, pairing countdown, and paired-device revocation (`.sdd/2026-12-12-tailscale-remote-mvp/`) | [#37](https://github.com/CodeMachine0121/cajex/pull/37) |
| Remote Settings TUI UX: mouse drag-selection with OSC 52 clipboard copy, `c` shortcut to copy active Endpoint / Login URL, and compact high-contrast Unicode half-block QR code (`cajex://pair?...`) with short-viewport fallback | [#38](https://github.com/CodeMachine0121/cajex/pull/38) |
| Agent Session Resume: each agent records its Agent Program's conversation (Claude Code `--session-id`, OpenCode `--session ses_…`, Antigravity found in its own conversation list); after a Daemon stop or a restart, formerly active agents of those programs are resumable and the Developer resumes a whole Project at once (`cajex project resume <project>`, `ctrl+r` in the Project Switcher, or the offer when such a Project is opened), parents before Sub-agents, queueing beyond the Concurrency Cap, skipping and reporting the rest; agents waiting in the Spawn Queue wait again in their order. Delete a Project from the TUI (`ctrl+d`, type its name): refused while it has active agents, an open Project is closed first, its agents, messages and agent-worktree links are forgotten, folder and worktrees untouched; `cajex project remove` follows the same rules (`.sdd/2026-12-13-agent-session-resume/`) | [#39](https://github.com/CodeMachine0121/cajex/pull/39) |
| Hook-reported Program Sessions: each agent's program reports its current conversation from inside the agent through `cajex agent report-session --hook <program>` with the agent's own token, only from the agent's own program process; the newest report wins. Resuming a Claude Code agent after `/clear` continues the new conversation; Antigravity no longer guesses from its conversation list; Codex is Resumable (`.sdd/2026-12-13-hook-reported-sessions/`) | [#40](https://github.com/CodeMachine0121/cajex/pull/40) |
| Junie session resume: a `SessionStart` hook in a per-agent `junie-config.json` (`--config-location`, top-level session only) reports Junie's session and a resume is `--session-id=<id> --resume`, so every supported Agent Program is resumable. Checked end to end on Junie 26.12.1 | [#41](https://github.com/CodeMachine0121/cajex/pull/41) |
| Boards: a Board is a named group of a Project's agents (flat since the follow-up below: no Main Board); `board` on `cajex_spawn_agent` opens or joins one and teammates inherit their spawner's Board; the Agents Page shows one tab per Board (live count, warning, ✓; `[` / `]`, click, `ctrl+k`); closing a Board confirms and stops its agents, by the Developer or by an agent whose Agent Subtree holds every agent on it; `cajex board list|open|close`, `cajex agent start --board`; PLAYBOOK steps 2 and 8 use Boards (`.sdd/2026-12-14-boards/`) | [#42](https://github.com/CodeMachine0121/cajex/pull/42) |
| Flat Boards, palette highlight, larger Concurrency Cap: no Main Board — a Project starts with no Board, any Board can be closed, a Root Agent must name one (`s` uses the Board shown, `cajex agent start --board` is required), agents of the former Main are shown on no tab and never resumed, an empty Project shows "No boards"; the Command Palette keeps its highlighted action across refreshes; the default Concurrency Cap is 24 (`.sdd/2026-12-14-boards/` Amendments) | branch `fix/palette-selection-and-concurrency-default` |
| Agent team tools: ten more agent tools (fifteen in all) to choose a program by its reported models and allowance, look at, stop and type to teammates, review, merge and remove worktrees, and list and close Boards; a quiet notice when a Sub-agent stands still or ends without a report (`--quiet-time`, default `2m`); any model may be named unless `--program-models` limits it; files an agent viewed show its name on the Review page; `cajex orchestrator programs\|look\|type`, `cajex agent stop --with-team` (`.sdd/2026-12-23-agent-team-tools/`) | branch `feat/agent-team-tools` |
| Worktree removal approval: an agent may ask to remove any idle worktree of its Project, also when that loses work; the window asks the Developer (`y` approve, `n` refuse, `esc` not now), who sees what is lost; unanswered after 5 minutes nothing is removed | [#47](https://github.com/CodeMachine0121/cajex/pull/47) |
| Agent Wake: an idle Claude Code, Antigravity, Codex or OpenCode agent is woken by a request, a reply to its request, a result report or a quiet notice, never while it works or waits for a permission; three failed tries tell its Parent Agent once. Messages are requests, replies or notes. Codex agents run on an app-server of their own, not yet tried with a real Codex. An agent that cannot be woken shows as `cannot be woken`. OpenCode agents get Turn Reminders and their Session Reports work again on OpenCode 2. On by default (`--agent-wake`, `--wake-wait`; `.sdd/2026-12-24-agent-wake/`) | [#48](https://github.com/CodeMachine0121/cajex/pull/48) |
| Conventional code: one name for one thing in the whole code base, functions of at most five steps, no private function with one use (`go run ./tools/singleuse` in CI, agreed exceptions in `tools/singleuse/exceptions.go`); the problems found on the way are fixed; flags, environment variables, stored columns and fields got full names while the old ones keep working ([Old names](cli.md#old-names); `.sdd/2026-12-24-conventional-code/`) | [#49](https://github.com/CodeMachine0121/cajex/pull/49) |
| A worktree removal an agent asks for is shown at once, also while the Developer types; no word typed on answers it | [#50](https://github.com/CodeMachine0121/cajex/pull/50) |
| Faster checks: `tools/testshards` spreads the slow test packages over several processes, on one Mac or on several machines of CI | [#51](https://github.com/CodeMachine0121/cajex/pull/51) |
| Agent Switcher: `alt+0` lists the agents of every Board as a tree of who started whom, finds one by its name or its Board and gives it the focused tile; it replaces the strip below the tiles and `tab`. The tile of an agent that somebody other than the Developer stopped closes by itself. The focused agent keeps a tile whatever others do; when its tile closes without a key of the Developer, no key counts until none was pressed for a second (`.sdd/2026-12-24-agent-switcher/`) | [#52](https://github.com/CodeMachine0121/cajex/pull/52) |

## Try it

```bash
go build -o cajex ./cmd/cajex
./cajex daemon start                              # background; default home ~/.cajex; or --home /tmp/cjx (then export CAJEX_HOME=/tmp/cjx)
./cajex project add ~/workspace --name demo       # any folder: a repository, or a folder holding several
./cajex project repos demo                        # the repositories found inside it
./cajex project open demo
./cajex tui                                       # starts the daemon itself when none is running
./cajex daemon stop                               # stops agents and terminals, then the daemon
```

In the Terminal UI: `alt+1-3` (`opt+1-3` on macOS, or click a tab) switch between the **Agents**, **Terminals** and
**Review** pages · `alt+0` (`opt+0`) goes to an agent · `ctrl+p` projects · `ctrl+k` command palette · `?` all keys · `q` quit.
Agents page: arrows move · `[` / `]` switch Board tabs (or click a tab; `ctrl+k` opens, closes or jumps to a Board) · `s` start an agent on the shown Board · `enter` type into it (`ctrl+g` or `ctrl+]` to leave) · `z` zoom ·
`x` stop / close · `d` review its changes · `v` messages (`enter` jumps to an agent's Board) · `f` / `F` freeze one / all · `c` clear a rate-limit warning.
Terminals page: `enter` type, `[` / `]` switch tabs (or click a tab), `v` / `s` split, `hjkl` / arrows move the focus,
`n` rename, `ctrl+t` open, `ctrl+w` close the tab. Review page: `w` pick a worktree, `j/k`, `n/N`,
`]/[`, `v` viewed, `s` split / unified, `a/c/u` range, `i` whitespace, `/` search. Drag with the mouse to copy text.

Agents started by Cajex load the `cajex mcp` Bridge: whatever Agent Program they run they call `cajex_spawn_agent`
(with `workspace`, `board` — opened when missing, omitted joins your own Board — for a new worktree `place` — e.g. `frontend` — and `branch`, and `program`, `model`,
`permission_level`), `cajex_list_agents` (with each agent's board, repository, program, model, level and whether it gets Turn
Reminders), `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result`, and the tools to watch, stop, review and merge their
team ([all fifteen](agent-programs.md#agent-tools)). Unread messages are shown at the start of
a turn and before the agent stops, and an idle agent is woken by what it has to act on (Claude Code, Codex, OpenCode,
Antigravity; [details](agent-programs.md#waking-idle-agents)). Junie agents see messages when they read their Inbox; one
that waits for a teammate polls `cajex inbox`.

Useful daemon options (each also has a `CAJEX_*` environment variable):
- `--default-program claude-code` (or `codex`, `opencode`, `junie`, `antigravity`): the program a Sub-agent runs when
  its spawner names none. `--program-path opencode=/Applications/OpenCode.app/Contents/Resources/opencode-cli` points
  to a program that is not on `PATH` (a shell alias does not count). `--program-arguments claude-code="--strict-mcp-config"`
  gives one program extra options (`--strict-mcp-config` keeps Claude Code agents from loading your global MCP servers).
- `--max-spawn-depth 2 --project-concurrency 24 --message-rate 20` (0 = no limit).
- `--program-models claude-code=opus,sonnet` (repeatable, per program): models an agent may name for one Sub-agent on
  that program (`model` on `cajex_spawn_agent`, `cajex orchestrator spawn --model`); default none, so any model
  may be named. A chosen model replaces the model the program's options name; `cajex_list_agents` shows it.
- `--highest-permission-level auto` (default): the most a spawner may give a Sub-agent (`ask_every_time` <
  `approve_edits` < `auto` < `approve_everything`); a spawner never gives more than its own level either.
- `--folder-trust on|off` (default on): before an agent starts in a folder, the Daemon marks it trusted for every
  program that asks — Claude Code (`.claude.json`, backup `.claude.json.cajex-backup`), Codex (`-c projects=…` for
  that run only), Junie (`--trust-project`), Antigravity (`trustedWorkspaces` in `~/.gemini/antigravity-cli/settings.json`,
  backup kept). Nothing else changes.
- `--agent-wake on` (`off`: nobody is woken) and `--wake-wait 30s`: how long a woken agent may take to begin its turn.
- `--quiet-time 2m` (0 = off): how long a Sub-agent stands still before its parent agent gets a quiet notice.
- `--background-jobs on|off`, `--worktree-cleanup-interval 10m` (0 = off).
- `--worktree-home <folder>`: where new worktrees are kept, as `<project>/<repository place>/<branch>` (default
  `<home>/worktrees`). Worktrees made before keep their folder.

Developer commands (refused from inside an agent): `cajex agent start|list|stop|logs`, `cajex attach <id>`,
`cajex worktree create [--branch]|list|diff|merge|remove|changes|viewed`, `cajex project add|list|repos|open|close|remove`,
`cajex messages <project>`, `cajex freeze|thaw`. Agent commands (need the Agent Token): `cajex orchestrator
spawn|list|programs|look|type|send|report`, `cajex inbox`.
Tests: `go test ./...` and `go run ./tools/testshards -tags acceptance ./test/acceptance`.

## Decisions taken without the owner

Each feature's `BRIEF.md` has an **Assumptions** section. The most consequential, as they stand now:

- Agent Tokens: 7-day outer limit, dead as soon as their agent exits (#21); another project's agent reads as "not found".
- Agents cannot do Developer actions (#21), except on their own Agent Subtree (#25): an agent may stop the agents it
  spawned and merge or remove the worktrees cut for them; projects, freeze / thaw and Terminals stay the Developer's.
- Removing a worktree also deletes its branch, even with unmerged commits, but only a branch Cajex started; a branch
  that was taken over is never deleted. A worktree an agent still works in cannot be removed, even forced (#23).
  Clean-up deletes a vanished worktree's started branch only when its work is on the Base Branch.
- Folder Projects (`.sdd/2026-12-10-folder-project/BRIEF.md`, Assumptions): repositories are searched on demand with
  no cache; dependency folders skipped by name (`node_modules`, `vendor`, …); a branch Cajex makes up stays
  `cajex/<owner>`; a record made before branch origins were kept counts as started; the window refreshes the
  repository list every 30 s; a Terminal can open in a repository's own folder. Clean-up's reclaim of `cajex/`
  branches no worktree owns (#27) is dropped, so a taken-over branch is never deleted whatever its name.
- A squash merge lands as one linear commit; merging is refused while the worktree has uncommitted changes.
- Guardrail state (queue, frozen marks, rate-limit warnings) is memory-only. The kill switch key is `F` (terminals
  cannot send ⌘+.).
- Commit identity: the history of `main` is not rewritten. PRs #1–#8 and #14–#19 were merged with `gh pr merge` and
  carry GitHub's committer; merges #20–#29 were squashed locally into one commit (with a body since #22). From
  the folder projects change (#30) on, nothing is squashed: `main` is fast-forwarded to the branch with every
  commit kept (`.sdd/PLAYBOOK.md` step 7). The local `identity-rewrite` branch was deleted (#22).
- Terminals come back only when their Project is next opened (Projects stay closed after a restart), and only those
  still open when the Daemon stopped or crashed; a closed tab, a shell that exited by itself or a closed Project is
  not restored (`.sdd/2026-12-10-followup-core/`).
- Claude Code and Antigravity have no per-launch way to skip their folder trust question in an interactive session,
  so the Daemon edits their user settings for the exact launch folder only (backup kept, on by default,
  `--folder-trust off` to stop it). Antigravity also reads its MCP servers and hooks only from `~/.gemini/config/`,
  so one entry named for Cajex is kept there; without an Agent Token it does nothing.
- Codex is supported from its documentation and source only (not installed on the owner's machine); Antigravity's
  trust suppression and hook firing were not observed without signing in (`.sdd/2026-12-11-multi-agent-program/SPIKES.md`).
- Codex agents are started with `--dangerously-bypass-hook-trust` so that the Turn Reminder hooks given with `-c` run
  without Codex's hook review; it also lets hooks from your own Codex configuration run unreviewed in agent sessions.
- The Developer's extra options cannot loosen an agent's level for the flags Cajex knows: Claude Code
  `--permission-mode`, `--dangerously-skip-permissions`, `--allowedTools`, `--settings`; Codex `-s`, `-a`, `--yolo`,
  `--full-auto`, `--approve-for-me`, `--profile` and `-c approval_policy|sandbox_mode|sandbox_workspace_write|profile…`;
  OpenCode `--auto` (one dash or two); Junie `--brave`; Antigravity `--mode`, `--settings`,
  `--dangerously-skip-permissions` (one dash or two); a bare `--` ends the options. Settings a program reads from its
  own files (a Developer's `~/.codex/config.toml` default policy, OpenCode or Junie permission settings) are not
  overridden beyond what the level's own flags set.
- Global settings files Cajex edits (Claude Code, Antigravity) keep your content from before Cajex's first change as
  `*.cajex-backup`; later changes never replace that backup.
- Junie gets no Turn Reminders yet and is not woken (its hooks now work, see Open follow-ups): its agents are marked `no turn reminder` and see messages when they read their Inbox.
- Every supported Agent Program is Resumable (owner's rule, 2026-12-13). Junie reports its session through a
  `SessionStart` hook limited to its top-level session (`"when": {"scope": "top_level"}`), so a sub-agent Junie starts
  inside the agent never replaces the agent's own conversation; a resume is `--session-id=<id> --resume`.
- Vocabulary and review policy are owned by the agents (`.sdd/UL-MAP.md`, `.sdd/REVIEW.md`).

## Plan changes

- F4 agent-token folded into F5: it had no public entry point before F5, so it could not be acceptance-tested alone.
- F8 TUI moved up into wave 2 so a usable IDE existed early; its message / freeze views shipped with F6; the whole
  window was rebuilt as pages in #9 after the owner rejected the three-column layout.
- "1 agent = 1 worktree" dropped in #17 (spec amendment 5 in [tech-stack.md](tech-stack.md)).
- Small fixes no longer open a feature folder: process tiers in `CLAUDE.md` (Tier 1 one agent, Tier 2 full SDD).
- Backend debt sweep (#27, `.sdd/2026-12-10-debt-backend/`): `IWorktreeManager` split into `IWorktreeProvisioner` +
  `IWorktreeChangeCounter`; agent → worktree links deleted when their worktree is gone; branches left by older
  clean-ups reclaimed; git revisions after `--end-of-options`; per-hook Daemon stop budgets; agent records written
  outside the lock; oversized files split by responsibility.
- Hook-reported Program Sessions (`.sdd/2026-12-13-hook-reported-sessions/`): each agent's program reports its
  current conversation from inside the agent (Claude Code and Codex `SessionStart`, Antigravity `SessionStart` and
  turn-start `PreInvocation`, an OpenCode plugin, and since then Junie `SessionStart`) through `cajex agent report-session --hook <program>` with the
  agent's own token; the newest report wins, only from the agent's own program process. Fixes resuming a Claude Code
  agent into its conversation from before `/clear`; Antigravity's conversation-list discovery is gone (agents sharing
  a folder are resumable); Codex is Resumable (`codex resume … <id>`), then Junie (`--session-id=<id> --resume`).

## Open follow-ups

Scheduled for agents; none is parked as debt. Product features not yet started (copy-on-write dependency cache, WIP
checkpoint commits, `worktree_sync`, Conflict-Resolver Agent, Codex / OpenCode support, desktop app) are roadmap, see
[mvp-plan.md](mvp-plan.md).

- Try waking a real Codex agent: that `codex queue` starts a turn in an idle session and fires `UserPromptSubmit`, that the
  screen shows it, and that `-c` settings and hook trust reach `codex app-server`. Then set `Tried` in its capability row.
- A rule for agent names: a name stays on one line in a message's heading, but it may hold text that looks like the rest of
  the heading ("lead (id) at ..."); the real id still follows it. `SpawnPlanDomain` (`internal/orchestrator/spawn_domain.go`)
  and `cajex agent start` take any name today.
- Freezing OpenCode 2.x stops only the program Cajex started: its second process is not stopped, so a frozen OpenCode agent
  goes on with its work (`internal/agent/freeze_usecase.go`). Nothing is handed out or woken while a Project is frozen.
- A hand-out OpenCode refuses at the beginning of a long run counts as a failed try, so the Parent Agent may be told
  "cannot be woken" about an agent that works (`HandOut` in `internal/orchestrator/agent_wake_usecase.go`).
- The two seconds a wake waits for a waiting command do not look again at whether the agent is idle: a prompt typed in them
  leaves the agent without a waiting command until its next turn
  (`internal/infrastructure/agentwake/waitingline/waiting_line_wake_proxy.go`).
- Turn Reminders and waking for Junie: Junie 26.12.1 runs `UserPromptSubmit` and `Stop` hooks from the same `--config-location`
  file (checked on a real installation), so `cajex inbox --hook junie` could join `junie-config.json`
  (`internal/infrastructure/agentprogram/junie/`) and Junie agents stop being Degraded Agents. Needs the Stop hook's
  answer format checked against Junie and a `junie` row in `cmd/cajex/inbox.go`.
- Resume a single agent: a filter on `AgentUseCase.ResumeProject` (`internal/agent/resume_usecase.go`) plus an
  Agents Page key.
- Optional automatic resume when a Project opens: a setting that calls `ResumeProject` from `AgentUseCase.ProjectOpened`.

## Isolation from work

Spawned agents can run with `--strict-mcp-config` (no MCP server from the global config), and no employer name appears
anywhere in the repository or its history.
