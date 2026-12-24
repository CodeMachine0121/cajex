package agentprogram

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var errMissing = errors.New("no such file")

// newUseCase builds the use case for the settings; names lists the usual names found on PATH (at /bin/<name>) and
// places the Developer's places that hold a program.
func newUseCase(t *testing.T, sources AgentProgramSettingsSourcesDto, names []string, places []string) *AgentProgramUseCase {
	t.Helper()
	settings, err := NewAgentProgramSettingsDomain(sources)
	require.NoError(t, err)
	locator := new(MockExecutableLocatorProxy)
	for _, name := range names {
		locator.On("Find", name).Return("/bin/"+name, nil)
	}
	for _, place := range places {
		locator.On("Check", place).Return(nil)
	}
	locator.On("Find", mock.Anything).Return("", errMissing)
	locator.On("Check", mock.Anything).Return(errMissing)
	return NewAgentProgramUseCase(settings, locator)
}

func TestAgentProgramUseCase_Choose(t *testing.T) {
	everything := []string{"claude", "codex", "opencode", "junie", "agy"}
	codexModels := AgentProgramSettingsSourcesDto{ChosenModels: []string{"codex=gpt-5.5", "claude-code=opus"}}
	tests := []struct {
		name          string
		sources       AgentProgramSettingsSourcesDto
		installed     []string
		places        []string
		choice        ProgramChoiceDto
		expected      ProgramLaunchVo
		expectedError string
		expectedKind  error
	}{
		{
			name: "Success: no program named runs the default, at auto", installed: everything, choice: ProgramChoiceDto{SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Success: the named program runs", installed: everything, choice: ProgramChoiceDto{Program: "codex", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramCodex, Executable: "/bin/codex", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Success: the Developer's Default Agent Program runs when none is named", installed: everything,
			sources: AgentProgramSettingsSourcesDto{ChosenDefaultProgram: "codex"}, choice: ProgramChoiceDto{SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramCodex, Executable: "/bin/codex", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Success: each program starts with its own extra options", installed: everything,
			sources: AgentProgramSettingsSourcesDto{ChosenArguments: []string{"codex=--search on"}}, choice: ProgramChoiceDto{Program: "codex", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramCodex, Executable: "/bin/codex", Options: []string{"--search", "on"}, PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Success: a program the Developer pointed to runs from there", installed: []string{"claude"}, places: []string{"/apps/opencode-cli"},
			sources: AgentProgramSettingsSourcesDto{ChosenPaths: []string{"opencode=/apps/opencode-cli"}}, choice: ProgramChoiceDto{Program: "opencode", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramOpenCode, Executable: "/apps/opencode-cli", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: a program that is only a personal shell shortcut is not installed", installed: []string{"claude"},
			choice: ProgramChoiceDto{Program: "opencode", SpawnerLevel: PermissionLevelAuto}, expectedError: "OpenCode is not installed", expectedKind: ErrProgramNotInstalled,
		},
		{
			name: "Fail: a place that does not exist leaves the program not installed", installed: everything,
			sources: AgentProgramSettingsSourcesDto{ChosenPaths: []string{"junie=/nowhere/junie"}}, choice: ProgramChoiceDto{Program: "junie", SpawnerLevel: PermissionLevelAuto},
			expectedError: "Junie is not installed", expectedKind: ErrProgramNotInstalled,
		},
		{
			name: "Fail: a program that is not supported is refused", installed: everything, choice: ProgramChoiceDto{Program: "Aider", SpawnerLevel: PermissionLevelAuto},
			expectedError: "Aider is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity", expectedKind: ErrProgramUnsupported,
		},
		{
			name: "Fail: a default that is not installed is refused", installed: []string{"codex"}, choice: ProgramChoiceDto{SpawnerLevel: PermissionLevelAuto},
			expectedError: "the default agent program Claude Code is not installed", expectedKind: ErrProgramNotInstalled,
		},
		{
			name: "Success: an Allowed Model of the chosen program is accepted", installed: everything, sources: codexModels,
			choice:   ProgramChoiceDto{Program: "codex", Model: " gpt-5.5 ", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramCodex, Executable: "/bin/codex", Model: "gpt-5.5", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: a model allowed only for another program is refused", installed: everything, sources: codexModels,
			choice: ProgramChoiceDto{Program: "codex", Model: "opus", SpawnerLevel: PermissionLevelAuto}, expectedError: "model opus is not allowed for Codex; allowed: gpt-5.5", expectedKind: ErrModelNotAllowed,
		},
		{
			name: "Success: a program without Allowed Models takes any model", installed: everything, sources: AgentProgramSettingsSourcesDto{ChosenModels: []string{"codex=gpt-5.5"}},
			choice:   ProgramChoiceDto{Model: "sonnet", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", Model: "sonnet", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: a model outside the Developer's limit is refused", installed: everything, sources: codexModels,
			choice: ProgramChoiceDto{Model: "sonnet", SpawnerLevel: PermissionLevelAuto}, expectedError: "model sonnet is not allowed for Claude Code; allowed: opus", expectedKind: ErrModelNotAllowed,
		},
		{
			name: "Fail: an option is no model name", installed: everything,
			choice: ProgramChoiceDto{Model: "--help", SpawnerLevel: PermissionLevelAuto}, expectedError: "--help is not a model name", expectedKind: ErrNotAModelName,
		},
		{
			name: "Fail: a setting is no model name", installed: everything,
			choice: ProgramChoiceDto{Model: "a=b", SpawnerLevel: PermissionLevelAuto}, expectedError: "a=b is not a model name", expectedKind: ErrNotAModelName,
		},
		{
			name: "Fail: several words are no model name", installed: everything,
			choice: ProgramChoiceDto{Model: "a b", SpawnerLevel: PermissionLevelAuto}, expectedError: "a b is not a model name", expectedKind: ErrNotAModelName,
		},
		{
			name: "Fail: a text holding a NUL is no model name", installed: everything,
			choice: ProgramChoiceDto{Model: "opus\x00x", SpawnerLevel: PermissionLevelAuto}, expectedError: "opusx is not a model name", expectedKind: ErrNotAModelName,
		},
		{
			name: "Fail: a text holding an escape sequence is no model name, and the refusal does not repeat it", installed: everything,
			choice: ProgramChoiceDto{Model: "opus\x1b[2J", SpawnerLevel: PermissionLevelAuto}, expectedError: "opus is not a model name", expectedKind: ErrNotAModelName,
		},
		{
			name: "Success: exactly the Highest Permission Level is allowed", installed: everything,
			choice:   ProgramChoiceDto{Program: "antigravity", PermissionLevel: "auto", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramAntigravity, Executable: "/bin/agy", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: a level above the Highest Permission Level is refused", installed: everything,
			choice:        ProgramChoiceDto{PermissionLevel: "approve_everything", SpawnerLevel: PermissionLevelAuto},
			expectedError: "permission level approve everything is above the highest allowed: auto", expectedKind: ErrPermissionLevelTooHigh,
		},
		{
			name: "Fail: a spawner cannot give more than its own level", installed: everything,
			choice:        ProgramChoiceDto{PermissionLevel: "approve edits", SpawnerLevel: PermissionLevelAskEveryTime},
			expectedError: "permission level approve edits is above your own: ask every time", expectedKind: ErrPermissionLevelTooHigh,
		},
		{
			name: "Success: a spawner may give exactly its own level", installed: everything,
			choice:   ProgramChoiceDto{Program: "codex", PermissionLevel: "approve_edits", SpawnerLevel: PermissionLevelApproveEdits},
			expected: ProgramLaunchVo{Kind: AgentProgramCodex, Executable: "/bin/codex", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Success: with no level named, a spawner below auto passes on its own level", installed: everything,
			choice:   ProgramChoiceDto{SpawnerLevel: PermissionLevelApproveEdits},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Success: with no level named, a Highest Permission Level below auto is the default", installed: everything,
			sources: AgentProgramSettingsSourcesDto{ChosenHighestLevel: "approve_edits"}, choice: ProgramChoiceDto{SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: a level the program does not offer is refused", installed: everything,
			choice:        ProgramChoiceDto{Program: "junie", PermissionLevel: "ask_every_time", SpawnerLevel: PermissionLevelAuto},
			expectedError: "Junie does not offer ask every time; it offers: approve edits, approve everything", expectedKind: ErrPermissionLevelNotOffered,
		},
		{
			name: "Success: with no level named, a program without auto runs at its highest level below auto", installed: everything,
			choice:   ProgramChoiceDto{Program: "opencode", SpawnerLevel: PermissionLevelAuto},
			expected: ProgramLaunchVo{Kind: AgentProgramOpenCode, Executable: "/bin/opencode", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: with no level named, a program offering nothing that low is refused as above the spawner", installed: everything,
			choice:        ProgramChoiceDto{Program: "junie", SpawnerLevel: PermissionLevelAskEveryTime},
			expectedError: "permission level approve edits is above your own: ask every time", expectedKind: ErrPermissionLevelTooHigh,
		},
		{
			name: "Fail: an unknown level is refused", installed: everything, choice: ProgramChoiceDto{PermissionLevel: "plan", SpawnerLevel: PermissionLevelAuto},
			expectedError: ErrPermissionLevelUnknown.Error(), expectedKind: ErrPermissionLevelUnknown,
		},
		{
			name: "Fail: a plain command shell is refused as a Root Agent", installed: everything, choice: ProgramChoiceDto{Program: "/bin/bash", Root: true},
			expectedError: "not a supported agent program; open a Terminal for that", expectedKind: ErrProgramUnsupported,
		},
		{
			name: "Success: a Root Agent started by a program's exact place runs that program", installed: []string{"claude"}, places: []string{"/apps/opencode"},
			choice:   ProgramChoiceDto{Program: "/apps/opencode", Root: true},
			expected: ProgramLaunchVo{Kind: AgentProgramOpenCode, Executable: "/apps/opencode", PermissionLevel: PermissionLevelApproveEdits, ReceivesTurnReminders: true},
		},
		{
			name: "Fail: an exact place that holds no program is refused", installed: everything, choice: ProgramChoiceDto{Program: "/apps/opencode", Root: true},
			expectedError: "OpenCode is not installed at /apps/opencode", expectedKind: ErrProgramNotInstalled,
		},
		{
			name: "Fail: a spawner may not name a program's place, even an executable one", installed: everything, places: []string{"/work/tree/claude"},
			choice:        ProgramChoiceDto{Program: "/work/tree/claude", SpawnerLevel: PermissionLevelAuto},
			expectedError: "/work/tree/claude is not a supported agent program; use one of: Claude Code, Codex, OpenCode, Junie, Antigravity", expectedKind: ErrProgramUnsupported,
		},
		{
			name: "Fail: a spawner whose own level is not known is held to the lowest", installed: everything, choice: ProgramChoiceDto{PermissionLevel: "approve_edits"},
			expectedError: "permission level approve edits is above your own: ask every time", expectedKind: ErrPermissionLevelTooHigh,
		},
		{
			name: "Success: a Root Agent's level is not capped by the Highest Permission Level", installed: everything,
			choice:   ProgramChoiceDto{PermissionLevel: "approve_everything", Root: true},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: PermissionLevelApproveEverything, ReceivesTurnReminders: true},
		},
		{
			name: "Success: a Root Agent with no level named runs at auto", installed: everything,
			sources: AgentProgramSettingsSourcesDto{ChosenHighestLevel: "ask_every_time"}, choice: ProgramChoiceDto{Root: true},
			expected: ProgramLaunchVo{Kind: AgentProgramClaudeCode, Executable: "/bin/claude", PermissionLevel: PermissionLevelAuto, ReceivesTurnReminders: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useCase := newUseCase(t, tt.sources, tt.installed, tt.places)

			launch, err := useCase.Choose(tt.choice)

			if tt.expectedError != "" {
				assert.EqualError(t, err, tt.expectedError)
				assert.ErrorIs(t, err, tt.expectedKind)
				return
			}
			require.NoError(t, err)
			if tt.expected.Options == nil {
				tt.expected.Options = []string{}
			}
			assert.Equal(t, tt.expected, launch)
		})
	}
}

func TestAgentProgramUseCase_List(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	useCase := newUseCase(t, AgentProgramSettingsSourcesDto{
		ChosenDefaultProgram: "codex", ChosenHighestLevel: "approve_edits", ChosenPaths: []string{"junie=/nowhere/junie"},
	}, []string{"claude", "codex", "opencode-cli", "junie"}, nil)

	listed := useCase.List()

	installed := map[AgentProgramKind]bool{}
	defaults := []AgentProgramKind{}
	order := []AgentProgramKind{}
	for _, program := range listed.Programs {
		order = append(order, program.ID)
		installed[program.ID] = program.Installed
		if program.IsDefault {
			defaults = append(defaults, program.ID)
		}
	}
	assert.Equal(t, AgentProgramKinds, order)
	assert.Equal(t, map[AgentProgramKind]bool{
		AgentProgramClaudeCode: true, AgentProgramCodex: true, AgentProgramOpenCode: true, AgentProgramJunie: false, AgentProgramAntigravity: false,
	}, installed, "found under a usual name (opencode-cli too); a place given wins over PATH")
	assert.Equal(t, []AgentProgramKind{AgentProgramCodex}, defaults)
	assert.Equal(t, PermissionLevelApproveEdits, listed.HighestLevel)
	assert.Equal(t, []PermissionLevel{PermissionLevelApproveEdits, PermissionLevelApproveEverything}, listed.Programs[3].OfferedLevels)
	assert.Equal(t, "Junie", listed.Programs[3].DisplayName)
	assert.True(t, listed.Programs[2].ReceivesTurnReminders)
	assert.False(t, listed.Programs[3].ReceivesTurnReminders, "Junie cannot receive Turn Reminders")
	assert.Contains(t, logged.String(), "junie: no program at the place given")
	assert.Contains(t, logged.String(), "agent program not installed")
}

func TestNewAgentProgramSettingsDomain(t *testing.T) {
	tests := []struct {
		name              string
		sources           AgentProgramSettingsSourcesDto
		expectedError     string
		expectedDefault   AgentProgramKind
		expectedHighest   PermissionLevel
		expectedPlace     string
		expectedOptions   []string
		expectedModels    []string
		expectedOtherOpts []string
	}{
		{
			name: "Success: nothing chosen is Claude Code, auto, PATH, no options, no models", sources: AgentProgramSettingsSourcesDto{},
			expectedDefault: AgentProgramClaudeCode, expectedHighest: PermissionLevelAuto, expectedOptions: []string{}, expectedModels: []string{}, expectedOtherOpts: []string{},
		},
		{
			name: "Success: the environment is used when nothing is chosen",
			sources: AgentProgramSettingsSourcesDto{Environment: map[string]string{
				"CAJEX_DEFAULT_PROGRAM": "codex", "CAJEX_HIGHEST_PERMISSION_LEVEL": "approve_edits", "CAJEX_PROGRAM_PATH_CODEX": "/opt/codex",
				"CAJEX_PROGRAM_ARGUMENTS_CODEX": `-c "a b"`, "CAJEX_PROGRAM_MODELS_CODEX": " gpt-5.5, ,o4 ",
			}},
			expectedDefault: AgentProgramCodex, expectedHighest: PermissionLevelApproveEdits, expectedPlace: "/opt/codex",
			expectedOptions: []string{"-c", "a b"}, expectedModels: []string{"gpt-5.5", "o4"}, expectedOtherOpts: []string{},
		},
		{
			name: "Success: a choice wins over the environment, the last choice per program wins",
			sources: AgentProgramSettingsSourcesDto{
				ChosenDefaultProgram: "antigravity", ChosenPaths: []string{"codex=/a/codex", "codex=/b/codex"},
				ChosenArguments: []string{"codex=--search", "claude-code=--verbose"}, ChosenModels: []string{"codex=gpt-5.5"},
				Environment: map[string]string{"CAJEX_DEFAULT_PROGRAM": "codex", "CAJEX_PROGRAM_PATH_CODEX": "/env/codex", "CAJEX_PROGRAM_MODELS_CODEX": "o4"},
			},
			expectedDefault: AgentProgramAntigravity, expectedHighest: PermissionLevelAuto, expectedPlace: "/b/codex",
			expectedOptions: []string{"--search"}, expectedModels: []string{"gpt-5.5"}, expectedOtherOpts: []string{"--verbose"},
		},
		{
			name: "Success: the old variable of a program's options counts where the new one is not set",
			sources: AgentProgramSettingsSourcesDto{Environment: map[string]string{
				"CAJEX_PROGRAM_ARGS_CODEX": "--old", "CAJEX_PROGRAM_ARGS_CLAUDE_CODE": "--old", "CAJEX_PROGRAM_ARGUMENTS_CLAUDE_CODE": "--new",
			}},
			expectedDefault: AgentProgramClaudeCode, expectedHighest: PermissionLevelAuto,
			expectedOptions: []string{"--old"}, expectedModels: []string{}, expectedOtherOpts: []string{"--new"},
		},
		{name: "Fail: an unknown default program", sources: AgentProgramSettingsSourcesDto{ChosenDefaultProgram: "aider"}, expectedError: `default agent program "aider" is not one of claude-code, codex, opencode, junie, antigravity`},
		{name: "Fail: an unknown level", sources: AgentProgramSettingsSourcesDto{ChosenHighestLevel: "root"}, expectedError: `highest permission level "root"`},
		{name: "Fail: a per-program choice without a program", sources: AgentProgramSettingsSourcesDto{ChosenPaths: []string{"/opt/codex"}}, expectedError: `--program-path "/opt/codex" must be <program>=<value>`},
		{name: "Fail: a per-program choice for an unknown program", sources: AgentProgramSettingsSourcesDto{ChosenArguments: []string{"aider=--x"}}, expectedError: `--program-arguments "aider=--x" must be <program>=<value>`},
		{name: "Fail: Allowed Models without a program", sources: AgentProgramSettingsSourcesDto{ChosenModels: []string{"o4"}}, expectedError: `--program-models "o4" must be <program>=<value>`},
		{name: "Fail: a relative place", sources: AgentProgramSettingsSourcesDto{ChosenPaths: []string{"codex=bin/codex"}}, expectedError: `place of codex "bin/codex" must be an absolute path`},
		{name: "Fail: options a shell could not split", sources: AgentProgramSettingsSourcesDto{ChosenArguments: []string{`codex=--x "open`}}, expectedError: `options of codex "--x \"open"`},
		{name: "Fail: a model starting with a dash", sources: AgentProgramSettingsSourcesDto{ChosenModels: []string{"codex=o4,--dangerous"}}, expectedError: `allowed model "--dangerous" of codex is not a model name`},
		{name: "Fail: a model with a blank inside", sources: AgentProgramSettingsSourcesDto{ChosenModels: []string{"codex=gpt 5"}}, expectedError: `allowed model "gpt 5" of codex is not a model name`},
		{name: "Fail: a model holding an equals sign", sources: AgentProgramSettingsSourcesDto{Environment: map[string]string{"CAJEX_PROGRAM_MODELS_CODEX": "a=b"}}, expectedError: `allowed model "a=b" of codex is not a model name`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			settings, err := NewAgentProgramSettingsDomain(tt.sources)

			if tt.expectedError != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedError)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.expectedDefault, settings.DefaultProgram())
			assert.Equal(t, tt.expectedHighest, settings.HighestLevel())
			assert.Equal(t, tt.expectedPlace, settings.Place(AgentProgramCodex))
			assert.Equal(t, tt.expectedOptions, settings.Options(AgentProgramCodex))
			assert.Equal(t, tt.expectedModels, settings.AllowedModels(AgentProgramCodex))
			assert.Equal(t, tt.expectedOtherOpts, settings.Options(AgentProgramClaudeCode))
		})
	}
}

func TestAgentProgramSettingsDomain_CannotBeChangedThroughWhatItGives(t *testing.T) {
	settings, err := NewAgentProgramSettingsDomain(AgentProgramSettingsSourcesDto{
		ChosenArguments: []string{"codex=--search"}, ChosenModels: []string{"codex=gpt-5.5"},
	})
	require.NoError(t, err)

	options, models := settings.Options(AgentProgramCodex), settings.AllowedModels(AgentProgramCodex)
	options[0], models[0] = "--dangerously-bypass-approvals-and-sandbox", "anything"

	assert.Equal(t, []string{"--search"}, settings.Options(AgentProgramCodex))
	assert.Equal(t, []string{"gpt-5.5"}, settings.AllowedModels(AgentProgramCodex))
}
