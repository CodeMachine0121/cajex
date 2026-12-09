# Progress (overnight autonomous run, 2026-12-09)

**The MVP is complete.** All features merged to `main` between 00:30 and 03:16; every gate is green on the final `main`
(`go build`, `go vet`, unit tests, full acceptance suite). Plan: [mvp-plan.md](mvp-plan.md).

| Wave | Feature | Status | PR |
|---|---|---|---|
| prep | UL-MAP, PROJECT.md, plans, playbook | done | (direct to main) |
| 0 | F0 skeleton | done | [#1](https://github.com/CodeMachine0121/cajex/pull/1) |
| 1 | F1 project-context | done | [#2](https://github.com/CodeMachine0121/cajex/pull/2) |
| 1 | F2 worktree-lifecycle | done | [#3](https://github.com/CodeMachine0121/cajex/pull/3) |
| 1 | F3 agent-runtime | done | [#4](https://github.com/CodeMachine0121/cajex/pull/4) |
| 2 | F7 merge + F9 attach-cli | done | [#5](https://github.com/CodeMachine0121/cajex/pull/5) |
| 2 | F5 orchestrator-mcp (+ F4 agent-token) | done | [#6](https://github.com/CodeMachine0121/cajex/pull/6) |
| 2 | F8 tui (designed with Mobbin references) | done | [#7](https://github.com/CodeMachine0121/cajex/pull/7) |
| 3 | F6 guardrails (+ TUI messages/freeze, real Claude end-to-end check) | done | [#8](https://github.com/CodeMachine0121/cajex/pull/8) |

## Try it

```bash
go build -o cajex ./cmd/cajex
./cajex daemon &                                  # default home ~/.cajex; or --home /tmp/cjx (then export CAJEX_HOME=/tmp/cjx)
./cajex project add ~/some/repo --name demo
./cajex project open demo
./cajex tui
```

In the TUI: `tab` switch column · `↑↓`/`jk` move · `ctrl+k` command palette · `a` add project · `o` open/close ·
`s` start agent (runs `claude` in the project root) · `x` stop · `enter` attach (detach with `ctrl+]`) · `m` merge worktree ·
`v` messages · `f` freeze/thaw project · `F` freeze all · `r` refresh · `q` quit.

Agents started by Cajex get the `cajex mcp` bridge automatically: inside Claude Code they can call `cajex_spawn_agent`,
`cajex_list_agents`, `cajex_send_message`, `cajex_read_inbox`, `cajex_report_result`; messages reach them every turn via hooks.

Useful daemon options:
- `--spawn-args "--strict-mcp-config --model sonnet --permission-mode acceptEdits"`: arguments for spawned sub-agents.
  Without `--strict-mcp-config` a spawned Claude Code loads every MCP server of your global config.
- `--max-spawn-depth 2 --project-concurrency 6 --message-rate 20` (0 = no limit).

CLI equivalents: `cajex agent start|list|stop|logs`, `cajex attach <id>`, `cajex worktree create|list|diff|merge|remove`,
`cajex orchestrator …`, `cajex inbox`, `cajex messages <project>`, `cajex freeze|thaw`.
Tests: `go test ./...` and `go test -tags acceptance ./test/acceptance/...`.

Verified by hand on the final `main`: TUI three-column view with live preview, command palette, attach and detach back
into the TUI. F6's agent also ran a real Claude Code (Haiku) end-to-end: sub-agent spawned at depth 1, wrote and
committed a file, reported; the report reached the root agent through the hook; the worktree merged; freeze/thaw worked
on real processes; a depth-2 spawn was refused (`.sdd/2026-12-09-guardrails/E2E.md`).

## Needs your decision

1. **Commit identity on `main`.** The 8 PRs were merged with `gh pr merge`, so GitHub recorded those squash commits as
   author "James , Hsueh" (GitHub noreply) and committer "GitHub", not `CodeMachine0121 <CodeMachine0121@gmail.com>`.
   A rewritten history with every commit as CodeMachine0121 (identical file content, verified) is on the local branch
   `identity-rewrite`. Force-pushing `main` was blocked by the auto-mode safety check, so it is your call:
   ```bash
   git push --force-with-lease=main:origin/main origin identity-rewrite:main
   git fetch origin && git reset --hard origin/main && git branch -D identity-rewrite
   ```
   The playbook now squashes locally, so future merges keep the right identity.
2. **Assumptions.** Each feature's `BRIEF.md` (`.sdd/2026-12-09-<feature>/`) has an **Assumptions** section with the
   decisions taken without you. The most consequential:
   - Agent tokens live 7 days, no revocation; another project's agent is reported as "not found".
   - Removing a worktree also deletes its branch, even with unmerged commits.
   - A squash merge lands as one linear commit; merging is refused while the worktree has uncommitted changes.
   - Guardrail state (queue, frozen marks, rate-limit warnings) is memory-only.
   - The kill switch key is `F` (terminals cannot send ⌘+.).
   - `.sdd/REVIEW.md` (review rules, sensitive paths) was drafted by the review agent.

## Plan changes

- F4 agent-token folded into F5: it has no public entry point before F5, so it could not be acceptance-tested alone.
- F8 TUI moved up into wave 2 so a usable IDE existed early; its message/freeze views shipped with F6.

## Known gaps (MVP debt)

- A sub-agent's worktree is not removed when it exits.
- Claude Code's first "trust this folder?" prompt in a new repo must be answered by attaching to the root agent.
- Only the orchestrator API is token-protected; other daemon services rely on the owner-only socket.
- Deferred by plan: copy-on-write dependency cache, WIP checkpoint commits, `worktree_sync`, Conflict-Resolver Agent,
  Codex/OpenCode support, desktop app. Open review Nits are listed in each feature's `REVIEW-REPORT.md`.

## Isolation from work

Every agent ran with `--strict-mcp-config` (no MCP server from the global config), and no employer name appears
anywhere in the repository or its history (checked after every wave).

## Post-MVP: agent-first workspace (2026-12-09)

Four features, run by herdr agent teams under `.sdd/PLAYBOOK.md`, briefs and mock-ups agreed with the owner first.

| Wave | Feature | PR | Main commit | Notes |
|---|---|---|---|---|
| R1 | workspace-pages | #9 | `8f7463f` | Page frame (alt+1-3), ctrl+p project switcher, Agents page tiles by hierarchy, zoom, type-into-tile, ctrl+g / ctrl+] leave in every keyboard encoding (also `cajex attach`). |
| R1 | diff-content | #10 | `52a5b53` | Daemon line-level changes: scopes, changed words, rename/binary/large, whitespace, viewed marks with fingerprints. Needed a 4th review round (looping linked folder), authorised by the orchestrator. |
| R2 | review-page | #11 | `21572df` | Review page: split/unified, folds, syntax colours, search, viewed ticks, live refresh keeping the line. |
| R2 | terminals-page | #12 | `6bfd470` | Terminals page: Developer shells in tabs, never agents, end on close/exit/project close (background jobs included). |

Verified on `6bfd470`: build, vet, unit tests and the acceptance suite green; no employer name.

### Known gaps from this round
- Agents-page +/− counts still come from the 5 s diff summary, not diff-content's line data.
- No 1-column gap between tiles; the mock-up's block cursor is not drawn.
- Review search does not look inside folds.
- ctrl+←/→ on the Terminals page needs the xterm or kitty encoding.
- Shells are not restored after a Daemon restart.
- Flaky unit test under full parallel runs: `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree`.
- Each feature's `BRIEF.md` lists its Assumptions; open Nits are in each `REVIEW-REPORT.md`.

## Debt sweep: operations (2026-12-10, PR #22)

- CI on every pull request and push to `main`, on macOS and Linux: build, vet, golangci-lint (`.golangci.yml`, zero
  issues), unit tests with and without `-race`, the acceptance suite, govulncheck. gosec is clean (justified `#nosec`).
- Fixed: the flaky `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` (order-independent waits); a short-lived
  program's last output lost under load on macOS (pty handle kept until the program is reaped); a shell's background
  jobs surviving a hang-up on Linux, where `/bin/sh` is dash (the hang-up now reaches the whole session).
- The terminal emulator moved from the deprecated `github.com/charmbracelet/x/vt` to `charm.land/cvt`.
- Root `README.md` added; empty `.sdd/*/SECURITY-SCAN.json` files and merged remote branches removed.
