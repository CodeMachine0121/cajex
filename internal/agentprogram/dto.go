package agentprogram

import "time"

// Environment variables the Developer may set instead of the Daemon's start-up flags. The per-program ones end with
// the program id in capitals, dashes as underscores: CAJEX_PROGRAM_PATH_CLAUDE_CODE, CAJEX_PROGRAM_ARGUMENTS_CODEX, …
const (
	EnvironmentDefaultProgram  = "CAJEX_DEFAULT_PROGRAM"
	EnvironmentHighestLevel    = "CAJEX_HIGHEST_PERMISSION_LEVEL"
	EnvironmentPathPrefix      = "CAJEX_PROGRAM_PATH_"
	EnvironmentArgumentsPrefix = "CAJEX_PROGRAM_ARGUMENTS_"
	// EnvironmentOldArgumentsPrefix is the name EnvironmentArgumentsPrefix had before; it counts where the new one is not set.
	EnvironmentOldArgumentsPrefix = "CAJEX_PROGRAM_ARGS_"
	EnvironmentModelsPrefix       = "CAJEX_PROGRAM_MODELS_"
)

// WakeOutlook tells whether an idle agent starts working when something arrives for it.
type WakeOutlook string

const (
	WakeOutlookWoken WakeOutlook = "woken"
	// WakeOutlookNotWoken: it sees what arrived when it reads its Inbox, or at its next turn.
	WakeOutlookNotWoken WakeOutlook = "not_woken"
	// WakeOutlookCannotBeWoken: three tries in a row failed, and it has not worked since.
	WakeOutlookCannotBeWoken WakeOutlook = "cannot_be_woken"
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
	Options               []string
	Model                 string
	PermissionLevel       PermissionLevel
	ReceivesTurnReminders bool
}

// AgentProgramDto is one Agent Program as the picker shows it.
type AgentProgramDto struct {
	ID                    AgentProgramKind
	DisplayName           string
	Installed             bool
	OfferedLevels         []PermissionLevel
	ReceivesTurnReminders bool
	IsDefault             bool
	// Wake tells whether agents on the program are woken, and WasWakeTried whether that was ever tried on a real
	// installation.
	Wake         WakeOutlook
	WasWakeTried bool
}

// AgentProgramsDto is every supported Agent Program, in picker order, with the Highest Permission Level.
type AgentProgramsDto struct {
	Programs     []AgentProgramDto
	HighestLevel PermissionLevel
}

// ModelsState tells what is known of the models an Agent Program can run.
type ModelsState string

const (
	// ModelsStateListed: the names are the ids the program reports.
	ModelsStateListed ModelsState = "listed"
	// ModelsStateNotListed: the program cannot list its models.
	ModelsStateNotListed ModelsState = "not_listed"
	// ModelsStateFailed: the program was asked and did not tell, for the reason given.
	ModelsStateFailed ModelsState = "failed"
	// ModelsStateLimited: the names are the Developer's Allowed Models, the only ones that may be chosen.
	ModelsStateLimited ModelsState = "limited"
)

// AllowanceState tells whether an Agent Program's Allowance is known.
type AllowanceState string

const (
	AllowanceStateKnown   AllowanceState = "known"
	AllowanceStateUnknown AllowanceState = "unknown"
	AllowanceStateFailed  AllowanceState = "failed"
)

// AllowanceLimitVo is one usage limit of an Agent Program.
type AllowanceLimitVo struct {
	// Group names the limits that hold together: a group is usable while none of its limits is used up. Empty for a
	// program with a single group.
	Group       string
	Name        string
	PercentLeft float64
	// ResetsAt is when the limit is full again; zero when the program does not say.
	ResetsAt time.Time
}

// AllowanceVo is every usage limit an Agent Program told of.
type AllowanceVo struct {
	Limits []AllowanceLimitVo
}

// ModelsReportDto is what is known of a program's models; Reason is set when the state is failed.
type ModelsReportDto struct {
	State  ModelsState
	Reason string
	Names  []string
}

// AllowanceReportDto is what is known of a program's Allowance; Reason is set when the state is failed, the limits and
// their age when it is known.
type AllowanceReportDto struct {
	State      AllowanceState
	Reason     string
	Limits     []AllowanceLimitVo
	LearnedAgo time.Duration
}

// ProgramReportDto is one Agent Program with what it reports.
type ProgramReportDto struct {
	AgentProgramDto
	Models    ModelsReportDto
	Allowance AllowanceReportDto
}

// ProgramReportsDto is every supported Agent Program, in picker order, with the Highest Permission Level.
type ProgramReportsDto struct {
	Programs     []ProgramReportDto
	HighestLevel PermissionLevel
}
