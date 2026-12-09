# Review Report — Agent Authorization

**Diff:** `origin/main...a66b395` (ignore paths per `.sdd/REVIEW.md`); round 3 re-review of `987f63b..4171550`
**Round:** 3
**Reviewer:** review-agent (Opus 5.5) — independent of the implementer's model
**Inputs:** branch diff, `ARCH.md`, `.sdd/REVIEW.md`, `PRD.md` (updated at 302c089, 699ebee, a66b395)

## Verdict: **PASS** — no open Important findings

| Round | HEAD | Result |
|---|---|---|
| 1 | `d604eb2` | FAIL — I-1 (Important), N-1, N-2 |
| 2 | `987f63b` | FAIL — I-2 (bypass of the I-1 fix); I-1 direct form, N-1, N-2 fixed |
| 3 | `4171550` (+ docs `a66b395`) | **PASS** — I-2 fixed |

## Round 3

### Verified fix — I-2 (4171550)
- The daemon calls `setpgid(0,0)` at start and refuses to run unless it leads its process group; every helper and
  whatever it leaves behind keeps `pgid == daemon pid`. `Classify` matches the daemon pid against `CandidateIDs()`
  (pid, pgid, sid, ancestors), Terminal exception kept, the daemon itself exempt.
- Independently re-run: my backgrounded-hook reproduction (`( sleep 1; cajex project add … ) &`) is now refused with
  "for the Developer only"; the branch's own AC scenario covers the same form.
- Developers are not affected: Developer processes are never in the daemon's group; agents and Terminals have their
  own sessions (PTY proxy `Setsid`) and are matched first.

