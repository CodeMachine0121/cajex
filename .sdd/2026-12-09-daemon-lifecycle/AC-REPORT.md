# AC Report — Daemon Lifecycle Hygiene

**Suite:** `go test -tags acceptance ./test/acceptance/...` — **PASS** (whole suite, 200 s; re-run after review round 1)
**Scenarios of this feature:** `test/acceptance/lifecycle_test.go`, one subtest per PRD scenario, driven only through the
Daemon's Connect-RPC services (agent, worktree, orchestrator, change) against a real daemon, in-memory SQLite and real
git repositories.

| Story | Scenario | Test | Result |
|---|---|---|---|
| US-01 | An ended Agent's output is replayed | `TestLifecycle_US01_EndedOutputIsBounded/An_ended_Agent's_output_is_replayed` | pass |
| US-01 | The 20th most recently ended Agent still has its output | `…/The_20th_most_recently_ended_Agent_still_has_its_output` | pass |
| US-01 | The 21st most recently ended Agent has lost its output | `…/The_21st_most_recently_ended_Agent_has_lost_its_output` | pass |
| US-01 | A running Agent keeps its output however many Agents end | `…/A_running_Agent_keeps_its_output_however_many_Agents_end` | pass |
| US-01 | Watching an unknown Agent is refused | `…/Watching_an_unknown_Agent_is_refused` | pass |
| US-02 | A Worktree whose Agent has ended is removed | `TestLifecycle_US02_WorktreeInUseCannotBeRemoved/A_Worktree_whose_Agent_has_ended_is_removed` | pass |
| US-02 | A running Agent blocks even a forced removal | `…/A_running_Agent_blocks_even_a_forced_removal` | pass |
| US-02 | A frozen Agent blocks removal | `…/A_frozen_Agent_blocks_removal` | pass |
| US-02 | An Agent waiting in line blocks removal | `…/An_Agent_waiting_in_line_blocks_removal` | pass |
| US-02 | An Agent in a folder inside the Worktree blocks removal | `…/An_Agent_in_a_folder_inside_the_Worktree_blocks_removal` | pass |
| US-02 | An Agent in the project folder does not block removal | `…/An_Agent_in_the_project_folder_does_not_block_removal` | pass |
| US-03 | Merge with removal is refused while an Agent works in the Worktree | `TestLifecycle_US03_MergeWithRemovalRespectsAWorktreeInUse/Merge_with_removal_is_refused_while_an_Agent_works_in_the_Worktree` | pass |
| US-03 | Merge without removal is allowed while an Agent works in the Worktree | `…/Merge_without_removal_is_allowed_while_an_Agent_works_in_the_Worktree` | pass |
| US-03 | Merge with removal works once the Agent has ended | `…/Merge_with_removal_works_once_the_Agent_has_ended` | pass |
| US-04 | Sharing the Worktree of an Agent whose Worktree was removed is refused | `TestLifecycle_US04_SpawnNeverTargetsAMissingWorktree/…` | pass |
| US-05 | A vanished Worktree without unmerged work is forgotten with its branch | `TestLifecycle_US05_CleanUpNeverLosesWork/A_vanished_Worktree_without_unmerged_work_is_forgotten_with_its_branch` | pass |
| US-05 | A vanished Worktree whose work was merged without removal is forgotten with its branch | `…/A_vanished_Worktree_whose_work_was_merged_without_removal_is_forgotten_with_its_branch` | pass |
| US-05 | A vanished Worktree with unmerged work is kept | `…/A_vanished_Worktree_with_unmerged_work_is_kept` | pass |
| US-05 | The Worktrees of an unreachable repository are kept | `…/The_Worktrees_of_an_unreachable_repository_are_kept` | pass |
| US-05 | A Worktree whose folder still exists is kept | `…/A_Worktree_whose_folder_still_exists_is_kept` | pass |
| US-05 | (unchanged) An interval of zero turns clean-up off / The master switch turns all background work off | `TestWorktree_US05_BackgroundCleanUp/…` (existing) | pass |
| US-06 | Repeated looks at an unchanged Worktree leave no stored data behind | `TestLifecycle_US06_LookingAtAnUnchangedWorktreeIsCheap/Repeated_looks_at_an_unchanged_Worktree_leave_no_stored_data_behind` | pass |
| US-06 | Opening one file repeatedly leaves no stored data behind | `…/Opening_one_file_repeatedly_leaves_no_stored_data_behind` | pass |
| US-06 | A further edit to an already changed file shows on the next look | `…/A_further_edit_to_an_already_changed_file_shows_on_the_next_look` | pass |
| US-06 | A new saved change shows on the next look | `…/A_new_saved_change_shows_on_the_next_look` | pass |
| US-06 | A new split-off point shows on the next look | `…/A_new_split-off_point_shows_on_the_next_look` | pass |
| US-06 | An untouched Viewed file stays Viewed | `…/An_untouched_Viewed_file_stays_Viewed` | pass |
| US-06 | A Viewed file edited afterwards shows as changed since viewed | `…/A_Viewed_file_edited_afterwards_shows_as_changed_since_viewed` | pass |
| US-06 | A Daemon that was killed leaves no change-look copies behind after it restarts | `TestLifecycle_US06_ChangeLookCopiesLeaveNothingBehind/A_Daemon_that_was_killed_leaves_no_change-look_copies_behind_after_it_restarts` | pass |
| US-06 | A Daemon that stops normally leaves no change-look copies behind | `…/A_Daemon_that_stops_normally_leaves_no_change-look_copies_behind` | pass |

Review follow-up (R1-4, not a PRD scenario): `TestLifecycle_AgentStartedThroughALinkBlocksRemoval` — an Agent started
with `cajex agent start --dir <link into the Worktree>` blocks removal — pass (fails without the fix).

## Oracle check

`lifecycle_test.go` was also run against the code before this feature (`3117fd0`): every scenario of new behaviour
failed there (US-01 21st, US-02 running/frozen/queued/inside, US-03 refused merge, US-04, US-05 forgotten/kept/
unreachable, US-06 both "no stored data" scenarios); the others pass on both, as guards that already held.

## Change to an existing acceptance test

`test/acceptance/base_branch_test.go` — `TestBaseBranch_DeletedBaseNeverStrandsAnAgent/Removing the worktree B was cut
from re-points B to that worktree's base` force-removed Coder A's worktree while Coder A was still running. US-02 now
refuses exactly that ("A running Agent blocks even a forced removal"). The subtest's intent is base re-pointing, so the
setup now stops Coder A (and checks it is exited) before the removal; every assertion is unchanged. Confirmed by
lifecycle-sdd before the change.

## Review round 1 fixes

- R1-1: clean-up judges unmerged work by content (merge into the base's tip would change nothing; a conflict is
  unmerged), covered by the new US-05 scenario above.
- R1-2: snapshots live in `<home>/snapshots`, cleared at Daemon start and removed on stop; unit tests root them under
  `t.TempDir()`. After a full unit + race + acceptance run the count of `cajex-snapshots-*` folders in `$TMPDIR` stayed
  at 1 058 (the leftovers of earlier runs; not removed here because a running Daemon of the old build may still use one).
- R1-3: a snapshot made by an earlier look that fails to come up to date is dropped and the look is retried once on a
  new snapshot; a second failure is returned (unit tests).
- R1-4: `cajex agent start` resolves links in `--dir` (acceptance test above).
