# Progress (overnight autonomous run, 2026-12-09)

Plan: [mvp-plan.md](mvp-plan.md). Each feature: worktree `.worktrees/<slug>` on `feat/<slug>`, herdr agents (imple / ac / review), PR squash-merged, then agents + worktree + branch removed.

| Wave | Feature | Status | PR |
|---|---|---|---|
| prep | UL-MAP, PROJECT.md, plans | done | (direct to main) |
| 0 | F0 skeleton | done | [#1](https://github.com/CodeMachine0121/cajex/pull/1) |
| 1 | F1 project-context | done | [#2](https://github.com/CodeMachine0121/cajex/pull/2) |
| 1 | F2 worktree-lifecycle | done | [#3](https://github.com/CodeMachine0121/cajex/pull/3) |
| 1 | F3 agent-runtime | done | [#4](https://github.com/CodeMachine0121/cajex/pull/4) |
| 2 | F5 orchestrator-mcp (+ F4 agent-token) | done | [#6](https://github.com/CodeMachine0121/cajex/pull/6) |
| 2 | F7 merge + F9 attach-cli | done | [#5](https://github.com/CodeMachine0121/cajex/pull/5) |
| 2 | F8 tui | done | [#7](https://github.com/CodeMachine0121/cajex/pull/7) |
| 3 | F6 guardrails (+ TUI messages/freeze, real Claude end-to-end check) | in progress | |

## How to try it

```bash
go build -o cajex ./cmd/cajex
./cajex version
./cajex daemon --home /tmp/cjx          # Ctrl-C stops it cleanly
go test ./...                            # unit tests
go test -tags acceptance ./test/acceptance/...

export CAJEX_HOME=/tmp/cjx               # the CLI talks to the daemon in this home
./cajex project add ~/some/repo && ./cajex project list && ./cajex project open <name>
./cajex worktree create ~/some/repo "Coder 1" && ./cajex worktree list ~/some/repo
./cajex agent start --project p1 --dir "$PWD" -- sh -c 'echo hello; sleep 2; echo world'
./cajex agent list && ./cajex agent logs <id> && ./cajex agent stop <id>
```

Per-feature hand-test notes and the assumptions taken: `.sdd/2026-12-09-<feature>/BRIEF.md` (Assumptions) and the PR descriptions.

## Assumptions to review

Every feature's `BRIEF.md` has an **Assumptions** section: decisions taken without the owner.

## Plan changes

- F4 agent-token folded into F5: it has no public entry point before F5, so it cannot be acceptance-tested on its own.

## Blockers

None yet.
