# AC Report — Skeleton

**HEAD tested:** 939d1e3 (re-run after review R2-1 fix; earlier: 0cb7638, c8e496b)
**Command:** `go test -tags acceptance -count=1 -race -v ./test/acceptance/...`
**Result:** PASS — 23 of 23 scenarios pass, no failures, no race reports. The full suite was run 3 times with `-count=1 -race`; all 3 runs were green (new US-05 scenario not flaky).

| Story | Scenario | Result |
| :--- | :--- | :--- |
| US-01 | The terminal UI command is not available yet | PASS |
| US-01 | The attach command is not available yet | PASS |
| US-01 | The agent bridge command is not available yet | PASS |
| US-01 | An unknown command shows the command list | PASS |
| US-01 | No command shows the command list | PASS |
| US-02 | The default home folder is the hidden Cajex folder in the user's home | PASS |
| US-02 | The environment chooses the home folder | PASS |
| US-02 | A start-up choice wins over the environment | PASS |
| US-02 | A missing home folder is created for the owner only | PASS |
| US-03 | A running Daemon answers that it is serving | PASS |
| US-03 | No Daemon, no answer | PASS |
| US-04 | The private address is owner-only | PASS |
| US-04 | The Daemon opens no network address | PASS (uses `lsof`; skipped if not installed) |
| US-05 | A second Daemon on the same home folder is refused | PASS |
| US-05 | A Daemon that is still stopping keeps its home folder | PASS (holds an unfinished request open, 300ms settle before SIGTERM) |
| US-05 | A leftover address from a crashed Daemon does not block a start | PASS |
| US-05 | Daemons on different home folders run side by side | PASS |
| US-06 | Asked to stop, the Daemon exits successfully and removes its address | PASS |
| US-06 | Records survive a clean restart | PASS |
| US-07 | A fresh home folder gets a record store | PASS |
| US-07 | A throwaway Daemon keeps records only in memory | PASS |
| US-08 | Two throwaway Daemons in parallel tests reach only themselves | PASS |
| US-08 | A throwaway repository is ready to use | PASS |

## Code bugs found
None.

## Test changes made while running
None.
