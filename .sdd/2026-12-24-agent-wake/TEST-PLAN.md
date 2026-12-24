# Test Plan — Agent Wake

**Mode:** code-first
**Oracle:** expected outcomes are taken from `PRD.md` and `ARCH.md`, written before the code, and not changed to fit it.

| ID | Story | Case | Expected outcome | Status |
|---|---|---|---|---|
| T01 | US-01 | A Request reaches an idle agent | The agent is woken once; the message is still unread until its turn begins, then handed out with its sender | done |
| T02 | US-01 | A Result Report reaches an idle Parent Agent | The parent is woken and is handed the report | done |
| T03 | US-01 | A Quiet Notice reaches an idle Parent Agent | The parent is woken and is handed the notice | done |
| T04 | US-01 | A Request and the end of a turn at the same moment | The Request is handed out exactly once: by the end of the turn, or after a wake | done |
| T05 | US-01 | A wake | Nothing is written to the agent's terminal | done |
| T06 | US-02 | A Request while the agent works, or waits for a permission | No wake; the end of the turn hands it out and the agent goes on | done |
| T07 | US-02 | Several Requests while the agent works | All handed out at the end of the turn, oldest first, no wake | done |
| T08 | US-03 | A Reply to a Request, and a second one | Each wakes the asker, and names the Request it answers | done |
| T09 | US-03 | A Reply to a Reply, to a Result Report, to a Quiet Notice; a Note | Nobody is woken; it stays unread | done |
| T10 | US-03 | Only a Note is unread when a turn ends | Nothing is handed out; the agent becomes idle; the next turn shows the Note | done |
| T11 | US-03 | Parent Agent sends a Reply or a Note | The Sub-agent owes no new Result Report; a Request makes it owe one | done |
| T12 | US-03 | A Reply to a message the sender did not receive (unknown, another project's, somebody else's) | Refused: `<sender name> did not receive that message`; nothing is stored | done |
| T13 | US-03 | `reply_to` with a kind, or to somebody else than the answered message's sender | Refused: `a reply goes to the agent that sent the message, without a kind` | done |
| T14 | US-03 | An unknown kind | Refused: `kind must be request or note` | done |
| T15 | US-04 | Receiver on each of the four programs | Woken by its own program's way; the sender's program plays no part; no other agent is woken | done |
| T16 | US-04 | Receiver on Junie | Not woken; notice `<name> is not woken by itself; it sees the message when it reads its inbox` | done |
| T17 | US-04 | Team list, look at an agent | `wake` is `woken`, `not_woken` or `cannot_be_woken` | done |
| T18 | US-05 | Inbox between the nudge and the turn | Unread before, read after, never handed out twice | done |
| T19 | US-05 | Two failed tries, the third works | No mark, nobody is told | done |
| T20 | US-05 | Three failed tries (error, or no turn within the Wake Wait) | Still unread; `cannot_be_woken`; the parent gets one `wake_failure_notice` with the exact text, which wakes it | done |
| T21 | US-05 | Three failed tries of a Root Agent, or of one whose parent has ended | The mark, and no notice | done |
| T22 | US-05 | A turn begins while the mark stands | The mark goes; everything unread is handed out | done |
| T23 | US-05 | A second series fails while the mark stands | No second notice | done |
| T24 | US-05 | Receiver has ended | Stored; notice `<name> has ended and will not answer` | done |
| T25 | US-05 | The agent ends while being woken | No failed try, no notice; its messages stay unread | done |
| T26 | US-05 | The agent read its Inbox itself before the next try | No further try, no mark | done |
| T27 | US-06 | Frozen Project | No wake, nothing handed out; woken after the thaw; frozen time is no failed try | done |
| T28 | US-06 | Receiver in the Spawn Queue | No wake; its first turn hands the message out | done |
| T29 | US-06 | Resumed agents | The one with an unread waking message is woken, the other is not | done |
| T30 | US-07 | No setting; `on`; `off`; anything else | On; on; off; refused at start | done |
| T31 | US-07 | Agent Wake off | No wake; the notice of T16; the turn moments still work as in T06 and T10 | done |
| T32 | US-07 | Receiver in another Project | Refused as an unknown agent | done |
| T33 | US-08 | Program lists | Codex `not yet tried`; the others without the mark; Junie not woken; a version known to be too old not woken; no version told: woken | done |
| T34 | US-08 | Codex cannot be woken | Only that agent is marked; others are still woken | done |
| T35 | §4.4 | Every turn moment | Handed out and state as in the table of ARCH 4.4 | done |
| T36 | §4.5 | Waiting line | A newer waiter replaces the older; no waiter: the wake fails; agent or Daemon gone: `replaced` | done |
| T37 | §4.5 | `cajex inbox --wait` | Claude Code: nudge on stderr, exit 2. OpenCode: nudge on stdout, exit 0. Replaced, ended, no Daemon: silent, exit 0 | done |
| T38 | §4.5 | Hook events of each program | Mapped to the moments of ARCH 4.4, 4.5 and 7.4; the text shows id, kind and what a Reply answers | done |
| T39 | §4.5 | Antigravity interruption | Esc or Ctrl-C, then a still screen: idle. A still screen alone, or a key and a screen that goes on: not idle | done |
| T40 | §4.5 | Antigravity wake | Address and token only in the environment, session found by process id; no session: the try fails; the token appears in no error | done |
| T41 | §4.6 | Codex host | Server and terminal UI run in the agent's process group; either end ends both; the UI's exit code; a too long socket path refuses the start and names it | done |
| T42 | §4.6 | Hook origin below a host or a hook server | Accepted from the direct child only; refused: a nested copy, one level more, another program in between, an unknown executable. Programs without the fact keep today's rule | done |
| T43 | §7.3 | `--wake-wait` | 30 s by default; not positive or not a duration is refused | done |
| T44 | §4.3 | Messages stored before the upgrade | `WakesRecipient` is false: seen at the next turn, wake nobody | done |
| T45 | §5 | Terminal UI and command line | `cannot be woken` on the tile and in `cajex agent list`; Request, Reply, Note named in the Messages View | done |
