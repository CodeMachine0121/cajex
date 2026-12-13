# AC Report — Hook-reported Program Sessions

> Round 1 below; **round 2** (PRD amendment a406346, fix round 1 at 9b4b5ca) at the end.

**HEAD under test:** 83c8a71 (implementation) + the acceptance tests of this commit
**Command:** `go test -tags acceptance ./test/acceptance/... -count=1 -v` (whole suite, macOS)
**Result:** PASS — 929 test/subtest results passed, 0 failed (409 s). All 25 PRD scenarios pass.

Tests: `test/acceptance/session_report_test.go` (one subtest per Gherkin scenario). Black-box: a real Daemon on a
file record store, stopped / killed and started again; stand-in programs on the Daemon's PATH record each launch's
arguments and Agent Token. Reports go through `cajex agent report-session --hook <protocol>` with the agent's token
(Claude Code: the SessionStart command Cajex wrote into the agent's `--settings` file), or through
`OrchestratorService.ReportProgramSession` (Connect JSON) for chosen sequences, no token and bad ids.

| Story | Scenario | Result |
|---|---|---|
| US-01 | A Claude Code agent that cleared its conversation is resumed into the new one | PASS |
| US-01 | A Claude Code agent that never reported is resumed into its launch session | PASS |
| US-01 | An OpenCode agent is resumed into the session it reported | PASS |
| US-01 | A reported session survives a Daemon that went away without stopping | PASS |
| US-01 | A resumed agent keeps reporting | PASS |
| US-02 | An Antigravity agent that reported its conversation is resumed into it | PASS |
| US-02 | Two Antigravity agents in one folder are each resumed into their own conversation | PASS |
| US-02 | An Antigravity agent that never reported cannot be resumed | PASS |
| US-02 | Antigravity's own conversation list is not used | PASS |
| US-02 | The Antigravity hook always answers with an empty object (taken, later turn, refused id, no input, no token, Daemon unreachable) | PASS |
| US-03 | A Codex agent that reported its session is resumed into it | PASS |
| US-03 | A Codex agent that never reported cannot be resumed | PASS |
| US-03 | Junie stays not resumable | PASS |
| US-04 | An older report never replaces a newer one | PASS |
| US-04 | Repeating the same session changes nothing | PASS |
| US-04 | A report without an Agent Token is refused | PASS |
| US-04 | A session that does not look like a conversation id is refused | PASS |
| US-04 | Session ids of every program are accepted (UUID, `ses_…`) | PASS |
| US-04 | A report for an agent that has ended is refused | PASS |
| US-04 | (extra) A report for an agent the Developer stopped is refused | PASS |
| US-05 | The Daemon cannot be reached (claude-code, codex, antigravity) | PASS |
| US-05 | A Claude Code sub-agent's session is ignored | PASS |
| US-05 | A nested Codex session is ignored | PASS |
| US-05 | (extra) A nested Codex session is ignored when cx never reported its own | PASS |
| US-05 | Hooks are installed only where Cajex installs launch files today | PASS |

## Changes to existing acceptance tests

`test/acceptance/session_resume_test.go` (parent feature `.sdd/2026-12-13-agent-session-resume/`): the five
Antigravity scenarios built on Cajex reading Antigravity's conversation list, and "A Codex agent cannot be resumed",
are removed — this PRD reverses them (US-02, US-03). The OpenCode scenario stays (`TestSessionResume_US05_OpenCodeIsResumable`).

## Not covered from outside

- NFR "a repeated report of the same session does not write the agent record" — not observable through a public
  entry point; covered by unit tests only.
- Real Claude Code / Codex / Antigravity / OpenCode binaries are not run; stand-ins check the launch arguments and
  the hook command, not the programs' own hook execution (e.g. the OpenCode plugin JS is not executed).

---

## Round 2 — PRD amendment a406346, fix round 1 (HEAD 9b4b5ca)

**Command:** `go test -tags acceptance ./test/acceptance/... -count=1 -v` (whole suite, macOS)
**Result:** FAIL — 931 test/subtest results passed, 1 scenario failed (423 s). 28 of 29 PRD scenarios pass.

### Test changes in this round

- Reports now come from **beneath the agent's program**, as the new origin rule requires: the session stand-in
  (`session_resume_test.go`) stays a shell loop instead of `exec sleep`, and runs hook command lines the test drops in
  its run folder with `eval`, so a plain command is a direct child of the program process. Reports with a chosen
  sequence use `curl --unix-socket` on the Daemon's socket, run the same way, with `hookProtocol` in the body. Only the
  no-token, ended-agent and unreachable-Daemon cases are still made from the test process.
- Four new US-05 scenarios (below).
- Test fix during this round: the "second copy" scenario first ran `/bin/sh -c '<one command>'`; a shell given a
  single command execs it in its own place, so no second copy stayed in the process tree. It now runs
  `/bin/sh -c '<command>; status=$?; exit $status'`, which keeps the second shell between the program and the report.

| Story | Scenario | Result |
|---|---|---|
| US-01 … US-05 | the 25 round-1 scenarios (+2 extras), now reporting from beneath the program | PASS |
| US-05 | A report from another program run beneath the agent is refused | PASS |
| US-05 | A report from a second copy of the agent's own program run beneath it is refused | **FAIL** |
| US-05 | The first report made as the program starts is not lost | PASS (also passed before the fix: the start race cannot be forced from outside) |
| US-05 | An outer Codex thread in the Daemon's environment does not hide a Codex agent's reports | PASS |

### Failure: a second copy of the agent's own program run beneath it is refused

Setup: Antigravity agent `ag` (stand-in, a `#!/bin/sh` script) reports conversation C from directly beneath its
program — accepted. Then the program runs `/bin/sh -c '<cajex> agent report-session --hook antigravity; status=$?; exit
$status'` with conversation N (and the same via curl, hookProtocol `antigravity`, under the same kind of shell), with
the token of `ag`.

Process tree (checked on this machine with the same construction): program pid P runs `/bin/bash` (macOS `/bin/sh`)
→ the second shell runs `/bin/bash` too → `cajex` / `curl`. The nearest ancestor of the caller running the program's
executable is the second shell, not P.

```
session_report_test.go:785: Should be true   — the report is refused        (curl report beneath the second copy: accepted)
session_report_test.go:786: Should be false  — Recorded                      (it was recorded)
session_report_test.go:788: ag keeps conversation C
    expected: "0c1d2e3f-4051-4627-8839-4a5b6c7d8e9f"   (C)
    actual  : "5162738a-95a6-4b7c-8d8e-9fa0b1c2d3e4"   (N — resumed into the second copy's conversation)
```

Verdict: code bug — the Daemon accepts a report whose nearest same-executable ancestor is not the agent's program
process (PRD US-05, ARCH §3.7 rule (b)).

### Round 2 addendum — second copy is the program itself (REVIEW-REPORT R2-1)

Main-agent ruled the round-2 failure a **test bug** in the test's intent: the faithful second copy is the program
itself. Since 6f54a2c a program's identity is its **executable image path** only, so a bare `/bin/sh -c` beneath the
`#!/bin/sh` stand-in also counts as a second copy and is refused as well. The test now
starts the stand-in program itself (`agy hook-copy '<command>'`, found on the agent's PATH) beneath the agent; that copy
runs the hook / curl beneath itself and exits. The assertions are unchanged (refused, `ag` keeps C). If the copy could
not be started the report would never be made and the test fails on the hook's exit status, so a pass is not vacuous.

**Command:** `go test -tags acceptance ./test/acceptance/ -run TestSessionReport_US05 -count=1 -v` on HEAD 4636f03 plus
the working tree (imple-agent's uncommitted `internal/infrastructure/process` changes were present).
**Result:** PASS — all 12 US-05 scenarios (13 subtest results), including "A report from a second copy of the agent's
own program run beneath it is refused". With the rest of the suite passing in round 2, all 29 PRD scenarios pass.
