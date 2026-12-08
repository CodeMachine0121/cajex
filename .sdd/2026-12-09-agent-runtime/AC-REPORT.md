# AC Report — Agent Runtime

**Suite:** `go test -tags acceptance -count=1 ./test/acceptance/...` (file: `test/acceptance/agent_test.go`)
**Result:** 45 / 45 agent scenarios PASS (plus the existing skeleton scenarios). Also green with `-race` (no data races reported).
**Leftover processes after the run:** none observed.
**Test changes needed after implementation landed:** none.

| Story | Scenario | Result |
| :--- | :--- | :--- |
|  |  |     --- PASS: TestAgent_US01_StartAgent/An_agent_starts_with_the_given_details (0.52s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/Without_a_name_the_agent_is_named_after_its_program (0.03s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/Without_a_program_the_agent_runs_the_Claude_Code_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/Without_a_terminal_size_the_agent_gets_80_by_24 (0.06s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/The_chosen_terminal_size_is_used (0.06s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/Extra_settings_reach_the_agent (0.06s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/A_project_is_required (0.03s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/The_working_folder_must_exist (0.03s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/A_program_that_cannot_be_found_is_refused (0.03s) |
|  |  |     --- PASS: TestAgent_US01_StartAgent/A_zero_terminal_size_is_refused (0.03s) |
|  |  |     --- PASS: TestAgent_US02_ExitCode/A_program_that_finishes_successfully (0.06s) |
|  |  |     --- PASS: TestAgent_US02_ExitCode/A_program_that_finishes_with_a_failure_code (0.06s) |
|  |  |     --- PASS: TestAgent_US03_Stop/Stopping_a_running_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US03_Stop/Stopping_also_ends_the_agent's_helper_processes (0.06s) |
|  |  |     --- PASS: TestAgent_US03_Stop/An_agent_that_ignores_the_polite_request_is_forced_to_end (5.07s) |
|  |  |     --- PASS: TestAgent_US03_Stop/Stopping_an_exited_agent_changes_nothing (0.06s) |
|  |  |     --- PASS: TestAgent_US03_Stop/Stopping_an_unknown_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US04_Watch/A_watcher_first_sees_the_recent_output,_then_new_output (0.09s) |
|  |  |     --- PASS: TestAgent_US04_Watch/Two_watchers_see_the_same_output (0.06s) |
|  |  |     --- PASS: TestAgent_US04_Watch/Watching_an_exited_agent_replays_its_output_and_ends (0.06s) |
|  |  |     --- PASS: TestAgent_US04_Watch/A_watch_ends_when_the_agent_exits (0.06s) |
|  |  |     --- PASS: TestAgent_US04_Watch/The_agent_keeps_running_after_its_last_watcher_leaves (0.60s) |
|  |  |     --- PASS: TestAgent_US04_Watch/Only_the_most_recent_output_is_kept (0.17s) |
|  |  |     --- PASS: TestAgent_US04_Watch/Watching_an_unknown_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Keystrokes_reach_the_agent (0.06s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Resizing_a_running_agent (0.27s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Keystrokes_to_an_exited_agent_are_refused (0.06s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Resizing_an_exited_agent_is_refused (0.06s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/A_zero_terminal_size_is_refused_on_resize (0.03s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Keystrokes_to_an_unknown_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US05_InputAndResize/Resizing_an_unknown_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US06_ListAndGet/Listing_all_agents (0.06s) |
|  |  |     --- PASS: TestAgent_US06_ListAndGet/Listing_one_project's_agents (0.03s) |
|  |  |     --- PASS: TestAgent_US06_ListAndGet/Listing_a_project_with_no_agents (0.03s) |
|  |  |     --- PASS: TestAgent_US06_ListAndGet/Looking_at_one_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US06_ListAndGet/Looking_at_an_unknown_agent (0.03s) |
|  |  |     --- PASS: TestAgent_US07_Records/An_exited_agent_is_remembered_after_a_restart (0.09s) |
|  |  |     --- PASS: TestAgent_US07_Records/A_running_agent_of_a_crashed_Daemon_is_shown_as_interrupted (0.08s) |
|  |  |     --- PASS: TestAgent_US07_Records/A_Daemon_that_is_asked_to_stop_stops_its_agents_first (0.08s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Starting_an_agent_from_the_command_line (0.04s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Listing_agents_from_the_command_line (0.04s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Following_an_agent's_output_from_the_command_line (1.05s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Stopping_an_agent_from_the_command_line (0.05s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Agent_commands_without_a_Daemon (0.01s) |
|  |  |     --- PASS: TestAgent_US08_CommandLine/Starting_without_a_project_or_folder_is_a_usage_error (0.01s) |

No failures; nothing to escalate.
