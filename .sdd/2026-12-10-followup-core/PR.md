# feat: restore Terminals, choose an allowed model per spawn, skip Claude Code's folder trust question

## Risk: High

- **Sensitive paths** (`.sdd/REVIEW.md`): `internal/orchestrator/**` (spawn arguments, launch preparer),
  `internal/agent/**` (model and environment carried to the launch), `cmd/cajex/daemon.go` (new flags, wiring, stop
  order).
- **More than 800 changed lines**: 3276 added / 153 removed in 57 files outside `gen/`, `go.sum`, `.sdd/` (about half
  are tests).
- **Medium rules also fired**: public interface (`proto/cajex/orchestrator/v1`: `SpawnAgentRequest.model = 7`,
  `TeamAgent.model = 13`, additive; MCP `cajex_spawn_agent` input `model`), data schema (new table `shells`, new
  column `agents.model`, both via GORM `AutoMigrate`), runtime configuration (two Daemon flags).
- Owners: no CODEOWNERS file in the repository.
- No override of any gate.

## Summary

Closes the three non-window rows of the open follow-ups.

- **Terminals come back after a Daemon restart.** A Terminal still open when the Daemon stops (or crashes) is reopened
  the next time its Project is opened: same identity, name and place, fresh shell, original order. A closed tab, a
  shell that exited by itself, a closed or forgotten Project, or a place that is gone are not restored.
- **A Sub-agent may run on a chosen model.** `cajex_spawn_agent` (and `cajex orchestrator spawn --model`) takes an
  optional `model`, accepted only when it is one of the Developer's Allowed Models (`cajex daemon --spawn-models
  opus,sonnet`, `CAJEX_SPAWN_MODELS`; default none, so every choice is refused). It replaces the `--model` of
  `--spawn-args` for that Sub-agent only and is shown in the team list. The Tier 2 review agent now uses it
  (`CLAUDE.md`, `.sdd/PLAYBOOK.md`); the model-override sub-session stays as the fallback.
- **No manual answer to "do you trust this folder?".** Claude Code has no per-launch way to skip the question without
  dropping every permission check, so before starting Claude Code the Daemon marks exactly the agent's folder trusted
  in the Claude Code user config the agent reads (`$CLAUDE_CONFIG_DIR/.claude.json`, else `~/.claude.json`), only
  when neither the folder nor one above it is trusted and the file exists and parses. The previous file is kept as
  `.claude.json.cajex-backup`; only that one key changes (key order and value text kept). `--claude-folder-trust off`
  turns it off.

Design and decisions: `.sdd/2026-12-10-followup-core/` (BRIEF Assumptions, ARCH §10).

## Changes

- `internal/shell`: `Shell` entity + `IShellRepository` (`sqlite.ShellRepository`), remember / forget / restore,
  `BeginStop`; `internal/project`: open and unregister listeners.
- `internal/orchestrator`: Allowed Models and `ArgumentsFor` in `SpawnSettingsDomain`, model validated before any
  worktree is cut, MCP / Connect / team list carry `model`; `AgentLaunchPreparer` asks `IFolderTrustProxy`.
- `internal/infrastructure/claudecode`: `FolderTrustProxy`; `internal/utilities/orderedjson`: JSON object edit that
  keeps member order and text.
- `internal/agent`: `Model` stored, `LaunchDto` carries folder and environment; `internal/daemon`:
  `FolderTrustSettingsDomain`.
- `cmd/cajex`: `--spawn-models`, `--claude-folder-trust`, `orchestrator spawn --model`, `list` MODEL column, every
  printed cell through `terminaltext`; stop begins with `BeginStop`.
- `test/acceptance`: 27 scenarios; every test Daemon and CLI gets its own empty `CLAUDE_CONFIG_DIR`.
- Docs: UL-MAP (Allowed Models, Folder Trust, Remembered Terminal), tech-stack amendments 7 and 8, progress,
  PLAYBOOK / CLAUDE.md review-model rule, architecture rule (lock-scoping exception, package tree).

## Testing

Run on the rebased HEAD:

- `go build ./... && go vet ./... && go vet -tags acceptance ./...`: clean.
- `golangci-lint run`: 0 issues.
- `go test -race ./...`: all 34 packages ok.
- `go test -tags acceptance ./test/acceptance/...`: 712 subtests passed, 0 failed (the 27 new scenarios included;
  the self-exited Terminal scenario also 3/3 with `-count=3`).
- Contract (`CONTRACT.md`): every PRD scenario conforms on the final round, 0 violations, 0 gaps.
- Review (`REVIEW-REPORT.md`, Sonnet sub-session, author Opus): rounds 1–3 plus a closing check; final PASS with 0
  Important. Fixed on the way: trailing text after Claude Code's config object accepted (round 2), a self-exited
  Terminal restored when the Daemon stopped within a second (round 3, found by the acceptance suite too).

## How to revert

- Folder trust: `cajex daemon --claude-folder-trust off` (or `CAJEX_CLAUDE_FOLDER_TRUST=off`); to undo a mark, copy
  `.claude.json.cajex-backup` back (it holds the file before the latest Cajex change).
- Model choice: leave `--spawn-models` empty (the default).
- Whole change: revert the commit. The `shells` table and `agents.model` column are additive; older code ignores them
  (GORM does not drop columns), so no data step is needed and nothing is lost.

## Where to look first

1. `internal/infrastructure/claudecode/folder_trust_proxy.go:52-139` with `internal/utilities/orderedjson/object.go:32-62`
   (~140 lines): the only code that writes another program's config; check that nothing but
   `projects[<folder>].hasTrustDialogAccepted` can change and that anything not understood is left alone.
2. `internal/orchestrator/spawn_domain.go:74-135` (~60 lines): Allowed Models parsing and `ArgumentsFor`; check that a
   model can never be read as an option and that the task still follows `--`.
3. `internal/shell/usecase.go:275-329` (~55 lines): `run`'s exit ordering; check that a Terminal shown as exited is
   never restored and one shown running when the Daemon stops always is.

## Known issues

- Kept by design (ARCH §10): a backup holds the file before the latest change only; a failed forget is logged and the
  Terminal may come back once; an ended shell stays listed running for about a second while its record is decided; a
  shell killed by a system shutdown before the Daemon sees its own signal is not restored; a trust mark is permanent,
  like the Developer's own answer.
- Claude Code rewrites its config without a lock Cajex can share; a write in the same instant can lose one of the two
  changes (PRD §7). The backup allows recovery.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
