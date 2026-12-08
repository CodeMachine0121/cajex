# AC Report — Merge & Attach

**Code HEAD tested:** 8de82ba (fix round 1 = d62803f; re-run after the fix, 46/46 merge+attach scenarios pass)
**Command:** `go test -tags acceptance ./test/acceptance/...` (whole suite, green on the initial run and again after fix round 1)
**Verdict:** PASS — every PRD scenario (US-01..US-09) passes; the rest of the acceptance suite passes too.

## Test corrections made (test mistakes, not code bugs)

1. `harness.go` PTY: the child was given a controlling terminal; on macOS that terminal is revoked when the child
   exits, so reading the final terminal settings failed ("inappropriate ioctl for device"). The child now only has its
   own session, and `Resize` raises SIGWINCH explicitly after setting the PTY size (no controlling terminal means the
   kernel would not).
2. `skeleton_test.go`: removed the "attach command is not available yet" scenario — superseded by this feature
   (`attach` is now implemented); the usage-lists-attach check stays.

## Scenario results

| Result | Test / scenario |
| :--- | :--- |
| --- | PASS: TestAttach_US07_AttachToAgent / Attach shows the agent's recent output (0.36s) |
|  |    --- PASS: TestAttach_US07_AttachToAgent / Keystrokes reach the agent (0.08s) |
|  |    --- PASS: TestAttach_US07_AttachToAgent / The agent takes the size of the attaching window (0.26s) |
|  |    --- PASS: TestAttach_US07_AttachToAgent / A resized window resizes the agent (0.47s) |
|  |    --- PASS: TestAttach_US07_AttachToAgent / ctrl+c goes to the agent, not to attach (0.16s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / ctrl+] detaches and the agent keeps running (0.16s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attach ends when the agent exits (0.16s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attaching to an exited agent shows its output and the exit note (0.18s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / A lost Daemon ends attach (0.19s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attach told to quit restores the terminal and leaves the agent running (0.16s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attaching to an unknown agent is refused (0.14s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attach without a Daemon is refused (0.11s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attach needs a terminal (0.04s) |
|  |    --- PASS: TestAttach_US08_LeaveSafely / Attach without an agent shows the usage (0.04s) |
|  |    --- PASS: TestAttach_US09_SeveralAttached / Two attached terminals see the same output (0.10s) |
|  |    --- PASS: TestAttach_US09_SeveralAttached / One terminal detaching leaves the other attached (0.21s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A clean Worktree is merged as one change with the given message (0.32s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / Without a message the merged change names the owner (0.26s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / Work added to the Base Branch meanwhile is kept (0.28s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A Worktree with nothing new is refused (0.20s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A Worktree merged once has nothing new the second time (0.30s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A Worktree with unsaved edits is refused (0.23s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A Worktree with a new untracked file is refused (0.18s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / A deleted Base Branch is refused (0.21s) |
|  |    --- PASS: TestMerge_US01_MergeCleanWorktree / An unknown Worktree cannot be merged (0.10s) |
|  |    --- PASS: TestMerge_US02_Conflicts / A conflict changes nothing and lists the file (0.27s) |
|  |    --- PASS: TestMerge_US02_Conflicts / Every conflicting file is listed (0.26s) |
|  |    --- PASS: TestMerge_US02_Conflicts / A conflict never removes the Worktree (0.23s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / The repository folder shows the merge when the Base Branch is open there (0.25s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / Unsaved edits in an open folder block the merge (0.24s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / An untracked file in an open folder that the merge does not touch is kept (0.25s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / An untracked file the merge would overwrite blocks the merge (0.26s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / A Base Branch open nowhere is merged without touching other folders (0.25s) |
|  |    --- PASS: TestMerge_US03_OpenFolders / A Base Branch open in another Worktree is kept in step there (0.33s) |
|  |    --- PASS: TestMerge_US04_RemoveAfterMerge / A merged Worktree is removed when asked (0.29s) |
|  |    --- PASS: TestMerge_US04_RemoveAfterMerge / A merged Worktree stays without removal (0.27s) |
|  |    --- PASS: TestMerge_US05_DiffSummary / The summary lists each changed file with lines added and removed (0.19s) |
|  |    --- PASS: TestMerge_US05_DiffSummary / A Worktree with no saved work has an empty summary (0.17s) |
|  |    --- PASS: TestMerge_US05_DiffSummary / Work added to the Base Branch meanwhile is not in the summary (0.22s) |
|  |    --- PASS: TestMerge_US05_DiffSummary / An unknown Worktree has no summary (0.10s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The merge command reports the merged change (0.27s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The merge command removes the Worktree when asked (0.29s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The merge command lists conflicts (0.23s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The merge command shows a refusal (0.20s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The diff command shows the summary (0.20s) |
|  |    --- PASS: TestMerge_US06_CommandLine / The merge command without an identifier shows the usage (0.10s) |
