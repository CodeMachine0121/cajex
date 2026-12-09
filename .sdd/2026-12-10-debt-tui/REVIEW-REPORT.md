# Review report: debt-tui (branch cajex/debt-tui vs origin/main)

## Round 1

- **Reviewed:** merge-base(origin/main, HEAD)..4ea0940 (135 files in the diff, `.sdd/**` and `gen/**` excluded as Ignore paths). Working tree clean.
- **Reviewer:** Claude Opus 5.5 (review-agent). Fresh context: this session did not write any of the code.
- **Inputs:** branch.diff, `.sdd/2026-12-09-tui/ARCH.md` §11 (D1–D11), `.sdd/REVIEW.md`, `.claude/rules/**`, and the code around each hunk. PRD, BRIEF, CONTRACT and AC-REPORT were not read.
- **Ceiling:** `sec_scan.py` found no installed SARIF scanners, so only its built-in secret checks ran (0 candidates). KEV data is fresh as of 2026-12-10. There were 0 outside-diff candidates. I also ran `go build ./...`, `go vet`, and `go test -race -count=1` on `./tui/...`, `rpcerror` and `daemonclient`, and all passed. One probe program (below) was run from the scratchpad against the public `tui/screen` API. No repo file was touched.

### Verdict: BLOCKED (1 Important, 0 security)

---

### Important

#### I-1: Input back-pressure stalls the whole window's update loop, not just the paste

