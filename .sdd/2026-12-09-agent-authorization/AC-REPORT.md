# Acceptance Report — Agent Authorization (round 2026-12-10: Agent Subtree, Ctrl-C; after review round 5)

**Command:** `go test -tags acceptance -count=1 ./test/acceptance/...` — PASS (whole suite, 220.2 s)
**Scenarios:** `test/acceptance/authorization_test.go`, one sub-test per Gherkin scenario of `PRD.md` (45 scenarios, 45 pass).

| Story | Scenario | Result |
|---|---|---|
| US01 | The Developer starts an agent from their own terminal | PASS |
| US01 | An agent's command cannot start an agent | PASS |
| US01 | An agent's command cannot merge and remove its sibling's worktree | PASS |
| US01 | An agent's command cannot freeze a project | PASS |
| US01 | An agent's command cannot read another project's agents | PASS |
| US01 | A program started by an agent cannot register a project | PASS |
| US01 | A program the Daemon runs during an agent's spawn cannot register a project | PASS |
| US01 | A program the Daemon runs during an agent's spawn cannot register a project from a background job | PASS |
| US01 | An agent's command may ask whether the Daemon is alive | PASS |
| US01 | The Developer merges a worktree from a Terminal | PASS |
| US01 | The Developer keeps every Developer action from their own terminal | PASS |
| US01 | Developer actions work again once the agent has exited | PASS |
| US02 | A running agent spawns a Sub-agent with its own token | PASS |
| US02 | A running agent reads its inbox with its own token | PASS |
| US02 | The Developer cannot use an agent tool without a token | PASS |
| US03 | A running agent's token works | PASS |
| US03 | A frozen agent's token still works | PASS |
| US03 | A stopped agent's token is refused | PASS |
| US03 | The token of an agent that exited by itself is refused | PASS |
| US03 | A token is refused after the Daemon restarted | PASS |
| US03 | A token older than seven days is refused | PASS |
| US04 | A Sub-agent using its parent's token is refused | PASS |
| US04 | A token used from outside every agent's work acts as its agent | PASS |
| US04 | A token does not unlock Developer actions | PASS |
| US05 | A Root Agent stops its Sub-agent | PASS |
| US05 | A Root Agent stops a Sub-agent of its Sub-agent | PASS |
| US05 | A Root Agent merges and removes its Sub-agent's Worktree | PASS |
| US05 | A Root Agent cannot remove a Worktree its Sub-agent still works in | PASS |
| US05 | A Root Agent looks at its Sub-agent's changes | PASS |
| US05 | An agent sees only its Agent Subtree | PASS |
| US05 | A Sub-agent cannot stop its sibling | PASS |
| US05 | A Sub-agent cannot stop its Parent Agent | PASS |
| US05 | An agent cannot stop an agent of another project | PASS |
| US05 | An agent cannot merge a Worktree shared with an agent outside its Agent Subtree | PASS |
| US05 | A Root Agent merges a Sub-agent's work into the Worktree of that Sub-agent's parent | PASS |
| US05 | An agent cannot merge into the branch of a Worktree outside its Agent Subtree | PASS |
| US05 | An agent cannot reach a sibling's branch by spelling it in other letters' case | PASS |
| US05 | An agent cannot merge a Worktree that was not cut for its Agent Subtree | PASS |
| US05 | A program the Daemon runs has no Agent Subtree | PASS |
| US05 | A token used from outside every agent's work manages its agent's Agent Subtree | PASS |
| US05 | A token used from outside every agent's work cannot reach outside its Agent Subtree | PASS |
| US06 | The Daemon started from a script stops on Ctrl-C | PASS |
| US06 | The Daemon started from a script stops when asked to terminate | PASS |
| US06 | The Daemon stops when the command that started it is killed | PASS |
| US06 | A program the Daemon runs is not the Developer when the Daemon was started from a script | PASS |

Unit: `go test -race -count=1 ./...` PASS; `go vet ./...` clean; `golangci-lint run ./...` 0 issues.

Mutation checks:
- Supervisor disabled (`launchDaemon` always running the Daemon in-process): "The Daemon started from a script stops on
  Ctrl-C" fails (times out) — the scenario detects review nit N-3.
- Merge handler checking only the merged Worktree (not its base branch's Worktree): "An agent cannot merge into the
  branch of a Worktree outside its Agent Subtree" fails — the scenario detects review finding I-3.
- `BranchExists` resolving names through git (case-insensitive on this disk): "An agent cannot reach a sibling's branch
  by spelling it in other letters' case" fails — the scenario detects review finding I-4.
