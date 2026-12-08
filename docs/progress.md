# Progress (overnight autonomous run, 2026-12-09)

Plan: [mvp-plan.md](mvp-plan.md). Each feature: worktree `.worktrees/<slug>` on `feat/<slug>`, herdr agents (imple / ac / review), PR squash-merged, then agents + worktree + branch removed.

| Wave | Feature | Status | PR |
|---|---|---|---|
| prep | UL-MAP, PROJECT.md, plans | done | (direct to main) |
| 0 | F0 skeleton | done | [#1](https://github.com/CodeMachine0121/cajex/pull/1) |
| 1 | F1 project-context | in progress | |
| 1 | F2 worktree-lifecycle | in progress | |
| 1 | F3 agent-runtime | in progress | |
| 2 | F5 orchestrator-mcp (+ F4 agent-token) | pending | |
| 2 | F7 merge + F9 attach-cli | pending | |
| 2 | F8 tui | pending | |
| 3 | F6 guardrails | pending | |

## How to try it

```bash
go build -o cajex ./cmd/cajex
./cajex version
./cajex daemon --home /tmp/cjx          # Ctrl-C stops it cleanly
go test ./...                            # unit tests
go test -tags acceptance ./test/acceptance/...
```

## Assumptions to review

Every feature's `BRIEF.md` has an **Assumptions** section: decisions taken without the owner.

## Plan changes

- F4 agent-token folded into F5: it has no public entry point before F5, so it cannot be acceptance-tested on its own.

## Blockers

None yet.