### Accepted limit (ruled by authz-sdd, PRD §7 at a66b395)
- A hook that starts with `set -m` (job control) moves its background job to a new process group; once re-parented,
  nothing in its lineage names the daemon → Developer (reproduced). Same class as an agent's `setsid` + double fork.
  Closing it would need the daemon to be a session leader (detaches it from the Developer's terminal).

### Nit
- **N-3** `cmd/cajex/daemon.go` `setpgid(0,0)`: when `cajex daemon` runs in the foreground of a *non-interactive*
  script started from a terminal, the daemon leaves the terminal's foreground group, so Ctrl-C in that terminal no
  longer reaches it (interactive shells and launchd are unaffected: already a group / session leader). Worth a line in
  the docs; no code change required.

### Pre-existing
- **P-1** `internal/agent` `TestAgentUseCase_QueuedAgentsStartInOrderWhenPlacesFree` is flaky (5 s timeout), 1/25 on
  `origin/main` and 1/25 on this branch — not caused by this change. Similarly `internal/change`
  `TestFileDiffDomain_Sections_OneBudgetBoundsTheWholeFile` under `-race` (reported by authz-imple, untouched here).

### Tests on `a66b395`
- `go test -count=1 ./...` PASS (two consecutive full runs). `go test -count=1 -tags acceptance ./test/acceptance/...`
  PASS (203.0 s).

---

# Round 2 findings (987f63b)

## Round 2 — Important

### I-2 — A Daemon helper that backgrounds its call escapes the "Daemon helper" rule  *(CONFIRMED, reproduced on 987f63b)*

- **Where:** `internal/authorization/domain.go` `Classify`: `slices.Contains(lineage.AncestorIDs, p.daemonProcessID)`
  only looks at the **parent chain at request time**. `cmd/cajex` and `internal/infrastructure/git` start helpers
  without their own session/group, and the Daemon is not a session leader (no `Setsid` anywhere except the PTY proxy).
- **Scenario:** agent A writes `.git/hooks/post-checkout` = `#!/bin/sh` + `( sleep 1; cajex project add /other ) &`,
  then calls the allowed `cajex orchestrator spawn`. The Daemon's `git worktree add` runs the hook; the hook returns at
  once, git exits, the background subshell is re-parented to launchd (pid 1). One second later its lineage is
  `[launchd]` — the Daemon is not among the ancestors, it is not in an agent's or Terminal's tree, no token →
  **Developer** → `AddProject` succeeds. This is plain shell `&`, the same pattern the PRD already treats as "a program
  started by an agent" (US-01.6, caught there through the agent's session id) — not a new session / detach (§7).
- **Reproduction:** `TestRepro_BackgroundedHookEscapesGuard` (scratch copy of `987f63b`, helpers of
  `authorization_test.go`): hook output `registered other …`, `ListProjects` = `[other shop]`.
- **Suggested fix:** give Daemon helpers a session id the guard can recognise, the way agents already have one:
  make the Daemon its own session leader at start (launcher starts it with `Setsid`, or the daemon calls `setsid()` /
  re-execs itself when it is not already a group leader), so every helper and whatever it leaves behind keep
  `sid == daemon pid` (agents and Terminals already get their own sessions via the PTY proxy). Then match the Daemon
  pid against `CandidateIDs()` (pid, pgid, sid, ancestors), not only `AncestorIDs`, keeping the Terminal exception.
  Add an acceptance scenario for the backgrounded hook (the PRD rule "and whatever those run in turn" already covers
  it). Only `setsid`/double-fork escapes then remain, which is §7.

## Round 2 — verified fixes

- **I-1** (931972d): direct-call form refused; new AC scenario passes; Terminal exception works
  ("The Developer merges a worktree from a Terminal" still passes). `ShellUseCase.HasLiveShellAmongProcessIDs` only
  counts shells not exited. Reopened by I-2 for the backgrounded form.
- **N-1** (2b40f20): `Authenticate` also refuses when `HasProgramEnded` — closes the drain window. OK.
- **N-2** (987f63b): a gone peer is `Known: false`. Checked that `getsid`/`getpgid` work across sessions on macOS,
  so a Developer in another terminal session is not refused by this change. OK.
- Tests on `987f63b`: `go test -count=1 ./...` PASS; acceptance PASS (191.9 s).

---

# Round 1 findings (d604eb2)

## Important

### I-1 — An agent escapes the guard through a git hook that the Daemon runs for it  *(CONFIRMED, reproduced)*

- **Where:** `internal/authorization/domain.go:390` (`Classify`: anything not in a live agent's tree and without a
  token is the Developer) together with `internal/infrastructure/git/worktree_proxy.go:164` (`git worktree add`, run
  by the Daemon with the repository's own hooks/config) reached from the allow-listed
  `OrchestratorService/SpawnAgent`.
- **Scenario:** agent A (running in "shop") writes `$(git rev-parse --git-common-dir)/hooks/post-checkout`
  containing `cajex project add /other/repo`, makes it executable, then calls the *allowed* agent tool
  `cajex orchestrator spawn …` (default workspace = new worktree). The Daemon runs `git worktree add`; git runs the
  hook as a child of the Daemon. The hook's lineage is Daemon → git → hook: not in any agent's tree, no token →
  classified **Developer** → `ProjectService/AddProject` succeeds.
- **Reproduction:** acceptance-style test against the real daemon in a scratch copy of the branch
  (`TestRepro_GitHookEscapesGuard`, built on the helpers of `test/acceptance/authorization_test.go`): spawn exit 0,
  hook output `registered other <id> …`, and `ListProjects` contains "other". The same route reaches every Developer
  action (merge/remove another agent's worktree, freeze, start agents beyond Max Spawn Depth / Spawn Queue).
- **Why it is not the §7 accepted limit:** the agent does not write a program that leaves its own work; it uses an
  ordinary repository feature and an allowed agent tool, and the Daemon itself launches the code. Hooks are only one
  door: repository config the agent controls (`core.hooksPath`, `filter.<x>.smudge` + `.gitattributes`,
  `core.fsmonitor`, …) is executed the same way by every git command the Daemon runs in that repository, including
  read-only ones (Changes view).
- **Suggested fix (root cause, not per git option):** a process whose lineage contains the **Daemon's own pid** is
  never the Developer unless it is inside a Terminal's tree. Concretely: the guard gets the Daemon pid (or the
  composition root passes it) and an `ILiveTerminalDirectory` (ShellUseCase knows its shells' pids, the same way
  `AgentUseCase` does); `Classify` → Daemon-descendant and not a Terminal → agent with no agent (Developer actions
  refused). Defense in depth (optional): run the Daemon's git with `-c core.hooksPath=/dev/null`. Add an acceptance
  scenario "a git hook run for an agent's spawn cannot register a project". If you think the PRD does not cover
  Daemon-launched helpers, raise it to authz-sdd rather than deciding in code.

---

## Nit

### N-1 — Agent Token still accepted for ~1–2 s after the agent's program ended
- **Where:** `internal/orchestrator/usecase.go:746` checks the *recorded* status; `internal/agent/usecase.go`
  records `exited` only after up to two `drainWindow` (1 s each) waits, while the guard already treats the program
  as ended (`isProgramRunning` false).
- **Scenario:** A starts a left-over program that keeps the PTY open and loops `cajex orchestrator spawn` with
  `CAJEX_AGENT_TOKEN`; A's program exits. For ~1 s (pump never sees EOF because the left-over holds the PTY slave)
  the status is still `running`, so the left-over (now outside the agent's work, `AgentID ""`) spawns as A.
  Low impact (claims keep A's depth/project; the left-over already has Developer power under PRD §7), but it
  contradicts "stops working the moment its agent has exited". Fix: also refuse when the agent has a `running` entry
  whose program has ended (e.g. expose a `HasEnded(id)` from `AgentUseCase`, or mark the record exited before draining).

### N-2 — A peer that is gone before the guard reads it is classified Developer (not fail closed)
- **Where:** `internal/infrastructure/process/process_tree_proxy.go:531-545`. `Getpgid`/`Getsid`/ancestor walk fail
  for a dead pid, but `Known: true` is returned with only the pid → candidate ids `[pid]` → Developer.
  The comment ("its identifier and ancestors still count") is inaccurate: no ancestors are read for a gone process.
- **Scenario:** a process in A's tree connects, forks, and exits before the Daemon's accept loop calls
  `ConnContext`; the child sends the request. Racy and needs a purpose-built program, so it is subsumed by the
  §7 accepted limit — but PRD §4/§6 ask for fail closed when the origin cannot be determined. Fix: if `Getpgid` of
  the peer fails, return `Known: false`.

---

## Observations (no action required)

- **Accepted limit is wider than "hostile program":** ordinary detaching tools already reach it — `tmux new -d …`,
  `screen -dm …`, `osascript -e 'tell app "Terminal" to do script …'`, `launchctl submit …` all run the command
  outside the agent's session and parent chain → Developer. This is exactly PRD §7 (new session + detach), so not a
  finding, but the owner should know the limit is reachable with stock tools, not only custom programs.
- Path matching in `CallerPolicyDomain.Allows` is strict (exactly three segments, no `.`/`..`, exact service name);
  `%2F` / dot-segment tricks are denied. Good.
- Lineage is read once per connection — correct for UDS (peer fixed at connect).
- `starting` map closes the window between `proxy.Start` and `running` (deviation 1) — good; the tiny window between
  `Start` returning and the map write remains (microseconds; program exec is slower).
- Dependency direction holds: `infrastructure/process → authorization`, `orchestrator → authorization`,
  `agent` does not import `authorization`. Mocks embed `mock.Mock` and only call `m.Called`.
- Tests: unit (`go test ./...`) and acceptance both PASS on `d604eb2`.
