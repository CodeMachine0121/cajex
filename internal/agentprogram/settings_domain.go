package agentprogram

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/CodeMachine0121/cajex/internal/utilities/shellwords"
)

// programSettingsVo is what the Developer set for one Agent Program.
type programSettingsVo struct {
	place         string
	options       []string
	allowedModels []string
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
	options, err := choicesByProgram("--program-args", sources.ChosenArguments)
	if err != nil {
		return AgentProgramSettingsDomain{}, err
	}
	models, err := choicesByProgram("--program-models", sources.ChosenModels)
	if err != nil {
		return AgentProgramSettingsDomain{}, err
	}
	programs := make(map[AgentProgramKind]programSettingsVo, len(AgentProgramKinds))
	for _, kind := range AgentProgramKinds {
		suffix := environmentSuffix(kind)
		place := cmp.Or(places[kind], sources.Environment[EnvironmentPathPrefix+suffix])
		if place != "" {
			if !filepath.IsAbs(place) {
				return AgentProgramSettingsDomain{}, fmt.Errorf("place of %s %q must be an absolute path", kind, place)
			}
			place = filepath.Clean(place)
		}
		optionText := cmp.Or(options[kind], sources.Environment[EnvironmentArgumentsPrefix+suffix])
		words, err := shellwords.Split(optionText)
		if err != nil {
			return AgentProgramSettingsDomain{}, fmt.Errorf("options of %s %q: %w", kind, optionText, err)
		}
		allowedModels := []string{}
		for entry := range strings.SplitSeq(cmp.Or(models[kind], sources.Environment[EnvironmentModelsPrefix+suffix]), ",") {
			model := strings.TrimSpace(entry)
			if model == "" {
				continue
			}
			if strings.HasPrefix(model, "-") || strings.Contains(model, "=") || strings.IndexFunc(model, unicode.IsSpace) >= 0 {
				return AgentProgramSettingsDomain{}, fmt.Errorf("allowed model %q of %s is not a model name", model, kind)
			}
			allowedModels = append(allowedModels, model)
		}
		programs[kind] = programSettingsVo{place: place, options: words, allowedModels: allowedModels}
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

// environmentSuffix is the program's part of its environment variables: CLAUDE_CODE, CODEX, …
func environmentSuffix(kind AgentProgramKind) string {
	return strings.ToUpper(strings.ReplaceAll(string(kind), "-", "_"))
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

// AllowedModels is a copy of the models a spawner may choose for the program.
func (s AgentProgramSettingsDomain) AllowedModels(kind AgentProgramKind) []string {
	return slices.Clone(s.programs[kind].allowedModels)
}
