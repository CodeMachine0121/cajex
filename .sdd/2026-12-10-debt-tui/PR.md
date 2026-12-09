## Summary

Pays down the TUI's technical debt. Behaviour a Developer sees is unchanged except for the merge status line, input
errors now being reported, and quoted arguments in the Start agent form.

1. **Package structure.** The flat 80-file `package tui` is split into cohesive subpackages with compiler-enforced
   boundaries: `canvas` (colours, cell geometry, drawing), `page` (what the frame and the pages say to each other),
   `screen` (x/vt wrapper, control strings, terminal modes, mouse/text selection, output streams, input delivery),
   `workspace` (shared DTOs + `WorkspaceDomain`), `agents`, `terminals`, `review` (one package per page),
   `client` (the one Connect proxy) and `tuitest` (test support). The root package is the frame and the composition
   point. Oversized files are split along responsibilities (frame routing / input / actions / refresh; page lifecycle /
   streams / mouse / views). Interfaces live with their consumers and are named by capability (`IWorkspaceProxy`,
   `IAgentProxy`, `IChangeProxy`, `IShellProxy`); one `client.DaemonProxy` implements them all.
2. **Merge over Connect.** The TUI no longer shells out to `cajex worktree merge` and parses its text. It calls
   `WorktreeService.MergeWorktree` like every other Daemon call and shows the structured outcome:
   `merged cajex/a into main as 1a2b3c4d5e6f`, `conflict merging cajex/a into main, nothing was merged: a.go, b.go +2 more`,
   or `cannot merge cajex/a: <Daemon's reason>`. Text is still sanitised before it is drawn. `CajexCommandProxy`,
   `Config.ExecutablePath`, `Config.Home` and `Config.MergeEnabled` are removed.
3. **One transport-error mapping.** `internal/utilities/rpcerror.FromClient` (next to the server-side kind↔code table)
   turns a client error into `ErrUnreachable` or a `domainerror` of the refused kind; both `tui/client` and
   `internal/infrastructure/daemonclient` use it.
4. **No input loss.** The screen no longer drops input when 256 chunks are queued: input waits in a buffer the screen
   owns (up to 16 MiB; beyond that it is counted and reported, never silently lost) and goes out in order in batches of
   up to 64 KiB, so typing never waits for a slow Daemon and the window never freezes. A refused send is reported on the bottom line
   (`main did not get 4096 bytes of input: cannot reach the daemon`); the input queued behind it is dropped with it and
   counted. Mouse input forwarded to a program reports failures too.
5. **Quoted arguments.** The Start agent form splits the program line shell-style (`workspace.CommandLineVo`):
   blanks, `'…'`, `"…"`, backslash escapes, empty quotes; an unclosed quote keeps the form open and says why.
6. **Other debt.** Shared `screen.OutputStream` replaces the two copies of the pump/burst/generation logic; dead code
   removed (`PlaceholderPage`, test-only accessors); time-based test sleeps replaced by ordering markers; the test
   harness keeps results of waiting commands (`tuitest.MessagesNowOrLater` + `awaitLate`) instead of losing them;
   lint clean against the stricter config of the CI PR (#22).

## Decisions (also in `.sdd/2026-12-09-tui/ARCH.md` §11)

- One Daemon proxy, consumer-side capability interfaces (rule: one external resource, one Proxy).
- `tui.New` stays the window's composition point (acceptance tests drive it with an HTTP client).
- Drawing functions live in `tui/canvas` rather than `internal/utilities/` — recorded as an exception in
  `.claude/rules/architecture/go-package-by-feature.md`.
- Merge keeps the worktree and uses the default message (as the old CLI call did).
- The sink is read when input is delivered; input still queued when the Developer leaves typing goes nowhere (the
  emulator's pipe cannot tag bytes with the moment they were typed). This is the only remaining discard.
- `internal/orchestrator` still splits spawn arguments with `strings.Fields`; reported to the backend debt owner
  (outside this PR's scope).

## Testing

- `go build ./...`, `go vet ./...`, `go test -race ./...`, `golangci-lint run ./...` (0 issues, also with the #22 config)
- `go test -tags acceptance ./test/acceptance/...` — new scenarios: merging from the window (merged, conflict, refused)
- New unit tests: `rpcerror.TestFromClient`, `screen.TestTerminalScreenDomain_InputDelivery` (2 MiB paste into a slow
  sink arrives whole; every byte is sent or counted), `screen.TestOutputStream`, `workspace.TestNewCommandLineVo`,
  `workspace.TestMergeOutcomeDto_Summary`, `client.TestDaemonProxy_MergeWorktree`, canvas drawing tests
- `cajex tui --help` renders

## Risk

Medium: large move-only diff plus behaviour changes in input delivery and merge. Revert is a single commit.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
