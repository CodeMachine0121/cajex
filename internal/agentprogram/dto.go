package agentprogram

// Environment variables the Developer may set instead of the Daemon's start-up flags. The per-program ones end with
// the program id in capitals, dashes as underscores: CAJEX_PROGRAM_PATH_CLAUDE_CODE, CAJEX_PROGRAM_ARGS_CODEX, …
const (
	EnvironmentDefaultProgram  = "CAJEX_DEFAULT_PROGRAM"
	EnvironmentHighestLevel    = "CAJEX_HIGHEST_PERMISSION_LEVEL"
	EnvironmentPathPrefix      = "CAJEX_PROGRAM_PATH_"
	EnvironmentArgumentsPrefix = "CAJEX_PROGRAM_ARGS_"
	EnvironmentModelsPrefix    = "CAJEX_PROGRAM_MODELS_"
)

// AgentProgramSettingsSourcesDto is where each Agent Program setting may come from when the Daemon starts. The chosen
// per-program values are "<id>=<value>", one per flag given.
type AgentProgramSettingsSourcesDto struct {
	ChosenDefaultProgram string
	ChosenHighestLevel   string
	ChosenPaths          []string
	ChosenArguments      []string
	ChosenModels         []string
	// Environment holds the Daemon's environment variables by name.
	Environment map[string]string
}

// ProgramChoiceDto is a request to run an agent: which program, model and level, for whom.
type ProgramChoiceDto struct {
	// Program is an id, a display name, a usual name or an exact place; empty is the Default Agent Program.
	Program string
	// Model is empty when none is chosen.
	Model string
	// PermissionLevel is empty when none is chosen.
	PermissionLevel string
	// Root is true for an agent the Developer starts: its level is not capped and an unsupported program is told to
	// open a Terminal instead.
	Root bool
	// SpawnerLevel is the spawning agent's own level; only for a Sub-agent.
	SpawnerLevel PermissionLevel
}

// ProgramLaunchVo is the checked choice an agent is started with.
type ProgramLaunchVo struct {
	Kind AgentProgramKind
	// Executable is the absolute place of the program to start.
	Executable string
	// Options are the Developer's extra options for the program.
	Options         []string
	Model           string
	PermissionLevel PermissionLevel
	TurnReminder    bool
}

// AgentProgramDto is one Agent Program as the picker shows it.
type AgentProgramDto struct {
	ID            AgentProgramKind
	DisplayName   string
	Installed     bool
	OfferedLevels []PermissionLevel
	TurnReminder  bool
	Default       bool
}

// AgentProgramsDto is every supported Agent Program, in picker order, with the Highest Permission Level.
type AgentProgramsDto struct {
	Programs     []AgentProgramDto
	HighestLevel PermissionLevel
}
