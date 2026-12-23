# Test Plan — Agent Team Tools

**Mode:** code-first

`OUTSIDE` = `this action is for the Developer only, or for an agent on itself and the agents it started`

| ID | Story | Case | Expected outcome | Status |
|----|-------|------|------------------|--------|
| C1 | US-01 | Antigravity installed, 22% of its weekly limit left | models `listed` with the reported ids; limit "weekly" 22 percent left with its reset time; its levels; one default program | done |
| C2 | US-01 | Claude Code's Allowance recorded 40 minutes ago | `known`, learned 2400 seconds ago | done |
| C3 | US-01 | Claude Code's Allowance never learned | `unknown`; its levels still listed; no program is asked | done |
| C4 | US-01 | Claude Code cannot list models | models `not_listed` | done |
| C5 | US-01 | Developer allows only opus | models `limited`, names `[opus]`, program not asked for models | done |
| C6 | US-01 | Codex not installed | `installed` false; never asked | done |
| C7 | US-01 | Junie fails to list | Junie `failed` with the reason; Antigravity `listed` | done |
| C8 | US-01 | Allowance learned 59 seconds ago | same figure, not asked again | done |
| C9 | US-01 | Allowance learned more than 1 minute ago | asked again, new figure | done |
| C10 | US-01 | Allowance learned 10 seconds ago, fresh look | asked again, new figure | done |
| C11 | US-01 | Models learned 59 minutes / more than 1 hour ago | reused / asked again | done |
| C12 | US-01 | A program does not answer | given up on after the wait, `failed`; the others shown | done |
| C13 | US-01 | Two looks at once | the program is asked once | done |
| C14 | US-01 | Output of each program's report command | ids and limits as reported; not understood = failed | done |
| C15 | US-01 | A report command | no Agent Token in its environment, Cajex Home as folder, output over 1 MiB = failed | done |
| C16 | US-02 | No Allowed Models, model sonnet | started on `sonnet` | done |
| C17 | US-02 | Allowed opus, model sonnet | `model sonnet is not allowed for Claude Code; allowed: opus` | done |
| C18 | US-02 | Model `--help`, `a=b`, `a b` | `<text> is not a model name` | done |
| C19 | US-02 | Junie lists models without nova-9 | reminder `Junie did not report the model nova-9` | done |
| C20 | US-02 | Junie fails to list, model nova-9 | started, no reminder | done |
| C21 | US-02 | Antigravity at 0% until a time | reminder `Antigravity's allowance is used up until <time>` | done |
| C22 | US-02 | One of two limit groups still usable / used-up limit already reset | no reminder | done |
| C23 | US-02 | Both groups used up | the earliest time a group is usable again | done |
| C24 | US-02 | coder ends by itself on a misspelled model | Quiet Notice with its last output | done |
| C25 | US-03 | coder printed 250 lines | Task, state, last report, quiet time; the last 100 lines as plain text | done |
| C26 | US-03 | An agent outside the caller's Agent Subtree | same facts, output `withheld` | done |
| C27 | US-03 | Ended, output no longer kept | same facts, output `not_kept` | done |
| C28 | US-03 | An agent of another Project | `agent not found` | done |
| C29 | US-03 | lines 0 or 101 | refused | done |
| C30 | US-04 | Unchanged for 2 minutes | one Quiet Notice to the parent: name, duration, output, no cause | done |
| C31 | US-04 | Unchanged for 1 min 59 s | none | done |
| C32 | US-04 | Only a timer changes | none | done |
| C33 | US-04 | The same content drawn again | counts as quiet | done |
| C34 | US-04 | Ten more quiet minutes | no second notice | done |
| C35 | US-04 | Changed since, then quiet for 2 minutes | a second notice | done |
| C36 | US-04 | Ends by itself without a report | notice `coder (<id>) ended without a result report` with last output | done |
| C37 | US-04 | Reported and nothing since; stopped; frozen; queued | none | done |
| C38 | US-04 | Reported, then given a Message or typed to | notice 2 minutes after that, not at once | done |
| C39 | US-04 | Quiet Time 5 minutes, quiet for 2 | none | done |
| C40 | US-04 | Quiet Time 0 | the job is off; quiet time still shown | done |
| C41 | US-04 | Root Agent; Parent Agent ended; Daemon stopping | none | done |
| C42 | US-04 | A resize redraws the screen | not activity | done |
| C43 | US-04 | Time spent frozen | does not count | done |
| C44 | US-04 | Quiet Time `soon` or `-1m` | the Daemon refuses to start | done |
| C45 | US-05 | Stop coder, tester ended / running | `still_running` empty / names tester | done |
| C46 | US-05 | Stop coder with everyone below | both ended, queued ones taken out of the queue, caller last | done |
| C47 | US-05 | Stop an ended agent | told exited, no error | done |
| C48 | US-05 | Stop other | OUTSIDE | done |
| C49 | US-06 | Type `continue` and submit | the program reads `continue` and Enter | done |
| C50 | US-06 | Type without submit; several lines in paste mode | no Enter; bracketed text, then Enter | done |
| C51 | US-06 | Type to itself (tool and raw input) | `an agent cannot type to itself` | done |
| C52 | US-06 | Type to other | OUTSIDE | done |
| C53 | US-06 | Ended / queued / frozen | `agent is not running` / `agent is waiting in the Spawn Queue` / `agent is frozen` | done |
| C54 | US-07 | Review a worktree with 3 changed files | 3 files with added and removed lines | done |
| C55 | US-07 | One file | unified diff text | done |
| C56 | US-07 | Large File | `large`, `withheld`, no diff; with include_large the diff | done |
| C57 | US-07 | Merge / conflict / uncommitted | `merged` with commit / `conflict` with paths / `worktree has uncommitted changes` | done |
| C58 | US-07 | Remove with uncommitted a.go, b.go | `worktree has uncommitted changes: a.go, b.go` | done |
| C59 | US-07 | 22 uncommitted files | 20 sorted names, `and 2 more` | done |
| C60 | US-07 | Remove accepting the loss / in use | removed / `worktree is in use by an agent: coder` | done |
| C61 | US-08 | lead marks a.go (10 lines), 3 files | `viewed by lead`; 0 viewed; the 10 lines still left | done |
| C62 | US-08 | Content changed after an agent's mark | no mark shown | done |
| C63 | US-08 | lead marks a file the Developer marked | the mark stays the Developer's | done |
| C64 | US-08 | The Developer marks a file lead marked | the Developer's, counted as viewed | done |
| C65 | US-08 | lead withdraws the Developer's mark | `a.go was marked by the Developer` | done |
| C66 | US-08 | Another agent marks / an old row without an agent | the newer agent's / the Developer's | done |
| C67 | US-08 | `v` on an agent's mark on the Review Page | marks it for the Developer | done |
| C68 | US-09 | List Boards / close a Board | both names / the stopped agent ids | done |
| C69 | US-10 | Tool list with / without a token | exactly 15 tools / none | done |
| C70 | §4 | Daemon not reachable, any tool | `cannot reach the cajex daemon` | done |
| C71 | US-01 | Claude Code launch settings | Cajex's status line with the Developer's other fields; the Developer's files unchanged | done |
| C72 | US-01 | Status line command | the Developer's line printed unchanged; rate limits reported at most every 10 s; failures silent; nothing printed without a Developer command | done |
| C73 | US-01 | Allowance report from a process that is not the agent's program | refused, nothing recorded | done |
| C74 | §6 | The emulator panics | the agent goes on, its scrollback too; output and quiet time unavailable | done |
