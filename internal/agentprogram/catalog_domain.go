package agentprogram

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// AgentProgramCatalogDomain is the Developer's settings together with which programs are installed, and the rules
// that check a choice of program, model and Permission Level.
type AgentProgramCatalogDomain struct {
	settings AgentProgramSettingsDomain
	// installed maps each installed program to the absolute place it is started from.
	installed map[AgentProgramKind]string
}

// NewAgentProgramCatalogDomain joins the settings with the places the installed programs were found at.
func NewAgentProgramCatalogDomain(settings AgentProgramSettingsDomain, installed map[AgentProgramKind]string) AgentProgramCatalogDomain {
	return AgentProgramCatalogDomain{settings: settings, installed: installed}
}

// Choose checks a choice and returns what the agent is started with, in this order: the program (named, else the
// default) must be supported and installed — only a Root Agent may name a program by its exact place, and is started
// from that place, which the caller has checked; the model must be a model name and, when the Developer set Allowed
// Models for that program, one of them; the level is the named one, else the highest the program offers that is above
// neither auto nor, for a Sub-agent, the Highest Permission Level and the spawner's own level. A Sub-agent's level may
// exceed neither of those two, and every level must be one the program offers.
func (c AgentProgramCatalogDomain) Choose(dto ProgramChoiceDto) (ProgramLaunchVo, error) {
	named := strings.TrimSpace(dto.Program)
	kind, found := c.settings.DefaultProgram(), true
	byPlace := strings.ContainsRune(named, '/')
	if named != "" {
		kind, found = NewAgentProgramKind(named)
	}
	if (byPlace || !found) && !dto.Root {
		// Only the Developer may name a program's place: a spawner could otherwise run any program it wrote itself.
		displayNames := make([]string, 0, len(AgentProgramKinds))
		for _, supported := range AgentProgramKinds {
			displayNames = append(displayNames, supported.DisplayName())
		}
		return ProgramLaunchVo{}, ErrProgramUnsupported.Reworded(fmt.Sprintf(
			"%s is not a supported agent program; use one of: %s", named, strings.Join(displayNames, ", ")))
	}
	if !found {
		return ProgramLaunchVo{}, ErrProgramUnsupported.Reworded("not a supported agent program; open a Terminal for that")
	}

	executable, installed := c.installed[kind]
	if byPlace {
		executable, installed = filepath.Clean(named), true
	}
	switch {
	case !installed && named == "":
		return ProgramLaunchVo{}, ErrProgramNotInstalled.Reworded(fmt.Sprintf("the default agent program %s is not installed", kind.DisplayName()))
	case !installed:
		return ProgramLaunchVo{}, ErrProgramNotInstalled.Reworded(kind.DisplayName() + " is not installed")
	}

	model, err := NewModelNameVo(dto.Model)
	if err != nil {
		return ProgramLaunchVo{}, err
	}
	if err := c.settings.CheckModel(kind, model); err != nil {
		return ProgramLaunchVo{}, err
	}

	level, chosen, err := NewPermissionLevel(dto.PermissionLevel)
	if err != nil {
		return ProgramLaunchVo{}, err
	}
	// A spawner whose level is not known is held to the lowest.
	spawnerLevel := cmp.Or(dto.SpawnerLevel, PermissionLevelAskEveryTime)
	if !chosen {
		ceiling := PermissionLevelAuto
		if !dto.Root {
			ceiling = ceiling.Lower(c.settings.HighestLevel()).Lower(spawnerLevel)
		}
		level = kind.LevelUpTo(ceiling)
	}

	switch {
	case !dto.Root && level.Exceeds(c.settings.HighestLevel()):
		return ProgramLaunchVo{}, ErrPermissionLevelTooHigh.Reworded(fmt.Sprintf(
			"permission level %s is above the highest allowed: %s", level.Text(), c.settings.HighestLevel().Text()))
	case !dto.Root && level.Exceeds(spawnerLevel):
		return ProgramLaunchVo{}, ErrPermissionLevelTooHigh.Reworded(fmt.Sprintf(
			"permission level %s is above your own: %s", level.Text(), spawnerLevel.Text()))
	}
	if err := kind.CheckOffered(level); err != nil {
		return ProgramLaunchVo{}, err
	}
	return ProgramLaunchVo{
		Kind: kind, Executable: executable, Options: c.settings.Options(kind), Model: model.String(), PermissionLevel: level,
		ReceivesTurnReminders: kind.Capabilities().ReceivesTurnReminders,
	}, nil
}

// Programs lists every supported Agent Program in picker order, with whether it is installed.
func (c AgentProgramCatalogDomain) Programs() AgentProgramsDto {
	programs := make([]AgentProgramDto, 0, len(AgentProgramKinds))
	for _, kind := range AgentProgramKinds {
		_, installed := c.installed[kind]
		row := kind.Capabilities()
		programs = append(programs, AgentProgramDto{
			ID: kind, DisplayName: row.DisplayName, Installed: installed, OfferedLevels: slices.Clone(row.OfferedLevels),
			ReceivesTurnReminders: row.ReceivesTurnReminders, IsDefault: kind == c.settings.DefaultProgram(),
			Wake: row.Wake.Outlook(ProgramVersionVo{}), WasWakeTried: row.Wake.WasTried || !row.Wake.Supported,
		})
	}
	return AgentProgramsDto{Programs: programs, HighestLevel: c.settings.HighestLevel()}
}

// Executable is the place the program is started from; installed is false when there is none.
func (c AgentProgramCatalogDomain) Executable(kind AgentProgramKind) (executable string, installed bool) {
	executable, installed = c.installed[kind]
	return executable, installed
}

// AllowedModels is a copy of the only models a spawner may choose for the program; empty means any model.
func (c AgentProgramCatalogDomain) AllowedModels(kind AgentProgramKind) []string {
	return c.settings.AllowedModels(kind)
}