- **Where:** `tui/screen/input_delivery.go:68` (the reader blocks on `queue <- …`), with `tui/screen/terminal_screen.go:199-201` (`Paste` → `emulator.Paste`) and `:189-196` (`SendKey`). Callers on the Bubble Tea update goroutine: `tui/agents/agents_page.go` `HandlePaste`, `tui/terminals/terminals_page.go:283-288` `HandlePaste`, and every forwarded key.
- **Mechanism:** x/vt v0.1.2 feeds its input through a synchronous `io.Pipe` (`emulator.go:113`, and `pw` writes in `Paste`/`SendKey`/query answers). Before this branch the reader never blocked: it dropped input when the queue was full. Now the reader waits whenever 256 reads are queued and the sink is busy. That makes `pw.Write` wait, and `pw.Write` runs inside `Update`. So the whole TUI waits too: no redraw, and ctrl+g, ctrl+c and alt+1-3 are not handled until the Daemon takes the input or each 2 s `sendInputTimeout` (`agents_page.go:18`, `terminals_page.go:16`) runs out.
- **Failing scenario (reproduced):** I used a screen whose sink behaves like a hung Daemon (sleeps 2 s, then returns an error) and called `Paste` with 3 MiB. `Paste` blocked the calling (update) goroutine for **4.0 s**, over 3 sink calls. The stall grows by about one timeout per MiB pasted past the ~1 MiB queue: a 20 MiB log pasted while the Daemon is stuck freezes the window for roughly 40 s. Under D7 that input is then thrown away anyway. Probe: `/private/tmp/claude-501/s/270643020335/scratchpad/probe/main.go`.
- **Why it's Important:** this regression comes from this diff (the old code never blocked `Update`). D6 says the reader "holds the paste back", but nothing in D6 says the window itself freezes, and the user can't even quit while it does.
- **Possible fixes (author's choice):**
  - Stop applying back-pressure once a send has failed: discard and count reads until a send succeeds.
  - Bound how long the reader may wait before it counts the input as unsent (and report it, not drop it silently).
  - Send large pastes from a goroutine in chunks instead of one synchronous `emulator.Paste` on the update loop.
  - If the stall is accepted, write the bound into ARCH D6. In that case a human can dismiss this finding.

---

### Nit

- **N-1** `tui/frame_actions.go:133`: `commandLine.Program == ""` treats a blank line and an explicit empty program the same way. So `"" --model opus` starts `claude --model opus` instead of being refused. `CommandLineVo` can't tell the two cases apart (`command_line.go:56-59`).
- **N-2** `tui/screen/terminal_screen.go:241-244` / `input_delivery.go:80-91`: `Close` doesn't clear the sink. After a reconnect (`agents/agents_page_streams.go:30-34`, `terminals/terminals_page_streams.go:42-48`), the old screen's delivery goroutine keeps sending its queued input while the new screen starts sending. Order between the two isn't guaranteed, and a failure on the old screen is never reported because nothing listens after `Close`. This only matters in a narrow window.
- **N-3** `tui/workspace/dto.go:181-190`: if the outcome is `MERGE_OUTCOME_UNSPECIFIED`, `Summary` prints `conflict merging X into , nothing was merged: ` with an empty base and no file list. That happens with a Daemon that leaves the outcome unset, for example a version mismatch. An explicit "unknown outcome" text would be clearer.

### Pre-existing (not introduced, recorded)

- **P-1 [security, low]** `tui/agents/agents_page_view.go:79-80`: the branch in the tile title (`WorkspaceDomain.TileTitle` → `WorktreeDto.Branch` / `ProjectDto.CurrentBranch`) is drawn without `SanitizeLine`. Every other branch on screen is sanitised (review page, picker, status line). Git rejects ASCII control characters in ref names but accepts UTF-8 C1 characters such as U+009B (CSI). This was already in the old `tui/agents_page_view.go:76-77`.
- **P-2** `tui/frame.go:209`: there's an anonymous `interface{ Close() }` in an implementation file. The naming rule says implementation files must not declare interfaces. This was already in old `tui/frame.go:640`; an `ICloser` page interface in `tui/repository.go` would fit the rule.

### Checked and found sound

- **OutputStream** (`screen/output_stream.go`): cancel → pump returns → channel closed → `OutputEndedMsg`, which the page ignores by identity. A pump blocked on send exits on `ctx.Done`, and a `Close` that runs before the cmd does is harmless. No leaks.
- **`nextFailure` after `Close`:** it returns nil. A failure that happens before the page re-arms is kept in the 1-slot signal channel plus `failure`. The `-race` suite is clean.
- **Pages that share message types:** `Model.Update` still broadcasts to every page (`frame.go:138,154`). `OutputMsg`, `OutputEndedMsg` and `InputFailedMsg` are matched by stream or screen identity, so one page never acts on another page's stream, or on a stale one it replaced. `InputFailedMsg` is re-armed only for screens the page still owns.
- **Quoting parser** (`workspace/command_line.go`): I traced the single-quote, double-quote (escapes only `\ " $` and backtick), backslash-outside-quotes, empty-argument, unclosed-quote and trailing-backslash paths, and they match POSIX word splitting for one line. The result goes to `StartAgentDto.Args` and is never run by a shell.
- **`rpcerror.FromClient`:** unreachable is wrapped with `%w`, and a refusal comes back as a `domainerror` of the matching kind (the map is one-to-one). Attach mapping (`daemonclient/agent_session_proxy.go:31-47`) keeps NotFound → `ErrAgentNotFound`, FailedPrecondition (input/resize) → `ErrAgentNotRunning`, and Unavailable or a dial error → `ErrDaemonUnreachable`. Losing `context.Canceled` identity doesn't break anything: attach checks `ctx.Err()` instead, and the old TUI translator already dropped that identity.
- **Merge over Connect:** it uses the same RPC as `cajex worktree merge`, without `remove` and with the default message. Branch names, conflict paths and Daemon reasons all reach the screen only through `statusVo.render`, which sanitises them (`frame_refresh.go:79-81`). `InputFailedMsg.Text` takes the same path.
- **Rules:** interfaces sit on the consumer side (`IWorkspaceProxy`, `IAgentProxy`, `IChangeProxy`, `IShellProxy`, `ISelectableText`). There is one `client.DaemonProxy`. The `tui/canvas` exception is recorded in the rules file. Every mock embeds `mock.Mock` and only calls `m.Called`. No feature package imports infrastructure.

### Spec gaps to add to PRD
- If the stall in I-1 is accepted, the PRD should say how long the window may stop responding while a slow Daemon holds back a paste.

### Dismissals
| Finding | Dismissed by | Reason |
|---|---|---|
| | | |

---

## Round 2

- **Reviewed:** 4ea0940..8f788e4 (`round2.diff`: `tui/screen`, `tui/workspace`, `tui/agents`, `tui/frame.go`, `tui/repository.go`, and tests). ARCH §11 D6 and D12 were reread.
- **Reviewer:** Claude Opus 5.5 (review-agent), the same fresh context as round 1. It still has not written any code.
- **Checks:** `go vet ./tui/...` passed. `go test -race -count=3` passed on `tui/screen`, `tui/workspace` and `tui/agents`, and `go test -race` passed on `tui`. I extended the scratchpad probe (`probe/main.go`) to check the new delivery code through the public API.

### Verdict: PASS (0 Important)

### Round 1 findings
| Finding | Status | Evidence |
|---|---|---|
| I-1 window freezes during a paste behind a slow Daemon | **Fixed** | The reader now only does `enqueue` (`input_delivery.go:93-103`). That takes `pendingLock` briefly and never holds it during a sink call: `take` and `drop` release the lock before `(*send)(batch)` runs. Probe: a 3 MiB `Paste` against a sink that hangs for 2 s returned in **2 ms** (round 1: 4.0 s). A 20 MiB paste returned in 7 ms. |
| N-1 empty program name | Fixed | `command_line.go:61-63` returns `ErrEmptyProgram`. A blank line still means the default program (`frame_actions.go:133`). |
| N-2 old screen keeps sending after Close | Fixed | `terminal_screen.go:242` clears the sink before closing the emulator. |
| N-3 merge without an outcome | Fixed | `dto.go:186-188`. The Daemon always sends at least one path with a conflict (`internal/worktree/domain.go:216`, `usecase.go:319-320`), so a real conflict is never mislabelled. |
| P-1 tile-title branch not sanitised | Fixed | `TileTitleVo.DisplayBranch()` (`workspace/domain.go:30-35`) is used at `agents_page_view.go:80`. |
| P-2 anonymous interface | Fixed | `IClosable` is declared in `tui/repository.go` and used at `frame.go:209`. |

### I-1 checks requested by the coordinator
- **The reader can't block Update.** The only thing the reader waits on is `pendingLock`. `take` holds it to copy at most 64 KiB, `drop` holds it to reset a slice, and the overflow check releases it before calling `fail`. Nothing waits on the Daemon or the update loop while holding it.
- **No deadlock or leak at Close.** `Close` runs `SetSink(nil)`, then `emulator.Close()` → `pw.CloseWithError(EOF)`. That ends a reader waiting in `pr.Read` (x/vt `emulator.go:278-293`). The reader sets `sourceDone` under the lock and calls `Signal()`. `take` checks `len(pending)==0 && sourceDone` under the same lock before every `Wait`, so the wake-up can't be lost; there is a single waiter, the deliver goroutine. If a send is in flight at `Close`, it finishes within the 2 s `sendInputTimeout`. With the sink now nil, deliver then empties what is left and returns. `nextFailure` returns nil on `closed`. Both goroutines end.
- **Every byte is sent or counted, with two silent exceptions.**
  - Counted: a failed batch plus everything queued behind it (`len(batch)+d.drop()`), and input that overflows the 16 MiB limit (`errInputOverflow`).
  - Not counted: input that arrives while no sink is set (D8, documented), and input still queued when a screen is closed (see N-5).

### New findings

#### Nit
- **N-4 Overflow leaves a gap, then delivers later input** (`tui/screen/input_delivery.go:95-99`). Each 4 KiB read is checked against the limit on its own. After `take` frees 64 KiB, later reads fit again, so the program can get later input after a gap, which D7 says should not happen. The paste-end marker can also be lost.
  - **Probe:** a bracketed 20 MiB paste with a 1 ms sink. 17,108,992 bytes were delivered, 3,862,540 were reported unsent, and the delivered text had a gap but did not end with `ESC[201~`. A program like `claude` then stays in paste mode, so the next Enter the Developer types is taken as pasted text instead of submitting.
  - The loss is reported, and it only happens past 16 MiB of queued input, so this is a Nit.
  - **Fix:** once an overflow happens, drop and count every read until the queue has fully drained.
- **N-5 Input still queued when a screen closes is dropped without a count** (`terminal_screen.go:242` together with `input_delivery.go:114-116`). When an agent's stream is reconnected (`agents/agents_page_streams.go:30-34`) while the Developer is typing, whatever the old screen still had queued is discarded and no message reports it. Usually that's a few keys during a Daemon hiccup, which would probably have failed anyway.

#### Security
- None. The branch name on the tile title is now sanitised. No new external input reaches the terminal or a shell.

### Dismissals
| Finding | Dismissed by | Reason |
|---|---|---|
| | | |

## Round 3 (author's follow-up to Round 2 Nits)

- N-4 fixed: once input overflows, every later read is counted until the pending input drained (`overflowing`), so a
  paste is never delivered with a gap; `TestTerminalScreenDomain_InputOverflow` asserts the delivered text is a prefix
  of the paste and every byte is sent or counted.
- N-5 accepted and documented in ARCH §11 D8: closing a screen ends its input, like leaving typing.
