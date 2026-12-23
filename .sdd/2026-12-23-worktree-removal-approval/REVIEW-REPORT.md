# Worktree Removal Approval — Review Report

## Round 1 — BLOCKED

- Date: 2026-12-23
- Reviewer: Claude Sonnet, fresh context (did not write the code)
- Reviewed range: `87a72efc5dbbde6bd9046f24bd4854df60afa797..8272898c06f9e7bdbc36c39cef33f66e37430fa9` (`gen/` ignored);
  working tree clean at the start
- Scanners: `gosec -quiet` on `internal/worktree`, `internal/authorization`, `internal/orchestrator`, `tui`, `cmd`: no
  findings. `govulncheck` and the skill's scan script not run (no external services; they may use the network). No
  dependency changed.
- Checks run: `go test` of `internal/worktree -run Removal`, `tui -run TestRemovalPrompt`, `tui/client` (pass). I-1 and I-2
  were reproduced with a temporary test supplied through `go test -overlay` from outside the repository.

No path was found by which an agent inside its process tree, a spawn or rollback, a merge with removal, a remote device or
the command line removes a worktree or answers a request without the Developer. Both blocking findings are about the
Developer approving something other than what they read.

### Findings

| ID | Grade | File:line | Failing scenario | Status |
|---|---|---|---|---|
| I-1 | Important | `tui/removal_prompt.go:31-39`, `tui/frame_actions.go:330-339` | Question A (harmless) is open. The agent cancels that call and asks about B (another worktree, uncommitted work); or A times out while B waits. The next snapshot closes A and, in the same call, opens B in the same box, with no key disabled for any moment. The Developer reads A and presses `y`: B is approved. Reproduced: `y` sent `AnswerRemoval("victim", true)`. The same applies after answering: the next waiting question appears at once, so a double press or key repeat of `y` approves one never read. | Open |
| I-2 | Important | `tui/frame_view.go:345-362`, `tui/canvas/draw.go:46-49` | The pop-up is not bounded by the window height, and lines past the bottom are dropped. At 80x24, a branch of two long components (the folder repeats it) pushes every "Lost:" line and the key hints off screen while `y` still approves. The agent chooses the branch name at spawn. Reproduced: the screen showed only who, Project, Branch and part of Folder, although the request lost unmerged commits and `precious.go`. | Open |
| N-1 | Nit | `internal/utilities/terminaltext/sanitizer.go:16-26`, used at `tui/removal_prompt.go:91-113` | Format characters (U+202E and other bidirectional controls, zero-width characters) are not control characters and pass. A file, branch or agent name containing them can display in another order than its bytes, or look identical to another name. | Open |
| N-2 | Nit | `tui/removal_prompt.go:112-117` | Only 6 lost files are named, sorted, and there is no way to see the rest. Six new files named `.a1`..`.a6` move the important file into "and 1 more". | Open |
| N-3 | Nit | `internal/worktree/removal_loss_domain.go:26-28` | The approval binds file names, not contents. `a.go` is shown as lost; it is rewritten with much more work before `y`; the loss compares equal and it is removed. | Open |
| N-4 | Nit | `internal/worktree/removal_loss_usecase.go:55` | Only the recorded branch is looked at. A teammate ends with a detached HEAD (or mid-rebase) holding commits and a clean tree: the question shows no loss, approval removes the folder and those commits become unreachable. A commit added that way after the question is also not noticed. | Open |
| N-5 | Nit | `internal/worktree/removal_request_usecase.go:61,85-90`; `tui/frame_actions.go:362-364` | Removal runs on the asking call's context after up to 5 minutes. An approval that meets a cancelled call removes nothing; a cancel during `git worktree remove` / `branch -D` can leave the branch and record behind. In these cases, and when the loss changed, the window has already said "approved the removal of ..." and the Developer is never told it did not happen. | Open |
| N-6 | Nit | `internal/worktree/usecase.go:339-356` | Asked without `discard_uncommitted` on a clean worktree, then a file appears before `y`: the agent gets "worktree has uncommitted changes: b.go" instead of "the worktree changed since the Developer was asked; ask again". Nothing is removed. | Open |
| N-7 | Nit | `internal/infrastructure/agentprogram/codex/agent_program_proxy.go:62-70` | No MCP tool timeout is set for agent programs. A program whose default is shorter than 5 minutes (Codex documents 60 s in some versions; not verified here) gives up, the request disappears and the Developer's later answer finds nothing. Safe direction. | Open |
| N-8 | Nit | `docs/architecture.md:26-27`, `.sdd/PLAYBOOK.md:5`, `docs/progress.md:7,14` | architecture.md still says agents remove their team's worktrees, with no approval. PLAYBOOK says "Never wait for a human answer" while its wind-down step now waits for one. progress.md states v1.5.0 released, with a release link containing #47, before the merge and tag. | Open |
| P-1 | Pre-existing | `internal/authorization/domain.go:40` | A program that starts a new session, double-forks and drops `CAJEX_AGENT_TOKEN` is classified as the Developer: it can list and answer its own request, or remove directly. Likewise a same-user agent can send keys to the terminal the window runs in (for example through a terminal multiplexer). This is the accepted limit of the authorization PRD §7; the approval is not a sandbox. | Noted |
| P-2 | Pre-existing | `cmd/cajex/worktree.go:215` | `cajex worktree remove` prints the refusal unsanitised; "worktree has uncommitted changes: <names>" carries raw file names, so a name with escape sequences acts on the Developer's terminal (REVIEW.md fail condition). | Noted |
| P-3 | Pre-existing | `internal/worktree/removal_loss_usecase.go:55-64` | Ignored files (`.env`, local databases, build output) are deleted with the folder and are not part of what the question calls lost. | Noted |

