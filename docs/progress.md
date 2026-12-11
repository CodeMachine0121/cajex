# Progress

What has shipped, what was decided along the way, and what is scheduled next. Plan of record: [mvp-plan.md](mvp-plan.md);
technical decisions and spec amendments: [tech-stack.md](tech-stack.md).

**Status (2026-12-11):** MVP done; the agent-first workspace done; Cajex has been built with Cajex agents since PR #14.
Every merged change below is on `main`; CI (`.github/workflows/ci.yml`) checks every pull request on macOS and Linux.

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
| The Daemon runs in the background: `cajex daemon start` / `cajex daemon stop` (Developer only) replace the foreground `cajex daemon`; `cajex tui` starts it when none is running and leaves it running; output goes to the owner-only `<home>/daemon.log` (`.sdd/2026-12-11-daemon-background/`) | this change |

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
**Review** pages · `ctrl+p` projects · `ctrl+k` command palette · `?` all keys · `q` quit.
Agents page: arrows move · `s` start an agent · `enter` type into it (`ctrl+g` or `ctrl+]` to leave) · `z` zoom ·
`x` stop / close · `d` review its changes · `v` messages · `f` / `F` freeze one / all · `c` clear a rate-limit warning.
Terminals page: `ctrl+t` open, `ctrl+w` close, `ctrl+←/→` (or `alt+←/→`) switch tabs. Review page: `w` pick a worktree, `j/k`, `n/N`,
`]/[`, `v` viewed, `s` split / unified, `a/c/u` scope, `i` whitespace, `/` search. Drag with the mouse to copy text.

Agents started by Cajex load the `cajex mcp` Bridge: inside Claude Code they call `cajex_spawn_agent` (with
`workspace`, and for a new worktree `place` — e.g. `frontend` — and `branch`), `cajex_list_agents` (with each agent's
repository), `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result`. Unread messages are
shown at the start of a turn and before the agent stops; an agent that waits for a teammate polls `cajex inbox`.

Useful daemon options (each also has a `CAJEX_*` environment variable):
- `--spawn-program claude --spawn-args "--model sonnet --permission-mode acceptEdits"`: program and options of every
  spawned agent. Add `--strict-mcp-config` to keep spawned agents from loading the MCP servers of your global config.
- `--max-spawn-depth 2 --project-concurrency 6 --message-rate 20` (0 = no limit).
- `--spawn-models opus,sonnet`: models an agent may name for one Sub-agent (`model` on `cajex_spawn_agent`,
  `cajex orchestrator spawn --model`); default none, so every model choice is refused. A chosen model replaces the
  `--model` of `--spawn-args` for that Sub-agent; `cajex_list_agents` shows it.
- `--claude-folder-trust on|off` (default on): before Claude Code starts in a folder it has never trusted, the Daemon
  marks exactly that folder trusted in Claude Code's user config (`$CLAUDE_CONFIG_DIR/.claude.json`, else
  `~/.claude.json`), keeping the previous file as `.claude.json.cajex-backup`. Nothing else in the file changes.
- `--background-jobs on|off`, `--worktree-gc-interval 10m` (0 = off).
- `--worktree-home <folder>`: where new worktrees are kept, as `<project>/<repository place>/<branch>` (default
  `<home>/worktrees`). Worktrees made before keep their folder.

Developer commands (refused from inside an agent): `cajex agent start|list|stop|logs`, `cajex attach <id>`,
`cajex worktree create [--branch]|list|diff|merge|remove|changes|viewed`, `cajex project add|list|repos|open|close|remove`,
`cajex messages <project>`, `cajex freeze|thaw`. Agent commands (need the Agent Token): `cajex orchestrator
spawn|list|send|report`, `cajex inbox`.
Tests: `go test ./...` and `go test -tags acceptance ./test/acceptance/...`.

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
- Claude Code has no per-launch way to skip its folder trust question in an interactive session, so the Daemon edits
  Claude Code's user config for the exact launch folder only (backup kept, on by default, `--claude-folder-trust off`
  to stop it).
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

## Open follow-ups

Scheduled for agents; none is parked as debt. Product features not yet started (copy-on-write dependency cache, WIP
checkpoint commits, `worktree_sync`, Conflict-Resolver Agent, Codex / OpenCode support, desktop app) are roadmap, see
[mvp-plan.md](mvp-plan.md).

None: every follow-up found so far has shipped (TUI rows in #28, the rest in #29 and #30).

## Isolation from work

Spawned agents can run with `--strict-mcp-config` (no MCP server from the global config), and no employer name appears
anywhere in the repository or its history.
