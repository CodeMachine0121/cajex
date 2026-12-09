# AC Report — Worktree Changes and Viewed Marks

HEAD: `ae901b5` (round 4 fix)
Command: `go test -tags acceptance ./test/acceptance/... -count=1` (full suite)

Result: **448 passed, 0 failed** (whole suite). Worktree changes scenarios: 62 passed. No test was changed; no code bugs found.

| Scenario (test) | Result |
| :--- | :--- |
| `TestChanges_US01_Ranges/All_changes_hold_committed_and_uncommitted_work` | PASS |
| `TestChanges_US01_Ranges/Committed_only` | PASS |
| `TestChanges_US01_Ranges/Uncommitted_only` | PASS |
| `TestChanges_US01_Ranges/An_edit_to_a_committed_file_that_is_not_yet_committed_counts_as_uncommitted` | PASS |
| `TestChanges_US01_Ranges/A_staged_but_uncommitted_file_counts_as_uncommitted` | PASS |
| `TestChanges_US01_Ranges/Work_added_to_the_Base_Branch_after_the_split-off_is_never_shown` | PASS |
| `TestChanges_US01_Ranges/A_file_changed_in_both_a_commit_and_the_folder_shows_once_with_its_final_content` | PASS |
| `TestChanges_US01_Ranges/A_Worktree_without_changes_answers_an_empty_list` | PASS |
| `TestChanges_US01_Ranges/Files_git_is_told_to_ignore_are_not_shown` | PASS |
| `TestChanges_US02_ReadLineByLine/One_changed_line_with_its_changed_word_marked` | PASS |
| `TestChanges_US02_ReadLineByLine/Changed_words_are_found_anywhere_in_the_line,_not_only_at_its_ends` | PASS |
| `TestChanges_US02_ReadLineByLine/Words_inserted_into_a_line_are_marked_only_on_the_added_side` | PASS |
| `TestChanges_US02_ReadLineByLine/Lines_that_share_nothing_are_banded_without_Changed_Words` | PASS |
| `TestChanges_US02_ReadLineByLine/Two_changes_far_apart_make_two_sections_with_their_own_line_numbers` | PASS |
| `TestChanges_US02_ReadLineByLine/Line_numbers_follow_inserted_lines` | PASS |
| `TestChanges_US02_ReadLineByLine/Changes_close_together_share_one_section` | PASS |
| `TestChanges_US02_ReadLineByLine/Changes_7_unchanged_lines_apart_make_two_sections` | PASS |
| `TestChanges_US02_ReadLineByLine/A_change_near_the_top_has_fewer_lines_before_it` | PASS |
| `TestChanges_US02_ReadLineByLine/The_last_line_lost_its_final_line_break` | PASS |
| `TestChanges_US02_ReadLineByLine/The_last_line_gained_a_final_line_break` | PASS |
| `TestChanges_US02_ReadLineByLine/Opening_a_file_the_Range_did_not_change_is_refused` | PASS |
| `TestChanges_US03_UnchangedLines/The_unchanged_lines_between_two_sections` | PASS |
| `TestChanges_US03_UnchangedLines/Unchanged_lines_below_an_insertion_carry_both_numbers` | PASS |
| `TestChanges_US03_UnchangedLines/A_range_beyond_the_end_of_the_file_stops_at_the_last_line` | PASS |
| `TestChanges_US03_UnchangedLines/An_unusable_range_is_refused` | PASS |
| `TestChanges_US04_KindsOfChange/A_renamed_file_with_unchanged_content` | PASS |
| `TestChanges_US04_KindsOfChange/A_renamed_file_whose_content_also_changed_is_one_entry` | PASS |
| `TestChanges_US04_KindsOfChange/A_renamed_file_still_in_the_folder_only` | PASS |
| `TestChanges_US04_KindsOfChange/A_deleted_file` | PASS |
| `TestChanges_US04_KindsOfChange/An_added_file` | PASS |
| `TestChanges_US04_KindsOfChange/A_changed_binary_file_shows_its_sizes_and_no_lines` | PASS |
| `TestChanges_US04_KindsOfChange/An_added_binary_file_has_only_a_new_size` | PASS |
| `TestChanges_US05_Whitespace/A_re-indented_file_is_flagged_whitespace_only` | PASS |
| `TestChanges_US05_Whitespace/With_whitespace_ignored_a_re-indented_file_shows_no_line_changes` | PASS |
| `TestChanges_US05_Whitespace/Ignoring_whitespace_keeps_the_real_changes_of_a_mixed_file` | PASS |
| `TestChanges_US05_Whitespace/A_file_that_only_lost_its_final_line_break_is_whitespace_only` | PASS |
| `TestChanges_US05_Whitespace/With_whitespace_shown_a_changed_indentation_is_marked` | PASS |
| `TestChanges_US06_Large/Exactly_5000_changed_lines_is_not_large` | PASS |
| `TestChanges_US06_Large/5001_changed_lines_is_large_and_held_back` | PASS |
| `TestChanges_US06_Large/Asking_explicitly_returns_a_large_file's_lines` | PASS |
| `TestChanges_US07_ViewedMarks/Marking_a_file_viewed_updates_the_counts` | PASS |
| `TestChanges_US07_ViewedMarks/A_Viewed_Mark_survives_a_Daemon_restart` | PASS |
| `TestChanges_US07_ViewedMarks/An_edit_by_the_agent_withdraws_the_mark` | PASS |
| `TestChanges_US07_ViewedMarks/Deleting_a_viewed_file_withdraws_the_mark` | PASS |
| `TestChanges_US07_ViewedMarks/Marking_again_clears_the_flag` | PASS |
| `TestChanges_US07_ViewedMarks/Unmarking` | PASS |
| `TestChanges_US07_ViewedMarks/The_mark_belongs_to_the_file,_not_to_the_Range` | PASS |
| `TestChanges_US07_ViewedMarks/Marks_are_kept_per_Worktree` | PASS |
| `TestChanges_US07_ViewedMarks/A_path_outside_the_Worktree_cannot_be_marked` | PASS |
| `TestChanges_US08_ScopeAndSafety/A_Worktree_of_another_Project_is_refused_as_unknown` | PASS |
| `TestChanges_US08_ScopeAndSafety/A_removed_Worktree_is_refused` | PASS |
| `TestChanges_US08_ScopeAndSafety/A_Worktree_whose_folder_was_deleted_by_hand_is_refused` | PASS |
| `TestChanges_US08_ScopeAndSafety/An_unknown_Project_is_refused` | PASS |
| `TestChanges_US08_ScopeAndSafety/Reading_changes_leaves_the_Worktree_untouched` | PASS |
| `TestChanges_CommandLine/The_list_prints_one_record_per_file_and_a_totals_line` | PASS |
| `TestChanges_CommandLine/The_scope_option_narrows_the_list` | PASS |
| `TestChanges_CommandLine/Marking_and_unmarking_a_file_shows_in_the_list` | PASS |
| `TestChanges_CommandLine/Opening_a_file_prints_its_sections_with_changed_words` | PASS |
| `TestChanges_CommandLine/A_line_without_a_final_line_break_is_noted` | PASS |
| `TestChanges_CommandLine/Unchanged_lines_can_be_fetched_by_number` | PASS |
| `TestChanges_CommandLine/A_file_the_Range_did_not_change_is_refused_with_exit_1` | PASS |
| `TestChanges_CommandLine/Missing_arguments_print_usage_with_exit_2` | PASS |
