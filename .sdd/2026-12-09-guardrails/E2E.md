# Guardrails — Real End-to-End Check

Manual run with the real Claude Code program (not an acceptance test), done by main-agent before `/pr-prep`.

## Setup

- Throwaway repository `/tmp/cjx-repo` (`git init -b main`, one commit), Cajex Home `/tmp/cjx-home`.
- `cajex daemon --home /tmp/cjx-home --spawn-args "--strict-mcp-config --model haiku --permission-mode bypassPermissions"`
  → log `msg=guardrails max_spawn_depth=2 project_concurrency=6 message_rate_per_minute=20`.
- `cajex project add /tmp/cjx-repo --name demo`, `cajex project open demo`.
- Root agent: `cajex agent start --project demo --dir /tmp/cjx-repo --name root -- claude --strict-mcp-config --model haiku --permission-mode bypassPermissions`.
  Every Claude process ran with `--strict-mcp-config`, so only the `cajex-orchestrator` bridge was loaded.
- Driven through a herdr pane running `cajex attach <root-id>` (`herdr pane send-text` / `send-keys`).

## Transcript summary

| Step | What happened | Result |
| :--- | :--- | :--- |
| 1 | First root start: Claude Code asked "trust this folder?"; the default answer is "No", which ended the agent (exit 1) | Expected Claude behaviour; documented below. Its launch files under `<home>/agents/<id>` were removed on exit |
| 2 | Second root start, answered "Yes, I trust this folder" | Claude Code ready, `bypass permissions on`, Haiku |
| 3 | Asked root to call `cajex_spawn_agent` (name `writer`, role `coder`, task: write `hello.txt`, commit, call `cajex_report_result`) | `writer` spawned in worktree `wt-ac024d97` on `cajex/writer`; `cajex orchestrator list` (root token) shows `writer … PARENT root DEPTH 1`. The sub-agent needed no trust prompt (worktree lies inside the trusted repository) |
| 4 | `writer` wrote `hello.txt`, committed `Add hello.txt with greeting`, called `cajex_report_result` | `cajex messages demo` shows `result report from writer … to root`, `1 files changed, 1 insertions(+), 0 deletions(-)`, summary `wrote hello.txt` |
| 5 | Next prompt to root (no tool call asked) → UserPromptSubmit hook `cajex inbox --hook` delivered the report | root's Inbox empty afterwards (`cajex inbox` with root token: `no unread messages`); root wrote the received summary `wrote hello.txt` to a file on request |
| 6 | `cajex worktree merge wt-ac024d97` | `merged wt-ac024d97 into main as ea91515d1657`; `main` has `hello.txt` |
| 7 | `cajex freeze --project demo` | `frozen 2 agent(s) in 1 project(s)`; both Claude processes in state `T` (stopped), agent list `frozen` |
| 8 | `cajex thaw --all` | `thawed 2 agent(s) in 1 project(s)`; processes back to `S`, list `running`; root answered the next prompt normally |
| 9 | Root spawned `chain` (depth 1) → `chain` spawned `deep` (depth 2) → `deep` tried to spawn `deeper` | `deep` received `spawn depth limit reached: max 2, finish the task yourself instead of spawning another agent` (written to a file by the agent); no `deeper` agent, worktree or branch exists |
| 10 | `cajex tui`: `v` messages view, `F` freeze all, `f` thaw selected project | rail `‖` mark, `FROZEN` badges, `✓ froze all projects`, then `RUN` and `✓ thawed demo` |
| 11 | Daemon stopped with SIGTERM | all Claude processes ended |

## Real-world bugs found

1. **Launch files left behind when the daemon stops its agents.** After SIGTERM, `<home>/agents/<id>/` of all four
   stopped agents remained. The exit waiter removed the files only *after* signalling that the exit was recorded, so
   `StopAll` returned and the daemon exited first; the agents were recorded as `exited/stopped`, so the restart
   recovery never revisited them. Fix: see "Fixes" below.
2. **Daemon log noise.** Every normal lookup by name (`project_id = "demo"` before the name match) and every root agent
   without a worktree link printed a GORM `record not found` error line to the daemon's stderr. Fix: see "Fixes".

## Fixes

- Bug 1 (`dd749fe`): the exit waiter removes the launch files before it signals the exit as recorded, so `Stop` /
  `StopAll` return only after the files are gone (unit test pins it). Launch failures after the files were written
  release them too.
- Bug 2 (`501b331`): the record store's logger ignores "record not found"; real errors and slow queries still log.
- **Re-verified with real Claude** on the fixed binary (fresh home `/tmp/cjx-home2`): root agent + one spawned Haiku
  sub-agent (`cajex orchestrator spawn` with the root's token) → `<home>/agents/` held both folders; after SIGTERM the
  folder was empty, no Claude process remained, and the daemon log had 0 `record not found` lines.

## Notes for the owner

- Claude Code asks "trust this folder?" the first time it runs in a repository. A root agent started in a never-trusted
  repository waits for that answer (attach to answer it); answering "No" ends the agent. Sub-agents' worktrees live
  inside the repository and inherit its trust.
- Claude Code survives SIGSTOP / SIGCONT of its whole process group (including the `cajex mcp` bridge child).
