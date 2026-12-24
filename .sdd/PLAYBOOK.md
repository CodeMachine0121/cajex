# Playbook (autonomous run)

You are a **Cajex agent** working on Cajex itself: a Claude Code program started by the Daemon, with the
`cajex-orchestrator` Bridge loaded (fifteen tools, listed in `docs/agent-programs.md`: spawn, look at, stop, type to and
message agents, review, merge and remove their worktrees, handle Boards). The owner is often away. **Never wait for a human answer** (the one exception is the
removal of a worktree, step 8, which waits at most 5 minutes by itself). Where a skill
asks the user a question, pick the best-practice option yourself (the recommended one when offered) and record it under
an **Assumptions** heading in `BRIEF.md` (Tier 2) or in the pull-request body (Tier 1). Wording and terminology are
delegated to agents: decide, record the decision in `.sdd/UL-MAP.md`, do not ask.

Read first: `CLAUDE.md`, `.sdd/PROJECT.md`, `.sdd/UL-MAP.md`, `.sdd/REVIEW.md`, `docs/tech-stack.md`, `docs/progress.md`.

## Facts

- Go module: `github.com/CodeMachine0121/cajex`. Go 1.27 (toolchain pinned in `go.mod`, currently go1.27.5).
- Remote: `origin` (GitHub `CodeMachine0121/cajex`). `gh` is authenticated. Git identity is configured in the
  repository (`CodeMachine0121`). **Never change git config.** English Conventional Commits.
- Stay inside your own workspace (the folder `cajex_spawn_agent` answered as `working_directory`). Never commit on
  `main` except by the fast-forward in step 7, and never touch another team's worktree.
