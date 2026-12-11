# AC Report — Multi Agent Program

**Run:** 2026-12-11 (fix round 1), `go test -tags acceptance -count=1 -v ./test/acceptance/...` on macOS (arm64), on the
fix-round commits ending at `fc24d7d`.
**Result:** whole suite PASS (exit 0, 844 passing tests and subtests, 0 failing, 367 s).

Programs are stand-ins (ARCH §7): every Daemon of the suite runs with a throwaway `HOME`, `CODEX_HOME`, `JUNIE_HOME` and
`XDG_CONFIG_HOME`; the stand-ins record the arguments, environment and launch files Cajex gives them and, for US-05,
use the agent tools with the cajex program and token taken only from the bridge configuration Cajex gave their
program (so a missing or wrong bridge fails the US-05 rows; checked by removing the token from Junie's file). What a real program does with those settings is covered by
`SPIKES.md` (Codex not verified at runtime).

| Story | Scenario | Result | Test |
|---|---|---|---|
| US-01 | A program found under its usual name is installed | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/A_program_found_under_its_usual_name_is_installed` |
| US-01 | A program the Developer pointed to is installed | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/A_program_the_Developer_pointed_to_is_installed` |
| US-01 | A program that is only a personal shell shortcut is not installed | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/A_program_that_is_only_a_personal_shell_shortcut_is_not_installed` |
| US-01 | A place that does not exist leaves the program not installed and is warned about | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/A_place_that_does_not_exist_leaves_the_program_not_installed_and_is_warned_about` |
| US-01 | The Developer chooses the Default Agent Program | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/The_Developer_chooses_the_Default_Agent_Program` |
| US-01 | Each Agent Program starts with its own extra options | pass | `TestAgentProgram_US01_DeveloperSetsUpTheAgentPrograms/Each_Agent_Program_starts_with_its_own_extra_options` |
| US-02 | The named Agent Program runs | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/The_named_Agent_Program_runs` |
| US-02 | No Agent Program named runs the default | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/No_Agent_Program_named_runs_the_default` |
| US-02 | A program that is not installed is refused | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/A_program_that_is_not_installed_is_refused` |
| US-02 | A program that is not supported is refused | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/A_program_that_is_not_supported_is_refused` |
| US-02 | A default that is not installed is refused | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/A_default_that_is_not_installed_is_refused` |
| US-03 | An Allowed Model of the chosen program is accepted | pass | `TestAgentProgram_US03_ModelsAreAllowedPerAgentProgram/An_Allowed_Model_of_the_chosen_program_is_accepted` |
| US-03 | A model allowed only for another program is refused | pass | `TestAgentProgram_US03_ModelsAreAllowedPerAgentProgram/A_model_allowed_only_for_another_program_is_refused` |
| US-03 | No model named keeps the Developer's options | pass | `TestAgentProgram_US03_ModelsAreAllowedPerAgentProgram/No_model_named_keeps_the_Developer's_options` |
| US-03 | A program without Allowed Models refuses every model | pass | `TestAgentProgram_US03_ModelsAreAllowedPerAgentProgram/A_program_without_Allowed_Models_refuses_every_model` |
| US-04 | The chosen level is applied in the program's own terms | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/The_chosen_level_is_applied_in_the_program's_own_terms` |
| US-04 | The same level applies whichever program runs | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/The_same_level_applies_whichever_program_runs` |
| US-04 | No level named runs at auto | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/No_level_named_runs_at_auto` |
| US-04 | Exactly the Highest Permission Level is allowed | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/Exactly_the_Highest_Permission_Level_is_allowed` |
| US-04 | A level above the Highest Permission Level is refused | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/A_level_above_the_Highest_Permission_Level_is_refused` |
| US-04 | A spawner cannot give more than its own level | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/A_spawner_cannot_give_more_than_its_own_level` |
| US-04 | With no level named, a spawner below auto passes on its own level | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/With_no_level_named,_a_spawner_below_auto_passes_on_its_own_level` |
| US-04 | A level the program does not offer is refused | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/A_level_the_program_does_not_offer_is_refused` |
| US-04 | With no level named, a program without auto runs at its highest level below auto | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/With_no_level_named,_a_program_without_auto_runs_at_its_highest_level_below_auto` |
| US-05 | An agent on any supported program uses the Agent Tools | pass | `TestAgentProgram_US05_EveryProgramWorksInTheTeam (5 rows)` |
| US-05 | A program without Turn Reminders is degraded and marked | pass | `TestAgentProgram_US05_EveryProgramWorksInTheTeam/A_program_without_Turn_Reminders_is_degraded_and_marked` |
| US-05 | A degraded agent sees a message only when it reads its Inbox | pass | `TestAgentProgram_US05_EveryProgramWorksInTheTeam/A_degraded_agent_sees_a_message_only_when_it_reads_its_Inbox` |
| US-05 | A Claude Code agent is not marked degraded | pass | `TestAgentProgram_US05_EveryProgramWorksInTheTeam/A_Claude_Code_agent_is_not_marked_degraded` |
| US-06 | A plain command shell is refused as an agent | pass | `TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents/A_plain_command_shell_is_refused_as_an_agent` |
| US-06 | A supported program started by its exact place is accepted | pass | `TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents/A_supported_program_started_by_its_exact_place_is_accepted` |
| US-06 | The Developer chooses the Permission Level of a Root Agent | pass | `TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents/The_Developer_chooses_the_Permission_Level_of_a_Root_Agent` |
| US-06 | A Root Agent with no level named runs at auto | pass | `TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents/A_Root_Agent_with_no_level_named_runs_at_auto` |
| US-06 | An earlier agent on an unsupported program stays as history | pass | `TestAgentProgram_US06_OnlySupportedProgramsRunAsAgents/An_earlier_agent_on_an_unsupported_program_stays_as_history` |
| US-07 | The picker shows installed and not-installed programs apart | pass | `TestAgentProgram_US07_DeveloperPicksTheProgram/The_picker_shows_installed_and_not-installed_programs_apart` |
| US-07 | A not-installed program cannot be confirmed | pass | `TestAgentProgram_US07_DeveloperPicksTheProgram/A_not-installed_program_cannot_be_confirmed` |
| US-07 | The first installed program is chosen when the default is not installed | pass | `TestAgentProgram_US07_DeveloperPicksTheProgram/The_first_installed_program_is_chosen_when_the_default_is_not_installed` |
| US-07 | No installed program means nothing can start | pass | `TestAgentProgram_US07_DeveloperPicksTheProgram/No_installed_program_means_nothing_can_start` |
| US-08 | A program that asks about folder trust has its folder trusted first | pass | `TestAgentProgram_US08_FolderTrustCoversEveryProgramThatAsks/A_program_that_asks_about_folder_trust_has_its_folder_trusted_first` |
| US-08 | A program that never asks is left alone | pass | `TestAgentProgram_US08_FolderTrustCoversEveryProgramThatAsks/A_program_that_never_asks_is_left_alone` |
| US-08 | Folder Trust off marks nothing | pass | `TestAgentProgram_US08_FolderTrustCoversEveryProgramThatAsks/Folder_Trust_off_marks_nothing` |

## Rows added in fix round 1 (review findings)

| Finding | Scenario | Result | Test |
|---|---|---|---|
| I1 | A spawner naming a program's place is refused (nothing created, the written program never runs) | pass | `TestAgentProgram_US02_SpawnerChoosesTheAgentProgram/A_spawner_naming_a_program's_place_is_refused` |
| N4 | US-04 "above the highest" and "not offered" now check worktrees and agents with `requireNothingCreated` | pass | `TestAgentProgram_US04_SpawnerChoosesThePermissionLevel/...` |
| N5 | US-05 rows take the bridge from each program's configuration | pass | `TestAgentProgram_US05_EveryProgramWorksInTheTeam/An_agent_on_any_supported_program_uses_the_Agent_Tools/*` |

## Existing suites touched by this change

The rest of the suite was adapted, not weakened: root agents now name a supported program (`claude <command>` runs the
command through the stand-in), the removed daemon flags were replaced by `--program-path`, `--program-args`,
`--program-models` and `--folder-trust`, and, per ARCH §7, followup-core US-02 lost "blanks around the model" and the
options sub-table and US-03 kept only "new folder trusted" and "Sub-agents covered" (the other trust rows are in the
proxy unit tables). Every one passes in this run.