### Suggested fixes

- I-1: when the shown request changes without a key from the Developer, or right after an answer, do not take `y` for a
  short moment (or require the question to be closed and reopened by a later refresh with the change called out).
- I-2: put the "Lost:" lines first, cut Branch and Folder to a bounded number of lines, and do not accept `y` when the
  pop-up does not fit the window.

### Checked and found sound

- Caller gate: both new procedures require the Developer, are not Subtree Actions and are not remotely reachable; a missing
  caller fails closed. Unknown and other-Project worktrees refuse alike.
- Concurrency: the answer channel holds one value and only whoever removed the request from the list sends on it, so no
  answer is lost or blocks; the repository lock is not held while waiting; `Stop` refuses later requests and answers the
  waiting ones; the loss is compared and the worktree removed under one lock.
- Compatibility: a newer window on an older Daemon tolerates `Unimplemented`; an older window on a newer Daemon never asks,
  so the request ends unanswered and nothing is removed.

## Round 2 — PASS

- Date: 2026-12-23
- Reviewer: Claude Sonnet, the reviewer of round 1 (did not write the code or the fixes)
- Reviewed range: `8272898c06f9e7bdbc36c39cef33f66e37430fa9..8f9de2dec18676518fdda24f035cda36230670cf`; working tree clean
  at the start
- Scanners: `gosec -quiet` on `internal/worktree`, `tui`, the Codex proxy package: no findings. `govulncheck` not run (no
  external services).
- Checks run: `go test` of `internal/worktree`, `tui` (matching `Removal`) and the Codex proxy (pass), and a temporary
  attack test supplied through `go test -overlay` from outside the repository. Acceptance and full suites not run.

No Important finding is left open.

### Round 1 findings

| ID | Status |
|---|---|
| I-1 | Fixed. A question whose request ends closes, the next opens only on a later look, and `y` does not count for 1 s after a question opened by itself (also after switching pages and back). Reopening from the palette counts at once, which is a deliberate act. |
| I-2 | Fixed. Losses stand above the names that can grow, every line has a row limit, and `y` is refused when the pop-up does not fit. At 80x24, double-width names in every field and seven lost files fit in 20 rows and all "Lost:" lines show. |
| N-1 | Fixed (format characters removed). |
| N-5 | Partly fixed: an approved removal is no longer cut off. Still open: when the removal is then refused (the worktree changed), the window has said "approved the removal of ..." and the Developer is not told it did not happen. |
| N-6 | Fixed. |
| N-7 | Fixed for Codex (`tool_timeout_sec=330`). No timeout is set for the other programs; not verified, fails safe. |
| N-8 | Fixed for `docs/architecture.md` and `.sdd/PLAYBOOK.md`. `docs/progress.md` announces v1.5.0 on purpose: the owner asked for the version bump on this branch and it is tagged right after the merge. Accepted. |
| Weak tests | "Nobody answers" now pins 5 minutes; the control-character test now asserts on the lines. |
| N-2, N-3, N-4, P-1, P-2, P-3 | Kept as known issues; none found to be Important on a second look. |

### New findings

| ID | Grade | File:line | Failing scenario | Status |
|---|---|---|---|---|
| N-9 | Nit | `tui/frame_view.go:354` | Lines are cut at the end, so the most telling part of a path goes. At the 56-column box, `internal/infrastructure/agentprogram/claudecode/report_proxy.go` shows as `.../claudecode/r…` and `status_line.go` as `.../claudecode/s…`; the full name is nowhere to be seen. Branches longer than 43 cells are cut likewise (the folder's three rows usually still show them). Cutting from the left or the middle would keep the file name. The cut itself is what ARCH now specifies. | Open |
