package agentprogram

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
)

// programSettingsVo is what the Developer set for one Agent Program.
type programSettingsVo struct {
	place         string
	options       []string
	allowedModels []string
}

// newProgramSettingsVo reads the texts given for one program: its place, its options and its Allowed Models.
func newProgramSettingsVo(kind AgentProgramKind, place, options, models string) (programSettingsVo, error) {
	if place != "" {
		if !filepath.IsAbs(place) {
			return programSettingsVo{}, fmt.Errorf("place of %s %q must be an absolute path", kind, place)
		}
		place = filepath.Clean(place)
	}
	words, err := shellwords.Split(options)
	if err != nil {
		return programSettingsVo{}, fmt.Errorf("options of %s %q: %w", kind, options, err)
	}
	allowedModels := []string{}
	for entry := range strings.SplitSeq(models, ",") {
		model, err := NewModelNameVo(entry)
		if err != nil {
			return programSettingsVo{}, fmt.Errorf("allowed model %q of %s is not a model name", strings.TrimSpace(entry), kind)
		}
		if model.String() != "" {
			allowedModels = append(allowedModels, model.String())
		}
	}
	return programSettingsVo{place: place, options: words, allowedModels: allowedModels}, nil
}

// AgentProgramSettingsDomain is the Developer's Agent Program settings, read once when the Daemon starts: the Default
// Agent Program, the Highest Permission Level, and per program its place, extra options and Allowed Models.
type AgentProgramSettingsDomain struct {
	defaultProgram AgentProgramKind
	highestLevel   PermissionLevel
	programs       map[AgentProgramKind]programSettingsVo
}

// NewAgentProgramSettingsDomain picks every setting from the start-up choice, else the environment, else the default
// (Claude Code, auto, the usual names on PATH, no options, no Allowed Models). A per-program choice is "<id>=<value>";
// the last one given for a program wins. Places must be absolute; options are split the way a shell splits words;
// Allowed Models are a comma-separated list whose entries are trimmed, empty ones dropped, and one that is not a model
// name (a blank inside, a leading "-", an "=") is refused so a model can never be read as an option. An unknown
// program id or level is refused.
func NewAgentProgramSettingsDomain(sources AgentProgramSettingsSourcesDto) (AgentProgramSettingsDomain, error) {
	defaultText := cmp.Or(sources.ChosenDefaultProgram, sources.Environment[EnvironmentDefaultProgram], string(AgentProgramClaudeCode))
	defaultProgram, found := NewAgentProgramKind(defaultText)
	if !found {
		return AgentProgramSettingsDomain{}, fmt.Errorf("default agent program %q is not one of %s", defaultText, kindIDs())
	}
	highestText := cmp.Or(sources.ChosenHighestLevel, sources.Environment[EnvironmentHighestLevel], string(PermissionLevelAuto))
	highestLevel, _, err := NewPermissionLevel(highestText)
	if err != nil {
		return AgentProgramSettingsDomain{}, fmt.Errorf("highest permission level %q: %w", highestText, err)
	}
	places, err := choicesByProgram("--program-path", sources.ChosenPaths)
	if err != nil {
		return AgentProgramSettingsDomain{}, err
	}
	options, err := choicesByProgram("--program-arguments", sources.ChosenArguments)
	if err != nil {
		return AgentProgramSettingsDomain{}, err
	}
	models, err := choicesByProgram("--program-models", sources.ChosenModels)
	if err != nil {
		return AgentProgramSettingsDomain{}, err
	}
	programs := make(map[AgentProgramKind]programSettingsVo, len(AgentProgramKinds))
	for _, kind := range AgentProgramKinds {
		// The program's part of its environment variables: CLAUDE_CODE, CODEX, …
		suffix := strings.ToUpper(strings.ReplaceAll(string(kind), "-", "_"))
		settings, err := newProgramSettingsVo(kind,
			cmp.Or(places[kind], sources.Environment[EnvironmentPathPrefix+suffix]),
			cmp.Or(options[kind], sources.Environment[EnvironmentArgumentsPrefix+suffix], sources.Environment[EnvironmentOldArgumentsPrefix+suffix]),
			cmp.Or(models[kind], sources.Environment[EnvironmentModelsPrefix+suffix]))
		if err != nil {
			return AgentProgramSettingsDomain{}, err
		}
		programs[kind] = settings
	}
	return AgentProgramSettingsDomain{defaultProgram: defaultProgram, highestLevel: highestLevel, programs: programs}, nil
}

// choicesByProgram splits "<id>=<value>" choices of one flag by program; the last choice for a program wins.
func choicesByProgram(flagName string, choices []string) (map[AgentProgramKind]string, error) {
	byProgram := map[AgentProgramKind]string{}
	for _, choice := range choices {
		id, value, found := strings.Cut(choice, "=")
		kind, known := NewAgentProgramKind(id)
		if !found || !known || string(kind) != strings.TrimSpace(id) {
			return nil, fmt.Errorf("%s %q must be <program>=<value> with <program> one of %s", flagName, choice, kindIDs())
		}
		byProgram[kind] = value
	}
	return byProgram, nil
}

// kindIDs lists the program ids for a message.
func kindIDs() string {
	ids := make([]string, 0, len(AgentProgramKinds))
	for _, kind := range AgentProgramKinds {
		ids = append(ids, string(kind))
	}
	return strings.Join(ids, ", ")
}

// DefaultProgram is the Agent Program run when none is named.
func (s AgentProgramSettingsDomain) DefaultProgram() AgentProgramKind {
	return s.defaultProgram
}

// HighestLevel is the highest Permission Level a spawner may give a Sub-agent.
func (s AgentProgramSettingsDomain) HighestLevel() PermissionLevel {
	return s.highestLevel
}

// Place is where the Developer said the program is; empty means its usual names on PATH.
func (s AgentProgramSettingsDomain) Place(kind AgentProgramKind) string {
	return s.programs[kind].place
}

// Options is a copy of the extra options the program starts with.
func (s AgentProgramSettingsDomain) Options(kind AgentProgramKind) []string {
	return slices.Clone(s.programs[kind].options)
}

// AllowedModels is a copy of the only models a spawner may choose for the program; empty means any model.
func (s AgentProgramSettingsDomain) AllowedModels(kind AgentProgramKind) []string {
	return slices.Clone(s.programs[kind].allowedModels)
}

// CheckModel refuses a model that is not one of the program's Allowed Models; no model named, or no Allowed Models set,
// is fine.
func (s AgentProgramSettingsDomain) CheckModel(kind AgentProgramKind, model ModelNameVo) error {
	allowed := s.programs[kind].allowedModels
	if model.String() == "" || len(allowed) == 0 || slices.Contains(allowed, model.String()) {
		return nil
	}
	return ErrModelNotAllowed.Reworded(fmt.Sprintf(
		"model %s is not allowed for %s; allowed: %s", model.String(), kind.DisplayName(), strings.Join(allowed, ", ")))
}