- Never write any employer or company name anywhere in this repository.
- Agents are **not** the Developer (`internal/authorization`, PRs #21 and #25). An agent may use the agent tools
  (and `cajex inbox` / `cajex orchestrator …`, which carry the Agent Token) and act on its own **Agent Subtree** —
  the agents it spawned, transitively, and the worktrees cut for them: `cajex agent stop|logs`, `cajex worktree
  merge|remove|diff|changes|viewed`. Everything else is refused with "this action is for the Developer only"
  (`cajex agent start`, `cajex worktree create`, `cajex project …`, `cajex freeze|thaw`, `cajex messages`), and a
  target outside the subtree is refused the same way ("…or for an agent on itself and the agents it started").
  Git itself is not guarded: agents commit, push and fast-forward `main` with plain `git`.
- Guardrails (defaults): max Spawn Depth 2, 6 live agents per project (the root counts; extra spawns queue and start by
  themselves), 20 messages per project per minute.

## Process tiers

Pick the tier before doing anything else and say which one in your first commit body.

| Tier | When | Process |
|---|---|---|
| **1** | Bug fix or small change: < ~400 changed lines (outside `gen/`, `go.sum`, `.sdd/`), no Sensitive path from `.sdd/REVIEW.md`, no new or changed proto, no new feature | **One agent.** Fix + unit tests (+ acceptance tests when an entry point's behaviour changes). Update every SDD document the change makes wrong (the feature's `PRD.md` / `ARCH.md`, `.sdd/UL-MAP.md`, `docs/`). Run `/review` on the diff (a different model than the author when available, see below). No new feature folder. Ship with step 7. |
| **2** | Cross-module feature, anything on a security or isolation boundary (Sensitive paths, Agent Token, Caller, project isolation, worktree escape), or a protocol change (proto, MCP tool schema, hook protocol) | **Full SDD** in `.sdd/<yyyy-MM-dd>-<slug>/`: `BRIEF.md` → `PRD.md` (Gherkin) → `ARCH.md`; implementation and **independent** acceptance tests written from the PRD only; `/contract` and `/review` by a reviewer on a different model than the author; `/pr-prep`. Steps 1–7 below. |

When in doubt, it is Tier 2. A Tier 1 change that turns out to cross a Sensitive path is restarted as Tier 2.

**Different model for review.** A spawner names its Sub-agent's Agent Program (`program`: `claude-code`, `codex`,
`opencode`, `junie`, `antigravity`; default the Developer's Default Agent Program), its `model` (any that program
knows, see `cajex_list_programs`; when the Developer set Allowed Models with `--program-models`, one of those) and its `permission_level` (`ask_every_time` < `approve_edits` <
`auto` < `approve_everything`; default `auto`, never above the Developer's Highest Permission Level nor your own). Spawn
the reviewer on another program or model than the author; `cajex_list_agents` shows each agent's program, model and
level, so check it. A program that is not installed is refused. When no other program or model is allowed, the reviewer
runs `/contract` and `/review` in a fresh sub-session with an explicit model override instead (for example Claude
Code's Agent tool with `model` set to the one the author did not use), given only the paths it needs (branch diff,
`PRD.md`, `ARCH.md`, `.sdd/REVIEW.md`).

## Waiting for teammates

Look at your own `wake` in `cajex_list_agents` first.

**`woken`:** end your turn. A request, a reply to your request, a result report or a quiet notice begins your next turn
and is shown in it. Do not poll. Send what needs no action as a note (`kind: note`) and answer with `reply_to`: neither
wakes an agent for nothing.

**Anything else** (`not_woken`, `cannot_be_woken`, or no `wake` at all because the running Daemon is older): nobody wakes
you. Poll your inbox with a **background** shell loop (Claude Code: Bash with `run_in_background: true`; it re-invokes you
when the loop exits):

```bash
# once per workspace: `cajex` is usually not on PATH
go build -o "${TMPDIR:-/tmp}/cajex-$USER" ./cmd/cajex
CAJEX="${TMPDIR:-/tmp}/cajex-$USER"
while :; do out=$("$CAJEX" inbox 2>&1); case "$out" in "[cajex]"*) printf '%s\n' "$out"; break;; esac; sleep 30; done
```

`cajex inbox` reads the caller's Agent Token from `CAJEX_AGENT_TOKEN` and marks what it prints as read. Do not poll in
the foreground, and do not end your turn without either a running loop or `cajex_report_result`.

A `wake failure notice` says that an agent you spawned was tried three times and did not begin; its messages are kept. Look
at it (`cajex_get_agent`).

A `quiet notice` in the inbox says that an agent you spawned stands still or ended without a Result Report. Look at it
(`cajex_get_agent`) before you act: answer a question it waits on (`cajex_type_to_agent`) or send it a request, or, when its
program's allowance is used up (`cajex_list_programs`), stop it (`cajex_stop_agent`) and spawn another one with
`workspace` `shared_worktree` and `share_with_agent_id` naming it, on another program or model.

## Steps (Tier 2)

1. **Spec** — run `/clarify`, then `/prd`, then `/architecture` (answer your own questions). Commit `BRIEF.md`,
   `PRD.md`, `ARCH.md`, plus any new terms in `.sdd/UL-MAP.md`, in one `docs:` commit.
   **If `BRIEF.md` already exists** (agreed with the owner), do not run `/clarify` and do not change its decisions: read
   it and every mock-up in the feature's `design/` folder, then run `/prd` and `/architecture`. The approved mock-ups
   are the visual source of truth for any screen. Cajex's domain is software development: worktree, commit, branch,
   terminal, shell, key names and Daemon are domain vocabulary (see UL-MAP); keep them.

2. **Start the team** with `cajex_spawn_agent` (role, name, task prompt, workspace). You (main-agent) work in a
   `new_worktree` of your own, cut from `main`, on a **Board** named after the feature (your spawner names it with
   `board` on `cajex_spawn_agent`; check with `cajex_list_agents`). Teammates join your Board by default — do not pass
   `board` for them. They join your worktree, except ac, whose tests have to be seen failing without the implementation:
   - `<slug>-imple` — `role: coder`, `workspace: shared_worktree`, `share_with_agent_id: <your own agent id>`.
   - `<slug>-ac` — `role: tester`, `workspace: new_worktree`, `branch: <your branch>-ac`, `base_branch: <your branch>`,
     spawned after the specs are committed.
   - `<slug>-review` — `role: reviewer`, same shared worktree, `model` other than the author's, spawned in step 4
     (or a model-override sub-session when the Daemon allows no model).
   Task prompts pass **paths, never pasted documents**, and tell each agent how to wait (section above) and to end with
   `cajex_report_result`. Spawned agents read the same `CLAUDE.md`; their prompts are:
   - imple: "You are imple-agent for <feature>. Read CLAUDE.md, `.sdd/<folder>/PRD.md` and `ARCH.md`. Run `/implement`
     in CODE-FIRST mode, then `/improve-codebase` on the changed code. Never edit `test/acceptance/`. Commit with
     `/commit`. `go build ./...`, `go vet ./...`, `go test ./...`, `golangci-lint run` and
     `go run ./tools/singleuse` must pass. Then
     `cajex_send_message` me `IMPLE_DONE` and wait for my next message."
   - ac: "You are ac-agent for <feature>. Read CLAUDE.md and `.claude/rules/testing/go-package-by-feature.md`. Run
     `/ac-prep` in PREPARE mode for `.sdd/<folder>/`: every Gherkin scenario of `PRD.md` becomes an acceptance test
     under `test/acceptance/` (build tag `acceptance`, the existing suite, no Docker), driving only the public entry
     points named in `ARCH.md`. Nobody answers the skill's questions: take the recommended option and list it in
     `AC-PLAN.md`. Do NOT read production code or the branch of imple. Commit with `/commit`. `cajex_send_message` me
     `AC_WRITTEN` with the counts (red / already green / broken) and wait."

3. **Verify AC** — when both are done, bring the commits of ac onto your branch (`git cherry-pick`, so that the history
   stays a line), then message ac: "Implementation is committed. Work in <your worktree> now. Set **Prepared at** in
   `AC-PLAN.md` to <the picked commit>, run `/ac-prep verify` with the whole suite as
   `go run ./tools/testshards -tags acceptance ./test/acceptance`, write `.sdd/<folder>/AC-REPORT.md` (scenario → pass/fail +
   failure output), commit, message me `AC_DONE`." imple stands still meanwhile. Only genuine test mistakes are fixed in
   the tests, after you agreed; a failing scenario caused by the code is a code bug.

4. **Review** — the reviewer (different model, fresh context) runs `/contract` against `PRD.md` with `AC-REPORT.md`
   as evidence, then `/review` on `git diff origin/main...HEAD`. It never edits code, commits `CONTRACT.md` and
   `REVIEW-REPORT.md`, and answers `REVIEW_PASS` or `REVIEW_FAIL`.

5. **Fix loop** (max 3 rounds) — on any failing AC, contract violation or Important finding, message imple the report
   paths; then re-run step 3 and re-review only what changed. After 3 failed rounds stop and report `BLOCKED`.
   If imple says a test or the spec is wrong, you decide: fix `PRD.md` (and have ac fix the test) or confirm the test.

6. **PR description** — run `/pr-prep` (writes `PR.md`). Tier 1 writes the body directly: summary, why, tests run,
   risk, how to revert.

7. **Ship** (both tiers):
   ```bash
   git fetch origin && git rebase origin/main          # resolve conflicts yourself, keep both sides' intent
   go build ./... && go test ./... && go run ./tools/testshards -tags acceptance ./test/acceptance   # on macOS: CI runs Linux only
   git push -u origin HEAD --force-with-lease
   gh pr create --base main --head <branch> --title "<conventional title>" --body-file <PR.md or body file>
   gh pr checks <number> --watch                      # when CI runs on the PR: wait until it is green
   git push origin HEAD:main                          # fast-forward main with every commit; GitHub marks the PR merged
   git push origin --delete <branch>
   ```
   **Never squash** (the owner's rule since 2026-12-10): every commit of the branch lands on `main` as it is, so each
   commit must already be a clean English Conventional Commit. **Never** use `gh pr merge` or the GitHub merge button
   either: it makes GitHub the committer; the fast-forward keeps author and committer CodeMachine0121. If `main` moved before the fast-forward, repeat from the
   rebase. The acceptance suite may be skipped for a docs-only change; build and unit tests never are.

8. **Wind down** — tell every teammate the work is merged (`cajex_send_message`) so it calls
   `cajex_report_result`. Once a teammate has reported, stop it (`cajex_stop_agent`) and remove the
   worktree its spawn cut (`cajex_remove_worktree`; `cajex_list_agents` names each agent's worktree). The
   Developer answers each removal in the TUI (at most 5 minutes). Refused or unanswered: do not remove it another way;
   leave the worktree and name it in your report.
   A worktree an agent still works in is refused (Worktree In Use); your own worktree is removed by whoever spawned you.
   Then do step 9 (`cajex_report_result`) and, **as your very last action**, close your Board
   (`cajex_close_board`): it stops anything still alive on it and then stops you. If you cannot close it
   (an agent you did not start is on it), say so in your report and let your spawner close it.

9. **Report** — end with `cajex_report_result`: `DONE` or `BLOCKED <reason>`, the PR URL, the merged `main` commit,
   what a user can now try (exact commands), assumptions worth the owner's review, and follow-ups for other agents.
   Follow-ups are work to schedule, not debt to park: name the files and the change.
